package email

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"
)

const (
	testAccountToken = "not-a-real-account-token"
	testSecret       = "example-secret-not-a-credential"

	serviceJSON = `{"id":5,"tier":"pro","status":"active","sandbox_mode":true,"auto_suspended":false,` +
		`"auto_suspend_reason":"","msgs_sent_24h":3,"msgs_sent_30d":40,"bounce_rate_pct":"1.25",` +
		`"complaint_rate_pct":"0.02","dedicated_ip_addon":false,"quota_monthly":100000,"price_monthly_eur":39.5}`
	domainJSON = `{"id":7,"name":"mail.example.com","status":"verifying","dns_source":"manual","use_inbound":false,` +
		`"dkim_selector":"sel1","dkim_record":"v=DKIM1; p=abc","dkim_previous_selector":"","dkim_previous_retire_at":null,` +
		`"return_path_record":"rp.example.net","spf_record":"",` +
		`"dmarc_record":"v=DMARC1; p=none","verified_at":null,"last_check_at":"2026-12-01T10:00:00Z",` +
		`"last_check_errors":["spf_status"]}`
	apiCredentialJSON = `{"id":9,"label":"ci","key_prefix":"phme_abc","last_used_at":null,"active":true,` +
		`"created_at":"2026-12-01T10:00:00Z","revoked_at":null}`
	smtpCredentialJSON = `{"id":9,"label":"ci","username":"user-1@email","active":true,` +
		`"created_at":"2026-12-01T10:00:00Z","revoked_at":null}`
	sandboxJSON     = `{"id":9,"address":"a@example.com","verified_at":null,"created_at":"2026-12-01T10:00:00Z"}`
	suppressionJSON = `{"id":9,"address":"a@example.com","reason":"complaint","detail":"asked","created_at":"2026-12-01T10:00:00Z"}`
	routeJSON       = `{"id":9,"domain":7,"pattern":"sales","mode":"webhook","webhook_url":"https://example.com/hook",` +
		`"forward_to":"","active":true,"created_at":"2026-12-01T10:00:00Z"}`
	statsJSON = `{"start":"2026-12-01","end":"2026-12-02",` +
		`"totals":{"sent":11,"delivered":10,"hard_bounce":1,"soft_bounce":0,"complaint":0,"opened":4,"clicked":2,"rejected":0},` +
		`"days":[{"day":"2026-12-01","sent":11,"delivered":10,"hard_bounce":1,"soft_bounce":0,"complaint":0,"opened":4,"clicked":2,"rejected":0}],` +
		`"reputation":{"bounce_rate_pct":"1.25","complaint_rate_pct":"0.02","msgs_sent_24h":3,"msgs_sent_30d":40}}`
	sentJSON = `{"message_id":"abc@example.com","queued_at":"2026-12-01T10:00:00Z","status":"queued",` +
		`"messages":[{"address":"b@example.com","message_id":"abc@example.com","status":"queued"}]}`
	messageJSON = `{"message_id":"m-77","recipient":"b@example.com","status":"bounced","reason":"no such user",` +
		`"last_event_at":"2026-12-01T10:00:00Z","events":[` +
		`{"status":"deferred","time":"2026-12-01T09:00:00Z","bounce_type":"","classification":"","response_code":null,"response_text":""},` +
		`{"status":"bounced","time":"2026-12-01T10:00:00Z","bounce_type":"hard","classification":"InvalidRecipient","response_code":550,"response_text":"no such user"}]}`
	messagesJSON = `{"results":[{"message_id":"m-77","recipient":"b@example.com","status":"bounced","reason":"no such user",` +
		`"last_event_at":"2026-12-01T10:00:00Z"}],"count":1,"page":1,"per_page":200}`
)

func pageOf(items string) string {
	return `{"count":1,"next":null,"previous":null,"results":[` + items + `]}`
}

func with(doc, old, new string) string {
	if !strings.Contains(doc, old) {
		panic("fixture has no " + old)
	}
	return strings.Replace(doc, old, new, 1)
}

// One root for every run: cobra keeps the first --output and --force it merged
// into a command, so a new root per run would not see later values.
var testRoot = func() *cobra.Command {
	root := &cobra.Command{Use: "phctl", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().StringP("output", "o", "table", "")
	root.PersistentFlags().BoolP("force", "f", false, "")
	root.AddCommand(Cmd)
	return root
}()

// Emptied by the test of a machine that has no account token.
var accountToken = testAccountToken

type request struct {
	method, uri, auth, body string
}

type result struct {
	requests    []request
	out, stderr string
	err         error
}

type responder func(r request) (int, string)

func answer(code int, payload string) responder {
	return func(request) (int, string) { return code, payload }
}

func resetFlags(cmd *cobra.Command) {
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if slice, ok := f.Value.(pflag.SliceValue); ok {
			_ = slice.Replace(nil)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	})
	for _, sub := range cmd.Commands() {
		resetFlags(sub)
	}
}

