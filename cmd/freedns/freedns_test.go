package freedns

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/pidginhost/phctl/internal/clitest"
)

func TestFreeDNSCommandStructure(t *testing.T) {
	if Cmd.Use != "freedns" {
		t.Errorf("Use = %q, want %q", Cmd.Use, "freedns")
	}
	found := false
	for _, a := range Cmd.Aliases {
		if a == "fdns" {
			found = true
		}
	}
	if !found {
		t.Errorf("Aliases = %v, want to contain 'fdns'", Cmd.Aliases)
	}
}

func TestFreeDNSSubcommands(t *testing.T) {
	names := map[string]bool{}
	for _, c := range Cmd.Commands() {
		names[c.Name()] = true
	}
	for _, want := range []string{"domain", "external", "record"} {
		if !names[want] {
			t.Errorf("missing subcommand %q", want)
		}
	}
}

func TestDomainSubcommands(t *testing.T) {
	names := map[string]bool{}
	for _, c := range domainCmd.Commands() {
		names[c.Name()] = true
	}
	for _, want := range []string{"list", "activate", "deactivate"} {
		if !names[want] {
			t.Errorf("domain missing subcommand %q", want)
		}
	}
}

func TestExternalSubcommands(t *testing.T) {
	names := map[string]bool{}
	for _, c := range externalCmd.Commands() {
		names[c.Name()] = true
	}
	for _, want := range []string{"list", "add", "remove"} {
		if !names[want] {
			t.Errorf("external missing subcommand %q", want)
		}
	}
}

func TestExternalAddRequest(t *testing.T) {
	const reply = `{"domain":"example.test","status":"waiting_for_proof","nameservers":["a.test","b.test"],
		"txt_name":null,"txt_value":null,"ends_at":null}`
	const path = "/api/freedns/dns/add-domain/"
	add := clitest.Call{Method: "POST", Path: path, Body: `{"domain":"example.test"}`}
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "empty zone", Args: []string{"external", "add", "example.test"}, Reply: reply, Want: add},
		{Name: "with IP", Args: []string{"external", "add", "example.test", "--ip", "192.0.2.10"}, Reply: reply,
			Want: clitest.Call{Method: "POST", Path: path, Body: `{"domain":"example.test","ip":"192.0.2.10"}`}},
		{Name: "already added", Args: []string{"external", "add", "example.test"}, Code: http.StatusBadRequest,
			Reply: `{"domain":["Already in this account."]}`, Want: add, WantErr: "Already in this account."},
	})
}

func TestExternalAddHelp(t *testing.T) {
	help := externalAddCmd.Long
	if !strings.Contains(help, "freedns external list") || !strings.Contains(help, "replaces the address") {
		t.Errorf("help should point to list and say what adding again does: %s", help)
	}
}

func TestExternalRemoveAsksFirst(t *testing.T) {
	reply := clitest.Answer(200, `{"message":"Request cancelled."}`)
	calls, out, _, err := clitest.Run(t, Cmd, "n\n", reply, "external", "remove", "example.test")
	if err != nil || len(calls) != 0 || out != "" {
		t.Fatalf("declined removal: requests = %+v, output = %q, err = %v", calls, out, err)
	}
	clitest.Refused(t, Cmd, []string{"external", "remove", "example.test\r\nother.test"},
		`Remove "example.test\r\nother.test" from FreeDNS? This cancels a pending request or deletes the zone and all its DNS records. [y/N]`)
	for _, force := range []bool{false, true} {
		args := []string{"external", "remove", "example.test"}
		input := "y\n"
		if force {
			args = append(args, "--force")
			input = "n\n"
		}
		calls, out, prompt, err := clitest.Run(t, Cmd, input, reply, args...)
		want := clitest.Call{Method: "POST", Path: "/api/freedns/dns/remove-domain/", Body: `{"domain":"example.test"}`}
		if err != nil || len(calls) != 1 || calls[0] != want || out != "Request cancelled.\n" || (prompt == "") != force {
			t.Errorf("%v: requests = %+v, output = %q, prompt = %q, err = %v", args, calls, out, prompt, err)
		}
	}
}

func TestRecordSubcommands(t *testing.T) {
	names := map[string]bool{}
	for _, c := range recordCmd.Commands() {
		names[c.Name()] = true
	}
	for _, want := range []string{"list", "create", "delete"} {
		if !names[want] {
			t.Errorf("record missing subcommand %q", want)
		}
	}
}

func TestActivateFlags(t *testing.T) {
	f := domainActivateCmd.Flags().Lookup("ip")
	if f == nil {
		t.Fatal("missing --ip flag on activate command")
	}
	if f.Annotations[cobra.BashCompOneRequiredFlag] != nil {
		t.Error("--ip must be optional: without it the zone starts empty")
	}
}

// The API reads a missing ip as "start with an empty zone" and rejects "".
func TestActivateSendsIPOnlyWhenGiven(t *testing.T) {
	for _, tc := range []struct {
		ip      string
		wantKey bool
	}{{"", false}, {"192.0.2.10", true}} {
		t.Run("ip="+tc.ip, func(t *testing.T) {
			var body map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&body)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"domain":"example.test","source":"internal","message":"ok"}`))
			}))
			defer server.Close()
			t.Setenv("HOME", t.TempDir())
			t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
			t.Setenv("PIDGINHOST_API_URL", server.URL)

			prev := activateIP
			activateIP = tc.ip
			t.Cleanup(func() { activateIP = prev })
			domainActivateCmd.SetOut(&bytes.Buffer{})
			if err := domainActivateCmd.RunE(domainActivateCmd, []string{"example.test"}); err != nil {
				t.Fatalf("RunE: %v", err)
			}
			if _, has := body["ip"]; has != tc.wantKey {
				t.Errorf("request body %v: ip present = %v, want %v", body, has, tc.wantKey)
			}
		})
	}
}

func TestRecordCreateFlags(t *testing.T) {
	for _, flag := range []string{"domain", "type", "name"} {
		f := recordCreateCmd.Flags().Lookup(flag)
		if f == nil {
			t.Fatalf("missing --%s flag on record create command", flag)
		}
	}
}

func TestRecordCommandsRequireSource(t *testing.T) {
	for _, command := range []*cobra.Command{recordListCmd, recordCreateCmd, recordDeleteCmd} {
		t.Run(command.Name(), func(t *testing.T) {
			// Supply every other required flag without making an API call.
			command.Flags().VisitAll(func(flag *pflag.Flag) {
				changed := flag.Changed
				t.Cleanup(func() { flag.Changed = changed })
				flag.Changed = flag.Name != "source"
			})
			if err := command.ValidateRequiredFlags(); err == nil || !strings.Contains(err.Error(), "source") {
				t.Fatalf("missing --source: error = %v, want required flag error", err)
			}
			command.Flags().Lookup("source").Changed = true
			if err := command.ValidateRequiredFlags(); err != nil {
				t.Fatalf("supplied --source: %v", err)
			}
		})
	}
}
