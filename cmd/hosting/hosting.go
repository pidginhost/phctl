package hosting

import (
	"fmt"
	"io"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var Cmd = &cobra.Command{
	Use:     "hosting",
	Aliases: []string{"host"},
	Short:   "Manage web hosting services",
	Args:    cobra.NoArgs,
}

var serviceCmd = &cobra.Command{
	Use:   "service",
	Short: "Manage hosting services",
	Args:  cobra.NoArgs,
}

var serviceListCmd = &cobra.Command{
	Use:   "list",
	Short: "List hosting services",
	RunE: func(cmd *cobra.Command, args []string) error {
		var filter string
		if kind := cmdutil.GivenString(cmd.Flags(), "type"); kind != nil {
			if *kind != "web" && *kind != "static" && *kind != "all" {
				return fmt.Errorf("--type must be web, static or all")
			}
			filter = "&type=" + *kind
		}
		services, err := cmdutil.FetchAll(func(page int32) ([]client.RawHostingService, bool, error) {
			var resp client.PaginatedResponse[client.RawHostingService]
			err := client.RawGet(cmd.Context(), fmt.Sprintf("/api/hosting/hosting/?page=%d%s", page, filter), &resp)
			return resp.Results, resp.Next != nil, err
		})
		if err != nil {
			return cmdutil.APIError("listing hosting services", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, services, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "HOSTNAME", "PACKAGE", "STATUS", "USERNAME")
			for _, s := range services {
				output.PrintRow(tw, s.Id, s.Hostname, s.PackageName, s.Status, s.Username)
			}
			tw.Flush()
		})
	},
}

var serviceGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get hosting service details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		var s client.RawHostingService
		if err := client.RawGet(cmd.Context(), fmt.Sprintf("/api/hosting/hosting/%s/", args[0]), &s); err != nil {
			return cmdutil.APIError("getting hosting service", err)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, s, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", s.Id)
			output.PrintRow(tw, "Type:", s.Type)
			output.PrintRow(tw, "Panel:", s.Panel)
			output.PrintRow(tw, "Hostname:", s.Hostname)
			output.PrintRow(tw, "Package:", s.PackageName)
			output.PrintRow(tw, "Status:", s.Status)
			output.PrintRow(tw, "Username:", s.Username)
			output.PrintRow(tw, "Node URL:", s.NodeUrl)
			output.PrintRow(tw, "Price:", s.Price)
			output.PrintRow(tw, "Billing Cycle:", s.BillingCycle)
			tw.Flush()
		})
	},
}

var changePasswordNew string

var changePasswordCmd = &cobra.Command{
	Use:   "change-password <id>",
	Short: "Change cPanel password for a hosting service",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		body := *pidginhost.NewChangePasswordRequest(changePasswordNew)
		resp, _, err := c.HostingAPI.HostingHostingChangePasswordCreate(cmd.Context(), id).ChangePasswordRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("changing password", err)
		}
		if resp == nil {
			return fmt.Errorf("changing password: server returned no response")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
			"Password changed: %s\n", resp.Message)
	},
}

func init() {
	changePasswordCmd.Flags().StringVar(&changePasswordNew, "password", "", "New password (required)")
	changePasswordCmd.MarkFlagRequired("password")

	serviceListCmd.Flags().String("type", "", "Service type: web, static or all (default web)")
	serviceCmd.AddCommand(serviceListCmd)
	serviceCmd.AddCommand(serviceGetCmd)

	Cmd.AddCommand(serviceCmd)
	Cmd.AddCommand(changePasswordCmd)
}
