# Multiple Saved Connections Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let phctl save several PidginHost connections and pick one per command or as the active one, with no change for people who have one account.

**Architecture:** `internal/config` owns the file, the selection order and all edits to saved connections; `config.Load()` keeps returning the resolved token and URL, so the ~195 API call sites do not change. A small `internal/identity` package asks the API which account a token belongs to. `cmd/auth` and the new `cmd/context` sit on top of both.

**Tech Stack:** Go (see `go.mod`), cobra, yaml.v3, standard `testing` + `httptest`. No new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-15-multiple-connections-design.md`

## Global Constraints

- With one saved connection: same commands, same prompts, same config file bytes, no extra network calls.
- The config file stays at `~/.config/phctl/config.yaml`, mode 0600, written through the existing `writeAtomic` seam.
- `default` is reserved and means the top-level token.
- Context names: 1 to 63 characters from `a-z 0-9 . _ -`, starting with a letter or digit.
- Selection order: `--context`, `PIDGINHOST_API_TOKEN`, `PHCTL_CONTEXT`, `current_context`, `default`.
- An unknown name is an error that lists the saved names. Never fall back to another account.
- No command prints a token. `context list` does not print even a masked one.
- Commands that report data render through `output.Print` / `output.Result` (`cmd/output_contract_test.go` enforces it). Notes and warnings go to stderr.
- Tests set `HOME` to `t.TempDir()` and clear `PIDGINHOST_API_TOKEN`, `PIDGINHOST_API_URL` and `PHCTL_CONTEXT`.
- CI gates: `gofmt`, `go vet ./...`, `golangci-lint run ./...`, race tests, total coverage at least 58%.
- This repository is mirrored publicly. No internal details in code, comments or docs.

## Review Focus

1. **Browser already signed in to the other account.** `auth login --context client-x` then saves a second token for the same account. Expected: saved, with a warning that names the other connection. (Task 4)
2. **`--context ""`**, typically an unset script variable. Expected: an error, never the active account. (Task 1)
3. **`context use` while `PHCTL_CONTEXT` or `PIDGINHOST_API_TOKEN` is set.** The variable still wins. Expected: saved, with a note saying so. (Task 5)
4. **API unreachable during `context list`.** Expected: the list appears within about 5 seconds, with `-` for unknown accounts. (Tasks 4 and 5)
5. **`PHCTL_CONTEXT` or `current_context` names a missing context.** Expected: API commands fail; `context list`, `context use` and `phctl update` still work, so the user can recover. (Tasks 1, 3 and 5)

## File Structure

| File | Responsibility |
|---|---|
| `internal/config/config.go` (modify) | File format, `Load`, `Save` |
| `internal/config/select.go` (create) | Which connection a command uses |
| `internal/config/contexts.go` (create) | Listing and editing saved connections |
| `internal/identity/identity.go` (create) | Account behind a token |
| `internal/confirm/confirm.go` (modify) | Account label on prompts |
| `cmd/root.go` (modify) | `--context` flag and wiring |
| `cmd/auth/save.go` (create) | Saving a login safely |
| `cmd/auth/auth.go`, `cmd/auth/login.go` (modify) | Use `save.go`; status output |
| `cmd/context/context.go` (create) | `context list`, `use`, `delete` |

---

### Task 1: Choose the connection

**Files:**
- Modify: `internal/config/config.go`
- Create: `internal/config/select.go`
- Test: `internal/config/select_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces:

```go
const DefaultContext = "default"

type Context struct {
	AuthToken string `yaml:"auth_token"`
	Account   string `yaml:"account,omitempty"`
	APIURL    string `yaml:"api_url,omitempty"`
}

// Added at the end of Config, in this order:
//   Account        string             `yaml:"account,omitempty"`
//   CurrentContext string             `yaml:"current_context,omitempty"`
//   Contexts       map[string]Context `yaml:"contexts,omitempty"`

// Source describes where the token of the running command comes from.
type Source struct {
	Context string // "" when the token comes from PIDGINHOST_API_TOKEN
	Account string // "" when unknown
	Several bool   // two or more connections are saved
}

func ValidateContextName(name string) error
func SetContextFlag(name string, changed bool) error // changed=false clears it
func Current() (Source, error)
func LoadGlobal() (*Config, error) // output and update_check only; never fails on selection
```

- [ ] **Step 1: Pin today's file format.** In `select_test.go` add `TestSingleConnectionFileIsUnchanged`: `Save(&Config{AuthToken: "tok"})`, then the file must equal `"auth_token: tok\napi_url: \"\"\noutput: \"\"\n"` and have mode 0600.

