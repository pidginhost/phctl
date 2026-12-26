package freedns

import (
	"encoding/json"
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

func TestDeactivateOptionalWarning(t *testing.T) {
	args := []string{"domain", "deactivate", "example.com", "--force"}
	const reply = `{"message":"Deactivated.","warning":"The previous nameservers were not restored."}`
	_, out, _, err := clitest.Run(t, Cmd, "", clitest.Answer(200, reply), append(args, "-o", "json")...)
	var result map[string]string
	if err != nil || json.Unmarshal([]byte(out), &result) != nil || result["message"] != "Deactivated." ||
		result["warning"] != "The previous nameservers were not restored." {
		t.Errorf("warning in JSON: %q, %v", out, err)
	}
	_, out, _, err = clitest.Run(t, Cmd, "", clitest.Answer(200, `{"message":"Deactivated."}`), args...)
	if err != nil || out != "FreeDNS deactivated: Deactivated.\n" {
		t.Errorf("no warning: %q, %v", out, err)
	}
}
