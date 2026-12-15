package contextcmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// setup writes a config whose lookups all fail, with client-x active.
func setup(t *testing.T, replace ...string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	content := `auth_token: default-token
api_url: URL
current_context: client-x
contexts:
  client-x: {auth_token: x-token-12345, account: x@example.com, api_url: URL}
  client-y: {auth_token: y-token-12345, api_url: URL}
`
	content = strings.NewReplacer(append(replace, "URL", server.URL)...).Replace(content)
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

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

type options struct {
	format, input string
	force         bool
}

func run(t *testing.T, sub *cobra.Command, opts options, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	if opts.format == "" {
		opts.format = "table"
	}
	root := &cobra.Command{Use: "phctl"}
	root.PersistentFlags().StringP("output", "o", opts.format, "")
	root.PersistentFlags().BoolP("force", "f", opts.force, "")
	cmd := &cobra.Command{Use: "child"}
	root.AddCommand(cmd)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetIn(strings.NewReader(opts.input))
	err = sub.RunE(cmd, args)
	return out.String(), errOut.String(), err
}

func TestListTable(t *testing.T) {
	setup(t)
	stdout, stderr, err := run(t, listCmd, options{})
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"NAME", "ACCOUNT"},
		{"default", "-"},
		{"*", "client-x", "x@example.com"},
		{"client-y", "-"},
	}
	var got [][]string
	for _, line := range strings.Split(strings.TrimRight(stdout, "\n"), "\n") {
		got = append(got, strings.Fields(line))
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want nothing", stderr)
	}
}

func TestListJSON(t *testing.T) {
	setup(t)
	stdout, _, err := run(t, listCmd, options{format: "json"})
	if err != nil {
		t.Fatal(err)
	}
	var got []map[string]any
	if err := json.Unmarshal([]byte(stdout), &got); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{
		{"name": "default", "account": "", "active": false},
		{"name": "client-x", "account": "x@example.com", "active": true},
		{"name": "client-y", "account": "", "active": false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("list = %v, want %v", got, want)
	}
}

func TestListNeverPrintsTokens(t *testing.T) {
	setup(t)
	for _, format := range []string{"table", "json", "yaml"} {
		stdout, stderr, err := run(t, listCmd, options{format: format})
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"token", "x-to", "y-to", "defa...", "..."} {
			if strings.Contains(stdout+stderr, secret) {
				t.Errorf("%s output contains %q: %s", format, secret, stdout)
			}
		}
	}
}

func TestListWithoutConnections(t *testing.T) {
	setup(t)
	t.Setenv("HOME", t.TempDir())
	stdout, _, err := run(t, listCmd, options{})
	if err != nil || stdout != "No connections saved. Run 'phctl auth login'.\n" {
		t.Errorf("text = %q, %v", stdout, err)
	}
	stdout, _, err = run(t, listCmd, options{format: "json"})
	if err != nil || strings.TrimSpace(stdout) != "[]" {
		t.Errorf("JSON = %q, %v, want []", stdout, err)
	}
}

func TestListWarnings(t *testing.T) {
	t.Run("unknown active", func(t *testing.T) {
		setup(t, "current_context: client-x", "current_context: nope")
		stdout, stderr, err := run(t, listCmd, options{})
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(stdout, "*") || !strings.Contains(stdout, "client-y") {
			t.Errorf("stdout = %q, want every row and none active", stdout)
		}
		if !strings.Contains(stderr, `unknown context "nope" (saved: default, client-x, client-y)`) {
			t.Errorf("stderr = %q", stderr)
		}
	})
	t.Run("env token", func(t *testing.T) {
		setup(t)
		t.Setenv("PIDGINHOST_API_TOKEN", "env-token")
		_, stderr, err := run(t, listCmd, options{})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stderr, "PIDGINHOST_API_TOKEN is set and is used instead of the active connection.") {
			t.Errorf("stderr = %q", stderr)
		}
	})
}

