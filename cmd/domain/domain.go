package domain

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var Cmd = &cobra.Command{
	Use:     "domain",
	Aliases: []string{"dns"},
	Short:   "Manage domains, registrants, and TLDs",
	Args:    cobra.NoArgs,
}

// --- Domain CRUD ---

var domainListStatusGroup string

var domainListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all domains",
	RunE: func(cmd *cobra.Command, args []string) error {
		var filter string
		if domainListStatusGroup != "" {
			filter = "&status_group=" + url.QueryEscape(domainListStatusGroup)
		}
		domains, err := cmdutil.FetchAll(func(page int32) ([]client.RawDomain, bool, error) {
			var resp client.PaginatedResponse[client.RawDomain]
			err := client.RawGet(cmd.Context(), fmt.Sprintf("/api/domain/domain/?page=%d%s", page, filter), &resp)
			return resp.Results, resp.Next != nil, err
		})
		if err != nil {
			return cmdutil.APIError("listing domains", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, domains, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "DOMAIN", "TLD", "EXPIRATION", "STATUS")
			for _, d := range domains {
				output.PrintRow(tw, d.Id, d.Domain, d.Tld.Tld, d.ExpirationDate, d.ServiceStatus)
			}
			tw.Flush()
		})
	},
}

var domainGetCmd = &cobra.Command{
	Use:   "get <domain>",
	Short: "Get domain details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var d client.RawDomain
		if err := client.RawGet(cmd.Context(), fmt.Sprintf("/api/domain/domain/%s/", args[0]), &d); err != nil {
			return cmdutil.APIError("getting domain", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, d, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", d.Id)
			output.PrintRow(tw, "Domain:", d.Domain)
			output.PrintRow(tw, "TLD:", d.Tld.Tld)
			output.PrintRow(tw, "IDNA Name:", d.IdnaName)
			output.PrintRow(tw, "Nameservers:", output.Pstr(d.Nameservers))
			output.PrintRow(tw, "Expiration:", d.ExpirationDate)
			output.PrintRow(tw, "Status:", d.ServiceStatus)
			output.PrintRow(tw, "Max Renew Years:", d.MaxRenewYears)
			tw.Flush()
		})
	},
}

var (
	domainCreateNameservers string
	domainCreateYears       int32
	domainCreateRegistrant  int32
)

