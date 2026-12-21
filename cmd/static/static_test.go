package static

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const id = "550e8400-e29b-41d4-a716-446655440000"
const panelSite = "/api/account/domains/" + id + "/static-site"
const controlSite = "/api/hosting/hosting/7/sites/demo.example"
const upload = "/api/static-deploys/" + id

func run(t *testing.T, server *httptest.Server, args ...string) (string, error) {
	t.Helper()
	return runClient(t, server.Client(), server.URL, args...)
}

func runClient(t *testing.T, client *http.Client, apiURL string, args ...string) (string, error) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_URL", apiURL)
	t.Setenv("PIDGINHOST_API_TOKEN", "account-private")
	t.Setenv("SITE_TOKEN", "site-private")
	cmd := newCommand(client, time.Millisecond)
	cmd.PersistentFlags().StringP("output", "o", "json", "")
	cmd.PersistentFlags().BoolP("force", "f", true, "")
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	if strings.Contains(out.String()+fmt.Sprint(err), "private") {
		t.Fatal("credential leaked")
	}
	return out.String(), err
}

func siteDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestPublish(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprint(direct), func(t *testing.T) {
			var body bytes.Buffer
			var digest string
			var length int
			var server *httptest.Server
			server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				auth := r.Header.Get("Authorization")
				if strings.HasPrefix(r.URL.Path, upload) && auth != "Bearer ticket-private" {
					t.Error("wrong upload credential")
				}
				switch r.Method + " " + r.URL.Path {
				case "POST " + controlSite + "/inventory/":
					_, _ = fmt.Fprint(w, `{"format":"phd1","base":"","hashes":""}`)
				case "POST " + panelSite + "/inventory":
					_, _ = fmt.Fprint(w, `{"data":{"format":"phd1","base":"","hashes":""}}`)
				case "POST " + controlSite + "/deploys/", "POST " + panelSite + "/deploys":
					var in struct {
						Size         int
						SHA256, Note string
					}
					if json.NewDecoder(r.Body).Decode(&in) != nil || in.Note != "first" {
						t.Error("bad metadata")
					}
					if direct {
						if auth != "Bearer site-private" || r.URL.Path != panelSite+"/deploys" {
							t.Error("site auth")
						}
						fmt.Fprintf(w, `{"data":{"id":"%s","ticket":"ticket-private","upload_url":"%s","limits":{"slice_bytes":37,"archive_bytes":4096}}}`, id, upload)
					} else {
						if auth != "Token account-private" || r.URL.Path != controlSite+"/deploys/" {
							t.Error("control auth")
						}
						digest, length = in.SHA256, in.Size
						w.WriteHeader(201)
						fmt.Fprintf(w, `{"id":"%s","ticket":"ticket-private","upload_url":"%s%s","slice_bytes":37,"archive_bytes":4096}`, id, server.URL, upload)
					}
				case "PUT " + upload + "/archive":
					chunk, err := io.ReadAll(r.Body)
					if err != nil || len(chunk) > 37 || len(chunk) == 0 {
						t.Error("bad slice")
					}
					var start, end, total int
					if _, err := fmt.Sscanf(r.Header.Get("Content-Range"), "bytes %d-%d/%d", &start, &end, &total); err != nil || start != body.Len() || end != start+len(chunk)-1 || (!direct && total != length) {
						t.Error("bad range")
					}
					body.Write(chunk)
					fmt.Fprintf(w, `{"data":{"received_bytes":%d}}`, body.Len())
				case "POST " + upload + "/finish":
					var in struct{ SHA256 string }
					if json.NewDecoder(r.Body).Decode(&in) != nil || in.SHA256 != fmt.Sprintf("%x", sha256.Sum256(body.Bytes())) || (!direct && digest != in.SHA256) {
						t.Error("bad checksum")
					}
					fmt.Fprintf(w, `{"data":{"id":"%s","state":"applying"}}`, id)
				case "GET " + upload:
					fmt.Fprintf(w, `{"data":{"id":"%s","state":"active"}}`, id)
				default:
					t.Errorf("wrong endpoint %v", r.URL)
					w.WriteHeader(404)
				}
			}))
			defer server.Close()
			args := []string{"deploy", siteDir(t), "--note", "first"}
			if direct {
				args = append(args, "--deploy-url", server.URL+panelSite+"/deploys")
			} else {
				args = append(args, "--service", "7", "--site", "demo.example")
			}
			got, err := run(t, server, args...)
			if err != nil || !json.Valid([]byte(got)) || !strings.Contains(got, "active") {
				t.Fatalf("%v %s", err, got)
			}
			if !bytes.HasPrefix(body.Bytes(), []byte("PK")) {
				t.Fatal("expected ordinary ZIP for empty site")
			}
			zr, err := zip.NewReader(bytes.NewReader(body.Bytes()), int64(body.Len()))
			if err != nil || len(zr.File) != 1 || zr.File[0].Name != "index.html" {
				t.Fatalf("bad package %v", err)
			}
		})
	}
}

