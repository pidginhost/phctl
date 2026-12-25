package static

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	siteJSON  = `{"domain":"demo.example","names":["demo.example","www.demo.example"],"state":"live","spa":"auto","spa_from_file":false,"canonical":null,"live_release":null,"certificate_expires_at":null,"hosting":{"state":"active","reason":null,"checked_at":null}}`
	proofText = "0123456789abcdef0123456789abcdef01234567"
)

func proofFor(name string) string {
	return fmt.Sprintf(`{"code":"txt_needed","message":"private","extra":{"txt_name":"_pidginhost-site.%s","txt_value":"%s"}}`, name, proofText)
}

// Each account operation: the exact request, the output, and the answers that
// must not pass for success.
func TestAccountOperations(t *testing.T) {
	const name, token = "www.demo.example", "tok_1"
	nameJSON := func(state, proof string) string {
		return fmt.Sprintf(`{"name":"%s","state":"%s","proof":"%s"}`, name, state, proof)
	}
	const tokenJSON = `{"id":"tok_1","name":"CI","created_at":"2026-12-25T00:00:00Z","expires_at":"2027-01-31T23:59:59Z"`
	for _, tc := range []struct {
		title              string
		args               []string
		method, path, body string
		code               int
		response           string
		want, failure      string
	}{
		{"site", []string{"site"}, "GET", "/", "", 200, siteJSON, "www.demo.example", ""},
		{"wrong site", []string{"site"}, "GET", "/", "", 200, strings.Replace(siteJSON, "demo.example", "other.example", 1), "", "site record"},
		{"null site", []string{"site"}, "GET", "/", "", 200, "null", "", "malformed"},

		{"spa", []string{"update-site", "--spa", "on"}, "PATCH", "/", `{"spa":"on"}`, 200, strings.Replace(siteJSON, "auto", "on", 1), `"spa": "on"`, ""},
		{"spa not applied", []string{"update-site", "--spa", "on"}, "PATCH", "/", `{"spa":"on"}`, 200, siteJSON, "", "not applied"},
		{"canonical", []string{"update-site", "--canonical", "WWW.demo.example"}, "PATCH", "/", `{"canonical":"www.demo.example"}`, 200, strings.Replace(siteJSON, `"canonical":null`, `"canonical":"www.demo.example"`, 1), `"canonical": "www.demo.example"`, ""},
		{"canonical not applied", []string{"update-site", "--canonical", name}, "PATCH", "/", `{"canonical":"www.demo.example"}`, 200, siteJSON, "", "not applied"},
		{"no canonical", []string{"update-site", "--no-canonical"}, "PATCH", "/", `{"canonical":null}`, 200, siteJSON, `"canonical": null`, ""},
		{"canonical kept", []string{"update-site", "--no-canonical"}, "PATCH", "/", `{"canonical":null}`, 200, strings.Replace(siteJSON, `"canonical":null`, `"canonical":"www.demo.example"`, 1), "", "not applied"},
		{"unknown name", []string{"update-site", "--canonical", name}, "PATCH", "/", `{"canonical":"www.demo.example"}`, 404, `{"code":"name_not_found","message":"private"}`, "", "name_not_found"},

		{"delete site", []string{"delete-site"}, "DELETE", "/", "", 204, "", "deleted", ""},
		{"delete site unclear", []string{"delete-site"}, "DELETE", "/", "", 503, `{"code":"panel_unavailable"}`, "", "panel_unavailable"},
		{"delete site unexpected", []string{"delete-site"}, "DELETE", "/", "", 200, "{}", "", "204"},

		{"names", []string{"names"}, "GET", "/names/", "", 200, `{"results":[` + nameJSON("live", "account") + "]}", name, ""},
		{"null names", []string{"names"}, "GET", "/names/", "", 200, "{}", "", "missing name list"},
		{"add name", []string{"add-name", "WWW.demo.example"}, "POST", "/names/", `{"name":"www.demo.example"}`, 201, nameJSON("live", "account"), name, ""},
		{"add name pending", []string{"add-name", name}, "POST", "/names/", `{"name":"www.demo.example"}`, 201, nameJSON("adding", "account"), "", "confirm"},
		{"add name proof", []string{"add-name", name}, "POST", "/names/", `{"name":"www.demo.example"}`, 409, proofFor(name), "", "value " + proofText + ", then retry phctl static add-name " + name},
		{"add name other proof", []string{"add-name", name}, "POST", "/names/", `{"name":"www.demo.example"}`, 409, proofFor("other.example"), "", "(txt_needed)"},
		{"prove name", []string{"prove-name", name}, "POST", "/names/www.demo.example/prove/", "", 200, nameJSON("live", "txt"), `"proof": "txt"`, ""},
		{"prove name unproved", []string{"prove-name", name}, "POST", "/names/www.demo.example/prove/", "", 200, nameJSON("live", "unclaimed"), "", "confirm"},
		{"prove name proof", []string{"prove-name", name}, "POST", "/names/www.demo.example/prove/", "", 409, proofFor(name), "", "then retry phctl static prove-name " + name},
		{"delete name", []string{"delete-name", name}, "DELETE", "/names/www.demo.example/", "", 204, "", "deleted", ""},
		{"delete main name", []string{"delete-name", name}, "DELETE", "/names/www.demo.example/", "", 409, `{"code":"main_name"}`, "", "main_name"},

		{"delete release", []string{"delete-release", strings.ToUpper(id)}, "DELETE", "/releases/" + id + "/", "", 204, "", "deleted", ""},
		{"delete live release", []string{"delete-release", id}, "DELETE", "/releases/" + id + "/", "", 409, `{"code":"version_live"}`, "", "version_live"},

		{"tokens", []string{"tokens"}, "GET", "/tokens/", "", 200, `{"results":[` + tokenJSON + "}]}", token, ""},
		{"null tokens", []string{"tokens"}, "GET", "/tokens/", "", 200, "{}", "", "missing token list"},
		{"create token", []string{"create-token", "CI", "--expires-on", "2027-01-31"}, "POST", "/tokens/", `{"expires_on":"2027-01-31","name":"CI"}`, 201, tokenJSON + `,"value":"shown-once","deploy_url":"https://panel.example.com/deploys"}`, "shown-once", ""},
		{"create token malformed", []string{"create-token", "CI", "--expires-on", "2027-01-31"}, "POST", "/tokens/", `{"expires_on":"2027-01-31","name":"CI"}`, 201, `{"value":"site-private"`, "", "check phctl static tokens"},
		{"create token without value", []string{"create-token", "CI", "--expires-on", "2027-01-31"}, "POST", "/tokens/", `{"expires_on":"2027-01-31","name":"CI"}`, 201, tokenJSON + "}", "", "check phctl static tokens"},
		{"create token expiry", []string{"create-token", "CI", "--expires-on", "2027-01-31"}, "POST", "/tokens/", `{"expires_on":"2027-01-31","name":"CI"}`, 400, `{"code":"token_expiry"}`, "", "token_expiry"},
		{"delete token", []string{"delete-token", token}, "DELETE", "/tokens/tok_1/", "", 204, "", "deleted", ""},
	} {
		t.Run(tc.title, func(t *testing.T) {
			calls := 0
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				body, _ := io.ReadAll(r.Body)
				if r.Method != tc.method || r.URL.Path != controlSite+tc.path || string(body) != tc.body || r.Header.Get("Authorization") != "Token account-private" {
					t.Errorf("sent %s %s %s", r.Method, r.URL.Path, body)
				}
				w.WriteHeader(tc.code)
				_, _ = io.WriteString(w, tc.response)
			}))
			defer s.Close()
			out, err := run(t, s, append(tc.args, "--service", "7", "--site", "demo.example")...)
			if calls != 1 {
				t.Errorf("%d requests", calls)
			}
			if tc.failure != "" {
				if err == nil || !strings.Contains(err.Error(), tc.failure) || out != "" {
					t.Errorf("out = %q, err = %v, want %q", out, err, tc.failure)
				}
			} else if err != nil || !strings.Contains(out, tc.want) {
				t.Errorf("out = %q, err = %v, want %q", out, err, tc.want)
			}
		})
	}
}

