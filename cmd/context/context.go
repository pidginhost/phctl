// Package contextcmd manages the connections saved on this machine.
package contextcmd

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/config"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/identity"
	"github.com/pidginhost/phctl/internal/output"
)

var Cmd = &cobra.Command{
	Use:   "context",
	Short: "Switch between several accounts",
	Long: `Manage the connections saved on this machine, for people who work with
several accounts. With one account you do not need any of this.

  phctl auth login --context client-x            add a connection
  phctl context use client-x                     make it the active one
  phctl compute server list --context default    use one for a single command`,
	Args: cobra.NoArgs,
}

// contextRow deliberately has no token, not even a masked one.
type contextRow struct {
	Name    string `json:"name" yaml:"name"`
	Account string `json:"account" yaml:"account"`
	Active  bool   `json:"active" yaml:"active"`
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List saved connections",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		conns, err := identity.FillMissing(ctx)
		if err != nil {
			return err
		}

		if os.Getenv("PIDGINHOST_API_TOKEN") != "" {
			cmd.PrintErrln("PIDGINHOST_API_TOKEN is set and is used instead of the active connection.")
		}
		if _, err := config.Current(); err != nil {
			cmd.PrintErrf("Warning: %v\n", err)
		}

		rows := make([]contextRow, 0, len(conns))
		for _, c := range conns {
			rows = append(rows, contextRow{Name: c.Name, Account: c.Account, Active: c.Active})
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), rows, func(w io.Writer) {
			if len(rows) == 0 {
				fmt.Fprintln(w, "No connections saved. Run 'phctl auth login'.")
				return
			}
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "", "NAME", "ACCOUNT")
			for _, r := range rows {
				mark, account := "", r.Account
				if r.Active {
					mark = "*"
				}
				if account == "" {
					account = "-"
				}
				output.PrintRow(tw, mark, r.Name, account)
			}
			tw.Flush()
		})
	},
}

var useCmd = &cobra.Command{
	Use:   "use <name>",
	Short: "Make a saved connection the active one",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		if err := config.UseContext(name); err != nil {
			return err
		}
		cmd.Printf("Active connection: %s\n", name)

		if os.Getenv("PIDGINHOST_API_TOKEN") != "" {
			cmd.PrintErrln("Note: PIDGINHOST_API_TOKEN is set in this shell and is used instead.")
		} else if env := os.Getenv("PHCTL_CONTEXT"); env != "" && env != name {
			cmd.PrintErrf("Note: PHCTL_CONTEXT is set to %q in this shell and is used instead.\n", env)
		}
		return nil
	},
}

var deleteCmd = &cobra.Command{
	Use:     "delete <name>",
	Short:   "Remove a saved connection from this machine",
	Aliases: []string{"destroy", "rm"},
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		name := args[0]
		if err := config.CheckDelete(name); err != nil {
			return err
		}
		conn, err := find(func(c config.Connection) bool { return c.Name == name })
		if err != nil {
			return err
		}

		label := name
		if conn.Account != "" {
			label = fmt.Sprintf("%s (%s)", name, conn.Account)
		}
		if !cmdutil.Force(cmd) && !confirm.Local(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Remove connection %s from this machine?", label)) {
			return nil
		}
		if err := config.DeleteContext(name); err != nil {
			return err
		}
		cmd.Printf("Connection %s removed. Its token is still valid on the server until you delete it there.\n", name)

		if !conn.Active {
			return nil
		}
		active, err := find(func(c config.Connection) bool { return c.Active })
		if err != nil {
			return err
		}
		switch {
		case active.Name != "":
			cmd.Printf("Active connection: %s\n", active.Name)
		case os.Getenv("PHCTL_CONTEXT") == name:
			cmd.PrintErrf("Note: PHCTL_CONTEXT still selects %q in this shell.\n", name)
		default:
			cmd.Println("No active connection. Run 'phctl context use NAME' or 'phctl auth login'.")
		}
		return nil
	},
}

// find returns the first saved connection that matches, or a zero Connection.
func find(match func(config.Connection) bool) (config.Connection, error) {
	conns, err := config.Connections()
	if err != nil {
		return config.Connection{}, err
	}
	for _, c := range conns {
		if match(c) {
			return c, nil
		}
	}
	return config.Connection{}, nil
}

func init() {
	Cmd.AddCommand(listCmd, useCmd, deleteCmd)
}