var domainCreateCmd = &cobra.Command{
	Use:   "create <domain>",
	Short: "Register a new domain",
	Long: "Register a new domain. The price is taken from the account funds. The saved registrant\n" +
		"becomes the owner, technical, admin and billing contact.\n\n" +
		"\"phctl domain registrant list\" shows the saved registrants and \"phctl domain tld catalog\"\n" +
		"shows the prices, allowed periods and default nameservers.\n\n" +
		"Example: phctl domain create example.ro --registrant-id 12 --nameservers ns1.example.com,ns2.example.com",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if domainCreateYears < 1 || domainCreateYears > 10 {
			return fmt.Errorf("--years must be between 1 and 10")
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Register domain %s for %d year(s)? The price is taken from your account funds.", args[0], domainCreateYears)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		contact, _, err := c.DomainAPI.DomainRegistrantsRetrieve(cmd.Context(), strconv.Itoa(int(domainCreateRegistrant))).Execute()
		if err != nil {
			return cmdutil.APIError("getting registrant", err)
		}
		if contact == nil {
			return fmt.Errorf("getting registrant: server returned no response")
		}
		if contact.Id != domainCreateRegistrant {
			return fmt.Errorf("getting registrant %d: server returned registrant %d", domainCreateRegistrant, contact.Id)
		}
		who := pidginhost.DomainRegistrantRequest{
			FirstName: contact.FirstName, LastName: contact.LastName, Company: contact.Company,
			Address: contact.Address, City: contact.City, Region: contact.Region,
			PostalCode: contact.PostalCode, Country: contact.Country,
			Email: contact.Email, Phone: contact.Phone, CifCnp: contact.CifCnp, RegCom: contact.RegCom,
		}
		body := pidginhost.DomainCreateRequest{
			Domain: args[0], Nameservers: domainCreateNameservers,
			Contact: who, Technical: who, Admin: who, Billing: who,
		}
		if cmd.Flags().Changed("years") {
			body.SetYears(domainCreateYears)
		}
		unclear := fmt.Sprintf("the domain may still be registered, check phctl domain get %s before retrying", args[0])
		resp, answer, err := c.DomainAPI.DomainDomainCreate(cmd.Context()).DomainCreateRequest(body).Execute()
		// A malformed 2xx can echo the registrant's personal details.
		if err != nil && (answer == nil || answer.StatusCode < 200 || answer.StatusCode >= 300) {
			// A 4xx explains itself, also when a registration is still pending.
			if answer != nil && answer.StatusCode >= 400 && answer.StatusCode < 500 {
				return cmdutil.APIError("registering domain", err)
			}
			return cmdutil.APIError("registering domain ("+unclear+")", err)
		}
		// The SDK also decodes XML, which bypasses the JSON model checks.
		if err != nil || answer == nil || answer.StatusCode != http.StatusCreated || resp == nil ||
			pidginhost.XmlCheck.MatchString(answer.Header.Get("Content-Type")) {
			return fmt.Errorf("registering domain: server returned no response, %s", unclear)
		}
		// Older servers return only the first label, without the TLD.
		label, _, _ := strings.Cut(strings.Trim(strings.TrimSpace(args[0]), "."), ".")
		if !cmdutil.MatchesDNSName(args[0], resp.Domain) && !cmdutil.MatchesDNSName(label, resp.Domain) {
			return fmt.Errorf("registering domain: no matching confirmation, %s", unclear)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Domain registered: %s\n", args[0])
	},
}

var domainCheckCmd = &cobra.Command{
	Use:   "check <domain>",
	Short: "Check domain availability",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewCheckAvailabilityRequest(args[0])
		resp, _, err := c.DomainAPI.DomainDomainCheckAvailabilityCreate(cmd.Context()).CheckAvailabilityRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("checking availability", err)
		}
		if resp == nil {
			return fmt.Errorf("checking availability: server returned no response")
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, resp, func(w io.Writer) {
			switch {
			case !resp.Supported:
				fmt.Fprintf(w, "%s is not supported.\n", args[0])
			case resp.Available:
				fmt.Fprintf(w, "%s is available.\n", args[0])
			default:
				fmt.Fprintf(w, "%s is not available.\n", args[0])
			}
		})
	},
}

var domainRenewYears int32

var domainRenewCmd = &cobra.Command{
	Use:   "renew <domain>",
	Short: "Renew a domain",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if domainRenewYears < 1 {
			return fmt.Errorf("--years must be positive")
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Renew domain %s for %d year(s)?", args[0], domainRenewYears)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewRenewDomainRequest(domainRenewYears)
		renewed, resp, err := c.DomainAPI.DomainDomainRenewCreate(cmd.Context(), args[0]).RenewDomainRequest(body).Execute()
		// Only the registrar's confirmation for this period confirms payment.
		if err != nil && resp != nil && resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return cmdutil.APIError("renewing domain", err)
		}
		if err != nil || resp == nil || resp.StatusCode != http.StatusOK || renewed == nil ||
			pidginhost.XmlCheck.MatchString(resp.Header.Get("Content-Type")) ||
			renewed.Status != fmt.Sprintf("Domain renewed for %d years successfully.", domainRenewYears) {
			unclear := fmt.Sprintf("renewing domain: no confirmation, check phctl domain get %s before retrying", args[0])
			if err != nil && (resp == nil || resp.StatusCode != http.StatusOK) {
				return cmdutil.APIError(unclear, err)
			}
			return errors.New(unclear)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), renewed,
			"Domain %s renewed for %d year(s).\n", args[0], domainRenewYears)
	},
}

var domainCancelCmd = &cobra.Command{
	Use:   "cancel <domain>",
	Short: "Cancel a domain",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Cancel domain %s?", args[0])) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		_, _, err = c.DomainAPI.DomainDomainCancelCreate(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("cancelling domain", err)
		}
		cmd.Printf("Domain %s cancelled.\n", args[0])
		return nil
	},
}

var transferAuthCode string

