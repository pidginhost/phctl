// Package clitest drives a command tree against a stub API in tests.
package clitest

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Call is one request the stub API received.
type Call struct{ Method, Path, Query, Body string }

func newRoot() *cobra.Command {
	root := &cobra.Command{Use: "phctl", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().StringP("output", "o", "table", "")
	root.PersistentFlags().BoolP("force", "f", false, "")
	return root
}

// Run parses args through the real command tree, so required flags and flag
// groups behave as they do for a user. stdin answers a confirmation prompt.
func Run(t *testing.T, command *cobra.Command, stdin string, respond func(Call) (int, string), args ...string) (calls []Call, out, prompt string, err error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		call := Call{r.Method, r.URL.Path, r.URL.RawQuery, strings.TrimSpace(string(body))}
		calls = append(calls, call)
		code, payload := respond(call)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(payload))
	}))
	defer server.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)

	// Kept between runs: cobra caches a parent's persistent flags in the child.
	root := command.Parent()
	if root == nil {
		root = newRoot()
		root.AddCommand(command)
	}
	defer resetFlags(root)
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetIn(strings.NewReader(stdin))
	root.SetArgs(append([]string{command.Name()}, args...))
	// Never replay a command after the stub closes. Nil would parse os.Args.
	defer root.SetArgs([]string{})
	err = root.Execute()
	return calls, stdout.String(), stderr.String(), err
}

func resetFlags(cmd *cobra.Command) {
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		// Setting an untouched slice flag would append its printed default.
		if !f.Changed {
			return
		}
		// Set appends to slice flags and treats "[]" as a literal argument.
		if slice, ok := f.Value.(pflag.SliceValue); ok && f.DefValue == "[]" {
			_ = slice.Replace(nil)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	})
	for _, child := range cmd.Commands() {
		resetFlags(child)
	}
}

// Answer gives every request the same reply.
func Answer(code int, payload string) func(Call) (int, string) {
	return func(Call) (int, string) { return code, payload }
}

// Case is one command line with the single request and the result it must give.
type Case struct {
	Name    string
	Args    []string
	Code    int
	Reply   string
	Want    Call
	WantOut []string
	WantErr string
}

// RunCases runs each case as a subtest.
func RunCases(t *testing.T, command *cobra.Command, cases []Case) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			code := tc.Code
			if code == 0 {
				code = http.StatusOK
			}
			calls, out, _, err := Run(t, command, "", Answer(code, tc.Reply), tc.Args...)
			if len(calls) != 1 || calls[0] != tc.Want {
				t.Fatalf("requests = %+v, want %+v (err %v)", calls, tc.Want, err)
			}
			if tc.WantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.WantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, tc.WantErr)
				}
				if out != "" {
					t.Errorf("a failed command printed %q", out)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Join(strings.Fields(out), " ")
			for _, want := range tc.WantOut {
				if !strings.Contains(got, want) {
					t.Errorf("output %q is missing %q", got, want)
				}
			}
		})
	}
}

// Refused asserts that a command line fails, or is declined, before any request.
func Refused(t *testing.T, command *cobra.Command, args []string, wantText string) {
	t.Helper()
	calls, out, prompt, err := Run(t, command, "n\n", Answer(http.StatusOK, "{}"), args...)
	if len(calls) != 0 {
		t.Errorf("%v made requests: %+v", args, calls)
	}
	text := prompt
	if err != nil {
		text += err.Error()
	}
	if out != "" || !strings.Contains(text, wantText) {
		t.Errorf("%v: out %q, text %q, want %q", args, out, text, wantText)
	}
}
