package static

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIncrementalPublishByDefault(t *testing.T) {
	for _, direct := range []bool{false, true} {
		t.Run(fmt.Sprint(direct), func(t *testing.T) {
			dir := siteDir(t)
			if err := os.WriteFile(filepath.Join(dir, "main.css"), []byte("new"), 0600); err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256([]byte("index.html\x00hello"))
			var wire bytes.Buffer
			var s *httptest.Server
			s = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case controlSite + "/inventory/", panelSite + "/inventory":
					if r.Method != http.MethodPost || (direct && r.Header.Get("Authorization") != "Bearer site-private") || (!direct && r.Header.Get("Authorization") != "Token account-private") {
						t.Error("inventory must use the site or account credential")
					}
					payload := fmt.Sprintf(`{"format":"phd1","base":"%s","hashes":"%s"}`, id, base64.StdEncoding.EncodeToString(sum[:]))
					if direct {
						payload = `{"data":` + payload + "}"
					}
					_, _ = fmt.Fprint(w, payload)
				case controlSite + "/deploys/":
					fmt.Fprintf(w, `{"id":"%s","ticket":"ticket-private","upload_url":"%s%s","slice_bytes":4096,"archive_bytes":4096}`, id, s.URL, upload)
				case panelSite + "/deploys":
					fmt.Fprintf(w, `{"data":{"id":"%s","ticket":"ticket-private","upload_url":"%s","limits":{"slice_bytes":4096,"archive_bytes":4096}}}`, id, upload)
				case upload + "/archive":
					if _, err := io.Copy(&wire, r.Body); err != nil {
						t.Error(err)
					}
					fmt.Fprintf(w, `{"data":{"received_bytes":%d}}`, wire.Len())
				case upload + "/finish":
					fmt.Fprintf(w, `{"data":{"id":"%s","state":"active"}}`, id)
				default:
					t.Errorf("unknown path %q", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer s.Close()
			args := []string{"deploy", dir}
			if direct {
				args = append(args, "--deploy-url", s.URL+panelSite+"/deploys")
			} else {
				args = append(args, "--service", "7", "--site", "demo.example")
			}
			if _, err := run(t, s, args...); err != nil {
				t.Fatal(err)
			}
			if !bytes.HasPrefix(wire.Bytes(), []byte("PHD1"+id)) {
				t.Fatal("missing pinned base")
			}
			z, err := zip.NewReader(bytes.NewReader(wire.Bytes()[40:]), int64(wire.Len()-40))
			if err != nil {
				t.Fatal(err)
			}
			if len(z.File) != 2 || z.File[0].Comment != fmt.Sprintf("%x:5", sum) || z.File[0].UncompressedSize64 != 0 || z.File[1].UncompressedSize64 != 3 {
				t.Fatal("wrong delta")
			}
		})
	}
}

func TestLargeBuildWireLimit(t *testing.T) {
	w := archiveWriter{dst: io.Discard, remaining: maxArchive - (1 << 30)}
	if _, err := w.Write([]byte("ZIP overhead")); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidInventoryNeverOpensTicket(t *testing.T) {
	for _, data := range []string{
		`{"format":"phd1"}`,
		`{"format":"phd1","base":"","hashes":"","complete":true}`,
		`{"format":"phd1","base":"","hashes":"YQ=="}`,
		`{"format":"phd1","base":"../../abc","hashes":""}`,
		`{"format":"other","base":"","hashes":""}`,
		`{"format":"phd1","base":"00000000-0000-0000-0000-000000000000","hashes":""}`,
	} {
		s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != controlSite+"/inventory/" || r.Method != "POST" {
				t.Errorf("unexpected request %s", r.URL.Path)
			}
			_, _ = fmt.Fprint(w, data)
		}))
		_, err := run(t, s, "deploy", siteDir(t), "--service", "7", "--site", "demo.example")
		s.Close()
		if err == nil {
			t.Error("accepted invalid inventory")
		}
	}
}

func TestFullUploadsSkipInventory(t *testing.T) {
	dir := siteDir(t)
	a, err := prepare(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	for _, args := range [][]string{{"deploy", dir, "--full"}, {"deploy", a.file.Name()}} {
		t.Run(args[1], func(t *testing.T) {
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != controlSite+"/deploys/" || r.Method != "POST" {
					t.Errorf("unexpected request %s", r.URL.Path)
				}
				w.WriteHeader(http.StatusForbidden)
			}))
			defer s.Close()
			_, err := run(t, s, append(args, "--service", "7", "--site", "demo.example")...)
			if err == nil || !strings.Contains(err.Error(), "open deploy: HTTP 403") {
				t.Fatalf("expected to reach deploy directly, got %v", err)
			}
		})
	}
}

