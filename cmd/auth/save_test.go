package auth

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/config"
)

// fakeAPI serves the session endpoint. An answer is an account email, or an
// HTTP status when it is a number. Unknown tokens get a 401.
func fakeAPI(t *testing.T, answers map[string]string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		answer, ok := answers[strings.TrimPrefix(r.Header.Get("Authorization"), "Token ")]
		switch {
		case !ok:
			w.WriteHeader(http.StatusUnauthorized)
		case answer == "500":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			fmt.Fprintf(w, `{"account_email":%q}`, answer)
		}
	}))
	t.Cleanup(server.Close)
	return server, &requests
}

func setupConfig(t *testing.T, content string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PIDGINHOST_API_TOKEN", "")
	t.Setenv("PIDGINHOST_API_URL", "")
	t.Setenv("PHCTL_CONTEXT", "")
	t.Cleanup(func() { _ = config.SetContextFlag("", false) })
	path := filepath.Join(home, ".config", "phctl", "config.yaml")
	if content == "" {
		return path
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func selectContext(t *testing.T, name string) {
	t.Helper()
	if err := config.SetContextFlag(name, true); err != nil {
		t.Fatal(err)
	}
}

// commandFor returns a command under a root with the global flags.
func commandFor(force bool) (cmd *cobra.Command, stdout, stderr *bytes.Buffer) {
	root := &cobra.Command{Use: "phctl"}
	root.PersistentFlags().BoolP("force", "f", force, "")
	root.PersistentFlags().StringP("output", "o", "table", "")
	cmd = &cobra.Command{Use: "login"}
	root.AddCommand(cmd)
	stdout, stderr = &bytes.Buffer{}, &bytes.Buffer{}
	cmd.SetOut(stdout)
	cmd.SetErr(stderr)
	return cmd, stdout, stderr
}

func TestSaveLoginWithOneConnectionMakesNoRequest(t *testing.T) {
	server, requests := fakeAPI(t, nil)
	path := setupConfig(t, "auth_token: old\napi_url: \"\"\noutput: \"\"\n")
	t.Setenv("PIDGINHOST_API_URL", server.URL)
	target, err := config.ResolveLogin()
	if err != nil {
		t.Fatal(err)
	}
	cmd, stdout, stderr := commandFor(false)
	if err := saveLogin(cmd, target, "tok"); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(t, path), "auth_token: tok\napi_url: \"\"\noutput: \"\"\n"; got != want {
		t.Errorf("config file = %q, want %q", got, want)
	}
	if requests.Load() != 0 {
		t.Errorf("%d requests, want none", requests.Load())
	}
	if stdout.String()+stderr.String() != "" {
		t.Errorf("unexpected output %q %q", stdout, stderr)
	}
}

func TestSaveLoginAddsAConnection(t *testing.T) {
	tests := []struct {
		name, answer          string
		wantErr, wantWarning  string
		wantSaved, wantLabels bool
	}{
		{name: "new account", answer: "x@example.com", wantSaved: true, wantLabels: true},
		{name: "rejected token", answer: "", wantErr: "rejected this token"},
		{name: "API failure", answer: "500", wantWarning: "could not check", wantSaved: true},
		{name: "browser was signed in to the first account", answer: "D@example.com", wantWarning: "same account as \"default\" (D@example.com). If you meant another one, sign in to it in the browser and run: phctl auth login --context client-x -f\n", wantSaved: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			answers := map[string]string{"default-token": "d@example.com"}
			if tt.answer != "" {
				answers["new-token"] = tt.answer
			}
			server, _ := fakeAPI(t, answers)
			path := setupConfig(t, "auth_token: default-token\napi_url: "+server.URL+"\n")
			before := readFile(t, path)
			selectContext(t, "client-x")
			target, err := config.ResolveLogin()
			if err != nil {
				t.Fatal(err)
			}
			cmd, stdout, stderr := commandFor(false)
			err = saveLogin(cmd, target, "new-token")

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error = %v, want %q", err, tt.wantErr)
				}
				if readFile(t, path) != before {
					t.Error("the config file changed")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			after := readFile(t, path)
			if !strings.Contains(after, "new-token") || !strings.Contains(after, "account: d@example.com") {
				t.Errorf("config file:\n%s", after)
			}
			if tt.wantLabels && !strings.Contains(after, "account: x@example.com") {
				t.Errorf("the new account was not stored:\n%s", after)
			}
			if tt.wantWarning == "" && stderr.Len() > 0 || !strings.Contains(stderr.String(), tt.wantWarning) {
				t.Errorf("stderr = %q, want %q", stderr, tt.wantWarning)
			}
			want := "Connection \"client-x\" saved. Active connection: default. To switch: phctl context use client-x\n"
			if stdout.String() != want {
				t.Errorf("stdout = %q, want %q", stdout, want)
			}
		})
	}
}

func TestSaveLoginTakesOverWhenNothingIsActive(t *testing.T) {
	server, _ := fakeAPI(t, map[string]string{"new-token": "x@example.com", "y-token": "y@example.com"})
	setupConfig(t, "api_url: "+server.URL+"\ncontexts:\n  client-y: {auth_token: y-token, api_url: "+server.URL+"}\n")
	selectContext(t, "client-x")
	target, err := config.ResolveLogin()
	if err != nil {
		t.Fatal(err)
	}
	cmd, stdout, _ := commandFor(false)
	if err := saveLogin(cmd, target, "new-token"); err != nil {
		t.Fatal(err)
	}
	if got, want := stdout.String(), "Connection \"client-x\" saved and active.\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestSaveLoginReplacesAConnection(t *testing.T) {
	const differentAccount = `connection "client-x" belongs to x@example.com, but this login is for y@example.com.
To keep both, run: phctl auth login --context NAME
To replace it, repeat the command with -f.
The new token was not saved. If you logged in from the browser, you can delete it from your account's API tokens page`

	tests := []struct {
		name         string
		savedAccount string
		answers      map[string]string
		force        bool
		wantErr      string
	}{
		{name: "same account", savedAccount: "x@example.com", answers: map[string]string{"new-token": "X@Example.com"}},
		{name: "different account", savedAccount: "x@example.com", answers: map[string]string{"new-token": "y@example.com"}, wantErr: differentAccount},
		{name: "different account, forced", savedAccount: "x@example.com", answers: map[string]string{"new-token": "y@example.com"}, force: true},
		{name: "new account unknown", savedAccount: "x@example.com", answers: map[string]string{"new-token": "500"}, wantErr: "could not check"},
		{name: "new account unknown, forced", savedAccount: "x@example.com", answers: map[string]string{"new-token": "500"}, force: true},
		{name: "new token rejected, forced", savedAccount: "x@example.com", answers: nil, force: true, wantErr: "rejected this token"},
		{name: "old account looked up", answers: map[string]string{"new-token": "y@example.com", "old-token": "x@example.com"}, wantErr: differentAccount},
		{name: "old token no longer works", answers: map[string]string{"new-token": "y@example.com"}},
		{name: "old account unknown", answers: map[string]string{"new-token": "y@example.com", "old-token": "500"}, wantErr: "could not check"},
		{name: "old account unknown, forced", answers: map[string]string{"new-token": "y@example.com", "old-token": "500"}, force: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server, _ := fakeAPI(t, tt.answers)
			path := setupConfig(t, "auth_token: default-token\naccount: d@example.com\ncurrent_context: client-x\ncontexts:\n"+
				"  client-x: {auth_token: old-token, account: \""+tt.savedAccount+"\", api_url: "+server.URL+"}\n")
			before := readFile(t, path)
			target, err := config.ResolveLogin()
			if err != nil {
				t.Fatal(err)
			}
			cmd, _, _ := commandFor(tt.force)
			err = saveLogin(cmd, target, "new-token")
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Errorf("error = %v, want %q", err, tt.wantErr)
				}
				if readFile(t, path) != before {
					t.Error("the config file changed")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if after := readFile(t, path); strings.Contains(after, "old-token") || !strings.Contains(after, "new-token") {
				t.Errorf("the token was not replaced:\n%s", after)
			}
		})
	}
}

