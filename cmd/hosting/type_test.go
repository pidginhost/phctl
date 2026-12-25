package hosting

import (
	"strings"
	"testing"
)

func TestServiceListType(t *testing.T) {
	reply := answer(200, `{"count":1,"next":null,"results":[{"id":7,"hostname":"docs","status":"active","type":"static","panel":"phpanel","package_name":null}]}`)
	for _, tc := range []struct {
		args  []string
		query string
	}{
		{[]string{"service", "list"}, "page=1"},
		{[]string{"service", "list", "--type", "all"}, "page=1&type=all"},
	} {
		calls, out, err := execute(t, false, "", reply, append(tc.args, "-o", "json")...)
		if err != nil || len(calls) != 1 || calls[0].query != tc.query || !strings.Contains(out, `"type": "static"`) {
			t.Errorf("%v: calls = %v, err = %v, out = %s", tc.args, calls, err, out)
		}
	}
	if calls, _, err := execute(t, false, "", reply, "service", "list", "--type", "vps"); err == nil || len(calls) != 0 {
		t.Errorf("unknown type: calls = %v, err = %v", calls, err)
	}
}

func TestServiceIDMustBeNumeric(t *testing.T) {
	for _, args := range [][]string{{"service", "usage", "7x"}, {"service", "upgrade-options", "7x"}, {"change-password", "7x", "--password", "example-password"}} {
		if calls, _, err := execute(t, false, "", answer(200, "{}"), args...); err == nil || len(calls) != 0 {
			t.Errorf("%v: calls = %v, err = %v", args, calls, err)
		}
	}
}
