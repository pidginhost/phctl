// Package email holds the transactional email commands.
package email

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	pidginhost "github.com/pidginhost/sdk-go"
	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/client"
	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/confirm"
	"github.com/pidginhost/phctl/internal/output"
)

var Cmd = &cobra.Command{
	Use:   "email",
	Short: "Send and receive email through your own domains",
	Long: `Send and receive email through your own domains.

Email is in beta: the API answers 403 or 404 for accounts without access.

Start with 'email service subscribe', add a domain with 'email domain add',
then create a key with 'email api-credential create' and use 'email send'.`,
	Args: cobra.NoArgs,
}

func init() {
	Cmd.AddCommand(serviceCmd)
	Cmd.AddCommand(statsCmd)
	Cmd.AddCommand(domainCmd)
	Cmd.AddCommand(apiCredentialCmd)
	Cmd.AddCommand(smtpCredentialCmd)
	Cmd.AddCommand(sandboxAddressCmd)
	Cmd.AddCommand(suppressionCmd)
	Cmd.AddCommand(inboundRouteCmd)
	Cmd.AddCommand(messageCmd)
	Cmd.AddCommand(sendCmd)
}

func newAPI() (*pidginhost.EmailAPIService, error) {
	c, err := client.New()
	if err != nil {
		return nil, err
	}
	return c.EmailAPI, nil
}

// given returns a flag's value only if it was passed: nil means "not sent".
func given[T any](cmd *cobra.Command, name string, get func(string) (T, error)) *T {
	if !cmd.Flags().Changed(name) {
		return nil
	}
	v, _ := get(name)
	return &v
}

type page[T any] interface {
	comparable
	GetResults() []T
	GetNext() string
}

// fetchAll reads every page of a list.
func fetchAll[T any, P page[T]](op string, get func(page int32) (P, *http.Response, error)) ([]T, error) {
	all, err := cmdutil.FetchAll(func(page int32) ([]T, bool, error) {
		resp, _, err := get(page)
		if err != nil {
			return nil, false, err
		}
		var none P
		if resp == none {
			return nil, false, errors.New("server returned no response page")
		}
		return resp.GetResults(), resp.GetNext() != "", nil
	})
	if err != nil {
		return nil, cmdutil.APIError(op, err)
	}
	return all, nil
}

// askFor reads the ID argument and, given a prompt, asks before going on. The
// prompt has one %d for the ID. ok is false when the answer was no.
func askFor(cmd *cobra.Command, arg, prompt string) (id int32, ok bool, err error) {
	id, err = cmdutil.ParseInt32(arg)
	if err != nil {
		return 0, false, err
	}
	ok = prompt == "" || cmdutil.Force(cmd) ||
		confirm.Action(cmd.InOrStdin(), cmd.ErrOrStderr(), fmt.Sprintf(prompt, id))
	return id, ok, nil
}

type object interface {
	comparable
	GetId() int32
}

// callOn runs an operation on the object the ID argument names, and checks that
// the answer is about that object. It returns nil without an error when the
// prompt was declined.
func callOn[P object](cmd *cobra.Command, arg, op, prompt string,
	do func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (P, *http.Response, error)) (P, error) {
	var none P
	id, ok, err := askFor(cmd, arg, prompt)
	if err != nil || !ok {
		return none, err
	}
	api, err := newAPI()
	if err != nil {
		return none, err
	}
	resp, _, err := do(cmd.Context(), api, id)
	if err != nil {
		return none, cmdutil.APIError(op, err)
	}
	if resp == none {
		return none, fmt.Errorf("%s %d: server returned no response", op, id)
	}
	if resp.GetId() != id {
		return none, fmt.Errorf("%s %d: server answered about %d", op, id, resp.GetId())
	}
	return resp, nil
}

// remove deletes the object the ID argument names. what is its name in messages.
func remove(cmd *cobra.Command, arg, what, prompt string,
	do func(ctx context.Context, api *pidginhost.EmailAPIService, id int32) (*http.Response, error)) error {
	id, ok, err := askFor(cmd, arg, prompt)
	if err != nil || !ok {
		return err
	}
	api, err := newAPI()
	if err != nil {
		return err
	}
	if _, err := do(cmd.Context(), api, id); err != nil {
		return cmdutil.APIError("deleting "+what, err)
	}
	cmd.Printf("Deleted %s %d.\n", what, id)
	return nil
}

// secretError reports a failed call whose success body carries a secret. Only
// that body is withheld: a refusal says why, and holds no secret.
func secretError(op string, r *http.Response, err error) error {
	if r != nil && r.StatusCode >= http.StatusMultipleChoices {
		return cmdutil.APIError(op, err)
	}
	return fmt.Errorf("%w; the change may still have been made, check before you try again",
		cmdutil.APIErrorRedacted(op, err))
}

// printSecret prints a response that holds a secret shown only once, so a
// failed write is an error.
func printSecret(cmd *cobra.Command, data any, table func(w io.Writer)) error {
	var buf bytes.Buffer
	if err := output.Print(&buf, cmdutil.OutputFormat(cmd), data, table); err != nil {
		return err
	}
	if _, err := cmd.OutOrStdout().Write(buf.Bytes()); err != nil {
		return errors.New("the change was made, but its secret could not be printed and is not shown again")
	}
	return nil
}
