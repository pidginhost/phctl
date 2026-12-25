package compute

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var generationCmd = &cobra.Command{
	Use:   "generation",
	Short: "List the hardware generations servers run on",
	Args:  cobra.NoArgs,
}

var generationListCmd = &cobra.Command{
	Use:   "list",
	Short: "List hardware generations",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		// The route answers a bare array, not a paginated envelope.
		generations, _, err := c.CloudAPI.CloudGenerationsList(cmd.Context()).Execute()
		if err != nil {
			return cmdutil.APIError("listing generations", err)
		}
		if generations == nil {
			return fmt.Errorf("listing generations: server returned no generation list")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), generations, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "SLUG", "NAME", "CPU", "PRICE MULTIPLIER", "DEFAULT", "FREE TIER", "DEDICATED CPU")
			for _, g := range generations {
				output.PrintRow(tw, g.Slug, g.Name, g.GetCpuLabel(), output.Pstr(g.PriceMultiplier),
					g.GetIsDefault(), g.GetFreeTierEligible(), g.GetDedicatedCpu())
			}
			tw.Flush()
		})
	},
}

var generationGetCmd = &cobra.Command{
	Use:   "get <slug>",
	Short: "Get one hardware generation",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		g, _, err := c.CloudAPI.CloudGenerationsRetrieve(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("getting generation", err)
		}
		if g == nil {
			return fmt.Errorf("getting generation: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), g, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "Slug:", g.Slug)
			output.PrintRow(tw, "Name:", g.Name)
			output.PrintRow(tw, "Description:", g.GetDescription())
			output.PrintRow(tw, "CPU:", g.GetCpuLabel())
			output.PrintRow(tw, "Price Multiplier:", output.Pstr(g.PriceMultiplier))
			output.PrintRow(tw, "Default:", g.GetIsDefault())
			output.PrintRow(tw, "Free Tier:", g.GetFreeTierEligible())
			output.PrintRow(tw, "Dedicated CPU:", g.GetDedicatedCpu())
			tw.Flush()
		})
	},
}

func init() {
	generationCmd.AddCommand(generationListCmd)
	generationCmd.AddCommand(generationGetCmd)
}