func TestUse(t *testing.T) {
	for _, current := range []string{"client-x", "nope"} {
		path := setup(t, "current_context: client-x", "current_context: "+current)
		stdout, stderr, err := run(t, useCmd, options{}, "client-y")
		if err != nil {
			t.Fatal(err)
		}
		if stdout != "Active connection: client-y\n" || stderr != "" {
			t.Errorf("from %s: output %q %q", current, stdout, stderr)
		}
		if !strings.Contains(read(t, path), "current_context: client-y") {
			t.Errorf("from %s: client-y was not stored", current)
		}
	}
}

func TestUseSaysWhenAVariableWins(t *testing.T) {
	for variable, value := range map[string]string{"PHCTL_CONTEXT": "client-x", "PIDGINHOST_API_TOKEN": "env-token"} {
		t.Run(variable, func(t *testing.T) {
			path := setup(t)
			t.Setenv(variable, value)
			_, stderr, err := run(t, useCmd, options{}, "client-y")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stderr, variable) || strings.Contains(stderr, "env-token") {
				t.Errorf("stderr = %q, want a note about %s", stderr, variable)
			}
			if !strings.Contains(read(t, path), "current_context: client-y") {
				t.Error("client-y was not stored")
			}
		})
	}
	t.Run("same context", func(t *testing.T) {
		setup(t)
		t.Setenv("PHCTL_CONTEXT", "client-y")
		if _, stderr, err := run(t, useCmd, options{}, "client-y"); err != nil || stderr != "" {
			t.Errorf("stderr = %q, %v, want nothing", stderr, err)
		}
	})
}

func TestUseUnknown(t *testing.T) {
	setup(t)
	if _, _, err := run(t, useCmd, options{}, "nope"); err == nil || !strings.Contains(err.Error(), `unknown context "nope"`) {
		t.Errorf("error = %v", err)
	}
}

func TestDelete(t *testing.T) {
	t.Run("declined", func(t *testing.T) {
		path := setup(t)
		before := read(t, path)
		_, stderr, err := run(t, deleteCmd, options{input: "n\n"}, "client-x")
		if err != nil {
			t.Fatal(err)
		}
		if want := "Remove connection client-x (x@example.com) from this machine? [y/N]: "; !strings.HasPrefix(stderr, want) {
			t.Errorf("prompt = %q, want %q", stderr, want)
		}
		if read(t, path) != before {
			t.Error("the config file changed")
		}
	})
	t.Run("active, confirmed", func(t *testing.T) {
		path := setup(t)
		stdout, _, err := run(t, deleteCmd, options{input: "y\n"}, "client-x")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(read(t, path), "client-x") {
			t.Error("client-x is still saved")
		}
		for _, want := range []string{"still valid on the server", "Active connection: default"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("stdout = %q, want %q", stdout, want)
			}
		}
	})
	t.Run("inactive, forced", func(t *testing.T) {
		setup(t)
		stdout, stderr, err := run(t, deleteCmd, options{force: true}, "client-y")
		if err != nil {
			t.Fatal(err)
		}
		if stderr != "" {
			t.Errorf("stderr = %q, want no prompt", stderr)
		}
		if strings.Contains(stdout, "Active connection") {
			t.Errorf("stdout = %q, the active connection did not change", stdout)
		}
	})
	t.Run("nothing left to fall back to", func(t *testing.T) {
		setup(t, "auth_token: default-token\n", "")
		stdout, _, err := run(t, deleteCmd, options{force: true}, "client-x")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stdout, "No active connection.") {
			t.Errorf("stdout = %q, want it to say that nothing is active", stdout)
		}
	})
	t.Run("still selected by the variable", func(t *testing.T) {
		setup(t)
		t.Setenv("PHCTL_CONTEXT", "client-y")
		_, stderr, err := run(t, deleteCmd, options{force: true}, "client-y")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stderr, `PHCTL_CONTEXT still selects "client-y"`) {
			t.Errorf("stderr = %q", stderr)
		}
	})
	t.Run("refused before the prompt", func(t *testing.T) {
		setup(t, "current_context: client-x", "current_context: default")
		for name, want := range map[string]string{"nope": "unknown context", "default": "is the active connection"} {
			_, stderr, err := run(t, deleteCmd, options{input: "y\n"}, name)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error = %v, want %q", name, err, want)
			}
			if stderr != "" {
				t.Errorf("%s: asked before refusing: %q", name, stderr)
			}
		}
	})
}
