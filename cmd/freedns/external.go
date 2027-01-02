package freedns

import (
	"fmt"
	"io"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var externalCmd = &cobra.Command{
	Use:   "external",
	Short: "Use FreeDNS for domains registered elsewhere",
	Args:  cobra.NoArgs,
}

var externalListCmd = &cobra.Command{
	Use:   "list",
	Short: "Show external domains, nameservers, proof records and deadlines",
	Long: `Check existing requests and domains registered elsewhere.

While waiting_for_proof, the request expires at the deadline. For a domain
with working DNS, publish the TXT record at your current DNS provider first.
Once the status is waiting_for_nameservers, copy your records to FreeDNS and
set the listed nameservers at your registrar. If the registry still does not
show them at the deadline, FreeDNS removes the domain and its zone.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		domains, _, err := c.FreednsAPI.FreednsDnsExternalDomainsList(cmd.Context()).Execute()
		if err != nil {
			return cmdutil.APIError("listing external domains", err)
		}
		if domains == nil {
			return fmt.Errorf("listing external domains: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), domains, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "DOMAIN", "STATUS", "NAMESERVERS", "DEADLINE")
			for _, d := range domains {
				output.PrintRow(tw, d.Domain, d.Status, strings.Join(d.Nameservers, ", "), externalDeadline(d))
			}
			// Keep long TXT values out of the status table.
			showHeader := true
			for _, d := range domains {
				if proof := externalProof(d); proof != "" {
					if showHeader {
						fmt.Fprintln(tw)
						output.PrintRow(tw, "DOMAIN", "TXT RECORD FOR PROOF OF CONTROL")
						showHeader = false
					}
					output.PrintRow(tw, d.Domain, proof)
				}
			}
			tw.Flush()
		})
	},
}

func externalDeadline(d pidginhost.ExternalDomain) string {
	ends := d.EndsAt.Get()
	if ends == nil {
		return "<none>"
	}
	switch d.Status {
	case pidginhost.EXTERNALDOMAINSTATUSENUM_WAITING_FOR_PROOF:
		return "request expires " + *ends
	case pidginhost.EXTERNALDOMAINSTATUSENUM_WAITING_FOR_NAMESERVERS:
		return "zone removed " + *ends
	default:
		return *ends
	}
}

func externalProof(d pidginhost.ExternalDomain) string {
	name, value := d.TxtName.Get(), d.TxtValue.Get()
	if d.Status != pidginhost.EXTERNALDOMAINSTATUSENUM_WAITING_FOR_PROOF ||
		name == nil || value == nil || *name == "" || *value == "" {
		return ""
	}
	return *name + "  TXT  " + *value
}

var externalIP string

var externalAddCmd = &cobra.Command{
	Use:   "add <domain>",
	Short: "Add a domain registered elsewhere",
	Long: `Add a domain registered elsewhere to FreeDNS.

If the domain already has working DNS, publish the TXT record first. Wait for
FreeDNS to create the zone, then copy your records with --source external
before changing nameservers. Otherwise, set the nameservers at the registrar
to prove control. If the status is contact_support, contact support first.

Use "phctl freedns external list" to check an existing request. Adding the same
domain again keeps its open request, but replaces the address given with --ip.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewAddExternalDomainRequest(args[0])
		if externalIP != "" {
			body.SetIp(externalIP)
		}
		resp, _, err := c.FreednsAPI.FreednsDnsAddDomainCreate(cmd.Context()).AddExternalDomainRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("adding external domain", err)
		}
		if resp == nil {
			return fmt.Errorf("adding external domain: server returned no response")
		}
		// Not compared with the argument: the API returns the ASCII name, also for a pasted URL.
		if resp.Domain == "" {
			return fmt.Errorf("adding external domain: server returned no domain")
		}
		if resp.Status == pidginhost.EXTERNALDOMAINSTATUSENUM_WAITING_FOR_PROOF {
			if len(resp.Nameservers) == 0 {
				return fmt.Errorf("adding external domain: server returned no nameservers")
			}
			for _, ns := range resp.Nameservers {
				if strings.TrimSpace(ns) == "" {
					return fmt.Errorf("adding external domain: server returned a blank nameserver")
				}
			}
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp, func(w io.Writer) {
			printExternal(w, resp)
		})
	},
}

func printExternal(w io.Writer, d *pidginhost.ExternalDomain) {
	fmt.Fprintf(w, "%s: %s\n", d.Domain, d.Status)
	if d.Status == pidginhost.EXTERNALDOMAINSTATUSENUM_CONTACT_SUPPORT {
		fmt.Fprintln(w, "Contact support to finish adding this domain.")
		return
	}
	if proof := externalProof(*d); proof != "" {
		fmt.Fprintln(w, "\nIf the domain has working DNS, publish this record at your current DNS provider first:")
		fmt.Fprintf(w, "  %s\n", proof)
		fmt.Fprintln(w, "Wait for FreeDNS to create the zone, then copy your records before changing nameservers.")
	}
	fmt.Fprintln(w, "\nSet these nameservers at the registrar, instead of all the others:")
	for _, nameserver := range d.Nameservers {
		fmt.Fprintf(w, "  %s\n", nameserver)
	}
	if ends := d.EndsAt.Get(); ends != nil {
		fmt.Fprintf(w, "\nThis request ends at %s.\n", *ends)
	}
	fmt.Fprintln(w, "Check the request with \"phctl freedns external list\".")
}

var externalRemoveCmd = &cobra.Command{
	Use:   "remove <domain>",
	Short: "Remove a domain registered elsewhere, with its zone, or cancel its request",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Remove %q from FreeDNS? This cancels a pending request or deletes the zone and all its DNS records.", args[0])) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewRemoveExternalDomainRequest(args[0])
		resp, _, err := c.FreednsAPI.FreednsDnsRemoveDomainCreate(cmd.Context()).RemoveExternalDomainRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("removing external domain", err)
		}
		if resp == nil {
			return fmt.Errorf("removing external domain: server returned no response")
		}
		if strings.TrimSpace(resp.Message) == "" {
			return fmt.Errorf("removing external domain: server returned no confirmation")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp, "%s\n", resp.Message)
	},
}

func init() {
	externalAddCmd.Flags().StringVar(&externalIP, "ip", "", "IPv4 address for the first records (default: start with an empty zone)")

	externalCmd.AddCommand(externalListCmd, externalAddCmd, externalRemoveCmd)
	Cmd.AddCommand(externalCmd)
}
