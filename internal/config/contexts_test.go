package config

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

const oneConnection = "auth_token: default-token\n"

func loadWith(t *testing.T, name string) *Config {
	t.Helper()
	useFlag(t, name)
	defer func() { _ = SetContextFlag("", false) }()
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with %s: %v", name, err)
	}
	return cfg
}

func TestConnections(t *testing.T) {
	stale := strings.Replace(severalConnections, "current_context: client-x", "current_context: nope", 1)
	all := func(active, serverUnknown bool) []Connection {
		return []Connection{
			{Name: "default", AuthToken: "default-token", APIURL: "https://default.test", ServerUnknown: serverUnknown},
			{Name: "client-x", AuthToken: "x-token", Account: "x@example.com", APIURL: "https://x.test", Active: active},
			{Name: "client-y", AuthToken: "y-token", APIURL: DefaultAPIURL},
		}
	}
	tests := []struct {
		name, content, envURL string
		want                  []Connection
	}{
		{"several", severalConnections, "", all(true, false)},
		{"env URL makes the server of default uncertain", severalConnections, "https://env.test", all(true, true)},
		{"env URL is the saved one", severalConnections, "https://default.test/", all(true, false)},
		{"unknown active", stale, "", all(false, false)},
		{"none", "", "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t, tt.content)
			t.Setenv("PIDGINHOST_API_URL", tt.envURL)
			got, err := Connections()
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tt.want) || (len(got) > 0 && !reflect.DeepEqual(got, tt.want)) {
				t.Errorf("Connections() =\n%+v\nwant\n%+v", got, tt.want)
			}
		})
	}
}

func TestResolveLogin(t *testing.T) {
	tests := []struct {
		name, content, flag, envURL, envName string
		wantName, wantURL                    string
		wantOld, wantSeveral                 bool
	}{
		{name: "first login", envURL: "https://env.test", wantName: "default", wantURL: "https://env.test"},
		{name: "renew the only one", content: oneConnection, wantName: "default", wantURL: DefaultAPIURL, wantOld: true},
		{name: "add a second", content: oneConnection, flag: "client-x", wantName: "client-x", wantURL: DefaultAPIURL, wantSeveral: true},
		{name: "add on another server", content: oneConnection, flag: "client-x", envURL: "https://env.test", wantName: "client-x", wantURL: "https://env.test", wantSeveral: true},
		{name: "first login is named", flag: "client-x", wantName: "client-x", wantURL: DefaultAPIURL},
		{name: "renew the active context on its own server", content: severalConnections, envURL: "https://env.test", wantName: "client-x", wantURL: "https://x.test", wantOld: true, wantSeveral: true},
		{name: "add inherits the top-level URL", content: severalConnections, flag: "new", wantName: "new", wantURL: "https://default.test", wantSeveral: true},
		{name: "variable selects", content: severalConnections, envName: "client-y", wantName: "client-y", wantURL: DefaultAPIURL, wantOld: true, wantSeveral: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolate(t, tt.content)
			t.Setenv("PIDGINHOST_API_URL", tt.envURL)
			t.Setenv("PHCTL_CONTEXT", tt.envName)
			if tt.flag != "" {
				useFlag(t, tt.flag)
			}
			got, err := ResolveLogin()
			if err != nil {
				t.Fatal(err)
			}
			if got.Name != tt.wantName || got.APIURL != tt.wantURL || got.Several != tt.wantSeveral || (got.Old != nil) != tt.wantOld {
				t.Errorf("ResolveLogin() = %+v, want name %q, URL %q, old %v, several %v", got, tt.wantName, tt.wantURL, tt.wantOld, tt.wantSeveral)
			}
		})
	}

	t.Run("unknown variable", func(t *testing.T) {
		isolate(t, severalConnections)
		t.Setenv("PHCTL_CONTEXT", "nope")
		if _, err := ResolveLogin(); err == nil || !strings.Contains(err.Error(), `unknown context "nope"`) {
			t.Errorf("error = %v, want unknown context", err)
		}
	})
	t.Run("invalid new name", func(t *testing.T) {
		isolate(t, severalConnections)
		useFlag(t, "Bad Name")
		if _, err := ResolveLogin(); err == nil || !strings.Contains(err.Error(), "invalid context name") {
			t.Errorf("error = %v, want invalid name", err)
		}
	})
}