// phctl runs a full command line against a stub API.
func phctl(t *testing.T, respond responder, stdin string, args ...string) result {
	t.Helper()
	var res result
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		req := request{r.Method, r.URL.RequestURI(), r.Header.Get("Authorization"), strings.TrimSpace(string(body))}
		if n := len(r.Header.Values("Authorization")); n != 1 {
			t.Errorf("%d Authorization headers, want 1", n)
		}
		res.requests = append(res.requests, req)
		code, payload := respond(req)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(payload))
	}))
	defer server.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_TOKEN", accountToken)
	t.Setenv("PIDGINHOST_API_URL", server.URL)

	defer resetFlags(testRoot)
	var out, stderr bytes.Buffer
	testRoot.SetOut(&out)
	testRoot.SetErr(&stderr)
	testRoot.SetIn(strings.NewReader(stdin))
	testRoot.SetArgs(append([]string{"email"}, args...))
	res.err = testRoot.Execute()
	res.out, res.stderr = out.String(), stderr.String()
	return res
}

func sameJSON(t *testing.T, got, want string) {
	t.Helper()
	if got == "" || want == "" {
		if got != want {
			t.Errorf("body = %q, want %q", got, want)
		}
		return
	}
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("body %q: %v", got, err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("want %q: %v", want, err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("body = %s, want %s", got, want)
	}
}

type call struct {
	args     string
	code     int
	response string
	method   string
	uri      string
	body     string
	table    []string // expected in the table output
	asks     bool     // confirms first
	noData   bool     // answers 204
}

var calls = []call{
	{args: "service list", response: pageOf(serviceJSON), method: "GET", uri: "/api/email/services/?page=1",
		table: []string{"pro", "active", "39.50"}},
	{args: "service get 5", response: serviceJSON, method: "GET", uri: "/api/email/services/5/",
		table: []string{"pro", "1.25", "0.02", "100000", "39.50"}},
	{args: "service subscribe --tier pro", code: 201, response: serviceJSON, method: "POST", uri: "/api/email/services/",
		body: `{"tier":"pro"}`, table: []string{"5", "pro"}, asks: true},
	{args: "service change-tier 5 --tier pro", response: serviceJSON, method: "PATCH",
		uri: "/api/email/services/5/change_tier/", body: `{"tier":"pro"}`, table: []string{"5", "pro"}, asks: true},
	{args: "service cancel 5", response: with(serviceJSON, `"active"`, `"terminating"`), method: "POST",
		uri: "/api/email/services/5/cancel/", table: []string{"terminating"}, asks: true},
	{args: "stats --service 5", response: statsJSON, method: "GET", uri: "/api/email/services/5/stats/",
		table: []string{"2026-12-01", "11", "1.25"}},
	{args: "stats --service 5 --start 2026-12-01 --end 2026-12-02", response: statsJSON, method: "GET",
		uri: "/api/email/services/5/stats/?end=2026-12-02&start=2026-12-01", table: []string{"2026-12-02"}},

	{args: "domain list", response: pageOf(domainJSON), method: "GET", uri: "/api/email/domains/?page=1",
		table: []string{"mail.example.com", "verifying"}},
	{args: "domain list --service 5", response: pageOf(domainJSON), method: "GET",
		uri: "/api/email/services/5/domains/?page=1", table: []string{"mail.example.com"}},
	{args: "domain get 7", response: domainJSON, method: "GET", uri: "/api/email/domains/7/",
		table: []string{"sel1", "v=DKIM1; p=abc", "rp.example.net", "v=DMARC1; p=none", "<none>", "spf_status"}},
	{args: "domain add --service 5 --name mail.example.com --dns-source manual", code: 201, response: domainJSON,
		method: "POST", uri: "/api/email/services/5/domains/",
		body: `{"name":"mail.example.com","dns_source":"manual"}`, table: []string{"v=DKIM1; p=abc"}},
	{args: "domain add --service 5 --name mail.example.com --dns-source freedns_internal --managed-domain 3 --use-inbound",
		code: 201, response: with(with(domainJSON, `"manual"`, `"freedns_internal"`), `inbound":false`, `inbound":true`),
		method: "POST", uri: "/api/email/services/5/domains/",
		body:  `{"name":"mail.example.com","dns_source":"freedns_internal","managed_domain":3,"use_inbound":true}`,
		table: []string{"freedns_internal"}, asks: true},
	{args: "domain add --service 5 --name mail.example.com --dns-source freedns_external --managed-external-domain 4",
		code: 201, response: with(domainJSON, `"manual"`, `"freedns_external"`), method: "POST",
		uri:   "/api/email/services/5/domains/",
		body:  `{"name":"mail.example.com","dns_source":"freedns_external","managed_external_domain":4}`,
		table: []string{"freedns_external"}, asks: true},
	{args: "domain verify 7", response: domainJSON, method: "POST", uri: "/api/email/domains/7/verify/",
		table: []string{"7", "verifying"}},
	{args: "domain rotate-dkim 7", response: domainJSON, method: "POST", uri: "/api/email/domains/7/rotate_dkim/",
		table: []string{"sel1", "v=DKIM1; p=abc"}, asks: true},
	{args: "domain delete 7", noData: true, method: "DELETE", uri: "/api/email/domains/7/",
		table: []string{"7"}, asks: true},

	{args: "api-credential list", response: pageOf(apiCredentialJSON), method: "GET",
		uri: "/api/email/api_credentials/?page=1", table: []string{"ci", "phme_abc"}},
	{args: "api-credential list --service 5", response: pageOf(apiCredentialJSON), method: "GET",
		uri: "/api/email/services/5/api_credentials/?page=1", table: []string{"ci"}},
	{args: "api-credential get 9", response: apiCredentialJSON, method: "GET", uri: "/api/email/api_credentials/9/",
		table: []string{"ci", "phme_abc", "<none>"}},
	{args: "api-credential create --service 5", code: 201,
		response: `{"credential":` + apiCredentialJSON + `,"key":"` + testSecret + `"}`, method: "POST",
		uri: "/api/email/services/5/api_credentials/", body: `{}`, table: []string{testSecret}},
	{args: "api-credential create --service 5 --label ci", code: 201,
		response: `{"credential":` + apiCredentialJSON + `,"key":"` + testSecret + `"}`, method: "POST",
		uri: "/api/email/services/5/api_credentials/", body: `{"label":"ci"}`, table: []string{testSecret, "ci"}},
	{args: "api-credential delete 9", noData: true, method: "DELETE", uri: "/api/email/api_credentials/9/",
		table: []string{"9"}, asks: true},

	{args: "smtp-credential list", response: pageOf(smtpCredentialJSON), method: "GET",
		uri: "/api/email/smtp_credentials/?page=1", table: []string{"user-1@email"}},
	{args: "smtp-credential list --service 5", response: pageOf(smtpCredentialJSON), method: "GET",
		uri: "/api/email/services/5/smtp_credentials/?page=1", table: []string{"user-1@email"}},
	{args: "smtp-credential get 9", response: smtpCredentialJSON, method: "GET", uri: "/api/email/smtp_credentials/9/",
		table: []string{"user-1@email", "<none>"}},
	{args: "smtp-credential create --service 5 --label ci", code: 201,
		response: `{"credential":` + smtpCredentialJSON + `,"password":"` + testSecret + `"}`, method: "POST",
		uri: "/api/email/services/5/smtp_credentials/", body: `{"label":"ci"}`, table: []string{testSecret, "user-1@email"}},
	{args: "smtp-credential delete 9", noData: true, method: "DELETE", uri: "/api/email/smtp_credentials/9/",
		table: []string{"9"}, asks: true},

	{args: "sandbox-address list", response: pageOf(sandboxJSON), method: "GET",
		uri: "/api/email/sandbox_addresses/?page=1", table: []string{"a@example.com", "<none>"}},
	{args: "sandbox-address list --service 5", response: pageOf(sandboxJSON), method: "GET",
		uri: "/api/email/services/5/sandbox_addresses/?page=1", table: []string{"a@example.com"}},
	{args: "sandbox-address get 9", response: sandboxJSON, method: "GET", uri: "/api/email/sandbox_addresses/9/",
		table: []string{"a@example.com"}},
	{args: "sandbox-address add --service 5 --address a@example.com", code: 201, response: sandboxJSON, method: "POST",
		uri: "/api/email/services/5/sandbox_addresses/", body: `{"address":"a@example.com"}`,
		table: []string{"a@example.com"}},
	{args: "sandbox-address delete 9", noData: true, method: "DELETE", uri: "/api/email/sandbox_addresses/9/",
		table: []string{"9"}, asks: true},

	{args: "suppression list", response: pageOf(suppressionJSON), method: "GET", uri: "/api/email/suppressions/?page=1",
		table: []string{"a@example.com", "complaint", "asked"}},
	{args: "suppression list --service 5", response: pageOf(suppressionJSON), method: "GET",
		uri: "/api/email/services/5/suppressions/?page=1", table: []string{"a@example.com"}},
	{args: "suppression get 9", response: suppressionJSON, method: "GET", uri: "/api/email/suppressions/9/",
		table: []string{"a@example.com", "complaint", "asked"}},
	{args: "suppression add --service 5 --address a@example.com", code: 201, response: suppressionJSON, method: "POST",
		uri: "/api/email/services/5/suppressions/", body: `{"address":"a@example.com"}`, table: []string{"a@example.com"}},
	{args: "suppression add --service 5 --address a@example.com --detail asked", code: 201, response: suppressionJSON,
		method: "POST", uri: "/api/email/services/5/suppressions/",
		body: `{"address":"a@example.com","detail":"asked"}`, table: []string{"a@example.com"}},
	{args: "suppression delete 9", noData: true, method: "DELETE", uri: "/api/email/suppressions/9/",
		table: []string{"9"}, asks: true},

	{args: "inbound-route list", response: pageOf(routeJSON), method: "GET", uri: "/api/email/inbound_routes/?page=1",
		table: []string{"sales", "https://example.com/hook"}},
	{args: "inbound-route list --domain 7", response: pageOf(routeJSON), method: "GET",
		uri: "/api/email/domains/7/inbound_routes/?page=1", table: []string{"sales"}},
	{args: "inbound-route get 9", response: routeJSON, method: "GET", uri: "/api/email/inbound_routes/9/",
		table: []string{"sales", "https://example.com/hook"}},

	{args: "message list --service 5", response: messagesJSON, method: "GET",
		uri:   "/api/email/services/5/messages/?page=1&per_page=200",
		table: []string{"m-77", "b@example.com", "bounced", "no such user"}},
	{args: "message list --service 5 --recipient b@", response: messagesJSON, method: "GET",
		uri: "/api/email/services/5/messages/?page=1&per_page=200&recipient=b%40", table: []string{"m-77"}},
	{args: "message get m-77", response: messageJSON, method: "GET", uri: "/api/email/messages/m-77/",
		table: []string{"b@example.com", "no such user", "deferred", "hard", "550"}},
}

func (c call) status() int {
	switch {
	case c.noData:
		return http.StatusNoContent
	case c.code != 0:
		return c.code
	}
	return http.StatusOK
}

func TestCommandsCallTheAPI(t *testing.T) {
	for _, c := range calls {
		t.Run(c.args, func(t *testing.T) {
			res := phctl(t, answer(c.status(), c.response), "y\n", strings.Fields(c.args)...)
			if res.err != nil {
				t.Fatalf("error: %v", res.err)
			}
			if len(res.requests) != 1 {
				t.Fatalf("%d requests, want 1", len(res.requests))
			}
			got := res.requests[0]
			if got.method != c.method || got.uri != c.uri {
				t.Errorf("request = %s %s, want %s %s", got.method, got.uri, c.method, c.uri)
			}
			if got.auth != "Token "+testAccountToken {
				t.Errorf("Authorization = %q", got.auth)
			}
			sameJSON(t, got.body, c.body)
			for _, want := range c.table {
				if !strings.Contains(res.out, want) {
					t.Errorf("output is missing %q:\n%s", want, res.out)
				}
			}
			if asked := strings.Contains(res.stderr, "[y/N]"); asked != c.asks {
				t.Errorf("asked = %t, want %t: %q", asked, c.asks, res.stderr)
			}
		})
	}
}

func TestCommandsPrintJSON(t *testing.T) {
	for _, c := range calls {
		if c.noData {
			continue
		}
		t.Run(c.args, func(t *testing.T) {
			args := append(strings.Fields(c.args), "-o", "json", "-f")
			res := phctl(t, answer(c.status(), c.response), "", args...)
			if res.err != nil {
				t.Fatalf("error: %v", res.err)
			}
			if !json.Valid([]byte(res.out)) {
				t.Errorf("output is not JSON: %s", res.out)
			}
		})
	}
}

func TestCommandsRejectEmptyResponses(t *testing.T) {
	for _, c := range calls {
		if c.noData {
			continue
		}
		for _, body := range []string{"", "null"} {
			for _, format := range []string{"table", "json"} {
				t.Run(c.args+"/"+format+"/"+body, func(t *testing.T) {
					args := append(strings.Fields(c.args), "-f", "-o", format)
					res := phctl(t, answer(http.StatusOK, body), "", args...)
					if res.err == nil || !strings.Contains(res.err.Error(), "server returned no") {
						t.Errorf("error = %v, want a missing response error", res.err)
					}
					if res.out != "" {
						t.Errorf("output = %q, want none", res.out)
					}
				})
			}
		}
	}
}

// Accounts without access to the beta get a 403 or 404. The reason has to reach
// the user, also on the commands that hide a body that may carry a secret.
func TestCommandsPassRefusalsThrough(t *testing.T) {
	for _, c := range calls {
		t.Run(c.args, func(t *testing.T) {
			args := append(strings.Fields(c.args), "-f")
			res := phctl(t, answer(http.StatusForbidden, `{"message":"No access to this feature."}`), "", args...)
			if res.err == nil || !strings.Contains(res.err.Error(), "403") ||
				!strings.Contains(res.err.Error(), "No access to this feature.") {
				t.Errorf("error = %v", res.err)
			}
			if res.out != "" {
				t.Errorf("output = %q, want none", res.out)
			}
		})
	}
}

func TestDeclinedCommandsMakeNoRequest(t *testing.T) {
	for _, c := range calls {
		if !c.asks {
			continue
		}
		t.Run(c.args, func(t *testing.T) {
			res := phctl(t, answer(c.status(), c.response), "n\n", strings.Fields(c.args)...)
			if res.err != nil || len(res.requests) != 0 || res.out != "" {
				t.Errorf("err = %v, requests = %v, out = %q", res.err, res.requests, res.out)
			}
		})
	}
}

// A response that contradicts the request must not read as success.
func TestCommandsCheckTheResult(t *testing.T) {
	otherService := with(serviceJSON, `"id":5`, `"id":6`)
	for _, tc := range []struct{ args, response, want string }{
		{"service get 5", otherService, "6"},
		{"service cancel 5", otherService, "6"},
		{"service subscribe --tier starter", serviceJSON, "pro"},
		{"service change-tier 5 --tier starter", serviceJSON, "pro"},
		{"service cancel 5", serviceJSON, "active"},
		{"domain verify 7", with(domainJSON, "verifying", "suspended"), "suspended"},
		{"domain add --service 5 --name mail.example.com --dns-source manual --use-inbound", domainJSON, "7"},
		{"sandbox-address get 8", sandboxJSON, "9"},
		{"message get m-78", messageJSON, "m-77"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			res := phctl(t, answer(http.StatusOK, tc.response), "", append(strings.Fields(tc.args), "-f")...)
			if res.err == nil || !strings.Contains(res.err.Error(), tc.want) {
				t.Errorf("error = %v, want it to name %q", res.err, tc.want)
			}
			if res.out != "" {
				t.Errorf("output = %q, want none", res.out)
			}
		})
	}
}

