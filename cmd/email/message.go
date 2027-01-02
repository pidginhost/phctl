package email

import (
	"errors"
	"fmt"
	"io"
	"strconv"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var messageCmd = &cobra.Command{
	Use:     "message",
	Aliases: []string{"messages"},
	Short:   "Look up sent messages",
	Args:    cobra.NoArgs,
}

// The largest page the API gives.
const messagesPerPage = 200

// A reply from the recipient's mail server can include line breaks and terminal
// controls. Quote those in human-readable output only.
func mailText(s string) string {
	for _, r := range s {
		if !strconv.IsPrint(r) {
			return strconv.Quote(s)
		}
	}
	return s
}

var messageListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the messages of an email service, latest first",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		service, _ := cmd.Flags().GetInt32("service")
		limit, _ := cmd.Flags().GetInt("limit")
		recipient := given(cmd, "recipient", cmd.Flags().GetString)
		if limit < 0 {
			return errors.New("--limit cannot be negative")
		}
		api, err := newAPI()
		if err != nil {
			return err
		}
		seen := 0
		messages, err := cmdutil.FetchAll(func(page int32) ([]pidginhost.EmailMessageSummary, bool, error) {
			req := api.EmailServicesMessagesRetrieve(cmd.Context(), service).Page(page).PerPage(messagesPerPage)
			if recipient != nil {
				req = req.Recipient(*recipient)
			}
			resp, _, err := req.Execute()
			if err != nil {
				return nil, false, err
			}
			if resp == nil {
				return nil, false, errors.New("server returned no response page")
			}
			seen += len(resp.Results)
			more := len(resp.Results) > 0 && page*messagesPerPage < resp.Count
			return resp.Results, more && (limit == 0 || seen < limit), nil
		})
		if err != nil {
			return cmdutil.APIError("listing email messages", err)
		}
		if limit > 0 && len(messages) > limit {
			messages = messages[:limit]
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), messages, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID", "RECIPIENT", "STATUS", "LAST EVENT", "REASON")
			for _, m := range messages {
				output.PrintRow(tw, mailText(m.MessageId), mailText(m.Recipient), m.Status, m.LastEventAt, mailText(m.Reason))
			}
			tw.Flush()
		})
	},
}

var messageGetCmd = &cobra.Command{
	Use:   "get <message-id>",
	Short: "Show what happened to a message",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		api, err := newAPI()
		if err != nil {
			return err
		}
		m, _, err := api.EmailMessagesRetrieve(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("getting email message", err)
		}
		if m == nil {
			return fmt.Errorf("getting email message %s: server returned no message", args[0])
		}
		if m.MessageId != args[0] {
			return fmt.Errorf("getting email message %q: server returned message %q", args[0], m.MessageId)
		}
		return output.Print(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), m, func(w io.Writer) {
			tw := output.NewTabWriter(w)
			output.PrintRow(tw, "ID:", mailText(m.MessageId))
			output.PrintRow(tw, "Recipient:", mailText(m.Recipient))
			output.PrintRow(tw, "Status:", m.Status)
			output.PrintRow(tw, "Reason:", mailText(m.Reason))
			tw.Flush()
			fmt.Fprintln(w)
			tw = output.NewTabWriter(w)
			output.PrintRow(tw, "TIME", "STATUS", "BOUNCE", "CODE", "RESPONSE")
			for _, e := range m.Events {
				output.PrintRow(tw, e.Time, e.Status, mailText(e.BounceType), output.Pstr(e.ResponseCode.Get()), mailText(e.ResponseText))
			}
			tw.Flush()
		})
	},
}

func init() {
	messageListCmd.Flags().Int32("service", 0, "Email service ID (required)")
	messageListCmd.Flags().Int("limit", 0, "Show only the latest messages, up to this many (0 for all)")
	messageListCmd.Flags().String("recipient", "", "Only recipients whose address contains this text")
	_ = messageListCmd.MarkFlagRequired("service")

	messageCmd.AddCommand(messageListCmd)
	messageCmd.AddCommand(messageGetCmd)
}
