package kubernetes

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

// --- Load balancer upgrade ---

var (
	upgradeLBDryRun     bool
	upgradeLBInspection string
)

func printLBPlan(w io.Writer, plan *pidginhost.LBUpgradePlanResponse) {
	tw := output.NewTabWriter(w)
	output.PrintRow(tw, "Inspection:", plan.InspectionId)
	output.PrintRow(tw, "Convergence:", plan.Convergence)
	output.PrintRow(tw, "Level:", output.Pstr(plan.Level.Get()))
	output.PrintRow(tw, "Actions:", strings.Join(plan.Actions, ", "))
	output.PrintRow(tw, "Blockers:", strings.Join(plan.Blockers, ", "))
	output.PrintRow(tw, "Can execute:", plan.CanExecute)
	tw.Flush()
}

var clusterUpgradeLBCmd = &cobra.Command{
	Use:   "upgrade-lb <cluster-id>",
	Short: "Inspect and upgrade the cluster load balancer",
	Long: "Upgrade the cluster load balancer.\n\n" +
		"The API inspects the load balancer and decides what it needs. The command\n" +
		"shows that plan, asks, then applies exactly that plan; if the plan moved\n" +
		"in between, nothing is applied. --dry-run stops after showing it.\n" +
		"--inspection-id applies only if the plan is still the one you reviewed.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := newClient()
		if err != nil {
			return err
		}
		plan, inspection, err := c.KubernetesAPI.KubernetesClustersUpgradeLbCreate(cmd.Context(), args[0]).
			LBUpgradeRequest(pidginhost.LBUpgradeRequest{DryRun: pidginhost.PtrBool(true)}).Execute()
		if err != nil {
			return cmdutil.APIError("inspecting load balancer", err)
		}
		if inspection == nil || inspection.StatusCode != http.StatusOK || plan == nil || strings.TrimSpace(plan.InspectionId) == "" {
			return fmt.Errorf("inspecting load balancer of cluster %s: server returned no plan", args[0])
		}
		format := cmdutil.OutputFormat(cmd)
		if upgradeLBDryRun {
			return output.Print(cmd.OutOrStdout(), format, plan, func(w io.Writer) { printLBPlan(w, plan) })
		}
		if upgradeLBInspection != "" && upgradeLBInspection != plan.InspectionId {
			return fmt.Errorf("upgrading load balancer of cluster %s: the plan changed, the current inspection is %s",
				args[0], plan.InspectionId)
		}
		if !plan.CanExecute {
			if plan.Convergence == "current" {
				return output.Result(cmd.OutOrStdout(), format, plan,
					"The load balancer of cluster %s is up to date.\n", args[0])
			}
			return fmt.Errorf("upgrading load balancer of cluster %s: nothing can be applied now: %s",
				args[0], strings.Join(append([]string{plan.Convergence}, plan.Blockers...), ", "))
		}
		if !cmdutil.Force(cmd) {
			printLBPlan(cmd.ErrOrStderr(), plan)
			if !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
				fmt.Sprintf("Apply this plan to the load balancer of cluster %s? Traffic through it is interrupted, and it may restart.", args[0])) {
				return nil
			}
		}

		_, resp, err := c.KubernetesAPI.KubernetesClustersUpgradeLbCreate(cmd.Context(), args[0]).
			LBUpgradeRequest(pidginhost.LBUpgradeRequest{InspectionId: &plan.InspectionId}).Execute()
		if resp == nil || resp.StatusCode != http.StatusAccepted {
			if err != nil {
				return cmdutil.APIError("upgrading load balancer", err)
			}
			return fmt.Errorf("upgrading load balancer of cluster %s: server did not start an operation", args[0])
		}
		// The SDK decodes every success as a plan, so it reports an error for the
		// operation that a 202 carries. Read that from the body.
		var started pidginhost.LBUpgradeDispatchResponse
		if !cmdutil.DecodeSDKBody(resp, err, http.StatusAccepted, &started) ||
			strings.TrimSpace(started.OperationId) == "" || strings.TrimSpace(started.Status) == "" {
			return fmt.Errorf("upgrading load balancer of cluster %s: server returned no operation", args[0])
		}
		switch started.Status {
		case "failed", "failed_preflight", "dispatch_failed", "rolling_back", "rolled_back":
			return fmt.Errorf("upgrading load balancer of cluster %s: operation %s is %s", args[0], started.OperationId, started.Status)
		}
		return output.Result(cmd.OutOrStdout(), format, started,
			"Load balancer upgrade of cluster %s started (operation %s, status %s).\n", args[0], started.OperationId, started.Status)
	},
}

// --- Load balancer replacement ---

var lbReimageCmd = &cobra.Command{
	Use:   "lb-reimage",
	Short: "Replace the cluster load balancer with a fresh image",
	Args:  cobra.NoArgs,
}

