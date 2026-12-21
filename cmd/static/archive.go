package static

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const maxArchive = 1100 << 20

type archive struct {
	file      *os.File
	temporary bool
	size      int64
	sum       string
	reused    int
	saved     int64
	unchanged string
}

func (a *archive) close() {
	_ = a.file.Close()
	if a.temporary {
		_ = os.Remove(a.file.Name())
	}
}

// Strip directory suffixes that would make Lstat follow a final link.
// Preserve interior ".." components, which may cross a symlink.
func directoryPath(path string) string {
	for len(path) > len(filepath.VolumeName(path))+1 {
		last := len(path) - 1
		if os.IsPathSeparator(path[last]) || (path[last] == '.' && os.IsPathSeparator(path[last-1])) {
			path = path[:last]
			continue
		}
		break
	}
	return path
}

type contextReader struct {
	ctx context.Context
	src io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.src.Read(p)
}

// Limit the ZIP as it is written, including the final directory.
type archiveWriter struct {
	dst       io.Writer
	remaining int64
}

func (w *archiveWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > w.remaining {
		return 0, errors.New("compressed build exceeds 1,100 MiB")
	}
	n, err := w.dst.Write(p)
	w.remaining -= int64(n)
	return n, err
}

func checkInput(f *os.File, expected fs.FileInfo) error {
	actual, err := f.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(expected, actual) || expected.Size() != actual.Size() || !expected.ModTime().Equal(actual.ModTime()) {
		return errors.New("build input changed during packaging")
	}
	return nil
}

func prepare(ctx context.Context, path string) (*archive, error) {
	return prepareBuild(ctx, path, nil)
}

func prepareBuild(ctx context.Context, path string, lookup func(context.Context) (*inventory, error)) (*archive, error) {
	dirPath := directoryPath(path)
	info, err := os.Lstat(dirPath)
	if err != nil {
		return nil, err
	}
	a := &archive{}
	switch {
	case info.IsDir():
		var inv *inventory
		if lookup != nil {
			inv, err = lookup(ctx)
			if err != nil {
				return nil, err
			}
		}
		a.file, err = os.CreateTemp("", "phctl-static-*.zip")
		if err != nil {
			return nil, err
		}
		a.temporary = true
		if err = pack(ctx, dirPath, info, a.file, inv); err != nil {
			a.close()
			return nil, err
		}
		if inv != nil {
			a.reused, a.saved = inv.reused, inv.saved
			if inv.complete && inv.hasIndex && inv.matched == len(inv.known) {
				a.unchanged = inv.Base
				return a, nil
			}
		}
	case info.Mode().IsRegular() && dirPath == path:
		lower := strings.ToLower(path)
		if !strings.HasSuffix(lower, ".zip") && !strings.HasSuffix(lower, ".tar.gz") && !strings.HasSuffix(lower, ".tgz") {
			return nil, errors.New("expected a build directory, ZIP or tar.gz archive")
		}
		a.file, err = os.Open(path)
		if err != nil {
			return nil, err
		}
		if err = checkInput(a.file, info); err != nil {
			a.close()
			return nil, err
		}
	default:
		return nil, errors.New("publish a regular archive or a directory without symlinks")
	}
	a.size, err = a.file.Seek(0, io.SeekEnd)
	if err == nil && (a.size < 1 || a.size > maxArchive) {
		err = errors.New("archive must be nonempty and at most 1,100 MiB")
	}
	h := sha256.New()
	if err == nil {
		_, err = io.CopyN(h, contextReader{ctx, io.NewSectionReader(a.file, 0, a.size)}, a.size)
	}
	if err == nil && !a.temporary {
		err = checkInput(a.file, info)
	}
	if err != nil {
		a.close()
		return nil, err
	}
	a.sum = fmt.Sprintf("%x", h.Sum(nil))
	return a, nil
}

// Refuse the whole tree if it looks like a source checkout. A partial
// upload might discard an asset that the previous version relied on.
func sensitive(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	switch name {
	case "id_rsa", "id_ed25519", "id_ecdsa", "node_modules":
		return true
	}
	return (strings.HasPrefix(name, ".") && name != ".well-known") || strings.HasSuffix(name, ".pem") || strings.HasSuffix(name, ".key") || strings.HasSuffix(name, ".p12")
}

func pack(ctx context.Context, dir string, expected fs.FileInfo, dst *os.File, inv *inventory) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	actual, err := root.Stat(".")
	if err != nil {
		return err
	}
	if !os.SameFile(expected, actual) {
		return errors.New("build directory changed during packaging")
	}
	tempInfo, err := dst.Stat()
	if err != nil {
		return err
	}
	sink := &archiveWriter{dst: dst, remaining: maxArchive}
	if inv != nil && inv.Base != "" {
		if _, err = sink.Write([]byte("PHD1" + inv.Base)); err != nil {
			return err
		}
	}
	zw := zip.NewWriter(sink)
	count := 0
	var total int64
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if path == "." {
			return nil
		}
		if sensitive(path) || d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("refusing %q, publish a clean build directory", path)
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || os.SameFile(info, tempInfo) {
			return fmt.Errorf("cannot package %q", path)
		}
		count++
		total += info.Size()
		if count > 50000 || total > 2<<30 {
			return errors.New("build exceeds 50,000 files or 2 GiB")
		}
		in, err := root.Open(filepath.FromSlash(path))
		if err != nil {
			return err
		}
		defer func() { _ = in.Close() }()
		if err = checkInput(in, info); err != nil {
			return err
		}
		matched, err := inv.reference(ctx, zw, path, in, info.Size())
		if err != nil {
			return err
		}
		if matched {
			return checkInput(in, info)
		}
		out, err := zw.Create(path)
		if err != nil {
			return err
		}
		if _, err = io.CopyN(out, contextReader{ctx, in}, info.Size()); err != nil {
			return err
		}
		return checkInput(in, info)
	})
	if err != nil {
		return err
	}
	if count == 0 {
		return errors.New("nothing to publish")
	}
	if inv != nil && count != inv.matched {
		inv.complete = false
	}
	return zw.Close()
}
