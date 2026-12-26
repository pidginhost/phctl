package static

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

type siteName struct {
	Name  string `json:"name" yaml:"name"`
	State string `json:"state" yaml:"state"`
	Proof string `json:"proof" yaml:"proof"`
}

func listNames(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	var list struct{ Results []siteName }
	if _, err := c.request(ctx, http.MethodGet, c.path("/names"), nil, "", &list); err != nil {
		return err
	}
	if list.Results == nil {
		return errors.New("missing name list")
	}
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), list.Results, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "NAME", "STATE", "PROOF")
		for _, n := range list.Results {
			output.PrintRow(tw, n.Name, n.State, n.Proof)
		}
		tw.Flush()
	})
}

func addName(ctx context.Context, c target, cmd *cobra.Command, args []string) error {
	var added siteName
	c.claims = args[0]
	code, err := c.request(ctx, http.MethodPost, c.path("/names"), map[string]string{"name": args[0]}, "", &added)
	if err != nil {
		return err
	}
	if code != http.StatusCreated || added.Name != args[0] || added.State != "live" {
		return errors.New("could not confirm the new name, check phctl static names before retrying")
	}
	return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), added, "Added name %s\n", added.Name)
}

func proveName(ctx context.Context, c target, cmd *cobra.Command, args []string) error {
	var proved siteName
	c.claims = args[0]
	if _, err := c.request(ctx, http.MethodPost, c.path("/names/"+args[0]+"/prove"), nil, "", &proved); err != nil {
		return err
	}
	if proved.Name != args[0] || proved.Proof != "txt" {
		return errors.New("could not confirm the proof, check phctl static names")
	}
	return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), proved, "Proved name %s\n", proved.Name)
}

func deleteName(ctx context.Context, c target, cmd *cobra.Command, args []string) error {
	if !c.confirm(cmd, fmt.Sprintf("Delete name %s from the site at %s? Visitors can no longer reach the site on it.", args[0], c.base)) {
		return nil
	}
	if _, err := c.request(ctx, http.MethodDelete, c.path("/names/"+args[0]), nil, "", nil); err != nil {
		return err
	}
	cmd.Printf("Name %s deleted.\n", args[0])
	return nil
}
