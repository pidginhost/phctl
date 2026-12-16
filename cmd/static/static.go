// Package static publishes built sites from an account or a scoped CI token.
package static

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
	"github.com/spf13/cobra"
)

var Cmd = newCommand(&http.Client{Timeout: 10 * time.Minute}, 2*time.Second)

func newCommand(client *http.Client, interval time.Duration) *cobra.Command {
	cmd := &cobra.Command{Use: "static", Short: "Publish and manage static websites"}
	var opt options
	flags := cmd.PersistentFlags()
	flags.StringVar(&opt.caFile, "ca-file", "", "Trust only this PEM certificate bundle for static hosting requests")
	flags.Int64Var(&opt.service, "service", 0, "Static hosting service ID")
	flags.StringVar(&opt.domain, "site", "", "Site domain")
	flags.StringVar(&opt.deployURL, "deploy-url", "", "Panel deploy URL for a scoped SITE_TOKEN")
	flags.DurationVar(&opt.timeout, "timeout", 20*time.Minute, "Maximum time to wait for the operation")
	var note string
	type action func(context.Context, target, *cobra.Command, []string) error
	add := func(use, short string, n int, fn action) *cobra.Command {
		sub := &cobra.Command{Use: use, Short: short, Args: cobra.ExactArgs(n), RunE: func(sub *cobra.Command, args []string) error {
			c, err := opt.connect(client, interval, sub.Name())
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(sub.Context(), opt.timeout)
			defer cancel()
			return fn(ctx, c, sub, args)
		}}
		cmd.AddCommand(sub)
		return sub
	}
	deploy := add("deploy <directory|archive>", "Publish built files and wait for the version to go live", 1, func(ctx context.Context, c target, sub *cobra.Command, args []string) error {
		a, err := prepare(ctx, args[0])
		if err != nil {
			return err
		}
		defer a.close()
		result, err := c.publish(ctx, a, note)
		if err != nil {
			return err
		}
		if result.Skipped > 0 || len(result.Notices) > 0 {
			fmt.Fprintf(sub.ErrOrStderr(), "Skipped %d files, %d notices. Check the version details.\n", result.Skipped, len(result.Notices))
		}
		return output.Result(sub.OutOrStdout(), cmdutil.OutputFormat(sub), result, "Active release %s\n", result.ID)
	})
	deploy.Flags().StringVar(&note, "note", "", "Version note (up to 200 characters)")
	add("services", "List static hosting services", 0, services)
	add("sites", "List sites on a hosting service", 0, sites)
	add("status <deploy-id>", "Show a deployment's state", 1, status)
	add("releases", "List published versions", 0, releases)
	add("activate <release-id>", "Make a retained version live", 1, activate)
	return cmd
}