Run: `go test ./internal/config -run TestSingleConnectionFileIsUnchanged -v`
Expected: PASS already. It must keep passing in every later task.

- [ ] **Step 2: Write the failing selection tests.** Shared fixture:

```yaml
auth_token: default-token
api_url: https://default.test
current_context: client-x
contexts:
  client-x: {auth_token: x-token, account: x@example.com, api_url: "https://x.test"}
  client-y: {auth_token: y-token}
```

`TestLoadSelection`, a table over `Load()` (empty cell = unset):

| flag | API_TOKEN | API_URL | PHCTL_CONTEXT | want token | want URL |
|---|---|---|---|---|---|
| | | | | `x-token` | `https://x.test` |
| | | | `client-y` | `y-token` | `https://www.pidginhost.com` |
| | | | `default` | `default-token` | `https://default.test` |
| | `env-token` | | `client-y` | `env-token` | `https://default.test` |
| | `env-token` | `https://env.test` | | `env-token` | `https://env.test` |
| | | `https://env.test` | | `x-token` | `https://env.test` |
| `client-y` | `env-token` | `https://env.test` | `default` | `y-token` | `https://www.pidginhost.com` |
| `default` | `env-token` | `https://env.test` | | `default-token` | `https://default.test` |

More tests:

```go
// TestUnknownContextIsAnError: flag "nope", PHCTL_CONTEXT "nope", current_context "nope"
// Each: Load() and Current() return an error containing:
`unknown context "nope" (saved: default, client-x, client-y)`

// TestLoadGlobalIgnoresSelection: current_context "nope", output json, update_check false
// LoadGlobal() returns no error, Output "json", UpdateCheckEnabled() false

// TestSetContextFlagRejectsEmpty
SetContextFlag("", true)  // error contains "--context needs a name"
SetContextFlag("", false) // nil, clears an earlier value

// TestValidateContextName
// ok:  "a", "client-x", "2024", "a.b_c", strings.Repeat("a", 63)
// bad: "", "-a", ".a", "Client", "a b", "a/b", strings.Repeat("a", 64)

// TestCurrent
// fixture, nothing set:    Source{Context: "client-x", Account: "x@example.com", Several: true}
// fixture, API_TOKEN set:  Source{Context: "", Account: "", Several: true}
// only auth_token in file: Source{Context: "default", Several: false}
```

Add `TestSaveKeepsContexts`: on the fixture, `Save(&Config{AuthToken: "new"})` changes only the top-level token.

- [ ] **Step 3: Run them.**

Run: `go test ./internal/config`
Expected: FAIL, undefined names.

- [ ] **Step 4: Implement.** One unexported function resolves name, token and URL; `Load()` and `Current()` both use it. `Several` counts a non-empty top-level token plus the entries in `contexts`. Saved names are listed with `default` first (only if it has a token), then sorted. An empty `PHCTL_CONTEXT` counts as unset. `default` always resolves, even without a token, so the existing "no API token configured" error stays.

- [ ] **Step 5: Run the package tests.**

Run: `go test -race ./internal/config`
Expected: PASS, including the old tests unedited.

- [ ] **Step 6: Commit.** `git add internal/config && git commit -m "feat: select one of several saved connections"`

---

### Task 2: Edit saved connections

**Files:**
- Create: `internal/config/contexts.go`
- Test: `internal/config/contexts_test.go`

**Interfaces:**
- Consumes: Task 1.
- Produces:

```go
// Connection is one saved connection with its URL resolved.
type Connection struct {
	// APIURL is a context's own URL. For default, PIDGINHOST_API_URL wins when
	// set, as it does today.
	Name, AuthToken, Account, APIURL string
	Active bool // what the next command uses without --context, ignoring PIDGINHOST_API_TOKEN
}

// LoginTarget is the connection a login writes to.
type LoginTarget struct {
	Name, APIURL string
	Old          *Connection // nil when the login adds a connection
	Several      bool        // two or more connections will be saved afterwards
}

func Connections() ([]Connection, error) // default first, then by name; no Active when the name is unknown
func ResolveLogin() (LoginTarget, error)
func SaveLogin(t LoginTarget, token, account string) (madeActive bool, err error)
func SetAccounts(accounts map[string]string) error // by connection name; unknown names are ignored
func UseContext(name string) error
func DeleteContext(name string) error
```

- [ ] **Step 1: Write the failing tests** on the Task 1 fixture unless stated.

`TestResolveLogin`:

