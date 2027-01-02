package email

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/config"
	"github.com/pidginhost/phctl/internal/output"
)

const apiKeyEnv = "PIDGINHOST_EMAIL_API_KEY"

// sendKey returns the email API key. It is never a flag value: other users of
// the machine can read a command line.
func sendKey(cmd *cobra.Command) (string, error) {
	if fromStdin, _ := cmd.Flags().GetBool("api-key-stdin"); fromStdin {
		data, err := io.ReadAll(cmd.InOrStdin())
		if err != nil {
			return "", fmt.Errorf("reading the email API key from stdin: %w", err)
		}
		key := strings.TrimSpace(string(data))
		if key == "" {
			return "", errors.New("no email API key on stdin")
		}
		return key, nil
	}
	key := strings.TrimSpace(os.Getenv(apiKeyEnv))
	if key == "" {
		return "", fmt.Errorf("no email API key: set %s or pass --api-key-stdin. Create a key with 'phctl email api-credential create'", apiKeyEnv)
	}
	return key, nil
}

// messageBody returns a body given as --<name> or --<name>-file.
func messageBody(cmd *cobra.Command, name string) (*string, error) {
	path := given(cmd, name+"-file", cmd.Flags().GetString)
	if path == nil {
		return given(cmd, name, cmd.Flags().GetString), nil
	}
	var data []byte
	var err error
	if *path == "-" {
		data, err = io.ReadAll(cmd.InOrStdin())
	} else {
		data, err = os.ReadFile(*path)
	}
	if err != nil {
		return nil, fmt.Errorf("reading --%s-file: %w", name, err)
	}
	body := string(data)
	return &body, nil
}

func messageHeaders(lines []string) (*map[string]string, error) {
	if len(lines) == 0 {
		return nil, nil
	}
	headers := map[string]string{}
	seen := map[string]bool{}
	for _, line := range lines {
		name, value, ok := strings.Cut(line, ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("invalid --header %q: use \"Name: value\"", line)
		}
		key := textproto.CanonicalMIMEHeaderKey(name)
		if seen[key] {
			return nil, fmt.Errorf("--header %s is given twice, the API takes one value per header", name)
		}
		seen[key] = true
		headers[name] = strings.TrimSpace(value)
	}
	return &headers, nil
}

func attachments(paths []string) ([]pidginhost.AttachmentRequest, error) {
	var files []pidginhost.AttachmentRequest
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading attachment: %w", err)
		}
		contentType := mime.TypeByExtension(filepath.Ext(path))
		if contentType == "" {
			contentType = http.DetectContentType(data)
		}
		files = append(files, *pidginhost.NewAttachmentRequest(filepath.Base(path), contentType,
			base64.StdEncoding.EncodeToString(data)))
	}
	return files, nil
}

