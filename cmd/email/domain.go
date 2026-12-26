package email

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var domainCmd = &cobra.Command{
	Use:     "domain",
	Aliases: []string{"domains"},
	Short:   "Manage sending domains",
	Args:    cobra.NoArgs,
}

func printDomain(cmd *cobra.Command, d *pidginhost.SendingDomain) error {
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), d, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "ID:", d.Id)
		output.PrintRow(tw, "Name:", d.Name)
		output.PrintRow(tw, "Status:", d.Status)
		output.PrintRow(tw, "DNS source:", d.DnsSource)
		output.PrintRow(tw, "Inbound mail:", d.UseInbound)
		output.PrintRow(tw, "DKIM selector:", d.DkimSelector)
		output.PrintRow(tw, "DKIM record:", d.DkimRecord)
		output.PrintRow(tw, "SPF record:", d.SpfRecord)
		output.PrintRow(tw, "DMARC record:", d.DmarcRecord)
		output.PrintRow(tw, "Verified:", output.Pstr(d.VerifiedAt.Get()))
		output.PrintRow(tw, "Last check:", output.Pstr(d.LastCheckAt.Get()))
		output.PrintRow(tw, "Last check errors:", d.LastCheckErrors)
		tw.Flush()
	})
}

var domainListCmd = &cobra.Command{
	Use:   "list",
	Short: "List sending domains",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		api, err := newAPI()
		if err != nil {
			return err
		}
		service := given(cmd, "service", cmd.Flags().GetInt32)
		domains, err := fetchAll("listing sending domains",
			func(page int32) (*pidginhost.PaginatedSendingDomainList, *http.Response, error) {
				if service != nil {
					return api.EmailServicesDomainsList(cmd.Context(), *service).Page(page).Execute()
				}
				return api.EmailDomainsList(cmd.Context()).Page(page).Execute()
			})
		if err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), domains, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "NAME", "STATUS", "DNS SOURCE", "INBOUND", "VERIFIED")
			for _, d := range domains {
				output.PrintRow(tw, d.Id, d.Name, d.Status, d.DnsSource, d.UseInbound, output.Pstr(d.VerifiedAt.Get()))
			}
			tw.Flush()
		})
	},
}

var domainGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get a sending domain with its DNS records",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		d, err := callOn(cmd, args[0], "getting sending domain", "",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.SendingDomain, *http.Response, error) {
				return api.EmailDomainsRetrieve(ctx, id).Execute()
			})
		if err != nil {
			return err
		}
		return printDomain(cmd, d)
	},
}

var domainAddCmd = &cobra.Command{
	Use:     "add",
	Aliases: []string{"create"},
	Short:   "Add a sending domain to an email service",
	Long: `Add a sending domain to an email service.

--dns-source says who publishes the DNS records:
  manual            you do, with the DKIM, SPF and DMARC records this command prints
  freedns_internal  FreeDNS, in the zone of a domain registered here (--managed-domain)
  freedns_external  FreeDNS, in the zone of an external domain (--managed-external-domain)

A domain with manual DNS also needs a return-path CNAME record, and an MX record
for inbound mail. The API does not report these two: take them from the panel.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		flags := cmd.Flags()
		service, _ := flags.GetInt32("service")
		name, _ := flags.GetString("name")
		value, _ := flags.GetString("dns-source")
		source, err := pidginhost.NewDnsSourceEnumFromValue(value)
		if err != nil {
			return fmt.Errorf("--dns-source: %w", err)
		}
		body := pidginhost.DomainAddRequest{
			Name: name, DnsSource: *source, UseInbound: given(cmd, "use-inbound", flags.GetBool),
		}
		if id := given(cmd, "managed-domain", flags.GetInt32); id != nil {
			body.SetManagedDomain(*id)
		}
		if id := given(cmd, "managed-external-domain", flags.GetInt32); id != nil {
			body.SetManagedExternalDomain(*id)
		}
		if *source == pidginhost.DNSSOURCEENUM_MANUAL {
			// The API drops the zone silently and publishes nothing.
			if body.ManagedDomain.IsSet() || body.ManagedExternalDomain.IsSet() {
				return errors.New("--managed-domain and --managed-external-domain do not apply to --dns-source manual")
			}
		} else {
			switch *source {
			case pidginhost.DNSSOURCEENUM_FREEDNS_INTERNAL:
				if body.GetManagedDomain() <= 0 || body.ManagedExternalDomain.IsSet() {
					return errors.New("freedns_internal requires a positive --managed-domain and no --managed-external-domain")
				}
			case pidginhost.DNSSOURCEENUM_FREEDNS_EXTERNAL:
				if body.GetManagedExternalDomain() <= 0 || body.ManagedDomain.IsSet() {
					return errors.New("freedns_external requires a positive --managed-external-domain and no --managed-domain")
				}
			}
			prompt := fmt.Sprintf("Publish mail records for %s in its FreeDNS zone? Its current SPF and DMARC records are replaced.", name)
			if body.GetUseInbound() {
				prompt += " An MX record is added, so mail for the domain can start arriving here."
			}
			if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), prompt) {
				return nil
			}
		}
		api, err := newAPI()
		if err != nil {
			return err
		}
		d, _, err := api.EmailServicesDomainsCreate(cmd.Context(), service).DomainAddRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("adding sending domain", err)
		}
		if d == nil {
			return fmt.Errorf("adding sending domain: server returned no domain")
		}
		if !cmdutil.MatchesDNSName(name, d.Name) {
			return fmt.Errorf("adding sending domain: server returned domain %d with name %q", d.Id, d.Name)
		}
		if d.DnsSource != *source || d.UseInbound != body.GetUseInbound() {
			return fmt.Errorf("adding sending domain: domain %d was added with DNS source %s and inbound mail %t",
				d.Id, d.DnsSource, d.UseInbound)
		}
		return printDomain(cmd, d)
	},
}

var domainVerifyCmd = &cobra.Command{
	Use:   "verify <id>",
	Short: "Check the DNS records of a sending domain",
	Long: `Check the DNS records of a sending domain.

The check runs in the background. See its result with 'email domain get'.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		d, err := callOn(cmd, args[0], "verifying sending domain", "",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.SendingDomain, *http.Response, error) {
				return api.EmailDomainsVerifyCreate(ctx, id).Execute()
			})
		if err != nil {
			return err
		}
		if d.Status != pidginhost.SENDINGDOMAINSTATUSENUM_VERIFYING && d.Status != pidginhost.SENDINGDOMAINSTATUSENUM_VERIFIED {
			return fmt.Errorf("verifying sending domain %d: no check was started, the domain is %s", d.Id, d.Status)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), d,
			"Sending domain %d is %s.\n", d.Id, d.Status)
	},
}

