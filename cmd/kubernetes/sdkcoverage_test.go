package kubernetes

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const (
	blockedOperationJSON = `{"id":77,"kind":"reboot","source":"api","target_hostname":"node-a",` +
		`"status":"blocked","reason":"drain_pdb_blocked","message":"A disruption budget blocks the drain.",` +
		`"bypass_pdb":false,"delete_unmanaged_pods":false,"local_data_loss_accepted":true,` +
		`"bypass_pdb_confirmed_at":null,"unmanaged_pods_confirmed_at":null,"actor_label":"user@example.com",` +
		`"created_at":"2026-10-01T10:00:00Z","updated_at":"2026-10-01T10:05:00Z","finished_at":null,` +
		`"allowed_actions":["cancel","retry"]}`

	journalJSON = `{"id":8,"kind":"downsize","status":"needs_attention","reason":"drain_failed",` +
		`"message":"A node could not be drained.","requested_pool_size":2,"local_data_loss_accepted":true,` +
		`"actor_label":"user@example.com","created_at":"2026-10-01T10:00:00Z","updated_at":"2026-10-01T10:05:00Z",` +
		`"finished_at":null,"items":[{"target_hostname":"node-b","cordoned_at":"2026-10-01T10:01:00Z",` +
		`"drained_at":null,"detached_at":null,"validated_at":null,"reset_started_at":null,` +
		`"reset_completed_at":null,"node_deleted_at":null,"vm_deleted_at":null,"uncordoned_at":null}],` +
		`"allowed_actions":[]}`

	encryptionJSON = `{"mode":"wireguard","status":"enabled_restart_required","changed_at":"2026-10-01T10:00:00Z",` +
		`"verified_at":null,"restart_required":true,"restart_required_at":"2026-10-01T10:00:00Z",` +
		`"restart_checked_at":null,"stale_pod_count":12,"reason":"","error":"",` +
		`"per_node":{"node-b":{"mode":"wireguard","peers":2},"node-a":{"mode":"wireguard","peers":2}},` +
		`"operation":` + encryptionOperationJSON + `}`

	encryptionOperationJSON = `{"id":5,"kind":"toggle","status":"pending","requested_mode":"wireguard",` +
		`"previous_mode":"none","reason":"","message":"","override_unverifiable":false,"request_id":"",` +
		`"created_at":"2026-10-01T10:00:00Z","finished_at":null}`

	lbPlanJSON = `{"inspection_id":"abc123","convergence":"action_required","level":1,` +
		`"actions":["upgrade_gateway","replace_envoy"],"blockers":[],"can_execute":true}`

	lbReimageJSON = `{"operation":null,"start":{"eligible":true,"reason":null,"plan_id":"plan-1"}}`
)

func page(item string) string {
	return `{"count":1,"next":null,"previous":null,"results":[` + item + `]}`
}