func TestAccountOperationTables(t *testing.T) {
	for _, tc := range []struct {
		args     []string
		response string
		want     []string
	}{
		{[]string{"site"}, strings.Replace(siteJSON, `"spa_from_file":false`, `"spa_from_file":true`, 1), []string{"demo.example, www.demo.example", "<none>", "pidgin.toml"}},
		{[]string{"names"}, `{"results":[{"name":"www.demo.example","state":"live","proof":"account"}]}`, []string{"NAME", "account"}},
		{[]string{"tokens"}, `{"results":[{"id":"tok_1","name":"CI","created_at":"a","expires_at":"b"}]}`, []string{"EXPIRES", "tok_1"}},
		{[]string{"create-token", "CI", "--expires-on", "2027-01-31"}, `{"id":"tok_1","name":"CI","created_at":"a","expires_at":"b","value":"shown-once","deploy_url":""}`, []string{"shown-once", "only once", "hosting panel"}},
	} {
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				w.WriteHeader(201)
			}
			_, _ = io.WriteString(w, tc.response)
		}))
		out, err := run(t, s, append(tc.args, "--service", "7", "--site", "demo.example", "-o", "table")...)
		s.Close()
		for _, want := range tc.want {
			if err != nil || !strings.Contains(out, want) {
				t.Errorf("%s: out = %q, err = %v, want %q", tc.args[0], out, err, want)
			}
		}
	}
}

