package email

import (
	"context"
	"fmt"
	"io"
	"net/http"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var serviceCmd = &cobra.Command{
	Use:     "service",
	Aliases: []string{"services"},
	Short:   "Manage email services",
	Args:    cobra.NoArgs,
}

var serviceListCmd = &cobra.Command{
	Use:   "list",
	Short: "List email services",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		api, err := newAPI()
		if err != nil {
			return err
		}
		services, err := fetchAll("listing email services",
			func(page int32) (*pidginhost.PaginatedEmailServiceList, *http.Response, error) {
				return api.EmailServicesList(cmd.Context()).Page(page).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), services, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "TIER", "STATUS", "SANDBOX", "SUSPENDED", "SENT 30D", "QUOTA", "DEDICATED IP", "EUR/MONTH")
			for _, s := range services {
				output.PrintRow(tw, s.Id, s.Tier, s.Status, s.SandboxMode, s.AutoSuspended, s.MsgsSent30d,
					s.QuotaMonthly, s.DedicatedIpAddon, fmt.Sprintf("%.2f", s.PriceMonthlyEur))
			}
			tw.Flush()
		})
	},
}

var serviceGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get email service details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := callOn(cmd, args[0], "getting email service", "",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.EmailService, *http.Response, error) {
				return api.EmailServicesRetrieve(ctx, id).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), s, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", s.Id)
			output.PrintRow(tw, "Tier:", s.Tier)
			output.PrintRow(tw, "Status:", s.Status)
			output.PrintRow(tw, "Sandbox mode:", s.SandboxMode)
			output.PrintRow(tw, "Suspended for abuse:", s.AutoSuspended)
			output.PrintRow(tw, "Suspension reason:", s.AutoSuspendReason)
			output.PrintRow(tw, "Sent in 24 hours:", s.MsgsSent24h)
			output.PrintRow(tw, "Sent in 30 days:", s.MsgsSent30d)
			output.PrintRow(tw, "Bounce rate (%):", s.BounceRatePct)
			output.PrintRow(tw, "Complaint rate (%):", s.ComplaintRatePct)
			output.PrintRow(tw, "Dedicated IP:", s.DedicatedIpAddon)
			output.PrintRow(tw, "Monthly quota:", s.QuotaMonthly)
			output.PrintRow(tw, "Price (EUR/month):", fmt.Sprintf("%.2f", s.PriceMonthlyEur))
			tw.Flush()
		})
	},
}

func tierFlag(cmd *cobra.Command) (*pidginhost.TierEnum, error) {
	value, err := cmd.Flags().GetString("tier")
	if err != nil {
		return nil, err
	}
	tier, err := pidginhost.NewTierEnumFromValue(value)
	if err != nil {
		return nil, fmt.Errorf("--tier: %w", err)
	}
	return tier, nil
}

