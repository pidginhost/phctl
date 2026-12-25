package support

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"

	pidginhost "github.com/pidginhost/sdk-go"
)

func TestTicketCreateOptionalFields(t *testing.T) {
	const path = "/api/support/tickets/"
	const ticket = `{"id":5,"subject":"Help","department":{"id":1,"title":"Tech"},"priority":"high","status":"new",` +
		`"created":"2026-12-01","updated":"2026-12-01","messages":[]}`
	base := []string{"ticket", "create", "--subject", "Help", "--department", "1", "--message", "Hi"}
	with := append(append([]string{}, base...), "--priority", "high", "--service-id", "42")
	full := clitest.Call{Method: "POST", Path: path, Body: `{"department":1,"message":"Hi","priority":"high","service_id":42,"subject":"Help"}`}
	clitest.RunCases(t, Cmd, []clitest.Case{
		{Name: "without them", Args: base, Code: 201, Reply: ticket, WantOut: []string{"Ticket created (ID: 5"},
			Want: clitest.Call{Method: "POST", Path: path, Body: `{"department":1,"message":"Hi","priority":"low","subject":"Help"}`}},
		{Name: "with them", Args: with, Code: 201, Reply: ticket, Want: full, WantOut: []string{"Ticket created (ID: 5"}},
		{Name: "refused", Args: with, Code: 400, Reply: `{"message":"Invalid service."}`, Want: full, WantErr: "Invalid service."},
	})
}

// The download needs a message ID, so the thread has to show it.
func TestPrintTicketMessagesShowsDownloadableMessageID(t *testing.T) {
	var out bytes.Buffer
	printTicketMessages(&out, []pidginhost.TicketMessage{{Id: 12, HasAttachment: true, AttachmentFilename: "log.txt"}})
	if !strings.Contains(out.String(), "Attachment: log.txt (message ID 12)\n") {
		t.Errorf("output = %q", out.String())
	}
}

func TestTicketAttachment(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	want := clitest.Call{Method: "GET", Path: "/api/support/tickets/5/messages/12/attachment/"}
	for _, tc := range []struct {
		name, reply, wantErr string
		code                 int
	}{
		{name: "saved", code: 200, reply: "\x00\xffbinary"},
		{name: "empty", code: 200, wantErr: "empty"},
		{name: "refused", code: 404, reply: `{"detail":"Attachment not found."}`, wantErr: "Attachment not found."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "log.bin")
			calls, out, _, err := clitest.Run(t, Cmd, "", clitest.Answer(tc.code, tc.reply), "ticket", "attachment", "5", "12", "--file", path)
			if len(calls) != 1 || calls[0] != want {
				t.Fatalf("requests = %+v", calls)
			}
			if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "HttpClientFile*")); len(left) != 0 {
				t.Errorf("temp files left behind: %v", left)
			}
			data, readErr := os.ReadFile(path)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || readErr == nil {
					t.Fatalf("err = %v, file err = %v", err, readErr)
				}
				return
			}
			if err != nil || string(data) != tc.reply || out != "Attachment saved to "+path+".\n" {
				t.Fatalf("err = %v, file = %q, out = %q", err, data, out)
			}
			if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
				t.Errorf("mode = %v", info.Mode())
			}
		})
	}
	clitest.Refused(t, Cmd, []string{"ticket", "attachment", "5", "12"}, "required flag")
}
