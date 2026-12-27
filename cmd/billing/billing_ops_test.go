package billing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"
)

func TestFundsNotificationSettings(t *testing.T) {
	const path = "/api/billing/funds/notification-settings/"
	fixed := clitest.Call{Method: "POST", Path: path, Body: `{"threshold_amount":"25.50","threshold_type":"fixed"}`}
	fixedArgs := []string{"funds", "notification-settings", "--type", "fixed", "--amount", "25.50"}
	clitest.RunCases(t, Cmd, []clitest.Case{
		{
			Name: "fixed", Args: fixedArgs, Want: fixed,
			Reply:   `{"message":"Notification settings updated.","threshold_type":"fixed","threshold_amount":"25.50","threshold_days":null}`,
			WantOut: []string{"Low-balance notification: fixed, below 25.50"},
		},
		{
			Name: "days", Args: []string{"funds", "notification-settings", "--type", "days", "--days", "7"},
			Want:    clitest.Call{Method: "POST", Path: path, Body: `{"threshold_days":7,"threshold_type":"days"}`},
			Reply:   `{"message":"ok","threshold_type":"days","threshold_amount":null,"threshold_days":7}`,
			WantOut: []string{"Low-balance notification: days, below 7 days of usage"},
		},
		{
			Name: "disabled", Args: []string{"funds", "notification-settings", "--type", "disabled"},
			Want:    clitest.Call{Method: "POST", Path: path, Body: `{"threshold_type":"disabled"}`},
			Reply:   `{"message":"ok","threshold_type":"disabled","threshold_amount":null,"threshold_days":null}`,
			WantOut: []string{"Low-balance notification: disabled"},
		},
		{Name: "refused", Args: fixedArgs, Want: fixed, Code: 400, Reply: `{"threshold_amount":["Too small."]}`, WantErr: "Too small."},
		{
			Name: "not applied", Args: fixedArgs, Want: fixed, WantErr: "still reports disabled",
			Reply: `{"message":"ok","threshold_type":"disabled","threshold_amount":null,"threshold_days":null}`,
		},
		{Name: "null", Args: fixedArgs, Want: fixed, Reply: `null`, WantErr: "no response"},
	})
	clitest.Refused(t, Cmd, []string{"funds", "notification-settings", "--type", "fixed"}, "--amount")
	clitest.Refused(t, Cmd, []string{"funds", "notification-settings", "--type", "days", "--amount", "5"}, "--days")
	clitest.Refused(t, Cmd, []string{"funds", "notification-settings", "--type", "disabled", "--days", "5"}, "--type disabled")
	clitest.Refused(t, Cmd, []string{"funds", "notification-settings", "--type", "weekly"}, "disabled, fixed or days")
}

func TestFundsBalanceShowsThreshold(t *testing.T) {
	get := clitest.Call{Method: "GET", Path: "/api/billing/funds/"}
	reply := `{"balance":"10.0000","threshold_type":"fixed","threshold_amount":"25.50","threshold_days":null}`
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "table", Args: []string{"funds", "balance"}, Want: get, Reply: reply, WantOut: []string{"Balance: 10.0000", "Threshold Amount: 25.50", "Threshold Days: <none>"}},
		{Name: "json", Args: []string{"funds", "balance", "-o", "json"}, Want: get, Reply: reply,
			WantOut: []string{`"balance": 10.0000, "threshold_type": "fixed", "threshold_amount": 25.50, "threshold_days": null`}},
		{Name: "yaml", Args: []string{"funds", "balance", "-o", "yaml"}, Want: get, Reply: reply, WantOut: []string{"balance: 10.0000 threshold_type: fixed threshold_amount: 25.50 threshold_days: null"}},
	})
}

func TestEmptyListIsNotNull(t *testing.T) {
	empty := clitest.Answer(200, `{"count":0,"next":null,"previous":null,"results":[]}`)
	for _, list := range [][]string{{"funds", "log"}, {"deposit", "list"}} {
		for _, format := range []string{"json", "yaml"} {
			_, out, _, err := clitest.Run(t, Cmd, "", empty, append(list, "-o", format)...)
			if err != nil || out != "[]\n" {
				t.Errorf("%v -o %s = %q (%v), want []", list, format, out, err)
			}
		}
	}
}

// auto_payment is a boolean and company an object or null on the wire.
func TestServiceReadsDecodeTheRealShape(t *testing.T) {
	const service = `{"id":42,"hostname":"vm.example.com","status":"active","price":"12.50","next_invoice":"2027-01-01",` +
		`"created":"2026-01-01","billing_cycle":"Monthly","auto_payment":true,"company":{"id":7,"name":"Example SRL"}}`
	personal := strings.Replace(service, `{"id":7,"name":"Example SRL"}`, "null", 1)
	get := clitest.Call{Method: "GET", Path: "/api/billing/services/42/"}
	clitest.RunCases(t, Cmd, []clitest.Case{
		{
			Name: "list", Args: []string{"service", "list"}, Want: clitest.Call{Method: "GET", Path: "/api/billing/services/", Query: "page=1"},
			Reply:   `{"count":1,"next":null,"previous":null,"results":[` + service + `]}`,
			WantOut: []string{"42 vm.example.com active 12.50 Monthly 2027-01-01"},
		},
		{Name: "get", Args: []string{"service", "get", "42"}, Want: get, Reply: service, WantOut: []string{"Price: 12.50", "Auto Pay: true", "Company: Example SRL (ID 7)"}},
		{Name: "get personal", Args: []string{"service", "get", "42"}, Want: get, Reply: personal, WantOut: []string{"Company: <none>"}},
		{Name: "get null", Args: []string{"service", "get", "42"}, Want: get, Reply: `null`, WantErr: "no service"},
	})
}

