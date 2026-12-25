package kubernetes

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

// A node reboot or removal runs as an operation. One whose drain is refused
// stops as "blocked" and waits for a retry or a cancel.

var nodeOperationCmd = &cobra.Command{
	Use:     "operation",
	Aliases: []string{"op"},
	Short:   "Follow and answer node reboots and removals",
	Args:    cobra.NoArgs,
}

// checkNodeOperation rejects an answer that is missing or about another operation.
func checkNodeOperation(what string, op *pidginhost.NodeOperation, id int32) error {
	if op == nil {
		return fmt.Errorf("%s %d: server returned no operation", what, id)
	}
	if op.Id != id {
		return fmt.Errorf("%s %d: server returned operation %d", what, id, op.Id)
	}
	return nil
}

// A worker may have progressed past pending before the response is read.
func checkNodeDispatch(resp *http.Response, op *pidginhost.NodeOperation) error {
	switch op.Status {
	case pidginhost.NODEOPERATIONSTATUSENUM_FAILED, pidginhost.NODEOPERATIONSTATUSENUM_ABORTED,
		pidginhost.NODEOPERATIONSTATUSENUM_BLOCKED, pidginhost.NODEOPERATIONSTATUSENUM_NEEDS_ATTENTION:
		return fmt.Errorf("node operation %d is %s: %s", op.Id, op.Status, op.Message)
	}
	if resp == nil || resp.StatusCode != http.StatusAccepted || op.Id <= 0 {
		return fmt.Errorf("server did not confirm the node operation")
	}
	return nil
}

var nodeOperationListCmd = &cobra.Command{
	Use:   "list <cluster-id>",
	Short: "List node operations, newest first",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		clusterID, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		ops, err := cmdutil.FetchAll(func(page int32) ([]pidginhost.NodeOperation, bool, error) {
			resp, _, err := c.KubernetesAPI.KubernetesClustersNodeOperationsList(cmd.Context(), clusterID).Page(page).Execute()
			if err != nil {
				return nil, false, err
			}
			if resp == nil {
				return nil, false, fmt.Errorf("server returned no response page")
			}
			return resp.Results, resp.Next.Get() != nil, nil
		})
		if err != nil {
			return cmdutil.APIError("listing node operations", err)
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), ops, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "KIND", "NODE", "STATUS", "REASON", "CREATED", "FINISHED")
			for _, op := range ops {
				output.PrintRow(tw, op.Id, op.Kind, op.TargetHostname, op.Status, op.Reason,
					op.CreatedAt, output.Pstr(op.FinishedAt.Get()))
			}
			tw.Flush()
		})
	},
}

var nodeOperationGetCmd = &cobra.Command{
	Use:   "get <cluster-id> <operation-id>",
	Short: "Show a node operation",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		clusterID, opID, err := parseRouteArgs(args)
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		op, _, err := c.KubernetesAPI.KubernetesClustersNodeOperationsRetrieve(cmd.Context(), clusterID, args[1]).Execute()
		if err != nil {
			return cmdutil.APIError("getting node operation", err)
		}
		if err := checkNodeOperation("getting node operation", op, opID); err != nil {
			return err
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), op, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", op.Id)
			output.PrintRow(tw, "Kind:", op.Kind)
			output.PrintRow(tw, "Node:", op.TargetHostname)
			output.PrintRow(tw, "Status:", op.Status)
			output.PrintRow(tw, "Reason:", op.Reason)
			output.PrintRow(tw, "Message:", op.Message)
			output.PrintRow(tw, "Allowed actions:", strings.Join(op.AllowedActions, ", "))
			output.PrintRow(tw, "Bypass PDB:", op.BypassPdb)
			output.PrintRow(tw, "Delete unmanaged pods:", op.DeleteUnmanagedPods)
			output.PrintRow(tw, "Local data loss accepted:", op.LocalDataLossAccepted)
			output.PrintRow(tw, "Source:", op.Source)
			output.PrintRow(tw, "Requested by:", op.ActorLabel)
			output.PrintRow(tw, "Created:", op.CreatedAt)
			output.PrintRow(tw, "Updated:", op.UpdatedAt)
			output.PrintRow(tw, "Finished:", output.Pstr(op.FinishedAt.Get()))
			tw.Flush()
		})
	},
}