func TestBadArgumentsMakeNoRequest(t *testing.T) {
	for _, args := range []string{
		"service get x",
		"service cancel x",
		"service subscribe",
		"service subscribe --tier gold",
		"service change-tier 5 --tier gold",
		"stats",
		"domain add --name mail.example.com --dns-source manual",
		"domain add --service 5 --name mail.example.com --dns-source other",
		"domain add --service 5 --name mail.example.com --dns-source manual --managed-domain 3",
		"api-credential create",
		"smtp-credential create",
		"sandbox-address add --address a@example.com",
		"suppression add --address a@example.com",
		"message list",
		"message list --service 5 --limit -1",
	} {
		t.Run(args, func(t *testing.T) {
			res := phctl(t, answer(http.StatusOK, "{}"), "", append(strings.Fields(args), "-f")...)
			if res.err == nil || len(res.requests) != 0 {
				t.Errorf("err = %v, requests = %v", res.err, res.requests)
			}
		})
	}
}

func TestListsFollowPages(t *testing.T) {
	res := phctl(t, func(r request) (int, string) {
		if strings.HasSuffix(r.uri, "page=1") {
			return http.StatusOK, with(pageOf(sandboxJSON), `"next":null`, `"next":"https://example.com/?page=2"`)
		}
		return http.StatusOK, pageOf(with(sandboxJSON, "a@", "b@"))
	}, "", "sandbox-address", "list")
	if res.err != nil || len(res.requests) != 2 {
		t.Fatalf("err = %v, requests = %v", res.err, res.requests)
	}
	if !strings.Contains(res.out, "a@example.com") || !strings.Contains(res.out, "b@example.com") {
		t.Errorf("output is missing a page: %s", res.out)
	}
}

