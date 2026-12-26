package compute

import (
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"
)

func TestServerModifyGeneration(t *testing.T) {
	want := clitest.Call{Method: "POST", Path: "/api/cloud/servers/5/modify-generation/", Body: `{"generation":"dedicated-1"}`}
	args := []string{"server", "modify-generation", "5", "--generation", "dedicated-1", "--force"}
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "started", Args: args, Reply: `{"upgrading":true}`, Want: want, WantOut: []string{"Server 5 is moving to generation dedicated-1", "A stopped server stays stopped."}},
		{Name: "json", Args: append(args, "-o", "json"), Reply: `{"upgrading":true}`, Want: want, WantOut: []string{`"upgrading": true`}},
		{Name: "not started", Args: args, Reply: `{"upgrading":false}`, Want: want, WantErr: "did not start"},
		{Name: "null", Args: args, Reply: `null`, Want: want, WantErr: "no response"},
		{Name: "refused", Args: args, Code: 400, Reply: `{"message":"Server must be active for this action."}`, Want: want, WantErr: "must be active"},
	})
	clitest.Refused(t, Cmd, args[:5], "cannot be reversed")
	clitest.Refused(t, Cmd, args[:5], "A running server restarts once")
	clitest.Refused(t, Cmd, args[:3], "required flag")
	for _, slug := range []string{"", " ", "two words", "dedicated\n"} {
		clitest.Refused(t, Cmd, []string{"server", "modify-generation", "5", "--generation", slug, "--force"}, "--generation")
	}
}
