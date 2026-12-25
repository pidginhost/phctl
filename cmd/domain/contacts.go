package domain

import (
	"errors"
	"fmt"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var registrantUpdateCmd = &cobra.Command{
	Use:   "update <id>",
	Short: "Change a saved registrant",
	Long: "Change a saved registrant. Only the given fields are sent. An empty --company, --cif-cnp or\n" +
		"--reg-com clears the field. With --country RO also give --cif-cnp.\n\n" +
		"Domains keep their contacts until \"phctl domain contacts\" applies the registrant to them.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var body pidginhost.PatchedDomainRegistrantRequest
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		var saved pidginhost.DomainRegistrant
		fields := []struct {
			name string
			set  func(string)
			get  func() string
		}{
			{"first-name", body.SetFirstName, saved.GetFirstName},
			{"last-name", body.SetLastName, saved.GetLastName},
			{"company", body.SetCompany, saved.GetCompany},
			{"address", body.SetAddress, saved.GetAddress},
			{"city", body.SetCity, saved.GetCity},
			{"region", body.SetRegion, saved.GetRegion},
			{"postal-code", body.SetPostalCode, saved.GetPostalCode},
			{"country", func(v string) { body.SetCountry(pidginhost.CountryEnum(v)) }, func() string { return string(saved.Country) }},
			{"email", body.SetEmail, saved.GetEmail},
			{"phone", body.SetPhone, saved.GetPhone},
			{"cif-cnp", body.SetCifCnp, saved.GetCifCnp},
			{"reg-com", body.SetRegCom, saved.GetRegCom},
		}
		changed := false
		for _, field := range fields {
			if value := cmdutil.GivenString(cmd.Flags(), field.name); value != nil {
				field.set(*value)
				changed = true
			}
		}
		if !changed {
			return errors.New("nothing to change, give at least one field")
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		resp, _, err := c.DomainAPI.DomainRegistrantsPartialUpdate(cmd.Context(), args[0]).PatchedDomainRegistrantRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("updating registrant", err)
		}
		if resp == nil {
			return fmt.Errorf("updating registrant: server returned no response")
		}
		if resp.Id != id {
			return fmt.Errorf("updating registrant %d: server returned registrant %d", id, resp.Id)
		}
		saved = *resp
		for _, field := range fields {
			// With both fields present the API rewrites the phone in national format.
			if field.name == "phone" && body.Country != nil {
				continue
			}
			if value := cmdutil.GivenString(cmd.Flags(), field.name); value != nil && strings.TrimSpace(*value) != field.get() {
				return fmt.Errorf("updating registrant %d: --%s was not saved", id, field.name)
			}
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Registrant updated (ID: %d, %s %s)\n", resp.Id, resp.FirstName, resp.LastName)
	},
}

var (
	contactsType       string
	contactsRegistrant int32
)

var domainContactsCmd = &cobra.Command{
	Use:   "contacts <domain>",
	Short: "Replace a contact of a domain with a saved registrant",
	Long: "Replace a contact of a domain with a saved registrant. A new email address takes effect only\n" +
		"after it is confirmed from the old address.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		role := pidginhost.ContactTypeEnum(contactsType)
		if !role.IsValid() {
			return errors.New("--contact-type must be registrant, admin, tech or billing")
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Replace the %s contact of %s at the registrar with registrant %d?", role, args[0], contactsRegistrant)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		body := pidginhost.ContactsUpdateRequest{ContactType: role, RegistrantId: contactsRegistrant}
		resp, _, err := c.DomainAPI.DomainDomainContactsCreate(cmd.Context(), args[0]).ContactsUpdateRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("updating contacts", err)
		}
		if resp == nil {
			return fmt.Errorf("updating contacts: server returned no response")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp, "%s\n", resp.Message)
	},
}

func init() {
	flags := registrantUpdateCmd.Flags()
	flags.String("first-name", "", "First name")
	flags.String("last-name", "", "Last name")
	flags.String("company", "", "Company name")
	flags.String("address", "", "Address")
	flags.String("city", "", "City")
	flags.String("region", "", "Region")
	flags.String("postal-code", "", "Postal code")
	flags.String("country", "", "Country code, e.g. RO")
	flags.String("email", "", "Email")
	flags.String("phone", "", "Phone")
	flags.String("cif-cnp", "", "Fiscal code or personal number")
	flags.String("reg-com", "", "Trade register number")
	registrantCmd.AddCommand(registrantUpdateCmd)

	domainContactsCmd.Flags().StringVar(&contactsType, "contact-type", "", "Contact to replace: registrant, admin, tech or billing (required)")
	domainContactsCmd.MarkFlagRequired("contact-type")
	domainContactsCmd.Flags().Int32Var(&contactsRegistrant, "registrant-id", 0, "Saved registrant to use (required)")
	domainContactsCmd.MarkFlagRequired("registrant-id")
	Cmd.AddCommand(domainContactsCmd)
}