func TestBadUpload(t *testing.T) {
	for _, mode := range []string{"redirect", "other-origin", "wrong-id", "limit", "offset", "failed", "malformed", "empty", "wrong-state", "refusal", "gap"} {
		t.Run(mode, func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case panelSite + "/inventory":
					_, _ = fmt.Fprint(w, `{"data":{"format":"phd1","base":"","hashes":""}}`)
				case panelSite + "/deploys":
					path := upload
					limit := 1024
					switch mode {
					case "redirect":
						http.Redirect(w, r, "/leak", http.StatusTemporaryRedirect)
						return
					case "other-origin":
						path = "https://invalid.example" + upload
					case "wrong-id":
						path += "1"
					case "limit":
						limit = 1
					case "malformed":
						_, _ = fmt.Fprint(w, "ticket-private")
						return
					case "empty":
						_, _ = fmt.Fprint(w, `{"data":null}`)
						return
					case "refusal":
						http.Error(w, "site-private", http.StatusForbidden)
						return
					}
					fmt.Fprintf(w, `{"data":{"id":"%s","ticket":"ticket-private","upload_url":"%s","limits":{"slice_bytes":1024,"archive_bytes":%d}}}`, id, path, limit)
				case upload + "/archive":
					if mode != "offset" && mode != "failed" && mode != "wrong-state" && mode != "gap" {
						t.Error("unexpected upload")
					}
					if mode == "gap" {
						// The panel's error shape.
						w.WriteHeader(http.StatusConflict)
						_, _ = fmt.Fprint(w, `{"error":"archive_range_gap"}`)
						return
					}
					n := r.ContentLength
					if mode == "offset" {
						n--
					}
					fmt.Fprintf(w, `{"data":{"received_bytes":%d}}`, n)
				case upload + "/finish":
					if mode == "offset" {
						t.Error("finished an incomplete upload")
					}
					fmt.Fprintf(w, `{"data":{"id":"%s","state":"applying"}}`, id)
				case upload:
					if mode == "failed" {
						fmt.Fprintf(w, `{"data":{"id":"%s","state":"failed","error":{"code":"config_invalid","message":"ticket-private"}}}`, id)
					} else {
						_, _ = fmt.Fprint(w, `{"data":{"id":"another","state":"active"}}`)
					}
				default:
					t.Error("followed unsafe URL")
					w.WriteHeader(404)
				}
			}))
			defer s.Close()
			got, err := run(t, s, "deploy", siteDir(t), "--deploy-url", s.URL+panelSite+"/deploys", "--timeout", "2s")
			if err == nil || got != "" {
				t.Fatalf("unexpected success %s", got)
			}
			if mode == "failed" && !strings.Contains(err.Error(), "config_invalid") {
				t.Fatal(err)
			}
			if mode == "gap" && !strings.Contains(err.Error(), "archive_range_gap") {
				t.Fatal(err)
			}
		})
	}
}

func TestPrivateCA(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, `{"results":[]}`) }))
	defer s.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_URL", s.URL)
	t.Setenv("PIDGINHOST_API_TOKEN", "test")
	file := filepath.Join(t.TempDir(), "ca.pem")
	for _, valid := range []bool{false, true} {
		data := []byte("not a certificate")
		if valid {
			data = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
		}
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		cmd := newCommand(&http.Client{}, time.Second)
		cmd.SetOut(io.Discard)
		cmd.SetErr(io.Discard)
		cmd.SetArgs([]string{"sites", "--service", "7", "--ca-file", file})
		if err := cmd.Execute(); (err == nil) != valid {
			t.Fatalf("valid %v, got %v", valid, err)
		}
	}
}

func TestDeclinePublish(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("contacted server after decline")
		w.WriteHeader(400)
	}))
	defer s.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_URL", s.URL)
	t.Setenv("PIDGINHOST_API_TOKEN", "test")
	t.Setenv("SITE_TOKEN", "test")
	for _, flags := range [][]string{{"--service", "7", "--site", "demo.example"}, {"--deploy-url", s.URL + panelSite + "/deploys"}} {
		cmd := newCommand(s.Client(), time.Millisecond)
		var out, diagnostics bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&diagnostics)
		cmd.SetIn(strings.NewReader("n\n"))
		cmd.SetArgs(append([]string{"deploy", siteDir(t)}, flags...))
		if err := cmd.Execute(); err != nil || out.Len() != 0 || !strings.Contains(diagnostics.String(), s.URL) {
			t.Fatalf("decline returned %v, stdout %q, stderr %q", err, out.String(), diagnostics.String())
		}
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (fn transportFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestUploadSliceLifetime(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dist.zip")
	if err := os.WriteFile(path, []byte("abcdef"), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := prepare(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	// A RoundTripper may close the request body after returning the response.
	var first io.ReadCloser
	response := func(data string) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(data))}, nil
	}
	transport := transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost {
			defer r.Body.Close()
			return response(fmt.Sprintf(`{"data":{"id":"%s","state":"active"}}`, id))
		}
		n := 3
		if first == nil {
			first = r.Body
		} else {
			defer first.Close()
			defer r.Body.Close()
			b, err := io.ReadAll(first)
			if err != nil || string(b) != "abc" {
				t.Errorf("first upload slice changed: %q, %v", b, err)
			}
			n = 6
		}
		return response(fmt.Sprintf(`{"data":{"received_bytes":%d}}`, n))
	})
	c := target{direct: true, base: "https://panel.example" + upload, http: &http.Client{Transport: transport}}
	// Finish wakes the runner before it reads the state, so it may answer active.
	if got, err := c.transfer(t.Context(), a, id, 3); err != nil || got.State != "active" {
		t.Fatalf("finish answered active, got %v, %v", got, err)
	}
}

func TestPortalFailure(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == controlSite+"/inventory/" {
			_, _ = fmt.Fprint(w, `{"format":"phd1","base":"","hashes":""}`)
			return
		}
		w.WriteHeader(400)
		fmt.Fprintln(w, `{"code":"config_invalid","message":"private","extra":{},"line":4}`)
	}))
	defer s.Close()
	_, err := run(t, s, "deploy", siteDir(t), "--service", "7", "--site", "demo.example")
	if err == nil || !strings.Contains(err.Error(), "config_invalid") || !strings.Contains(err.Error(), "line 4") {
		t.Fatalf("missing portal diagnostic: %v", err)
	}
}