var domainRotateDKIMCmd = &cobra.Command{
	Use:   "rotate-dkim <id>",
	Short: "Issue a new DKIM key for a sending domain",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		d, err := callOn(cmd, args[0], "rotating the DKIM key of sending domain",
			"Issue a new DKIM key for sending domain %d? With manual DNS you must publish the new record yourself.",
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.SendingDomain, *http.Response, error) {
				return api.EmailDomainsRotateDkimCreate(ctx, id).Execute()
			})
		if err != nil || d == nil {
			return err
		}
		return printDomain(cmd, d)
	},
}

var domainInboundCmd = &cobra.Command{
	Use:   "inbound <id>",
	Short: "Turn inbound mail on or off for a sending domain",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		enable, _ := cmd.Flags().GetBool("enable")
		disable, _ := cmd.Flags().GetBool("disable")
		if enable == disable {
			return errors.New("pass exactly one of --enable or --disable")
		}
		prompt := "Turn on inbound mail for sending domain %d? With FreeDNS an MX record is added, so mail for the domain can start arriving here."
		if disable {
			prompt = "Turn off inbound mail for sending domain %d? Its inbound routes cannot be changed while it is off. A published MX record stays."
		}
		d, err := callOn(cmd, args[0], "changing inbound mail of sending domain", prompt,
			func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*pidginhost.SendingDomain, *http.Response, error) {
				return api.EmailDomainsToggleInboundCreate(ctx, id).
					ToggleInboundRequest(pidginhost.ToggleInboundRequest{Enable: &enable}).Execute()
			})
		if err != nil || d == nil {
			return err
		}
		state := "disabled"
		if d.UseInbound {
			state = "enabled"
		}
		if d.UseInbound != enable {
			return fmt.Errorf("changing inbound mail of sending domain %d: it is still %s", d.Id, state)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), d,
			"Inbound mail for sending domain %d is %s.\n", d.Id, state)
	},
}

func init() {
	domainListCmd.Flags().Int32("service", 0, "Only this email service ID")

	domainAddCmd.Flags().Int32("service", 0, "Email service ID (required)")
	domainAddCmd.Flags().String("name", "", "Domain name (required)")
	domainAddCmd.Flags().String("dns-source", "", "Who publishes the records: manual, freedns_internal or freedns_external (required)")
	domainAddCmd.Flags().Int32("managed-domain", 0, "ID of the registered domain whose FreeDNS zone to use")
	domainAddCmd.Flags().Int32("managed-external-domain", 0, "ID of the external domain whose FreeDNS zone to use")
	domainAddCmd.Flags().Bool("use-inbound", false, "Receive mail for the domain too")
	for _, name := range []string{"service", "name", "dns-source"} {
		_ = domainAddCmd.MarkFlagRequired(name)
	}

	domainInboundCmd.Flags().Bool("enable", false, "Turn inbound mail on")
	domainInboundCmd.Flags().Bool("disable", false, "Turn inbound mail off")

	domainCmd.AddCommand(domainListCmd)
	domainCmd.AddCommand(domainGetCmd)
	domainCmd.AddCommand(domainAddCmd)
	domainCmd.AddCommand(domainVerifyCmd)
	domainCmd.AddCommand(domainRotateDKIMCmd)
	domainCmd.AddCommand(domainInboundCmd)
}
