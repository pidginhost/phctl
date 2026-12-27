package static

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

type site struct {
	Hosting *client.HostingStatus `json:"hosting,omitempty" yaml:"hosting,omitempty"`
	Domain  string                `json:"domain" yaml:"domain"`
	State   string                `json:"state" yaml:"state"`
	Live    string                `json:"live_release" yaml:"live_release"`
}

type release struct {
	ID      string `json:"id" yaml:"id"`
	Created string `json:"created_at" yaml:"created_at"`
	Note    string `json:"note" yaml:"note"`
	Live    bool   `json:"live" yaml:"live"`
	// The space an earlier version takes by itself, and whether some of its
	// files can no longer be brought back as they were. The size is null when
	// the server does not send it.
	StoredBytes *int64 `json:"stored_bytes" yaml:"stored_bytes"`
	Incomplete  bool   `json:"incomplete" yaml:"incomplete"`
	Activation  *struct {
		State string `json:"state" yaml:"state"`
	} `json:"activation,omitempty" yaml:"activation,omitempty"`
}

func (c target) listSites(ctx context.Context) ([]site, error) {
	var list struct{ Results []site }
	if _, err := c.request(ctx, http.MethodGet, c.path(""), nil, "", &list); err != nil {
		return nil, err
	}
	if list.Results == nil {
		return nil, errors.New("missing site list")
	}
	for _, row := range list.Results {
		if row.Domain == "" || row.State == "" || (row.Live != "" && !validID.MatchString(row.Live)) {
			return nil, errors.New("invalid site record")
		}
	}
	return list.Results, nil
}

func sites(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	rows, err := c.listSites(ctx)
	if err != nil {
		return err
	}
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), rows, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "DOMAIN", "PUBLICATION", "HOSTING", "REASON", "LIVE RELEASE")
		for _, s := range rows {
			state, reason := s.Hosting.Columns()
			output.PrintRow(tw, s.Domain, s.State, state, reason, s.Live)
		}
		tw.Flush()
	})
}

func status(ctx context.Context, c target, cmd *cobra.Command, args []string) error {
	id := strings.ToLower(args[0])
	if !validID.MatchString(id) {
		return errors.New("invalid deployment ID")
	}
	var st state
	if _, err := c.request(ctx, http.MethodGet, c.path("/deploys/"+id), nil, "", &st); err != nil {
		return err
	}
	if err := st.validate(id); err != nil {
		return err
	}
	if st.Error != nil && c.diagnostic(st.Error.Code, st.Error.Line) == "" {
		st.Error = nil
	}
	return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), st, "%s  %s\n", st.ID, st.State)
}

func (c target) versions(ctx context.Context) ([]release, error) {
	var list struct{ Results []release }
	var dst any = &list
	if c.direct {
		dst = &list.Results
	}
	if _, err := c.request(ctx, http.MethodGet, c.path("/releases"), nil, "", dst); err != nil {
		return nil, err
	}
	if list.Results == nil {
		return nil, errors.New("missing release list")
	}
	live := false
	for _, r := range list.Results {
		if !validID.MatchString(r.ID) {
			return nil, errors.New("missing release ID")
		}
		if r.Live {
			if live {
				return nil, errors.New("multiple live releases")
			}
			live = true
		}
	}
	return list.Results, nil
}

func releases(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	rows, err := c.versions(ctx)
	if err != nil {
		return err
	}
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), rows, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "RELEASE", "LIVE", "CREATED", "SPACE", "NOTE")
		for _, r := range rows {
			output.PrintRow(tw, r.ID, r.Live, r.Created, r.space(), fmt.Sprintf("%q", r.Note))
		}
		tw.Flush()
	})
}

