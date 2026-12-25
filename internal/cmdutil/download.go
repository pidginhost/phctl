package cmdutil

import (
	"io"
	"os"
)

// ReadDownload reads and removes the temp file the SDK decodes a binary body into.
func ReadDownload(f *os.File) ([]byte, error) {
	data, err := io.ReadAll(f)
	_ = f.Close()
	_ = os.Remove(f.Name())
	return data, err
}