func mustObject(t *testing.T, raw string) map[string]any {
	t.Helper()
	var v map[string]any
	if raw == "" {
		return nil
	}
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// Each command sends exactly this request and renders this answer.
func TestSDKCoverageRequests(t *testing.T) {
	for _, tc := range []struct {
		name     string
		cmd      *cobra.Command
		args     []string
		flags    map[string]string
		code     int
		reply    string
		method   string
		path     string
		wantBody string
		want     []string
	}{
		{"operation list", nodeOperationListCmd, []string{"42"}, nil, 200, page(blockedOperationJSON),
			"GET", "/api/kubernetes/clusters/42/node-operations/", "", []string{"77", "reboot", "node-a", "blocked", "drain_pdb_blocked"}},
		{"operation get", nodeOperationGetCmd, []string{"42", "77"}, nil, 200, blockedOperationJSON,
			"GET", "/api/kubernetes/clusters/42/node-operations/77/", "", []string{"A disruption budget blocks the drain.", "cancel, retry"}},
		{"operation cancel", nodeOperationCancelCmd, []string{"42", "77"}, nil, 200,
			strings.Replace(blockedOperationJSON, `"blocked"`, `"aborted"`, 1),
			"POST", "/api/kubernetes/clusters/42/node-operations/77/cancel/", "", []string{"cancelled", "node-a"}},
		{"operation retry", nodeOperationRetryCmd, []string{"42", "77"}, nil, 202, nodeOperationJSON,
			"POST", "/api/kubernetes/clusters/42/node-operations/77/retry/", "{}", []string{"77", "pending"}},
		{"operation retry overrides", nodeOperationRetryCmd, []string{"42", "77"},
			map[string]string{"bypass-pdb": "true", "acknowledge-pdb-bypass": "true",
				"delete-unmanaged-pods": "true", "acknowledge-unmanaged-pod-deletion": "true"}, 202,
			strings.NewReplacer(`"bypass_pdb":false`, `"bypass_pdb":true`,
				`"delete_unmanaged_pods":false`, `"delete_unmanaged_pods":true`).Replace(nodeOperationJSON),
			"POST", "/api/kubernetes/clusters/42/node-operations/77/retry/",
			`{"bypass_pdb":true,"acknowledge_pdb_bypass":true,"delete_unmanaged_pods":true,"acknowledge_unmanaged_pod_deletion":true}`,
			[]string{"77"}},
		{"node reboot", nodeRebootCmd, []string{"42", "3", "11"}, map[string]string{"accept-local-data-loss": "true"},
			202, strings.Replace(blockedOperationJSON, `"blocked"`, `"pending"`, 1), "POST", "/api/kubernetes/clusters/42/resource-pools/3/nodes/11/reboot/",
			`{"local_data_loss_accepted":true}`, []string{"operation 77", "pending"}},
		{"removal list", poolRemovalListCmd, []string{"42"}, nil, 200, page(journalJSON),
			"GET", "/api/kubernetes/clusters/42/pool-removal-journals/", "", []string{"8", "downsize", "needs_attention", "drain_failed"}},
		{"removal get", poolRemovalGetCmd, []string{"42", "8"}, nil, 200, journalJSON,
			"GET", "/api/kubernetes/clusters/42/pool-removal-journals/8/", "",
			[]string{"A node could not be drained.", "node-b", "cordoned", "2026-10-01T10:01:00Z"}},
		{"encryption show", encryptionShowCmd, []string{"42"}, nil, 200, encryptionJSON,
			"GET", "/api/kubernetes/clusters/42/encryption/", "", []string{"enabled_restart_required", "12", "node-a", "5 (pending)"}},
		{"encryption recheck", encryptionRecheckCmd, []string{"42"}, nil, 200, encryptionJSON,
			"POST", "/api/kubernetes/clusters/42/encryption/recheck/", "", []string{"enabled_restart_required", "12"}},
		{"encryption enable", encryptionEnableCmd, []string{"42"}, map[string]string{"acknowledge-workload-restart": "true"},
			202, encryptionOperationJSON, "POST", "/api/kubernetes/clusters/42/encryption/",
			`{"mode":"wireguard","acknowledge_workload_restart":true}`, []string{"operation 5", "pending"}},
		{"encryption disable", encryptionDisableCmd, []string{"42"}, map[string]string{"acknowledge-workload-restart": "true"},
			202, strings.Replace(encryptionOperationJSON, `"requested_mode":"wireguard"`, `"requested_mode":"none"`, 1),
			"POST", "/api/kubernetes/clusters/42/encryption/",
			`{"mode":"none","acknowledge_workload_restart":true}`, []string{"operation 5"}},
		{"lb upgrade dry run", clusterUpgradeLBCmd, []string{"42"}, map[string]string{"dry-run": "true"}, 200, lbPlanJSON,
			"POST", "/api/kubernetes/clusters/42/upgrade-lb/", `{"dry_run":true}`, []string{"abc123", "replace_envoy"}},
		{"lb reimage status", lbReimageStatusCmd, []string{"42"}, nil, 200,
			`{"operation":{"operation_id":"op-1","state":"done","rollback_until":"2026-10-02T10:00:00Z"},"start":null}`,
			"GET", "/api/kubernetes/clusters/42/lb-reimage/", "", []string{"op-1", "done", "2026-10-02T10:00:00Z", "not offered"}},
		// The API answers a JSON null with a server error, so a plain flip sends an object.
		{"toggle flips", clusterToggleVMAccessCmd, []string{"42"}, nil, 200, `{"enabled":true,"message":"x"}`,
			"POST", "/api/kubernetes/clusters/42/toggle-cloud-vm-access/", "{}", []string{"now enabled"}},
		{"toggle sets off", clusterToggleVMAccessCmd, []string{"42"}, map[string]string{"enabled": "false"}, 200,
			`{"enabled":false,"message":"x"}`,
			"POST", "/api/kubernetes/clusters/42/toggle-cloud-vm-access/", `{"enabled":false}`, []string{"now disabled"}},
		{"cluster create as before", clusterCreateCmd, nil, map[string]string{"type": "dev", "package": "vm-4"}, 201, `{"id":42}`,
			"POST", "/api/kubernetes/clusters/",
			`{"cluster_type":"dev","resource_pool_package":"vm-4","dual_stack":false}`, []string{"42"}},
		{"cluster create all", clusterCreateCmd, nil, map[string]string{"type": "dev", "package": "vm-4",
			"features": "cert-manager,metrics-server", "enable-gateway-api": "false", "dual-stack": "true", "generation": "gen2"},
			201, `{"id":42}`, "POST", "/api/kubernetes/clusters/",
			`{"cluster_type":"dev","resource_pool_package":"vm-4","dual_stack":true,"features":["cert-manager","metrics-server"],"enable_gateway_api":false,"generation":"gen2"}`,
			[]string{"42"}},
		{"pool create generation", poolCreateCmd, []string{"42"}, map[string]string{"package": "vm-4", "size": "2", "generation": "gen2"},
			201, `{"id":3}`, "POST", "/api/kubernetes/clusters/42/resource-pools/",
			`{"resource_pool_package":"vm-4","resource_pool_size":2,"generation":"gen2"}`, []string{"3"}},
		{"pool resize without acknowledgement", poolResizeCmd, []string{"42", "3"}, map[string]string{"size": "1"}, 200, poolJSON,
			"PATCH", "/api/kubernetes/clusters/42/resource-pools/3/",
			`{"new_size":1}`, []string{"requested"}},
		{"pool resize data loss", poolResizeCmd, []string{"42", "3"}, map[string]string{"size": "1", "accept-local-data-loss": "true"},
			200, poolJSON, "PATCH", "/api/kubernetes/clusters/42/resource-pools/3/",
			`{"new_size":1,"local_data_loss_accepted":true}`, []string{"requested"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setFlags(t, tc.cmd, tc.flags)
			rec, out, _, err := runCmd(t, tc.cmd, tc.args, reply(tc.code, tc.reply), "table", "", true)
			if err != nil {
				t.Fatalf("RunE: %v", err)
			}
			if rec.count() != 1 {
				t.Fatalf("requests = %d, want 1", rec.count())
			}
			call := rec.last()
			if call.method != tc.method || call.path != tc.path {
				t.Errorf("call = %s %s, want %s %s", call.method, call.path, tc.method, tc.path)
			}
			if want := mustObject(t, tc.wantBody); !reflect.DeepEqual(call.body, want) {
				t.Errorf("body = %#v, want %#v", call.body, want)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("output missing %q:\n%s", want, out)
				}
			}

			for _, empty := range []string{"", "null"} {
				if _, _, _, err := runCmd(t, tc.cmd, tc.args, reply(tc.code, empty), "table", "", true); err == nil {
					t.Errorf("body %q was reported as success", empty)
				}
			}
			_, out, _, err = runCmd(t, tc.cmd, tc.args,
				reply(http.StatusConflict, `{"reason":"busy","message":"Try again later."}`), "table", "", true)
			if err == nil || !strings.Contains(err.Error(), "Try again later.") {
				t.Errorf("error = %v, want the API refusal", err)
			}
			if out != "" {
				t.Errorf("refused request printed success: %q", out)
			}
			_, out, _, err = runCmd(t, tc.cmd, tc.args, reply(tc.code, tc.reply), "json", "", true)
			if err != nil || !json.Valid([]byte(out)) {
				t.Errorf("-o json printed %q (error %v)", out, err)
			}
		})
	}
}

