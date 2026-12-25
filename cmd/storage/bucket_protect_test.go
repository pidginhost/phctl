package storage

import (
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"
)

func TestBucketProtect(t *testing.T) {
	const path = "/api/cloud/buckets/7/destroy-protection/"
	on := clitest.Call{Method: "POST", Path: path, Body: `{"destroy_protection":true}`}
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "enable", Args: []string{"bucket", "protect", "7"}, Want: on, Reply: `{"destroy_protection":true}`,
			WantOut: []string{"Destroy protection enabled on bucket 7."}},
		{Name: "disable", Args: []string{"bucket", "protect", "7", "--enable=false"}, Reply: `{"destroy_protection":false}`,
			Want:    clitest.Call{Method: "POST", Path: path, Body: `{"destroy_protection":false}`},
			WantOut: []string{"Destroy protection disabled on bucket 7."}},
		{Name: "not applied", Args: []string{"bucket", "protect", "7"}, Want: on, Reply: `{"destroy_protection":false}`, WantErr: "still reports false"},
		{Name: "refused", Args: []string{"bucket", "protect", "7"}, Want: on, Code: 400, Reply: `{"detail":"Deletion has started."}`, WantErr: "Deletion has started."},
		{Name: "null", Args: []string{"bucket", "protect", "7"}, Want: on, Reply: `null`, WantErr: "no response"},
		{Name: "get shows it", Args: []string{"bucket", "get", "7"}, Want: clitest.Call{Method: "GET", Path: "/api/cloud/buckets/7/"}, Reply: bucketJSON,
			WantOut: []string{"Destroy protection: false"}},
	})
	clitest.Refused(t, Cmd, []string{"bucket", "protect", "x"}, "invalid ID")
}
