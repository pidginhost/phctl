package identity

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pidginhost/phctl/internal/config"
)

// api answers the session endpoint per token and records the tokens it saw.
type api struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
}

func newAPI(t *testing.T, answers map[string]string) *api {
	t.Helper()
	a := &api{}
	a.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Token ")
		a.mu.Lock()
		a.seen = append(a.seen, token)
		a.mu.Unlock()
		if r.Method != http.MethodGet || r.URL.Path != "/api/account/session/" {
			http.NotFound(w, r)
			return
		}
		answer, ok := answers[token]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprintln(w, answer)
	}))
	t.Cleanup(a.Close)
	return a
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PIDGINHOST_API_TOKEN", "")
	t.Setenv("PIDGINHOST_API_URL", "")
	t.Setenv("PHCTL_CONTEXT", "")
	path := filepath.Join(home, ".config", "phctl", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLookup(t *testing.T) {
	server := newAPI(t, map[string]string{"good-token": `{"actor_email":"me@example.com","account_email":"x@example.com"}`})
	got, err := Lookup(context.Background(), server.URL+"/", "good-token")
	if err != nil {
		t.Fatal(err)
	}
	if got != "x@example.com" {
		t.Errorf("Lookup() = %q, want x@example.com", got)
	}
}

func TestLookupRejectedToken(t *testing.T) {
	server := newAPI(t, nil)
	_, err := Lookup(context.Background(), server.URL, "secret-token")
	if !errors.Is(err, ErrTokenRejected) {
		t.Errorf("error = %v, want ErrTokenRejected", err)
	}
}

func TestLookupOtherFailures(t *testing.T) {
	for name, handler := range map[string]http.HandlerFunc{
		"500":         func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) },
		"403":         func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(403) },
		"not JSON":    func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "<html>") },
		"no account":  func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, `{"account_email":""}`) },
		"echoes auth": func(w http.ResponseWriter, r *http.Request) { http.Error(w, r.Header.Get("Authorization"), 500) },
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(handler)
			defer server.Close()
			_, err := Lookup(context.Background(), server.URL, "secret-token")
			if err == nil || errors.Is(err, ErrTokenRejected) {
				t.Fatalf("error = %v, want a failure other than ErrTokenRejected", err)
			}
			if strings.Contains(err.Error(), "secret-token") {
				t.Errorf("the token leaked into the error: %v", err)
			}
		})
	}
}

func TestFillMissing(t *testing.T) {
	first := newAPI(t, map[string]string{"default-token": `{"account_email":"d@example.com"}`})
	second := newAPI(t, map[string]string{"y-token": `{"account_email":"y@example.com"}`})
	path := writeConfig(t, "auth_token: default-token\napi_url: "+first.URL+"\ncontexts:\n"+
		"  client-x: {auth_token: x-token, account: x@example.com}\n"+
		"  client-y: {auth_token: y-token, api_url: "+second.URL+"}\n")

	conns, err := FillMissing(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range conns {
		got = append(got, c.Name+"="+c.Account)
	}
	if want := "default=d@example.com client-x=x@example.com client-y=y@example.com"; strings.Join(got, " ") != want {
		t.Errorf("accounts = %v, want %s", got, want)
	}
	if strings.Join(first.seen, ",") != "default-token" || strings.Join(second.seen, ",") != "y-token" {
		t.Errorf("tokens reached the wrong server: %v and %v", first.seen, second.seen)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "d@example.com") || !strings.Contains(string(data), "y@example.com") {
		t.Errorf("accounts were not stored:\n%s", data)
	}
}

func TestFillMissingDoesNotWriteForOneConnection(t *testing.T) {
	server := newAPI(t, map[string]string{"tok": `{"account_email":"me@example.com"}`})
	content := "auth_token: tok\napi_url: " + server.URL + "\n"
	path := writeConfig(t, content)
	conns, err := FillMissing(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(conns) != 1 || conns[0].Account != "me@example.com" {
		t.Errorf("connections = %+v, want the account filled in", conns)
	}
	if data, _ := os.ReadFile(path); string(data) != content {
		t.Errorf("config file changed to:\n%s", data)
	}
}

func TestFillMissingGivesUpOnASilentServer(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer server.Close()
	defer close(release)
	old := Timeout
	Timeout = 50 * time.Millisecond
	t.Cleanup(func() { Timeout = old })
	writeConfig(t, "auth_token: default-token\napi_url: "+server.URL+"\ncontexts:\n"+
		"  client-x: {auth_token: x-token, api_url: "+server.URL+"}\n")

	start := time.Now()
	conns, err := FillMissing(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("took %s", elapsed)
	}
	if len(conns) != 2 || conns[0] != (config.Connection{Name: "default", AuthToken: "default-token", APIURL: server.URL, Active: true}) {
		t.Errorf("connections = %+v", conns)
	}
}

// PIDGINHOST_API_URL is how a connection on another server is added. The token
// of default must not follow it there, nor go to a server it may not be from.
func TestFillMissingKeepsDefaultAwayFromTheEnvServer(t *testing.T) {
	saved := newAPI(t, nil)
	other := newAPI(t, nil)
	writeConfig(t, "auth_token: default-token\napi_url: "+saved.URL+"\ncontexts:\n"+
		"  staging: {auth_token: s-token, account: s@example.com, api_url: "+other.URL+"}\n")
	t.Setenv("PIDGINHOST_API_URL", other.URL)
	conns, err := FillMissing(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(conns) != 2 || conns[0].Account != "" {
		t.Errorf("connections = %+v, want default without an account", conns)
	}
	if len(saved.seen)+len(other.seen) != 0 {
		t.Errorf("tokens were sent: %v and %v", saved.seen, other.seen)
	}
}
