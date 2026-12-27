package support

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"syscall"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/output"
)

var Cmd = &cobra.Command{
	Use:   "support",
	Short: "Manage support tickets and departments",
	Long:  "Manage customer support resources, including tickets (open, reply, close) and the list of available departments.",
	Args:  cobra.NoArgs,
}

// --- Departments ---

var departmentCmd = &cobra.Command{
	Use:   "department",
	Short: "List support departments",
	Args:  cobra.NoArgs,
}

var departmentListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all support departments",
	Args:  cobra.NoArgs,
	RunE:  runDepartmentList,
}

// --- Tickets ---

var ticketCmd = &cobra.Command{
	Use:   "ticket",
	Short: "Manage support tickets",
	Args:  cobra.NoArgs,
}

var ticketListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all tickets",
	Args:  cobra.NoArgs,
	RunE:  runTicketList,
}

var ticketGetCmd = &cobra.Command{
	Use:   "get <id>",
	Short: "Get ticket details",
	Args:  cobra.ExactArgs(1),
	RunE:  runTicketGet,
}

var (
	ticketCreateSubject string
	ticketCreateDept    int32
	ticketCreateMessage string
	ticketCreateFiles   []string
)

var ticketCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a support ticket",
	Args:  cobra.NoArgs,
	RunE:  runTicketCreate,
}

var (
	ticketReplyMessage string
	ticketReplyFiles   []string
)

var ticketReplyCmd = &cobra.Command{
	Use:   "reply <id>",
	Short: "Reply to a ticket",
	Args:  cobra.ExactArgs(1),
	RunE:  runTicketReply,
}

var ticketCloseCmd = &cobra.Command{
	Use:   "close <id>",
	Short: "Close a ticket",
	Args:  cobra.ExactArgs(1),
	RunE:  runTicketClose,
}

var ticketReopenCmd = &cobra.Command{
	Use:   "reopen <id>",
	Short: "Reopen a ticket",
	Args:  cobra.ExactArgs(1),
	RunE:  runTicketReopen,
}

func runDepartmentList(cmd *cobra.Command, args []string) error {
	c, err := client.New()
	if err != nil {
		return err
	}
	depts, _, err := c.SupportAPI.SupportDepartmentsList(cmd.Context()).Execute()
	if err != nil {
		return cmdutil.APIError("listing departments", err)
	}
	format := cmdutil.OutputFormat(cmd)
	return output.Print(cmd.OutOrStdout(), format, depts, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "ID", "TITLE")
		for _, d := range depts {
			output.PrintRow(tw, d.Id, d.Title)
		}
		tw.Flush()
	})
}

func runTicketList(cmd *cobra.Command, args []string) error {
	c, err := client.New()
	if err != nil {
		return err
	}
	tickets, err := cmdutil.FetchAll(func(page int32) ([]pidginhost.TicketList, bool, error) {
		resp, _, err := c.SupportAPI.SupportTicketsList(cmd.Context()).Page(page).Execute()
		if err != nil {
			return nil, false, err
		}
		if resp == nil {
			return nil, false, fmt.Errorf("server returned no response page")
		}
		return resp.Results, resp.Next.Get() != nil, nil
	})
	if err != nil {
		return cmdutil.APIError("listing tickets", err)
	}
	format := cmdutil.OutputFormat(cmd)
	return output.Print(cmd.OutOrStdout(), format, tickets, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "ID", "SUBJECT", "DEPARTMENT", "STATUS", "CREATED")
		for _, t := range tickets {
			output.PrintRow(tw, t.Id, t.Subject, t.Department, t.Status, t.Created)
		}
		tw.Flush()
	})
}

