package freedns

import (
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"
)

func TestDeactivateShowsWarning(t *testing.T) {
	clitest.RunCases(t, Cmd, []clitest.Case{{
		Name: "warning", Args: []string{"domain", "deactivate", "example.com", "--force"},
		Reply:   `{"message":"Deactivated.","warning":"Mail stops."}`,
		Want:    clitest.Call{Method: "POST", Path: "/api/freedns/dns/deactivate/", Body: `{"domain":"example.com","source":"internal"}`},
		WantOut: []string{"FreeDNS deactivated: Deactivated. Warning: Mail stops."},
	}})
}
