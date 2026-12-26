package account

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var dashboardCmd = &cobra.Command{
	Use:   "dashboard",
	Short: "Show balance, unpaid invoices, services and expiring domains",
	Long: "Show balance, unpaid invoices, services and expiring domains. The API lists only\n" +
		"a few of each. The invoice, server and hosting counts cover all of them.",
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		d, _, err := c.AccountAPI.AccountDashboardRetrieve(cmd.Context()).Execute()
		if err != nil {
			return cmdutil.APIError("getting dashboard", err)
		}
		if d == nil {
			return fmt.Errorf("getting dashboard: server returned no dashboard")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), d, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			defer tw.Flush()
			// The API answers null for a section the token's role cannot read.
			if b := d.Billing.Get(); b == nil {
				output.PrintRow(tw, "Billing:", "not available to this token")
			} else {
				output.PrintRow(tw, "Balance:", b.Balance+" "+d.Currency)
				output.PrintRow(tw, "Unpaid invoices:", fmt.Sprintf("%d (%s %s)", b.UnpaidCount, b.UnpaidTotal, d.Currency))
				for _, inv := range b.Invoices {
					output.PrintRow(tw, "", inv.NumberProforma, inv.Status, inv.Total)
				}
			}
			r := d.Resources.Get()
			if r == nil {
				output.PrintRow(tw, "Resources:", "not available to this token")
				return
			}
			output.PrintRow(tw, "Servers:", r.ServerCount)
			for _, s := range r.Servers {
				output.PrintRow(tw, "", s.Hostname, s.Status, s.Project)
			}
			output.PrintRow(tw, "Hosting:", r.HostingCount)
			for _, h := range r.Hosting {
				output.PrintRow(tw, "", h.Hostname, h.Status)
			}
			for _, e := range r.ExpiringDomains {
				output.PrintRow(tw, "Expiring domain:", e.Name, e.ExpirationDate)
			}
		})
	},
}

func init() {
	Cmd.AddCommand(dashboardCmd)
}