func TestIdenticalBuildKeepsRollback(t *testing.T) {
	for _, tc := range []struct {
		name                string
		complete, unchanged bool
		remote              string
		changedBase         bool
	}{
		{"same", true, true, "spa = true", false},
		{"different settings", true, false, "spa = false", false},
		{"missing file", true, false, "extra", false},
		{"incomplete", false, false, "spa = true", false},
		{"concurrent publish", true, false, "spa = true", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := siteDir(t)
			if err := os.WriteFile(filepath.Join(dir, "pidgin.toml"), []byte("spa = true"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "empty"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			var hashes []byte
			contents := []string{"index.html\x00hello", "empty\x00", "pidgin.toml\x00" + tc.remote}
			if tc.remote == "extra" {
				contents[2] = "pidgin.toml\x00spa = true"
				contents = append(contents, "old\x00old")
			}
			for _, k := range contents {
				d := sha256.Sum256([]byte(k))
				hashes = append(hashes, d[:]...)
			}
			s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case controlSite + "/inventory/":
					fmt.Fprintf(w, `{"format":"phd1","base":"%s","hashes":"%s","complete":%t}`, id, base64.StdEncoding.EncodeToString(hashes), tc.complete)
				case controlSite + "/releases/":
					fmt.Fprintf(w, `{"results":[{"id":"%s","live":%t}]}`, id, !tc.changedBase)
				case controlSite + "/deploys/":
					if tc.unchanged || tc.changedBase {
						t.Error("unexpected deploy ticket")
					}
					w.WriteHeader(403)
				default:
					t.Errorf("unexpected path %s", r.URL.Path)
					w.WriteHeader(404)
				}
			}))
			defer s.Close()
			out, err := run(t, s, "deploy", dir, "--service", "7", "--site", "demo.example")
			switch {
			case tc.unchanged:
				var got struct {
					ID        string
					Unchanged bool
					State     string
				}
				if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.ID != id || got.State != "active" || !got.Unchanged {
					t.Fatalf("expected unchanged live ID, got %s %v", out, err)
				}
			case tc.changedBase:
				if err == nil || !strings.Contains(err.Error(), "live version changed") {
					t.Fatalf("expected stale inventory, got %v", err)
				}
			case err == nil || !strings.Contains(err.Error(), "open deploy: HTTP 403"):
				t.Fatalf("expected deployment, got %v", err)
			}
		})
	}
}

func TestRollbackAndIdenticalBuildRequireSingleLiveRelease(t *testing.T) {
	dir := siteDir(t)
	sum := sha256.Sum256([]byte("index.html\x00hello"))
	previous := "1" + id[1:]
	for _, action := range [][]string{{"deploy", dir}, {"activate", id}} {
		for _, conflict := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/conflict=%t", action[0], conflict), func(t *testing.T) {
				var calls int
				client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
					calls++
					w := httptest.NewRecorder()
					switch r.Method + " " + r.URL.Path {
					case "POST " + controlSite + "/inventory/":
						fmt.Fprintf(w, `{"format":"phd1","base":"%s","hashes":"%s","complete":true}`, id, base64.StdEncoding.EncodeToString(sum[:]))
					case "POST " + controlSite + "/releases/" + id + "/activate/":
						w.WriteHeader(http.StatusNoContent)
					case "GET " + controlSite + "/releases/":
						fmt.Fprintf(w, `{"results":[{"id":"%s","live":true},{"id":"%s","live":%t}]}`, id, previous, conflict)
					default:
						t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
					}
					return w.Result(), nil
				})}
				out, err := runClient(t, client, "https://api.example", append(action, "--service", "7", "--site", "demo.example")...)
				if calls != 2 {
					t.Fatalf("expected two requests, got %d", calls)
				}
				if conflict {
					if err == nil || !strings.Contains(err.Error(), "multiple live releases") || out != "" {
						t.Fatalf("expected ambiguous live state to fail, got %q, %v", out, err)
					}
					return
				}
				var got struct {
					ID              string
					Live, Unchanged bool
				}
				if err != nil || json.Unmarshal([]byte(out), &got) != nil || got.ID != id || got.Live != (action[0] == "activate") || got.Unchanged != (action[0] == "deploy") {
					t.Fatalf("unexpected result %q, %v", out, err)
				}
			})
		}
	}
}

func TestIncrementalRenameAndDeletion(t *testing.T) {
	dir := siteDir(t)
	for name, content := range map[string]string{"new.css": "style", "pidgin.toml": "spa = false", "empty": ""} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	inv := &inventory{Base: id, complete: true, known: make(map[[sha256.Size]byte]bool)}
	for _, file := range []string{"index.html\x00hello", "old.css\x00style", "deleted\x00gone", "pidgin.toml\x00spa = false", "empty\x00"} {
		inv.known[sha256.Sum256([]byte(file))] = true
	}
	a, err := prepareBuild(t.Context(), dir, func(context.Context) (*inventory, error) { return inv, nil })
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	if a.unchanged != "" || a.reused != 1 || a.saved != 5 {
		t.Fatalf("unexpected reuse: unchanged=%q reused=%d saved=%d", a.unchanged, a.reused, a.saved)
	}
	offset := int64(len("PHD1" + id))
	z, err := zip.NewReader(io.NewSectionReader(a.file, offset, a.size-offset), a.size-offset)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"index.html": "", "new.css": "style", "pidgin.toml": "spa = false", "empty": ""}
	for _, f := range z.File {
		content, ok := want[f.Name]
		if !ok {
			t.Fatalf("unexpected entry %q", f.Name)
		}
		delete(want, f.Name)
		if (f.Comment != "") != (f.Name == "index.html") {
			t.Errorf("unexpected reference for %q: %q", f.Name, f.Comment)
		}
		data, err := fs.ReadFile(z, f.Name)
		if err != nil || string(data) != content {
			t.Errorf("%s: got %q, %v", f.Name, data, err)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing entries %v", want)
	}
}
