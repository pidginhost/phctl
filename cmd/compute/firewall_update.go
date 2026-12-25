package compute

import (
	"fmt"
	"io"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var firewallRenameCmd = &cobra.Command{
	Use:   "rename <id> <name>",
	Short: "Rename a firewall rule set",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		body := pidginhost.PatchedFirewallRulesSetRequest{Name: &args[1]}
		fw, _, err := c.CloudAPI.CloudFirewallRulesSetPartialUpdate(cmd.Context(), id).PatchedFirewallRulesSetRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("renaming firewall", err)
		}
		if fw == nil {
			return fmt.Errorf("renaming firewall: server returned no response")
		}
		if err := checkApplied("renaming firewall", body, fw, "name"); err != nil {
			return err
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), fw,
			"Firewall rule set %d renamed to %s.\n", fw.Id, fw.Name)
	},
}

var ruleGetCmd = &cobra.Command{
	Use:   "get <ruleset-id> <rule-id>",
	Short: "Get one rule of a firewall rule set",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if _, err := parseIDs(args); err != nil {
			return err
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		// The SDK takes the rule ID first, not in path order.
		r, _, err := c.CloudAPI.CloudFirewallRulesSetRulesRetrieve(cmd.Context(), args[1], args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("getting rule", err)
		}
		if r == nil {
			return fmt.Errorf("getting rule: server returned no response")
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), r, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", r.Id)
			output.PrintRow(tw, "Direction:", r.Direction)
			output.PrintRow(tw, "Action:", r.Action)
			output.PrintRow(tw, "Protocol:", output.Pstr(r.Protocol))
			output.PrintRow(tw, "Source:", output.Pstr(r.Source))
			output.PrintRow(tw, "Source Ports:", output.Pstr(r.Sport))
			output.PrintRow(tw, "Destination:", output.Pstr(r.Destination))
			output.PrintRow(tw, "Destination Ports:", output.Pstr(r.Dport))
			output.PrintRow(tw, "Position:", output.Pstr(r.Position))
			output.PrintRow(tw, "Enabled:", output.Pstr(r.Enabled))
			if r.HasError {
				output.PrintRow(tw, "Error:", r.ErrorMessage)
			}
			tw.Flush()
		})
	},
}

var ruleUpdateCmd = &cobra.Command{
	Use:   "update <ruleset-id> <rule-id>",
	Short: "Change a rule of a firewall rule set",
	Long: `Change a rule of a firewall rule set. Only the options you pass change.

An empty --protocol, --source, --sport, --destination or --dport clears it, so
the rule matches any value there.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if _, err := parseIDs(args); err != nil {
			return err
		}
		flags := cmd.Flags()
		direction, err := givenChoice(flags, "direction", "in", "out")
		if err != nil {
			return err
		}
		action, err := givenChoice(flags, "action", "ACCEPT", "DROP", "REJECT")
		if err != nil {
			return err
		}
		body := pidginhost.PatchedFirewallRuleRequest{
			Direction:   (*pidginhost.FirewallRuleDirectionEnum)(direction),
			Action:      (*pidginhost.FwPolicyOutEnum)(action),
			Protocol:    cmdutil.GivenString(flags, "protocol"),
			Source:      cmdutil.GivenString(flags, "source"),
			Sport:       cmdutil.GivenString(flags, "sport"),
			Destination: cmdutil.GivenString(flags, "destination"),
			Dport:       cmdutil.GivenString(flags, "dport"),
			Enabled:     givenBool(flags, "enabled"),
			Position:    cmdutil.GivenInt32(flags, "position"),
		}
		if err := requireChange(body); err != nil {
			return err
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf(
			"Change rule %s of firewall rule set %s? It applies at once to every server that uses the set.", args[1], args[0])) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		r, _, err := c.CloudAPI.CloudFirewallRulesSetRulesPartialUpdate(cmd.Context(), args[1], args[0]).
			PatchedFirewallRuleRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("updating rule", err)
		}
		if r == nil {
			return fmt.Errorf("updating rule: server returned no response")
		}
		if err := checkApplied("updating rule", body, r, "protocol", "source", "sport", "destination", "dport"); err != nil {
			return err
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), r,
			"Rule %d updated (Direction: %s, Action: %s)\n", r.Id, r.Direction, r.Action)
	},
}

func init() {
	ruleUpdateCmd.Flags().String("direction", "", "Direction: in or out")
	ruleUpdateCmd.Flags().String("action", "", "Action: ACCEPT, DROP or REJECT")
	ruleUpdateCmd.Flags().String("protocol", "", "Protocol (tcp, udp, icmp, etc.)")
	ruleUpdateCmd.Flags().String("source", "", "Source IP/range/list")
	ruleUpdateCmd.Flags().String("sport", "", "Source port(s)")
	ruleUpdateCmd.Flags().String("destination", "", "Destination IP/range/list")
	ruleUpdateCmd.Flags().String("dport", "", "Destination port(s)")
	for _, cmd := range []*cobra.Command{ruleCreateCmd, ruleUpdateCmd} {
		cmd.Flags().Bool("enabled", true, "Whether the rule is active")
		cmd.Flags().Int32("position", 0, "Place in the set; lower positions come first")
	}

	ruleCmd.AddCommand(ruleGetCmd)
	ruleCmd.AddCommand(ruleUpdateCmd)
	firewallCmd.AddCommand(firewallRenameCmd)
}
