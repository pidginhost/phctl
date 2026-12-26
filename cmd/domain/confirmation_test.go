package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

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
	_, out, err := execute(t, true, "", answer(201, `{"auth_code":"example-marker"}`), "transfer", "example.ro", "--auth-code", "example-marker")
	if err == nil || out != "" || strings.Contains(err.Error(), "example-marker") {
		t.Fatal("expected an error without the transfer code")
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

func TestRegistrantUpdateRejectsIgnoredChange(t *testing.T) {
	for _, flags := range [][]string{{"--company", ""}, {"--email", "new@example.com"}, {"--postal-code", "400002"}} {
		_, out, err := execute(t, false, "", answer(200, registrantJSON), append([]string{"registrant", "update", "12"}, flags...)...)
		if err == nil || out != "" {
			t.Errorf("%s: out = %q, err = %v", flags[0], out, err)
		}
	}
}
