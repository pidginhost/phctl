package compute

import (
	"strings"
	"testing"
)

func TestVolumeGrowthChecksVolumeID(t *testing.T) {
	cmd := command(t, "volume update")
	setFlags(t, cmd, map[string]string{"size": "40"})
	_, out, err := runOp(t, cmd, []string{"9"}, okOp(strings.Replace(grownVolume, `"id":9`, `"id":10`, 1)), "table", "", true)
	if err == nil || out != "" {
		t.Fatalf("out = %q, err = %v", out, err)
	}
}

func TestPasswordChangeWithholdsMalformedSuccess(t *testing.T) {
	cmd := command(t, "server set-password")
	_, out, err := runOp(t, cmd, []string{"42"}, okOp(`{"password":"example-marker"}`), "table", "example-marker\n", true)
	if err == nil || out != "" || strings.Contains(err.Error(), "example-marker") {
		t.Fatal("expected a redacted error")
	}
}

func TestByGenerationRejectsInvalidPackages(t *testing.T) {
	cmd := command(t, "package by-generation")
	for _, body := range []string{`{"general":null}`, `{"general":[null]}`, `{"general":[{}]}`, `{}{}`} {
		_, out, err := runOp(t, cmd, nil, okOp(body), "json", "", true)
		if err == nil || out != "" {
			t.Errorf("%s: out = %q, err = %v", body, out, err)
		}
	}
}

func TestDailyTrafficPreservesExactBytes(t *testing.T) {
	cmd := command(t, "server traffic")
	const n = "9007199254740993"
	body := strings.ReplaceAll(trafficJSON, "2500000000001", n)
	for _, format := range []string{"json", "table"} {
		_, out, err := runOp(t, cmd, []string{"42"}, okOp(body), format, "", true)
		if err != nil || strings.Count(out, n) != 2 {
			t.Errorf("%s lost a byte count: %s (%v)", format, out, err)
		}
	}
}
