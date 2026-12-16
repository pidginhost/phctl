package static

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"unicode/utf8"
)

type limits struct {
	Slice int64 `json:"slice_bytes"`
	Max   int64 `json:"archive_bytes"`
}

type ticket struct {
	ID     string `json:"id"`
	Token  string `json:"ticket"`
	URL    string `json:"upload_url"`
	Limits limits `json:"limits"`
	limits
}

type state struct {
	ID      string   `json:"id" yaml:"id"`
	State   string   `json:"state" yaml:"state"`
	Skipped int      `json:"skipped,omitempty" yaml:"skipped,omitempty"`
	Notices []string `json:"notices,omitempty" yaml:"notices,omitempty"`
	Error   *struct {
		Code string `json:"code" yaml:"code"`
		Line int    `json:"line" yaml:"line"`
	} `json:"error,omitempty" yaml:"error,omitempty"`
}

func (s state) validate(id string) error {
	if s.ID != id {
		return errors.New("mismatched deployment ID")
	}
	switch s.State {
	case "active":
		if s.Error != nil {
			return errors.New("inconsistent status")
		}
	case "pending", "uploading", "applying", "failed", "expired", "kept", "removed":
	default:
		return errors.New("unknown deployment state")
	}
	return nil
}

func (c target) open(ctx context.Context, a *archive, note string) (target, string, int64, error) {
	var zero target
	if utf8.RuneCountInString(note) > 200 {
		return zero, "", 0, errors.New("note exceeds 200 characters")
	}
	data := map[string]any{"note": note}
	if !c.direct {
		data["size"] = a.size
		data["sha256"] = a.sum
	}
	var t ticket
	if _, err := c.request(ctx, http.MethodPost, c.path("/deploys"), data, "", &t); err != nil {
		return zero, "", 0, fmt.Errorf("open deploy: %w", err)
	}
	if !validID.MatchString(t.ID) || t.Token == "" {
		return zero, "", 0, errors.New("invalid deploy ticket")
	}
	path := "/api/static-deploys/" + t.ID
	lim := t.limits
	if c.direct {
		lim = t.Limits
		if t.URL != path {
			return zero, "", 0, errors.New("unexpected panel upload path")
		}
		origin, _ := endpoint(c.base)
		t.URL = origin.Scheme + "://" + origin.Host + path
	}
	u, err := endpoint(t.URL)
	if err != nil || u.Path != path {
		return zero, "", 0, errors.New("unexpected upload endpoint")
	}
	if lim.Slice < 1 || lim.Max < 1 {
		return zero, "", 0, errors.New("missing upload limits")
	}
	if a.size > lim.Max {
		return zero, "", 0, fmt.Errorf("archive exceeds the site's %d byte limit", lim.Max)
	}
	upload := target{http: c.http, base: t.URL, direct: true, auth: "Bearer " + t.Token, interval: c.interval}
	return upload, t.ID, min(lim.Slice, 8<<20), nil
}

func (c target) publish(ctx context.Context, a *archive, note string) (state, error) {
	upload, id, slice, err := c.open(ctx, a, note)
	if err != nil {
		return state{}, err
	}
	result, err := upload.transfer(ctx, a, id, slice)
	if err != nil {
		return state{}, fmt.Errorf("deploy %s: %w", id, err)
	}
	return result, nil
}

func (c target) transfer(ctx context.Context, a *archive, id string, slice int64) (state, error) {
	for offset := int64(0); offset < a.size; {
		end := min(offset+slice, a.size)
		// The transport can still own the previous body after Do returns.
		chunk := make([]byte, end-offset)
		if _, err := io.ReadFull(io.NewSectionReader(a.file, offset, end-offset), chunk); err != nil {
			return state{}, err
		}
		span := fmt.Sprintf("bytes %d-%d/%d", offset, end-1, a.size)
		var ack struct {
			Received int64 `json:"received_bytes"`
		}
		if _, err := c.request(ctx, http.MethodPut, c.base+"/archive", chunk, span, &ack); err != nil {
			return state{}, fmt.Errorf("upload at byte %d: %w", offset, err)
		}
		if ack.Received != end {
			return state{}, fmt.Errorf("panel acknowledged %d bytes, expected %d", ack.Received, end)
		}
		offset = end
	}
	var result state
	if _, err := c.request(ctx, http.MethodPost, c.base+"/finish", map[string]string{"sha256": a.sum}, "", &result); err != nil {
		return state{}, fmt.Errorf("finish: %w", err)
	}
	if err := result.validate(id); err != nil {
		return state{}, err
	}
	if result.State != "applying" {
		return state{}, c.publishFailure(result)
	}
	for {
		if err := c.wait(ctx); err != nil {
			return state{}, err
		}
		var progress state
		if _, err := c.request(ctx, http.MethodGet, c.base, nil, "", &progress); err != nil {
			return state{}, fmt.Errorf("check progress: %w", err)
		}
		if err := progress.validate(id); err != nil {
			return state{}, err
		}
		switch progress.State {
		case "active":
			return progress, nil
		case "applying":
			continue
		default:
			return state{}, c.publishFailure(progress)
		}
	}
}

func (c target) publishFailure(s state) error {
	if s.Error != nil {
		if detail := c.diagnostic(s.Error.Code, s.Error.Line); detail != "" {
			return fmt.Errorf("publish failed (%s)", detail)
		}
	}
	return fmt.Errorf("unexpected deployment state %s", s.State)
}
