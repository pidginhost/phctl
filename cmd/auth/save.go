package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/pidginhost/phctl/internal/cmdutil"
	"github.com/pidginhost/phctl/internal/config"
	"github.com/pidginhost/phctl/internal/identity"
)

// finishLogin saves the token. Someone with one account gets the command's
// usual message; with several, saveLogin says which connection changed.
func finishLogin(cmd *cobra.Command, t config.LoginTarget, token, message string) error {
	if err := saveLogin(cmd, t, token); err != nil {
		return err
	}
	if !t.Several {
		cmd.Println(message)
	}
	return nil
}

// saveLogin stores a token in its connection. Once several connections are
// saved it checks which account the token belongs to, so that a login cannot
// silently replace one account with another.
func saveLogin(cmd *cobra.Command, t config.LoginTarget, token string) error {
	if !t.Several {
		_, err := config.SaveLogin(t, token, "")
		return err
	}

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	account, lookupErr := identity.Lookup(ctx, t.APIURL, token)
	if errors.Is(lookupErr, identity.ErrTokenRejected) {
		return fmt.Errorf("the new token was not saved: %w", lookupErr)
	}

	if t.Old != nil {
		if !cmdutil.Force(cmd) {
			if err := checkReplace(ctx, t, token, account, lookupErr); err != nil {
				return err
			}
		}
		if _, err := config.SaveLogin(t, token, account); err != nil {
			return err
		}
		cmd.Printf("Connection %q updated.\n", t.Name)
		return nil
	}

	madeActive, err := config.SaveLogin(t, token, account)
	if err != nil {
		return err
	}
	if lookupErr != nil {
		cmd.PrintErrf("Warning: could not check which account this token belongs to: %v\n", lookupErr)
	}

	conns, err := identity.FillMissing(ctx)
	if err != nil {
		return err
	}
	active := config.DefaultContext
	for _, conn := range conns {
		if conn.Active {
			active = conn.Name
		}
		if conn.Name != t.Name && account != "" && strings.EqualFold(conn.Account, account) && config.SameServer(conn.APIURL, t.APIURL) {
			cmd.PrintErrf("Warning: this is the same account as %q (%s). If you meant another one, sign in to it in the browser and run: phctl auth login --context %s -f\n", conn.Name, account, t.Name)
		}
	}
	if madeActive {
		cmd.Printf("Connection %q saved and active.\n", t.Name)
	} else {
		cmd.Printf("Connection %q saved. Active connection: %s. To switch: phctl context use %s\n", t.Name, active, t.Name)
	}
	return nil
}

// checkReplace refuses to overwrite a connection unless the new token is known
// to belong to the same account on the same server, or the saved token no
// longer works anyway.
func checkReplace(ctx context.Context, t config.LoginTarget, token, account string, lookupErr error) error {
	if token == t.Old.AuthToken {
		return nil
	}
	if !config.SameServer(t.APIURL, t.Old.APIURL) {
		return fmt.Errorf(`connection %q is saved for %s, but PIDGINHOST_API_URL sent this login to %s.
To keep both, run: phctl auth login --context NAME
To replace it, repeat the command with -f.
The new token was not saved`, t.Name, t.Old.APIURL, t.APIURL)
	}
	oldAccount := t.Old.Account
	if oldAccount == "" {
		if t.Old.ServerUnknown {
			return uncheckedReplace(t.Name, "the saved token", errors.New("PIDGINHOST_API_URL points to another server"))
		}
		var err error
		oldAccount, err = identity.Lookup(ctx, t.Old.APIURL, t.Old.AuthToken)
		if errors.Is(err, identity.ErrTokenRejected) {
			return nil
		}
		if err != nil {
			return uncheckedReplace(t.Name, "the saved token", err)
		}
	}
	if lookupErr != nil {
		return uncheckedReplace(t.Name, "the new token", lookupErr)
	}
	if strings.EqualFold(oldAccount, account) {
		return nil
	}
	return fmt.Errorf(`connection %q belongs to %s, but this login is for %s.
To keep both, run: phctl auth login --context NAME
To replace it, repeat the command with -f.
The new token was not saved. If you logged in from the browser, you can delete it from your account's API tokens page`, t.Name, oldAccount, account)
}

func uncheckedReplace(name, which string, err error) error {
	return fmt.Errorf("could not check which account %s belongs to, so connection %q was not changed (repeat the command with -f to replace it anyway): %w", which, name, err)
}
