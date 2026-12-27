# Publish a static website

Start with a built directory such as `dist/` or a ZIP or tar.gz archive.
A site keeps its live version. Whether it also keeps earlier versions is
chosen per hosting service, see [Earlier versions](#earlier-versions). A hosting
server that does not offer this choice yet keeps one rollback. Keep your own
backup.

## Test publishing locally

The panel repository runs the isolated publishing test. From its root,
pass the CLI and server agent checkouts in that order. The second command
exercises a dedicated static node.

```sh
bash scripts/static-site-test/run.sh ../phctl ../phpanel-server-agent
PHCTL_TEST_STATIC_NODE=1 bash scripts/static-site-test/run.sh ../phctl ../phpanel-server-agent
```

The test uses local Docker and a test account. Building and unit testing
phctl requires only this checkout.

## With a single-site token

On a hosting plan, enable static hosting on an existing domain. On a
static plan, add a domain. Create a token for that site. Put the secret in the masked `SITE_TOKEN`
environment variable. Use the deploy URL shown with it, or build it from
the trusted HTTPS account origin and domain UUID. This path is independent
of the signed-in phctl account. Only use a URL from the panel you trust.

```sh
DEPLOY_URL="https://panel.example.com/api/account/domains/$DOMAIN_ID/static-site/deploys"
phctl static deploy dist --deploy-url "$DEPLOY_URL" --force --note "First build"
phctl static releases --deploy-url "$DEPLOY_URL"
phctl static status "$DEPLOY_ID" --deploy-url "$DEPLOY_URL"
phctl static activate "$RELEASE_ID" --deploy-url "$DEPLOY_URL"
```

## With a PidginHost account

This path needs a static hosting subscription and the portal's static API
connected to a panel with service access. It is staff-only during the beta.
Use a saved connection as usual, including `--context NAME` if needed.

```sh
phctl static services
phctl static sites
phctl static add docs.example.com
phctl static deploy dist --site docs.example.com --note "First build"
phctl static releases --site docs.example.com -o json
phctl static activate "$RELEASE_ID" --site docs.example.com
```

A subscription can start empty. If `add` requests a DNS TXT record, publish
the exact name and value shown and repeat the same command after propagation.
Connect the site's address using the DNS information in your hosting panel.

In `phctl static services`, **Billing** describes your subscription. In
`phctl static sites`, **Publication** describes the deployed version. Check
**Hosting** in either list to see whether the account is paused. For example,
`suspended` with reason `bandwidth` means the traffic limit has been reached.
The live version stays in place. If the current account state cannot be
confirmed, the table shows `unknown`. On supported servers, JSON and YAML
include `hosting.state`, `hosting.reason` and `hosting.checked_at`.

For multiple active subscriptions, use `phctl static services` to get the IDs.
Specify `--service 42` when listing or adding sites. For an existing site,
phctl matches its primary domain across subscriptions. If any list is
unavailable or the match is ambiguous, give the service ID explicitly.
Changing the subscription label does not affect selection. Scoped CI tokens
continue to use `--deploy-url` without any subscription lookup.

### Manage a site

These commands need a signed-in account. A site token with `--deploy-url` can
only deploy, activate a version and read versions and deployment states.

```sh
phctl static site --site docs.example.com
phctl static update-site --site docs.example.com --spa on
phctl static update-site --site docs.example.com --canonical www.docs.example.com
phctl static update-site --site docs.example.com --no-canonical
phctl static delete-release "$RELEASE_ID" --site docs.example.com
phctl static delete-site --site docs.example.com
```

`update-site` changes one setting at a time. `--spa` takes `auto`, `on` or
`off`. A `pidgin.toml` in the live version overrides it. `--canonical` redirects
the other names to one name of the site. `--no-canonical` serves the site on
every name. The live version cannot be deleted. Deleting a site also deletes
its versions and names.

A site can answer on more names:

```sh
phctl static names --site docs.example.com
phctl static add-name www.docs.example.com --site docs.example.com
phctl static prove-name www.docs.example.com --site docs.example.com
phctl static delete-name www.docs.example.com --site docs.example.com
```

If `add-name` or `prove-name` requests a DNS TXT record, publish the exact name
and value shown and repeat the same command. A proved name cannot be taken by
another customer. The main name of a site goes away only with the site.

Create the CI token for `--deploy-url` here or in the hosting panel:

```sh
phctl static tokens --site docs.example.com
phctl static create-token CI --expires-on 2027-06-30 --site docs.example.com
phctl static delete-token "$TOKEN_ID" --site docs.example.com
```

The secret is in the output of `create-token` and is shown only once. Store it
as the masked `SITE_TOKEN` variable. The token works through the given day, at
most one year from now.

Every delete command asks for confirmation. If a change ends with
`panel_unavailable`, the server can still finish it later. This includes
`activate` and `revisions off`. Check `site`, `names`, `releases` or
`revisions` before you repeat it.

### Earlier versions

With earlier versions on, you can go back to one of the last 5 versions of each
site without uploading it again. They use the space of your subscription. Only
files that changed are stored, and the oldest are removed when space runs out.
This does not replace a backup.

```sh
phctl static revisions
phctl static revisions on
phctl static revisions off
```

The switch applies to every site on the hosting service, so these commands take
`--service`, not `--site`. They need a signed-in account. A site token cannot
read or change the switch.

`revisions` shows whether the switch is on, the number of earlier versions and
the space they use. The number and space are `unknown` (`null` in JSON and
YAML) while the hosting server does not answer. New subscriptions start with
the switch off. A subscription that already had a published site when its
server began to offer the choice starts with it on.

Turning the switch on keeps versions from the next publish on. Turning it off
deletes the kept versions of all sites. It asks first, with their number and
space. Scripts need `--force`: without it and with empty input, the question is
declined and the command exits 0 with nothing changed. If the output says the hosting server
has not confirmed the choice yet, the choice is stored and the server applies it
when it can.

`phctl static releases` shows in the SPACE column what each earlier version
takes by itself. JSON and YAML give it as `stored_bytes`. It is `unknown`
(`null`) when the server does not send it, and `-` (`0`) when it is
zero or not measured yet.

### Going back to an incomplete version

A version is marked `incomplete` when files it needs can no longer be brought
back as they were, for example because they were edited or deleted over SFTP or
in the file manager. `activate` then lists the files and asks before it goes
ahead. Changed files stay as they are now and missing files stay out.

`--force` does not accept an incomplete version. A script needs `--force`, and
`--accept-incomplete` to accept one; with `--force` alone the command fails and
nothing changes. Without `--force` and with empty input, the first question is
declined and the command exits 0 with nothing changed.

```sh
phctl static activate "$RELEASE_ID" --site docs.example.com --force --accept-incomplete
```

### Confirmation and waiting

Both `deploy` and `activate` ask for confirmation and wait for a live release.
Scripts need `--force`: without it and with empty input, the question is
declined and the command exits 0 with nothing changed. An incomplete version
needs `--accept-incomplete` as well. The first activation can take
time while the site comes online.

A timeout does not cancel a deployment on the server. Use `status` with
the deployment ID from the upload error and check `releases`
before retrying. The default timeout is 20 minutes. Use `--timeout 5m` to
change it. To use a private CA, `--ca-file PATH` selects the PEM bundle
trusted for both API and upload requests.

## Directory deployments are incremental by default

Build the **complete** site locally and run the same command for the first
publish and later updates.

```sh
phctl static deploy dist --site docs.example.com
```

With a scoped CI token, use `--deploy-url "$DEPLOY_URL"` in place of
`--site docs.example.com`. This works on a clean runner. A compatible server
returns a file inventory for the current site. The first upload to an empty
site is a full ZIP. Later uploads send changed files in full, plus small
references to unchanged files at the same paths. Include `pidgin.toml` in
every build that needs it. Renames upload the file again. Omitting a file
removes it from the next version. Never point this command at a folder
containing only your edits.

If the complete file list, file contents and `pidgin.toml` match, phctl
confirms the release is still live and keeps it. No upload ticket is opened
and earlier versions stay as they are. JSON output includes `"unchanged": true`
and the existing release ID. A new note alone does not update that release.
If the inventory is partial, phctl still publishes a version. This can
happen with symlinks, filtered builds or a custom publish folder.

When files are reused, the CLI reports their count and upload size on
stderr in table mode.
It still reads the local files, and the node checks their contents. A smaller
transfer does not guarantee a smaller disk quota charge. Leave room for
the incoming version beside the live one. If another publish wins, check the live
version before retrying. If the inventory is unavailable or invalid, phctl
stops before uploading. To send a complete directory without fetching an
inventory, run `phctl static deploy dist --site docs.example.com --full`.
Prebuilt ZIP and tar.gz archives always upload in full.

The default upload limit is 512 MiB. The operator can allow up to 1,100 MiB
to accommodate an incompressible 1 GiB build plus ZIP overhead. Extracted
size, file count and plan quota still apply to the complete build.

## What gets published

Place `index.html` at the root of your built site. For a single-page app,
put `spa = true` in `pidgin.toml` beside it. Check the directory for secrets,
drafts and source files. Directory mode refuses symlinks, hidden entries
except `.well-known`, and common private key names. It creates a temporary
ZIP and removes that copy when done. Existing archives are uploaded as
supplied. Inspect them before deployment.

The CLI checks the ticket limits, uploads in bounded slices, verifies each
acknowledgment and sends the SHA-256 digest. Check your public URL separately
to verify DNS, caching and TLS.
