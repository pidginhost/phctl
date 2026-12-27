package static

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

const controlRevisions = "/api/hosting/hosting/7/revisions/"

func revisionsJSON(available, enabled, pending bool, versions, bytes string) string {
	keep := 0
	if enabled {
		keep = 5
	}
	return fmt.Sprintf(`{"available":%t,"enabled":%t,"keep":%d,"pending":%t,"versions":%s,"bytes":%s}`,
		available, enabled, keep, pending, versions, bytes)
}

type answer struct {
	code int
	body string
}

// script answers requests in order and records them as "METHOD path body".
func script(t *testing.T, sent *[]string, answers ...answer) *httptest.Server {
	t.Helper()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		n := len(*sent)
		*sent = append(*sent, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
		if n >= len(answers) {
			t.Errorf("unexpected request %s", (*sent)[n])
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(answers[n].code)
		_, _ = io.WriteString(w, answers[n].body)
	}))
	t.Cleanup(s.Close)
	return s
}

// ask runs a command without --force, typing input one byte at a time so that
// one prompt does not swallow the answer to the next.
func ask(t *testing.T, s *httptest.Server, in io.Reader, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_URL", s.URL)
	t.Setenv("PIDGINHOST_API_TOKEN", "account-private")
	t.Setenv("SITE_TOKEN", "site-private")
	cmd := newCommand(s.Client(), time.Millisecond)
	cmd.PersistentFlags().StringP("output", "o", "table", "")
	cmd.PersistentFlags().BoolP("force", "f", false, "")
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	var out, diagnostics bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&diagnostics)
	cmd.SetIn(in)
	cmd.SetArgs(args)
	err = cmd.Execute()
	return out.String(), diagnostics.String(), err
}

func typed(s string) io.Reader { return iotest.OneByteReader(strings.NewReader(s)) }

func wantRequests(t *testing.T, sent []string, want ...string) {
	t.Helper()
	if strings.Join(sent, "\n") != strings.Join(want, "\n") {
		t.Errorf("sent:\n%s\nwant:\n%s", strings.Join(sent, "\n"), strings.Join(want, "\n"))
	}
}

const (
	getRevisions = "GET " + controlRevisions
	putOn        = "PUT " + controlRevisions + ` {"enabled":true}`
	putOff       = "PUT " + controlRevisions + ` {"delete_versions":true,"enabled":false}`
)

func TestRevisionsShow(t *testing.T) {
	for _, tc := range []struct {
		name, response string
		want, absent   []string
	}{
		{"on", revisionsJSON(true, true, false, "12", "1572864"), []string{"on, up to 5 per site", "12", "1.5 MiB"}, []string{"confirm"}},
		{"off pending", revisionsJSON(true, false, true, "3", "900"), []string{"off", "900 B", "not confirmed"}, nil},
		{"node silent", revisionsJSON(true, true, false, "null", "null"), []string{"unknown"}, []string{"0 B"}},
		{"unavailable", revisionsJSON(false, false, false, "null", "null"), []string{"not available"}, []string{"Space"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent []string
			s := script(t, &sent, answer{200, tc.response})
			out, err := run(t, s, "revisions", "--service", "7", "-o", "table")
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("missing %q in:\n%s", want, out)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(out, absent) {
					t.Errorf("unwanted %q in:\n%s", absent, out)
				}
			}
			wantRequests(t, sent, getRevisions)
		})
	}
}

func TestRevisionsDocument(t *testing.T) {
	body := revisionsJSON(true, true, false, "null", "1048576")
	var sent []string
	s := script(t, &sent, answer{200, body}, answer{200, body})
	out, err := run(t, s, "revisions", "--service", "7")
	var got, want map[string]any
	if err != nil || json.Unmarshal([]byte(out), &got) != nil || json.Unmarshal([]byte(body), &want) != nil || fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("json: %v %s", err, out)
	}
	out, err = run(t, s, "revisions", "--service", "7", "-o", "yaml")
	if err != nil || !strings.Contains(out, "versions: null") || !strings.Contains(out, "bytes: 1048576") {
		t.Fatalf("yaml: %v %s", err, out)
	}
}