func TestSDKCoverageConfirmsFirst(t *testing.T) {
	ack := map[string]string{"acknowledge-workload-restart": "true"}
	for _, tc := range []struct {
		name  string
		cmd   *cobra.Command
		args  []string
		flags map[string]string
		want  string
	}{
		{"reboot", nodeRebootCmd, []string{"42", "3", "11"}, map[string]string{"accept-local-data-loss": "true"}, "destroyed"},
		{"retry", nodeOperationRetryCmd, []string{"42", "77"}, nil, "drained again"},
		{"retry bypass", nodeOperationRetryCmd, []string{"42", "77"}, map[string]string{"bypass-pdb": "true"}, "disruption budget"},
		{"retry unmanaged", nodeOperationRetryCmd, []string{"42", "77"}, map[string]string{"delete-unmanaged-pods": "true"}, "not recreated"},
		{"enable", encryptionEnableCmd, []string{"42"}, ack, "restart"},
		{"disable", encryptionDisableCmd, []string{"42"}, ack, "restart"},
		{"toggle", clusterToggleVMAccessCmd, []string{"42"}, map[string]string{"enabled": "false"}, "Disable cloud VM access"},
		{"resize", poolResizeCmd, []string{"42", "3"}, map[string]string{"size": "1", "accept-local-data-loss": "true"}, "destroyed"},
		{"cluster create", clusterCreateCmd, nil, map[string]string{"type": "dev", "package": "vm-4"},
			`Create a "dev" cluster with package "vm-4"? This is a paid resource.`},
		{"cluster create sized", clusterCreateCmd, nil, map[string]string{"type": "dev", "package": "vm-4", "pool-size": "3"},
			`Create a "dev" cluster with package "vm-4" and 3 node(s)? This is a paid resource.`},
		{"cluster type with newline", clusterCreateCmd, nil, map[string]string{"type": "dev\r\nprod", "package": "vm-4"},
			`Create a "dev\r\nprod" cluster with package "vm-4"? This is a paid resource.`},
		{"pool create", poolCreateCmd, []string{"42"}, map[string]string{"package": "vm-4", "size": "2"},
			`Add a pool of 2 node(s) with package "vm-4" to cluster 42? This is a paid resource.`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setFlags(t, tc.cmd, tc.flags)
			rec, out, errOut, err := runCmd(t, tc.cmd, tc.args, okBody("{}"), "table", "n\n", false)
			if err != nil || rec.count() != 0 || out != "" {
				t.Errorf("declined: error=%v, requests=%d, stdout=%q", err, rec.count(), out)
			}
			if !strings.Contains(errOut, "[y/N]") || !strings.Contains(errOut, tc.want) {
				t.Errorf("prompt = %q, want it to say %q", errOut, tc.want)
			}
		})
	}
}

func TestCreateConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cmd   *cobra.Command
		args  []string
		flags map[string]string
		path  string
	}{
		{"cluster", clusterCreateCmd, nil, map[string]string{"type": "dev", "package": "vm-4", "pool-size": "3"},
			"/api/kubernetes/clusters/"},
		{"pool", poolCreateCmd, []string{"42"}, map[string]string{"package": "vm-4", "size": "3"},
			"/api/kubernetes/clusters/42/resource-pools/"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setFlags(t, tc.cmd, tc.flags)
			created := reply(201, `{"id":9}`)
			rec, out, prompt, err := runCmd(t, tc.cmd, tc.args, created, "json", "", false)
			if err != nil || rec.count() != 0 || out != "" || !strings.Contains(prompt, "paid resource. [y/N]") {
				t.Fatalf("EOF: err=%v requests=%d stdout=%q prompt=%q", err, rec.count(), out, prompt)
			}

			rec, out, accepted, err := runCmd(t, tc.cmd, tc.args, created, "json", "yes\n", false)
			if err != nil || rec.count() != 1 || accepted != prompt || mustObject(t, out)["id"] != float64(9) {
				t.Fatalf("accepted: err=%v requests=%d stdout=%q prompt=%q", err, rec.count(), out, accepted)
			}
			call := rec.last()
			if call.method != "POST" || call.path != tc.path || call.body["resource_pool_size"] != float64(3) {
				t.Errorf("unexpected create request: %+v", call)
			}

			forced, result, prompt, err := runCmd(t, tc.cmd, tc.args, created, "json", "", true)
			if err != nil || prompt != "" || result != out || !reflect.DeepEqual(forced.calls, rec.calls) {
				t.Errorf("forced: err=%v requests=%+v stdout=%q prompt=%q", err, forced.calls, result, prompt)
			}
		})
	}
}

func TestSDKCoverageRefusesMissingAcknowledgement(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cmd   *cobra.Command
		args  []string
		flags map[string]string
		want  string
	}{
		{"reboot", nodeRebootCmd, []string{"42", "3", "11"}, nil, "--accept-local-data-loss"},
		{"enable", encryptionEnableCmd, []string{"42"}, nil, "--acknowledge-workload-restart"},
		{"disable", encryptionDisableCmd, []string{"42"}, nil, "--acknowledge-workload-restart"},
		{"reimage", lbReimageStartCmd, []string{"42"}, map[string]string{"confirm-name": " "}, "--confirm-name"},
		{"create feature", clusterCreateCmd, nil, map[string]string{"features": "nope"}, "--features"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setFlags(t, tc.cmd, tc.flags)
			rec, _, _, err := runCmd(t, tc.cmd, tc.args, okBody("{}"), "table", "y\n", true)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want %s", err, tc.want)
			}
			if rec.count() != 0 {
				t.Errorf("requests = %d, want none", rec.count())
			}
		})
	}
}