var domainTransferCmd = &cobra.Command{
	Use:   "transfer <domain>",
	Short: "Transfer a domain",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Transfer domain %s?", args[0])) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewTransferRoDomainRequest(args[0], transferAuthCode)
		result, resp, err := c.DomainAPI.DomainDomainTransferRoDomainCreate(cmd.Context()).TransferRoDomainRequest(body).Execute()
		// An unexpected success body may echo the transfer code.
		if err != nil && (resp == nil || resp.StatusCode < 200 || resp.StatusCode >= 300) {
			return cmdutil.APIError("transferring domain", err)
		}
		if err != nil || resp == nil || resp.StatusCode != http.StatusOK || result == nil ||
			pidginhost.XmlCheck.MatchString(resp.Header.Get("Content-Type")) {
			return fmt.Errorf("transferring domain: server returned no response")
		}
		if !result.Success {
			return fmt.Errorf("transferring domain: the registry did not accept the transfer of %s", args[0])
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), result,
			"Domain transfer initiated: %s\n", args[0])
	},
}

var nameserversValue string

var domainNameserversCmd = &cobra.Command{
	Use:   "nameservers <domain>",
	Short: "Update nameservers for a domain",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewNameserversUpdateRequest(strings.Split(nameserversValue, ","))
		_, _, err = c.DomainAPI.DomainDomainNameserversCreate(cmd.Context(), args[0]).NameserversUpdateRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("updating nameservers", err)
		}
		cmd.Printf("Nameservers updated for %s.\n", args[0])
		return nil
	},
}

// --- Glue / personal DNS ---

var (
	glueName string
	glueIP   string
	glueIP2  string
)

var domainGlueCmd = &cobra.Command{
	Use:     "glue",
	Aliases: []string{"personal-dns"},
	Short:   "Manage glue / personal-DNS records (child nameserver hosts)",
	Args:    cobra.NoArgs,
}

var domainGlueListCmd = &cobra.Command{
	Use:   "list <domain>",
	Short: "List glue records for a domain",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		glue, err := client.RawFetchAll[client.RawGlue](cmd.Context(), fmt.Sprintf("/api/domain/domain/%s/dns/", args[0]))
		if err != nil {
			return cmdutil.APIError("listing glue records", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, glue, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "NAME", "IP", "IP2")
			for _, g := range glue {
				output.PrintRow(tw, g.Name, g.Ip, g.Ip2)
			}
			tw.Flush()
		})
	},
}

var domainGlueSetCmd = &cobra.Command{
	Use:   "set <domain>",
	Short: "Create or update a glue record (child nameserver host)",
	Long: "Register a child nameserver host <name>.<domain> at the registry, " +
		"pointing at --ip (and optional --ip2). This must exist before another " +
		"domain can delegate its nameservers to it.\n\n" +
		"Example: phctl domain glue set example.ro --name ns1 --ip 203.0.113.10",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if glueName == "" || glueIP == "" {
			return fmt.Errorf("--name and --ip are required")
		}
		body := client.RawGlue{Name: glueName, Ip: glueIP, Ip2: glueIP2}
		var result client.RawGlue
		if err := client.RawPost(cmd.Context(), fmt.Sprintf("/api/domain/domain/%s/dns/", args[0]), body, &result); err != nil {
			return cmdutil.APIError("setting glue record", err)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), result,
			"Glue record %s.%s set.\n", result.Name, args[0])
	},
}

var domainGlueDeleteCmd = &cobra.Command{
	Use:   "delete <domain>",
	Short: "Delete a glue record (deregister the nameserver host)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if glueName == "" {
			return fmt.Errorf("--name is required")
		}
		if err := client.RawDelete(cmd.Context(), fmt.Sprintf("/api/domain/domain/%s/dns/%s/", args[0], glueName)); err != nil {
			return cmdutil.APIError("deleting glue record", err)
		}
		cmd.Printf("Glue record %s.%s deleted.\n", glueName, args[0])
		return nil
	},
}

// --- TLD ---

var tldCmd = &cobra.Command{
	Use:   "tld",
	Short: "List available TLDs",
	Args:  cobra.NoArgs,
}

var tldListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all available TLDs",
	RunE: func(cmd *cobra.Command, args []string) error {
		tlds, err := client.RawFetchAll[client.RawTLD](cmd.Context(), "/api/domain/tld/")
		if err != nil {
			return cmdutil.APIError("listing TLDs", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, tlds, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "TLD", "PRICE", "REGISTRAR")
			for _, t := range tlds {
				output.PrintRow(tw, t.Id, t.Tld, t.Price, t.Registrar)
			}
			tw.Flush()
		})
	},
}