// PIDGINHOST_API_URL with a forgotten --context must not replace default with a
// token from another server, whatever that server says about the old token.
func TestSaveLoginRefusesAnotherServerForDefault(t *testing.T) {
	for name, answers := range map[string]map[string]string{
		"old token unknown there": {"new-token": "d@example.com"},
		"same email on both":      {"new-token": "d@example.com", "default-token": "d@example.com"},
	} {
		for _, account := range []string{"", "d@example.com"} {
			for _, force := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s, saved account %q, force %v", name, account, force), func(t *testing.T) {
					saved, savedRequests := fakeAPI(t, map[string]string{"default-token": "d@example.com"})
					other, _ := fakeAPI(t, answers)
					path := setupConfig(t, "auth_token: default-token\napi_url: "+saved.URL+"\naccount: \""+account+"\"\ncontexts:\n"+
						"  staging: {auth_token: s-token, account: s@example.com, api_url: "+other.URL+"}\n")
					before := readFile(t, path)
					t.Setenv("PIDGINHOST_API_URL", other.URL)
					target, err := config.ResolveLogin()
					if err != nil {
						t.Fatal(err)
					}
					cmd, _, _ := commandFor(force)
					err = saveLogin(cmd, target, "new-token")
					if force {
						if err != nil || !strings.Contains(readFile(t, path), "new-token") {
							t.Errorf("-f did not replace the token: %v", err)
						}
						return
					}
					if err == nil || !strings.Contains(err.Error(), saved.URL) || !strings.Contains(err.Error(), other.URL) || !strings.Contains(err.Error(), "--context NAME") {
						t.Errorf("error = %v, want both servers and --context NAME", err)
					}
					if readFile(t, path) != before {
						t.Error("the config file changed")
					}
					if savedRequests.Load() != 0 {
						t.Errorf("%d requests to the saved server, want none", savedRequests.Load())
					}
				})
			}
		}
	}
}

