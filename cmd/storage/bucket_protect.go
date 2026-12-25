package storage

import (
	"fmt"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var bucketProtectCmd = &cobra.Command{
	Use:   "protect <id>",
	Short: "Toggle destroy protection on a bucket",
	Long:  "Toggle destroy protection on a bucket. A protected bucket cannot be deleted.",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		enable, _ := cmd.Flags().GetBool("enable")
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewDestroyProtectionRequest(enable)
		resp, _, err := c.CloudAPI.CloudBucketsDestroyProtectionCreate(cmd.Context(), id).DestroyProtectionRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("setting destroy protection", err)
		}
		if resp == nil {
			return fmt.Errorf("setting destroy protection on bucket %d: server returned no response", id)
		}
		if resp.DestroyProtection != enable {
			return fmt.Errorf("setting destroy protection on bucket %d: asked for %t, server still reports %t",
				id, enable, resp.DestroyProtection)
		}
		state := "enabled"
		if !enable {
			state = "disabled"
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Destroy protection %s on bucket %d.\n", state, id)
	},
}

func init() {
	bucketProtectCmd.Flags().Bool("enable", true, "Enable or disable (--enable=false) destroy protection")
	bucketCmd.AddCommand(bucketProtectCmd)
}
