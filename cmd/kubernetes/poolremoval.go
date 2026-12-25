package kubernetes

import (
	"fmt"
	"io"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

// A pool downsize or deletion removes its nodes one by one and keeps a journal
// of how far each one got. The journals are read-only for customers.

var poolRemovalCmd = &cobra.Command{
	Use:   "removal",
	Short: "Follow pool downsizes and deletions",
	Args:  cobra.NoArgs,
}

var poolRemovalListCmd = &cobra.Command{
	Use:   "list <cluster-id>",
	Short: "List pool removals, newest first",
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
		journals, err := cmdutil.FetchAll(func(page int32) ([]pidginhost.PoolRemovalJournal, bool, error) {
			resp, _, err := c.KubernetesAPI.KubernetesClustersPoolRemovalJournalsList(cmd.Context(), clusterID).Page(page).Execute()
			if err != nil {
				return nil, false, err
			}
			if resp == nil {
				return nil, false, fmt.Errorf("server returned no response page")
			}
			return resp.Results, resp.Next.Get() != nil, nil
		})
		if err != nil {
			return cmdutil.APIError("listing pool removals", err)
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), journals, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "KIND", "STATUS", "REASON", "NODES", "CREATED", "FINISHED")
			for _, j := range journals {
				output.PrintRow(tw, j.Id, j.Kind, j.Status, j.Reason, len(j.Items),
					j.CreatedAt, output.Pstr(j.FinishedAt.Get()))
			}
			tw.Flush()
		})
	},
}

var poolRemovalGetCmd = &cobra.Command{
	Use:   "get <cluster-id> <removal-id>",
	Short: "Show a pool removal and how far each node got",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		clusterID, journalID, err := parseRouteArgs(args)
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		j, _, err := c.KubernetesAPI.KubernetesClustersPoolRemovalJournalsRetrieve(cmd.Context(), clusterID, args[1]).Execute()
		if err != nil {
			return cmdutil.APIError("getting pool removal", err)
		}
		if j == nil {
			return fmt.Errorf("getting pool removal %d: server returned no removal", journalID)
		}
		if j.Id != journalID {
			return fmt.Errorf("getting pool removal %d: server returned removal %d", journalID, j.Id)
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), j, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", j.Id)
			output.PrintRow(tw, "Kind:", j.Kind)
			output.PrintRow(tw, "Status:", j.Status)
			output.PrintRow(tw, "Reason:", j.Reason)
			output.PrintRow(tw, "Message:", j.Message)
			output.PrintRow(tw, "Requested pool size:", output.Pstr(j.RequestedPoolSize.Get()))
			output.PrintRow(tw, "Local data loss accepted:", j.LocalDataLossAccepted)
			output.PrintRow(tw, "Requested by:", j.ActorLabel)
			output.PrintRow(tw, "Created:", j.CreatedAt)
			output.PrintRow(tw, "Updated:", j.UpdatedAt)
			output.PrintRow(tw, "Finished:", output.Pstr(j.FinishedAt.Get()))
			tw.Flush()
			if len(j.Items) > 0 {
				fmt.Fprintln(w)
				printPoolRemovalSteps(w, j.Items)
			}
		})
	},
}

// printPoolRemovalSteps lists the steps each node has reached.
func printPoolRemovalSteps(w io.Writer, items []pidginhost.PoolRemovalItem) {
	tw := output.NewTabWriter(w)
	output.PrintRow(tw, "NODE", "STEP", "AT")
	for _, item := range items {
		reached := false
		for _, step := range []struct {
			name string
			at   *string
		}{
			{"cordoned", item.CordonedAt.Get()},
			{"drained", item.DrainedAt.Get()},
			{"volumes detached", item.DetachedAt.Get()},
			{"validated", item.ValidatedAt.Get()},
			{"reset started", item.ResetStartedAt.Get()},
			{"reset completed", item.ResetCompletedAt.Get()},
			{"node deleted", item.NodeDeletedAt.Get()},
			{"VM deleted", item.VmDeletedAt.Get()},
			{"uncordoned", item.UncordonedAt.Get()},
		} {
			if step.at != nil {
				output.PrintRow(tw, item.TargetHostname, step.name, *step.at)
				reached = true
			}
		}
		if !reached {
			output.PrintRow(tw, item.TargetHostname, "not started", "<none>")
		}
	}
	tw.Flush()
}

func init() {
	poolRemovalCmd.AddCommand(poolRemovalListCmd)
	poolRemovalCmd.AddCommand(poolRemovalGetCmd)
	poolCmd.AddCommand(poolRemovalCmd)
}
