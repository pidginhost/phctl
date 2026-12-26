package domain

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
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
	args = append([]string{"domain"}, args...)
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

const registrantJSON = `{"id":12,"first_name":"Ana","last_name":"Pop","company":"Example SRL","address":"Street 1",` +
	`"city":"Cluj","region":"Cluj","postal_code":"400000","country":"RO","email":"ana@example.com","phone":"0722000000",` +
	`"cif_cnp":"RO123","reg_com":"J12/1/2020"}`

const tldJSON = `{"id":3,"tld":"ai","price":"70.00","renew_price":"80.50","transfer_price":null,"registrar":"example",` +
	`"api_renewable":true,"idna_support":false,"wg_support":true,"reactivate_max_days":30,"min_years":2,"year_step":2}`

var createAnswer = registrationAnswer("example")

func registrationAnswer(domain string) func(call) (int, string) {
	return func(c call) (int, string) {
		if c.method == http.MethodGet {
			return 200, registrantJSON
		}
		return 201, `{"domain":"` + domain + `","nameservers":"ns1.example.com,ns2.example.com","years":1}`
	}
}

func TestDomainCreateRefusesMissingInputWithoutARequest(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"create", "example.ro", "--years", "1"}, "nameservers"},
		{[]string{"create", "example.ro", "--nameservers", "ns1.example.com,ns2.example.com"}, "registrant-id"},
	} {
		calls, _, err := execute(t, true, "", createAnswer, tc.args...)
		if err == nil || !strings.Contains(err.Error(), "required flag") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: err = %v, want a required flag error naming %s", tc.args, err, tc.want)
		}
		if len(calls) != 0 {
			t.Errorf("%v: sent %v", tc.args, calls)
		}
	}
}

func TestDomainCreateSendsNameserversAndContacts(t *testing.T) {
	calls, out, err := execute(t, true, "", createAnswer, "create", "example.ro", "--years", "2",
		"--nameservers", "ns1.example.com,ns2.example.com", "--registrant-id", "12")
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0].path != "/api/domain/registrants/12/" ||
		calls[1].method != http.MethodPost || calls[1].path != "/api/domain/domain/" {
		t.Fatalf("calls = %v", calls)
	}
	var got, contact map[string]any
	if err := json.Unmarshal([]byte(calls[1].body), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(registrantJSON), &contact); err != nil {
		t.Fatal(err)
	}
	delete(contact, "id")
	want := map[string]any{
		"domain": "example.ro", "nameservers": "ns1.example.com,ns2.example.com", "years": 2.0,
		"contact": contact, "technical": contact, "admin": contact, "billing": contact,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %v, want %v", got, want)
	}
	if out != "Domain registered: example.ro\n" {
		t.Errorf("output = %q", out)
	}
}

