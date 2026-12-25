package support

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
)

var ticketAttachmentCmd = &cobra.Command{
	Use:   "attachment <ticket-id> <message-id>",
	Short: "Download the file attached to a ticket message",
	Long: "Download the file attached to a ticket message. \"phctl support ticket get\" shows\n" +
		"the message ID next to each file.",
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		path, _ := cmd.Flags().GetString("file")
		c, err := client.New()
		if err != nil {
			return err
		}
		f, _, err := c.SupportAPI.SupportTicketsMessagesAttachmentRetrieve(cmd.Context(), args[0], args[1]).Execute()
		if err != nil {
			return cmdutil.APIError("downloading attachment", err)
		}
		if f == nil {
			return fmt.Errorf("downloading attachment of message %s: server returned an empty file", args[1])
		}
		data, readErr := cmdutil.ReadDownload(f)
		if readErr != nil {
			return fmt.Errorf("reading downloaded attachment: %w", readErr)
		}
		if err := cmdutil.WriteAtomic(path, data, 0o600); err != nil {
			return fmt.Errorf("saving attachment: %w", err)
		}
		cmd.Printf("Attachment saved to %s.\n", path)
		return nil
	},
}

func init() {
	ticketAttachmentCmd.Flags().String("file", "", "Path to write the attachment to; an existing file is replaced (required)")
	ticketAttachmentCmd.MarkFlagRequired("file")
	ticketCmd.AddCommand(ticketAttachmentCmd)
}