// printTicketMessages renders the ticket thread. The API used to return this
// as one preformatted blob; it is now a list, so each message gets its author
// and date instead of running together.
func printTicketMessages(w io.Writer, messages []pidginhost.TicketMessage) {
	if len(messages) == 0 {
		return
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Messages:")
	for _, m := range messages {
		fmt.Fprintf(w, "\n[%s] %s\n", m.Date, m.AuthorName)
		fmt.Fprintln(w, m.Message)
		if m.AttachmentFilename != "" {
			fmt.Fprintf(w, "Attachment: %s", m.AttachmentFilename)
			if m.HasAttachment {
				fmt.Fprintf(w, " (message ID %d)", m.Id)
			}
			fmt.Fprintln(w)
		}
	}
}

func runTicketGet(cmd *cobra.Command, args []string) error {
	c, err := client.New()
	if err != nil {
		return err
	}
	t, _, err := c.SupportAPI.SupportTicketsRetrieve(cmd.Context(), args[0]).Execute()
	if err != nil {
		return cmdutil.APIError("getting ticket", err)
	}
	if t == nil {
		return fmt.Errorf("getting ticket: server returned no response")
	}
	format := cmdutil.OutputFormat(cmd)
	return output.Print(cmd.OutOrStdout(), format, t, func(w io.Writer) {
		tw := output.NewTabWriter(w)
		output.PrintRow(tw, "ID:", t.Id)
		output.PrintRow(tw, "Subject:", t.Subject)
		output.PrintRow(tw, "Department:", t.Department.Title)
		output.PrintRow(tw, "Priority:", t.Priority)
		output.PrintRow(tw, "Status:", t.Status)
		output.PrintRow(tw, "Created:", t.Created)
		output.PrintRow(tw, "Updated:", t.Updated)
		tw.Flush()
		printTicketMessages(w, t.Messages)
	})
}

// The SDK reads the entire file before sending the request. Open without
// waiting for a FIFO writer and check the opened file before handing it over.
func openAttachment(paths []string) (*os.File, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	if len(paths) > 1 {
		return nil, fmt.Errorf("only one --attach is allowed per ticket or reply")
	}
	file, err := os.OpenFile(paths[0], os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("reading attachment: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("reading attachment: %w", err)
	}
	if !info.Mode().IsRegular() {
		_ = file.Close()
		if info.IsDir() {
			return nil, fmt.Errorf("reading attachment: %q is a directory", paths[0])
		}
		return nil, fmt.Errorf("reading attachment: %q is not a regular file", paths[0])
	}
	return file, nil
}

func runTicketCreate(cmd *cobra.Command, args []string) error {
	c, err := client.New()
	if err != nil {
		return err
	}
	file, err := openAttachment(ticketCreateFiles)
	if err != nil {
		return err
	}
	if file != nil {
		defer func() { _ = file.Close() }()
	}
	priority, _ := cmd.Flags().GetString("priority")
	req := c.SupportAPI.SupportTicketsCreate(cmd.Context()).
		Subject(ticketCreateSubject).Department(ticketCreateDept).Message(ticketCreateMessage).
		Priority(pidginhost.TicketCreatePriorityEnum(priority)).Attachment(file)
	if cmd.Flags().Changed("service-id") {
		v, _ := cmd.Flags().GetInt32("service-id")
		req = req.ServiceId(v)
	}
	resp, _, err := req.Execute()
	if err != nil {
		return cmdutil.APIError("creating ticket", err)
	}
	if resp == nil {
		return fmt.Errorf("creating ticket: server returned no response")
	}
	// Some responses omit the thread. When present, it records whether the
	// file was saved. Include the ticket ID so the user can follow up.
	if file != nil && len(resp.Messages) > 0 {
		if !slices.ContainsFunc(resp.Messages, func(m pidginhost.TicketMessage) bool { return m.HasAttachment }) {
			return fmt.Errorf("ticket %d was created without the attachment", resp.Id)
		}
	}
	return output.Result(cmd.OutOrStdout(), cmdutil.OutputFormat(cmd), resp,
		"Ticket created (ID: %d, Subject: %s)\n", resp.Id, resp.Subject)
}

func runTicketReply(cmd *cobra.Command, args []string) error {
	c, err := client.New()
	if err != nil {
		return err
	}
	file, err := openAttachment(ticketReplyFiles)
	if err != nil {
		return err
	}
	if file != nil {
		defer func() { _ = file.Close() }()
	}
	resp, _, err := c.SupportAPI.SupportTicketsReplyCreate(cmd.Context(), args[0]).
		Message(ticketReplyMessage).Attachment(file).Execute()
	if err != nil {
		return cmdutil.APIError("replying to ticket", err)
	}
	if resp == nil || strings.TrimSpace(resp.Message) == "" {
		return fmt.Errorf("replying to ticket %s: server returned no confirmation", args[0])
	}
	cmd.Printf("Reply sent to ticket %s.\n", args[0])
	return nil
}

func runTicketClose(cmd *cobra.Command, args []string) error {
	c, err := client.New()
	if err != nil {
		return err
	}
	_, _, err = c.SupportAPI.SupportTicketsCloseCreate(cmd.Context(), args[0]).Execute()
	if err != nil {
		return cmdutil.APIError("closing ticket", err)
	}
	cmd.Printf("Ticket %s closed.\n", args[0])
	return nil
}

func runTicketReopen(cmd *cobra.Command, args []string) error {
	c, err := client.New()
	if err != nil {
		return err
	}
	_, _, err = c.SupportAPI.SupportTicketsReopenCreate(cmd.Context(), args[0]).Execute()
	if err != nil {
		return cmdutil.APIError("reopening ticket", err)
	}
	cmd.Printf("Ticket %s reopened.\n", args[0])
	return nil
}

func init() {
	ticketCreateCmd.Flags().StringVar(&ticketCreateSubject, "subject", "", "Ticket subject (required)")
	ticketCreateCmd.Flags().Int32Var(&ticketCreateDept, "department", 0, "Department ID (required)")
	ticketCreateCmd.Flags().StringVar(&ticketCreateMessage, "message", "", "Initial message (required)")
	ticketCreateCmd.Flags().String("priority", "low", "Priority: low, medium or high")
	ticketCreateCmd.Flags().Int32("service-id", 0, "Service the ticket is about, see: phctl billing service list")
	ticketCreateCmd.Flags().StringArrayVar(&ticketCreateFiles, "attach", nil, "Attach one regular `file`")
	ticketCreateCmd.MarkFlagRequired("subject")
	ticketCreateCmd.MarkFlagRequired("department")
	ticketCreateCmd.MarkFlagRequired("message")

	ticketReplyCmd.Flags().StringVar(&ticketReplyMessage, "message", "", "Reply message (required)")
	ticketReplyCmd.Flags().StringArrayVar(&ticketReplyFiles, "attach", nil, "Attach one regular `file`")
	ticketReplyCmd.MarkFlagRequired("message")

	departmentCmd.AddCommand(departmentListCmd)

	ticketCmd.AddCommand(ticketListCmd)
	ticketCmd.AddCommand(ticketGetCmd)
	ticketCmd.AddCommand(ticketCreateCmd)
	ticketCmd.AddCommand(ticketReplyCmd)
	ticketCmd.AddCommand(ticketCloseCmd)
	ticketCmd.AddCommand(ticketReopenCmd)

	Cmd.AddCommand(departmentCmd)
	Cmd.AddCommand(ticketCmd)
}
