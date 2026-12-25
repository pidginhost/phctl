package email

import (
	"errors"
	"fmt"
	"io"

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

var messageListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the messages of an email service, latest first",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		service, _ := cmd.Flags().GetInt32("service")
		limit, _ := cmd.Flags().GetInt("limit")
		if limit < 0 {
			return errors.New("--limit cannot be negative")
		}
		api, err := newAPI()
		if err != nil {
			return err
		}
		seen := 0
		messages, err := cmdutil.FetchAll(func(page int32) ([]pidginhost.EmailMessageSummary, bool, error) {
			resp, _, err := api.EmailServicesMessagesRetrieve(cmd.Context(), service).Page(page).PerPage(messagesPerPage).Execute()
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
			output.PrintRow(tw, "ID", "STATUS", "LAST EVENT")
			for _, m := range messages {
				output.PrintRow(tw, m.MessageId, m.Status, m.LastEventAt)
			}
			tw.Flush()
		})
	},
}

var messageGetCmd = &cobra.Command{
	Use:   "get <message-id>",
	Short: "Get a message as JSON",
	Long: `Get a message as JSON.

Take the ID from 'email message list'. The ID that 'email send' prints is a
different one and is not found here.`,
	Args: cobra.ExactArgs(1),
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
		// The API passes on the mail server's answer, refusals included, as a 200.
		if status, ok := m["status"]; ok && status != "success" {
			return fmt.Errorf("getting email message %s: mail server answered %v: %v", args[0], status, m["data"])
		}
		// The schema names no fields, so there are no columns to print.
		format := cmdutil.OutputFormat(cmd)
		if format == output.FormatTable {
			format = output.FormatJSON
		}
		return output.Print(cmd.OutOrStdout(), format, m, nil)
	},
}

func init() {
	messageListCmd.Flags().Int32("service", 0, "Email service ID (required)")
	messageListCmd.Flags().Int("limit", 0, "Show only the latest messages, up to this many (0 for all)")
	_ = messageListCmd.MarkFlagRequired("service")

	messageCmd.AddCommand(messageListCmd)
	messageCmd.AddCommand(messageGetCmd)
}
