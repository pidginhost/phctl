# Multiple saved connections (contexts)

Status: approved
Date: 2026-12-15

## Why

phctl stores one API token. A second `phctl auth login` overwrites the first
without a word, so anyone who works on several PidginHost accounts has to log in
again each time they switch, or juggle `PIDGINHOST_API_TOKEN` by hand.

Most users (about 80%) have one account. The extra steps belong to the people
who have several, never to everyone.

A token always acts on exactly one account. Contexts therefore cover both cases:
several logins, and one login that is a member of several accounts.

## Goals

- Save several connections locally and pick one per command or as the active one.
- With one connection, phctl behaves exactly as today: same commands, same
  prompts, same config file, no extra network calls.
- Make it hard to run a command on the wrong account by accident.

## Non-goals

- Tying a project folder to a connection. Decide it with the static deploy
  command, which has its own design.
- Moving tokens to the system keychain.
- Renaming a context, or sharing contexts between machines.
- Server changes.

**Anti-goal:** a user with one account ever having to learn the word "context".

## Approaches

1. **Optional `contexts` section in the current file (chosen).** The current
   token stays where it is and is the `default` connection. Nothing to migrate.
2. **kubectl's layout:** every connection in one list. More uniform, but it
   migrates everyone's file, and an older phctl would no longer find the token.
3. **One file per connection**, selected by a variable. Least code, but it is
   easy to lose track of the active account.

## Config file

`~/.config/phctl/config.yaml`, mode 0600, still written atomically:

```yaml
auth_token: <token>          # the "default" connection, as today
api_url: ""
output: table
current_context: client-x    # absent means default
contexts:                    # absent until a second connection is added
  client-x:
    auth_token: <token>
    account: contact@client-x.example
    api_url: https://...     # only when not the standard URL
```

- `default` is reserved and means the top-level token.
- The account of `default` is stored in a top-level `account` key, written only
  once a second connection exists.
- `output` and `update_check` stay global.
- Names: 1 to 63 characters from `a-z 0-9 . _ -`, starting with a letter or digit.
- An older phctl keeps using `default`. If it saves the file, it drops the
  `contexts` section; the README says so.

## Commands

| Command | Effect |
|---|---|
| `phctl auth login --context NAME` | Adds the connection, or renews its token. Also on `auth init` and `auth set`. |
| `phctl context list` | Name, account, and which one is active. |
| `phctl context use NAME` | Makes it active. |
| `phctl context delete NAME` | Asks first, then removes it from this machine. |
| `phctl ... --context NAME` | Uses it for this command only. |

- Adding a connection does not make it active. The output says which one is
  active and gives the `context use` command.
- `auth init`, `auth set` and `auth login` without `--context` act on the active
  connection, which is `default` for everyone with one account. They follow
  `PHCTL_CONTEXT` too.
- If there is no `default` token yet, `auth login --context NAME` creates NAME
  and makes it active, so the next command works.
- `context delete` does not revoke the token on the server, and says so. Deleting
  the active context makes `default` active. `default` can be deleted only when
  it is not active.
- An unknown name is an error that lists the saved names. It never falls back
  to another account.
- `context list` follows `-o json|yaml` and never prints tokens, not even masked.
- `auth status` shows the context and account when several connections are saved.

## Which connection is used

First match wins:

1. `--context NAME`
2. `PIDGINHOST_API_TOKEN`
3. `PHCTL_CONTEXT`
4. `current_context`
5. `default`

API URL:

- With `--context`, the connection's own URL. `PIDGINHOST_API_URL` is ignored.
- Otherwise `PIDGINHOST_API_URL` if set, as today; then the connection's URL.
- `PIDGINHOST_API_TOKEN` without `PIDGINHOST_API_URL` uses the top-level
  `api_url`, as today, never a context's URL.
- Logging in again to a named context always uses that context's own URL.
- A context being created uses `PIDGINHOST_API_URL`, then the top-level
  `api_url`, then the standard URL. It stores the result if it is not standard,
  so the token is later sent to the server that issued it.

The connection is chosen once, when the command starts. Switching the active
connection in another terminal does not affect a command that is waiting for an
answer.

## Safety

These apply only when at least two connections are saved, or when the command is
adding the second one.

**Account lookup.** After a login, phctl calls `GET /api/account/session/` with
the new token and stores `account_email`. When the second connection is added it
also looks up `default`.

- A 401 for the new token is an error and nothing is saved.
- Any other failure while adding a connection saves it with a warning and no
  account. `context list` retries missing accounts and shows `-` if it cannot.
- While `PIDGINHOST_API_URL` differs from the saved URL of `default`, its account
  is not looked up: the token may be from either server.

**Overwrite protection.** Replacing a saved token with one from a different
account is refused unless `-f` is given. The error names both accounts and shows
the command that saves the new login as a separate connection.

- A login that `PIDGINHOST_API_URL` sends to another server than the saved one is
  refused too, whatever the accounts are.
- If the new token's account cannot be checked, the replacement is refused too.
- If the old account is unknown and its token no longer works, the replacement
  goes ahead: there is nothing left to lose.
- A refused browser login leaves an unused token on the server. The message says
  it can be deleted from the panel.

**Confirmation prompts** start with the account:

```
[client-x: contact@client-x.example] Delete server 123? [y/N]:
```

When the token comes from `PIDGINHOST_API_TOKEN`, the label is
`[PIDGINHOST_API_TOKEN]`. The `phctl update` prompt has no label, since it does
not touch an account.

## Where it goes in the code

- `internal/config`: the new fields, selection, and saving one connection
  without touching the others. `config.Load()` keeps returning the resolved
  token and URL, so the API callers do not change.
- `cmd/root.go`: the `--context` flag, passed to `config` before any command runs.
- `cmd/context`: the new command group.
- `cmd/auth`: `--context`, account lookup, overwrite protection.
- `internal/confirm`: the label, set in one place, so the existing
  confirmations do not change one by one.

## Testing

Test first. Cases that must be covered:

- One connection: the config file after `auth login`, `init` and `set` is
  byte-for-byte what it is today, no lookup is made, and prompts are unchanged.
- A config file written by the current release loads unchanged.
- Every step of the selection order, including `--context` over both
  environment variables.
- A saved context token is never sent to another context's URL, and the
  environment token is never sent to a context's URL.
- Saving one connection leaves the others intact.
- Overwrite protection: same account, different account, `-f`, failed lookup.
- Unknown name, invalid name, deleting the active context.
- No command prints a token.

The existing CI gates stay as they are, including the coverage threshold.

## Documentation and release

README (a short "Several accounts" section after Authentication), CHANGELOG, and
a minor version.

## Left to the builder

Exact wording of messages, column layout, internal names, and how the label
reaches `internal/confirm`.