// With one subscription, --service is not needed.
func TestRevisionsSelectsTheOnlyService(t *testing.T) {
	var sent []string
	s := script(t, &sent,
		answer{200, `{"next":null,"results":[{"type":"static","id":7,"status":"active"}]}`},
		answer{200, revisionsJSON(true, false, false, "0", "0")})
	if _, err := run(t, s, "revisions"); err != nil {
		t.Fatal(err)
	}
	wantRequests(t, sent, "GET /api/hosting/hosting/", getRevisions)
}

func TestRevisionsIsForTheWholeService(t *testing.T) {
	var sent []string
	s := script(t, &sent)
	for _, args := range [][]string{{"revisions"}, {"revisions", "on"}, {"revisions", "off"}} {
		_, err := run(t, s, append(args, "--service", "7", "--site", "demo.example")...)
		if err == nil || !strings.Contains(err.Error(), "--site") || !strings.Contains(err.Error(), "whole service") {
			t.Errorf("%v with --site: %v", args, err)
		}
		_, err = run(t, s, append(args, "--deploy-url", s.URL+panelSite+"/deploys")...)
		if err == nil || !strings.Contains(err.Error(), "phctl static "+strings.Join(args, " ")+" needs a signed-in") {
			t.Errorf("%v with a site token: %v", args, err)
		}
	}
	if _, err := run(t, s, "revisions", "maybe", "--service", "7"); err == nil {
		t.Error("accepted an unknown argument")
	}
	wantRequests(t, sent)
}

func TestRevisionsOn(t *testing.T) {
	var sent []string
	s := script(t, &sent, answer{200, revisionsJSON(true, true, false, "0", "0")})
	out, err := run(t, s, "revisions", "on", "--service", "7", "-o", "table")
	if err != nil || !strings.Contains(out, "Earlier versions are on") || strings.Contains(out, "confirmed") {
		t.Fatalf("%v %q", err, out)
	}
	wantRequests(t, sent, putOn)

	sent = nil
	s = script(t, &sent, answer{200, revisionsJSON(true, true, true, "0", "0")})
	out, err = run(t, s, "revisions", "on", "--service", "7", "-o", "table")
	if err != nil || !strings.Contains(out, "not confirmed") {
		t.Fatalf("%v %q", err, out)
	}
}

func TestRevisionsNotAccepted(t *testing.T) {
	const noPending = `{"available":true,"enabled":true,"keep":5,"versions":0,"bytes":0}`
	const missing = "earlier versions are not available for this service: the server does not offer them"
	const unsupported = "earlier versions are not available for this service yet: its hosting server does not support them"
	for _, tc := range []struct {
		name    string
		args    []string
		answers []answer
		want    string
	}{
		{"old server", []string{"revisions"}, []answer{{404, `{"code":"not_found","message":"private"}`}}, missing},
		{"old server, plain 404", []string{"revisions", "off"}, []answer{{404, "private"}}, missing},
		{"old server, on", []string{"revisions", "on"}, []answer{{404, "{}"}}, missing},
		{"no support, on", []string{"revisions", "on"}, []answer{{409, `{"code":"node_unsupported","message":"private"}`}}, unsupported},
		{"no support, off", []string{"revisions", "off"}, []answer{{200, revisionsJSON(false, false, false, "null", "null")}}, unsupported},
		{"support lost", []string{"revisions", "off"}, []answer{{200, revisionsJSON(true, true, false, "1", "1")}, {409, `{"code":"node_unsupported"}`}}, unsupported},
		{"other refusal", []string{"revisions", "on"}, []answer{{403, `{"code":"account_suspended"}`}}, "HTTP 403 (account_suspended)"},
		{"not applied, on", []string{"revisions", "on"}, []answer{{200, revisionsJSON(true, false, false, "0", "0")}}, "not applied"},
		{"not applied, off", []string{"revisions", "off"}, []answer{{200, revisionsJSON(true, true, false, "1", "1")}, {200, revisionsJSON(true, true, false, "1", "1")}}, "not applied"},
		{"unavailable after on", []string{"revisions", "on"}, []answer{{200, revisionsJSON(false, false, false, "null", "null")}}, unsupported},
		{"unavailable after off", []string{"revisions", "off"}, []answer{{200, revisionsJSON(true, true, false, "1", "1")}, {200, revisionsJSON(false, false, false, "null", "null")}}, unsupported},
		{"no pending, show", []string{"revisions"}, []answer{{200, noPending}}, "invalid"},
		{"no pending, on", []string{"revisions", "on"}, []answer{{200, noPending}}, "invalid"},
		{"empty object", []string{"revisions"}, []answer{{200, "{}"}}, "invalid"},
		{"null", []string{"revisions", "off"}, []answer{{200, "null"}}, "malformed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent []string
			s := script(t, &sent, tc.answers...)
			out, err := run(t, s, append(tc.args, "--service", "7")...)
			if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" {
				t.Errorf("out %q, err %v, want %q", out, err, tc.want)
			}
			if len(sent) != len(tc.answers) {
				t.Errorf("sent %v", sent)
			}
		})
	}
}

