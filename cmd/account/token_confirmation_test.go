package account

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"
)

func TestTokenCreateRequiresUsableKey(t *testing.T) {
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "no key", Args: []string{"api-token", "create", "--name", "ci"}, Code: 201,
			Want:  clitest.Call{Method: "POST", Path: "/api/account/api-tokens/", Body: `{"name":"ci"}`},
			Reply: `{"id":9,"name":"ci","scope":"read_only","key":null,"created":"2026-12-01T00:00:00Z"}`, WantErr: "no token"},
	})
}

type failedOutput struct{}

func (failedOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestTokenOutputFailure(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		_, _ = io.WriteString(w, `{"id":9,"name":"ci","scope":"read_only","key":"example-marker","created":"2026-12-01T00:00:00Z"}`)
	}))
	defer s.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PIDGINHOST_API_URL", s.URL)
	t.Setenv("PIDGINHOST_API_TOKEN", "test-token")
	cmd, _ := newAccountTestCommand(t, "table")
	cmd.SetOut(failedOutput{})
	if err := apiTokenCreateCmd.RunE(cmd, nil); err == nil || !strings.Contains(err.Error(), "not shown again") || strings.Contains(err.Error(), "example-marker") {
		t.Fatal("expected a safe warning that the token was created but could not be printed")
	}
}
