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
	Short: "List domains registered elsewhere and the nameservers they need",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client.New()
		if err != nil {
			return err
		}
		domains, _, err := c.FreednsAPI.FreednsDnsExternalDomainsList(cmd.Context()).Execute()
		if err != nil {
			return cmdutil.APIError("listing external domains", err)
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), domains, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "DOMAIN", "STATUS", "NAMESERVERS", "ENDS AT")
			for _, d := range domains {
				output.PrintRow(tw, d.Domain, d.Status, strings.Join(d.Nameservers, ", "), output.Pstr(d.EndsAt.Get()))
			}
			tw.Flush()
		})
	},
}

var externalIP string

var externalAddCmd = &cobra.Command{
	Use:   "add <domain>",
	Short: "Add a domain registered elsewhere",
	Long: `Add a domain registered elsewhere and show the two nameservers it needs.

Set them at the domain's registrar. The zone is created once the registry shows
them. If the domain already has a website or email, publish the TXT record first
and change the nameservers after you copied your records.

Run it again to see the same request. Manage the records with --source external.`,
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
	fmt.Fprintln(w, "\nSet these nameservers at the registrar, instead of all the others:")
	for _, nameserver := range d.Nameservers {
		fmt.Fprintf(w, "  %s\n", nameserver)
	}
	if name, value := d.TxtName.Get(), d.TxtValue.Get(); name != nil && value != nil {
		fmt.Fprintf(w, "\nIf the domain already has a website or email, publish this TXT record first:\n  %s  %s\n", *name, *value)
	}
	if ends := d.EndsAt.Get(); ends != nil {
		fmt.Fprintf(w, "\nThis request ends at %s.\n", *ends)
	}
}

var externalRemoveCmd = &cobra.Command{
	Use:   "remove <domain>",
	Short: "Remove a domain registered elsewhere, with its zone, or cancel its request",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf("Remove %s from FreeDNS and delete its DNS records?", args[0])) {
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
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp, "%s\n", resp.Message)
	},
}

func init() {
	externalAddCmd.Flags().StringVar(&externalIP, "ip", "", "IPv4 address for the first records (default: start with an empty zone)")

	externalCmd.AddCommand(externalListCmd, externalAddCmd, externalRemoveCmd)
	Cmd.AddCommand(externalCmd)
}
