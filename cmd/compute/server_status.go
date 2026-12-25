package compute

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var serverPowerStatusCmd = &cobra.Command{
	Use:   "power-status <id>",
	Short: "Show whether a server is running",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		p, _, err := c.CloudAPI.CloudServersPowerManagementRetrieve(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("getting power status", err)
		}
		if p == nil {
			return fmt.Errorf("getting power status: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), p, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "Status:", p.Status)
			// Sent only when the state could not be read, to say why.
			if p.Message != nil {
				output.PrintRow(tw, "Message:", *p.Message)
			}
			tw.Flush()
		})
	},
}

var serverTrafficCmd = &cobra.Command{
	Use:   "traffic <id>",
	Short: "Show this month's traffic and what it costs",
	Long: `Show a server's traffic for the current month and what it costs.

Only completed days are counted, so today is not included.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		t, _, err := c.CloudAPI.CloudServersTrafficRetrieve(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("getting traffic", err)
		}
		if t == nil {
			return fmt.Errorf("getting traffic: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), t, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "Month:", fmt.Sprintf("%d-%02d", t.Year, t.Month))
			output.PrintRow(tw, "Counted Up To:", output.Pstr(t.AsOf.Get()))
			output.PrintRow(tw, "Status:", t.Status)
			output.PrintRow(tw, "In (bytes):", t.BytesIn)
			output.PrintRow(tw, "Out (bytes):", t.BytesOut)
			output.PrintRow(tw, "Used:", t.UsedTb+" TB")
			output.PrintRow(tw, "Included (TB):", output.Pstr(t.IncludedTb.Get()))
			output.PrintRow(tw, "Remaining (bytes):", output.Pstr(t.RemainingBytes.Get()))
			output.PrintRow(tw, "Billable:", t.BillableTb+" TB")
			output.PrintRow(tw, "Billable From:", output.Pstr(t.BillableFrom.Get()))
			output.PrintRow(tw, "Price Per TB:", output.Pstr(t.PricePerTb.Get()))
			output.PrintRow(tw, "Charged:", fmt.Sprintf("%s %s for %d TB", t.ChargedAmount, t.Currency, t.ChargedTb))
			tw.Flush()
			if len(t.Daily) > 0 {
				fmt.Fprintln(w)
				tw = output.NewTabWriter(w)
				output.PrintRow(tw, "DATE", "BYTES_IN", "BYTES_OUT", "BYTES_TOTAL", "STATUS")
				for _, d := range t.Daily {
					// Untyped JSON numbers are floats; %v would print 2.5e+12.
					output.PrintRow(tw, d["date"], fmt.Sprintf("%.0f", d["bytes_in"]), fmt.Sprintf("%.0f", d["bytes_out"]),
						fmt.Sprintf("%.0f", d["bytes_total"]), d["status"])
				}
				tw.Flush()
			}
		})
	},
}

func init() {
	serverCmd.AddCommand(serverPowerStatusCmd)
	serverCmd.AddCommand(serverTrafficCmd)
}