// The embedded records must stay flat in YAML too.
func TestAccountOperationYAML(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(201)
			_, _ = io.WriteString(w, `{"id":"tok_1","name":"CI","created_at":"a","expires_at":"b","value":"shown-once","deploy_url":""}`)
			return
		}
		_, _ = io.WriteString(w, siteJSON)
	}))
	defer s.Close()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"site"}, "\ndomain: demo.example\n"},
		{[]string{"create-token", "CI", "--expires-on", "2027-01-31"}, "\nname: CI\n"},
	} {
		out, err := run(t, s, append(tc.args, "--service", "7", "--site", "demo.example", "-o", "yaml")...)
		if err != nil || !strings.Contains(out, tc.want) {
			t.Errorf("%s: out = %q, err = %v", tc.args[0], out, err)
		}
	}
}

func TestInvalidOperationInputSendsNothing(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL.Path)
		w.WriteHeader(400)
	}))
	defer s.Close()
	account := []string{"--service", "7", "--site", "demo.example"}
	for _, args := range [][]string{
		{"update-site"}, {"update-site", "--spa", "yes"}, {"update-site", "--spa", "on", "--no-canonical"}, {"update-site", "--canonical", "../x"}, {"update-site", "--no-canonical=false"},
		{"add-name", "../x.example"}, {"prove-name", "../x.example"}, {"delete-name", ".."},
		{"delete-release", "invalid"}, {"delete-token", "../x"},
		{"create-token", "CI"}, {"create-token", " ", "--expires-on", "2027-01-31"}, {"create-token", strings.Repeat("x", 65), "--expires-on", "2027-01-31"}, {"create-token", "CI", "--expires-on", "tomorrow"},
	} {
		if _, err := run(t, s, append(args, account...)...); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	for _, args := range [][]string{
		{"services"}, {"sites"}, {"add", "demo.example"}, {"site"}, {"update-site", "--spa", "on"}, {"delete-site"},
		{"names"}, {"add-name", "www.demo.example"}, {"prove-name", "www.demo.example"}, {"delete-name", "www.demo.example"},
		{"delete-release", id}, {"tokens"}, {"create-token", "CI", "--expires-on", "2027-01-31"}, {"delete-token", "tok_1"},
	} {
		if _, err := run(t, s, append(args, "--deploy-url", s.URL+panelSite+"/deploys")...); err == nil || !strings.Contains(err.Error(), "site token") {
			t.Errorf("%s with a site token: %v", args[0], err)
		}
	}
}

func TestDeclineDeletes(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("contacted server after decline")
		w.WriteHeader(400)
	}))
	defer s.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_URL", s.URL)
	t.Setenv("PIDGINHOST_API_TOKEN", "test")
	for _, args := range [][]string{{"delete-site"}, {"delete-name", "www.demo.example"}, {"delete-release", id}, {"delete-token", "tok_1"}} {
		cmd := newCommand(s.Client(), time.Millisecond)
		var out, diagnostics bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&diagnostics)
		cmd.SetIn(strings.NewReader("n\n"))
		cmd.SetArgs(append(args, "--service", "7", "--site", "demo.example"))
		if err := cmd.Execute(); err != nil || out.Len() != 0 || !strings.Contains(diagnostics.String(), "demo.example") {
			t.Errorf("%s: %v, stdout %q, stderr %q", args[0], err, out.String(), diagnostics.String())
		}
	}
}
