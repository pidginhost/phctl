package compute

import (
	"strings"
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"
)

func TestServerPowerConfirmsFirst(t *testing.T) {
	for _, tc := range []struct {
		name, action, stdin string
		force               bool
		sent                int
	}{
		{"declined", "stop", "n\n", false, 0},
		{"no answer", "reboot", "", false, 0},
		{"start declined", "start", "n\n", false, 0},
		{"accepted", "shutdown", "y\n", false, 1},
		{"forced", "reboot", "", true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"server", "power", "5", "--action", tc.action}
			wantPrompt := `Run power action "` + tc.action + `" on server 5? [y/N]: `
			if tc.force {
				args = append(args, "--force")
				wantPrompt = ""
			}
			calls, out, prompt, err := clitest.Run(t, Cmd, tc.stdin, clitest.Answer(200, `{"status":"ok"}`), args...)
			if err != nil || len(calls) != tc.sent {
				t.Fatalf("err = %v, requests = %d, want %d", err, len(calls), tc.sent)
			}
			if prompt != wantPrompt {
				t.Errorf("prompt = %q, want %q", prompt, wantPrompt)
			}
			if tc.sent == 0 {
				if out != "" {
					t.Errorf("declined action printed %q", out)
				}
				return
			}
			if !strings.Contains(out, "executed on server 5") {
				t.Errorf("output = %q", out)
			}
			want := clitest.Call{Method: "POST", Path: "/api/cloud/servers/5/power-management/", Body: `{"action":"` + tc.action + `"}`}
			if calls[0] != want {
				t.Errorf("request = %+v, want %+v", calls[0], want)
			}
		})
	}
}

func TestServerPowerEscapesActionInPrompt(t *testing.T) {
	clitest.Refused(t, Cmd, []string{"server", "power", "5", "--action", "stop\r\nstart"},
		`Run power action "stop\r\nstart" on server 5? [y/N]`)
}