| file | flag | env | want name | want URL | Old | Several |
|---|---|---|---|---|---|---|
| no file | | `API_URL=https://env.test` | `default` | `https://env.test` | nil | false |
| only `auth_token` | | | `default` | standard | set | false |
| only `auth_token` | `client-x` | | `client-x` | standard | nil | true |
| only `auth_token` | `client-x` | `API_URL=https://env.test` | `client-x` | `https://env.test` | nil | true |
| no file | `client-x` | | `client-x` | standard | nil | false |
| fixture | | `API_URL=https://env.test` | `client-x` | `https://x.test` | set | true |
| fixture | `new` | | `new` | `https://default.test` | nil | true |
| fixture | | `PHCTL_CONTEXT=nope` | error, unknown context | | | |
| fixture | `Bad Name` | | error, invalid name | | | |

`TestSaveLogin`:
- `default` with `Several` false: file bytes equal today's output from Task 1 Step 1, even if an account is passed.
- New `client-z` on the fixture: added, `default` and the other contexts unchanged, `current_context` still `client-x`, `madeActive` false.
- New `client-x` with no file: `current_context: client-x`, `madeActive` true.
- `api_url` is written for a context only when it is not `DefaultAPIURL`.
- A context named `2024` survives a save and a load.

`TestConnections`: on the fixture, `default` has `https://default.test`, `client-x` has `https://x.test` and is active, `client-y` has the standard URL. With `PIDGINHOST_API_URL=https://env.test` only `default` changes. With `current_context: nope` all three are returned and none is active.

`TestUseContext`: `client-y` is stored; `default` removes `current_context` from the file; an unknown name fails and changes nothing; `default` without a token fails.

`TestDeleteContext`: deleting active `client-x` removes it and `current_context`; deleting `client-y` keeps `client-x` active; deleting the last context removes the `contexts` key; deleting `default` while active fails with `"default" is the active connection`; deleting inactive `default` clears the top-level token and account and keeps `api_url`.

`TestFailedWriteLeavesFileUntouched`: with `writeAtomic` failing, `SaveLogin`, `UseContext` and `DeleteContext` return the error and the bytes are unchanged.

- [ ] **Step 2: Run them.** `go test ./internal/config` → FAIL, undefined names.

- [ ] **Step 3: Implement.** All edits go through one unexported read-modify-write helper. `SaveLogin` for `default` calls the existing `Save`, then writes the account only when `t.Several`. `madeActive` is true when the connection that was active before has no token. A login to an existing named context always uses that context's own URL, so its token stays with the server that issued it.

- [ ] **Step 4: Run them.** `go test -race ./internal/config` → PASS.

- [ ] **Step 5: Commit.** `git add internal/config && git commit -m "feat: add, switch and remove saved connections"`

---

### Task 3: `--context` flag and account label on prompts

**Files:**
- Modify: `cmd/root.go`, `internal/confirm/confirm.go`, `cmd/update/update.go:50`
- Create: `internal/config/label.go`
- Test: `cmd/root_test.go`, `internal/confirm/confirm_test.go`, `internal/config/label_test.go`

**Interfaces:**
- Consumes: `config.SetContextFlag`, `config.Current`, `config.LoadGlobal`.
- Produces:

```go
// internal/config
func PromptLabel() string

// internal/confirm
var Label = func() string { return "" }                  // set by cmd/root.go to config.PromptLabel
func Action(in io.Reader, out io.Writer, msg string) bool // unchanged signature, adds Label()
func Local(in io.Reader, out io.Writer, msg string) bool  // no label: prompts that touch no account
```

- [ ] **Step 1: Write the failing tests.**

```go
// TestPromptLabel
// one connection:                    ""
// one connection, API_TOKEN set:     ""
// several, client-x active:          "[client-x: x@example.com] "
// several, account unknown:          "[client-y] "
// several, API_TOKEN set:            "[PIDGINHOST_API_TOKEN] "
// several, unknown context selected: "" (the command itself then fails in Load)

// TestActionShowsLabel: Label returns "[client-x] "
// Action prints "[client-x] Delete server 123? [y/N]: "
// Local  prints "Update phctl? [y/N]: "
// default Label: Action prints "Delete server 123? [y/N]: "

// TestContextFlag (cmd): rootCmd.PersistentFlags().Lookup("context") exists, no shorthand.
// Run `auth status -o json` through rootCmd on the Task 1 fixture:
//   --context client-y  -> output has the masked y-token
//   --context ""        -> error contains "--context needs a name"
//   afterwards without the flag -> masked x-token (the flag does not stick)
// TestConfirmLabelIsWired (cmd): on the fixture, confirm.Label() == "[client-x: x@example.com] "
```