// A 2xx answer that shows the change did not happen is an error.
func TestSDKCoverageRejectsUnappliedChange(t *testing.T) {
	ack := map[string]string{"acknowledge-workload-restart": "true"}
	for _, tc := range []struct {
		name  string
		cmd   *cobra.Command
		args  []string
		flags map[string]string
		reply string
		want  string
	}{
		{"cancel left the node cordoned", nodeOperationCancelCmd, []string{"42", "77"}, nil,
			strings.Replace(blockedOperationJSON, `"blocked"`, `"needs_attention"`, 1), "needs_attention"},
		{"retry dropped the override", nodeOperationRetryCmd, []string{"42", "77"}, map[string]string{"bypass-pdb": "true"},
			nodeOperationJSON, "bypass-pdb"},
		{"reboot returned deletion", nodeRebootCmd, []string{"42", "3", "11"}, map[string]string{"accept-local-data-loss": "true"},
			nodeOperationJSON, "delete"},
		{"retry failed", nodeOperationRetryCmd, []string{"42", "77"}, nil,
			strings.Replace(nodeOperationJSON, `"pending"`, `"failed"`, 1), "failed"},
		{"another operation", nodeOperationGetCmd, []string{"42", "78"}, nil, nodeOperationJSON, "77"},
		{"another removal", poolRemovalGetCmd, []string{"42", "9"}, nil, journalJSON, "8"},
		{"encryption not queued", encryptionEnableCmd, []string{"42"}, ack,
			strings.Replace(encryptionOperationJSON, `"pending"`, `"failed"`, 1), "failed"},
		{"encryption other mode", encryptionDisableCmd, []string{"42"}, ack, encryptionOperationJSON, "wireguard"},
		{"toggle", clusterToggleVMAccessCmd, []string{"42"}, map[string]string{"enabled": "false"},
			`{"enabled":true,"message":"x"}`, "enabled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setFlags(t, tc.cmd, tc.flags)
			_, out, _, err := runCmd(t, tc.cmd, tc.args, okBody(tc.reply), "table", "", true)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want it to mention %q", err, tc.want)
			}
			if out != "" {
				t.Errorf("printed success: %q", out)
			}
		})
	}
}

// plannedLB answers the inspection with plan and the apply with code and body.
func plannedLB(plan string, code int, body string) func(apiCall, int) (int, string) {
	return func(_ apiCall, n int) (int, string) {
		if n == 0 {
			return http.StatusOK, plan
		}
		return code, body
	}
}

func TestUpgradeLBAppliesTheInspectedPlan(t *testing.T) {
	started := `{"operation_id":"9","status":"pending"}`
	for _, format := range []string{"table", "json"} {
		rec, out, errOut, err := runCmd(t, clusterUpgradeLBCmd, []string{"42"},
			plannedLB(lbPlanJSON, http.StatusAccepted, started), format, "y\n", false)
		if err != nil {
			t.Fatalf("RunE: %v", err)
		}
		if rec.count() != 2 || !reflect.DeepEqual(rec.last().body, map[string]any{"inspection_id": "abc123"}) {
			t.Fatalf("calls = %+v, want an inspection and its apply", rec.calls)
		}
		if !strings.Contains(errOut, "replace_envoy") || !strings.Contains(errOut, "interrupted") {
			t.Errorf("prompt did not show the plan and the interruption:\n%s", errOut)
		}
		if format == "json" && !reflect.DeepEqual(mustObject(t, out), mustObject(t, started)) {
			t.Errorf("-o json = %q, want only the operation", out)
		}
		if format == "table" && !strings.Contains(out, "operation 9") {
			t.Errorf("output = %q", out)
		}
	}
}

