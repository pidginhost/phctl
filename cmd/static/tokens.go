package static

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

type siteToken struct {
	ID      string `json:"id" yaml:"id"`
	Name    string `json:"name" yaml:"name"`
	Created string `json:"created_at" yaml:"created_at"`
	Expires string `json:"expires_at" yaml:"expires_at"`
}

type createdToken struct {
	siteToken `yaml:",inline"`
	Value     string `json:"value" yaml:"value"`
	DeployURL string `json:"deploy_url" yaml:"deploy_url"`
}

func listTokens(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	var list struct{ Results []siteToken }
	if _, err := c.request(ctx, http.MethodGet, c.path("/tokens"), nil, "", &list); err != nil {
		return err
	}
	if list.Results == nil {
		return errors.New("missing token list")
	}
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), list.Results, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "ID", "NAME", "CREATED", "EXPIRES")
		for _, t := range list.Results {
			output.PrintRow(tw, t.ID, t.Name, t.Created, t.Expires)
		}
		tw.Flush()
	})
}

func createToken(ctx context.Context, c target, cmd *cobra.Command, args []string) error {
	name := strings.TrimSpace(args[0])
	if name == "" || utf8.RuneCountInString(name) > 64 {
		return errors.New("the token name must have 1 to 64 characters")
	}
	expires, _ := cmd.Flags().GetString("expires-on")
	if _, err := time.Parse(time.DateOnly, expires); err != nil {
		return errors.New("--expires-on must be a date such as 2027-01-31")
	}
	var token createdToken
	code, err := c.request(ctx, http.MethodPost, c.path("/tokens"), map[string]string{"name": name, "expires_on": expires}, "", &token)
	if err != nil {
		return fmt.Errorf("%w, check phctl static tokens before retrying", err)
	}
	if code != http.StatusCreated || !validToken.MatchString(token.ID) || token.Name != name || token.Value == "" {
		return errors.New("could not confirm the new token, check phctl static tokens and delete it before retrying")
	}
	if token.DeployURL == "" && cmdutil.OutputFormat(cmd) == output.FormatTable {
		fmt.Fprintln(cmd.ErrOrStderr(), "The deploy URL is not available here. Get it from the hosting panel.")
	}
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), token, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "ID:", token.ID)
		output.PrintRow(tw, "Name:", token.Name)
		output.PrintRow(tw, "Expires:", token.Expires)
		output.PrintRow(tw, "SITE_TOKEN:", token.Value)
		output.PrintRow(tw, "Deploy URL:", token.DeployURL)
		tw.Flush()
		fmt.Fprintln(w, "Save SITE_TOKEN now. It is shown only once.")
	})
}

func deleteToken(ctx context.Context, c target, cmd *cobra.Command, args []string) error {
	if !validToken.MatchString(args[0]) {
		return errors.New("invalid token ID")
	}
	if !c.confirm(cmd, fmt.Sprintf("Delete token %s of the site at %s? CI jobs that use it can no longer publish.", args[0], c.base)) {
		return nil
	}
	if _, err := c.request(ctx, http.MethodDelete, c.path("/tokens/"+args[0]), nil, "", nil); err != nil {
		return err
	}
	cmd.Printf("Token %s deleted.\n", args[0])
	return nil
}