func TestRevisionsOff(t *testing.T) {
	before := revisionsJSON(true, true, false, "12", "1572864")
	after := revisionsJSON(true, false, false, "0", "0")
	for _, tc := range []struct {
		name, input, state string
		asked              []string
		off                bool
	}{
		{"yes", "y\n", before, []string{"This deletes 12 earlier versions (1.5 MiB) from all its sites, and any added before you confirm.", "service 7"}, true},
		{"no", "n\n", before, []string{"12 earlier versions"}, false},
		{"nobody answers", "", before, []string{"[y/N]"}, false},
		{"one", "n\n", revisionsJSON(true, true, false, "1", "5"), []string{"1 earlier version (5 B)"}, false},
		{"none", "y\n", revisionsJSON(true, true, false, "0", "0"), []string{"service 7? There are none right now. Any that exist when you confirm are deleted. [y/N]"}, true},
		{"none, space unknown", "n\n", revisionsJSON(true, true, false, "0", "null"), []string{"There are none right now."}, false},
		{"unknown", "n\n", revisionsJSON(true, true, false, "null", "null"), []string{"all earlier versions", "cannot be read"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent []string
			s := script(t, &sent, answer{200, tc.state}, answer{200, after})
			out, diagnostics, err := ask(t, s, typed(tc.input), "revisions", "off", "--service", "7")
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.asked {
				if !strings.Contains(diagnostics, want) {
					t.Errorf("prompt %q lacks %q", diagnostics, want)
				}
			}
			if tc.off {
				wantRequests(t, sent, getRevisions, putOff)
				if !strings.Contains(out, "Earlier versions are off") {
					t.Errorf("out %q", out)
				}
			} else {
				wantRequests(t, sent, getRevisions)
				if out != "" {
					t.Errorf("out %q", out)
				}
			}
		})
	}
}

// A new or moved subscription is also off and not confirmed, with nothing kept.
func TestRevisionsOffNotConfirmed(t *testing.T) {
	const waiting = "The hosting server has not confirmed this yet."
	for _, tc := range []struct{ name, versions, bytes, want string }{
		{"some", "12", "1572864", waiting + " Kept versions are removed once it does.\n"},
		{"unknown", "null", "null", waiting + " Any kept versions are removed once it does.\n"},
		{"none", "0", "0", waiting + "\n"},
	} {
		after := answer{200, revisionsJSON(true, false, true, tc.versions, tc.bytes)}
		for first, answers := range map[string][]answer{
			"Earlier versions are off for service 7.\n":         {{200, revisionsJSON(true, true, false, "12", "1572864")}, after},
			"Earlier versions are already off for service 7.\n": {after},
		} {
			t.Run(tc.name+", "+first, func(t *testing.T) {
				var sent []string
				s := script(t, &sent, answers...)
				out, err := run(t, s, "revisions", "off", "--service", "7", "-o", "table")
				if err != nil || out != first+tc.want {
					t.Errorf("out %q, err %v, want %q", out, err, first+tc.want)
				}
			})
		}
	}
}

