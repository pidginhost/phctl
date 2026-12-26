package hosting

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

type call struct{ method, path, query, body string }

// execute runs the command line as the user types it, so required flags and
// flag validation are part of the test.
func execute(t *testing.T, force bool, stdin string, respond func(call) (int, string), args ...string) ([]call, string, error) {
	t.Helper()
	var calls []call
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		c := call{r.Method, r.URL.Path, r.URL.RawQuery, strings.TrimSpace(string(body))}
		calls = append(calls, c)
		code, payload := respond(c)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(payload))
	}))
	defer server.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)

	if Cmd.Parent() == nil {
		// One root for all runs: cobra caches the parent's flags in each command.
		root := &cobra.Command{Use: "phctl", SilenceUsage: true, SilenceErrors: true}
		root.PersistentFlags().StringP("output", "o", "table", "")
		root.PersistentFlags().BoolP("force", "f", false, "")
		root.AddCommand(Cmd)
	}
	root := Cmd.Parent()
	defer resetFlags(root)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetIn(strings.NewReader(stdin))
	args = append([]string{"hosting"}, args...)
	if force {
		args = append(args, "--force")
	}
	root.SetArgs(args)
	err := root.Execute()
	return calls, out.String(), err
}

func resetFlags(cmd *cobra.Command) {
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		_ = f.Value.Set(f.DefValue)
		f.Changed = false
	})
	for _, sub := range cmd.Commands() {
		resetFlags(sub)
	}
}

func answer(code int, payload string) func(call) (int, string) {
	return func(call) (int, string) { return code, payload }
}

const usageJSON = `{"fetched_at":"2026-12-25T10:00:00Z","package":"Start","metrics":[` +
	`{"key":"disk_quota","label":"Disk space","used":1048576,"limit":2097152,"unit":"MB","percentage":50,"source":"live","near_limit":false},` +
	`{"key":"cpu","label":"CPU peak","used":null,"limit":null,"unit":"%","percentage":null,"faults":3,"source":"lve_samples","near_limit":true}],` +
	`"live_available":true,"lve_available":true,"lve_period":[{"from":"12-24 10:00","to":"12-25 10:00"}],` +
	`"package_limits":{"lve_pmem":1024,"lve_cpu":100},"pressure_detected":true}`

const optionsJSON = `{"results":[{"id":8,"name":"Pro","base_price":12.5,"currency":"EUR","tax_included":false,` +
	`"limits":{"disk_quota":1048576,"databases":"unlimited"},"review_url":"https://portal.example.com/service/7/"}]}`

func TestServiceReads(t *testing.T) {
	for _, tc := range []struct {
		command, payload string
		table            []string
	}{
		{"usage", usageJSON, []string{"Start", "1048576", "2097152", "50", "Disk space", "lve_cpu=100, lve_pmem=1024", "Limit Pressure:  true"}},
		{"upgrade-options", optionsJSON, []string{"Pro", "12.50", "EUR", "databases=unlimited, disk_quota=1048576", "https://portal.example.com/service/7/"}},
	} {
		t.Run(tc.command, func(t *testing.T) {
			calls, out, err := execute(t, false, "", answer(200, tc.payload), "service", tc.command, "7")
			if err != nil {
				t.Fatal(err)
			}
			if len(calls) != 1 || calls[0].method != http.MethodGet || calls[0].path != "/api/hosting/hosting/7/"+tc.command+"/" {
				t.Errorf("calls = %v", calls)
			}
			for _, want := range tc.table {
				if !strings.Contains(out, want) {
					t.Errorf("output lacks %q:\n%s", want, out)
				}
			}
			_, out, err = execute(t, false, "", answer(200, tc.payload), "service", tc.command, "7", "-o", "json")
			if err != nil || !strings.HasPrefix(out, "{") {
				t.Errorf("json: %q, %v", out, err)
			}
			if _, _, err = execute(t, false, "", answer(200, "null"), "service", tc.command, "7"); err == nil || !strings.Contains(err.Error(), "no response") {
				t.Errorf("null: %v", err)
			}
			if _, _, err = execute(t, false, "", answer(409, `{"message":"A plan change is being processed."}`), "service", tc.command, "7"); err == nil || !strings.Contains(err.Error(), "A plan change is being processed.") {
				t.Errorf("refusal: %v", err)
			}
		})
	}
}

func TestServiceIDReachesTheRoute(t *testing.T) {
	calls, _, err := execute(t, false, "", answer(200, `{"message":"ok"}`), "change-password", "7", "--password", "example-password")
	if err != nil || len(calls) != 1 || calls[0].path != "/api/hosting/hosting/7/change-password/" || calls[0].body != `{"password":"example-password"}` {
		t.Errorf("calls = %v, err = %v", calls, err)
	}
}

func TestUpgradeOptionsEmpty(t *testing.T) {
	_, out, err := execute(t, false, "", answer(200, `{"results":[]}`), "service", "upgrade-options", "7", "-o", "json")
	if err != nil || !strings.Contains(out, `"results": []`) {
		t.Errorf("%q, %v", out, err)
	}
}