// The message list has no next link, only a count.
func TestMessageListPages(t *testing.T) {
	respond := func(r request) (int, string) {
		id := "first"
		if strings.Contains(r.uri, "page=2&") {
			id = "second"
		}
		return http.StatusOK, with(with(messagesJSON, "m-77", id), `"count":1`, `"count":201`)
	}
	res := phctl(t, respond, "", "message", "list", "--service", "5")
	if res.err != nil || len(res.requests) != 2 || !strings.Contains(res.out, "second") {
		t.Errorf("err = %v, requests = %v, out = %s", res.err, res.requests, res.out)
	}
	res = phctl(t, respond, "", "message", "list", "--service", "5", "--limit", "1")
	if res.err != nil || len(res.requests) != 1 || strings.Contains(res.out, "second") {
		t.Errorf("limit: err = %v, requests = %v, out = %s", res.err, res.requests, res.out)
	}
}

func TestMessageTableEscapesMailServerReplies(t *testing.T) {
	for args, doc := range map[string]string{
		"message list --service 5": messagesJSON,
		"message get m-77":         messageJSON,
	} {
		reply := strings.ReplaceAll(doc, "no such user", `no\tuser\r\n\u001b[2J`)
		res := phctl(t, answer(http.StatusOK, reply), "", strings.Fields(args)...)
		if res.err != nil || strings.ContainsAny(res.out, "\r\x1b") || !strings.Contains(res.out, `no\tuser\r\n\x1b[2J`) {
			t.Errorf("%s: err = %v, table = %q", args, res.err, res.out)
		}
		res = phctl(t, answer(http.StatusOK, reply), "", strings.Fields(args+" -o json")...)
		if res.err != nil || !strings.Contains(res.out, `no\tuser\r\n\u001b[2J`) {
			t.Errorf("%s: err = %v, JSON = %q", args, res.err, res.out)
		}
	}
}