func TestRevisionsOffForced(t *testing.T) {
	var sent []string
	s := script(t, &sent,
		answer{200, revisionsJSON(true, true, false, "12", "1572864")},
		answer{200, revisionsJSON(true, false, true, "12", "1572864")})
	out, err := run(t, s, "revisions", "off", "--service", "7", "-o", "table")
	if err != nil || strings.Contains(out, "[y/N]") || !strings.Contains(out, "not confirmed") {
		t.Fatalf("%v %q", err, out)
	}
	wantRequests(t, sent, getRevisions, putOff)
}

// Nothing to delete, so nothing is asked or sent.
func TestRevisionsAlreadyOff(t *testing.T) {
	var sent []string
	s := script(t, &sent, answer{200, revisionsJSON(true, false, true, "2", "5")})
	out, diagnostics, err := ask(t, s, typed(""), "revisions", "off", "--service", "7")
	if err != nil || diagnostics != "" || !strings.Contains(out, "already off") || !strings.Contains(out, "not confirmed") {
		t.Fatalf("%v %q %q", err, out, diagnostics)
	}
	wantRequests(t, sent, getRevisions)
}

func TestReleaseSpace(t *testing.T) {
	other, old := "1"+id[1:], "2"+id[1:]
	rows := fmt.Sprintf(`[{"id":"%s","live":true},{"id":"%s","live":false,"stored_bytes":2048,"incomplete":false},{"id":"%s","live":false,"stored_bytes":7,"incomplete":true}]`, id, other, old)
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprint(direct), func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if direct {
					fmt.Fprintf(w, `{"data":%s}`, rows)
					return
				}
				fmt.Fprintf(w, `{"results":%s}`, rows)
			}))
			defer s.Close()
			flags := []string{"--service", "7", "--site", "demo.example"}
			if direct {
				flags = []string{"--deploy-url", s.URL + panelSite + "/deploys"}
			}
			out, err := run(t, s, append([]string{"releases", "-o", "table"}, flags...)...)
			lines := strings.Split(strings.TrimSpace(out), "\n")
			if err != nil || len(lines) != 4 {
				t.Fatalf("%v %q", err, out)
			}
			for i, want := range [][]string{{"SPACE", "NOTE"}, {" - "}, {"2.0 KiB"}, {"7 B (incomplete)"}} {
				for _, w := range want {
					if !strings.Contains(lines[i], w) {
						t.Errorf("line %q lacks %q", lines[i], w)
					}
				}
			}
			if strings.Count(out, "incomplete") != 1 {
				t.Errorf("marks: %s", out)
			}
			out, err = run(t, s, append([]string{"releases"}, flags...)...)
			if err != nil || !strings.Contains(out, `"stored_bytes": 2048`) || !strings.Contains(out, `"incomplete": true`) || !strings.Contains(out, `"incomplete": false`) {
				t.Errorf("json: %v %s", err, out)
			}
			out, err = run(t, s, append([]string{"releases", "-o", "yaml"}, flags...)...)
			if err != nil || !strings.Contains(out, "stored_bytes: 2048") || !strings.Contains(out, "incomplete: true") {
				t.Errorf("yaml: %v %s", err, out)
			}
		})
	}
}

// A path as a customer can write it: terminal controls, a newline, a bidi
// override, markup and a byte that is not UTF-8.
const hostilePath = "a\\u001b[2J\\nb\\u202e<b>\xff.html"

