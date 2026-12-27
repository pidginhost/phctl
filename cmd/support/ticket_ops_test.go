package support

import (
	"bytes"
	"errors"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pidginhost/phctl/internal/clitest"

	pidginhost "github.com/pidginhost/sdk-go"
)

// form reads a multipart body as sorted "name=value" lines. A file reads as
// "name=filename:content".
func form(t *testing.T, body string) string {
	t.Helper()
	boundary, _, _ := strings.Cut(strings.TrimPrefix(body, "--"), "\r\n")
	r := multipart.NewReader(strings.NewReader(body), boundary)
	var fields []string
	for {
		part, err := r.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("not a form: %v: %q", err, body)
		}
		data, err := io.ReadAll(part)
		if err != nil {
			t.Fatal(err)
		}
		value := string(data)
		if part.FileName() != "" {
			value = part.FileName() + ":" + value
		}
		fields = append(fields, part.FormName()+"="+value)
	}
	slices.Sort(fields)
	return strings.Join(fields, "\n")
}

func TestTicketReplyRequiresConfirmation(t *testing.T) {
	for _, body := range []string{"", "null", `{"message":""}`, `{"message":" "}`} {
		calls, out, _, err := clitest.Run(t, Cmd, "", clitest.Answer(201, body),
			"ticket", "reply", "5", "--message", "Thanks")
		if len(calls) != 1 || err == nil || !strings.Contains(err.Error(), "server returned no") || out != "" {
			t.Errorf("body %q: requests = %d, out = %q, err = %v", body, len(calls), out, err)
		}
	}
}