func TestDomainAddDoesNotPromiseInboundMail(t *testing.T) {
	res := phctl(t, answer(http.StatusBadRequest, `{"use_inbound":["Inbound mail is not available."]}`), "y\n",
		"domain", "add", "--service", "5", "--name", "mail.example.com", "--dns-source", "freedns_internal",
		"--managed-domain", "3", "--use-inbound")
	if res.err == nil || !strings.Contains(res.err.Error(), "Inbound mail is not available") || strings.Contains(res.stderr, "MX record") {
		t.Errorf("err = %v, prompt = %q", res.err, res.stderr)
	}
}

func TestDomainShowsPreviousDKIMRecordLifetime(t *testing.T) {
	domain := with(domainJSON, `"dkim_previous_selector":""`, `"dkim_previous_selector":"old-selector"`)
	for retire, want := range map[string]string{"null": "keep the old record", `"2027-01-03T10:00:00Z"`: "2027-01-03T10:00:00Z"} {
		res := phctl(t, answer(http.StatusOK, with(domain, `"dkim_previous_retire_at":null`, `"dkim_previous_retire_at":`+retire)),
			"", "domain", "get", "7")
		if res.err != nil || !strings.Contains(res.out, "old-selector") || !strings.Contains(res.out, want) {
			t.Errorf("err = %v, output = %q", res.err, res.out)
		}
	}
}