// Registration can return either the first label or the complete DNS name.
func TestDomainCreateAcceptsBothAnsweredNames(t *testing.T) {
	for _, tc := range []struct {
		request, reply string
		ok             bool
	}{
		{"example.ro", "example", true},
		{"example.ro", "example.ro", true},
		{"example.ro", "example.com", false},
		{"example.ro", "other.ro", false},
		{"example.ro", "example.ro.com", false},
		{"example.ro", "", false},
		{"Example.CO.UK.", "example", true},
		{"Example.CO.UK.", "example.co.uk", true},
		{"Example.CO.UK.", "example.co", false},
		{"B\u00dcCHER.ro.", "xn--bcher-kva", true},
		{"B\u00dcCHER.ro.", "xn--bcher-kva.ro", true},
		{"B\u00dcCHER.ro.", "xn--bcher-kva.com", false},
		{"example.\u0440\u0444", "example.xn--p1ai", true},
		{"cafe\u0301.ro", "xn--caf-dma.ro", true},
		{"\u021bar\u0103.ro", "xn--ar-kla13i.ro", true},
		{"\u65e5\u672c\u8a9e.ro", "xn--wgv71a119e", true},
		{"\u00e9\u00e9.ro", "xn--9caa.ro", true},
		{"\u1100\u1161\u11a8.ro", "xn--p39a.ro", true},
		{"e\u0301\u0327.ro", "xn--fma64b.ro", true},
		{"e\u0355\u0334.ro", "xn--e-ueb3h.ro", true},
		{"fa\u00df.de", "fass.de", true},
	} {
		calls, out, err := execute(t, true, "", registrationAnswer(tc.reply), "create", tc.request,
			"--nameservers", "ns1.example.com,ns2.example.com", "--registrant-id", "12")
		if len(calls) != 2 || calls[0].method != http.MethodGet || calls[1].method != http.MethodPost {
			t.Fatalf("%q: got %d calls, want a registrant lookup and one purchase", tc.request, len(calls))
		}
		if tc.ok {
			if err != nil || out != "Domain registered: "+tc.request+"\n" {
				t.Errorf("%q answered with %q: out = %q, err = %v", tc.request, tc.reply, out, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "check phctl domain get "+tc.request+" before retrying") || out != "" {
			t.Errorf("%q answered with %q: want a warning, got out = %q, err = %v", tc.request, tc.reply, out, err)
		}
	}
}

func TestDomainCreateKeepsSubmittedAndReturnedNames(t *testing.T) {
	const request = "B\u00dcCHER.ro."
	for _, reply := range []string{"xn--bcher-kva", "xn--bcher-kva.ro"} {
		calls, out, err := execute(t, true, "", registrationAnswer(reply), "create", request,
			"--nameservers", "ns1.example.com,ns2.example.com", "--registrant-id", "12", "-o", "json")
		if err != nil || len(calls) != 2 {
			t.Fatalf("calls = %d, err = %v", len(calls), err)
		}
		var submitted, confirmed struct{ Domain string }
		if json.Unmarshal([]byte(calls[1].body), &submitted) != nil || submitted.Domain != request {
			t.Errorf("submitted domain = %q, want %q", submitted.Domain, request)
		}
		if json.Unmarshal([]byte(out), &confirmed) != nil || confirmed.Domain != reply {
			t.Errorf("output domain = %q, want %q", confirmed.Domain, reply)
		}
	}
}

func TestDomainCreateFailures(t *testing.T) {
	for _, tc := range []struct {
		name    string
		code    int
		payload string
		want    string
		unclear bool
	}{
		{"refused", 400, `["You need 10 funds"]`, "You need 10 funds", false},
		{"no answer", 504, "", "504 Gateway Timeout", true},
		{"wrong status", 200, `{"domain":"example.ro","nameservers":"ns1.example.com,ns2.example.com","years":1}`, "check phctl domain get example.ro", true},
		{"nameless", 201, `{"years":1}`, "check phctl domain get example.ro", true},
		{"null", 201, "null", "check phctl domain get example.ro", true},
		{"empty", 201, "", "check phctl domain get example.ro", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, out, err := execute(t, true, "", func(c call) (int, string) {
				if c.method == http.MethodGet {
					return 200, registrantJSON
				}
				return tc.code, tc.payload
			}, "create", "example.ro", "--nameservers", "ns1.example.com,ns2.example.com", "--registrant-id", "12")
			if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" {
				t.Fatalf("out = %q, err = %v", out, err)
			}
			if strings.Contains(err.Error(), "before retrying") != tc.unclear {
				t.Errorf("err = %v, unclear = %v", err, tc.unclear)
			}
		})
	}
}

func TestDomainUnconfirmedActionsSendNothing(t *testing.T) {
	for _, args := range [][]string{
		{"create", "example.ro", "--nameservers", "ns1.example.com,ns2.example.com", "--registrant-id", "12"},
		{"renew", "example.ro"},
		{"transfer", "example.ro", "--auth-code", "code"},
		{"contacts", "example.ro", "--contact-type", "admin", "--registrant-id", "12"},
	} {
		calls, out, err := execute(t, false, "n\n", answer(200, "{}"), args...)
		if err != nil || len(calls) != 0 || out != "" {
			t.Errorf("%v: calls = %v, out = %q, err = %v", args, calls, out, err)
		}
	}
}

func TestDomainRenewAcceptsTheRealAnswer(t *testing.T) {
	calls, out, err := execute(t, true, "", answer(200, `{"status":"Domain renewed for 2 years successfully."}`),
		"renew", "example.ro", "--years", "2")
	if err != nil || !strings.Contains(out, "Domain example.ro renewed for 2 year(s).") {
		t.Fatalf("out = %q, err = %v", out, err)
	}
	if len(calls) != 1 || calls[0].path != "/api/domain/domain/example.ro/renew/" || calls[0].body != `{"years":2}` {
		t.Errorf("calls = %v", calls)
	}
}

func TestDomainRenewFailures(t *testing.T) {
	for _, tc := range []struct {
		code          int
		payload, want string
	}{
		{400, `{"years":["Cannot renew for 9 years."]}`, "Cannot renew for 9 years."},
		{200, "null", "check phctl domain get example.ro"},
		{200, "", "check phctl domain get example.ro"},
	} {
		_, out, err := execute(t, true, "", answer(tc.code, tc.payload), "renew", "example.ro")
		if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" {
			t.Errorf("%d %q: out = %q, err = %v", tc.code, tc.payload, out, err)
		}
	}
}