func TestServiceChanges(t *testing.T) {
	cycle := clitest.Call{Method: "POST", Path: "/api/billing/services/42/change-billing-cycle/", Body: `{"billing_cycle_id":3}`}
	company := clitest.Call{Method: "POST", Path: "/api/billing/services/42/change-company/", Body: `{"company_id":7}`}
	personal := clitest.Call{Method: "POST", Path: company.Path, Body: `{"company_id":null}`}
	cycleArgs := []string{"service", "change-billing-cycle", "42", "--cycle-id", "3", "-f"}
	companyArgs := []string{"service", "change-company", "42", "--company-id", "7", "-f"}
	personalArgs := []string{"service", "change-company", "42", "--personal", "-f"}
	const onCompany = `{"message":"Company updated.","company":{"id":7,"name":"Example SRL"}}`
	const onPerson = `{"message":"Company updated.","company":null}`
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "cycle", Args: cycleArgs, Want: cycle, Reply: `{"message":"ok","billing_cycle":"Yearly"}`, WantOut: []string{"Service 42 billing cycle is now Yearly."}},
		{Name: "cycle refused", Args: cycleArgs, Want: cycle, Code: 400, Reply: `{"message":"Service must be active."}`, WantErr: "Service must be active."},
		{Name: "cycle null", Args: cycleArgs, Want: cycle, Reply: `null`, WantErr: "no response"},
		{Name: "company", Args: companyArgs, Want: company, Reply: onCompany, WantOut: []string{"Service 42 is now invoiced to Example SRL."}},
		{Name: "company not applied", Args: companyArgs, Want: company, Reply: onPerson, WantErr: "still"},
		{Name: "personal", Args: personalArgs, Want: personal, Reply: onPerson, WantOut: []string{"Service 42 is now invoiced to the account holder."}},
		{Name: "personal not applied", Args: personalArgs, Want: personal, Reply: onCompany, WantErr: "still"},
		{Name: "company null", Args: companyArgs, Want: company, Reply: `null`, WantErr: "no response"},
	})
	clitest.Refused(t, Cmd, cycleArgs[:5], "open invoice")
	clitest.Refused(t, Cmd, companyArgs[:5], "company 7")
	clitest.Refused(t, Cmd, personalArgs[:4], "account holder")
	clitest.Refused(t, Cmd, []string{"service", "change-company", "42"}, "--company-id or --personal")
	clitest.Refused(t, Cmd, []string{"service", "change-company", "42", "--company-id", "7", "--personal"}, "company-id")
}

func TestInvoicePDF(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	want := clitest.Call{Method: "GET", Path: "/api/billing/invoices/42/pdf/"}
	for _, tc := range []struct {
		name, reply, wantErr string
		code                 int
	}{
		{name: "saved", code: 200, reply: "%PDF-1.7\n\x00\xff"},
		{name: "not a PDF", code: 200, reply: "<html>", wantErr: "not a PDF"},
		{name: "empty", code: 200, wantErr: "empty"},
		{name: "refused", code: 404, reply: `{"detail":"Not found."}`, wantErr: "Not found."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "invoice.pdf")
			calls, out, _, err := clitest.Run(t, Cmd, "", clitest.Answer(tc.code, tc.reply), "invoice", "pdf", "42", "--file", path)
			if len(calls) != 1 || calls[0] != want {
				t.Fatalf("requests = %+v", calls)
			}
			if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "HttpClientFile*")); len(left) != 0 {
				t.Errorf("temp files left behind: %v", left)
			}
			data, readErr := os.ReadFile(path)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || readErr == nil {
					t.Fatalf("err = %v, file err = %v", err, readErr)
				}
				return
			}
			if err != nil || string(data) != tc.reply || out != "Invoice 42 saved to "+path+".\n" {
				t.Fatalf("err = %v, file = %q, out = %q", err, data, out)
			}
			if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
				t.Errorf("mode = %v", info.Mode())
			}
		})
	}
	clitest.Refused(t, Cmd, []string{"invoice", "pdf", "42"}, "required flag")
}

func TestFundsLogShowsCardRefunds(t *testing.T) {
	entry := func(id, operation string) string {
		return `{"id":` + id + `,"date":"2026-12-26","operation":"` + operation + `","amount":"-5.00","balance":"10.00","for_date":null}`
	}
	clitest.RunCases(t, Cmd, []clitest.Case{{
		Name: "refund entries", Args: []string{"funds", "log"},
		Reply:   `{"count":2,"next":null,"previous":null,"results":[` + entry("1", "refund_hold") + "," + entry("2", "refund_release") + `]}`,
		Want:    clitest.Call{Method: "GET", Path: "/api/billing/funds-log/", Query: "page=1"},
		WantOut: []string{"1 refund_hold -5.00 10.00", "2 refund_release -5.00 10.00"},
	}})
}