func TestSuppressionAddKeepsExistingEntry(t *testing.T) {
	args := []string{"suppression", "add", "--service", "5", "--address", "a@example.com"}
	res := phctl(t, answer(http.StatusOK, suppressionJSON), "", args...)
	if res.err != nil || !strings.Contains(res.out, "already suppressed") {
		t.Errorf("err = %v, out = %q", res.err, res.out)
	}
	res = phctl(t, answer(http.StatusOK, suppressionJSON), "", append(args, "--detail", "new")...)
	if res.err == nil || !strings.Contains(res.err.Error(), "detail") {
		t.Errorf("err = %v, want the detail that was not stored", res.err)
	}
}

// A success body that does not decode can hold the only copy of a secret.
func TestSecretsStayOutOfErrors(t *testing.T) {
	for _, args := range []string{
		"api-credential create --service 5",
		"smtp-credential create --service 5",
	} {
		t.Run(args, func(t *testing.T) {
			res := phctl(t, answer(http.StatusCreated, `{"key":"`+testSecret+`","password":"`+testSecret+`","webhook_secret":"`+testSecret+`"}`),
				"", strings.Fields(args)...)
			if res.err == nil {
				t.Fatal("no error")
			}
			if strings.Contains(res.err.Error()+res.out+res.stderr, testSecret) {
				t.Errorf("secret leaked: %v", res.err)
			}
		})
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestLostSecretIsAnError(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.SetOut(brokenWriter{})
	if err := printSecret(cmd, nil, func(w io.Writer) { _, _ = io.WriteString(w, testSecret) }); err == nil {
		t.Error("a secret that was not written read as success")
	}
}

func TestCredentialCreateRequiresTheSecret(t *testing.T) {
	for args, response := range map[string]string{
		"api-credential create --service 5":  `{"credential":` + apiCredentialJSON + `,"key":""}`,
		"smtp-credential create --service 5": `{"credential":` + smtpCredentialJSON + `,"password":""}`,
	} {
		res := phctl(t, answer(http.StatusCreated, response), "", strings.Fields(args)...)
		if res.err == nil || !strings.Contains(res.err.Error(), "9") || res.out != "" {
			t.Errorf("%s: err = %v, out = %q", args, res.err, res.out)
		}
	}
}

const testEmailKey = "phme_not-a-real-key"

func TestSend(t *testing.T) {
	dir := t.TempDir()
	html, note := filepath.Join(dir, "body.html"), filepath.Join(dir, "note.zzz")
	for path, content := range map[string]string{html: "<p>Hi</p>", note: "hello"} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	minimal := []string{"send", "--from", "a@example.com", "--to", "b@example.com", "--subject", "Hi"}
	for name, tc := range map[string]struct {
		args  []string
		stdin string
		key   string
		body  string
		reply string
	}{
		"text": {args: append(minimal[:7:7], "--text", "Hello"), key: testEmailKey,
			body: `{"from_address":"a@example.com","to":["b@example.com"],"subject":"Hi","plain_body":"Hello"}`},
		"text from stdin": {args: append(minimal[:7:7], "--text-file", "-"), stdin: "Hello\n", key: testEmailKey,
			body: `{"from_address":"a@example.com","to":["b@example.com"],"subject":"Hi","plain_body":"Hello\n"}`},
		"key from stdin": {args: append(minimal[:7:7], "--text", "Hello", "--api-key-stdin"), stdin: testEmailKey + "\n",
			body: `{"from_address":"a@example.com","to":["b@example.com"],"subject":"Hi","plain_body":"Hello"}`},
		"everything": {
			reply: with(sentJSON, `}]}`, `},{"address":"c@example.com","message_id":"m-2","status":"queued"},`+
				`{"address":"d@example.com","message_id":"m-3","status":"queued"},`+
				`{"address":"e@example.com","message_id":"m-4","status":"queued"},`+
				`{"address":"f@example.com","message_id":"m-5","status":"queued"}]}`),
			args: append(minimal[:7:7], "--to", "c@example.com,d@example.com", "--cc", "e@example.com", "--bcc", "f@example.com",
				"--reply-to", "g@example.com", "--html-file", html, "--text", "Hello", "--header", "X-Tag: a:b, c",
				"--track-opens", "--track-clicks=false", "--attach", note),
			key: testEmailKey,
			body: `{"from_address":"a@example.com","to":["b@example.com","c@example.com","d@example.com"],` +
				`"cc":["e@example.com"],"bcc":["f@example.com"],"reply_to":"g@example.com","subject":"Hi",` +
				`"html_body":"<p>Hi</p>","plain_body":"Hello","headers":{"X-Tag":"a:b, c"},"track_opens":true,` +
				`"track_clicks":false,"attachments":[{"name":"note.zzz","content_type":"text/plain; charset=utf-8","data":"aGVsbG8="}]}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(apiKeyEnv, tc.key)
			if tc.reply == "" {
				tc.reply = sentJSON
			}
			res := phctl(t, answer(http.StatusOK, tc.reply), tc.stdin, tc.args...)
			if res.err != nil || len(res.requests) != 1 {
				t.Fatalf("err = %v, requests = %v", res.err, res.requests)
			}
			got := res.requests[0]
			if got.method != "POST" || got.uri != "/api/email/send/" {
				t.Errorf("request = %s %s", got.method, got.uri)
			}
			if got.auth != "Bearer "+testEmailKey {
				t.Errorf("Authorization = %q", got.auth)
			}
			sameJSON(t, got.body, tc.body)
			if !strings.Contains(res.out, "abc@example.com") {
				t.Errorf("out = %q", res.out)
			}
		})
	}
}

func TestSendFailures(t *testing.T) {
	base := "send --from a@example.com --to b@example.com --subject Hi "
	for name, tc := range map[string]struct {
		args, key, stdin string
		code             int
		response, want   string
		requests         int
	}{
		"no key":        {args: base + "--text Hello", want: apiKeyEnv},
		"empty key":     {args: base + "--text Hello --api-key-stdin", stdin: "\n", key: testEmailKey, want: "stdin"},
		"no body":       {args: base, key: testEmailKey, want: "--text"},
		"empty body":    {args: base + "--text-file -", key: testEmailKey, want: "--text"},
		"stdin twice":   {args: base + "--text-file - --html-file -", key: testEmailKey, want: "stdin"},
		"stdin and key": {args: base + "--text-file - --api-key-stdin", want: "stdin"},
		"bad header":    {args: base + "--text Hello --header X-Tag", key: testEmailKey, want: "X-Tag"},
		"header twice":  {args: base + "--text Hello --header X-Tag:a --header x-tag:b", key: testEmailKey, want: "x-tag"},
		"no file":       {args: base + "--text Hello --attach /nonexistent/file", key: testEmailKey, want: "/nonexistent/file"},
		"refused": {args: base + "--text Hello", key: testEmailKey, code: 400,
			response: `{"message":"Recipients are suppressed: b@example.com"}`, want: "suppressed", requests: 1},
		"empty response": {args: base + "--text Hello", key: testEmailKey, code: 200, want: "server returned no", requests: 1},
		"null response":  {args: base + "--text Hello", key: testEmailKey, code: 200, response: "null", want: "server returned no", requests: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(apiKeyEnv, tc.key)
			res := phctl(t, answer(tc.code, tc.response), tc.stdin, strings.Fields(tc.args)...)
			if res.err == nil || !strings.Contains(res.err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", res.err, tc.want)
			}
			if len(res.requests) != tc.requests || res.out != "" {
				t.Errorf("requests = %v, out = %q", res.requests, res.out)
			}
			if res.err != nil && strings.Contains(res.err.Error(), testEmailKey) {
				t.Errorf("key leaked: %v", res.err)
			}
		})
	}
}

// Some recipients were refused: a script must not take that for a full success,
// and the output must still say who got the message.
func TestSendReportsRefusedRecipients(t *testing.T) {
	t.Setenv(apiKeyEnv, testEmailKey)
	partial := with(with(sentJSON, `"status":"queued",`, `"status":"partial",`),
		`}]}`, `},{"address":"c@example.com","message_id":"m-2","status":"failed"},{"address":"d@example.com","message_id":"m-3","status":"unknown"}]}`)
	for _, format := range []string{"table", "json", "yaml"} {
		res := phctl(t, answer(http.StatusOK, partial), "", "send", "-o", format, "--from", "a@example.com",
			"--to", "b@example.com,c@example.com,d@example.com", "--subject", "Hi", "--text", "x")
		if res.err == nil || !strings.Contains(res.err.Error(), "c@example.com (failed), d@example.com (unknown)") ||
			strings.Contains(res.err.Error(), "b@example.com") {
			t.Errorf("%s: err = %v", format, res.err)
		}
		for _, want := range []string{"abc@example.com", "b@example.com", "m-2", "m-3", "partial", "queued", "failed", "unknown"} {
			if !strings.Contains(res.out, want) {
				t.Errorf("%s: missing %q in %q", format, want, res.out)
			}
		}
		switch format {
		case "json":
			sameJSON(t, res.out, partial)
		case "yaml":
			var got any
			if err := yaml.Unmarshal([]byte(res.out), &got); err != nil {
				t.Fatal(err)
			}
			doc, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			sameJSON(t, string(doc), partial)
		}
	}
}

func TestSendRequiresConfirmationForEveryRecipient(t *testing.T) {
	t.Setenv(apiKeyEnv, testEmailKey)
	duplicate := with(sentJSON, `}]}`, `},{"address":"c@example.com","message_id":"abc@example.com","status":"queued"}]}`)
	for name, tc := range map[string]struct{ to, reply string }{
		"partial with only queued rows": {"b@example.com", with(sentJSON, `"status":"queued",`, `"status":"partial",`)},
		"missing recipient":             {"b@example.com,c@example.com", sentJSON},
		"wrong recipient":               {"other@example.com", sentJSON},
		"no receipts":                   {"b@example.com", strings.Split(sentJSON, `"messages":`)[0] + `"messages":[]}`},
		"missing message id":            {"b@example.com", strings.ReplaceAll(sentJSON, "abc@example.com", "")},
		"wrong first id":                {"b@example.com", with(sentJSON, "abc@example.com", "other-id")},
		"duplicate id":                  {"b@example.com,c@example.com", duplicate},
	} {
		t.Run(name, func(t *testing.T) {
			res := phctl(t, answer(http.StatusOK, tc.reply), "", "send", "-o", "json", "--from", "a@example.com",
				"--to", tc.to, "--subject", "Hi", "--text", "x")
			if res.err == nil || !strings.Contains(res.err.Error(), "email message list") {
				t.Errorf("err = %v", res.err)
			}
			sameJSON(t, res.out, tc.reply)
		})
	}
}

func TestSendShowsQueuedIDWhenFirstRecipientFailed(t *testing.T) {
	t.Setenv(apiKeyEnv, testEmailKey)
	reply := `{"message_id":"first","queued_at":"2026-12-01T10:00:00Z","status":"partial","messages":[` +
		`{"address":"b@example.com","message_id":"first","status":"failed"},` +
		`{"address":"c@example.com","message_id":"second","status":"queued"}]}`
	res := phctl(t, answer(http.StatusOK, reply), "", "send", "--from", "a@example.com",
		"--to", "b@example.com", "--cc", "c@example.com", "--subject", "Hi", "--text", "x")
	if res.err == nil || !strings.Contains(res.err.Error(), "b@example.com (failed)") ||
		!strings.Contains(res.out, "c@example.com") || !strings.Contains(res.out, "second") {
		t.Errorf("err = %v, out = %q", res.err, res.out)
	}
}

func TestSendAcceptsNormalizedRecipient(t *testing.T) {
	t.Setenv(apiKeyEnv, testEmailKey)
	reply := with(sentJSON, "b@example.com", "b@xn--bcher-kva.example")
	res := phctl(t, answer(http.StatusOK, reply), "", "send", "--from", "a@example.com",
		"--to", " b@b\u00fccher\u3002EXAMPLE. ", "--subject", "Hi", "--text", "x")
	if res.err != nil {
		t.Fatal(res.err)
	}
}

// The email key is the only credential the send route accepts, so a machine
// that only sends does not need an account token.
func TestSendWorksWithoutAccountToken(t *testing.T) {
	accountToken = ""
	t.Cleanup(func() { accountToken = testAccountToken })
	t.Setenv(apiKeyEnv, testEmailKey)
	res := phctl(t, answer(http.StatusOK, sentJSON), "",
		"send", "--from", "a@example.com", "--to", "b@example.com", "--subject", "Hi", "--text", "x")
	if res.err != nil || len(res.requests) != 1 {
		t.Errorf("err = %v, requests = %v", res.err, res.requests)
	}
}
