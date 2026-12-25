package hosting

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var serviceUsageCmd = &cobra.Command{
	Use:   "usage <id>",
	Short: "Show resource usage and limits of a hosting service",
	Long: "Show resource usage and limits of a hosting service. A dash means that the value is unknown\n" +
		"or has no limit. The sample periods are in the JSON output.",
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
		usage, _, err := c.HostingAPI.HostingHostingUsageRetrieve(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("getting hosting usage", err)
		}
		if usage == nil {
			return fmt.Errorf("getting hosting usage: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), usage, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "Package:", usage.Package)
			output.PrintRow(tw, "Fetched:", usage.FetchedAt)
			output.PrintRow(tw, "Live Data:", usage.LiveAvailable)
			output.PrintRow(tw, "Limit Pressure:", usage.PressureDetected)
			output.PrintRow(tw, "Package Limits:", limits(usage.PackageLimits))
			tw.Flush()
			fmt.Fprintln(w)
			tw = output.NewTabWriter(w)
			output.PrintRow(tw, "METRIC", "USED", "LIMIT", "UNIT", "USED %", "FAULTS", "SOURCE", "NEAR LIMIT")
			for _, m := range usage.Metrics {
				output.PrintRow(tw, m.Label, number(m.Used), number(m.Limit), m.Unit, number(m.Percentage), number(m.Faults), m.Source, m.NearLimit)
			}
			tw.Flush()
		})
	},
}

var serviceUpgradeOptionsCmd = &cobra.Command{
	Use:   "upgrade-options <id>",
	Short: "List the plans a hosting service can move to",
	Long:  "List the plans a hosting service can move to. The upgrade itself is ordered at the review URL.",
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
		options, _, err := c.HostingAPI.HostingHostingUpgradeOptionsRetrieve(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("getting upgrade options", err)
		}
		if options == nil {
			return fmt.Errorf("getting upgrade options: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), options, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "NAME", "PRICE", "CURRENCY", "TAX INCLUDED", "LIMITS", "REVIEW URL")
			for _, o := range options.Results {
				output.PrintRow(tw, o.Id, o.Name, fmt.Sprintf("%.2f", o.BasePrice), o.Currency, o.TaxIncluded, limits(o.Limits), o.ReviewUrl)
			}
			tw.Flush()
		})
	},
}

// JSON writes a large float in full, where %v would use an exponent.
func plain(v any) string {
	text, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return strings.Trim(string(text), `"`)
}

func number(v pidginhost.NullableFloat64) string {
	if v.Get() == nil {
		return "-"
	}
	return plain(*v.Get())
}

func limits[T any](values map[string]T) string {
	var parts []string
	for _, key := range slices.Sorted(maps.Keys(values)) {
		parts = append(parts, key+"="+plain(values[key]))
	}
	return strings.Join(parts, ", ")
}

func init() {
	serviceCmd.AddCommand(serviceUsageCmd)
	serviceCmd.AddCommand(serviceUpgradeOptionsCmd)
}
