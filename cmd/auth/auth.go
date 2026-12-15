package auth

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/config"
	"github.com/pidginhost/phctl/internal/output"
)

var Cmd = &cobra.Command{
	Use:   "auth",
	Short: "Manage authentication",
	Args:  cobra.NoArgs,
}

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Initialize authentication with an API token",
	RunE: func(cmd *cobra.Command, args []string) error {
		target, err := config.ResolveLogin()
		if err != nil {
			return err
		}
		if _, err := fmt.Fprint(cmd.ErrOrStderr(), "Enter your PidginHost API token: "); err != nil {
			return err
		}
		tokenBytes, err := term.ReadPassword(int(os.Stdin.Fd()))
		if _, printErr := io.WriteString(cmd.ErrOrStderr(), "\n"); printErr != nil {
			return printErr
		}
		if err != nil {
			return fmt.Errorf("reading token: %w", err)
		}
		token := strings.TrimSpace(string(tokenBytes))
		if token == "" {
			return fmt.Errorf("token cannot be empty")
		}

		return finishLogin(cmd, target, token, "Authentication configured successfully.")
	},
}

var setCmd = &cobra.Command{
	Use:   "set",
	Short: "Set API token from stdin",
	Long: `Set the API token by piping it on stdin.

Token is read from stdin to avoid leaking it via the process argument list
(visible in 'ps' output and /proc/<pid>/cmdline). Examples:

  echo "$MY_TOKEN" | phctl auth set
  phctl auth set < token.txt`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		target, err := config.ResolveLogin()
		if err != nil {
			return err
		}
		reader := bufio.NewReader(cmd.InOrStdin())
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return fmt.Errorf("reading token from stdin: %w", err)
		}
		token := strings.TrimSpace(line)
		if token == "" {
			return fmt.Errorf("token cannot be empty (pipe it on stdin)")
		}
		return finishLogin(cmd, target, token, "Token saved.")
	},
}

// authStatus is the machine-readable shape of `auth status`. The token is
// always the masked form: the raw credential must never reach stdout, where it
// would end up in shell history, logs, or a piped JSON document.
type authStatus struct {
	Authenticated bool   `json:"authenticated" yaml:"authenticated"`
	Token         string `json:"token,omitempty" yaml:"token,omitempty"`
	APIURL        string `json:"api_url,omitempty" yaml:"api_url,omitempty"`
	// Set only when several connections are saved.
	Context string `json:"context,omitempty" yaml:"context,omitempty"`
	Account string `json:"account,omitempty" yaml:"account,omitempty"`
}

var statusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show authentication status",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		format := cmdutil.OutputFormat(cmd)
		if cfg.AuthToken == "" {
			return output.Result(cmd.OutOrStdout(), format, authStatus{},
				"Not authenticated. Run 'phctl auth init' to configure.\n")
		}
		masked := maskToken(cfg.AuthToken)
		status := authStatus{Authenticated: true, Token: masked, APIURL: cfg.APIURL}
		text := fmt.Sprintf("Authenticated (token: %s)\nAPI URL: %s\n", masked, cfg.APIURL)

		src, err := config.Current()
		if err != nil {
			return err
		}
		if src.Several {
			status.Context, status.Account = src.Context, src.Account
			if src.Context == "" {
				text += "Context: none (PIDGINHOST_API_TOKEN is set)\n"
			} else {
				text += fmt.Sprintf("Context: %s\n", src.Context)
			}
			if src.Account != "" {
				text += fmt.Sprintf("Account: %s\n", src.Account)
			}
		}
		return output.Result(cmd.OutOrStdout(), format, status, "%s", text)
	},
}

func maskToken(token string) string {
	if len(token) <= 8 {
		return strings.Repeat("*", len(token))
	}
	return token[:4] + "..." + token[len(token)-4:]
}

func init() {
	Cmd.AddCommand(initCmd)
	Cmd.AddCommand(setCmd)
	Cmd.AddCommand(statusCmd)
	Cmd.AddCommand(loginCmd)
}