var nodeOperationCancelCmd = &cobra.Command{
	Use:   "cancel <cluster-id> <operation-id>",
	Short: "Cancel a blocked node operation and put the node back in service",
	Long: "Cancel a blocked node operation.\n\n" +
		"The node accepts pods again and stays in the cluster. Only an operation\n" +
		"with status blocked can be cancelled.",
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		clusterID, opID, err := parseRouteArgs(args)
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		op, _, err := c.KubernetesAPI.KubernetesClustersNodeOperationsCancelCreate(cmd.Context(), clusterID, args[1]).Execute()
		if err != nil {
			return cmdutil.APIError("cancelling node operation", err)
		}
		if err := checkNodeOperation("cancelling node operation", op, opID); err != nil {
			return err
		}
		// The route answers 200 even when the node could not be put back in service.
		if op.Status != pidginhost.NODEOPERATIONSTATUSENUM_ABORTED {
			return fmt.Errorf("cancelling node operation %d: it is now %s: %s", opID, op.Status, op.Message)
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), op,
			"Operation %d cancelled; node %s is back in service.\n", op.Id, op.TargetHostname)
	},
}

var (
	retryBypassPDB       bool
	retryDeleteUnmanaged bool
	retryAckBypassPDB    bool
	retryAckUnmanaged    bool
	// Captured in init, like clusterUpdateFlagSet.
	nodeOperationRetryFlagSet *pflag.FlagSet
)

var nodeOperationRetryCmd = &cobra.Command{
	Use:   "retry <cluster-id> <operation-id>",
	Short: "Retry a blocked node operation",
	Long: "Retry a node operation whose drain was blocked.\n\n" +
		"--bypass-pdb evicts pods that a disruption budget protects, and needs\n" +
		"--acknowledge-pdb-bypass. --delete-unmanaged-pods deletes pods that no\n" +
		"controller recreates, and needs --acknowledge-unmanaged-pod-deletion.\n" +
		"An override that is not passed keeps its current value, and one that was\n" +
		"accepted cannot be withdrawn.",
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		clusterID, opID, err := parseRouteArgs(args)
		if err != nil {
			return err
		}
		bypassSet := nodeOperationRetryFlagSet.Changed("bypass-pdb")
		unmanagedSet := nodeOperationRetryFlagSet.Changed("delete-unmanaged-pods")

		question := fmt.Sprintf("Retry operation %d on cluster %d? The node is drained again, then rebooted or removed, "+
			"and data kept on it is destroyed.", opID, clusterID)
		if retryBypassPDB {
			question += " Pods are evicted even where a disruption budget forbids it."
		}
		if retryDeleteUnmanaged {
			question += " Pods without a controller are deleted and not recreated."
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), question) {
			return nil
		}

		var body pidginhost.NodeOperationRetryRequest
		if bypassSet {
			body.SetBypassPdb(retryBypassPDB)
		}
		if unmanagedSet {
			body.SetDeleteUnmanagedPods(retryDeleteUnmanaged)
		}
		if retryAckBypassPDB {
			body.SetAcknowledgePdbBypass(true)
		}
		if retryAckUnmanaged {
			body.SetAcknowledgeUnmanagedPodDeletion(true)
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		op, resp, err := c.KubernetesAPI.KubernetesClustersNodeOperationsRetryCreate(cmd.Context(), clusterID, args[1]).
			NodeOperationRetryRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("retrying node operation", err)
		}
		if err := checkNodeOperation("retrying node operation", op, opID); err != nil {
			return err
		}
		if bypassSet && op.BypassPdb != retryBypassPDB {
			return fmt.Errorf("retrying node operation %d: asked for bypass-pdb=%t, operation still reports %t",
				opID, retryBypassPDB, op.BypassPdb)
		}
		if unmanagedSet && op.DeleteUnmanagedPods != retryDeleteUnmanaged {
			return fmt.Errorf("retrying node operation %d: asked for delete-unmanaged-pods=%t, operation still reports %t",
				opID, retryDeleteUnmanaged, op.DeleteUnmanagedPods)
		}
		if err := checkNodeDispatch(resp, op); err != nil {
			return err
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), op,
			"Operation %d on node %s retried (status %s).\n", op.Id, op.TargetHostname, op.Status)
	},
}

