# Publish a static website

Start with a built directory such as `dist/` or a ZIP or tar.gz archive.
Choose a site where replacing the live version is intended. Publishing can
prune older versions when space runs low. Keep your own copy.

## Try it locally

Use matching feature checkouts of phctl, phpanel and phpanel-server-agent.
From the CLI checkout, with Go 1.27, Python 3 and local Docker installed, run

```sh
bash scripts/static-site-test/run.sh ../phpanel ../phpanel-server-agent
```

To test dedicated nodes, use a panel checkout with the static node and
plan migrations, plus an agent with the static profile. Run

```sh
PHCTL_TEST_STATIC_NODE=1 bash scripts/static-site-test/run.sh ../phpanel ../phpanel-server-agent
```

This creates a static plan and a one-site account through the panel service.
The agent checks the panel's tenant message against its static profile.
The test checks the unpublished page, publishes through the same deploy URL
and checks a redirect from the extra name with its path and query intact.
The local adapter passes protobuf messages in place of the enrollment and
control channel. DNS, certificate issuance and cloud billing stay outside
the test.

The build may fetch dependencies and a Debian image. The test itself has no
external network and uses no cloud account. It starts PostgreSQL, the panel's
HTTPS routes and deployment runner, the agent's gRPC site service and file
worker, and nginx inside a temporary container. It uses a test account and
a scoped token. A test adapter passes the first domain update to the nginx
provisioner. No production enrollment, DNS, ACME or billing is involved.

Check for `PASS: deploy, update, rollback and rejected version`. The test
requests the page, a JavaScript asset and a nested route over HTTP. Edit
`scripts/static-site-test/check.sh` to try other files or assertions.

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
phctl static sites --service 42
phctl static deploy dist --service 42 --site docs.example.com --note "First build"
phctl static releases --service 42 --site docs.example.com -o json
phctl static activate "$RELEASE_ID" --service 42 --site docs.example.com
```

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
