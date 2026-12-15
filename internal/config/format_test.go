package config

import (
	"os"
	"testing"
)

// People with one account must not see any change in their config file.
const singleConnectionFile = "auth_token: tok\napi_url: \"\"\noutput: \"\"\n"

func TestSingleConnectionFileIsUnchanged(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := Save(&Config{AuthToken: "tok"}); err != nil {
		t.Fatal(err)
	}
	path, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != singleConnectionFile {
		t.Errorf("config file = %q, want %q", data, singleConnectionFile)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("mode = %o, want 600", info.Mode().Perm())
	}
}
