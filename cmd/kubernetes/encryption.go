package kubernetes

import (
	"fmt"
	"io"
	"sort"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var encryptionCmd = &cobra.Command{
	Use:   "encryption",
	Short: "Manage WireGuard encryption of cluster traffic",
	Args:  cobra.NoArgs,
}

func printEncryption(w io.Writer, e *pidginhost.ClusterEncryption) {
	operation := "<none>"
	if op := e.Operation.Get(); op != nil {
		operation = fmt.Sprintf("%d (%s)", op.Id, op.Status)
	}
	tw := output.NewTabWriter(w)
	output.PrintRow(tw, "Mode:", e.Mode)
	output.PrintRow(tw, "Status:", e.Status)
	output.PrintRow(tw, "Reason:", e.Reason)
	output.PrintRow(tw, "Error:", e.Error)
	output.PrintRow(tw, "Changed:", output.Pstr(e.ChangedAt.Get()))
	output.PrintRow(tw, "Verified:", output.Pstr(e.VerifiedAt.Get()))
	output.PrintRow(tw, "Restart required:", e.RestartRequired)
	output.PrintRow(tw, "Restart checked:", output.Pstr(e.RestartCheckedAt.Get()))
	output.PrintRow(tw, "Pods to restart:", output.Pstr(e.StalePodCount.Get()))
	output.PrintRow(tw, "Latest operation:", operation)
	tw.Flush()
	if len(e.PerNode) == 0 {
		return
	}

	names := make([]string, 0, len(e.PerNode))
	for name := range e.PerNode {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Fprintln(w)
	nodes := output.NewTabWriter(w)
	output.PrintRow(nodes, "NODE", "MODE", "INTERFACE", "PORT", "PEERS", "MESSAGE")
	for _, name := range names {
		// The schema leaves the evidence untyped; a missing key prints <none>.
		node, _ := e.PerNode[name].(map[string]interface{})
		output.PrintRow(nodes, name, rrdField(node, "mode"), rrdField(node, "interface"),
			rrdField(node, "port"), rrdField(node, "peers"), rrdField(node, "agent_message"))
	}
	nodes.Flush()
}

var encryptionShowCmd = &cobra.Command{
	Use:   "show <cluster-id>",
	Short: "Show the encryption state and whether workloads need a restart",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := newClient()
		if err != nil {
			return err
		}
		e, _, err := c.KubernetesAPI.KubernetesClustersEncryptionRetrieve(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("getting encryption state", err)
		}
		if e == nil {
			return fmt.Errorf("getting encryption state of cluster %s: server returned no state", args[0])
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), e, func(w io.Writer) {
			printEncryption(w, e)
		})
	},
}

var encryptionRecheckCmd = &cobra.Command{
	Use:   "recheck <cluster-id>",
	Short: "Count again the pods that still need a restart",
	Long: "Count again the pods that predate the last encryption change.\n\n" +
		"This reads the cluster and changes no workload. The API allows a few\n" +
		"rechecks a minute.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := newClient()
		if err != nil {
			return err
		}
		e, _, err := c.KubernetesAPI.KubernetesClustersEncryptionRecheckCreate(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("rechecking encryption", err)
		}
		if e == nil {
			return fmt.Errorf("rechecking encryption of cluster %s: server returned no state", args[0])
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), e, func(w io.Writer) {
			printEncryption(w, e)
		})
	},
}

// newEncryptionChangeCmd builds enable and disable, which differ in the mode they ask for.
func newEncryptionChangeCmd(use, verb string, mode pidginhost.EncryptionModeEnum) *cobra.Command {
	var acknowledged bool
	cmd := &cobra.Command{
		Use:   use + " <cluster-id>",
		Short: verb + " WireGuard encryption of cluster traffic",
		Long: verb + " WireGuard encryption of cluster traffic.\n\n" +
			"The cluster network agents restart and the pod network MTU changes, so\n" +
			"you must restart existing workloads afterwards. The work runs in the\n" +
			"background; follow it with 'phctl kubernetes cluster encryption show'.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !acknowledged {
				return fmt.Errorf("--acknowledge-workload-restart must be true to change encryption")
			}
			if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
				fmt.Sprintf("%s encryption on cluster %s? The cluster network agents restart, and you must restart existing workloads afterwards.",
					verb, args[0])) {
				return nil
			}
			c, err := newClient()
			if err != nil {
				return err
			}
			op, _, err := c.KubernetesAPI.KubernetesClustersEncryptionCreate(cmd.Context(), args[0]).
				ClusterEncryptionRequest(pidginhost.ClusterEncryptionRequest{
					Mode:                       mode,
					AcknowledgeWorkloadRestart: &acknowledged,
				}).Execute()
			if err != nil {
				return cmdutil.APIError("changing encryption", err)
			}
			if op == nil {
				return fmt.Errorf("changing encryption of cluster %s: server returned no operation", args[0])
			}
			if op.RequestedMode != string(mode) {
				return fmt.Errorf("changing encryption of cluster %s: asked for mode %s, operation %d reports %s",
					args[0], mode, op.Id, op.RequestedMode)
			}
			// The route answers 202 even when the change could not be queued.
			if op.Status == "failed" {
				return fmt.Errorf("changing encryption of cluster %s: operation %d failed: %s", args[0], op.Id, op.Message)
			}
			return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), op,
				"%s encryption on cluster %s: operation %d is %s.\n", verb, args[0], op.Id, op.Status)
		},
	}
	cmd.Flags().BoolVar(&acknowledged, "acknowledge-workload-restart", false,
		"Accept that existing workloads must be restarted afterwards (required; must be true)")
	if err := cmd.MarkFlagRequired("acknowledge-workload-restart"); err != nil {
		panic(err)
	}
	return cmd
}

var (
	encryptionEnableCmd  = newEncryptionChangeCmd("enable", "Enable", pidginhost.ENCRYPTIONMODEENUM_WIREGUARD)
	encryptionDisableCmd = newEncryptionChangeCmd("disable", "Disable", pidginhost.ENCRYPTIONMODEENUM_NONE)
)

func init() {
	encryptionCmd.AddCommand(encryptionShowCmd)
	encryptionCmd.AddCommand(encryptionEnableCmd)
	encryptionCmd.AddCommand(encryptionDisableCmd)
	encryptionCmd.AddCommand(encryptionRecheckCmd)
	clusterCmd.AddCommand(encryptionCmd)
}
