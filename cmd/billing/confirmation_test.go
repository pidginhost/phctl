package billing

import (
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"
)

func TestServiceCompanyConfirmation(t *testing.T) {
	const path = "/api/billing/services/42/change-company/"
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "personal JSON", Args: []string{"service", "change-company", "42", "--personal", "-f", "-o", "json"},
			Want:  clitest.Call{Method: "POST", Path: path, Body: `{"company_id":null}`},
			Reply: `{"message":"ok","company":null}`, WantOut: []string{`"company": null`}},
		{Name: "invalid company ID", Args: []string{"service", "change-company", "42", "--company-id", "7", "-f"},
			Want:  clitest.Call{Method: "POST", Path: path, Body: `{"company_id":7}`},
			Reply: `{"message":"ok","company":{"id":7.5,"name":"Other"}}`, WantErr: "still"},
	})
	clitest.Refused(t, Cmd, []string{"service", "change-company", "42", "--company-id", "0", "-f"}, "--company-id")
}

func TestLowBalanceChecksReturnedValue(t *testing.T) {
	const path = "/api/billing/funds/notification-settings/"
	fixed := []string{"funds", "notification-settings", "--type", "fixed", "--amount", "25.50"}
	want := clitest.Call{Method: "POST", Path: path, Body: `{"threshold_amount":"25.50","threshold_type":"fixed"}`}
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "numeric amount", Args: fixed, Want: want, Reply: `{"message":"ok","threshold_type":"fixed","threshold_amount":25.5,"threshold_days":null}`, WantOut: []string{"below 25.5"}},
		{Name: "unchanged amount", Args: fixed, Want: want, Reply: `{"message":"ok","threshold_type":"fixed","threshold_amount":"10.00","threshold_days":null}`, WantErr: "amount"},
		{Name: "unchanged days", Args: []string{"funds", "notification-settings", "--type", "days", "--days", "7"},
			Want:  clitest.Call{Method: "POST", Path: path, Body: `{"threshold_days":7,"threshold_type":"days"}`},
			Reply: `{"message":"ok","threshold_type":"days","threshold_amount":null,"threshold_days":3}`, WantErr: "days"},
	})
}
