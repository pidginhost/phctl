package compute

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var serverUpdateCmd = &cobra.Command{
	Use:   "update <id>",
	Short: "Move a server to a project or change its SSH key",
	Long: `Move a server to a project or change its SSH key.

A new key is added next to the keys already on the server, and a running
server restarts to take it. An empty --ssh-key removes the saved key for later
restarts; keys already on the server stay. An empty --project clears it.

Use 'server rename' for the hostname and 'server set-password' for the
password.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		body := pidginhost.PatchedServerDetailRequest{Project: cmdutil.GivenString(cmd.Flags(), "project")}
		if key := cmdutil.GivenString(cmd.Flags(), "ssh-key"); key != nil {
			// The API saves one trimmed key per line. Sending it that way lets
			// the answer be compared with what was sent.
			var keys []string
			for line := range strings.Lines(*key) {
				if line = strings.TrimSpace(line); line != "" {
					keys = append(keys, line)
				}
			}
			body.SetSshPubKey(strings.Join(keys, "\n"))
		}
		if err := requireChange(body); err != nil {
			return err
		}
		if body.GetSshPubKey() != "" && !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(),
			fmt.Sprintf("Set a new SSH key on server %d? A running server restarts to take it.", id)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		server, _, err := c.CloudAPI.CloudServersPartialUpdate(cmd.Context(), id).PatchedServerDetailRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("updating server", err)
		}
		if server == nil {
			return fmt.Errorf("updating server: server returned no response")
		}
		if err := checkApplied("updating server", body, server, "project"); err != nil {
			return err
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), server, "Server %d updated.\n", server.Id)
	},
}

// readNewPassword asks for a password twice without showing it, or takes the
// first line of a pipe.
func readNewPassword(cmd *cobra.Command) (string, error) {
	in := cmd.InOrStdin()
	if f, ok := in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		var typed [2]string
		for i, prompt := range []string{"New password: ", "Repeat the password: "} {
			cmd.PrintErr(prompt)
			password, err := term.ReadPassword(int(f.Fd()))
			fmt.Fprintln(cmd.ErrOrStderr())
			if err != nil {
				return "", fmt.Errorf("reading the password: %w", err)
			}
			typed[i] = string(password)
		}
		if typed[0] != typed[1] {
			return "", errors.New("the passwords do not match")
		}
		return typed[0], nil
	}
	if !cmdutil.Force(cmd) {
		return "", errors.New("the password is piped in, so nobody can answer the confirmation: pass --force")
	}
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && err != io.EOF {
		return "", fmt.Errorf("reading the password: %w", err)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

var serverSetPasswordCmd = &cobra.Command{
	Use:   "set-password <id>",
	Short: "Set the login password of a server",
	Long: `Set the login password of a server.

The password is asked for without showing it, or read from a pipe together
with --force. It is never an option, because other users of this machine can
see the options of a running command:

  phctl compute server set-password 42
  phctl compute server set-password 42 --force < password.txt`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := cmdutil.ParseInt32(args[0])
		if err != nil {
			return err
		}
		password, err := readNewPassword(cmd)
		if err != nil {
			return err
		}
		if password == "" {
			return errors.New("the password cannot be empty")
		}
		// The API trims it, so the saved password would not be the one typed.
		if strings.TrimSpace(password) != password {
			return errors.New("the password cannot start or end with a space")
		}
		if !cmdutil.Force(cmd) && !confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf(
			"Set a new login password on server %d? It may restart to take it, and its SSH host keys may change.", id)) {
			return nil
		}
		c, err := client.New()
		if err != nil {
			return err
		}
		body := pidginhost.PatchedServerDetailRequest{Password: &password}
		server, resp, err := c.CloudAPI.CloudServersPartialUpdate(cmd.Context(), id).PatchedServerDetailRequest(body).Execute()
		if err != nil {
			if resp != nil && resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return cmdutil.APIErrorRedacted("setting the password", err)
			}
			return cmdutil.APIError("setting the password", err)
		}
		if server == nil {
			return fmt.Errorf("setting the password: server returned no response")
		}
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), server,
			"The new password of server %[1]d is saved and being applied. See the result with: phctl compute server activity %[1]d\n", server.Id)
	},
}

func init() {
	serverUpdateCmd.Flags().String("project", "", "New project name")
	serverUpdateCmd.Flags().String("ssh-key", "", "Public SSH key for login, such as \"$(cat ~/.ssh/id_ed25519.pub)\"")

	serverCmd.AddCommand(serverUpdateCmd)
	serverCmd.AddCommand(serverSetPasswordCmd)
}