// --- Registrants ---

var registrantCmd = &cobra.Command{
	Use:   "registrant",
	Short: "Manage domain registrants",
	Args:  cobra.NoArgs,
}

var registrantListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all registrants",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		registrants, err := cmdutil.FetchAll(func(page int32) ([]pidginhost.DomainRegistrant, bool, error) {
			resp, _, err := c.DomainAPI.DomainRegistrantsList(cmd.Context()).Page(page).Execute()
			if err != nil {
				return nil, false, err
			}
			if resp == nil {
				return nil, false, fmt.Errorf("server returned no response page")
			}
			return resp.Results, resp.Next.Get() != nil, nil
		})
		if err != nil {
			return cmdutil.APIError("listing registrants", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, registrants, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "FIRST NAME", "LAST NAME", "EMAIL", "COUNTRY", "CITY")
			for _, r := range registrants {
				output.PrintRow(tw, r.Id, r.FirstName, r.LastName, r.Email, r.Country, r.City)
			}
			tw.Flush()
		})
	},
}

var registrantGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get registrant details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		r, _, err := c.DomainAPI.DomainRegistrantsRetrieve(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("getting registrant", err)
		}
		if r == nil {
			return fmt.Errorf("getting registrant: server returned no response")
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, r, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", r.Id)
			output.PrintRow(tw, "Name:", r.FirstName+" "+r.LastName)
			output.PrintRow(tw, "Email:", r.Email)
			output.PrintRow(tw, "Phone:", r.Phone)
			output.PrintRow(tw, "Address:", r.Address)
			output.PrintRow(tw, "City:", r.City)
			output.PrintRow(tw, "Region:", r.Region)
			output.PrintRow(tw, "Postal Code:", r.PostalCode)
			output.PrintRow(tw, "Country:", r.Country)
			output.PrintRow(tw, "Company:", output.Pstr(r.Company.Get()))
			output.PrintRow(tw, "CIF/CNP:", output.Pstr(r.CifCnp.Get()))
			output.PrintRow(tw, "Reg. Com.:", output.Pstr(r.RegCom.Get()))
			tw.Flush()
		})
	},
}

var (
	regFirstName  string
	regLastName   string
	regEmail      string
	regPhone      string
	regAddress    string
	regCity       string
	regRegion     string
	regPostalCode string
	regCountry    string
	regCompany    string
	regCifCnp     string
	regRegCom     string
)

var registrantCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a registrant",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewDomainRegistrantRequest(
			regFirstName,
			regLastName,
			regAddress,
			regCity,
			regRegion,
			regPostalCode,
			pidginhost.CountryEnum(regCountry),
			regEmail,
			regPhone,
		)
		if cmd.Flags().Changed("company") {
			body.SetCompany(regCompany)
		}
		if cmd.Flags().Changed("cif-cnp") {
			body.SetCifCnp(regCifCnp)
		}
		if cmd.Flags().Changed("reg-com") {
			body.SetRegCom(regRegCom)
		}
		resp, _, err := c.DomainAPI.DomainRegistrantsCreate(cmd.Context()).DomainRegistrantRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("creating registrant", err)
		}
		if resp == nil {
			return fmt.Errorf("creating registrant: server returned no response")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Registrant created (ID: %d, %s %s)\n", resp.Id, resp.FirstName, resp.LastName)
	},
}

var registrantDeleteCmd = &cobra.Command{
	Use:     "delete <id>",
	Aliases: []string{"rm"},
	Short:   "Delete a registrant",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Delete registrant %s?", args[0])) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		_, err = c.DomainAPI.DomainRegistrantsDestroy(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("deleting registrant", err)
		}
		cmd.Printf("Registrant %s deleted.\n", args[0])
		return nil
	},
}

