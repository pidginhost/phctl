package static

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

type siteDetail struct {
	site        `yaml:",inline"`
	Names       []string `json:"names" yaml:"names"`
	SPA         string   `json:"spa" yaml:"spa"`
	SPAFromFile bool     `json:"spa_from_file" yaml:"spa_from_file"`
	Canonical   *string  `json:"canonical" yaml:"canonical"`
	CertExpires *string  `json:"certificate_expires_at" yaml:"certificate_expires_at"`
}

// domain is the site chosen with --site.
func (c target) domain() string { return path.Base(c.base) }

func (c target) readSite(ctx context.Context, method string, body any) (siteDetail, error) {
	var s siteDetail
	if _, err := c.request(ctx, method, c.path(""), body, "", &s); err != nil {
		return s, err
	}
	if s.Domain != c.domain() || s.State == "" {
		return s, errors.New("invalid site record")
	}
	return s, nil
}

func (s siteDetail) print(cmd *cobra.Command) error {
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), s, func(w io.Writer) {
		state, reason := s.Hosting.Columns()
		spa := s.SPA
		if s.SPAFromFile {
			spa += " (overridden by pidgin.toml)"
		}
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "Domain:", s.Domain)
		output.PrintRow(tw, "Publication:", s.State)
		output.PrintRow(tw, "Hosting:", state)
		output.PrintRow(tw, "Reason:", reason)
		output.PrintRow(tw, "Live Release:", s.Live)
		output.PrintRow(tw, "Names:", strings.Join(s.Names, ", "))
		output.PrintRow(tw, "Canonical:", output.Pstr(s.Canonical))
		output.PrintRow(tw, "SPA:", spa)
		output.PrintRow(tw, "Certificate Expires:", output.Pstr(s.CertExpires))
		tw.Flush()
	})
}

func showSite(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	s, err := c.readSite(ctx, http.MethodGet, nil)
	if err != nil {
		return err
	}
	return s.print(cmd)
}

func updateSite(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	flags := cmd.Flags()
	spa, _ := flags.GetString("spa")
	canonical, _ := flags.GetString("canonical")
	clearCanonical, _ := flags.GetBool("no-canonical")
	var change map[string]any
	switch {
	case flags.Changed("spa"):
		if spa != "auto" && spa != "on" && spa != "off" {
			return errors.New("--spa must be auto, on or off")
		}
		change = map[string]any{"spa": spa}
	case flags.Changed("canonical"):
		name, err := siteDomain(canonical)
		if err != nil {
			return err
		}
		canonical = name
		change = map[string]any{"canonical": name}
	case clearCanonical:
		change = map[string]any{"canonical": nil}
	default:
		return errors.New("nothing to change, use --spa, --canonical or --no-canonical")
	}
	s, err := c.readSite(ctx, http.MethodPatch, change)
	if err != nil {
		return err
	}
	var current string
	if s.Canonical != nil {
		current = *s.Canonical
	}
	if (flags.Changed("spa") && s.SPA != spa) || (!flags.Changed("spa") && current != canonical) {
		return errors.New("the change was not applied, check phctl static site")
	}
	return s.print(cmd)
}

func deleteSite(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	if !c.confirm(cmd, fmt.Sprintf("Delete the site at %s with all its versions and names? It goes offline and cannot be restored.", c.base)) {
		return nil
	}
	if _, err := c.request(ctx, http.MethodDelete, c.path(""), nil, "", nil); err != nil {
		return err
	}
	cmd.Printf("Site %s deleted.\n", c.domain())
	return nil
}
