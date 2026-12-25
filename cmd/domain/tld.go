package domain

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var tldGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get TLD prices and registration rules",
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
		t, _, err := c.DomainAPI.DomainTldRetrieve(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("getting TLD", err)
		}
		if t == nil {
			return fmt.Errorf("getting TLD: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), t, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", t.Id)
			output.PrintRow(tw, "TLD:", t.Tld)
			output.PrintRow(tw, "Register Price:", t.Price)
			output.PrintRow(tw, "Renew Price:", output.Pstr(t.RenewPrice.Get()))
			output.PrintRow(tw, "Transfer Price:", output.Pstr(t.TransferPrice.Get()))
			output.PrintRow(tw, "Registrar:", t.Registrar)
			output.PrintRow(tw, "Minimum Years:", output.Pstr(t.MinYears))
			output.PrintRow(tw, "Year Step:", output.Pstr(t.YearStep))
			output.PrintRow(tw, "Renewable by API:", output.Pstr(t.ApiRenewable))
			output.PrintRow(tw, "IDNA:", output.Pstr(t.IdnaSupport))
			output.PrintRow(tw, "WhoisGuard:", output.Pstr(t.WgSupport))
			output.PrintRow(tw, "Reactivate Max Days:", output.Pstr(t.ReactivateMaxDays))
			tw.Flush()
		})
	},
}

var tldCatalogCmd = &cobra.Command{
	Use:   "catalog",
	Short: "Show the TLDs open for registration, with prices and default nameservers",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		catalog, _, err := c.DomainAPI.DomainTldCatalogRetrieve(cmd.Context()).Execute()
		if err != nil {
			return cmdutil.APIError("getting TLD catalog", err)
		}
		if catalog == nil {
			return fmt.Errorf("getting TLD catalog: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), catalog, func(w io.Writer) {
			fmt.Fprintf(w, "Default nameservers: %s\nPrices in %s, without VAT\n\n", catalog.DefaultNameservers, catalog.Currency)
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "TLD", "REGISTER", "RENEW", "TRANSFER", "MIN YEARS", "YEAR STEP")
			for _, t := range catalog.Tlds {
				output.PrintRow(tw, t.Id, t.Tld, t.Price, output.Pstr(t.RenewPrice.Get()), output.Pstr(t.TransferPrice.Get()),
					output.Pstr(t.MinYears), output.Pstr(t.YearStep))
			}
			tw.Flush()
		})
	},
}

func init() {
	tldCmd.AddCommand(tldGetCmd)
	tldCmd.AddCommand(tldCatalogCmd)
}
