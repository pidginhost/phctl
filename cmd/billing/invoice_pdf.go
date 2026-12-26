package billing

import (
	"bytes"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
)

var invoicePDFCmd = &cobra.Command{
	Use:   "pdf <id>",
	Short: "Download an invoice as PDF",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path, _ := cmd.Flags().GetString("file")
		c, err := client.New()
		if err != nil {
			return err
		}
		f, _, err := c.BillingAPI.BillingInvoicesPdfRetrieve(cmd.Context(), args[0]).Execute()
		if err != nil {
			return cmdutil.APIError("downloading invoice", err)
		}
		if f == nil {
			return fmt.Errorf("downloading invoice %s: server returned an empty file", args[0])
		}
		data, readErr := cmdutil.ReadDownload(f)
		if readErr != nil {
			return fmt.Errorf("reading downloaded invoice: %w", readErr)
		}
		if !bytes.HasPrefix(data, []byte("%PDF-")) {
			return fmt.Errorf("downloading invoice %s: the response is not a PDF", args[0])
		}
		if err := cmdutil.WriteAtomic(path, data, 0o600); err != nil {
			return fmt.Errorf("saving invoice: %w", err)
		}
		cmd.Printf("Invoice %s saved to %s.\n", args[0], path)
		return nil
	},
}

func init() {
	invoicePDFCmd.Flags().String("file", "", "Path to write the PDF to; an existing file is replaced (required)")
	invoicePDFCmd.MarkFlagRequired("file")
	invoiceCmd.AddCommand(invoicePDFCmd)
}