// The two servers refuse an incomplete version in their own formats.
var refusals = []struct {
	name, body string
	status     int
	direct     bool
}{
	{"client area", `{"code":"revision_incomplete","message":"private","extra":{"count":%d,"paths":[%s]}}`, 409, false},
	{"panel", `{"error":"revision_incomplete","data":{"message":"private","count":%d,"paths":[%s]}}`, 422, true},
	{"panel, top level", `{"error":"revision_incomplete","message":"private","count":%d,"paths":[%s]}`, 422, true},
}

// activation serves one refusal and then accepts.
func activation(t *testing.T, sent *[]string, direct bool, refusal answer) (*httptest.Server, []string, string) {
	t.Helper()
	ok := []answer{refusal, {204, ""}, {200, fmt.Sprintf(`{"results":[{"id":"%s","live":true}]}`, id)}}
	flags := []string{"--service", "7", "--site", "demo.example"}
	post := "POST " + controlSite + "/releases/" + id + "/activate/"
	if direct {
		ok = []answer{refusal, {200, fmt.Sprintf(`{"data":{"id":"%s","live":true}}`, id)}}
		post = "POST " + panelSite + "/releases/" + id + "/activate"
	}
	s := script(t, sent, ok...)
	if direct {
		flags = []string{"--deploy-url", s.URL + panelSite + "/deploys"}
	}
	return s, append([]string{"activate", id}, flags...), post
}

func TestActivateIncomplete(t *testing.T) {
	for _, r := range refusals {
		refusal := answer{r.status, fmt.Sprintf(r.body, 23, `"`+hostilePath+`","c.html"`)}
		for _, tc := range []struct {
			name, input string
			flags       []string
			accepted    bool
			prompts     int
			failure     string
		}{
			{"yes", "y\ny\n", nil, true, 2, ""},
			{"no", "y\nn\n", nil, false, 2, ""},
			{"force", "", []string{"--force"}, false, 0, "--accept-incomplete"},
			{"flag", "y\n", []string{"--accept-incomplete"}, true, 1, ""},
			{"flag and force", "", []string{"--force", "--accept-incomplete"}, true, 0, ""},
		} {
			t.Run(r.name+" "+tc.name, func(t *testing.T) {
				var sent []string
				s, args, post := activation(t, &sent, r.direct, refusal)
				t.Setenv("HOME", t.TempDir())
				args = append(args, tc.flags...)
				out, diagnostics, err := ask(t, s, typed(tc.input), args...)
				if tc.failure == "" && err != nil {
					t.Fatal(err)
				}
				if tc.failure != "" && (err == nil || !strings.Contains(err.Error(), tc.failure)) {
					t.Errorf("err %v", err)
				}
				for _, want := range []string{"23 files", `"a\x1b[2J\nb\u202e<b>` + "\uFFFD" + `.html"`, `"c.html"`, "21 more"} {
					if !strings.Contains(diagnostics, want) {
						t.Errorf("%q lacks %q", diagnostics, want)
					}
				}
				for _, raw := range []string{"\x1b", "\u202e", "private"} {
					if strings.Contains(diagnostics+out+fmt.Sprint(err), raw) {
						t.Errorf("unescaped %q", raw)
					}
				}
				if got := strings.Count(diagnostics, "[y/N]"); got != tc.prompts {
					t.Errorf("%d prompts: %q", got, diagnostics)
				}
				if tc.accepted {
					if len(sent) < 2 || sent[0] != post || sent[1] != post+` {"accept_incomplete":true}` {
						t.Errorf("sent %v", sent)
					}
					if !strings.Contains(out, "Active release "+id) {
						t.Errorf("out %q", out)
					}
				} else {
					wantRequests(t, sent, post)
					if out != "" {
						t.Errorf("out %q", out)
					}
				}
			})
		}
	}
}

