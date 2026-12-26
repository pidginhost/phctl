package cmdutil

import (
	"bytes"
	"errors"
	"io"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/output"
)

// PrintSecret prints a response that holds a secret shown only once, so a
// failed write is an error.
func PrintSecret(cmd *cobra.Command, data any, table func(w io.Writer)) error {
	var buf bytes.Buffer
	if err := output.Print(&buf, OutputFormat(cmd), data, table); err != nil {
		return err
	}
	if n, err := cmd.OutOrStdout().Write(buf.Bytes()); err != nil || n != buf.Len() {
		return errors.New("the change was made, but its secret could not be printed and is not shown again")
	}
	return nil
}
