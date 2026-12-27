package static

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/pidginhost/phctl/internal/config"
)

const uuidPattern = "[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}"

var (
	deployPath = regexp.MustCompile("^/api/account/domains/(?i:" + uuidPattern + ")/static-site/deploys$")
	// Canonical form only: IDs are compared with the server's own.
	validID    = regexp.MustCompile("^" + uuidPattern + "$")
	proofValue = regexp.MustCompile("^[a-f0-9]{40}$")
	validCode  = regexp.MustCompile("^[a-z][a-z0-9_]{0,63}$")
	validToken = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")
	label      = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
)

// Upload targets carry only the ticket, even when another origin issued it.
type target struct {
	http       *http.Client
	base, auth string
	direct     bool
	interval   time.Duration
	command    string
	// The name whose DNS challenge may be shown if the server asks for proof.
	claims string
	// Set while activating, the one call whose refusal may list files.
	refusal *incompleteVersion
	// The subscription of an account command.
	service int64
}

type options struct {
	caFile            string
	deployURL, domain string
	service           int64
	timeout           time.Duration
}

func endpoint(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") {
		return nil, errors.New("expected an HTTPS endpoint without credentials, query or fragment")
	}
	return u, nil
}

func (o *options) connect(ctx context.Context, client *http.Client, interval time.Duration, command string) (target, error) {
	var c target
	if o.timeout <= 0 {
		return c, errors.New("--timeout must be positive")
	}
	safe := *client
	if o.caFile != "" {
		data, err := os.ReadFile(o.caFile)
		if err != nil {
			return c, err
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(data) {
			return c, errors.New("no certificates in --ca-file")
		}
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
		safe.Transport = transport
	}
	safe.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	c.http = &safe
	c.interval = interval
	c.command = command
	if o.deployURL != "" {
		switch command {
		case "deploy", "status", "releases", "activate":
		default:
			return c, fmt.Errorf("phctl static %s needs a signed-in PidginHost account, a site token with --deploy-url cannot do this", command)
		}
		if o.service != 0 || o.domain != "" {
			return c, errors.New("use either --deploy-url or --service and --site")
		}
		u, err := endpoint(o.deployURL)
		if err != nil || !deployPath.MatchString(u.Path) {
			return c, errors.New("expected the HTTPS deploy URL from the site's CI token page")
		}
		token := os.Getenv("SITE_TOKEN")
		if token == "" {
			return c, errors.New("set SITE_TOKEN to the scoped panel token")
		}
		c.base = strings.TrimSuffix(o.deployURL, "/deploys")
		c.auth = "Bearer " + token
		c.direct = true
		return c, nil
	}
	cfg, err := config.Load()
	if err != nil {
		return c, err
	}
	if cfg.AuthToken == "" {
		return c, errors.New("sign in with phctl auth login first")
	}
	if _, err = endpoint(cfg.APIURL); err != nil {
		return c, err
	}
	c.base = strings.TrimRight(cfg.APIURL, "/") + "/api/hosting/hosting/"
	c.auth = "Token " + cfg.AuthToken
	if command == "services" {
		if o.service != 0 || o.domain != "" {
			return c, errors.New("omit --service and --site when listing services")
		}
		return c, nil
	}
	var domain string
	revisions := command == "revisions" || strings.HasPrefix(command, "revisions ")
	switch {
	case command == "sites" || command == "add":
		if o.domain != "" {
			return c, errors.New("omit --site when listing or adding sites")
		}
	case revisions:
		if o.domain != "" {
			return c, errors.New("omit --site, earlier versions are switched for the whole service, not for one site")
		}
	default:
		domain, err = siteDomain(o.domain)
		if err != nil {
			return c, err
		}
	}
	serviceID := o.service
	if serviceID == 0 {
		serviceID, err = c.selectService(ctx, domain)
		if err != nil {
			return c, err
		}
	}
	c.service = serviceID
	if revisions {
		c.base += fmt.Sprintf("%d/revisions", serviceID)
		return c, nil
	}
	c = c.forService(serviceID)
	if domain != "" {
		c.base += "/" + domain
	}
	return c, nil
}

func siteDomain(raw string) (string, error) {
	domain := strings.ToLower(raw)
	parts := strings.Split(domain, ".")
	if len(parts) < 2 || len(domain) > 253 {
		return "", errors.New("provide a domain (use --site for an existing website)")
	}
	for _, p := range parts {
		if !label.MatchString(p) {
			return "", errors.New("invalid domain, use ASCII or punycode")
		}
	}
	return domain, nil
}

func (c target) path(suffix string) string {
	if c.direct {
		return c.base + suffix
	}
	return c.base + suffix + "/"
}

func (c target) diagnostic(code string, line int) string {
	if !validCode.MatchString(code) || strings.Contains(c.auth, code) {
		return ""
	}
	if line > 0 {
		return fmt.Sprintf("%s, line %d", code, line)
	}
	return code
}

// statusError is a refusal reduced to what is safe to show.
type statusError struct {
	status int
	code   string
	detail string
}

func (e *statusError) Error() string {
	if e.detail != "" {
		return fmt.Sprintf("HTTP %d (%s)", e.status, e.detail)
	}
	return fmt.Sprintf("HTTP %d", e.status)
}

// unclear is for a refused change. The server can store a change and then fail
// to finish it, and answers that with a 5xx. check names the command that shows it.
func unclear(err error, check string) error {
	var refused *statusError
	if errors.As(err, &refused) && refused.status >= 500 {
		return fmt.Errorf("%w: the change may still have been made, check phctl static %s before you repeat it", err, check)
	}
	return err
}

// Never include a response body or redirect location in diagnostics. An
// opening response contains a bearer secret even if the JSON is invalid.
func (c target) request(ctx context.Context, method, path string, body any, span string, dst any) (int, error) {
	var reader io.Reader
	if chunk, ok := body.([]byte); ok {
		reader = bytes.NewReader(chunk)
	} else if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, path, reader)
	if err != nil {
		return 0, errors.New("invalid endpoint")
	}
	req.Header.Set("Authorization", c.auth)
	req.Header.Set("Accept", "application/json")
	if span != "" {
		req.Header.Set("Content-Range", span)
		req.Header.Set("Content-Type", "application/octet-stream")
	} else if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, errors.New("static hosting request failed, check connectivity and TLS trust")
	}
	defer resp.Body.Close()
	maxResponse := int64(2 << 20)
	if _, ok := dst.(*inventoryResponse); ok {
		maxResponse = 3 << 20
	}
	buf, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil && ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil || int64(len(buf)) > maxResponse {
		return 0, errors.New("invalid static hosting response")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var failure struct {
			Code, Error string
			Line        int
			Extra       struct {
				Name  string `json:"txt_name"`
				Value string `json:"txt_value"`
			}
		}
		refused := &statusError{status: resp.StatusCode}
		if json.Unmarshal(buf, &failure) == nil {
			if c.direct {
				failure.Code, failure.Line = failure.Error, 0
			}
			// The one actionable DNS challenge is safe to show only for the exact
			// name just requested. Never echo the server's free-form error text.
			if c.claims != "" && resp.StatusCode == http.StatusConflict &&
				failure.Code == "txt_needed" && failure.Extra.Name == "_pidginhost-site."+c.claims &&
				proofValue.MatchString(failure.Extra.Value) && !strings.Contains(c.auth, failure.Extra.Value) {
				return 0, fmt.Errorf("add a DNS TXT record named %s with value %s, then retry phctl static %s %s", failure.Extra.Name, failure.Extra.Value, c.command, c.claims)
			}
			if detail := c.diagnostic(failure.Code, failure.Line); detail != "" {
				refused.code, refused.detail = failure.Code, detail
			}
			if c.refusal != nil && refused.code == "revision_incomplete" {
				c.refusal.read(buf, c.direct)
			}
		}
		return 0, refused
	}
	if dst == nil {
		if resp.StatusCode != 204 {
			return 0, errors.New("expected HTTP 204")
		}
		return resp.StatusCode, nil
	}
	if c.direct {
		var envelope struct{ Data json.RawMessage }
		if err = json.Unmarshal(buf, &envelope); err != nil {
			return 0, errors.New("invalid panel response")
		}
		buf = envelope.Data
	}
	if bytes.Equal(bytes.TrimSpace(buf), []byte("null")) || json.Unmarshal(buf, dst) != nil {
		return 0, errors.New("missing or malformed static hosting response")
	}
	return resp.StatusCode, nil
}

func (c target) wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(c.interval):
		return nil
	}
}