var sendCmd = &cobra.Command{
	Use:   "send",
	Short: "Send an email",
	Long: `Send an email from a verified sending domain.

This command does not use your account token. It needs a key of the email
service, from 'phctl email api-credential create', in the environment variable
` + apiKeyEnv + ` or on stdin with --api-key-stdin.`,
	Example: `  phctl email send --from news@example.com --to you@example.com \
    --subject "Hello" --text-file body.txt --html-file body.html --attach report.pdf`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		flags := cmd.Flags()
		readers := 0
		for _, name := range []string{"text-file", "html-file"} {
			if path, _ := flags.GetString(name); path == "-" {
				readers++
			}
		}
		if fromStdin, _ := flags.GetBool("api-key-stdin"); fromStdin {
			readers++
		}
		if readers > 1 {
			return errors.New("only one of --text-file, --html-file and --api-key-stdin can read stdin")
		}

		text, err := messageBody(cmd, "text")
		if err != nil {
			return err
		}
		html, err := messageBody(cmd, "html")
		if err != nil {
			return err
		}
		if (text == nil || *text == "") && (html == nil || *html == "") {
			return errors.New("the message is empty: pass --text, --text-file, --html or --html-file")
		}
		lines, _ := flags.GetStringArray("header")
		headers, err := messageHeaders(lines)
		if err != nil {
			return err
		}
		paths, _ := flags.GetStringArray("attach")
		files, err := attachments(paths)
		if err != nil {
			return err
		}
		body := pidginhost.SendRequest{
			PlainBody:   text,
			HtmlBody:    html,
			Headers:     headers,
			Attachments: files,
			ReplyTo:     given(cmd, "reply-to", flags.GetString),
			TrackOpens:  given(cmd, "track-opens", flags.GetBool),
			TrackClicks: given(cmd, "track-clicks", flags.GetBool),
		}
		body.FromAddress, _ = flags.GetString("from")
		body.Subject, _ = flags.GetString("subject")
		body.To, _ = flags.GetStringSlice("to")
		if cc := given(cmd, "cc", flags.GetStringSlice); cc != nil {
			body.Cc = *cc
		}
		if bcc := given(cmd, "bcc", flags.GetStringSlice); bcc != nil {
			body.Bcc = *bcc
		}

		key, err := sendKey(cmd)
		if err != nil {
			return err
		}
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}
		// The send route takes "Bearer <email key>" and refuses the account token.
		c := pidginhost.New("", cfg.APIURL)
		c.GetConfig().DefaultHeader["Authorization"] = "Bearer " + key
		sent, _, err := c.EmailAPI.EmailSendCreate(cmd.Context()).SendRequest(body).Execute()
		if err != nil {
			return cmdutil.APIError("sending email", err)
		}
		if sent == nil {
			return fmt.Errorf("sending email: server returned no result")
		}
		if err := output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), sent,
			"Email %s (message ID: %s).\n", sent.Status, sent.MessageId); err != nil {
			return err
		}
		var unconfirmed []string
		for _, m := range sent.Messages {
			if m.Status != pidginhost.SENTMESSAGESTATUSENUM_QUEUED {
				unconfirmed = append(unconfirmed, fmt.Sprintf("%s (%s)", m.Address, m.Status))
			}
		}
		if unconfirmed != nil {
			return fmt.Errorf("sending email: not confirmed for %s; see 'email message list' before you send it again",
				strings.Join(unconfirmed, ", "))
		}
		return nil
	},
}

func init() {
	sendCmd.Flags().String("from", "", "Sender address, on a verified sending domain (required)")
	sendCmd.Flags().StringSlice("to", nil, "Recipient, repeatable or comma-separated (required)")
	sendCmd.Flags().StringSlice("cc", nil, "Copy recipient, repeatable or comma-separated")
	sendCmd.Flags().StringSlice("bcc", nil, "Hidden copy recipient, repeatable or comma-separated")
	sendCmd.Flags().String("reply-to", "", "Address that replies go to")
	sendCmd.Flags().String("subject", "", "Subject (required)")
	sendCmd.Flags().String("text", "", "Plain text body")
	sendCmd.Flags().String("text-file", "", "File with the plain text body ('-' for stdin)")
	sendCmd.Flags().String("html", "", "HTML body")
	sendCmd.Flags().String("html-file", "", "File with the HTML body ('-' for stdin)")
	sendCmd.Flags().StringArray("header", nil, "Extra header as \"Name: value\", repeatable")
	sendCmd.Flags().Bool("track-opens", false, "Track opens")
	sendCmd.Flags().Bool("track-clicks", false, "Track clicks")
	sendCmd.Flags().StringArray("attach", nil, "File to attach, repeatable")
	sendCmd.Flags().Bool("api-key-stdin", false, "Read the email API key from stdin")
	sendCmd.MarkFlagsMutuallyExclusive("text", "text-file")
	sendCmd.MarkFlagsMutuallyExclusive("html", "html-file")
	for _, name := range []string{"from", "to", "subject"} {
		_ = sendCmd.MarkFlagRequired(name)
	}
}