// A script's stdin is not a terminal. Piped text never accepts for it.
func TestActivateIncompleteFromAPipe(t *testing.T) {
	var sent []string
	s, args, post := activation(t, &sent, false, answer{409, fmt.Sprintf(refusals[0].body, 1, `"a.html"`)})
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if _, err := w.WriteString("y\n"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	_, diagnostics, err := ask(t, s, r, args...)
	if err == nil || !strings.Contains(err.Error(), "--accept-incomplete") || !strings.Contains(diagnostics, "1 file ") {
		t.Fatalf("%v %q", err, diagnostics)
	}
	wantRequests(t, sent, post)
}

func TestActivateMarkedIncomplete(t *testing.T) {
	const unread = "the list of affected files could not be read"
	for _, tc := range []struct{ name, body, want string }{
		{"nothing missing", `{"code":"revision_incomplete","extra":{"count":0,"paths":[]}}`, "marked incomplete"},
		{"no details", `{"code":"revision_incomplete"}`, unread},
		{"empty details", `{"code":"revision_incomplete","extra":{}}`, unread},
		{"odd details", `{"code":"revision_incomplete","extra":{"count":"many","paths":7}}`, unread},
		{"odd paths", `{"code":"revision_incomplete","extra":{"count":2,"paths":7}}`, unread},
		{"no paths", `{"code":"revision_incomplete","extra":{"count":3}}`, "3 files"},
		{"too many paths", `{"code":"revision_incomplete","extra":{"count":30,"paths":["` + strings.Repeat(`p","`, 40) + `p"]}}`, "10 more"},
		{"huge", `{"code":"revision_incomplete","extra":{"count":1,"paths":["` + strings.Repeat("x", 1<<20) + `"]}}`, unread},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var sent []string
			s, args, post := activation(t, &sent, false, answer{409, tc.body})
			_, diagnostics, err := ask(t, s, typed("y\nn\n"), args...)
			if tc.want == unread && strings.Contains(diagnostics, "marked incomplete") {
				t.Errorf("looks like a version with nothing missing: %.300q", diagnostics)
			}
			if err != nil || !strings.Contains(diagnostics, tc.want) || len(diagnostics) > 4096 || strings.Count(diagnostics, `"p"`) > 20 {
				t.Fatalf("%v %.300q", err, diagnostics)
			}
			wantRequests(t, sent, post)
		})
	}
}

// Another refusal stays an error, and no other call reads count and paths.
func TestIncompleteDetailsOnlyForActivate(t *testing.T) {
	body := fmt.Sprintf(refusals[0].body, 2, `"secret.html"`)
	for _, tc := range []struct {
		args []string
		body string
		want string
	}{
		{[]string{"activate", id}, `{"code":"version_live","extra":{"count":1,"paths":["secret.html"]}}`, "HTTP 409 (version_live)"},
		{[]string{"delete-release", id}, body, "HTTP 409 (revision_incomplete)"},
	} {
		var sent []string
		s := script(t, &sent, answer{409, tc.body})
		out, err := run(t, s, append(tc.args, "--service", "7", "--site", "demo.example")...)
		if err == nil || err.Error() != tc.want || strings.Contains(out, "secret.html") || len(sent) != 1 {
			t.Errorf("%v: %q %v", tc.args, out, err)
		}
	}
}

// Accepting is asked once: a second refusal is an error.
func TestActivateStillRefused(t *testing.T) {
	var sent []string
	refusal := answer{409, fmt.Sprintf(refusals[0].body, 1, `"a.html"`)}
	s := script(t, &sent, refusal, refusal)
	_, err := run(t, s, "activate", id, "--accept-incomplete", "--service", "7", "--site", "demo.example")
	if err == nil || !strings.Contains(err.Error(), "revision_incomplete") || len(sent) != 2 {
		t.Fatalf("%v %v", err, sent)
	}
}