var serviceSubscribeCmd = &cobra.Command{
	Use:     "subscribe",
	Aliases: []string{"create"},
	Short:   "Subscribe to a new email service",
	Long: `Subscribe to a new email service.

A new service starts in sandbox mode: it sends only to addresses verified with
'email sandbox-address add'.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		tier, err := tierFlag(cmd)
		if err != nil {
			return err
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Subscribe to a new email service on the %s tier? This is a paid service.", *tier)) {
			return nil
		}
		api, err := newAPI()
		if err != nil {
			return err
		}
		s, _, err := api.EmailServicesCreate(cmd.Context()).SubscribeRequest(*pidginhost.NewSubscribeRequest(*tier)).Execute()
		if err != nil {
			return cmdutil.APIError("subscribing to email service", err)
		}
		if s == nil {
			return fmt.Errorf("subscribing to email service: server returned no service")
		}
		if s.Tier != string(*tier) {
			return fmt.Errorf("subscribing to email service: asked for tier %s, service %d reports %s", *tier, s.Id, s.Tier)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), s,
			"Email service %d created on the %s tier, status %s.\n", s.Id, s.Tier, s.Status)
	},
}

var serviceChangeTierCmd = &cobra.Command{
	Use:   "change-tier <id>",
	Short: "Move an email service to another tier",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		tier, err := tierFlag(cmd)
		if err != nil {
			return err
		}
		s, err := callOn(cmd, args[0], "changing the tier of email service",
			"Move email service %d to the "+string(*tier)+" tier? This changes its price and its quota.",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.EmailService, *http.Response, error) {
				return api.EmailServicesChangeTierPartialUpdate(ctx, id).
					SubscribeRequest(*pidginhost.NewSubscribeRequest(*tier)).Execute()
			})
		if err != nil || s == nil {
			return err
		}
		if s.Tier != string(*tier) {
			return fmt.Errorf("changing the tier of email service %d: asked for %s, service still reports %s", s.Id, *tier, s.Tier)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), s,
			"Email service %d is on the %s tier.\n", s.Id, s.Tier)
	},
}

var serviceCancelCmd = &cobra.Command{
	Use:     "cancel <id>",
	Aliases: []string{"delete"},
	Short:   "Cancel an email service",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := callOn(cmd, args[0], "cancelling email service",
			"Cancel email service %d? It stops accepting mail to send, and its domains, credentials and history are deleted a few days later. This cannot be undone.",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.EmailService, *http.Response, error) {
				return api.EmailServicesCancelCreate(ctx, id).Execute()
			})
		if err != nil || s == nil {
			return err
		}
		switch s.Status {
		case pidginhost.RESOURCESTATUSENUM_TERMINATING, pidginhost.RESOURCESTATUSENUM_TERMINATED,
			pidginhost.RESOURCESTATUSENUM_CANCELLING, pidginhost.RESOURCESTATUSENUM_CANCELLED:
		default:
			return fmt.Errorf("cancelling email service %d: service still reports status %s", s.Id, s.Status)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), s,
			"Email service %d cancelled, status %s.\n", s.Id, s.Status)
	},
}

var dedicatedIPCmd = &cobra.Command{
	Use:   "dedicated-ip",
	Short: "Manage the dedicated sending IP of an email service",
	Args:  cobra.NoArgs,
}

var dedicatedIPAddCmd = &cobra.Command{
	Use:   "add <service-id>",
	Short: "Send from an IP address of your own (pro and business tiers)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := callOn(cmd, args[0], "adding a dedicated IP to email service",
			"Add a dedicated IP to email service %d? This is a paid add-on.",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.EmailService, *http.Response, error) {
				return api.EmailServicesDedicatedIpCreate(ctx, id).Execute()
			})
		if err != nil || s == nil {
			return err
		}
		if !s.DedicatedIpAddon {
			return fmt.Errorf("adding a dedicated IP to email service %d: service reports no dedicated IP", s.Id)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), s,
			"Email service %d sends from a dedicated IP.\n", s.Id)
	},
}

var dedicatedIPRemoveCmd = &cobra.Command{
	Use:     "remove <service-id>",
	Aliases: []string{"delete", "rm"},
	Short:   "Go back to the shared sending IPs",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := callOn(cmd, args[0], "removing the dedicated IP of email service",
			"Remove the dedicated IP of email service %d? The address is released, and you may not get the same one again.",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.EmailService, *http.Response, error) {
				return api.EmailServicesDedicatedIpDestroy(ctx, id).Execute()
			})
		if err != nil || s == nil {
			return err
		}
		if s.DedicatedIpAddon {
			return fmt.Errorf("removing the dedicated IP of email service %d: service still reports a dedicated IP", s.Id)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), s,
			"Email service %d sends from the shared IPs.\n", s.Id)
	},
}

var statsCmd = &cobra.Command{
	Use:   "stats",
	Short: "Show the sending statistics of an email service",
	Long: `Show the sending statistics of an email service.

Without --start and --end the API reports the last 30 days. The range can span
at most 365 days.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		service, err := cmd.Flags().GetInt32("service")
		if err != nil {
			return err
		}
		api, err := newAPI()
		if err != nil {
			return err
		}
		req := api.EmailServicesStatsRetrieve(cmd.Context(), service)
		if start := given(cmd, "start", cmd.Flags().GetString); start != nil {
			req = req.Start(*start)
		}
		if end := given(cmd, "end", cmd.Flags().GetString); end != nil {
			req = req.End(*end)
		}
		stats, _, err := req.Execute()
		if err != nil {
			return cmdutil.APIError("getting email statistics", err)
		}
		if stats == nil {
			return fmt.Errorf("getting email statistics: server returned no statistics")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), stats, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "DAY", "SENT", "DELIVERED", "HARD BOUNCE", "SOFT BOUNCE", "COMPLAINT", "OPENED", "CLICKED", "REJECTED")
			for _, d := range stats.Days {
				output.PrintRow(tw, d.Day, d.Sent, d.Delivered, d.HardBounce, d.SoftBounce, d.Complaint, d.Opened, d.Clicked, d.Rejected)
			}
			t := stats.Totals
			output.PrintRow(tw, "TOTAL", t.Sent, t.Delivered, t.HardBounce, t.SoftBounce, t.Complaint, t.Opened, t.Clicked, t.Rejected)
			tw.Flush()
			r := stats.Reputation
			fmt.Fprintf(w, "\nFrom %s to %s. Bounce rate %s%%, complaint rate %s%%, sent %d in 24 hours and %d in 30 days.\n",
				stats.Start, stats.End, r.BounceRatePct, r.ComplaintRatePct, r.MsgsSent24h, r.MsgsSent30d)
		})
	},
}

func init() {
	for _, cmd := range []*cobra.Command{serviceSubscribeCmd, serviceChangeTierCmd} {
		cmd.Flags().String("tier", "", "Tier: starter, pro or business (required)")
		_ = cmd.MarkFlagRequired("tier")
	}
	statsCmd.Flags().Int32("service", 0, "Email service ID (required)")
	_ = statsCmd.MarkFlagRequired("service")
	statsCmd.Flags().String("start", "", "First day, YYYY-MM-DD")
	statsCmd.Flags().String("end", "", "Last day, YYYY-MM-DD")

	dedicatedIPCmd.AddCommand(dedicatedIPAddCmd)
	dedicatedIPCmd.AddCommand(dedicatedIPRemoveCmd)

	serviceCmd.AddCommand(serviceListCmd)
	serviceCmd.AddCommand(serviceGetCmd)
	serviceCmd.AddCommand(serviceSubscribeCmd)
	serviceCmd.AddCommand(serviceChangeTierCmd)
	serviceCmd.AddCommand(serviceCancelCmd)
	serviceCmd.AddCommand(dedicatedIPCmd)
}