func TestTicketCreateAndReplyFields(t *testing.T) {
	const thread = `{"id":5,"subject":"Help","department":{"id":1,"title":"Tech"},"priority":"high","status":"new",` +
		`"created":"2026-12-01","updated":"2026-12-01","messages":[`
	const ticket = thread + `]}`
	const message = thread + `{"id":12,"date":"2026-12-01","message":"Hi\nthere","author_name":"Customer",`
	const withFile = message + `"has_attachment":true,"attachment_filename":"log.txt"}]}`
	const saved = message + `"has_attachment":false,"attachment_filename":"log.txt"}]}`
	const renamed = message + `"has_attachment":false,"attachment_filename":"stored.txt"}]}`
	const readable = message + `"has_attachment":true,"attachment_filename":""}]}`
	const blank = message + `"has_attachment":false,"attachment_filename":" \t "}]}`
	const missing = message + `"has_attachment":false,"attachment_filename":""}`
	const withoutFile = missing + `]}`
	const replyOnly = missing + `,{"id":13,"date":"2026-12-02","message":"See attached","author_name":"Support",` +
		`"has_attachment":false,"attachment_filename":"other.txt"}]}`
	const replied = `{"message":"Reply added."}`
	const tickets, reply = "/api/support/tickets/", "/api/support/tickets/5/reply/"
	file := filepath.Join(t.TempDir(), "log.txt")
	if err := os.WriteFile(file, []byte("\x00\xffline 1\r\nline 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const sent = "attachment=log.txt:\x00\xffline 1\r\nline 2\n\n"
	empty := filepath.Join(t.TempDir(), "empty,log.txt")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	create := []string{"ticket", "create", "--subject", "Help", "--department", "1", "--message", "Hi\nthere"}
	answer := []string{"ticket", "reply", "5", "--message", "Thanks"}
	for _, tc := range []struct {
		name, path, reply, form, wantOut, wantErr string
		args                                      []string
		code                                      int
	}{
		{name: "create", args: create, path: tickets, code: 201, reply: ticket, wantOut: "Ticket created (ID: 5",
			form: "department=1\nmessage=Hi\nthere\npriority=low\nsubject=Help"},
		{name: "create with every flag", args: append(slices.Clone(create), "--priority", "high", "--service-id", "42", "--attach", file),
			path: tickets, code: 201, reply: ticket, wantOut: "Ticket created (ID: 5",
			form: sent + "department=1\nmessage=Hi\nthere\npriority=high\nservice_id=42\nsubject=Help"},
		{name: "attachment confirmed", args: append(slices.Clone(create), "--attach", file),
			path: tickets, code: 201, reply: withFile, wantOut: "Ticket created (ID: 5",
			form: sent + "department=1\nmessage=Hi\nthere\npriority=low\nsubject=Help"},
		// The API reports has_attachment false while it cannot reach its file storage.
		{name: "attachment saved but not readable yet", args: append(slices.Clone(create), "--attach", file),
			path: tickets, code: 201, reply: saved, wantOut: "Ticket created (ID: 5",
			form: sent + "department=1\nmessage=Hi\nthere\npriority=low\nsubject=Help"},
		{name: "server renamed attachment", args: append(slices.Clone(create), "--attach", file),
			path: tickets, code: 201, reply: renamed, wantOut: "Ticket created (ID: 5",
			form: sent + "department=1\nmessage=Hi\nthere\npriority=low\nsubject=Help"},
		{name: "readable attachment without name", args: append(slices.Clone(create), "--attach", file),
			path: tickets, code: 201, reply: readable, wantOut: "Ticket created (ID: 5",
			form: sent + "department=1\nmessage=Hi\nthere\npriority=low\nsubject=Help"},
		{name: "blank attachment name", args: append(slices.Clone(create), "--attach", file),
			path: tickets, code: 201, reply: blank, wantErr: "ticket 5 was created without the attachment",
			form: sent + "department=1\nmessage=Hi\nthere\npriority=low\nsubject=Help"},
		{name: "only a reply has an attachment", args: append(slices.Clone(create), "--attach", file),
			path: tickets, code: 201, reply: replyOnly, wantErr: "ticket 5 was created without the attachment",
			form: sent + "department=1\nmessage=Hi\nthere\npriority=low\nsubject=Help"},
		{name: "service refused", args: append(slices.Clone(create), "--priority", "high", "--service-id", "42"),
			path: tickets, code: 400, reply: `{"message":"Invalid service."}`, wantErr: "Invalid service.",
			form: "department=1\nmessage=Hi\nthere\npriority=high\nservice_id=42\nsubject=Help"},
		{name: "created without requested attachment", args: append(slices.Clone(create), "--attach", file),
			path: tickets, code: 201, reply: withoutFile, wantErr: "ticket 5 was created without the attachment",
			form: sent + "department=1\nmessage=Hi\nthere\npriority=low\nsubject=Help"},
		{name: "create refused", args: append(slices.Clone(create), "--attach", file), path: tickets, code: 400,
			reply: `{"attachment":["File type not allowed."]}`, wantErr: "File type not allowed.",
			form: sent + "department=1\nmessage=Hi\nthere\npriority=low\nsubject=Help"},
		{name: "reply", args: answer, path: reply, code: 201, reply: replied, wantOut: "Reply sent to ticket 5.", form: "message=Thanks"},
		{name: "reply with a file", args: append(slices.Clone(answer), "--attach", file), path: reply, code: 201, reply: replied,
			wantOut: "Reply sent to ticket 5.", form: sent + "message=Thanks"},
		{name: "empty file", args: append(slices.Clone(answer), "--attach", empty), path: reply, code: 400,
			reply: `{"attachment":["Empty file."]}`, wantErr: "Empty file.", form: "attachment=empty,log.txt:\nmessage=Thanks"},
		{name: "missing reply confirmation", args: append(slices.Clone(answer), "--attach", file), path: reply, code: 201,
			reply: "null", wantErr: "server returned no", form: sent + "message=Thanks"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, out, _, err := clitest.Run(t, Cmd, "", clitest.Answer(tc.code, tc.reply), tc.args...)
			if len(calls) != 1 || calls[0].Method != "POST" || calls[0].Path != tc.path {
				t.Fatalf("requests = %+v, err = %v", calls, err)
			}
			if got := form(t, calls[0].Body); got != tc.form {
				t.Errorf("form = %q, want %q", got, tc.form)
			}
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || out != "" {
					t.Fatalf("err = %v, out = %q", err, out)
				}
				return
			}
			if err != nil || !strings.Contains(out, tc.wantOut) {
				t.Fatalf("err = %v, out = %q", err, out)
			}
		})
	}
	// A ticket must not go out without the file the user asked to send.
	for _, args := range [][]string{create, answer} {
		clitest.Refused(t, Cmd, append(slices.Clone(args), "--attach", empty, "--attach", file), "only one")
		clitest.Refused(t, Cmd, append(slices.Clone(args), "--attach", os.DevNull), "regular file")
		calls, out, _, err := clitest.Run(t, Cmd, "", clitest.Answer(200, "{}"), append(slices.Clone(args), "--attach", file+".missing")...)
		if len(calls) != 0 || out != "" || !errors.Is(err, os.ErrNotExist) {
			t.Errorf("missing attachment: requests = %d, out = %q, err = %v", len(calls), out, err)
		}
		clitest.Refused(t, Cmd, append(slices.Clone(args), "--attach", filepath.Dir(file)), "is a directory")
		clitest.Refused(t, Cmd, append(slices.Clone(args), "--attach", ""), "reading attachment")
	}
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
