// Package static publishes built sites from an account or a scoped CI token.
package static

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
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
	addTo := func(parent *cobra.Command, use, short string, n int, fn action) *cobra.Command {
		sub := &cobra.Command{Use: use, Short: short, Args: cobra.ExactArgs(n), RunE: func(sub *cobra.Command, args []string) error {
			if sub.Flags().Changed("service") && opt.service <= 0 {
				return errors.New("--service must be a positive ID")
			}
			switch sub.Name() {
			case "add", "add-name", "prove-name", "delete-name":
				domain, err := siteDomain(args[0])
				if err != nil {
					return err
				}
				args[0] = domain
			}
			ctx, cancel := context.WithTimeout(sub.Context(), opt.timeout)
			defer cancel()
			command := sub.Name()
			if sub.Parent() != cmd {
				command = sub.Parent().Name() + " " + command
			}
			c, err := opt.connect(ctx, client, interval, command)
			if err != nil {
				return err
			}
			return fn(ctx, c, sub, args)
		}}
		parent.AddCommand(sub)
		return sub
	}
	add := func(use, short string, n int, fn action) *cobra.Command {
		return addTo(cmd, use, short, n, fn)
	}
	deploy := add("deploy <directory|archive>", "Publish built files and wait for the version to go live", 1, func(ctx context.Context, c target, sub *cobra.Command, args []string) error {
		if !c.confirm(sub, fmt.Sprintf("Replace the live site at %s?", c.base)) {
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
	deploy.Long = "Publish a complete build directory or archive and wait for it to go live. Directories upload only changed files by default. An exact match keeps the current release and uploads nothing. Files missing from the build are omitted from the new version. ZIP and tar.gz archives always upload in full."
	deploy.Flags().BoolVar(&full, "full", false, "Upload every file in the build directory without checking the live version")
	deploy.Flags().StringVar(&note, "note", "", "Version note (up to 200 characters)")
	add("services", "List static hosting services", 0, services)
	add("sites", "List sites on a hosting service", 0, sites)
	add("add <domain>", "Add a website to a static hosting subscription", 1, addSite)
	add("status <deploy-id>", "Show a deployment's state", 1, status)
	add("releases", "List published versions", 0, releases)
	live := add("activate <release-id>", "Make a retained version live", 1, activate)
	live.Long = "Make a retained version live. An incomplete version has files that can no longer be brought back as they were. They are listed, and you are asked before it goes live. Changed files then stay as they are now and missing files stay out. --force does not accept this, --accept-incomplete does."
	live.Flags().Bool("accept-incomplete", false, "Make the version live even if some of its files changed or are gone")
	earlier := add("revisions", "Show and switch the earlier versions kept for a service", 0, showRevisions)
	earlier.Long = "Show whether a hosting service keeps earlier versions of its sites, how many there are and the space they use.\n\nKeep earlier versions\nGo back to one of the last 5 versions of each site without uploading it again. Earlier versions use the space of your subscription. Only files that changed are stored. The oldest are removed when space runs out. This does not replace a backup."
	addTo(earlier, "on", "Keep earlier versions of every site on the service", 0, revisionsOn)
	addTo(earlier, "off", "Stop keeping earlier versions and delete the kept ones", 0, revisionsOff)
	add("delete-release <release-id>", "Delete a retained version that is not live", 1, deleteRelease)
	add("site", "Show one site with its names and settings", 0, showSite)
	update := add("update-site", "Change how a site serves its paths or names", 0, updateSite)
	update.Long = "Change one setting of a site. --spa on serves the start page for paths without a file, off does not, and auto lets the server decide. A pidgin.toml in the live version overrides it. --canonical redirects the other names of the site to one of them, and --no-canonical serves the site on every name."
	update.Flags().String("spa", "", "Serve the start page for unknown paths: auto, on or off")
	update.Flags().String("canonical", "", "Redirect the other names to this one")
	update.Flags().Bool("no-canonical", false, "Serve the site on every name without a redirect")
	update.MarkFlagsMutuallyExclusive("spa", "canonical", "no-canonical")
	add("delete-site", "Delete a site with its versions and names", 0, deleteSite)
	add("names", "List the names of a site", 0, listNames)
	add("add-name <name>", "Serve the site on another name", 1, addName)
	add("prove-name <name>", "Prove control of a name with a DNS TXT record, so that nobody else can take it", 1, proveName)
	add("delete-name <name>", "Stop serving the site on a name", 1, deleteName)
	add("tokens", "List the CI tokens of a site", 0, listTokens)
	create := add("create-token <name>", "Create a CI token that can publish one site", 1, createToken)
	create.Long = "Create a CI token that can publish one site. The output has the secret and the deploy URL. The secret is shown only once."
	create.Flags().String("expires-on", "", "Last day the token works, YYYY-MM-DD, at most one year from now (required)")
	_ = create.MarkFlagRequired("expires-on")
	add("delete-token <token-id>", "Revoke a CI token", 1, deleteToken)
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
