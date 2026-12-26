package compute

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const (
	publicIPv4JSON = `{"id":8,"slug":"203.0.113.7","address":"203.0.113.7","gateway":"203.0.113.1","prefix":24,"attached":true,"server":"web1.example.com","server_id":42}`
	publicIPv6JSON = `{"id":8,"slug":"2001:db8::7","address":"2001:db8::7","gateway":"2001:db8::1","prefix":64,"attached":false,"server":"","server_id":null}`
	floatingJSON   = `{"id":8,"address":"203.0.113.9","gateway":"203.0.113.1","prefix":24,"reverse_dns":"vip.example.com","label":"vip","authorized_vm_count":2,"created_at":"2026-11-01T10:00:00Z"}`
	ruleJSON       = `{"id":3,"direction":"in","action":"DROP","protocol":"tcp","source":"192.0.2.0/24","sport":"","destination":"","dport":"443","enabled":false,"position":5,"has_error":false,"error_message":""}`
	ruleSetJSON    = `{"id":9,"name":"web","status":"validated","rules":[],"read_only":false}`
	generationJSON = `{"slug":"compute-optimized","name":"Compute","description":"Fast","cpu_label":"CPU","price_multiplier":"1.50","is_default":false,"icon_class":"","free_tier_eligible":false,"dedicated_cpu":true}`
	monitoringJSON = `{"enabled":true,"cpu_percent":80,"ram_percent":null,"net_out_mbps":500}`
	privateNetJSON = `{"id":7,"slug":"192.0.2.0/24","address":"192.0.2.0/24","gateway":"192.0.2.1","provisioned":true,"servers":[],"billing":null}`
	grownVolume    = `{"id":9,"alias":"data","project":"demo","size":40,"product":"fast-storage","attached":true,"server":"web1","status":"active","billing":null}`
	trafficJSON    = `{"year":2026,"month":12,"as_of":"2026-12-24","status":"complete","bytes_in":1000000000000,"bytes_out":2500000000001,"bytes_total":3500000000001,"included_tb":2,"used_units":4,"used_tb":"3.500001","billable_bytes":3500000000001,"billable_units":4,"billable_tb":"3.500001","billable_from":null,"charged_tb":2,"charged_amount":"2.0000","price_per_tb":"1.0000","currency":"EUR","unit_bytes":1000000000000,"remaining_bytes":0,"last_sample_at":"2026-12-25","daily":[{"date":"2026-12-24","bytes_in":1000000000000,"bytes_out":2500000000001,"bytes_total":3500000000001,"status":"complete"}]}`
)

// command finds a compute subcommand by its path, so a missing one is a test
// failure and not a compile error.
func command(t *testing.T, path string) *cobra.Command {
	t.Helper()
	cmd, rest, err := Cmd.Find(strings.Fields(path))
	if err != nil || len(rest) > 0 || cmd.RunE == nil {
		t.Fatalf("compute %s does not exist", path)
	}
	return cmd
}