// A server that sends no size has not said that the size is zero.
func TestReleaseSpaceNotSent(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"results":[{"id":"%s","live":false}]}`, id)
	}))
	defer s.Close()
	flags := []string{"releases", "--service", "7", "--site", "demo.example"}
	for format, want := range map[string]string{"table": "unknown", "json": `"stored_bytes": null`, "yaml": "stored_bytes: null"} {
		out, err := run(t, s, append(flags, "-o", format)...)
		if err != nil || !strings.Contains(out, want) || strings.Contains(out, "0 B") {
			t.Errorf("%s: %v %s", format, err, out)
		}
	}
}

// Zero is also what a server sends for a version whose own space is not measured.
func TestReleaseSpaceZero(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `{"results":[{"id":"%s","live":false,"stored_bytes":0,"incomplete":true}]}`, id)
	}))
	defer s.Close()
	flags := []string{"releases", "--service", "7", "--site", "demo.example"}
	for format, want := range map[string]string{"table": " - (incomplete) ", "json": `"stored_bytes": 0`, "yaml": "stored_bytes: 0"} {
		out, err := run(t, s, append(flags, "-o", format)...)
		if err != nil || !strings.Contains(out, want) || strings.Contains(out, "0 B") {
			t.Errorf("%s: %v %s", format, err, out)
		}
	}
}

// The server can store a change and still answer that it could not finish.
func TestChangesWithoutClearAnswer(t *testing.T) {
	state := answer{200, revisionsJSON(true, true, false, "1", "5")}
	site := []string{"--site", "demo.example"}
	const hint = ": the change may still have been made, check phctl static "
	for _, tc := range []struct {
		name   string
		args   []string
		before []answer
		check  string
	}{
		{"on", []string{"revisions", "on"}, nil, "revisions"},
		{"off", []string{"revisions", "off"}, []answer{state}, "revisions"},
		{"activate", append([]string{"activate", id}, site...), nil, "releases"},
		{"delete", append([]string{"delete-release", id}, site...), nil, "releases"},
	} {
		for _, last := range []struct {
			answer
			want string
		}{
			{answer{503, `{"code":"panel_unavailable","message":"private"}`}, "HTTP 503 (panel_unavailable)" + hint + tc.check + " before you repeat it"},
			{answer{504, "private"}, "HTTP 504" + hint + tc.check + " before you repeat it"},
			{answer{409, `{"code":"busy","message":"private"}`}, "HTTP 409 (busy)"},
		} {
			t.Run(fmt.Sprint(tc.name, " ", last.code), func(t *testing.T) {
				var sent []string
				s := script(t, &sent, append(slices.Clone(tc.before), last.answer)...)
				out, err := run(t, s, append(slices.Clone(tc.args), "--service", "7")...)
				if err == nil || err.Error() != last.want || out != "" || len(sent) != len(tc.before)+1 {
					t.Errorf("out %q, err %v, want %q, sent %v", out, err, last.want, sent)
				}
			})
		}
	}
	// A read changes nothing.
	var sent []string
	s := script(t, &sent, answer{503, `{"code":"panel_unavailable"}`})
	if _, err := run(t, s, "revisions", "--service", "7"); err == nil || err.Error() != "HTTP 503 (panel_unavailable)" {
		t.Error(err)
	}
}

// The switch text is the spec's, its first line a heading.
func TestRevisionsHelpQuotesTheSwitch(t *testing.T) {
	cmd, _, err := newCommand(http.DefaultClient, time.Millisecond).Find([]string{"revisions"})
	if err != nil {
		t.Fatal(err)
	}
	const text = "\n\nKeep earlier versions\nGo back to one of the last 5 versions of each site without uploading it again. Earlier versions use the space of your subscription. Only files that changed are stored. The oldest are removed when space runs out. This does not replace a backup."
	if !strings.HasSuffix(cmd.Long, text) {
		t.Errorf("help: %q", cmd.Long)
	}
}

func TestDeployPromptPromisesNoRollback(t *testing.T) {
	var sent []string
	s := script(t, &sent)
	_, diagnostics, err := ask(t, s, typed("n\n"), "deploy", siteDir(t), "--service", "7", "--site", "demo.example")
	if err != nil || !strings.Contains(diagnostics, "Replace the live site at") || strings.Contains(diagnostics, "rollback") {
		t.Fatalf("%v %q", err, diagnostics)
	}
}
