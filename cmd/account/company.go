package account

import (
	"fmt"
	"io"
	"reflect"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

// storedField pairs what a flag asked for with what the server answered.
type storedField struct {
	flag string
	want *string
	got  string
}

// checkStored fails on the first given flag the server did not store. The API
// trims text, so surrounding spaces do not count.
func checkStored(op string, fields ...storedField) error {
	for _, f := range fields {
		if f.want != nil && strings.TrimSpace(*f.want) != f.got {
			return fmt.Errorf("%s: --%s was not saved, server still reports %q", op, f.flag, f.got)
		}
	}
	return nil
}

func companyFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.String("name", "", "Company name")
	f.String("cif-vat", "", "VAT or tax ID (the API requires it for EU countries)")
	f.String("reg", "", "Registration number")
	f.String("iban", "", "Bank account")
	f.String("bank", "", "Bank name")
	f.String("contact-name", "", "Contact name")
	f.String("contact-email", "", "Contact email, or several separated by commas")
	f.String("country", "", "Two-letter country code")
	f.String("city", "", "City")
	f.String("region", "", "County or state")
	f.String("zipcode", "", "Postal code")
	f.String("address", "", "Street address")
	f.Int32("region-id", 0, "County ID (the API requires it for Romania)")
	f.Int32("locality-id", 0, "Locality ID (the API requires it for Romania)")
}

// givenVAT upper-cases the VAT ID the way the API stores it.
func givenVAT(flags *pflag.FlagSet) *string {
	v := cmdutil.GivenString(flags, "cif-vat")
	if v != nil {
		*v = strings.ToUpper(*v)
	}
	return v
}

func addressGiven(flags *pflag.FlagSet) bool {
	for _, name := range []string{"country", "city", "region", "zipcode", "address", "region-id", "locality-id"} {
		if flags.Changed(name) {
			return true
		}
	}
	clear, _ := flags.GetBool("clear-region-ids")
	return clear
}

func addressRequest(flags *pflag.FlagSet) *pidginhost.AddressRequest {
	body := &pidginhost.AddressRequest{
		City:    cmdutil.GivenString(flags, "city"),
		Region:  cmdutil.GivenString(flags, "region"),
		Zipcode: cmdutil.GivenString(flags, "zipcode"),
	}
	if v := cmdutil.GivenString(flags, "country"); v != nil {
		body.Country = pidginhost.CountryEnum(strings.ToUpper(*v))
	}
	if v := cmdutil.GivenString(flags, "address"); v != nil {
		body.SetAddress(*v)
	}
	if flags.Changed("region-id") {
		v, _ := flags.GetInt32("region-id")
		body.SetRegionFk(v)
	}
	if flags.Changed("locality-id") {
		v, _ := flags.GetInt32("locality-id")
		body.SetLocalityFk(v)
	}
	if unset, _ := flags.GetBool("clear-region-ids"); unset {
		body.SetRegionFkNil()
		body.SetLocalityFkNil()
	}
	return body
}

func checkCompany(op string, co *pidginhost.Company, id int32) error {
	if co == nil {
		return fmt.Errorf("%s %d: server returned no company", op, id)
	}
	if co.Id != id {
		return fmt.Errorf("%s %d: server returned company %d", op, id, co.Id)
	}
	return nil
}

var companyGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get company details",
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
		co, _, err := c.AccountAPI.AccountCompaniesRetrieve(cmd.Context(), id).Execute()
		if err != nil {
			return cmdutil.APIError("getting company", err)
		}
		if err := checkCompany("getting company", co, id); err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), co, func(w io.Writer) {
			var regionID, localityID *int32
			if co.Address != nil {
				regionID, localityID = co.Address.RegionFk.Get(), co.Address.LocalityFk.Get()
			}
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", co.Id)
			output.PrintRow(tw, "Name:", co.Name)
			output.PrintRow(tw, "VAT ID:", co.GetCifVat())
			output.PrintRow(tw, "Registration:", co.GetReg())
			output.PrintRow(tw, "IBAN:", co.GetIban())
			output.PrintRow(tw, "Bank:", co.GetBank())
			output.PrintRow(tw, "Contact Name:", co.GetContactName())
			output.PrintRow(tw, "Contact Email:", co.GetContactEmail())
			output.PrintRow(tw, "Country:", co.Address.GetCountry())
			output.PrintRow(tw, "Region:", co.Address.GetRegion())
			output.PrintRow(tw, "County ID:", output.Pstr(regionID))
			output.PrintRow(tw, "City:", co.Address.GetCity())
			output.PrintRow(tw, "Locality ID:", output.Pstr(localityID))
			output.PrintRow(tw, "Postal Code:", co.Address.GetZipcode())
			output.PrintRow(tw, "Address:", co.Address.GetAddress())
			tw.Flush()
		})
	},
}

var companyCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a company to invoice services to",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		flags := cmd.Flags()
		name, _ := flags.GetString("name")
		body := pidginhost.CompanyRequest{
			Name:         name,
			CifVat:       givenVAT(flags),
			Reg:          cmdutil.GivenString(flags, "reg"),
			Iban:         cmdutil.GivenString(flags, "iban"),
			Bank:         cmdutil.GivenString(flags, "bank"),
			ContactName:  cmdutil.GivenString(flags, "contact-name"),
			ContactEmail: cmdutil.GivenString(flags, "contact-email"),
			Address:      addressRequest(flags),
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		co, _, err := c.AccountAPI.AccountCompaniesCreate(cmd.Context()).CompanyRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("creating company", err)
		}
		if co == nil {
			return fmt.Errorf("creating company: server returned no company")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), co,
			"Company created (ID: %d, Name: %s)\n", co.Id, co.Name)
	},
}

