package static

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprint(direct), func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if direct && r.Header.Get("Authorization") != "Bearer site-private" {
					t.Error("wrong token")
				}
				if !direct && r.Header.Get("Authorization") != "Token account-private" {
					t.Error("wrong auth")
				}
				// Both servers parse IDs case-insensitively.
				switch r.Method + " " + strings.ToLower(r.URL.Path) {
				case "GET /api/hosting/hosting/7/sites/":
					_, _ = fmt.Fprint(w, `{"results":[{"domain":"demo.example","state":"live"}]}`)
				case "GET " + panelSite + "/releases":
					fmt.Fprintf(w, `{"data":[{"id":"%s","live":true,"bytes":32}]}`, id)
				case "GET " + controlSite + "/releases/":
					fmt.Fprintf(w, `{"results":[{"id":"%s","live":true,"size":32}]}`, id)
				case "GET " + panelSite + "/deploys/" + id:
					fmt.Fprintf(w, `{"data":{"id":"%s","state":"active"}}`, id)
				case "GET " + controlSite + "/deploys/" + id + "/":
					fmt.Fprintf(w, `{"id":"%s","state":"active"}`, id)
				case "POST " + panelSite + "/releases/" + id + "/activate":
					w.WriteHeader(202)
					fmt.Fprintf(w, `{"data":{"id":"%s","activation":{"state":"running"}}}`, id)
				case "POST " + controlSite + "/releases/" + id + "/activate/":
					w.WriteHeader(204)
				default:
					t.Errorf("unexpected request %s", r.URL)
					w.WriteHeader(404)
				}
			}))
			defer s.Close()
			flags := []string{"--service", "7", "--site", "demo.example"}
			if direct {
				flags = []string{"--deploy-url", s.URL + panelSite + "/deploys"}
			} else {
				if out, err := run(t, s, "sites", "--service", "7"); err != nil || !strings.Contains(out, "demo.example") {
					t.Errorf("sites: %s %v", out, err)
				}
			}
			upper := strings.ToUpper(id)
			for _, args := range [][]string{{"releases"}, {"activate", id}, {"status", id}, {"activate", upper}, {"status", upper}} {
				out, err := run(t, s, append(args, flags...)...)
				if err != nil || !strings.Contains(out, id) {
					t.Errorf("%s: %s %v", args[0], out, err)
				}
			}
		})
	}
}
func TestRefuseInvalidTargets(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { t.Error("unexpected request"); w.WriteHeader(400) }))
	defer s.Close()
	for _, args := range [][]string{{"sites"}, {"releases", "--service", "7", "--site", "../other"}, {"status", "invalid", "--service", "7", "--site", "demo.example"}, {"activate", strings.ReplaceAll(id, "-", ""), "--service", "7", "--site", "demo.example"}, {"deploy", "dist", "--deploy-url", "http://example.test" + panelSite + "/deploys"}, {"releases", "--service", "7", "--deploy-url", s.URL + panelSite + "/deploys"}, {"sites", "--service", "7", "--timeout", "0"}} {
		if _, err := run(t, s, args...); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

func TestServices(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/hosting/hosting/" || r.URL.Query().Get("type") != "static" || r.Header.Get("Authorization") != "Token account-private" {
			t.Error("wrong service query")
		}
		switch r.URL.Query().Get("page") {
		case "1":
			fmt.Fprintln(w, `{"next":"https://other.invalid/private","results":[{"type":"static","id":9,"hostname":"first.test"}]}`)
		case "2":
			fmt.Fprintln(w, `{"next":null,"results":[{"type":"static","id":10,"hostname":"second.test"}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	out, err := run(t, s, "services")
	if err != nil || !strings.Contains(out, "first.test") || !strings.Contains(out, "second.test") {
		t.Fatalf("%v %s", err, out)
	}
}
