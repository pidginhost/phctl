package static

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRejectUnsafeTree(t *testing.T) {
	for _, name := range []string{".env.local", ".git", "deploy.pem", "id_rsa", "link", "credentials.key"} {
		t.Run(name, func(t *testing.T) {
			dir := siteDir(t)
			path := filepath.Join(dir, name)
			var err error
			if name == "link" {
				err = os.Symlink(filepath.Join(siteDir(t), "index.html"), path)
			} else {
				err = os.WriteFile(path, []byte("secret"), 0600)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := prepare(context.Background(), dir); err == nil {
				t.Fatal("packaged unsafe input")
			}
		})
	}
	for _, path := range []string{t.TempDir(), filepath.Join(siteDir(t), "index.html"), "missing"} {
		if _, err := prepare(context.Background(), path); err == nil {
			t.Fatal("expected invalid input")
		}
	}
}
func TestArchiveFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.zip")
	a, err := prepare(context.Background(), siteDir(t))
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	data, err := os.ReadFile(a.file.Name())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	b, err := prepare(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	b.close()
	if a.sum != b.sum || a.size != b.size {
		t.Error("original archive changed")
	}
	if _, err = os.Stat(path); err != nil {
		t.Error("input archive was removed")
	}
}

func TestDirectoryLinkWithSeparator(t *testing.T) {
	link := filepath.Join(t.TempDir(), "dist")
	if err := os.Symlink(siteDir(t), link); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"/", "/."} {
		if a, err := prepare(t.Context(), link+suffix); err == nil {
			a.close()
			t.Errorf("accepted link with suffix %q", suffix)
		}
	}
}

func TestCancelledArchive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "site.zip")
	if err := os.WriteFile(path, []byte("build"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	a, err := prepare(ctx, path)
	if a != nil {
		a.close()
	}
	if err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestArchiveLimitDuringWrite(t *testing.T) {
	var buf bytes.Buffer
	dst := archiveWriter{dst: &buf, remaining: 4}
	if _, err := dst.Write([]byte("abcd")); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.Write([]byte("x")); err == nil || buf.String() != "abcd" {
		t.Fatal("wrote past the compressed size limit")
	}
}

func TestCheckInputChange(t *testing.T) {
	f, err := os.CreateTemp(t.TempDir(), "build")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	before, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString("updated"); err != nil {
		t.Fatal(err)
	}
	if checkInput(f, before) == nil {
		t.Fatal("accepted a changed file")
	}
}