func patchCompany(cmd *cobra.Command, id int32, body pidginhost.PatchedCompanyRequest) (*pidginhost.Company, error) {
	flags := cmd.Flags()
	if body.Address == nil || (flags.Changed("country") && flags.Changed("address")) {
		c, err := client.New()
		if err != nil {
			return nil, err
		}
		co, _, err := c.AccountAPI.AccountCompaniesPartialUpdate(cmd.Context(), id).PatchedCompanyRequest(body).Execute()
		return co, err
	}

	// The SDK requires country (and in newer versions street) even on
	// PATCH. Replaying a previous GET can overwrite a concurrent change
	// and trigger unrelated VAT checks. Omit unrequested fields instead.
	fields, err := body.ToMap()
	if err != nil {
		return nil, err
	}
	address, err := body.Address.ToMap()
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"country", "address"} {
		if !flags.Changed(name) {
			delete(address, name)
		}
	}
	fields["address"] = address
	var co *pidginhost.Company
	err = client.RawPatch(cmd.Context(), fmt.Sprintf("/api/account/companies/%d/", id), fields, &co)
	return co, err
}

var companyUpdateCmd = &cobra.Command{
	Use:   "update <id>",
	Short: "Change a company's details",
	Long: "Change a company's details. Only the flags you pass are changed. Pass an empty\n" +
		"value to clear a text field.\n\n" +
		"A new country or VAT ID recalculates VAT on the services invoiced to the\n" +
		"company, so the command asks first.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		flags := cmd.Flags()
		body := pidginhost.PatchedCompanyRequest{
			Name:         cmdutil.GivenString(flags, "name"),
			CifVat:       givenVAT(flags),
			Reg:          cmdutil.GivenString(flags, "reg"),
			Iban:         cmdutil.GivenString(flags, "iban"),
			Bank:         cmdutil.GivenString(flags, "bank"),
			ContactName:  cmdutil.GivenString(flags, "contact-name"),
			ContactEmail: cmdutil.GivenString(flags, "contact-email"),
		}
		withAddress := addressGiven(flags)
		if !withAddress && body == (pidginhost.PatchedCompanyRequest{}) {
			return fmt.Errorf("nothing to update: pass at least one field flag")
		}
		if (flags.Changed("country") || flags.Changed("cif-vat")) && !cmdutil.Force(cmd) &&
			!confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
				fmt.Sprintf("Change the country or VAT ID of company %d? VAT is recalculated on every service invoiced to it.", id)) {
			return nil
		}
		if withAddress {
			body.Address = addressRequest(flags)
		}
		co, err := patchCompany(cmd, id, body)
		if err != nil {
			return cmdutil.APIError("updating company", err)
		}
		if err := checkCompany("updating company", co, id); err != nil {
			return err
		}
		if withAddress {
			if co.Address == nil {
				return fmt.Errorf("updating company: server returned no address")
			}
			if body.Address.RegionFk.IsSet() && !reflect.DeepEqual(body.Address.RegionFk, co.Address.RegionFk) {
				return fmt.Errorf("updating company: region ID was not saved")
			}
			if body.Address.LocalityFk.IsSet() && !reflect.DeepEqual(body.Address.LocalityFk, co.Address.LocalityFk) {
				return fmt.Errorf("updating company: locality ID was not saved")
			}
		}
		stored := []storedField{
			{"name", body.Name, co.Name},
			{"cif-vat", body.CifVat, co.GetCifVat()},
			{"reg", body.Reg, co.GetReg()},
			{"iban", body.Iban, co.GetIban()},
			{"bank", body.Bank, co.GetBank()},
			{"contact-name", body.ContactName, co.GetContactName()},
			{"contact-email", body.ContactEmail, co.GetContactEmail()},
			{"city", cmdutil.GivenString(flags, "city"), co.Address.GetCity()},
			{"region", cmdutil.GivenString(flags, "region"), co.Address.GetRegion()},
			{"zipcode", cmdutil.GivenString(flags, "zipcode"), co.Address.GetZipcode()},
			{"address", cmdutil.GivenString(flags, "address"), co.Address.GetAddress()},
		}
		if flags.Changed("country") {
			country := string(body.Address.Country)
			stored = append(stored, storedField{"country", &country, string(co.Address.GetCountry())})
		}
		if err := checkStored("updating company", stored...); err != nil {
			return err
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), co, "Company %d updated.\n", co.Id)
	},
}

var companyDeleteCmd = &cobra.Command{
	Use:     "delete <id>",
	Aliases: []string{"rm"},
	Short:   "Delete a company",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Delete company %d? Services invoiced to it are not moved to another company.", id)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		if _, err := c.AccountAPI.AccountCompaniesDestroy(cmd.Context(), id).Execute(); err != nil {
			return cmdutil.APIError("deleting company", err)
		}
		cmd.Printf("Company %d deleted.\n", id)
		return nil
	},
}

func init() {
	companyFlags(companyCreateCmd)
	companyCreateCmd.MarkFlagRequired("name")
	companyCreateCmd.MarkFlagRequired("country")
	companyCreateCmd.MarkFlagRequired("address")

	companyFlags(companyUpdateCmd)
	companyUpdateCmd.Flags().Bool("clear-region-ids", false, "Remove the county and locality IDs, for an address outside Romania")
	companyUpdateCmd.MarkFlagsMutuallyExclusive("clear-region-ids", "region-id")
	companyUpdateCmd.MarkFlagsMutuallyExclusive("clear-region-ids", "locality-id")

	companyCmd.AddCommand(companyGetCmd, companyCreateCmd, companyUpdateCmd, companyDeleteCmd)
}
