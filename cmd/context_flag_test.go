package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pidginhost/phctl/internal/config"
	"github.com/pidginhost/phctl/internal/confirm"
)

const severalConnections = `auth_token: default-token-1234
current_context: client-x
contexts:
  client-x: {auth_token: xxxx-token-xxxx, account: x@example.com}
  client-y: {auth_token: yyyy-token-yyyy}
`

func isolateConfig(t *testing.T, content string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PIDGINHOST_API_TOKEN", "")
	t.Setenv("PIDGINHOST_API_URL", "")
	t.Setenv("PHCTL_CONTEXT", "")
	t.Setenv("PHCTL_NO_UPDATE_CHECK", "1")
	dir := filepath.Join(home, ".config", "phctl")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = config.SetContextFlag("", false) })
}

// runRoot runs phctl in-process, then puts the global flags back as a new
// process would find them.
func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs(args)
	defer func() {
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
		for _, name := range []string{"context", "output", "force"} {
			if flag := rootCmd.PersistentFlags().Lookup(name); flag != nil {
				_ = flag.Value.Set(flag.DefValue)
				flag.Changed = false
			}
		}
	}()
	err := rootCmd.Execute()
	return out.String(), err
}

func TestContextFlag(t *testing.T) {
	isolateConfig(t, severalConnections)
	flag := rootCmd.PersistentFlags().Lookup("context")
	if flag == nil {
		t.Fatal("--context is not registered")
		return
	}
	if flag.Shorthand != "" {
		t.Errorf("shorthand = %q, want none", flag.Shorthand)
	}

	out, err := runRoot(t, "auth", "status", "-o", "json", "--context", "client-y")
	if err != nil || !strings.Contains(out, "yyyy...yyyy") {
		t.Errorf("--context client-y: %v, output %q", err, out)
	}
	if _, err = runRoot(t, "auth", "status", "--context", ""); err == nil || !strings.Contains(err.Error(), "--context needs a name") {
		t.Errorf("empty --context: error = %v", err)
	}
	out, err = runRoot(t, "auth", "status", "-o", "json")
	if err != nil || !strings.Contains(out, "xxxx...xxxx") {
		t.Errorf("without --context: %v, output %q", err, out)
	}
}

func TestConfirmLabelIsWired(t *testing.T) {
	isolateConfig(t, severalConnections)
	if got, want := confirm.Label(), "[client-x: x@example.com] "; got != want {
		t.Errorf("confirm.Label() = %q, want %q", got, want)
	}
}

func TestDefaultOutputSurvivesAnUnknownContext(t *testing.T) {
	isolateConfig(t, "auth_token: tok\noutput: json\ncurrent_context: nope\n")
	if got := defaultOutputFormat(); got != "json" {
		t.Errorf("defaultOutputFormat() = %q, want json", got)
	}
}