func TestReadCommands(t *testing.T) {
	// The persistent flag of floating-ip is merged by Execute, which RunE tests skip.
	command(t, "floating-ip get").Flags().AddFlag(floatingIPCmd.PersistentFlags().Lookup("ipv6"))

	for _, tc := range []struct {
		cmd      string
		args     []string
		flags    map[string]string
		path     string
		response string
		want     []string
	}{
		{"ipv4 get", []string{"8"}, nil, "/api/cloud/ipv4/8/", publicIPv4JSON, []string{"203.0.113.7", "203.0.113.1", "24", "web1.example.com", "42"}},
		{"ipv6 get", []string{"8"}, nil, "/api/cloud/ipv6/8/", publicIPv6JSON, []string{"2001:db8::7", "64", "<none>"}},
		{"floating-ip get", []string{"8"}, nil, "/api/cloud/floating-ipv4/8/", floatingJSON, []string{"203.0.113.9", "vip.example.com", "vip", "2"}},
		{"floating-ip get", []string{"8"}, map[string]string{"ipv6": "true"}, "/api/cloud/floating-ipv6/8/",
			strings.Replace(floatingJSON, "203.0.113.9", "2001:db8::9", 1), []string{"2001:db8::9", "vip"}},
		{"image get", []string{"4"}, nil, "/api/cloud/images/4/",
			`{"id":4,"slug":"debian-13","name":"Debian 13","family_name":"Debian","is_default":true,"default_username":"debian"}`, []string{"debian-13", "Debian 13", "Username:"}},
		{"package get", []string{"6"}, nil, "/api/cloud/server-packages/6/",
			`{"id":6,"slug":"small","name":"Small","cpus":2,"memory":4,"disk_size":50,"traffic":3,"available_generations":["general","compute-optimized"]}`, []string{"small", "3 TB", "general,compute-optimized"}},
		{"package by-generation", nil, nil, "/api/cloud/server-packages/by-generation/",
			`{"general":[{"id":6,"slug":"small","name":"Small","cpu":2,"ram":4,"disk_size":50,"traffic":3,"price":"12.50","price_per_hour":"0.0186"}]}`, []string{"general", "small", "12.50", "0.0186"}},
		{"volume products get", []string{"11"}, nil, "/api/cloud/storage-products/11/",
			`{"id":11,"slug":"fast-storage","name":"SSD","type":"storage","unit":"GB","price":"0.1000","min_size":10,"max_size":1000}`, []string{"fast-storage", "0.1000", "1000"}},
		{"generation list", nil, nil, "/api/cloud/generations/", "[" + generationJSON + "]", []string{"compute-optimized", "1.50"}},
		{"generation get", []string{"compute-optimized"}, nil, "/api/cloud/generations/compute-optimized/", generationJSON, []string{"compute-optimized", "1.50", "Fast"}},
		{"firewall rule get", []string{"9", "3"}, nil, "/api/cloud/firewall-rules-set/9/rules/3/", ruleJSON, []string{"DROP", "443", "192.0.2.0/24", "Position:"}},
		{"server monitoring get", []string{"42"}, nil, "/api/cloud/servers/42/monitoring/", monitoringJSON, []string{"true", "80", "500", "<none>"}},
		{"server monitoring events", []string{"42"}, nil, "/api/cloud/servers/42/monitoring/events/",
			`{"count":1,"next":null,"previous":null,"results":[{"id":1,"kind":"cpu","state":"firing","created":"2026-12-01T10:00:00Z","message":"CPU above 80%"}]}`, []string{"cpu", "firing", "CPU above 80%"}},
		{"server power-status", []string{"42"}, nil, "/api/cloud/servers/42/power-management/", `{"status":"unavailable","message":"Try again later."}`, []string{"unavailable", "Try again later."}},
		{"server traffic", []string{"42"}, nil, "/api/cloud/servers/42/traffic/", trafficJSON, []string{"2026-12", "3.500001", "2.0000 EUR", "2500000000001", "2026-12-24"}},
		{"volume list", nil, map[string]string{"server": "42"}, "/api/cloud/servers/42/volumes/", "[" + grownVolume + "]", []string{"fast-storage", "web1"}},
		{"volume list", nil, nil, "/api/cloud/volumes/", "[" + grownVolume + "]", []string{"fast-storage", "web1"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			cmd := command(t, tc.cmd)
			setFlags(t, cmd, tc.flags)

			st, out, err := runOp(t, cmd, tc.args, okOp(tc.response), "table", "", false)
			if err != nil {
				t.Fatalf("RunE: %v", err)
			}
			if st.method != http.MethodGet || st.path != tc.path {
				t.Errorf("request = %s %s, want GET %s", st.method, st.path, tc.path)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("output is missing %q:\n%s", want, out)
				}
			}
			if strings.Contains(out, "%!") || strings.Contains(out, "e+") {
				t.Errorf("badly formatted value:\n%s", out)
			}

			_, out, err = runOp(t, cmd, tc.args, okOp(tc.response), "json", "", false)
			if err != nil || !json.Valid([]byte(out)) {
				t.Errorf("json output = %q, err = %v", out, err)
			}

			for _, body := range []string{"null", ""} {
				if _, out, err = runOp(t, cmd, tc.args, okOp(body), "json", "", false); err == nil || out != "" {
					t.Errorf("body %q: output = %q, err = %v; want an error", body, out, err)
				}
			}

			refused := func(*opStub) (int, string) { return http.StatusNotFound, `{"detail":"No such thing."}` }
			if _, _, err = runOp(t, cmd, tc.args, refused, "table", "", false); err == nil || !strings.Contains(err.Error(), "No such thing.") {
				t.Errorf("error = %v, want the API's reason", err)
			}
		})
	}
}

