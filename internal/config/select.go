package config

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

// DefaultContext names the connection stored at the top level of the file, the
// only one most people have.
const DefaultContext = "default"

// Context is an additional saved connection.
type Context struct {
	AuthToken string `yaml:"auth_token"`
	Account   string `yaml:"account,omitempty"`
	APIURL    string `yaml:"api_url,omitempty"`
}

// Source describes where the token of the running command comes from.
type Source struct {
	Context string // "" when the token comes from PIDGINHOST_API_TOKEN
	Account string // "" when unknown
	Several bool   // two or more connections are saved
}

var contextNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)

func ValidateContextName(name string) error {
	if !contextNamePattern.MatchString(name) {
		return fmt.Errorf("invalid context name %q: use 1 to 63 characters from a-z, 0-9, '.', '_' and '-', starting with a letter or digit", name)
	}
	return nil
}

// contextFlag is the --context value of the running command, "" when not given.
var contextFlag string

// SetContextFlag records --context. changed is false when the flag was not
// given, which clears an earlier value. An empty name is refused: it usually
// comes from an unset script variable, and must not select the active account.
func SetContextFlag(name string, changed bool) error {
	pinned = nil
	contextFlag = ""
	if !changed {
		return nil
	}
	if name == "" {
		return fmt.Errorf("--context needs a name")
	}
	contextFlag = name
	return nil
}

// activeName is the connection used without --context, ignoring
// PIDGINHOST_API_TOKEN. It may name a connection that does not exist.
func (c *Config) activeName() string {
	if name := os.Getenv("PHCTL_CONTEXT"); name != "" {
		return name
	}
	if c.CurrentContext != "" {
		return c.CurrentContext
	}
	return DefaultContext
}

// lookup returns a saved connection. default always exists, even without a
// token, so that commands can report that nobody is logged in.
func (c *Config) lookup(name string) (Context, error) {
	if name == DefaultContext {
		return Context{AuthToken: c.AuthToken, Account: c.Account, APIURL: c.APIURL}, nil
	}
	if conn, ok := c.Contexts[name]; ok {
		return conn, nil
	}
	return Context{}, c.unknownContext(name)
}

func (c *Config) unknownContext(name string) error {
	saved := "none"
	if names := c.savedNames(); len(names) > 0 {
		saved = strings.Join(names, ", ")
	}
	return fmt.Errorf("unknown context %q (saved: %s)", name, saved)
}

// savedNames lists default first, when it has a token, then the rest by name.
func (c *Config) savedNames() []string {
	names := make([]string, 0, len(c.Contexts)+1)
	for name := range c.Contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	if c.AuthToken != "" {
		names = append([]string{DefaultContext}, names...)
	}
	return names
}

// resolve picks the connection of the running command from file values.
func (c *Config) resolve() (Source, Context, error) {
	src := Source{Several: len(c.savedNames()) > 1}
	envURL := os.Getenv("PIDGINHOST_API_URL")

	if contextFlag == "" {
		if token := os.Getenv("PIDGINHOST_API_TOKEN"); token != "" {
			// Never a context's URL: this token was not issued for it.
			return src, Context{AuthToken: token, APIURL: firstNonEmpty(envURL, c.APIURL, DefaultAPIURL)}, nil
		}
	}

	name := contextFlag
	if name == "" {
		name = c.activeName()
	} else {
		envURL = ""
	}
	conn, err := c.lookup(name)
	if err != nil {
		return src, Context{}, err
	}
	conn.APIURL = firstNonEmpty(envURL, conn.APIURL, DefaultAPIURL)
	src.Context = name
	src.Account = conn.Account
	return src, conn, nil
}

// selection is the outcome of choosing a connection, errors included.
type selection struct {
	cfg Config
	src Source
	err error
}

// pinned is the choice made when the command started, nil before Pin.
var pinned *selection

// Pin fixes the connection for the rest of the process. Without it, switching
// connections in another terminal while a prompt waits for an answer would make
// the command act on a different account than the one the prompt named.
func Pin() {
	pinned = nil
	s := choose()
	pinned = &s
}

func choose() selection {
	if pinned != nil {
		return *pinned
	}
	file, err := readFile()
	if err != nil {
		return selection{err: err}
	}
	src, conn, err := file.resolve()
	if err != nil {
		return selection{src: src, err: err}
	}
	cfg := file.global()
	cfg.AuthToken = conn.AuthToken
	cfg.APIURL = conn.APIURL
	return selection{cfg: *cfg, src: src}
}

// Current reports which connection the running command uses.
func Current() (Source, error) {
	s := choose()
	return s.src, s.err
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