// login resolves and saves the way the auth commands do.
func login(t *testing.T, flag, token, account string) bool {
	t.Helper()
	if flag != "" {
		useFlag(t, flag)
		defer func() { _ = SetContextFlag("", false) }()
	}
	target, err := ResolveLogin()
	if err != nil {
		t.Fatal(err)
	}
	madeActive, err := SaveLogin(target, token, account)
	if err != nil {
		t.Fatal(err)
	}
	return madeActive
}

func TestSaveLoginSingleConnectionKeepsTheFileFormat(t *testing.T) {
	isolate(t, "")
	login(t, "", "tok", "me@example.com")
	if got := readConfigFile(t); got != singleConnectionFile {
		t.Errorf("config file = %q, want %q", got, singleConnectionFile)
	}
}

func TestSaveLoginAddsAContext(t *testing.T) {
	isolate(t, severalConnections)
	t.Setenv("PIDGINHOST_API_URL", "https://z.test")
	if login(t, "client-z", "z-token", "z@example.com") {
		t.Error("madeActive = true, want the active connection kept")
	}
	t.Setenv("PIDGINHOST_API_URL", "")
	for name, want := range map[string][2]string{
		"default":  {"default-token", "https://default.test"},
		"client-x": {"x-token", "https://x.test"},
		"client-y": {"y-token", DefaultAPIURL},
		"client-z": {"z-token", "https://z.test"},
	} {
		cfg := loadWith(t, name)
		if cfg.AuthToken != want[0] || cfg.APIURL != want[1] {
			t.Errorf("%s = %q at %q, want %q at %q", name, cfg.AuthToken, cfg.APIURL, want[0], want[1])
		}
	}
	src, err := Current()
	if err != nil || src.Context != "client-x" {
		t.Errorf("Current() = %+v, %v, want client-x", src, err)
	}
}

func TestSaveLoginWithoutAnActiveTokenSwitches(t *testing.T) {
	isolate(t, "")
	if !login(t, "client-x", "x-token", "") {
		t.Error("madeActive = false, want true")
	}
	if got := readConfigFile(t); !strings.Contains(got, "current_context: client-x") {
		t.Errorf("config file does not make client-x active:\n%s", got)
	}
}

func TestSaveLoginStoresOnlyNonStandardURL(t *testing.T) {
	isolate(t, oneConnection)
	login(t, "client-x", "x-token", "")
	if got := readConfigFile(t); strings.Contains(got, DefaultAPIURL) {
		t.Errorf("standard URL was written:\n%s", got)
	}
}

// A renewed token whose account is unknown must not keep the old label.
func TestSaveLoginReplacesTheAccount(t *testing.T) {
	isolate(t, severalConnections)
	login(t, "client-x", "x2-token", "")
	src, err := Current()
	if err != nil {
		t.Fatal(err)
	}
	if src.Account != "" {
		t.Errorf("Account = %q, want it cleared", src.Account)
	}
	login(t, "default", "d2-token", "d@example.com")
	useFlag(t, "default")
	if src, err = Current(); err != nil || src.Account != "d@example.com" {
		t.Errorf("Current() = %+v, %v, want d@example.com", src, err)
	}
}

func TestNumericContextNameSurvives(t *testing.T) {
	isolate(t, oneConnection)
	login(t, "2024", "num-token", "")
	login(t, "client-x", "x-token", "")
	if got := loadWith(t, "2024").AuthToken; got != "num-token" {
		t.Errorf("token = %q, want num-token", got)
	}
}

func TestSetAccounts(t *testing.T) {
	isolate(t, severalConnections)
	if err := SetAccounts(map[string]string{"default": "d@example.com", "client-y": "y@example.com", "gone": "g@example.com"}); err != nil {
		t.Fatal(err)
	}
	conns, err := Connections()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range conns {
		got[c.Name] = c.Account
	}
	want := map[string]string{"default": "d@example.com", "client-x": "x@example.com", "client-y": "y@example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("accounts = %v, want %v", got, want)
	}
}