func TestPackageByGenerationYAMLShowsSizes(t *testing.T) {
	_, out, err := runOp(t, command(t, "package by-generation"), nil,
		okOp(`{"general":[{"id":6,"slug":"small","name":"Small","cpu":2,"ram":null,"disk_size":50,"traffic":3,"price":"12.50","price_per_hour":"0.0186"}]}`), "yaml", "", false)
	if err != nil {
		t.Fatalf("RunE: %v", err)
	}
	for _, want := range []string{"cpu: 2\n", "ram: null\n", "disk_size: 50\n", "price: \"12.50\"\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("yaml output is missing %q:\n%s", want, out)
		}
	}
}

func TestPackageByGenerationKeepsPricesAsSent(t *testing.T) {
	_, out, err := runOp(t, command(t, "package by-generation"), nil,
		okOp(`{"general":[{"id":6,"slug":"small","name":"Small","cpu":2,"ram":4,"disk_size":50,"traffic":3,"price":"12.50","price_per_hour":"0.0186"}]}`), "json", "", false)
	if err != nil {
		t.Fatalf("RunE: %v", err)
	}
	var got map[string][]map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got["general"]) != 1 ||
		got["general"][0]["price"] != "12.50" || got["general"][0]["cpu"] != float64(2) {
		t.Errorf("json output = %q, err = %v", out, err)
	}
}