func init() {
	domainListCmd.Flags().StringVar(&domainListStatusGroup, "status-group", "", "Only domains with this service status: current or closed")

	domainCreateCmd.Flags().StringVar(&domainCreateNameservers, "nameservers", "", "Comma-separated nameservers (2-5) (required)")
	domainCreateCmd.MarkFlagRequired("nameservers")
	domainCreateCmd.Flags().Int32Var(&domainCreateRegistrant, "registrant-id", 0, "Saved registrant to use for all contacts (required)")
	domainCreateCmd.MarkFlagRequired("registrant-id")
	domainCreateCmd.Flags().Int32Var(&domainCreateYears, "years", 1, "Registration period in years")

	domainRenewCmd.Flags().Int32Var(&domainRenewYears, "years", 1, "Renewal period in years")

	domainTransferCmd.Flags().StringVar(&transferAuthCode, "auth-code", "", "Domain transfer auth code (required)")
	domainTransferCmd.MarkFlagRequired("auth-code")

	domainNameserversCmd.Flags().StringVar(&nameserversValue, "nameservers", "", "Comma-separated nameservers (required)")
	domainNameserversCmd.MarkFlagRequired("nameservers")

	domainGlueSetCmd.Flags().StringVar(&glueName, "name", "", "Nameserver subdomain label, e.g. ns1 (required)")
	domainGlueSetCmd.Flags().StringVar(&glueIP, "ip", "", "IP address the nameserver resolves to (required)")
	domainGlueSetCmd.Flags().StringVar(&glueIP2, "ip2", "", "Optional second IP address")
	domainGlueSetCmd.MarkFlagRequired("name")
	domainGlueSetCmd.MarkFlagRequired("ip")
	domainGlueDeleteCmd.Flags().StringVar(&glueName, "name", "", "Nameserver subdomain label to delete (required)")
	domainGlueDeleteCmd.MarkFlagRequired("name")

	domainGlueCmd.AddCommand(domainGlueListCmd)
	domainGlueCmd.AddCommand(domainGlueSetCmd)
	domainGlueCmd.AddCommand(domainGlueDeleteCmd)

	registrantCreateCmd.Flags().StringVar(&regFirstName, "first-name", "", "First name (required)")
	registrantCreateCmd.Flags().StringVar(&regLastName, "last-name", "", "Last name (required)")
	registrantCreateCmd.Flags().StringVar(&regEmail, "email", "", "Email (required)")
	registrantCreateCmd.Flags().StringVar(&regPhone, "phone", "", "Phone (required)")
	registrantCreateCmd.Flags().StringVar(&regAddress, "address", "", "Address (required)")
	registrantCreateCmd.Flags().StringVar(&regCity, "city", "", "City (required)")
	registrantCreateCmd.Flags().StringVar(&regRegion, "region", "", "Region (required)")
	registrantCreateCmd.Flags().StringVar(&regPostalCode, "postal-code", "", "Postal code (required)")
	registrantCreateCmd.Flags().StringVar(&regCountry, "country", "", "Country code, e.g. RO (required)")
	registrantCreateCmd.MarkFlagRequired("first-name")
	registrantCreateCmd.MarkFlagRequired("last-name")
	registrantCreateCmd.MarkFlagRequired("email")
	registrantCreateCmd.MarkFlagRequired("phone")
	registrantCreateCmd.MarkFlagRequired("address")
	registrantCreateCmd.MarkFlagRequired("city")
	registrantCreateCmd.MarkFlagRequired("region")
	registrantCreateCmd.MarkFlagRequired("postal-code")
	registrantCreateCmd.MarkFlagRequired("country")
	registrantCreateCmd.Flags().StringVar(&regCompany, "company", "", "Company name")
	registrantCreateCmd.Flags().StringVar(&regCifCnp, "cif-cnp", "", "Fiscal code or personal number (required for Romania)")
	registrantCreateCmd.Flags().StringVar(&regRegCom, "reg-com", "", "Trade register number (required for Romanian companies)")

	tldCmd.AddCommand(tldListCmd)

	registrantCmd.AddCommand(registrantListCmd)
	registrantCmd.AddCommand(registrantGetCmd)
	registrantCmd.AddCommand(registrantCreateCmd)
	registrantCmd.AddCommand(registrantDeleteCmd)

	Cmd.AddCommand(domainListCmd)
	Cmd.AddCommand(domainGetCmd)
	Cmd.AddCommand(domainCreateCmd)
	Cmd.AddCommand(domainCheckCmd)
	Cmd.AddCommand(domainRenewCmd)
	Cmd.AddCommand(domainCancelCmd)
	Cmd.AddCommand(domainTransferCmd)
	Cmd.AddCommand(domainNameserversCmd)
	Cmd.AddCommand(domainGlueCmd)
	Cmd.AddCommand(tldCmd)
	Cmd.AddCommand(registrantCmd)
}