func TestUseContext(t *testing.T) {
	isolate(t, severalConnections)
	if err := UseContext("client-y"); err != nil {
		t.Fatal(err)
	}
	if got := readConfigFile(t); !strings.Contains(got, "current_context: client-y") {
		t.Errorf("client-y is not active:\n%s", got)
	}
	if err := UseContext("default"); err != nil {
		t.Fatal(err)
	}
	before := readConfigFile(t)
	if strings.Contains(before, "current_context") {
		t.Errorf("default should not be written:\n%s", before)
	}
	if err := UseContext("nope"); err == nil || !strings.Contains(err.Error(), `unknown context "nope"`) {
		t.Errorf("error = %v, want unknown context", err)
	}
	if readConfigFile(t) != before {
		t.Error("a failed switch changed the file")
	}

	isolate(t, "current_context: client-x\ncontexts:\n  client-x: {auth_token: x-token}\n")
	if err := UseContext("default"); err == nil {
		t.Error("switching to default without a token should fail")
	}
}

func TestDeleteContext(t *testing.T) {
	t.Run("active", func(t *testing.T) {
		isolate(t, severalConnections)
		if err := DeleteContext("client-x"); err != nil {
			t.Fatal(err)
		}
		got := readConfigFile(t)
		if strings.Contains(got, "client-x") || strings.Contains(got, "current_context") {
			t.Errorf("client-x is still there:\n%s", got)
		}
	})
	t.Run("inactive, then the last one", func(t *testing.T) {
		isolate(t, severalConnections)
		if err := DeleteContext("client-y"); err != nil {
			t.Fatal(err)
		}
		if src, err := Current(); err != nil || src.Context != "client-x" {
			t.Errorf("Current() = %+v, %v, want client-x", src, err)
		}
		if err := DeleteContext("client-x"); err != nil {
			t.Fatal(err)
		}
		if got := readConfigFile(t); strings.Contains(got, "contexts") {
			t.Errorf("empty contexts section left behind:\n%s", got)
		}
	})
	t.Run("default while active", func(t *testing.T) {
		isolate(t, oneConnection)
		if err := DeleteContext("default"); err == nil || !strings.Contains(err.Error(), `"default" is the active connection`) {
			t.Errorf("error = %v, want a refusal", err)
		}
	})
	t.Run("default while active by name", func(t *testing.T) {
		isolate(t, "current_context: default\n"+oneConnection)
		if err := DeleteContext("default"); err == nil {
			t.Error("deleting the active connection should fail")
		}
	})
	t.Run("default while inactive", func(t *testing.T) {
		isolate(t, "account: d@example.com\n"+severalConnections)
		if err := DeleteContext("default"); err != nil {
			t.Fatal(err)
		}
		got := readConfigFile(t)
		if strings.Contains(got, "default-token") || strings.Contains(got, "d@example.com") {
			t.Errorf("default is still there:\n%s", got)
		}
		if !strings.Contains(got, "https://default.test") {
			t.Errorf("top-level api_url was lost:\n%s", got)
		}
	})
	t.Run("unknown", func(t *testing.T) {
		isolate(t, severalConnections)
		if err := DeleteContext("nope"); err == nil || !strings.Contains(err.Error(), `unknown context "nope"`) {
			t.Errorf("error = %v, want unknown context", err)
		}
	})
}

func TestFailedWriteLeavesFileUntouched(t *testing.T) {
	isolate(t, severalConnections)
	before := readConfigFile(t)
	failure := errors.New("simulated write failure")
	old := writeAtomic
	writeAtomic = func(string, []byte, os.FileMode) error { return failure }
	t.Cleanup(func() { writeAtomic = old })

	target, err := ResolveLogin()
	if err != nil {
		t.Fatal(err)
	}
	_, saveErr := SaveLogin(target, "new", "")
	for name, err := range map[string]error{
		"SaveLogin":     saveErr,
		"UseContext":    UseContext("client-y"),
		"DeleteContext": DeleteContext("client-y"),
	} {
		if !errors.Is(err, failure) {
			t.Errorf("%s error = %v, want the write failure", name, err)
		}
	}
	if readConfigFile(t) != before {
		t.Error("the file changed although the write failed")
	}
}
