package static

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type failedOutput struct{}

func (failedOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestTokenOutputFailure(t *testing.T) {
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(201)
		_, _ = io.WriteString(w, `{"id":"tok_1","name":"CI","value":"example-marker","deploy_url":"https://example.com/deploys"}`)
	}))
	defer s.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_URL", s.URL)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	cmd := newCommand(s.Client(), time.Millisecond)
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	cmd.SetOut(failedOutput{})
	cmd.SetArgs([]string{"create-token", "CI", "--expires-on", "2027-01-31", "--site", "demo.example", "--service", "7"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "not shown again") || strings.Contains(err.Error(), "example-marker") {
		t.Fatal("expected a safe warning that the token was created but could not be printed")
	}
}