func printLBReimage(w io.Writer, s *pidginhost.LBReimageStatus) {
	tw := output.NewTabWriter(w)
	if op := s.Operation.Get(); op != nil {
		output.PrintRow(tw, "Latest replacement:", op.OperationId)
		output.PrintRow(tw, "State:", op.State)
		output.PrintRow(tw, "Rollback until:", output.Pstr(op.RollbackUntil.Get()))
	} else {
		output.PrintRow(tw, "Latest replacement:", "<none>")
	}
	if start := s.Start.Get(); start != nil {
		output.PrintRow(tw, "Can start now:", start.Eligible)
		output.PrintRow(tw, "Reason:", output.Pstr(start.Reason.Get()))
		output.PrintRow(tw, "Plan:", start.PlanId)
	} else {
		output.PrintRow(tw, "Can start now:", "not offered")
	}
	tw.Flush()
}

var lbReimageStatusCmd = &cobra.Command{
	Use:   "status <cluster-id>",
	Short: "Show the latest replacement and whether one can start now",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := newClient()
		if err != nil {
			return err
		}
		status, inspection, err := c.KubernetesAPI.KubernetesClustersLbReimageRetrieve(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("getting load balancer replacement", err)
		}
		if inspection == nil || inspection.StatusCode != http.StatusOK || status == nil {
			return fmt.Errorf("getting load balancer replacement of cluster %s: server returned no status", args[0])
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), status, func(w io.Writer) {
			printLBReimage(w, status)
		})
	},
}

var (
	lbReimageConfirmName string
	lbReimagePlanID      string
)

var lbReimageStartCmd = &cobra.Command{
	Use:   "start <cluster-id>",
	Short: "Replace the load balancer now",
	Long: "Replace the cluster load balancer now.\n\n" +
		"Traffic through the load balancer stops while it is switched over. Only\n" +
		"support can roll it back, for 24 hours after it completes.\n\n" +
		"--confirm-name is the cluster's name, typed back. --plan-id starts only if\n" +
		"the plan is still the one 'lb-reimage status' showed you.",
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := validateNonEmptyFlag("confirm-name", lbReimageConfirmName); err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		status, inspection, err := c.KubernetesAPI.KubernetesClustersLbReimageRetrieve(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("getting load balancer replacement", err)
		}
		if inspection == nil || inspection.StatusCode != http.StatusOK || status == nil {
			return fmt.Errorf("getting load balancer replacement of cluster %s: server returned no status", args[0])
		}
		start := status.Start.Get()
		if start == nil {
			return fmt.Errorf("replacing load balancer of cluster %s: a replacement is not offered now", args[0])
		}
		if !start.Eligible {
			return fmt.Errorf("replacing load balancer of cluster %s: cannot start now: %s", args[0], output.Pstr(start.Reason.Get()))
		}
		if strings.TrimSpace(start.PlanId) == "" {
			return fmt.Errorf("replacing load balancer of cluster %s: server returned no plan ID", args[0])
		}
		if lbReimagePlanID != "" && lbReimagePlanID != start.PlanId {
			return fmt.Errorf("replacing load balancer of cluster %s: the plan changed, the current plan is %s", args[0], start.PlanId)
		}
		if !cmdutil.Force(cmd) {
			printLBReimage(cmd.ErrOrStderr(), status)
			if !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
				fmt.Sprintf("Replace the load balancer of cluster %s now? Traffic through it stops during the switch, and only support can roll it back.", args[0])) {
				return nil
			}
		}
		started, resp, err := c.KubernetesAPI.KubernetesClustersLbReimageCreate(cmd.Context(), args[0]).
			LBReimageRequest(*pidginhost.NewLBReimageRequest(start.PlanId, lbReimageConfirmName)).Execute()
		if err != nil {
			return cmdutil.APIError("replacing load balancer", err)
		}
		if resp == nil || resp.StatusCode != http.StatusAccepted || started == nil || strings.TrimSpace(started.OperationId) == "" {
			return fmt.Errorf("replacing load balancer of cluster %s: server returned no operation", args[0])
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), started,
			"Load balancer replacement on cluster %s started (operation %s).\n", args[0], started.OperationId)
	},
}

func init() {
	clusterUpgradeLBCmd.Flags().BoolVar(&upgradeLBDryRun, "dry-run", false, "Show the plan without applying it")
	clusterUpgradeLBCmd.Flags().StringVar(&upgradeLBInspection, "inspection-id", "", "Apply only if the plan still has this inspection ID")

	lbReimageStartCmd.Flags().StringVar(&lbReimageConfirmName, "confirm-name", "", "The cluster's name, typed exactly (required)")
	lbReimageStartCmd.Flags().StringVar(&lbReimagePlanID, "plan-id", "", "Start only if the plan still has this ID")
	if err := lbReimageStartCmd.MarkFlagRequired("confirm-name"); err != nil {
		panic(err)
	}

	lbReimageCmd.AddCommand(lbReimageStatusCmd)
	lbReimageCmd.AddCommand(lbReimageStartCmd)
	clusterCmd.AddCommand(clusterUpgradeLBCmd)
	clusterCmd.AddCommand(lbReimageCmd)
}
