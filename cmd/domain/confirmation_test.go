package domain

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

func TestRegistrationOmitsUnspecifiedYears(t *testing.T) {
	calls, _, err := execute(t, true, "", createAnswer, "create", "example.ro",
		"--nameservers", "ns1.example.com,ns2.example.com", "--registrant-id", "12")
	if err != nil || len(calls) != 2 {
		t.Fatalf("calls = %d, err = %v", len(calls), err)
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal([]byte(calls[1].body), &body); err != nil {
		t.Fatal(err)
	}
	if _, sent := body["years"]; sent {
		t.Error("sent years without --years")
	}
}

func TestRegistrationDoesNotPrintEchoedContact(t *testing.T) {
	_, out, err := execute(t, true, "", func(c call) (int, string) {
		if c.method == "GET" {
			return 200, registrantJSON
		}
		return 201, `{"contact":{"email":"marker@example.com"}}`
	}, "create", "example.ro", "--nameservers", "ns1.example.com,ns2.example.com", "--registrant-id", "12")
	if err == nil || out != "" || !strings.Contains(err.Error(), "check phctl domain get example.ro") ||
		strings.Contains(err.Error(), "marker@example.com") {
		t.Fatal("expected a warning without the echoed contact")
	}
}

func TestDomainConfirmationResponses(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	previous := domainCreateRegistrant
	domainCreateRegistrant = 12
	defer func() { domainCreateRegistrant = previous }()
	for _, tc := range []struct {
		name, urlSuffix            string
		command                    *cobra.Command
		status                     int
		contentType, body, wantErr string
	}{
		{"trailing slash", "/", domainCreateCmd, 201, "application/json", `{"domain":"example.ro","nameservers":"ns1.example.com,ns2.example.com"}`, ""},
		{"create application/xml page", "", domainCreateCmd, 201, "application/xml", "<?xml version=\"1.0\"?><Error><Code>Busy</Code></Error>", "check phctl domain get example.ro"},
		{"create text/html page", "", domainCreateCmd, 201, "text/html", "<html>Busy</html>", "check phctl domain get example.ro"},
		{"renew application/xml page", "", domainRenewCmd, 200, "application/xml", "<?xml version=\"1.0\"?><Error><Code>Busy</Code></Error>", "check phctl domain get example.ro"},
		{"renew text/html page", "", domainRenewCmd, 200, "text/html", "<html>Busy</html>", "check phctl domain get example.ro"},
		{"transfer application/xml page", "", domainTransferCmd, 200, "application/xml", "<?xml version=\"1.0\"?><Error><Code>Busy</Code></Error>", "transferring domain"},
		{"transfer text/html page", "", domainTransferCmd, 200, "text/html", "<html>Busy</html>", "transferring domain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(registrantJSON))
					return
				}
				if tc.command == domainCreateCmd && r.URL.Path != "/api/domain/domain/" {
					http.NotFound(w, r)
					return
				}
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			t.Setenv("PIDGINHOST_API_URL", server.URL+tc.urlSuffix)
			cmd := &cobra.Command{}
			cmd.Flags().Bool("force", true, "")
			var out bytes.Buffer
			cmd.SetOut(&out)
			err := tc.command.RunE(cmd, []string{"example.ro"})
			if tc.wantErr == "" {
				if err != nil || out.String() != "Domain registered: example.ro\n" {
					t.Fatalf("out = %q, err = %v", out.String(), err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.wantErr) || out.Len() != 0 {
				t.Fatalf("out = %q, err = %v", out.String(), err)
			}
		})
	}
}

func TestRegistrationChecksRegistrantAndLabel(t *testing.T) {
	for _, tc := range []struct {
		name, contact, result string
		wantCalls             int
	}{
		{"wrong registrant", strings.Replace(registrantJSON, `"id":12`, `"id":13`, 1), `{"domain":"example"}`, 1},
		{"wrong label", registrantJSON, `{"domain":"other"}`, 2},
		{"null label", registrantJSON, `{"domain":null}`, 2},
		{"trailing data", registrantJSON, `{"domain":"example"}{}`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, out, err := execute(t, true, "", func(c call) (int, string) {
				if c.method == "GET" {
					return 200, tc.contact
				}
				return 201, tc.result
			}, "create", "example.ro", "--nameservers", "ns1.example.com,ns2.example.com", "--registrant-id", "12")
			if err == nil || out != "" || len(calls) != tc.wantCalls {
				t.Fatalf("calls = %d, out = %q, err = %v", len(calls), out, err)
			}
		})
	}
}

