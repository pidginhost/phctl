package config

import (
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

// Connection is one saved connection with its URL resolved.
type Connection struct {
	Name, AuthToken, Account string
	// APIURL is the saved server, without PIDGINHOST_API_URL.
	APIURL string
	// Active marks what the next command uses without --context, ignoring
	// PIDGINHOST_API_TOKEN.
	Active bool
	// ServerUnknown means that PIDGINHOST_API_URL points somewhere other than
	// the saved URL of default. Its token may be from either server, so it must
	// not be sent to any of them without the user asking.
	ServerUnknown bool
}

// LoginTarget is the connection a login writes to.
type LoginTarget struct {
	Name, APIURL string
	Old          *Connection // nil when the login adds a connection
	Several      bool        // two or more connections will be saved afterwards
}

// Connections lists the saved connections, default first, then by name. None is
// active when the selected name does not exist.
func Connections() ([]Connection, error) {
	file, err := readFile()
	if err != nil {
		return nil, err
	}
	return file.connections(), nil
}

func (c *Config) connections() []Connection {
	active := c.activeName()
	var conns []Connection
	for _, name := range c.savedNames() {
		conn, err := c.lookup(name)
		if err != nil {
			continue
		}
		url := firstNonEmpty(conn.APIURL, DefaultAPIURL)
		envURL := os.Getenv("PIDGINHOST_API_URL")
		conns = append(conns, Connection{
			Name:          name,
			AuthToken:     conn.AuthToken,
			Account:       conn.Account,
			APIURL:        url,
			Active:        name == active,
			ServerUnknown: name == DefaultContext && envURL != "" && !SameServer(envURL, url),
		})
	}
	return conns
}

// SameServer compares API URLs as the client uses them.
func SameServer(a, b string) bool {
	return strings.TrimRight(a, "/") == strings.TrimRight(b, "/")
}

// ResolveLogin decides which connection a login writes to and which server it
// logs in to. Only --context can name a connection that does not exist yet.
func ResolveLogin() (LoginTarget, error) {
	file, err := readFile()
	if err != nil {
		return LoginTarget{}, err
	}

	name := contextFlag
	if name == "" {
		name = file.activeName()
		if _, err := file.lookup(name); err != nil {
			return LoginTarget{}, err
		}
	} else if err := ValidateContextName(name); err != nil {
		return LoginTarget{}, err
	}

	target := LoginTarget{Name: name}
	conns := file.connections()
	for i := range conns {
		if conns[i].Name == name {
			target.Old = &conns[i]
		}
	}

	if target.Old == nil {
		target.APIURL = firstNonEmpty(os.Getenv("PIDGINHOST_API_URL"), file.APIURL, DefaultAPIURL)
		target.Several = len(conns) > 0
		return target, nil
	}
	target.Several = len(conns) > 1
	target.APIURL = target.Old.APIURL
	if name == DefaultContext && contextFlag == "" {
		target.APIURL = firstNonEmpty(os.Getenv("PIDGINHOST_API_URL"), target.APIURL)
	}
	return target, nil
}

// SaveLogin stores a token. madeActive reports that the previously active
// connection had no token, so the new one took its place.
func SaveLogin(t LoginTarget, token, account string) (madeActive bool, err error) {
	err = edit(func(c *Config) error {
		active := firstNonEmpty(c.CurrentContext, DefaultContext)
		conn, lookupErr := c.lookup(active)
		madeActive = lookupErr != nil || conn.AuthToken == ""

		if t.Name == DefaultContext {
			c.AuthToken = token
			c.Account = ""
			if t.Several {
				c.Account = account
			}
		} else {
			saved := Context{AuthToken: token, Account: account}
			if t.APIURL != DefaultAPIURL {
				saved.APIURL = t.APIURL
			}
			if c.Contexts == nil {
				c.Contexts = map[string]Context{}
			}
			c.Contexts[t.Name] = saved
		}
		if madeActive {
			c.setCurrent(t.Name)
		}
		return nil
	})
	return madeActive && err == nil, err
}

// SetAccounts stores looked-up accounts by connection name. Names that are no
// longer saved are ignored.
func SetAccounts(accounts map[string]string) error {
	return edit(func(c *Config) error {
		for name, account := range accounts {
			if name == DefaultContext {
				c.Account = account
			} else if conn, ok := c.Contexts[name]; ok {
				conn.Account = account
				c.Contexts[name] = conn
			}
		}
		return nil
	})
}

// UseContext makes a saved connection the active one.
func UseContext(name string) error {
	return edit(func(c *Config) error {
		if err := c.requireSaved(name); err != nil {
			return err
		}
		c.setCurrent(name)
		return nil
	})
}

// DeleteContext removes a saved connection from this machine. Deleting the
// active one makes default active.
func DeleteContext(name string) error {
	return edit(func(c *Config) error {
		if err := c.checkDelete(name); err != nil {
			return err
		}
		if name == DefaultContext {
			// api_url stays: it also serves PIDGINHOST_API_TOKEN and new logins.
			c.AuthToken = ""
			c.Account = ""
			return nil
		}
		delete(c.Contexts, name)
		if c.CurrentContext == name {
			c.setCurrent(DefaultContext)
		}
		return nil
	})
}

// CheckDelete reports why a connection cannot be deleted, so that a command can
// refuse before asking for confirmation.
func CheckDelete(name string) error {
	file, err := readFile()
	if err != nil {
		return err
	}
	return file.checkDelete(name)
}

func (c *Config) checkDelete(name string) error {
	if err := c.requireSaved(name); err != nil {
		return err
	}
	if name == DefaultContext && firstNonEmpty(c.CurrentContext, DefaultContext) == DefaultContext {
		return fmt.Errorf("%q is the active connection; make another one active first with 'phctl context use NAME'", name)
	}
	return nil
}

func (c *Config) requireSaved(name string) error {
	for _, saved := range c.savedNames() {
		if saved == name {
			return nil
		}
	}
	return c.unknownContext(name)
}

// setCurrent leaves default implicit, as in the file of someone with one account.
func (c *Config) setCurrent(name string) {
	c.CurrentContext = name
	if name == DefaultContext {
		c.CurrentContext = ""
	}
}

// edit applies a change to the saved file and nothing else, so values that came
// from the environment are never written.
func edit(change func(*Config) error) error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	path, err := Path()
	if err != nil {
		return err
	}
	file, err := readFile()
	if err != nil {
		return err
	}
	if err := change(file); err != nil {
		return err
	}
	out, err := yaml.Marshal(file)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	pinned = nil
	return writeAtomic(path, out, 0600)
}
