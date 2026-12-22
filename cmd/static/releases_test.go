package static

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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
	for _, args := range [][]string{{"sites", "--service", "0"}, {"releases", "--service", "7", "--site", "../other"}, {"status", "invalid", "--service", "7", "--site", "demo.example"}, {"activate", strings.ReplaceAll(id, "-", ""), "--service", "7", "--site", "demo.example"}, {"deploy", "dist", "--deploy-url", "http://example.test" + panelSite + "/deploys"}, {"releases", "--service", "7", "--deploy-url", s.URL + panelSite + "/deploys"}, {"sites", "--service", "7", "--timeout", "0"}} {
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

func TestActivatePanelResponse(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		fields string
		ok     bool
	}{
		{"live", 200, `"live":true`, true},
		{"unchanged", 200, `"live":false`, false},
		{"wrong status", 201, `"live":true`, false},
		{"not running", 202, `"activation":{"state":"failed"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Error("unexpected read after definitive response")
					w.WriteHeader(404)
					return
				}
				w.WriteHeader(tc.status)
				fmt.Fprintf(w, `{"data":{"id":"%s",%s}}`, id, tc.fields)
			}))
			defer s.Close()
			out, err := run(t, s, "activate", id, "--deploy-url", s.URL+panelSite+"/deploys")
			if (err == nil) != tc.ok || strings.Contains(out, id) != tc.ok {
				t.Fatalf("got %q, %v", out, err)
			}
		})
	}
}

func TestFirstActivation(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprint(direct), func(t *testing.T) {
			var reads atomic.Int32
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					if !direct {
						w.WriteHeader(204)
						return
					}
					w.WriteHeader(202)
					fmt.Fprintf(w, `{"data":{"id":"%s","activation":{"state":"running"}}}`, id)
					return
				}
				live := reads.Add(1) == 2
				switch {
				case direct && !live:
					fmt.Fprintf(w, `{"data":[{"id":"%s","activation":{"state":"running"}}]}`, id)
				case direct:
					fmt.Fprintf(w, `{"data":[{"id":"%s","live":true}]}`, id)
				default:
					fmt.Fprintf(w, `{"results":[{"id":"%s","live":%t}]}`, id, live)
				}
			}))
			defer s.Close()
			flags := []string{"--service", "7", "--site", "demo.example"}
			if direct {
				flags = []string{"--deploy-url", s.URL + panelSite + "/deploys"}
			}
			out, err := run(t, s, append([]string{"activate", id, "--timeout", "2s"}, flags...)...)
			if err != nil || !strings.Contains(out, id) || reads.Load() != 2 {
				t.Fatalf("activation: %q, %v", out, err)
			}
		})
	}
}

func TestStatusContract(t *testing.T) {
	for _, value := range []string{"pending", "uploading", "applying", "active", "failed", "expired", "kept", "removed", "unknown", "inconsistent"} {
		t.Run(value, func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if value == "inconsistent" {
					fmt.Fprintf(w, `{"id":"%s","state":"active","error":{"code":"config_invalid"}}`, id)
					return
				}
				fmt.Fprintf(w, `{"id":"%s","state":"%s"}`, id, value)
			}))
			defer s.Close()
			out, err := run(t, s, "status", id, "--service", "7", "--site", "demo.example")
			valid := value != "unknown" && value != "inconsistent"
			if (err == nil) != valid || (out != "") != valid {
				t.Fatalf("got %q, %v", out, err)
			}
		})
	}
}

func TestRejectMissingSite(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, `{"results":[null]}`)
	}))
	defer s.Close()
	if _, err := run(t, s, "sites", "--service", "7"); err == nil {
		t.Fatal("accepted a null site")
	}
}

func TestInvalidDeployDomainID(t *testing.T) {
	t.Setenv("SITE_TOKEN", "test")
	for _, domainID := range []string{strings.Replace(id, "-", "", 1), strings.ReplaceAll(id, "-", "")} {
		o := options{deployURL: "https://panel.example/api/account/domains/" + domainID + "/static-site/deploys", timeout: time.Minute}
		if _, err := o.connect(context.Background(), http.DefaultClient, time.Second, "deploy"); err == nil {
			t.Error("accepted a noncanonical domain ID")
		}
	}
}

func TestActivationDidNotSwitch(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			w.WriteHeader(204)
			return
		}
		fmt.Fprintf(w, `{"results":[{"id":"%s","live":false},{"id":"%s","live":true}]}`, id, "1"+id[1:])
	}))
	defer s.Close()
	out, err := run(t, s, "activate", id, "--service", "7", "--site", "demo.example", "--timeout", "2s")
	if out != "" || err == nil || !strings.Contains(err.Error(), "not live") {
		t.Fatalf("expected unchanged release, got %q, %v", out, err)
	}
}

func TestHostingAvailability(t *testing.T) {
	for _, tc := range []struct{ extra, want string }{
		{`,"hosting":{"state":"suspended","reason":"bandwidth"}`, "suspended"},
		{`,"hosting":{"state":"active","reason":null}`, "active"},
		{"", "unknown"},
	} {
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"results":[{"type":"static","id":7,"hostname":"pilot","status":"active","domain":"example.test","state":"live"%s}]}`, tc.extra)
		}))
		for _, args := range [][]string{{"services"}, {"sites", "--service", "7"}} {
			out, err := run(t, s, append(args, "-o", "table")...)
			if err != nil || !strings.Contains(out, "HOSTING") || !strings.Contains(out, tc.want) || (tc.want == "suspended" && !strings.Contains(out, "bandwidth")) {
				t.Errorf("%v: %q %v", args, out, err)
			}
			if tc.want == "suspended" {
				out, err = run(t, s, args...)
				if err != nil || !strings.Contains(out, "bandwidth") || !strings.Contains(out, "suspended") {
					t.Errorf("json %s %v", out, err)
				}
			}
		}
		s.Close()
	}
}
