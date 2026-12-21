package static

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
)

type inventoryResponse struct {
	Format   string  `json:"format"`
	Base     *string `json:"base"`
	Hashes   []byte  `json:"hashes"`
	Complete bool    `json:"complete"`
}

type inventory struct {
	Base     string
	known    map[[sha256.Size]byte]bool
	complete bool
	matched  int
	hasIndex bool
	reused   int
	saved    int64
}

func (c target) inventory(ctx context.Context) (*inventory, error) {
	var resp inventoryResponse
	if _, err := c.request(ctx, http.MethodPost, c.path("/inventory"), nil, "", &resp); err != nil {
		return nil, fmt.Errorf("read site inventory: %w", err)
	}
	if resp.Format != "phd1" || resp.Base == nil || resp.Hashes == nil ||
		(resp.Complete && len(resp.Hashes) == 0) ||
		len(resp.Hashes)%sha256.Size != 0 || len(resp.Hashes) > 50000*sha256.Size {
		return nil, errors.New("invalid or unsupported site inventory")
	}
	base := *resp.Base
	if (base == "" && len(resp.Hashes) != 0) ||
		(base != "" && (!validID.MatchString(base) || base == "00000000-0000-0000-0000-000000000000")) {
		return nil, errors.New("invalid inventory release")
	}
	inv := &inventory{Base: base, complete: resp.Complete, known: make(map[[sha256.Size]byte]bool, len(resp.Hashes)/sha256.Size)}
	for len(resp.Hashes) > 0 {
		key := [sha256.Size]byte(resp.Hashes)
		if inv.known[key] {
			return nil, errors.New("duplicate file in site inventory")
		}
		inv.known[key] = true
		resp.Hashes = resp.Hashes[sha256.Size:]
	}
	return inv, nil
}

// A reference is only an optimization. The receiver verifies the full path
// and digest against the pinned version before switching the site.
func (inv *inventory) reference(ctx context.Context, zw *zip.Writer, name string, in *os.File, size int64) (bool, error) {
	if inv == nil || len(inv.known) == 0 {
		return false, nil
	}
	h := sha256.New()
	h.Write([]byte(name + "\x00"))
	if _, err := io.CopyN(h, contextReader{ctx, io.NewSectionReader(in, 0, size)}, size); err != nil {
		return false, err
	}
	digest := [sha256.Size]byte(h.Sum(nil))
	if !inv.known[digest] {
		return false, nil
	}
	inv.matched++
	if name == "index.html" {
		inv.hasIndex = true
	}
	// Keep routing rules literal even when their digest matches.
	if path.Base(name) == "pidgin.toml" || size == 0 {
		return false, nil
	}
	if _, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Comment: fmt.Sprintf("%x:%d", digest, size)}); err != nil {
		return false, err
	}
	inv.reused++
	inv.saved += size
	return true, nil
}