- [ ] **Step 2: Run them.** `go test ./cmd ./internal/confirm ./internal/config` → FAIL.

- [ ] **Step 3: Implement.** The flag help is `Use a saved connection for this command`. `PersistentPreRunE` calls `SetContextFlag` on every run, passing the flag's `Changed`. `defaultOutputFormat` and the update check in `PersistentPostRun` switch to `LoadGlobal`, so a stale context name does not change them. `cmd/update` uses `confirm.Local`.

- [ ] **Step 4: Run everything.** `go test -race $(go list ./... | grep -v /e2e)` → PASS, with no edits to existing prompt assertions.

- [ ] **Step 5: Commit.** `git add cmd internal && git commit -m "feat: add --context and show the account in prompts"`

---

### Task 4: Safe logins

**Files:**
- Create: `internal/identity/identity.go`, `cmd/auth/save.go`
- Modify: `cmd/auth/auth.go`, `cmd/auth/login.go`
- Test: `internal/identity/identity_test.go`, `cmd/auth/save_test.go`, `cmd/auth/auth_test.go`

**Interfaces:**
- Consumes: Task 2 functions, `cmdutil.Force`.
- Produces:

```go
// internal/identity
var ErrTokenRejected = errors.New("the API rejected this token")
var Timeout = 5 * time.Second // one budget for a whole Lookup or FillMissing call
func Lookup(ctx context.Context, apiURL, token string) (string, error)
// FillMissing returns the saved connections with unknown accounts looked up.
// It stores what it finds only when several connections are saved. Lookup
// failures are not errors: those accounts stay empty.
func FillMissing(ctx context.Context) ([]config.Connection, error)

// cmd/auth
func saveLogin(cmd *cobra.Command, t config.LoginTarget, token string) error
```

- [ ] **Step 1: Write the failing identity tests** with `httptest`.
- `Lookup` sends `GET /api/account/session/` with `Authorization: Token <token>` and returns `account_email`. A trailing slash in `apiURL` is fine.
- 401 gives `errors.Is(err, ErrTokenRejected)`. 500, 403, a bad body and an empty `account_email` give another error. No error text contains the token.
- `FillMissing` with a server that never answers and `Timeout` set to 50 ms returns every connection, empty accounts, no error, in under 1 second.
- Each token goes only to its own connection's URL (two servers, assert what each received).

- [ ] **Step 2: Run, implement, run.** `go test -race ./internal/identity` → FAIL, then PASS. Look accounts up concurrently, so one slow server does not use up the budget of the others.

- [ ] **Step 3: Commit.** `git add internal/identity && git commit -m "feat: look up the account behind a token"`

- [ ] **Step 4: Write the failing `saveLogin` tests.**

| case | want |
|---|---|
| one connection, server fails the test if called | saved, no request, file bytes as today |
| adding `client-x` | saved with account; `default` gets its account too |
| adding, lookup returns 401 | error, nothing saved |
| adding, lookup returns 500 | saved without account, warning on stderr |
| adding, account equals `default`'s | saved; stderr contains `same account as "default"` |
| adding with no `default` token | saved and active |
| replacing, same account (different case) | saved |
| replacing, different account | error below, file unchanged |
| replacing, different account, `-f` | saved |
| replacing, new account unknown (500) | error, file unchanged; with `-f` saved |
| replacing, old account unknown, old token gets 401 | saved |
| replacing, old account unknown, old lookup gets 500 | error, file unchanged; with `-f` saved |

Exact error for a different account:

```
connection "client-x" belongs to x@example.com, but this login is for y@example.com.
To keep both, run: phctl auth login --context NAME
To replace it, repeat the command with -f.
The new token was not saved. If you logged in from the browser, you can delete it from your account's API tokens page.
```

After adding a connection, stdout ends with one of:

```
Connection "client-x" saved. Active connection: default. To switch: phctl context use client-x
Connection "client-x" saved and active.
```

Command-level tests: `auth set --context client-x` through a root command adds the context; `browserLogin` with a named target creates its session at the target's URL; with several connections saved, `browserLogin` prints `Logging in to connection "client-x".` before opening the browser; an invalid name fails before any request.

`auth status` tests: with several connections, JSON has `"context":"client-x"` and `"account":"x@example.com"`, and the text output adds `Context:` and `Account:` lines. With one connection both outputs are exactly as today. With `PIDGINHOST_API_TOKEN` and several connections, the text says `Context: none (PIDGINHOST_API_TOKEN is set)` and JSON omits both fields.