func TestWriteCommands(t *testing.T) {
	server := mustJSON(t, newTestServerDetail(nil))
	server = strings.Replace(server, "{", `{"project":"demo","ssh_pub_key":"ssh-ed25519 AAAA me@example.com",`, 1)
	key := map[string]string{"ssh-key": "\nssh-ed25519 AAAA me@example.com\r\n"}

	for _, tc := range []struct {
		name     string
		cmd      string
		args     []string
		flags    map[string]string
		request  string
		body     string
		response string
		// prompt is what the confirmation must mention; empty means none is asked.
		prompt string
		// unapplied answers 200 without the change; empty skips that check.
		unapplied string
	}{
		{"rename a rule set", "firewall rename", []string{"9", "web"}, nil,
			"PATCH /api/cloud/firewall-rules-set/9/", `{"name":"web"}`, ruleSetJSON, "",
			strings.Replace(ruleSetJSON, `"web"`, `"old"`, 1)},
		{"update a rule", "firewall rule update", []string{"9", "3"},
			map[string]string{"action": "DROP", "enabled": "false", "position": "5", "source": "192.0.2.0/24"},
			"PATCH /api/cloud/firewall-rules-set/9/rules/3/",
			`{"action":"DROP","enabled":false,"position":5,"source":"192.0.2.0/24"}`, ruleJSON, "every server",
			strings.Replace(ruleJSON, `"enabled":false`, `"enabled":true`, 1)},
		{"clear a rule's port", "firewall rule update", []string{"9", "3"}, map[string]string{"sport": ""},
			"PATCH /api/cloud/firewall-rules-set/9/rules/3/", `{"sport":""}`, ruleJSON, "every server",
			strings.Replace(ruleJSON, `"sport":""`, `"sport":"80"`, 1)},
		{"set a network gateway", "network update", []string{"7"}, map[string]string{"gateway": "192.0.2.1"},
			"PATCH /api/cloud/private-networks/7/", `{"gateway":"192.0.2.1"}`, privateNetJSON, "192.0.2.1",
			strings.Replace(privateNetJSON, "192.0.2.1", "192.0.2.2", 1)},
		{"clear a network gateway", "network update", []string{"7"}, map[string]string{"clear-gateway": "true"},
			"PATCH /api/cloud/private-networks/7/", `{"gateway":null}`,
			strings.Replace(privateNetJSON, `"192.0.2.1"`, "null", 1), "Remove the gateway", privateNetJSON},
		{"set monitoring", "server monitoring set", []string{"42"},
			map[string]string{"enabled": "true", "cpu-percent": "80", "clear-ram-percent": "true"},
			"PUT /api/cloud/servers/42/monitoring/", `{"cpu_percent":80,"enabled":true,"ram_percent":null}`, monitoringJSON, "",
			strings.Replace(monitoringJSON, `"ram_percent":null`, `"ram_percent":90`, 1)},
		{"turn monitoring off", "server monitoring set", []string{"42"}, map[string]string{"enabled": "false"},
			"PUT /api/cloud/servers/42/monitoring/", `{"enabled":false}`,
			`{"enabled":false,"cpu_percent":null,"ram_percent":null,"net_out_mbps":null}`, "thresholds", monitoringJSON},
		{"grow a volume", "volume update", []string{"9"}, map[string]string{"size": "40", "alias": " data "},
			"PATCH /api/cloud/volumes/9/", `{"alias":" data ","size":40}`, grownVolume, "billed",
			strings.Replace(grownVolume, "40", "20", 1)},
		{"rename a volume", "volume update", []string{"9"}, map[string]string{"alias": "data", "project": "demo"},
			"PATCH /api/cloud/volumes/9/", `{"alias":"data","project":"demo"}`, grownVolume, "",
			strings.Replace(grownVolume, "demo", "old", 1)},
		{"set a server project", "server update", []string{"42"}, map[string]string{"project": "demo"},
			"PATCH /api/cloud/servers/42/", `{"project":"demo"}`, server, "", strings.Replace(server, "demo", "old", 1)},
		{"set a server key", "server update", []string{"42"}, key,
			"PATCH /api/cloud/servers/42/", `{"ssh_pub_key":"ssh-ed25519 AAAA me@example.com"}`, server, "restarts",
			strings.Replace(server, "AAAA", "BBBB", 1)},
		{"clear a server key", "server update", []string{"42"}, map[string]string{"ssh-key": ""},
			"PATCH /api/cloud/servers/42/", `{"ssh_pub_key":""}`,
			strings.Replace(server, "ssh-ed25519 AAAA me@example.com", "", 1), "", server},
		{"snapshot with memory", "server snapshot create", []string{"42"},
			map[string]string{"name": "before", "description": "before the upgrade", "include-memory": "true"},
			"POST /api/cloud/servers/42/snapshots/", `{"description":"before the upgrade","include_memory":true,"name":"before"}`,
			`{"queued":true}`, "", `{"queued":false}`},
		{"create a disabled rule", "firewall rule create", []string{"9"},
			map[string]string{"direction": "in", "action": "DROP", "enabled": "false", "position": "0"},
			"POST /api/cloud/firewall-rules-set/9/rules/", `{"action":"DROP","direction":"in","enabled":false,"position":0}`, ruleJSON, "", ""},
		{"gateway route redirect", "gateway route update", []string{"5", "7", "8"}, map[string]string{"redirect-https": "false"},
			"PATCH /api/cloud/gateways/5/listeners/7/routes/8/", `{"redirect_https":false}`,
			`{"id":8,"hostnames":[],"path_prefix":"/","pool":2,"redirect_https":false,"enabled":true,"changed_revision":7,"pending":false}`, "",
			`{"id":8,"hostnames":[],"path_prefix":"/","pool":2,"redirect_https":true,"enabled":true,"changed_revision":7,"pending":false}`},
		{"forward keeps the client address", "gateway port-forward update", []string{"5", "4"}, map[string]string{"preserve-client-ip": "true"},
			"PATCH /api/cloud/gateways/5/port-forwards/4/", `{"preserve_client_ip":true}`,
			`{"id":4,"protocol":"tcp","public_ports":{"start":80,"end":80},"allowed_sources":[],"target":{"network":3,"address":"192.0.2.5","port_start":80},"preserve_client_ip":true,"enabled":true,"comment":"","changed_revision":7,"pending":false}`, "",
			`{"id":4,"protocol":"tcp","public_ports":{"start":80,"end":80},"allowed_sources":[],"target":{"network":3,"address":"192.0.2.5","port_start":80},"preserve_client_ip":false,"enabled":true,"comment":"","changed_revision":7,"pending":false}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := command(t, tc.cmd)
			setFlags(t, cmd, tc.flags)

			st, out, err := runOp(t, cmd, tc.args, okOp(tc.response), "table", "y\n", false)
			if err != nil {
				t.Fatalf("RunE: %v", err)
			}
			if got := st.method + " " + st.path; got != tc.request {
				t.Errorf("request = %s, want %s", got, tc.request)
			}
			if got := bodyJSON(t, st); got != tc.body {
				t.Errorf("body = %s, want %s", got, tc.body)
			}
			if out == "" {
				t.Error("nothing was reported")
			}
			if prompt := stderrOf(cmd); !strings.Contains(prompt, tc.prompt) || (tc.prompt == "") != (prompt == "") {
				t.Errorf("prompt = %q, want it to mention %q", prompt, tc.prompt)
			}

			if tc.prompt != "" {
				if st, out, err = runOp(t, cmd, tc.args, okOp(tc.response), "table", "n\n", false); err != nil || st.calls != 0 || out != "" {
					t.Errorf("declined: calls = %d, output = %q, err = %v", st.calls, out, err)
				}
			}
			if _, out, err = runOp(t, cmd, tc.args, okOp("null"), "table", "", true); err == nil || out != "" {
				t.Errorf("null response: output = %q, err = %v; want an error", out, err)
			}
			if tc.unapplied != "" {
				if _, out, err = runOp(t, cmd, tc.args, okOp(tc.unapplied), "table", "", true); err == nil || out != "" {
					t.Errorf("unapplied change: output = %q, err = %v; want an error", out, err)
				}
			}
		})
	}
}

func TestCommandsRejectBadInputBeforeTheAPI(t *testing.T) {
	for _, tc := range []struct {
		name  string
		cmd   string
		args  []string
		flags map[string]string
		stdin string
		force bool
		want  string
	}{
		{"empty rule update", "firewall rule update", []string{"9", "3"}, nil, "", true, "nothing to update"},
		{"unknown rule action", "firewall rule update", []string{"9", "3"}, map[string]string{"action": "ALLOW"}, "", true, "--action"},
		{"rule ID", "firewall rule get", []string{"9", "x"}, nil, "", true, "invalid ID"},
		{"empty volume update", "volume update", []string{"9"}, nil, "", true, "nothing to update"},
		{"empty server update", "server update", []string{"42"}, nil, "", true, "nothing to update"},
		{"empty network update", "network update", []string{"7"}, nil, "", true, "--gateway"},
		{"empty gateway", "network update", []string{"7"}, map[string]string{"gateway": ""}, "", true, "--gateway"},
		{"gateway set and cleared", "network update", []string{"7"}, map[string]string{"gateway": "192.0.2.1", "clear-gateway": "true"}, "", true, "--clear-gateway"},
		{"monitoring without a state", "server monitoring set", []string{"42"}, map[string]string{"cpu-percent": "80"}, "", true, "--enabled"},
		{"threshold set and cleared", "server monitoring set", []string{"42"},
			map[string]string{"enabled": "true", "cpu-percent": "80", "clear-cpu-percent": "true"}, "", true, "--clear-cpu-percent"},
		{"empty password", "server set-password", []string{"42"}, nil, "\n", true, "empty"},
		{"password with outer spaces", "server set-password", []string{"42"}, nil, "example-pass \n", true, "space"},
		{"piped password without --force", "server set-password", []string{"42"}, nil, "example-pass\n", false, "--force"},
		{"two ways to give a key", "server create", nil, map[string]string{"ssh-key": "ssh-ed25519 AAAA", "ssh-key-id": "3"}, "", true, "--ssh-key-id"},
		{"volume size without a product", "server create", nil, map[string]string{"extra-volume-size": "20"}, "", true, "--extra-volume-product"},
		{"unknown policy", "server create", nil, map[string]string{"policy-in": "ALLOW"}, "", true, "--policy-in"},
		{"stdin holds the script", "server create", nil, map[string]string{"enable-ha": "true", "user-data-file": "-"}, "#!/bin/sh\n", false, "--force"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := command(t, tc.cmd)
			setFlags(t, cmd, tc.flags)
			st, out, err := runOp(t, cmd, tc.args, okOp("null"), "table", tc.stdin, tc.force)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want it to mention %q", err, tc.want)
			}
			if st.calls != 0 || out != "" {
				t.Errorf("calls = %d, output = %q; want no request", st.calls, out)
			}
		})
	}
}

func TestServerSetPassword(t *testing.T) {
	const password = "example-pass"
	cmd := command(t, "server set-password")
	server := mustJSON(t, newTestServerDetail(nil))

	st, out, err := runOp(t, cmd, []string{"42"}, okOp(server), "table", password+"\r\n", true)
	if err != nil {
		t.Fatalf("RunE: %v", err)
	}
	if st.method != http.MethodPatch || st.path != "/api/cloud/servers/42/" {
		t.Errorf("request = %s %s", st.method, st.path)
	}
	if got, want := bodyJSON(t, st), `{"password":"example-pass"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
	if !strings.Contains(out, "42") || strings.Contains(out+stderrOf(cmd), password) {
		t.Errorf("output = %q, stderr = %q; want the server and never the password", out, stderrOf(cmd))
	}

	if _, _, err = runOp(t, cmd, []string{"42"}, okOp("null"), "table", password, true); err == nil {
		t.Error("a null API response must return an error")
	}
	if cmd.Flags().Lookup("password") != nil {
		t.Error("a password on the command line is visible to every user of the machine")
	}
}

// A pipe is an *os.File too, but not a terminal: it must not be prompted.
func TestServerSetPasswordReadsAPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if _, err := w.WriteString("example-pass\n"); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()

	cmd := command(t, "server set-password")
	parentOpCommand(t, cmd, "table", true)
	cmd.SetIn(r)
	got, err := readNewPassword(cmd)
	if err != nil || got != "example-pass" {
		t.Errorf("password read = %v, err = %v", got == "example-pass", err)
	}
}

func TestServerCreateOptions(t *testing.T) {
	cmd := command(t, "server create")
	setFlags(t, cmd, map[string]string{"image": "debian", "package": "small"})
	st, _, err := runOp(t, cmd, nil, created(`{"id":42}`), "table", "", false)
	if err != nil {
		t.Fatalf("RunE: %v", err)
	}
	// What a create without the new options has always sent.
	if got, want := bodyJSON(t, st), `{"enable_ha":false,"extra_volume_size":0,"fw_policy_in":"ACCEPT",`+
		`"fw_policy_out":"ACCEPT","image":"debian","package":"small"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}

	setFlags(t, cmd, map[string]string{
		"ssh-key": "ssh-ed25519 AAAA", "firewall": "web",
		"policy-in": "DROP", "policy-out": "ACCEPT",
	})

	st, _, err = runOp(t, cmd, nil, created(`{"id":42}`), "table", "", false)
	if err != nil {
		t.Fatalf("RunE: %v", err)
	}
	if got, want := bodyJSON(t, st), `{"enable_ha":false,"extra_volume_size":0,"fw_policy_in":"DROP","fw_policy_out":"ACCEPT","fw_rules_set":"web",`+
		`"image":"debian","package":"small","ssh_pub_key":"ssh-ed25519 AAAA"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
	if prompt := stderrOf(cmd); prompt != "" {
		t.Errorf("a create without paid extras asked %q", prompt)
	}

	setFlags(t, cmd, map[string]string{"enable-ha": "true", "extra-volume-product": "fast-storage", "extra-volume-size": "20"})
	st, out, err := runOp(t, cmd, nil, created(`{"id":42}`), "table", "n\n", false)
	if err != nil || st.calls != 0 || out != "" {
		t.Errorf("declined: calls = %d, output = %q, err = %v", st.calls, out, err)
	}
	for _, want := range []string{"high availability", "fast-storage", "billed"} {
		if !strings.Contains(stderrOf(cmd), want) {
			t.Errorf("prompt %q does not mention %q", stderrOf(cmd), want)
		}
	}
	st, _, err = runOp(t, cmd, nil, created(`{"id":42}`), "table", "y\n", false)
	if err != nil {
		t.Fatalf("RunE: %v", err)
	}
	if st.body["enable_ha"] != true || st.body["extra_volume_product"] != "fast-storage" || st.body["extra_volume_size"] != float64(20) {
		t.Errorf("body = %v", st.body)
	}
}