// With --context default the login goes to the saved server, but the variable
// still makes it uncertain where the old token is from, so a 401 proves nothing.
func TestSaveLoginDoesNotTrustA401ForAnUncertainServer(t *testing.T) {
	saved, _ := fakeAPI(t, map[string]string{"new-token": "d@example.com"})
	path := setupConfig(t, "auth_token: default-token\napi_url: "+saved.URL+"\ncontexts:\n  x: {auth_token: x-token, account: x@example.com, api_url: "+saved.URL+"}\n")
	before := readFile(t, path)
	t.Setenv("PIDGINHOST_API_URL", "http://127.0.0.1:1")
	selectContext(t, "default")
	target, err := config.ResolveLogin()
	if err != nil {
		t.Fatal(err)
	}
	cmd, _, _ := commandFor(false)
	if err := saveLogin(cmd, target, "new-token"); err == nil || !strings.Contains(err.Error(), "could not check") {
		t.Errorf("error = %v, want a refusal", err)
	}
	if readFile(t, path) != before {
		t.Error("the config file changed")
	}
}

func TestSameEmailOnAnotherServerIsNotADuplicate(t *testing.T) {
	first, _ := fakeAPI(t, nil)
	second, _ := fakeAPI(t, map[string]string{"new-token": "d@example.com"})
	setupConfig(t, "auth_token: default-token\naccount: d@example.com\napi_url: "+first.URL+"\n")
	t.Setenv("PIDGINHOST_API_URL", second.URL)
	selectContext(t, "staging")
	target, err := config.ResolveLogin()
	if err != nil {
		t.Fatal(err)
	}
	cmd, _, stderr := commandFor(false)
	if err := saveLogin(cmd, target, "new-token"); err != nil {
		t.Fatal(err)
	}
	if stderr.Len() > 0 {
		t.Errorf("stderr = %q, want no warning", stderr)
	}
}

func TestSetCmdAddsAContext(t *testing.T) {
	server, _ := fakeAPI(t, map[string]string{"default-token": "d@example.com", "new-token": "x@example.com"})
	path := setupConfig(t, "auth_token: default-token\napi_url: "+server.URL+"\n")
	selectContext(t, "client-x")
	cmd, stdout, _ := commandFor(false)
	cmd.SetIn(strings.NewReader("new-token\n"))
	if err := setCmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, path); !strings.Contains(got, "client-x:") {
		t.Errorf("client-x was not added:\n%s", got)
	}
	if strings.Contains(stdout.String(), "Token saved.") {
		t.Errorf("stdout = %q, want only the connection message", stdout)
	}
}

