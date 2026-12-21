// Package static publishes built sites from an account or a scoped CI token.
package static

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
	"github.com/spf13/cobra"
)

var Cmd = newCommand(&http.Client{Timeout: 10 * time.Minute}, 2*time.Second)

func newCommand(client *http.Client, interval time.Duration) *cobra.Command {
	cmd := &cobra.Command{Use: "static", Short: "Publish and manage static websites"}
	var opt options
	flags := cmd.PersistentFlags()
	flags.StringVar(&opt.caFile, "ca-file", "", "Trust only this PEM certificate bundle for static hosting requests")
	flags.Int64Var(&opt.service, "service", 0, "Hosting service ID (optional for a single subscription or unique site)")
	flags.StringVar(&opt.domain, "site", "", "Site domain")
	flags.StringVar(&opt.deployURL, "deploy-url", "", "Panel deploy URL for a scoped SITE_TOKEN")
	flags.DurationVar(&opt.timeout, "timeout", 20*time.Minute, "Maximum time to wait for the operation")
	var note string
	var full bool
	type action func(context.Context, target, *cobra.Command, []string) error
	add := func(use, short string, n int, fn action) *cobra.Command {
		sub := &cobra.Command{Use: use, Short: short, Args: cobra.ExactArgs(n), RunE: func(sub *cobra.Command, args []string) error {
			if sub.Flags().Changed("service") && opt.service <= 0 {
				return errors.New("--service must be a positive ID")
			}
			if sub.Name() == "add" {
				domain, err := siteDomain(args[0])
				if err != nil {
					return err
				}
				args[0] = domain
			}
			ctx, cancel := context.WithTimeout(sub.Context(), opt.timeout)
			defer cancel()
			c, err := opt.connect(ctx, client, interval, sub.Name())
			if err != nil {
				return err
			}
			return fn(ctx, c, sub, args)
		}}
		cmd.AddCommand(sub)
		return sub
	}
	deploy := add("deploy <directory|archive>", "Publish built files and wait for the version to go live", 1, func(ctx context.Context, c target, sub *cobra.Command, args []string) error {
		if !c.confirm(sub, fmt.Sprintf("Replace the live site at %s? Only one rollback is kept.", c.base)) {
			return nil
		}
		lookup := c.inventory
		if full {
			lookup = nil
		}
		a, err := prepareBuild(ctx, args[0], lookup)
		if err != nil {
			return err
		}
		defer a.close()
		if a.unchanged != "" {
			// A publish or rollback may have completed while we hashed the build.
			rows, err := c.versions(ctx)
			if err != nil {
				return err
			}
			for _, r := range rows {
				if r.Live && r.ID == a.unchanged {
					same := state{ID: r.ID, State: "active", Unchanged: true}
					return output.Result(sub.OutOrStdout(), cmdutil.OutputFormat(sub), same, "No changes. Keeping release %s\n", r.ID)
				}
			}
			return errors.New("live version changed during comparison, check releases before retrying")
		}
		if a.reused > 0 && cmdutil.OutputFormat(sub) == output.FormatTable {
			fmt.Fprintf(sub.ErrOrStderr(), "Reusing %d files (%d bytes). Uploading %d bytes.\n", a.reused, a.saved, a.size)
		}
		result, err := c.publish(ctx, a, note)
		if err != nil {
			return err
		}
		if result.Skipped > 0 || len(result.Notices) > 0 {
			fmt.Fprintf(sub.ErrOrStderr(), "Skipped %d files, %d notices. Check the version details.\n", result.Skipped, len(result.Notices))
		}
		return output.Result(sub.OutOrStdout(), cmdutil.OutputFormat(sub), result, "Active release %s\n", result.ID)
	})
	deploy.Long = "Publish a complete build directory or archive and wait for it to go live. Directories upload only changed files by default. An exact match keeps the current release and its single rollback. Files missing from the build are omitted from the new version. ZIP and tar.gz archives always upload in full."
	deploy.Flags().BoolVar(&full, "full", false, "Upload every file in the build directory without checking the live version")
	deploy.Flags().StringVar(&note, "note", "", "Version note (up to 200 characters)")
	add("services", "List static hosting services", 0, services)
	add("sites", "List sites on a hosting service", 0, sites)
	add("add <domain>", "Add a website to a static hosting subscription", 1, addSite)
	add("status <deploy-id>", "Show a deployment's state", 1, status)
	add("releases", "List published versions", 0, releases)
	add("activate <release-id>", "Make a retained version live", 1, activate)
	return cmd
}

func (c target) confirm(cmd *cobra.Command, message string) bool {
	if cmdutil.Force(cmd) {
		return true
	}
	if c.direct {
		// The panel token is independent of the selected account.
		return confirm.Local(cmd.InOrStdin(), cmd.ErrOrStderr(), message)
	}
	return confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), message)
}
