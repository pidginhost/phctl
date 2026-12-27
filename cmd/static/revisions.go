package static

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

// The switch for earlier versions of a subscription's sites. Versions and
// Bytes are null when the hosting server does not answer.
type revisionState struct {
	Available *bool  `json:"available" yaml:"available"`
	Enabled   *bool  `json:"enabled" yaml:"enabled"`
	Keep      int    `json:"keep" yaml:"keep"`
	Pending   *bool  `json:"pending" yaml:"pending"`
	Versions  *int64 `json:"versions" yaml:"versions"`
	Bytes     *int64 `json:"bytes" yaml:"bytes"`
}

var errRevisionsUnsupported = errors.New("earlier versions are not available for this service yet: its hosting server does not support them")

func (c target) revisions(ctx context.Context, method string, body any) (revisionState, error) {
	var s revisionState
	_, err := c.request(ctx, method, c.path(""), body, "", &s)
	var refused *statusError
	switch {
	case errors.As(err, &refused) && refused.status == http.StatusNotFound:
		return s, errors.New("earlier versions are not available for this service: the server does not offer them (HTTP 404, check --service)")
	case refused != nil && refused.code == "node_unsupported":
		return s, errRevisionsUnsupported
	case err != nil && method == http.MethodPut:
		return s, unclear(err, "revisions")
	case err != nil:
		return s, err
	case s.Available == nil || s.Enabled == nil || s.Pending == nil:
		return s, errors.New("invalid earlier versions response")
	case method == http.MethodPut && !*s.Available:
		// Nothing was switched, whatever the rest of the answer says.
		return s, errRevisionsUnsupported
	}
	return s, nil
}

func (s revisionState) print(w io.Writer) {
	tw := output.NewTabWriter(w)
	defer tw.Flush()
	if !*s.Available {
		output.PrintRow(tw, "Earlier versions:", "not available for this service")
		return
	}
	choice := "off"
	if *s.Enabled {
		choice = fmt.Sprintf("on, up to %d per site", s.Keep)
	}
	versions, space := "unknown", "unknown"
	if s.Versions != nil {
		versions = fmt.Sprint(*s.Versions)
	}
	if s.Bytes != nil {
		space = formatBytes(*s.Bytes)
	}
	output.PrintRow(tw, "Earlier versions:", choice)
	output.PrintRow(tw, "Versions:", versions)
	output.PrintRow(tw, "Space:", space)
	if *s.Pending {
		output.PrintRow(tw, "Hosting server:", "choice not confirmed yet")
	}
}

func showRevisions(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	s, err := c.revisions(ctx, http.MethodGet, nil)
	if err != nil {
		return err
	}
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), s, s.print)
}

func revisionsOn(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	s, err := c.revisions(ctx, http.MethodPut, map[string]any{"enabled": true})
	if err != nil {
		return err
	}
	if !*s.Enabled {
		return errors.New("the change was not applied, check phctl static revisions")
	}
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), s, func(w io.Writer) {
		fmt.Fprintf(w, "Earlier versions are on for service %d, up to %d per site.\n", c.service, s.Keep)
		if *s.Pending {
			fmt.Fprintln(w, "The hosting server has not confirmed this yet.")
		}
	})
}