func activate(ctx context.Context, c target, cmd *cobra.Command, args []string) error {
	id := strings.ToLower(args[0])
	if !validID.MatchString(id) {
		return errors.New("invalid release ID")
	}
	if !c.confirm(cmd, fmt.Sprintf("Make release %s live at %s?", id, c.base)) {
		return nil
	}
	report := func(row release) error {
		return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), row, "Active release %s\n", row.ID)
	}
	var res release
	var dst any
	if c.direct {
		dst = &res
	}
	post := func(body any) (int, error) {
		return c.request(ctx, http.MethodPost, c.path("/releases/"+id+"/activate"), body, "", dst)
	}
	var refused incompleteVersion
	c.refusal = &refused
	code, err := post(nil)
	c.refusal = nil
	if err != nil && refused.found {
		refused.describe(cmd.ErrOrStderr(), id)
		// --force skips questions, it does not accept a different site.
		if accept, _ := cmd.Flags().GetBool("accept-incomplete"); !accept {
			if !canAsk(cmd) {
				return fmt.Errorf("release %s is incomplete and was not made live, add --accept-incomplete to accept it", id)
			}
			if !c.confirm(cmd, fmt.Sprintf("Make the incomplete release %s live at %s?", id, c.base)) {
				return nil
			}
		}
		code, err = post(map[string]bool{"accept_incomplete": true})
	}
	if err != nil {
		return unclear(err, "releases")
	}
	if c.direct {
		if res.ID != id {
			return errors.New("unexpected activation response")
		}
		if code == http.StatusOK && res.Live {
			return report(res)
		}
		if code != http.StatusAccepted || !res.running() {
			return errors.New("panel did not confirm activation")
		}
	}
	for {
		rows, err := c.versions(ctx)
		if err != nil {
			return err
		}
		var pending, otherLive bool
		for _, row := range rows {
			if row.ID != id {
				otherLive = otherLive || row.Live
				continue
			}
			if row.Live {
				return report(row)
			}
			// Only the first activation can be asynchronous. The portal
			// omits activation metadata, so wait while no release is live.
			pending = !c.direct || row.running()
		}
		if !pending || otherLive {
			return errors.New("requested release is not live")
		}
		if err := c.wait(ctx); err != nil {
			return err
		}
	}
}

func deleteRelease(ctx context.Context, c target, cmd *cobra.Command, args []string) error {
	id := strings.ToLower(args[0])
	if !validID.MatchString(id) {
		return errors.New("invalid release ID")
	}
	if !c.confirm(cmd, fmt.Sprintf("Delete release %s at %s? It can no longer be made live.", id, c.base)) {
		return nil
	}
	if _, err := c.request(ctx, http.MethodDelete, c.path("/releases/"+id), nil, "", nil); err != nil {
		return unclear(err, "releases")
	}
	cmd.Printf("Release %s deleted.\n", id)
	return nil
}

func (r release) running() bool {
	return r.Activation != nil && r.Activation.State == "running"
}

type service struct {
	Hosting  *client.HostingStatus `json:"hosting,omitempty" yaml:"hosting,omitempty"`
	ID       int64                 `json:"id" yaml:"id"`
	Type     string                `json:"type" yaml:"type"`
	Hostname string                `json:"hostname" yaml:"hostname"`
	Status   string                `json:"status" yaml:"status"`
}

func (c target) subscriptions(ctx context.Context) ([]service, error) {
	return cmdutil.FetchAll(func(page int32) ([]service, bool, error) {
		var list struct {
			Results []service
			Next    *string
		}
		path := fmt.Sprintf("%s?type=static&page=%d", c.base, page)
		if _, err := c.request(ctx, http.MethodGet, path, nil, "", &list); err != nil {
			return nil, false, err
		}
		if list.Results == nil {
			return nil, false, errors.New("missing service list")
		}
		for _, row := range list.Results {
			if row.ID <= 0 || row.Type != "static" {
				return nil, false, errors.New("server does not support static service discovery")
			}
		}
		return list.Results, list.Next != nil, nil
	})
}

func services(ctx context.Context, c target, cmd *cobra.Command, _ []string) error {
	rows, err := c.subscriptions(ctx)
	if err != nil {
		return err
	}
	if rows == nil {
		rows = []service{}
	}
	return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), rows, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "ID", "LABEL", "BILLING", "HOSTING", "REASON")
		for _, row := range rows {
			state, reason := row.Hosting.Columns()
			output.PrintRow(tw, row.ID, row.Hostname, row.Status, state, reason)
		}
		tw.Flush()
	})
}