func TestDomainTransferReadsTheSuccessFlag(t *testing.T) {
	for _, tc := range []struct {
		code          int
		payload, want string
	}{
		{200, `{"success":true}`, ""},
		{200, `{"success":false}`, "did not accept"},
		{200, "null", "no response"},
		{200, "", "no response"},
		{200, `{"auth_code":"example-code"}`, "no response"},
		{400, `["Invalid domain name"]`, "Invalid domain name"},
	} {
		calls, out, err := execute(t, true, "", answer(tc.code, tc.payload), "transfer", "example.ro", "--auth-code", "code")
		if len(calls) != 1 || calls[0].path != "/api/domain/domain/transfer-ro-domain/" ||
			calls[0].body != `{"domain":"example.ro","auth_code":"code"}` && calls[0].body != `{"auth_code":"code","domain":"example.ro"}` {
			t.Errorf("calls = %v", calls)
		}
		if tc.want == "" {
			if err != nil || out != "Domain transfer initiated: example.ro\n" {
				t.Errorf("out = %q, err = %v", out, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" {
			t.Errorf("%q: out = %q, err = %v", tc.payload, out, err)
		}
	}
}

func TestDomainListStatusGroup(t *testing.T) {
	page := func(c call) (int, string) {
		if strings.Contains(c.query, "page=1") {
			return 200, `{"next":"more","results":[{"id":1,"domain":"one","tld":{"tld":"ro"}}]}`
		}
		return 200, `{"next":null,"results":[{"id":2,"domain":"two","tld":{"tld":"ro"}}]}`
	}
	for _, tc := range []struct {
		args    []string
		queries []string
	}{
		{[]string{"list"}, []string{"page=1", "page=2"}},
		{[]string{"list", "--status-group", "closed"}, []string{"page=1&status_group=closed", "page=2&status_group=closed"}},
	} {
		calls, out, err := execute(t, false, "", page, tc.args...)
		if err != nil || !strings.Contains(out, "one") || !strings.Contains(out, "two") {
			t.Fatalf("out = %q, err = %v", out, err)
		}
		if len(calls) != 2 || calls[0].path != "/api/domain/domain/" || calls[0].query != tc.queries[0] || calls[1].query != tc.queries[1] {
			t.Errorf("calls = %v, want %v", calls, tc.queries)
		}
	}
}

func TestDomainContacts(t *testing.T) {
	args := []string{"contacts", "example.ro", "--contact-type", "tech", "--registrant-id", "12"}
	calls, out, err := execute(t, true, "", answer(200, `{"message":"Check the old address."}`), args...)
	if err != nil || out != "Check the old address.\n" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
	if len(calls) != 1 || calls[0].method != http.MethodPost || calls[0].path != "/api/domain/domain/example.ro/contacts/" ||
		calls[0].body != `{"contact_type":"tech","registrant_id":12}` {
		t.Errorf("calls = %v", calls)
	}
	for _, tc := range []struct {
		code          int
		payload, want string
	}{{200, "null", "no response"}, {400, `["Registrant not found."]`, "Registrant not found."}} {
		if _, _, err := execute(t, true, "", answer(tc.code, tc.payload), args...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("err = %v, want %s", err, tc.want)
		}
	}
	calls, _, err = execute(t, true, "", answer(200, "{}"), "contacts", "example.ro", "--contact-type", "owner", "--registrant-id", "12")
	if err == nil || !strings.Contains(err.Error(), "registrant, admin, tech or billing") || len(calls) != 0 {
		t.Errorf("calls = %v, err = %v", calls, err)
	}
}

func TestTLDGetAndCatalog(t *testing.T) {
	calls, out, err := execute(t, false, "", answer(200, tldJSON), "tld", "get", "3")
	if err != nil || len(calls) != 1 || calls[0].method != http.MethodGet || calls[0].path != "/api/domain/tld/3/" {
		t.Fatalf("calls = %v, err = %v", calls, err)
	}
	for _, want := range []string{"70.00", "80.50", "<none>", "Minimum Years:"} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q lacks %q", out, want)
		}
	}
	calls, out, err = execute(t, false, "", answer(200, `{"tlds":[`+tldJSON+`],"default_nameservers":"ns1.example.com,ns2.example.com","currency":"EUR"}`), "tld", "catalog")
	if err != nil || len(calls) != 1 || calls[0].path != "/api/domain/tld/catalog/" {
		t.Fatalf("calls = %v, err = %v", calls, err)
	}
	for _, want := range []string{"ns1.example.com,ns2.example.com", "EUR", "80.50"} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q lacks %q", out, want)
		}
	}
	for _, args := range [][]string{{"tld", "get", "3"}, {"tld", "catalog"}} {
		if _, _, err := execute(t, false, "", answer(200, "null"), args...); err == nil || !strings.Contains(err.Error(), "no response") {
			t.Errorf("%v: err = %v", args, err)
		}
		if _, _, err := execute(t, false, "", answer(404, `{"detail":"Not found."}`), args...); err == nil || !strings.Contains(err.Error(), "Not found.") {
			t.Errorf("%v: err = %v", args, err)
		}
	}
	if calls, _, err := execute(t, false, "", answer(200, tldJSON), "tld", "get", "ai"); err == nil || len(calls) != 0 {
		t.Errorf("calls = %v, err = %v", calls, err)
	}
}