func revisionsOff(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	s, err := c.revisions(ctx, http.MethodGet, nil)
	if err != nil {
		return err
	}
	if !*s.Available {
		return errRevisionsUnsupported
	}
	done := "Earlier versions are already off for service %d.\n"
	if *s.Enabled {
		// A publish can add a version while the question is open, and it is deleted too.
		lost := "This deletes all earlier versions on all its sites. Their number and size cannot be read right now."
		switch {
		case s.Versions != nil && *s.Versions == 0:
			lost = "There are none right now. Any that exist when you confirm are deleted."
		case s.Versions != nil && s.Bytes != nil:
			noun := "versions"
			if *s.Versions == 1 {
				noun = "version"
			}
			lost = fmt.Sprintf("This deletes %d earlier %s (%s) from all its sites, and any added before you confirm.", *s.Versions, noun, formatBytes(*s.Bytes))
		}
		if !c.confirm(cmd, fmt.Sprintf("Turn off earlier versions for service %d? %s", c.service, lost)) {
			return nil
		}
		s, err = c.revisions(ctx, http.MethodPut, map[string]any{"enabled": false, "delete_versions": true})
		if err != nil {
			return err
		}
		if *s.Enabled {
			return errors.New("the change was not applied, check phctl static revisions")
		}
		done = "Earlier versions are off for service %d.\n"
	}
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), s, func(w io.Writer) {
		fmt.Fprintf(w, done, c.service)
		if *s.Pending {
			waiting := "The hosting server has not confirmed this yet."
			switch {
			case s.Versions == nil:
				waiting += " Any kept versions are removed once it does."
			case *s.Versions > 0:
				waiting += " Kept versions are removed once it does."
			}
			fmt.Fprintln(w, waiting)
		}
	})
}

// The files an incomplete version can no longer bring back as they were.
type incompleteVersion struct {
	found bool
	// Set once the refusal's count and paths are read.
	listed bool
	count  int
	paths  []string
}

const (
	maxRefusal = 1 << 20
	maxPaths   = 20
)

// read takes only the count and the paths from a refusal. The client area puts
// them in "extra", the panel in "data" or beside its error code. Details that
// cannot be read leave the refusal unlisted.
func (v *incompleteVersion) read(body []byte, panel bool) {
	v.found = true
	if len(body) > maxRefusal {
		return
	}
	var outer map[string]json.RawMessage
	if json.Unmarshal(body, &outer) != nil {
		return
	}
	if !panel {
		body = outer["extra"]
	} else if data, ok := outer["data"]; ok {
		body = data
	}
	var details struct {
		Count *int
		Paths []string
	}
	if json.Unmarshal(body, &details) != nil || details.Count == nil {
		return
	}
	v.listed = true
	v.paths = details.Paths[:min(len(details.Paths), maxPaths)]
	v.count = max(*details.Count, len(v.paths))
}

// describe lists the files. Customers name them, so each one is quoted.
func (v incompleteVersion) describe(w io.Writer, id string) {
	switch {
	case !v.listed:
		fmt.Fprintf(w, "Release %s is incomplete, but the list of affected files could not be read.\n", id)
	case v.count == 0:
		fmt.Fprintf(w, "Release %s is marked incomplete: some of its files may not be as they were.\n", id)
	case v.count == 1:
		fmt.Fprintf(w, "Release %s is incomplete: 1 file cannot be brought back as it was.\n", id)
	default:
		fmt.Fprintf(w, "Release %s is incomplete: %d files cannot be brought back as they were.\n", id, v.count)
	}
	for _, p := range v.paths {
		fmt.Fprintf(w, "  %q\n", p)
	}
	if more := v.count - len(v.paths); more > 0 && len(v.paths) > 0 {
		fmt.Fprintf(w, "  and %d more\n", more)
	}
	fmt.Fprintln(w, "If it goes live, changed files stay as they are now and missing files stay out.")
}

// canAsk reports whether someone can answer a further question. A script's
// input is not a terminal, and --force says nobody is there.
func canAsk(cmd *cobra.Command) bool {
	if cmdutil.Force(cmd) {
		return false
	}
	f, ok := cmd.InOrStdin().(*os.File)
	return !ok || term.IsTerminal(int(f.Fd()))
}

// space is the SPACE column of a release: what an earlier version takes by itself.
// Zero can also mean that the server has not measured it, so it is not shown as a size.
func (r release) space() string {
	size := "-"
	switch {
	case r.Live:
	case r.StoredBytes == nil:
		size = "unknown"
	case *r.StoredBytes > 0:
		size = formatBytes(*r.StoredBytes)
	}
	if r.Incomplete {
		size += " (incomplete)"
	}
	return size
}

func formatBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	value, unit := float64(n)/1024, 0
	for value >= 1024 && unit < 3 {
		value /= 1024
		unit++
	}
	return fmt.Sprintf("%.1f %s", value, [...]string{"KiB", "MiB", "GiB", "TiB"}[unit])
}
