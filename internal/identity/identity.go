// Package identity finds out which account a token acts on.
package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/pidginhost/phctl/internal/config"
)

// ErrTokenRejected means the server answered and does not accept the token, as
// opposed to not being able to answer.
var ErrTokenRejected = errors.New("the API rejected this token")

// Timeout bounds one Lookup or FillMissing call.
var Timeout = 5 * time.Second

// Lookup returns the email of the account the token acts on. Errors never
// include the response body, which could repeat the credentials.
func Lookup(ctx context.Context, apiURL, token string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(apiURL, "/")+"/api/account/session/", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Token "+token)
	req.Header.Set("Accept", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return "", ErrTokenRejected
	default:
		return "", fmt.Errorf("the API answered HTTP %d", resp.StatusCode)
	}

	var session struct {
		AccountEmail string `json:"account_email"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&session); err != nil {
		return "", errors.New("the API sent an unreadable answer")
	}
	if session.AccountEmail == "" {
		return "", errors.New("the API did not name an account")
	}
	return session.AccountEmail, nil
}

// FillMissing returns the saved connections, looking up the accounts that are
// not known yet. It stores what it finds only when several connections are
// saved. A lookup that fails leaves the account empty and is not an error, and
// a token whose server is uncertain is not sent anywhere.
func FillMissing(ctx context.Context) ([]config.Connection, error) {
	conns, err := config.Connections()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	found := make([]string, len(conns))
	var wg sync.WaitGroup
	for i, conn := range conns {
		if conn.Account != "" || conn.ServerUnknown {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if account, err := Lookup(ctx, conn.APIURL, conn.AuthToken); err == nil {
				found[i] = account
			}
		}()
	}
	wg.Wait()

	accounts := map[string]string{}
	for i, account := range found {
		if account != "" {
			conns[i].Account = account
			accounts[conns[i].Name] = account
		}
	}
	if len(conns) > 1 && len(accounts) > 0 {
		// Only a cache: if it cannot be written, the next call looks again.
		_ = config.SetAccounts(accounts)
	}
	return conns, nil
}
