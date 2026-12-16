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

const maxArchive = 512 << 20

type archive struct {
	file      *os.File
	temporary bool
	size      int64
	sum       string
}

func (a *archive) close() {
	_ = a.file.Close()
	if a.temporary {
		_ = os.Remove(a.file.Name())
	}
}

func prepare(ctx context.Context, path string) (*archive, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	a := &archive{}
	switch {
	case info.IsDir():
		a.file, err = os.CreateTemp("", "phctl-static-*.zip")
		if err != nil {
			return nil, err
		}
		a.temporary = true
		if err = pack(ctx, path, a.file); err != nil {
			a.close()
			return nil, err
		}
	case info.Mode().IsRegular():
		lower := strings.ToLower(path)
		if !strings.HasSuffix(lower, ".zip") && !strings.HasSuffix(lower, ".tar.gz") && !strings.HasSuffix(lower, ".tgz") {
			return nil, errors.New("expected a build directory, ZIP or tar.gz archive")
		}
		a.file, err = os.Open(path)
		if err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("publish a regular archive or a directory without symlinks")
	}
	a.size, err = a.file.Seek(0, io.SeekEnd)
	if err == nil && (a.size < 1 || a.size > maxArchive) {
		err = errors.New("archive must be nonempty and at most 512 MiB")
	}
	h := sha256.New()
	if err == nil {
		_, err = io.Copy(h, io.NewSectionReader(a.file, 0, a.size))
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

func pack(ctx context.Context, dir string, dst *os.File) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	tempInfo, err := dst.Stat()
	if err != nil {
		return err
	}
	zw := zip.NewWriter(dst)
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
		out, err := zw.Create(path)
		if err != nil {
			return err
		}
		if _, err = io.CopyN(out, in, info.Size()); err != nil {
			return err
		}
		if n, err := dst.Seek(0, io.SeekCurrent); err != nil {
			return err
		} else if n > maxArchive {
			return errors.New("compressed build exceeds 512 MiB")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if count == 0 {
		return errors.New("nothing to publish")
	}
	return zw.Close()
}