var requiredRegistrant = []string{"registrant", "create", "--first-name", "Ana", "--last-name", "Pop", "--email", "ana@example.com",
	"--phone", "0722000000", "--address", "Street 1", "--city", "Cluj", "--region", "Cluj", "--postal-code", "400000", "--country", "RO"}

func TestRegistrantCreateOptionalFields(t *testing.T) {
	const base = `"address":"Street 1","city":"Cluj","country":"RO","email":"ana@example.com","first_name":"Ana","last_name":"Pop",` +
		`"phone":"0722000000","postal_code":"400000","region":"Cluj"`
	for _, tc := range []struct {
		extra []string
		want  string
	}{
		{nil, "{" + base + "}"},
		{[]string{"--company", "Example SRL", "--cif-cnp", "RO123", "--reg-com", "J12/1/2020"},
			"{" + base + `,"company":"Example SRL","cif_cnp":"RO123","reg_com":"J12/1/2020"}`},
	} {
		calls, _, err := execute(t, false, "", answer(201, registrantJSON), append(append([]string{}, requiredRegistrant...), tc.extra...)...)
		if err != nil || len(calls) != 1 {
			t.Fatalf("calls = %v, err = %v", calls, err)
		}
		sameJSON(t, calls[0].body, tc.want)
	}
}

func TestRegistrantUpdateSendsOnlyGivenFields(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--email", "new@example.com"}, `{"email":"new@example.com"}`},
		{[]string{"--company", ""}, `{"company":""}`},
		{[]string{"--country", "RO", "--cif-cnp", "RO123", "--postal-code", "400001"}, `{"country":"RO","cif_cnp":"RO123","postal_code":"400001"}`},
	} {
		var saved, patch map[string]any
		if err := json.Unmarshal([]byte(registrantJSON), &saved); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(tc.want), &patch); err != nil {
			t.Fatal(err)
		}
		for name, value := range patch {
			saved[name] = value
		}
		reply, err := json.Marshal(saved)
		if err != nil {
			t.Fatal(err)
		}
		calls, out, err := execute(t, false, "", answer(200, string(reply)), append([]string{"registrant", "update", "12"}, tc.args...)...)
		if err != nil || out != "Registrant updated (ID: 12, Ana Pop)\n" {
			t.Fatalf("out = %q, err = %v", out, err)
		}
		if len(calls) != 1 || calls[0].method != http.MethodPatch || calls[0].path != "/api/domain/registrants/12/" {
			t.Fatalf("calls = %v", calls)
		}
		sameJSON(t, calls[0].body, tc.want)
	}
	if calls, _, err := execute(t, false, "", answer(200, registrantJSON), "registrant", "update", "12"); err == nil || len(calls) != 0 {
		t.Errorf("empty update: calls = %v, err = %v", calls, err)
	}
	for _, tc := range []struct {
		code          int
		payload, want string
	}{{200, "null", "no response"}, {400, `{"cif_cnp":["This field is required for Romanian registrants."]}`, "cif_cnp="}} {
		if _, _, err := execute(t, false, "", answer(tc.code, tc.payload), "registrant", "update", "12", "--country", "RO"); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("err = %v, want %s", err, tc.want)
		}
	}
}

func TestRegistrantGetShowsCompanyFields(t *testing.T) {
	_, out, err := execute(t, false, "", answer(200, registrantJSON), "registrant", "get", "12")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Example SRL", "RO123", "J12/1/2020"} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q lacks %q", out, want)
		}
	}
}

func sameJSON(t *testing.T, got, want string) {
	t.Helper()
	var g, w map[string]any
	if json.Unmarshal([]byte(got), &g) != nil || json.Unmarshal([]byte(want), &w) != nil || !reflect.DeepEqual(g, w) {
		t.Errorf("body = %s, want %s", got, want)
	}
}