- [ ] **Step 5: Run them.** `go test ./cmd/auth` → FAIL.

- [ ] **Step 6: Implement.** `auth init`, `auth set` and `auth login` (both modes) call `config.ResolveLogin` first, before reading input or opening the browser, then `saveLogin`. `saveLogin` returns right after saving when `t.Several` is false. Keep each command's current success message for that case. `browserLogin(cmd)` keeps its signature because existing tests call it. Add the `--context` example to the `auth login` help.

- [ ] **Step 7: Run them.** `go test -race ./cmd/auth ./internal/...` → PASS, existing tests unedited.

- [ ] **Step 8: Commit.** `git add cmd/auth && git commit -m "feat: save logins per connection without overwriting another account"`

---

### Task 5: `phctl context`

**Files:**
- Create: `cmd/context/context.go` (package `contextcmd`, to avoid clashing with the standard `context`)
- Modify: `cmd/root.go`
- Test: `cmd/context/context_test.go`, `cmd/root_test.go`

**Interfaces:**
- Consumes: `identity.FillMissing`, `config.Connections`, `config.UseContext`, `config.DeleteContext`, `confirm.Local`, `cmdutil.Force`.
- Produces: `var Cmd *cobra.Command`, registered in `cmd/root.go`.

- [ ] **Step 1: Write the failing tests.**

`list` on the fixture, with lookups failing:

```
   NAME      ACCOUNT
   default   -
*  client-x  x@example.com
   client-y  -
```

- JSON is a list of `{"name","account","active"}`; `account` is `""` when unknown. No format contains any token, or a masked one.
- No connections: text says `No connections saved. Run 'phctl auth login'.`; JSON is `[]`.
- `current_context: nope`: every row is listed, none active, and stderr has the unknown-context error text as a warning.
- `PIDGINHOST_API_TOKEN` set: stderr says `PIDGINHOST_API_TOKEN is set and is used instead of the active connection.`

`use`:
- `use client-y` stores it and prints `Active connection: client-y`.
- It works when `current_context` is stale.
- With `PHCTL_CONTEXT=client-x`, or `PIDGINHOST_API_TOKEN` set, it still stores and stderr names the variable that takes priority in this shell.

`delete`:
- Prompt: `Remove connection client-x (x@example.com) from this machine? [y/N]: `. Answering no changes nothing; `-f` skips the prompt.
- Success prints that the token stays valid on the server until it is deleted there, and the new active connection if that changed.
- An unknown name and active `default` fail before the prompt.

Add `context` to the list in `TestRootSubcommands`.

- [ ] **Step 2: Run them.** `go test ./cmd ./cmd/context` → FAIL.

- [ ] **Step 3: Implement.** `use` and `delete` take exactly one argument; `delete` has the aliases the other commands use, `rm` and `destroy`.

- [ ] **Step 4: Run everything.** `go test -race $(go list ./... | grep -v /e2e)` → PASS.

- [ ] **Step 5: Commit.** `git add cmd && git commit -m "feat: add the context command"`

---

### Task 6: Documentation and full check

**Files:**
- Modify: `README.md`, `CHANGELOG.md`

- [ ] **Step 1: README.** Add "Several accounts" after Authentication: the five commands from the spec, the selection order, and that an older phctl drops the extra connections if it saves the config. Add `phctl context` to the resources table and `--context` to the global flags. Fix the existing `phctl auth set <tok>` line: the token is read from stdin (`echo "$TOKEN" | phctl auth set`).

- [ ] **Step 2: CHANGELOG.** Add `## v0.23.0` at the top with an `### Added` section in the style of v0.22.0.

- [ ] **Step 3: Run the CI gates locally.**

```bash
test -z "$(gofmt -l .)" && go vet ./... && golangci-lint run ./...
go test -race -coverprofile=coverage.out $(go list ./... | grep -v /e2e)
sh scripts/coverage-total.sh coverage.out
```

Expected: no findings, all PASS, coverage at least 58 (59.2 before this work). Remove `coverage.out` if git shows it.

- [ ] **Step 4: Try the built binary** with a temporary `HOME` and made-up tokens against a local stub of `/api/account/session/` (set through `PIDGINHOST_API_URL`), never the live API: `auth set`, compare the file with one written by v0.22.0, `auth set --context client-x`, `context list`, `context use client-x`, `auth status`, `context delete client-x -f`.

Expected: the first file is identical to the v0.22.0 one, and each command prints what the spec describes.

- [ ] **Step 5: Commit.** `git add README.md CHANGELOG.md && git commit -m "docs: several accounts"`

Tagging and pushing are not part of this plan.
