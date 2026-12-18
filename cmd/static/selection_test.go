package static

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const solo = `{"results":[{"type":"static","id":9,"status":"suspended"},{"type":"static","id":7,"status":"active"}]}`
const pair = `{"results":[{"type":"static","id":7,"status":"active"},{"type":"static","id":8,"status":"active"}]}`
const demoSites = `{"results":[{"domain":"demo.example","state":"live"}]}`

func TestSubscriptionSelection(t *testing.T) {
	for _, tc := range []struct {
		name, accounts, second string
		args                   []string
		want, failure          string
	}{
		{"one", solo, "", []string{"sites"}, "demo.example", ""},
		{"none", `{"results":[]}`, "", []string{"sites"}, "", "no active"},
		{"select for add", pair, "", []string{"add", "demo.example"}, "", "--service"},
		{"select for sites", pair, "", []string{"sites"}, "", "--service"},
		{"unique", pair, `{"results":[]}`, []string{"releases", "--site", "DEMO.example"}, "[]", ""},
		{"duplicate", pair, demoSites, []string{"releases", "--site", "demo.example"}, "", "--service"},
		{"incomplete", pair, "", []string{"releases", "--site", "demo.example"}, "", "503"},
		{"missing", pair, `{"results":[]}`, []string{"releases", "--site", "other.example"}, "", "not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.Header.Get("Authorization") != "Token account-private" {
					t.Error("wrong request")
				}
				switch r.URL.Path {
				case "/api/hosting/hosting/":
					fmt.Fprintln(w, tc.accounts)
				case "/api/hosting/hosting/7/sites/":
					fmt.Fprintln(w, demoSites)
				case "/api/hosting/hosting/8/sites/":
					if tc.second == "" {
						w.WriteHeader(503)
					} else {
						fmt.Fprintln(w, tc.second)
					}
				case controlSite + "/releases/":
					fmt.Fprintln(w, `{"results":[]}`)
				default:
					t.Errorf("wrong target %s", r.URL.Path)
					w.WriteHeader(400)
				}
			}))
			defer s.Close()
			out, err := run(t, s, tc.args...)
			if tc.failure != "" {
				if err == nil || !strings.Contains(err.Error(), tc.failure) {
					t.Fatalf("expected %s, got %v", tc.failure, err)
				}
			} else if err != nil || !strings.Contains(out, tc.want) {
				t.Fatalf("%v %s", err, out)
			}
		})
	}
}

func TestAddSite(t *testing.T) {
	for _, tc := range []struct {
		name              string
		code              int
		response, failure string
	}{
		{"created", 201, `{"domain":"demo.example","state":"live"}`, ""},
		{"wrong domain", 201, `{"domain":"other.example","state":"live"}`, "confirm"},
		{"pending", 201, `{"domain":"demo.example","state":"adding"}`, "confirm"},
		{"proof", 409, `{"code":"txt_needed","message":"private","extra":{"txt_name":"_pidginhost-site.demo.example","txt_value":"0123456789abcdef0123456789abcdef01234567"}}`, "_pidginhost-site.demo.example"},
		{"untrusted proof", 409, `{"code":"txt_needed","extra":{"txt_name":"_pidginhost-site.other.example","txt_value":"private"}}`, "txt_needed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/hosting/hosting/" {
					fmt.Fprintln(w, solo)
					return
				}
				var in struct{ Domain string }
				if r.Method != "POST" || r.URL.Path != "/api/hosting/hosting/7/sites/" || json.NewDecoder(r.Body).Decode(&in) != nil || in.Domain != "demo.example" {
					t.Error("invalid site request")
				}
				w.WriteHeader(tc.code)
				fmt.Fprintln(w, tc.response)
			}))
			defer s.Close()
			out, err := run(t, s, "add", "Demo.Example")
			if tc.failure != "" {
				if err == nil || !strings.Contains(err.Error(), tc.failure) {
					t.Fatalf("expected %s got %v", tc.failure, err)
				}
			} else if err != nil || !json.Valid([]byte(out)) || !strings.Contains(out, "demo.example") {
				t.Fatalf("%v %s", err, out)
			}
		})
	}
}

func TestAddExplicitSubscription(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/hosting/hosting/8/sites/" {
			t.Errorf("unexpected lookup %s %s", r.Method, r.URL.Path)
			w.WriteHeader(404)
			return
		}
		w.WriteHeader(201)
		fmt.Fprintln(w, `{"domain":"docs.example","state":"live"}`)
	}))
	defer server.Close()
	if out, err := run(t, server, "add", "docs.example", "--service", "8", "-o", "table"); err != nil || !strings.Contains(out, "Added site docs.example") {
		t.Fatalf("%v %s", err, out)
	}
}

func TestSelectionChecksEveryPageBeforeAdding(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/hosting/hosting/" {
			t.Error("unexpected write or lookup")
			w.WriteHeader(400)
			return
		}
		switch r.URL.Query().Get("page") {
		case "1":
			fmt.Fprintln(w, `{"results":[{"type":"static","id":7,"status":"active"}],"next":"https://other.invalid/private"}`)
		case "2":
			fmt.Fprintln(w, `{"results":[{"type":"static","id":8,"status":"postponed_cancellation"}],"next":null}`)
		default:
			t.Error("bad page")
			w.WriteHeader(400)
		}
	}))
	defer server.Close()
	if _, err := run(t, server, "add", "docs.example"); err == nil || !strings.Contains(err.Error(), "--service") {
		t.Fatalf("expected ambiguity, got %v", err)
	}
}

func TestAddRejectsInvalidInputsBeforeDiscovery(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL.Path)
		w.WriteHeader(400)
	}))
	defer server.Close()
	for _, args := range [][]string{{"add", "../bad.example"}, {"add", "docs.example", "--site", "other.example"}, {"add", "docs.example", "--service", "-1"}, {"add", "docs.example", "--deploy-url", server.URL + panelSite + "/deploys"}} {
		if _, err := run(t, server, args...); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}
