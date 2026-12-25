package kubernetes

import (
	"strings"
	"testing"
)

func TestLoadBalancerRequiresAConfirmedOperation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		reimage bool
		code    int
		body    string
	}{
		{"upgrade empty status", false, 202, `{"operation_id":"9","status":""}`},
		{"upgrade failed", false, 202, `{"operation_id":"9","status":"dispatch_failed"}`},
		{"upgrade trailing garbage", false, 202, `{"operation_id":"9","status":"pending"}x`},
		{"replacement missing ID", true, 202, `{"operation_id":""}`},
		{"replacement not accepted", true, 200, `{"operation_id":"9"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd, plan := clusterUpgradeLBCmd, lbPlanJSON
			if tc.reimage {
				cmd, plan = lbReimageStartCmd, lbReimageJSON
				setFlags(t, cmd, map[string]string{"confirm-name": "demo"})
			}
			_, out, _, err := runCmd(t, cmd, []string{"42"}, plannedLB(plan, tc.code, tc.body), "table", "", true)
			if err == nil || out != "" {
				t.Fatalf("out = %q, err = %v", out, err)
			}
		})
	}
}

func TestLoadBalancerRejectsIncompletePlans(t *testing.T) {
	for _, reimage := range []bool{false, true} {
		cmd, plan := clusterUpgradeLBCmd, strings.Replace(lbPlanJSON, "abc123", "", 1)
		if reimage {
			cmd, plan = lbReimageStartCmd, strings.Replace(lbReimageJSON, "plan-1", "", 1)
			setFlags(t, cmd, map[string]string{"confirm-name": "demo"})
		}
		rec, _, _, err := runCmd(t, cmd, []string{"42"}, okBody(plan), "table", "", true)
		if err == nil || rec.count() != 1 {
			t.Errorf("%s: sent %d requests, err = %v", cmd.Name(), rec.count(), err)
		}
	}
}
