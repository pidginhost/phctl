package email

import (
	"strings"
	"testing"
)

func TestDomainAddRequiresMatchingZone(t *testing.T) {
	for _, options := range []string{
		"freedns_external", "freedns_internal --managed-external-domain 2",
		"freedns_internal --managed-domain 1 --managed-external-domain 2",
		"freedns_external --managed-external-domain 0",
	} {
		res := phctl(t, answer(201, domainJSON), "", strings.Fields("domain add -f --service 5 --name mail.example.com --dns-source "+options)...)
		if res.err == nil || len(res.requests) != 0 {
			t.Errorf("%s: err = %v, requests = %d", options, res.err, len(res.requests))
		}
	}
}

func TestInboundRouteRequiresConfirmation(t *testing.T) {
	for _, tc := range []struct{ args, reply, want string }{
		{"create --domain 7 --pattern sales --mode webhook --webhook-url https://example.com/hook", routeJSON, "no webhook secret"},
		{"create --domain 7 --pattern sales --mode forward --forward-to a@example.com",
			with(routeJSON, `"id":9`, `"id":9,"webhook_secret":"example-marker"`), "mode was not applied"},
		{"update 8 --pattern sales", routeJSON, "returned route 9"},
	} {
		res := phctl(t, answer(201, tc.reply), "", strings.Fields("inbound-route "+tc.args)...)
		if res.err == nil || !strings.Contains(res.err.Error(), tc.want) {
			t.Errorf("%s: expected %q, got %v", tc.args, tc.want, res.err)
		}
	}
}

func TestDomainAddChecksPublishedName(t *testing.T) {
	res := phctl(t, answer(201, with(domainJSON, `"manual"`, `"freedns_external"`)), "",
		"domain", "add", "--name", "other.example.com", "--service", "5", "--dns-source", "freedns_external", "--managed-external-domain", "4", "-f")
	if res.err == nil || res.out != "" {
		t.Fatal("reported success for a different sending domain")
	}
}
