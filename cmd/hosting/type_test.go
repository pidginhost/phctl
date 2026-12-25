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
	for _, args := range [][]string{
		{"service", "get", "7x"},
		{"service", "usage", "7x"},
		{"service", "upgrade-options", "7x"},
		{"change-password", "7x", "--password", "example-password"},
	} {
		if calls, _, err := execute(t, false, "", answer(200, "{}"), args...); err == nil || len(calls) != 0 {
			t.Errorf("%v: calls = %v, err = %v", args, calls, err)
		}
	}
}

func TestServiceListWeb(t *testing.T) {
	reply := answer(200, `{"results":[{"id":6,"type":"web","panel":"cpanel","hostname":"example.com","status":"active"}]}`)
	calls, out, err := execute(t, false, "", reply, "service", "list", "--type", "web")
	if err != nil || len(calls) != 1 || calls[0].query != "page=1&type=web" ||
		strings.Join(strings.Fields(out), " ") != "ID HOSTNAME PACKAGE STATUS USERNAME 6 example.com active" {
		t.Errorf("web: calls = %v, err = %v, out = %s", calls, err, out)
	}
}

func TestServiceListRejectsIncompleteRows(t *testing.T) {
	for _, reply := range []string{`{"results":[null]}`, `{"results":[{"id":7}]}`} {
		_, out, err := execute(t, false, "", answer(200, reply), "service", "list", "--type", "all")
		if err == nil || out != "" {
			t.Errorf("incomplete service %s: %q, %v", reply, out, err)
		}
	}
}

const staticService = `{"id":7,"hostname":"docs","status":"active","type":"static","panel":"phpanel","price":"12.50",` +
	`"operations":["usage","sites"],"hosting":{"state":"suspended","reason":"bandwidth","checked_at":null}}`

func TestStaticServiceAvailability(t *testing.T) {
	for _, tc := range []struct {
		args  []string
		reply string
	}{
		{[]string{"service", "list", "--type", "all"}, `{"results":[{"id":6,"type":"web","panel":"cpanel"},` + staticService + `]}`},
		{[]string{"service", "get", "7"}, staticService},
	} {
		_, out, err := execute(t, false, "", answer(200, tc.reply), tc.args...)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"static", "phpanel", "active", "suspended", "bandwidth"} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: missing %q in %s", tc.args, want, out)
			}
		}
		_, out, err = execute(t, false, "", answer(200, tc.reply), append(tc.args, "-o", "json")...)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`"state": "suspended"`, `"reason": "bandwidth"`, `"checked_at": null`, `"sites"`, `"price": 12.50`} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: missing %q in %s", tc.args, want, out)
			}
		}
	}
}

func TestServiceListPages(t *testing.T) {
	for _, last := range []string{`{"results":[]}`, `null`, `{}`, `{"results":null}`, `{"results":[{"id":8,"type":"web"}]}`} {
		calls, out, err := execute(t, false, "", func(c call) (int, string) {
			if c.query == "page=1&type=static" {
				return 200, `{"results":[` + staticService + `],"next":"page2"}`
			}
			return 200, last
		}, "service", "list", "--type", "static", "-o", "json")
		if len(calls) != 2 || calls[1].query != "page=2&type=static" {
			t.Fatalf("calls = %v", calls)
		}
		if last == `{"results":[]}` {
			if err != nil || !strings.Contains(out, `"hostname": "docs"`) {
				t.Errorf("valid page: %q, %v", out, err)
			}
		} else if err == nil || out != "" {
			t.Errorf("invalid page %s: %q, %v", last, out, err)
		}
	}
}

func TestServiceEmptyResults(t *testing.T) {
	_, out, err := execute(t, false, "", answer(200, `{"results":[]}`), "service", "list", "--type", "static", "-o", "json")
	if err != nil || strings.TrimSpace(out) != "[]" {
		t.Errorf("empty list: %q, %v", out, err)
	}
	for _, reply := range []string{"null", "{}", `{"id":8}`} {
		_, out, err := execute(t, false, "", answer(200, reply), "service", "get", "7", "-o", "json")
		if err == nil || out != "" {
			t.Errorf("invalid service %s: %q, %v", reply, out, err)
		}
	}
}