func TestUpgradeLBSendsNothingWithoutAnAppliablePlan(t *testing.T) {
	blocked := `{"inspection_id":"abc123","convergence":"manual_review","level":null,"actions":[],"blockers":["not_inspected"],"can_execute":false}`
	current := strings.NewReplacer("manual_review", "current", `"not_inspected"`, "").Replace(blocked)
	for _, tc := range []struct {
		name    string
		plan    string
		flags   map[string]string
		stdin   string
		wantErr string
	}{
		{"declined", lbPlanJSON, nil, "n\n", ""},
		{"up to date", current, nil, "y\n", ""},
		{"blocked", blocked, nil, "y\n", "not_inspected"},
		{"other inspection", lbPlanJSON, map[string]string{"inspection-id": "old"}, "y\n", "abc123"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setFlags(t, clusterUpgradeLBCmd, tc.flags)
			rec, _, _, err := runCmd(t, clusterUpgradeLBCmd, []string{"42"}, okBody(tc.plan), "table", tc.stdin, false)
			if rec.count() != 1 {
				t.Errorf("requests = %d, want only the inspection", rec.count())
			}
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Errorf("error = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestUpgradeLBReportsAFailedApply(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
		want string
	}{
		{"plan moved", http.StatusConflict, strings.Replace(lbPlanJSON, "abc123", "new456", 1), "new456"},
		{"plan instead of an operation", http.StatusOK, lbPlanJSON, "did not start"},
		{"empty", http.StatusAccepted, "", "no operation"},
		{"null", http.StatusAccepted, "null", "no operation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, out, _, err := runCmd(t, clusterUpgradeLBCmd, []string{"42"},
				plannedLB(lbPlanJSON, tc.code, tc.body), "table", "", true)
			if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" {
				t.Errorf("error = %v, stdout = %q, want %q", err, out, tc.want)
			}
		})
	}
}

func TestLBReimageStartSendsThePlanAndTypedName(t *testing.T) {
	setFlags(t, lbReimageStartCmd, map[string]string{"confirm-name": "demo"})
	rec, out, errOut, err := runCmd(t, lbReimageStartCmd, []string{"42"},
		plannedLB(lbReimageJSON, http.StatusAccepted, `{"operation_id":"op-1"}`), "table", "y\n", false)
	if err != nil {
		t.Fatalf("RunE: %v", err)
	}
	if rec.count() != 2 || rec.last().method != http.MethodPost || rec.last().path != "/api/kubernetes/clusters/42/lb-reimage/" ||
		!reflect.DeepEqual(rec.last().body, map[string]any{"plan_id": "plan-1", "confirmation": "demo"}) {
		t.Fatalf("calls = %+v", rec.calls)
	}
	if !strings.Contains(errOut, "plan-1") || !strings.Contains(errOut, "stops") {
		t.Errorf("prompt = %q", errOut)
	}
	if !strings.Contains(out, "op-1") {
		t.Errorf("output = %q", out)
	}
}

func TestLBReimageStartRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status string
		planID string
		stdin  string
		code   int
		body   string
		calls  int
		want   string
	}{
		{"declined", lbReimageJSON, "", "n\n", 202, "", 1, ""},
		{"not offered", `{"operation":null,"start":null}`, "", "y\n", 202, "", 1, "not offered"},
		{"busy", `{"operation":null,"start":{"eligible":false,"reason":"busy","plan_id":"plan-1"}}`, "", "y\n", 202, "", 1, "busy"},
		{"other plan", lbReimageJSON, "plan-0", "y\n", 202, "", 1, "plan-1"},
		{"empty status", "null", "", "y\n", 202, "", 1, "no status"},
		{"wrong name", lbReimageJSON, "", "y\n", 409, `{"refusal":"confirmation_invalid"}`, 2, "confirmation_invalid"},
		{"empty answer", lbReimageJSON, "", "y\n", 202, "null", 2, "no operation"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flags := map[string]string{"confirm-name": "demo"}
			if tc.planID != "" {
				flags["plan-id"] = tc.planID
			}
			setFlags(t, lbReimageStartCmd, flags)
			rec, out, _, err := runCmd(t, lbReimageStartCmd, []string{"42"},
				plannedLB(tc.status, tc.code, tc.body), "table", tc.stdin, false)
			if rec.count() != tc.calls || out != "" {
				t.Errorf("requests = %d, want %d; stdout = %q", rec.count(), tc.calls, out)
			}
			if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Errorf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSDKCoverageListsFollowPages(t *testing.T) {
	for _, tc := range []struct {
		cmd  *cobra.Command
		item string
	}{{nodeOperationListCmd, blockedOperationJSON}, {poolRemovalListCmd, journalJSON}} {
		rec, _, _, err := runCmd(t, tc.cmd, []string{"42"}, func(_ apiCall, n int) (int, string) {
			if n == 0 {
				return 200, strings.Replace(page(tc.item), `"next":null`, `"next":"https://api.test/next"`, 1)
			}
			return 200, page(tc.item)
		}, "table", "", false)
		if err != nil || rec.count() != 2 || rec.last().query.Get("page") != "2" {
			t.Errorf("%s: error=%v calls=%+v", tc.cmd.CommandPath(), err, rec.calls)
		}
	}
}
