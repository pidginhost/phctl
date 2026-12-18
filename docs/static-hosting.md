# Publish a static website

Start with a built directory such as `dist/` or a ZIP or tar.gz archive.
Choose a site where replacing the live version is intended. Publishing can
prune older versions when space runs low. Keep your own copy.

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

For multiple active subscriptions, use `phctl static services` to get the IDs.
Specify `--service 42` when listing or adding sites. For an existing site,
phctl matches its primary domain across subscriptions. If any list is
unavailable or the match is ambiguous, give the service ID explicitly.
Changing the subscription label does not affect selection. Scoped CI tokens
continue to use `--deploy-url` without any subscription lookup.

Both `deploy` and `activate` ask for confirmation and wait for a live release.
Use `--force` to skip the prompt in scripts. The first activation can take
time while the site comes online.

A timeout does not cancel a deployment on the server. Use `status` with
the deployment ID from the upload error and check `releases`
before retrying. The default timeout is 20 minutes. Use `--timeout 5m` to
change it. To use a private CA, `--ca-file PATH` selects the PEM bundle
trusted for both API and upload requests.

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