func TestLoginTokenKeepsItsMessageForOneConnection(t *testing.T) {
	setupConfig(t, "")
	loginToken = "tok"
	t.Cleanup(func() { loginToken = "" })
	cmd, stdout, _ := commandFor(false)
	if err := loginCmd.RunE(cmd, nil); err != nil {
		t.Fatal(err)
	}
	if got, want := stdout.String(), "Authentication configured successfully.\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

func TestBrowserLoginUsesTheConnectionServer(t *testing.T) {
	var opened bool
	mux := http.NewServeMux()
	mux.HandleFunc("/api/auth/cli-session/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			_ = json.NewEncoder(w).Encode(cliSessionCreateResponse{SessionID: "s1", VerificationURL: "https://example.test/verify"})
			return
		}
		_ = json.NewEncoder(w).Encode(cliSessionPollResponse{Status: "approved", TokenKey: "new-token"})
	})
	mux.HandleFunc("/api/account/session/", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, `{"account_email":"x@example.com"}`)
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	path := setupConfig(t, "auth_token: default-token\ncurrent_context: client-x\ncontexts:\n"+
		"  client-x: {auth_token: old-token, account: x@example.com, api_url: "+server.URL+"}\n")
	t.Setenv("PIDGINHOST_API_URL", "http://127.0.0.1:1")

	cmd, stdout, _ := commandFor(false)
	oldOpen, oldInterval := openBrowserFunc, loginPollInterval
	t.Cleanup(func() { openBrowserFunc, loginPollInterval = oldOpen, oldInterval })
	loginPollInterval = 0
	openBrowserFunc = func(string) error {
		opened = strings.Contains(stdout.String(), `Logging in to connection "client-x".`)
		return nil
	}
	if err := browserLogin(cmd); err != nil {
		t.Fatal(err)
	}
	if !opened {
		t.Errorf("the connection was not named before the browser opened: %q", stdout)
	}
	if got := readFile(t, path); !strings.Contains(got, "new-token") || !strings.Contains(got, server.URL) {
		t.Errorf("config file:\n%s", got)
	}
}

func TestLoginRefusesAnInvalidNameBeforeAnyRequest(t *testing.T) {
	server, requests := fakeAPI(t, nil)
	setupConfig(t, "auth_token: default-token\napi_url: "+server.URL+"\n")
	selectContext(t, "Bad Name")
	cmd, _, _ := commandFor(false)
	cmd.SetIn(strings.NewReader("new-token\n"))
	for name, run := range map[string]func() error{
		"browser": func() error { return browserLogin(cmd) },
		"set":     func() error { return setCmd.RunE(cmd, nil) },
		"init":    func() error { return initCmd.RunE(cmd, nil) },
	} {
		if err := run(); err == nil || !strings.Contains(err.Error(), "invalid context name") {
			t.Errorf("%s: error = %v, want an invalid name", name, err)
		}
	}
	if requests.Load() != 0 {
		t.Errorf("%d requests, want none", requests.Load())
	}
}

func TestStatusNamesTheConnection(t *testing.T) {
	const several = "auth_token: default-token-1234\ncurrent_context: client-x\ncontexts:\n" +
		"  client-x: {auth_token: xxxx-token-xxxx, account: x@example.com}\n"
	const apiLine = "API URL: " + config.DefaultAPIURL + "\n"
	tests := []struct {
		name, content, envToken, wantText string
		wantJSON                          map[string]any
	}{
		{"several", several, "",
			"Authenticated (token: xxxx...xxxx)\n" + apiLine + "Context: client-x\nAccount: x@example.com\n",
			map[string]any{"context": "client-x", "account": "x@example.com"}},
		{"several, env token", several, "envv-token-envv",
			"Authenticated (token: envv...envv)\n" + apiLine + "Context: none (PIDGINHOST_API_TOKEN is set)\n",
			map[string]any{"context": nil, "account": nil}},
		{"one", "auth_token: default-token-1234\n", "",
			"Authenticated (token: defa...1234)\n" + apiLine,
			map[string]any{"context": nil, "account": nil}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupConfig(t, tt.content)
			t.Setenv("PIDGINHOST_API_TOKEN", tt.envToken)
			cmd, stdout, _ := commandFor(false)
			if err := statusCmd.RunE(cmd, nil); err != nil {
				t.Fatal(err)
			}
			if stdout.String() != tt.wantText {
				t.Errorf("text = %q, want %q", stdout, tt.wantText)
			}

			cmd, stdout, _ = commandFor(false)
			_ = cmd.Root().PersistentFlags().Set("output", "json")
			if err := statusCmd.RunE(cmd, nil); err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			for field, want := range tt.wantJSON {
				if got[field] != want {
					t.Errorf("%s = %v, want %v", field, got[field], want)
				}
			}
		})
	}
}
