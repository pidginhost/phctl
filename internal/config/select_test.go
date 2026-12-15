package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const severalConnections = `auth_token: default-token
api_url: https://default.test
current_context: client-x
contexts:
  client-x: {auth_token: x-token, account: x@example.com, api_url: "https://x.test"}
  client-y: {auth_token: y-token}
`

// isolate gives the test its own home and clears everything that selects a
// connection. A non-empty content is written as the config file.
func isolate(t *testing.T, content string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PIDGINHOST_API_TOKEN", "")
	t.Setenv("PIDGINHOST_API_URL", "")
	t.Setenv("PHCTL_CONTEXT", "")
	t.Cleanup(func() { _ = SetContextFlag("", false) })
	if content == "" {
		return
	}
	dir := filepath.Join(home, ".config", "phctl")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func readConfigFile(t *testing.T) string {
	t.Helper()
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func useFlag(t *testing.T, name string) {
	t.Helper()
	if err := SetContextFlag(name, true); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSelection(t *testing.T) {
	tests := []struct {
		name                            string
		flag, envToken, envURL, envName string
		wantToken, wantURL              string
	}{
		{name: "active context", wantToken: "x-token", wantURL: "https://x.test"},
		{name: "variable over active", envName: "client-y", wantToken: "y-token", wantURL: DefaultAPIURL},
		{name: "variable picks default", envName: "default", wantToken: "default-token", wantURL: "https://default.test"},
		{name: "env token over variable", envToken: "env-token", envName: "client-y", wantToken: "env-token", wantURL: "https://default.test"},
		{name: "env token and URL", envToken: "env-token", envURL: "https://env.test", wantToken: "env-token", wantURL: "https://env.test"},
		{name: "env URL over active", envURL: "https://env.test", wantToken: "x-token", wantURL: "https://env.test"},
		{name: "flag over everything", flag: "client-y", envToken: "env-token", envURL: "https://env.test", envName: "default", wantToken: "y-token", wantURL: DefaultAPIURL},
		{name: "flag picks default", flag: "default", envToken: "env-token", envURL: "https://env.test", wantToken: "default-token", wantURL: "https://default.test"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t, severalConnections)
			t.Setenv("PIDGINHOST_API_TOKEN", tt.envToken)
			t.Setenv("PIDGINHOST_API_URL", tt.envURL)
			t.Setenv("PHCTL_CONTEXT", tt.envName)
			if tt.flag != "" {
				useFlag(t, tt.flag)
			}
			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() error: %v", err)
			}
			if cfg.AuthToken != tt.wantToken {
				t.Errorf("AuthToken = %q, want %q", cfg.AuthToken, tt.wantToken)
			}
			if cfg.APIURL != tt.wantURL {
				t.Errorf("APIURL = %q, want %q", cfg.APIURL, tt.wantURL)
			}
		})
	}
}

func TestUnknownContextIsAnError(t *testing.T) {
	stale := strings.Replace(severalConnections, "current_context: client-x", "current_context: nope", 1)
	tests := []struct {
		name, content, flag, env string
	}{
		{name: "flag", content: severalConnections, flag: "nope"},
		{name: "variable", content: severalConnections, env: "nope"},
		{name: "config file", content: stale},
	}
	const want = `unknown context "nope" (saved: default, client-x, client-y)`
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t, tt.content)
			t.Setenv("PHCTL_CONTEXT", tt.env)
			if tt.flag != "" {
				useFlag(t, tt.flag)
			}
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Load() error = %v, want %q", err, want)
			}
			if _, err := Current(); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("Current() error = %v, want %q", err, want)
			}
		})
	}
}

func TestLoadGlobalIgnoresSelection(t *testing.T) {
	isolate(t, "auth_token: tok\noutput: json\nupdate_check: false\ncurrent_context: nope\n")
	cfg, err := LoadGlobal()
	if err != nil {
		t.Fatalf("LoadGlobal() error: %v", err)
	}
	if cfg.Output != "json" {
		t.Errorf("Output = %q, want json", cfg.Output)
	}
	if cfg.UpdateCheckEnabled() {
		t.Error("UpdateCheckEnabled() = true, want false")
	}
}

func TestSetContextFlagRejectsEmpty(t *testing.T) {
	isolate(t, severalConnections)
	if err := SetContextFlag("", true); err == nil || !strings.Contains(err.Error(), "--context needs a name") {
		t.Errorf("error = %v, want --context needs a name", err)
	}
	useFlag(t, "client-y")
	if err := SetContextFlag("", false); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AuthToken != "x-token" {
		t.Errorf("AuthToken = %q, want the active connection again", cfg.AuthToken)
	}
}

func TestValidateContextName(t *testing.T) {
	for _, name := range []string{"a", "client-x", "2024", "a.b_c", strings.Repeat("a", 63)} {
		if err := ValidateContextName(name); err != nil {
			t.Errorf("ValidateContextName(%q) = %v, want nil", name, err)
		}
	}
	for _, name := range []string{"", "-a", ".a", "Client", "a b", "a/b", "a\n", strings.Repeat("a", 64)} {
		if err := ValidateContextName(name); err == nil {
			t.Errorf("ValidateContextName(%q) = nil, want an error", name)
		}
	}
}

func TestCurrent(t *testing.T) {
	tests := []struct {
		name, content, envToken string
		want                    Source
	}{
		{"active context", severalConnections, "", Source{Context: "client-x", Account: "x@example.com", Several: true}},
		{"env token", severalConnections, "env-token", Source{Several: true}},
		{"one connection", "auth_token: tok\n", "", Source{Context: DefaultContext}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t, tt.content)
			t.Setenv("PIDGINHOST_API_TOKEN", tt.envToken)
			got, err := Current()
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("Current() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestSaveKeepsContexts(t *testing.T) {
	isolate(t, severalConnections)
	if err := Save(&Config{AuthToken: "new"}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"default": "new", "client-x": "x-token", "client-y": "y-token"} {
		useFlag(t, name)
		cfg, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		if cfg.AuthToken != want {
			t.Errorf("%s token = %q, want %q", name, cfg.AuthToken, want)
		}
	}
}
