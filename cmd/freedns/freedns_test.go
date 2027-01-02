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

// capture runs a command against a server that records the request.
func capture(t *testing.T, command *cobra.Command, domain, reply string) (requests []string, body map[string]any) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reply))
	}))
	defer server.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	t.Setenv("PIDGINHOST_API_URL", server.URL)
	command.SetOut(&bytes.Buffer{})
	command.SetErr(&bytes.Buffer{})
	command.SetIn(strings.NewReader("n\n"))
	if err := command.RunE(command, []string{domain}); err != nil {
		t.Fatalf("RunE: %v", err)
	}
	return requests, body
}

func TestExternalAddRequest(t *testing.T) {
	const reply = `{"domain":"example.test","status":"waiting_for_proof","nameservers":["a.test","b.test"],
		"txt_name":null,"txt_value":null,"ends_at":null}`
	for _, ip := range []string{"", "192.0.2.10"} {
		t.Run("ip="+ip, func(t *testing.T) {
			prev := externalIP
			externalIP = ip
			t.Cleanup(func() { externalIP = prev })
			requests, body := capture(t, externalAddCmd, "example.test", reply)
			if len(requests) != 1 || requests[0] != "POST /api/freedns/dns/add-domain/" {
				t.Fatalf("requests = %v", requests)
			}
			if got, has := body["ip"]; has != (ip != "") || (has && got != ip) || body["domain"] != "example.test" {
				t.Errorf("request body = %v", body)
			}
		})
	}
}

// Removing a domain deletes its zone.
func TestExternalRemoveAsksFirst(t *testing.T) {
	if requests, _ := capture(t, externalRemoveCmd, "example.test", `{"message":"ok"}`); len(requests) != 0 {
		t.Fatalf("sent %v after the answer no", requests)
	}
	forced := &cobra.Command{RunE: externalRemoveCmd.RunE}
	forced.Flags().Bool("force", true, "")
	requests, body := capture(t, forced, "example.test", `{"message":"ok"}`)
	if len(requests) != 1 || requests[0] != "POST /api/freedns/dns/remove-domain/" || body["domain"] != "example.test" {
		t.Fatalf("requests = %v, body = %v", requests, body)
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
