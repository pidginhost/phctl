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
	Short:   "Manage web and static hosting services",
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
		kind := cmdutil.GivenString(cmd.Flags(), "type")
		if kind != nil {
			if *kind != "web" && *kind != "static" && *kind != "all" {
				return fmt.Errorf("--type must be web, static or all")
			}
			filter = "&type=" + *kind
		}
		services, err := cmdutil.FetchAll(func(page int32) ([]client.RawHostingService, bool, error) {
			var resp client.PaginatedResponse[client.RawHostingService]
			if err := client.RawGet(cmd.Context(), fmt.Sprintf("/api/hosting/hosting/?page=%d%s", page, filter), &resp); err != nil {
				return nil, false, err
			}
			if resp.Results == nil {
				return nil, false, fmt.Errorf("server returned no service list on page %d", page)
			}
			for _, s := range resp.Results {
				if s.Id <= 0 {
					return nil, false, fmt.Errorf("invalid service ID on page %d", page)
				}
				if kind != nil && (s.Type == "" || (*kind != "all" && s.Type != *kind)) {
					return nil, false, fmt.Errorf("server did not honor --type %s on page %d", *kind, page)
				}
			}
			return resp.Results, resp.Next != nil, nil
		})
		if err != nil {
			return cmdutil.APIError("listing hosting services", err)
		}
		if services == nil {
			services = []client.RawHostingService{}
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, services, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			defer tw.Flush()
			if kind == nil || *kind == "web" {
				output.PrintRow(tw, "ID", "HOSTNAME", "PACKAGE", "STATUS", "USERNAME")
				for _, s := range services {
					output.PrintRow(tw, s.Id, s.Hostname, s.PackageName, s.Status, s.Username)
				}
				return
			}
			output.PrintRow(tw, "ID", "TYPE", "PANEL", "HOSTNAME", "PACKAGE", "BILLING", "HOSTING", "REASON", "USERNAME")
			for _, s := range services {
				state, reason := "-", "-"
				if s.Type == "static" {
					state, reason = s.Hosting.Columns()
				}
				output.PrintRow(tw, s.Id, s.Type, s.Panel, s.Hostname, s.PackageName, s.Status, state, reason, s.Username)
			}
		})
	},
}

var serviceGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get hosting service details",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		var s *client.RawHostingService
		if err := client.RawGet(cmd.Context(), fmt.Sprintf("/api/hosting/hosting/%d/", id), &s); err != nil {
			return cmdutil.APIError("getting hosting service", err)
		}
		if s == nil || s.Id <= 0 || s.Id != id {
			return fmt.Errorf("getting hosting service: server did not return service %d", id)
		}
		format := cmdutil.OutputFormat(cmd)
		return output.Print(cmd.OutOrStdout(), format, s, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", s.Id)
			output.PrintRow(tw, "Type:", s.Type)
			output.PrintRow(tw, "Panel:", s.Panel)
			output.PrintRow(tw, "Hostname:", s.Hostname)
			output.PrintRow(tw, "Package:", s.PackageName)
			if s.Type == "static" {
				state, reason := s.Hosting.Columns()
				output.PrintRow(tw, "Billing status:", s.Status)
				output.PrintRow(tw, "Hosting:", state)
				output.PrintRow(tw, "Reason:", reason)
			} else {
				output.PrintRow(tw, "Status:", s.Status)
			}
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
