package compute

import (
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

var packageCmd = &cobra.Command{
	Use:     "package",
	Aliases: []string{"pkg"},
	Short:   "List available server packages",
	Args:    cobra.NoArgs,
}

func printPackageListTable(w io.Writer, packages []pidginhost.ServerProduct) {
	tw := output.NewTabWriter(w)
	output.PrintRow(tw, "ID", "NAME", "SLUG", "CPUS", "MEMORY_GB", "DISK_GB", "TRAFFIC_GB", "GENERATIONS")
	for _, p := range packages {
		output.PrintRow(tw, p.Id, p.Name, p.Slug, p.Cpus, p.Memory, p.DiskSize, p.Traffic, strings.Join(p.AvailableGenerations, ","))
	}
	tw.Flush()
}

var packageListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all server packages",
	RunE: func(cmd *cobra.Command, args []string) error {
		generation, err := cmd.Flags().GetString("generation")
		if err != nil {
			return err
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		packages, err := cmdutil.FetchAll(func(page int32) ([]pidginhost.ServerProduct, bool, error) {
			req := c.CloudAPI.CloudServerPackagesList(cmd.Context()).Page(page)
			if generation != "" {
				req = req.Generation(generation)
			}
			resp, _, err := req.Execute()
			if err != nil {
				return nil, false, err
			}
			if resp == nil {
				return nil, false, fmt.Errorf("server returned no response page")
			}
			return resp.Results, resp.Next.Get() != nil, nil
		})
		if err != nil {
			return cmdutil.APIError("listing packages", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, packages, func(w io.Writer) {
			printPackageListTable(w, packages)
		})
	},
}

var packageGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get one server package",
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
		p, _, err := c.CloudAPI.CloudServerPackagesRetrieve(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("getting package", err)
		}
		if p == nil {
			return fmt.Errorf("getting package: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), p, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", p.Id)
			output.PrintRow(tw, "Name:", p.Name)
			output.PrintRow(tw, "Slug:", p.Slug)
			output.PrintRow(tw, "CPUs:", p.Cpus)
			output.PrintRow(tw, "Memory:", fmt.Sprintf("%d GB", p.Memory))
			output.PrintRow(tw, "Disk:", fmt.Sprintf("%d GB", p.DiskSize))
			output.PrintRow(tw, "Traffic:", fmt.Sprintf("%d TB", p.Traffic))
			output.PrintRow(tw, "Generations:", strings.Join(p.AvailableGenerations, ","))
			tw.Flush()
		})
	},
}

// generationPackage is a package as the by-generation route sends it. The
// schema wrongly describes that answer as a single ServerProduct, so the SDK
// cannot decode it.
type generationPackage struct {
	Id           int32  `json:"id"`
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	Cpu          int32  `json:"cpu"`
	Ram          int32  `json:"ram"`
	DiskSize     int32  `json:"disk_size"`
	Traffic      int32  `json:"traffic"`
	Price        string `json:"price"`
	PricePerHour string `json:"price_per_hour"`
}

var packageByGenerationCmd = &cobra.Command{
	Use:   "by-generation",
	Short: "List the packages of every hardware generation with their prices",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		var packages map[string][]generationPackage
		if err := client.RawGet(cmd.Context(), "/api/cloud/server-packages/by-generation/", &packages); err != nil {
			return cmdutil.APIError("listing packages by generation", err)
		}
		if packages == nil {
			return fmt.Errorf("listing packages by generation: server returned no response")
		}
		for generation, list := range packages {
			if list == nil {
				return fmt.Errorf("listing packages by generation: no list for %q", generation)
			}
			for _, pkg := range list {
				if pkg.Id <= 0 || pkg.Slug == "" || pkg.Price == "" || pkg.PricePerHour == "" {
					return fmt.Errorf("listing packages by generation: incomplete package for %q", generation)
				}
			}
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), packages, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "GENERATION", "ID", "NAME", "SLUG", "CPUS", "MEMORY_GB", "DISK_GB", "TRAFFIC_TB", "PRICE", "PRICE_PER_HOUR")
			for _, generation := range slices.Sorted(maps.Keys(packages)) {
				for _, p := range packages[generation] {
					output.PrintRow(tw, generation, p.Id, p.Name, p.Slug, p.Cpu, p.Ram, p.DiskSize, p.Traffic, p.Price, p.PricePerHour)
				}
			}
			tw.Flush()
		})
	},
}

func init() {
	packageListCmd.Flags().String("generation", "", "Filter packages available on the given hardware generation (slug)")

	packageCmd.AddCommand(packageListCmd)
	packageCmd.AddCommand(packageGetCmd)
	packageCmd.AddCommand(packageByGenerationCmd)
}