var nodeRebootAcceptDataLoss bool

var nodeRebootCmd = &cobra.Command{
	Use:   "reboot <cluster-id> <pool-id> <node-id>",
	Short: "Drain and reboot a node",
	Long: "Drain and reboot a worker node.\n\n" +
		"The work runs as an operation. Follow it with\n" +
		"'phctl kubernetes node operation get'.",
	Args: cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		clusterID, poolID, nodeID, err := parseNodeArgs(args)
		if err != nil {
			return err
		}
		if !nodeRebootAcceptDataLoss {
			return fmt.Errorf("--accept-local-data-loss must be true to reboot a node")
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Reboot node %d of pool %d? It is drained first: its pods are evicted and data they keep on the node is destroyed.",
				nodeID, poolID)) {
			return nil
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		op, resp, err := c.KubernetesAPI.KubernetesClustersResourcePoolsNodesRebootCreate(cmd.Context(), clusterID, args[2], poolID).
			NodeOperationRebootRequest(pidginhost.NodeOperationRebootRequest{
				LocalDataLossAccepted: &nodeRebootAcceptDataLoss,
			}).Execute()
		if err != nil {
			return cmdutil.APIError("rebooting node", err)
		}
		if op == nil {
			return fmt.Errorf("rebooting node %d: server returned no operation", nodeID)
		}
		if op.Kind != pidginhost.NODEOPERATIONKINDENUM_REBOOT {
			return fmt.Errorf("rebooting node %d: server returned a %s operation", nodeID, op.Kind)
		}
		if err := checkNodeDispatch(resp, op); err != nil {
			return err
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), op,
			"Reboot of node %d started (operation %d, status %s).\n", nodeID, op.Id, op.Status)
	},
}

func init() {
	nodeRebootCmd.Flags().BoolVar(&nodeRebootAcceptDataLoss, "accept-local-data-loss", false,
		"Accept that data pods keep on the node is destroyed (required; must be true)")
	if err := nodeRebootCmd.MarkFlagRequired("accept-local-data-loss"); err != nil {
		panic(err)
	}

	nodeOperationRetryFlagSet = nodeOperationRetryCmd.Flags()
	nodeOperationRetryFlagSet.BoolVar(&retryBypassPDB, "bypass-pdb", false, "Evict pods even where a disruption budget forbids it")
	nodeOperationRetryFlagSet.BoolVar(&retryAckBypassPDB, "acknowledge-pdb-bypass", false, "Accept that --bypass-pdb can interrupt protected workloads")
	nodeOperationRetryFlagSet.BoolVar(&retryDeleteUnmanaged, "delete-unmanaged-pods", false, "Delete pods that no controller recreates")
	nodeOperationRetryFlagSet.BoolVar(&retryAckUnmanaged, "acknowledge-unmanaged-pod-deletion", false, "Accept that --delete-unmanaged-pods removes those pods for good")

	nodeOperationCmd.AddCommand(nodeOperationListCmd)
	nodeOperationCmd.AddCommand(nodeOperationGetCmd)
	nodeOperationCmd.AddCommand(nodeOperationCancelCmd)
	nodeOperationCmd.AddCommand(nodeOperationRetryCmd)

	nodeCmd.AddCommand(nodeRebootCmd)
	nodeCmd.AddCommand(nodeOperationCmd)
}
