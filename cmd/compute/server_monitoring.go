package compute

import (
	"fmt"
	"io"
	"net/http"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var serverMonitoringCmd = &cobra.Command{
	Use:   "monitoring",
	Short: "Show and set a server's email alerts",
	Args:  cobra.NoArgs,
}

func printMonitoring(cmd *cobra.Command, m *pidginhost.ServerMonitoring) error {
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), m, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "Enabled:", m.Enabled)
		output.PrintRow(tw, "CPU Alert (%):", output.Pstr(m.CpuPercent.Get()))
		output.PrintRow(tw, "Memory Alert (%):", output.Pstr(m.RamPercent.Get()))
		output.PrintRow(tw, "Outbound Alert (Mbps):", output.Pstr(m.NetOutMbps.Get()))
		tw.Flush()
	})
}

var serverMonitoringGetCmd = &cobra.Command{
	Use:   "get <server-id>",
	Short: "Show a server's alert settings",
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
		m, _, err := c.CloudAPI.CloudServersMonitoringRetrieve(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("getting monitoring", err)
		}
		if m == nil {
			return fmt.Errorf("getting monitoring: server returned no response")
		}
		return printMonitoring(cmd, m)
	},
}

var serverMonitoringSetCmd = &cobra.Command{
	Use:   "set <server-id>",
	Short: "Turn a server's alerts on or off and set usage thresholds",
	Long: `Turn a server's email alerts on or off and set usage thresholds.

With monitoring on you get an email when the server stops unexpectedly or its
host stops responding, and when usage stays above a threshold for 10 minutes.
Thresholds you do not pass stay as they are. Turning monitoring off clears
them all.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		flags := cmd.Flags()
		// The API needs the state on every change. Guessing it could turn
		// monitoring back on for a server where it was switched off.
		if !flags.Changed("enabled") {
			return fmt.Errorf("pass --enabled or --enabled=false")
		}
		enabled, _ := flags.GetBool("enabled")
		body := pidginhost.NewServerMonitoringRequest(enabled)
		for _, threshold := range []struct {
			flag  string
			set   func(int32)
			clear func()
		}{
			{"cpu-percent", body.SetCpuPercent, body.SetCpuPercentNil},
			{"ram-percent", body.SetRamPercent, body.SetRamPercentNil},
			{"net-out-mbps", body.SetNetOutMbps, body.SetNetOutMbpsNil},
		} {
			value := cmdutil.GivenInt32(flags, threshold.flag)
			remove, _ := flags.GetBool("clear-" + threshold.flag)
			switch {
			case value != nil && remove:
				return fmt.Errorf("--%[1]s and --clear-%[1]s cannot be used together", threshold.flag)
			case value != nil:
				threshold.set(*value)
			case remove:
				threshold.clear()
			}
		}
		if !enabled && !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Turn monitoring off for server %d? It sends no more alerts and its thresholds are cleared.", id)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		m, _, err := c.CloudAPI.CloudServersMonitoringUpdate(cmd.Context(), id).ServerMonitoringRequest(*body).Execute()
		if err != nil {
			return cmdutil.APIError("setting monitoring", err)
		}
		if m == nil {
			return fmt.Errorf("setting monitoring: server returned no response")
		}
		if err := checkApplied("setting monitoring", body, m); err != nil {
			return err
		}
		return printMonitoring(cmd, m)
	},
}

var serverMonitoringEventsCmd = &cobra.Command{
	Use:   "events <server-id>",
	Short: "List a server's alerts, newest first",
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
		events, err := listAll[pidginhost.MonitoringEvent]("monitoring events", func(page int32) (*pidginhost.PaginatedMonitoringEventList, *http.Response, error) {
			return c.CloudAPI.CloudServersMonitoringEventsList(cmd.Context(), id).Page(page).Execute()
		})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), events, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "CREATED", "KIND", "STATE", "MESSAGE")
			for _, e := range events {
				output.PrintRow(tw, e.Id, e.Created, e.Kind, e.State, e.Message)
			}
			tw.Flush()
		})
	},
}

func init() {
	flags := serverMonitoringSetCmd.Flags()
	flags.Bool("enabled", false, "Turn alerts on, or off with --enabled=false (required)")
	flags.Int32("cpu-percent", 0, "Alert when CPU usage stays above this percent (50 to 100)")
	flags.Int32("ram-percent", 0, "Alert when memory usage stays above this percent (50 to 100)")
	flags.Int32("net-out-mbps", 0, "Alert when outbound traffic stays above this many Mbps (1 to 10000)")
	flags.Bool("clear-cpu-percent", false, "Remove the CPU threshold")
	flags.Bool("clear-ram-percent", false, "Remove the memory threshold")
	flags.Bool("clear-net-out-mbps", false, "Remove the outbound traffic threshold")

	serverMonitoringCmd.AddCommand(serverMonitoringGetCmd)
	serverMonitoringCmd.AddCommand(serverMonitoringSetCmd)
	serverMonitoringCmd.AddCommand(serverMonitoringEventsCmd)
	serverCmd.AddCommand(serverMonitoringCmd)
}
