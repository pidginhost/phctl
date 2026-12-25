package email

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var inboundRouteCmd = &cobra.Command{
	Use:     "inbound-route",
	Aliases: []string{"inbound-routes"},
	Short:   "Manage where mail received on a domain goes",
	Args:    cobra.NoArgs,
}

var inboundRouteListCmd = &cobra.Command{
	Use:   "list",
	Short: "List inbound routes",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		api, err := newAPI()
		if err != nil {
			return err
		}
		domain := given(cmd, "domain", cmd.Flags().GetInt32)
		routes, err := fetchAll("listing inbound routes",
			func(page int32) (*pidginhost.PaginatedInboundRouteList, *http.Response, error) {
				if domain != nil {
					return api.EmailDomainsInboundRoutesList(cmd.Context(), *domain).Page(page).Execute()
				}
				return api.EmailInboundRoutesList(cmd.Context()).Page(page).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), routes, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "DOMAIN ID", "PATTERN", "MODE", "TARGET", "ACTIVE")
			for _, r := range routes {
				// A route has one of the two: the API empties the other.
				output.PrintRow(tw, r.Id, r.Domain, r.Pattern, r.Mode, r.GetWebhookUrl()+r.GetForwardTo(), output.Pstr(r.Active))
			}
			tw.Flush()
		})
	},
}

var inboundRouteGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get an inbound route",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		r, err := callOn(cmd, args[0], "getting inbound route", "",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.InboundRoute, *http.Response, error) {
				return api.EmailInboundRoutesRetrieve(ctx, id).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), r, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", r.Id)
			output.PrintRow(tw, "Domain ID:", r.Domain)
			output.PrintRow(tw, "Pattern:", r.Pattern)
			output.PrintRow(tw, "Mode:", r.Mode)
			output.PrintRow(tw, "Webhook URL:", r.GetWebhookUrl())
			output.PrintRow(tw, "Forward to:", r.GetForwardTo())
			output.PrintRow(tw, "Active:", output.Pstr(r.Active))
			output.PrintRow(tw, "Created:", r.CreatedAt)
			tw.Flush()
		})
	},
}

func modeFlag(cmd *cobra.Command) (*pidginhost.ModeEnum, error) {
	value := given(cmd, "mode", cmd.Flags().GetString)
	if value == nil {
		return nil, nil
	}
	mode, err := pidginhost.NewModeEnumFromValue(*value)
	if err != nil {
		return nil, fmt.Errorf("--mode: %w", err)
	}
	return mode, nil
}

func printRouteWrite(cmd *cobra.Command, r *pidginhost.InboundRouteWriteResponse) error {
	return printSecret(cmd, r, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "ID:", r.Id)
		output.PrintRow(tw, "Domain ID:", r.Domain)
		output.PrintRow(tw, "Pattern:", r.Pattern)
		output.PrintRow(tw, "Mode:", r.Mode)
		output.PrintRow(tw, "Webhook URL:", r.GetWebhookUrl())
		output.PrintRow(tw, "Forward to:", r.GetForwardTo())
		if r.WebhookSecret != nil {
			output.PrintRow(tw, "Webhook secret:", *r.WebhookSecret)
		}
		tw.Flush()
		if r.WebhookSecret != nil {
			fmt.Fprintln(w, "Save the webhook secret now, it is not shown again.")
		}
	})
}

// unapplied names the first field that the API did not take. It drops the
// target that does not fit the mode without an error.
func unapplied(sent pidginhost.PatchedInboundRouteCreateRequest, got *pidginhost.InboundRouteWriteResponse) string {
	differs := func(want *string, have string) bool { return want != nil && strings.TrimSpace(*want) != have }
	switch {
	case differs(sent.Pattern, got.Pattern):
		return "pattern"
	case sent.Mode != nil && *sent.Mode != got.Mode:
		return "mode"
	case differs(sent.WebhookUrl, got.GetWebhookUrl()):
		return "webhook_url"
	case differs(sent.ForwardTo, got.GetForwardTo()):
		return "forward_to"
	}
	return ""
}

var inboundRouteCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create an inbound route",
	Long: `Create an inbound route.

The domain must be verified and have inbound mail on. For a webhook route the
output has the webhook secret, which is not shown again.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		mode, err := modeFlag(cmd)
		if err != nil {
			return err
		}
		domain, _ := cmd.Flags().GetInt32("domain")
		pattern, _ := cmd.Flags().GetString("pattern")
		body := pidginhost.InboundRouteCreateRequest{
			Pattern:    pattern,
			Mode:       *mode,
			WebhookUrl: given(cmd, "webhook-url", cmd.Flags().GetString),
			ForwardTo:  given(cmd, "forward-to", cmd.Flags().GetString),
		}
		api, err := newAPI()
		if err != nil {
			return err
		}
		route, r, err := api.EmailDomainsInboundRoutesCreate(cmd.Context(), domain).InboundRouteCreateRequest(body).Execute()
		if err != nil {
			return secretError("creating inbound route", r, err)
		}
		if route == nil {
			return fmt.Errorf("creating inbound route: server returned no route")
		}
		if route.Domain != domain {
			return fmt.Errorf("creating inbound route: server returned a route for domain %d", route.Domain)
		}
		if route.Mode == pidginhost.MODEENUM_WEBHOOK && route.GetWebhookSecret() == "" {
			return fmt.Errorf("creating inbound route %d: server returned no webhook secret", route.Id)
		}
		sent := pidginhost.PatchedInboundRouteCreateRequest{
			Pattern: &pattern, Mode: mode, WebhookUrl: body.WebhookUrl, ForwardTo: body.ForwardTo,
		}
		if err := printRouteWrite(cmd, route); err != nil {
			return err
		}
		if field := unapplied(sent, route); field != "" {
			return fmt.Errorf("creating inbound route %d: %s was not applied, the route is as printed", route.Id, field)
		}
		return nil
	},
}

var inboundRouteUpdateCmd = &cobra.Command{
	Use:   "update <id>",
	Short: "Change an inbound route",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mode, err := modeFlag(cmd)
		if err != nil {
			return err
		}
		body := pidginhost.PatchedInboundRouteCreateRequest{
			Pattern:    given(cmd, "pattern", cmd.Flags().GetString),
			Mode:       mode,
			WebhookUrl: given(cmd, "webhook-url", cmd.Flags().GetString),
			ForwardTo:  given(cmd, "forward-to", cmd.Flags().GetString),
		}
		if body == (pidginhost.PatchedInboundRouteCreateRequest{}) {
			return errors.New("nothing to update: pass at least one of --pattern, --mode, --webhook-url or --forward-to")
		}
		prompt := ""
		if mode != nil && *mode == pidginhost.MODEENUM_FORWARD {
			prompt = "Make inbound route %d forward its mail? A webhook secret it has is deleted."
		}
		id, ok, err := askFor(cmd, args[0], prompt)
		if err != nil || !ok {
			return err
		}
		api, err := newAPI()
		if err != nil {
			return err
		}
		route, r, err := api.EmailInboundRoutesPartialUpdate(cmd.Context(), id).PatchedInboundRouteCreateRequest(body).Execute()
		if err != nil {
			return secretError("updating inbound route", r, err)
		}
		if route == nil {
			return fmt.Errorf("updating inbound route %d: server returned no route", id)
		}
		if route.Id != id {
			return fmt.Errorf("updating inbound route %d: server returned route %d", id, route.Id)
		}
		// Print first: the answer can hold a secret that is not shown again.
		if err := printRouteWrite(cmd, route); err != nil {
			return err
		}
		if field := unapplied(body, route); field != "" {
			return fmt.Errorf("updating inbound route %d: %s was not applied, the route is as printed", id, field)
		}
		return nil
	},
}

var inboundRouteDeleteCmd = &cobra.Command{
	Use:     "delete <id>",
	Aliases: []string{"rm"},
	Short:   "Delete an inbound route",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return remove(cmd, args[0], "inbound route",
			"Delete inbound route %d? Mail that matches it is no longer delivered to its target.",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*http.Response, error) {
				return api.EmailInboundRoutesDestroy(ctx, id).Execute()
			})
	},
}

func init() {
	inboundRouteListCmd.Flags().Int32("domain", 0, "Only this sending domain ID")

	inboundRouteCreateCmd.Flags().Int32("domain", 0, "Sending domain ID (required)")
	for _, cmd := range []*cobra.Command{inboundRouteCreateCmd, inboundRouteUpdateCmd} {
		cmd.Flags().String("pattern", "", "Part of the address before the @ to match")
		cmd.Flags().String("mode", "", "What to do with the mail: webhook or forward")
		cmd.Flags().String("webhook-url", "", "Public URL that receives the mail (webhook mode)")
		cmd.Flags().String("forward-to", "", "Address that receives the mail (forward mode)")
		cmd.MarkFlagsMutuallyExclusive("webhook-url", "forward-to")
	}
	for _, name := range []string{"domain", "pattern", "mode"} {
		_ = inboundRouteCreateCmd.MarkFlagRequired(name)
	}

	inboundRouteCmd.AddCommand(inboundRouteListCmd)
	inboundRouteCmd.AddCommand(inboundRouteGetCmd)
	inboundRouteCmd.AddCommand(inboundRouteCreateCmd)
	inboundRouteCmd.AddCommand(inboundRouteUpdateCmd)
	inboundRouteCmd.AddCommand(inboundRouteDeleteCmd)
}
