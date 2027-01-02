package email

import (
	"context"
	"io"
	"net/http"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var inboundRouteCmd = &cobra.Command{
	Use:     "inbound-route",
	Aliases: []string{"inbound-routes"},
	Short:   "Show saved inbound routes",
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
				output.PrintRow(tw, r.Id, r.Domain, r.Pattern, r.Mode, r.WebhookUrl+r.ForwardTo, r.Active)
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
			output.PrintRow(tw, "Webhook URL:", r.WebhookUrl)
			output.PrintRow(tw, "Forward to:", r.ForwardTo)
			output.PrintRow(tw, "Active:", r.Active)
			output.PrintRow(tw, "Created:", r.CreatedAt)
			tw.Flush()
		})
	},
}

func init() {
	inboundRouteListCmd.Flags().Int32("domain", 0, "Only this sending domain ID")

	inboundRouteCmd.AddCommand(inboundRouteListCmd)
	inboundRouteCmd.AddCommand(inboundRouteGetCmd)
}
