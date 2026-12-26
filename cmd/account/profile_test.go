package account

import (
	"strings"
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"
)

const (
	profileJSON = `{"first_name":"Ana","last_name":"Pop","funds":"12.5000","phone":"+40722000000"}`
	sshKeyJSON  = `{"id":5,"alias":"laptop","fingerprint":"SHA256:example","key":"ssh-ed25519 AAAAexample ana@example.com"}`
)

func TestProfileAndSSHKeyCommands(t *testing.T) {
	const profile, key = "/api/account/profile", "/api/account/ssh-keys/5/"
	clitest.RunCases(t, Cmd, []clitest.Case{
		{
			Name: "profile update", Args: []string{"profile", "update", "--first-name", "Ana", "--last-name", "Pop", "--phone", "0722000000"},
			Reply:   profileJSON,
			Want:    clitest.Call{Method: "PATCH", Path: profile, Body: `{"first_name":"Ana","last_name":"Pop","phone":"0722000000"}`},
			WantOut: []string{"Profile updated (Name: Ana Pop, Phone: +40722000000)"},
		},
		{
			Name: "profile update one field as JSON", Args: []string{"profile", "update", "--phone", "", "-o", "json"}, Reply: profileJSON,
			Want:    clitest.Call{Method: "PATCH", Path: profile, Body: `{"phone":""}`},
			WantOut: []string{`"funds": "12.5000"`},
		},
		{
			Name: "profile update not stored", Args: []string{"profile", "update", "--first-name", "Eva"}, Reply: profileJSON,
			Want: clitest.Call{Method: "PATCH", Path: profile, Body: `{"first_name":"Eva"}`}, WantErr: "--first-name was not saved",
		},
		{
			Name: "profile update null", Args: []string{"profile", "update", "--first-name", "Ana"}, Reply: `null`,
			Want: clitest.Call{Method: "PATCH", Path: profile, Body: `{"first_name":"Ana"}`}, WantErr: "no profile",
		},
		{
			Name: "profile update refused", Args: []string{"profile", "update", "--phone", "1"}, Code: 400, Reply: `{"phone":["Invalid phone number."]}`,
			Want: clitest.Call{Method: "PATCH", Path: profile, Body: `{"phone":"1"}`}, WantErr: "Invalid phone number.",
		},
		{
			Name: "ssh-key get", Args: []string{"ssh-key", "get", "5"}, Reply: sshKeyJSON,
			Want:    clitest.Call{Method: "GET", Path: key},
			WantOut: []string{"Alias: laptop", "Fingerprint: SHA256:example", "Key: ssh-ed25519 AAAAexample"},
		},
		{
			Name: "ssh-key get null", Args: []string{"ssh-key", "get", "5"}, Reply: `null`,
			Want: clitest.Call{Method: "GET", Path: key}, WantErr: "no key",
		},
		{
			Name: "ssh-key rename", Args: []string{"ssh-key", "rename", "5", "--alias", "laptop"}, Reply: sshKeyJSON,
			Want:    clitest.Call{Method: "PATCH", Path: key, Body: `{"alias":"laptop"}`},
			WantOut: []string{"SSH key 5 renamed to laptop."},
		},
		{
			Name: "ssh-key rename not stored", Args: []string{"ssh-key", "rename", "5", "--alias", "desk"}, Reply: sshKeyJSON,
			Want: clitest.Call{Method: "PATCH", Path: key, Body: `{"alias":"desk"}`}, WantErr: "--alias was not saved",
		},
		{
			Name: "ssh-key rename null", Args: []string{"ssh-key", "rename", "5", "--alias", "desk"}, Reply: `null`,
			Want: clitest.Call{Method: "PATCH", Path: key, Body: `{"alias":"desk"}`}, WantErr: "no key",
		},
	})
	clitest.Refused(t, Cmd, []string{"profile", "update"}, "nothing to update")
	clitest.Refused(t, Cmd, []string{"ssh-key", "rename", "5"}, "required flag")
}

func TestAPITokenScope(t *testing.T) {
	const path = "/api/account/api-tokens/"
	const token = `{"id":9,"name":"ci","scope":"read_only","key":"example-token-value","created":"2026-12-01T00:00:00Z"}`
	args := []string{"api-token", "create", "--name", "ci", "--scope", "read_only"}
	want := clitest.Call{Method: "POST", Path: path, Body: `{"name":"ci","scope":"read_only"}`}
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "sent", Args: args, Code: 201, Reply: token, Want: want, WantOut: []string{"Token: example-token-value"}},
		{Name: "wider than asked", Args: args, Code: 201, Reply: strings.Replace(token, "read_only", "read_write", 1), Want: want, WantErr: "delete token 9"},
		{Name: "refused", Args: args, Code: 400, Reply: `["Maximum of 10 API tokens allowed."]`, Want: want, WantErr: "Maximum of 10 API tokens allowed."},
	})

	// A created token that does not decode must not end up in the error text.
	_, _, _, err := clitest.Run(t, Cmd, "", clitest.Answer(201, `{"id":"bad","name":"ci","key":"example-token-value","created":"x"}`), args...)
	if err == nil || strings.Contains(err.Error(), "example-token-value") {
		t.Fatalf("error = %v, want one that withholds the token", err)
	}
}

func TestDashboard(t *testing.T) {
	const path = "/api/account/dashboard/"
	const invoice = `{"id":41,"number_proforma":"PRO-41","number_fiscal":"","status":"unpaid","invoice_type":"standard",` +
		`"can_pay_with_funds":true,"subtotal":"10.00","vat_value":"2.10","vat_percentage":21,"total":"12.10","local_amounts":null,` +
		`"invoice_date":"2026-12-01","due_date":"2026-12-15","payment_date":null}`
	const hosting = `{"billing":null,"id":6,"type":"web","panel":"cpanel","operations":["usage"],"hostname":"site.example.com","status":"active","price":"5.00","next_invoice":"2027-01-01",` +
		`"created":"2026-01-01","billing_cycle":"Monthly","package_name":"Start","node_url":null,"username":null}`
	clitest.RunCases(t, Cmd, []clitest.Case{
		{
			Name: "full", Args: []string{"dashboard"}, Want: clitest.Call{Method: "GET", Path: path},
			Reply: `{"currency":"EUR","billing":{"balance":"50.0000","unpaid_count":1,"unpaid_total":"12.10","invoices":[` + invoice + `]},` +
				`"resources":{"server_count":3,"hosting_count":1,"servers":[{"id":2,"hostname":"vm.example.com","status":"active","project":"web","cpus":null,"memory":4}],` +
				`"hosting":[` + hosting + `],"expiring_domains":[{"name":"example.com","expiration_date":"2027-01-05"}]}}`,
			WantOut: []string{"Balance: 50.0000 EUR", "Unpaid invoices: 1 (12.10 EUR)", "PRO-41 unpaid 12.10", "Servers: 3", "vm.example.com active web",
				"Hosting: 1", "site.example.com active", "Expiring domain: example.com 2027-01-05"},
		},
		{
			Name: "sections hidden from this token", Args: []string{"dashboard"}, Want: clitest.Call{Method: "GET", Path: path},
			Reply:   `{"currency":"EUR","billing":null,"resources":null}`,
			WantOut: []string{"Billing: not available to this token", "Resources: not available to this token"},
		},
		{Name: "null", Args: []string{"dashboard"}, Want: clitest.Call{Method: "GET", Path: path}, Reply: `null`, WantErr: "no dashboard"},
	})
}