func TestRegistrationRejectsNonpositivePeriod(t *testing.T) {
	for _, years := range []string{"0", "-1"} {
		calls, _, err := execute(t, true, "", createAnswer, "create", "example.ro", "--years", years,
			"--nameservers", "ns1.example.com,ns2.example.com", "--registrant-id", "12")
		if err == nil || len(calls) != 0 {
			t.Errorf("--years %s sent %d requests, err = %v", years, len(calls), err)
		}
	}
}

func TestRenewalRequiresConfirmationForRequestedYears(t *testing.T) {
	for _, years := range []string{"0", "-1"} {
		calls, _, err := execute(t, true, "", answer(200, "{}"), "renew", "example.ro", "--years", years)
		if err == nil || len(calls) != 0 {
			t.Errorf("--years %s sent %d requests, err = %v", years, len(calls), err)
		}
	}
	const confirmed = `{"status":"Domain renewed for 1 years successfully."}`
	for _, tc := range []struct {
		code int
		body string
	}{
		{200, `{"status":"failed"}`}, {200, strings.Replace(confirmed, "1", "2", 1)},
		{200, confirmed + "x"}, {201, confirmed}, {202, `{"years":1,"status":"pending"}`}, {204, ""}, {502, "gateway error"},
	} {
		_, out, err := execute(t, true, "", answer(tc.code, tc.body), "renew", "example.ro")
		if err == nil || !strings.Contains(err.Error(), "check phctl domain get example.ro") || out != "" {
			t.Errorf("%d %q: out = %q, err = %v", tc.code, tc.body, out, err)
		}
	}
	_, out, err := execute(t, true, "", answer(200, confirmed), "renew", "example.ro", "-o", "json")
	var got map[string]string
	if err != nil || json.Unmarshal([]byte(out), &got) != nil || got["status"] != "Domain renewed for 1 years successfully." {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestTransferRequiresCompleteOKResponse(t *testing.T) {
	for _, status := range []int{200, 201} {
		_, out, err := execute(t, true, "", answer(status, `{"auth_code":"example-marker"}`), "transfer", "example.ro", "--auth-code", "example-marker")
		if err == nil || out != "" || strings.Contains(err.Error(), "example-marker") {
			t.Fatalf("HTTP %d: expected an error without the transfer code", status)
		}
	}
	for _, tc := range []struct {
		code int
		body string
	}{
		{200, `{"success":true}{}`}, {201, `{"domain":"example.ro","auth_code":"code","success":true}`}, {204, ""},
	} {
		_, out, err := execute(t, true, "", answer(tc.code, tc.body), "transfer", "example.ro", "--auth-code", "code")
		if err == nil || out != "" {
			t.Errorf("%d %q: out = %q, err = %v", tc.code, tc.body, out, err)
		}
	}
}

func TestTransferPrintsOnlyConfirmation(t *testing.T) {
	for _, format := range []string{"json", "yaml"} {
		_, out, err := execute(t, true, "", answer(200, `{"success":true,"auth_code":"example-marker"}`),
			"transfer", "example.ro", "--auth-code", "example-marker", "-o", format)
		var got map[string]bool
		if err != nil || yaml.Unmarshal([]byte(out), &got) != nil || len(got) != 1 || !got["success"] {
			t.Errorf("%s: expected confirmation without the transfer code", format)
		}
	}
}

func TestRegistrantUpdateRejectsIgnoredChange(t *testing.T) {
	for _, flags := range [][]string{{"--company", ""}, {"--email", "new@example.com"}, {"--postal-code", "400002"}} {
		_, out, err := execute(t, false, "", answer(200, registrantJSON), append([]string{"registrant", "update", "12"}, flags...)...)
		if err == nil || out != "" {
			t.Errorf("%s: out = %q, err = %v", flags[0], out, err)
		}
	}
}
