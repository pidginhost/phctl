#!/usr/bin/env bash
# Run from the CLI checkout with paths to the panel and node checkouts.
set -euo pipefail
panel="$(cd "${1:?pass the panel checkout}" && pwd)"
node="$(cd "${2:?pass the agent checkout}" && pwd)"
cd "$(dirname "$0")/../.."
here="$PWD/scripts/static-site-test"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
arch="$(docker info --format '{{.Architecture}}')"
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "Unsupported Docker architecture $arch" >&2; exit 1 ;;
esac
export CGO_ENABLED=0 GOOS=linux GOARCH="$arch" GOWORK=off
go build -o "$work/phctl" .
# Add test files at compile time. No edits to either checkout.
python3 - "$panel" "$node" "$here" "$work" <<'PY'
import json, os, pathlib, sys
panel, node, here, work = map(pathlib.Path, sys.argv[1:])
for name, folder in [('agent',node/'internal/sites'),('panel',panel/'core/internal/api/account')]:
    overlay = {'Replace':{str(folder/'phctl_static_test.go'):str(here/'testdata'/f'{name}.go')}}
    if name == 'panel':
        profile = 'dedicated' if os.getenv('PHCTL_TEST_STATIC_NODE') == '1' else 'hosting'
        overlay['Replace'][str(folder/'phctl_profile_test.go')] = str(here/'testdata'/f'{profile}.go')
    (work/f'{name}.json').write_text(json.dumps(overlay))
PY
(cd "$node" && go test -c -overlay "$work/agent.json" -o "$work/worker.test" ./internal/sites)
(cd "$work" && unset GOWORK && go work init "$node" "$panel"/{core,pkg/agentclient,pkg/appsdk,pkg/metrics,pkg/updater,apps/db-manager,apps/file-manager,apps/dns-manager,apps/webmail,deploy/combined})
(cd "$panel/core" && GOWORK="$work/go.work" go test -c -overlay "$work/panel.json" -o "$work/panel.test" ./internal/api/account)
cp "$here/check.sh" "$work"
docker build -t phctl-static-test:local - < "$here/Dockerfile"
docker run --rm --network none -e PHCTL_TEST_STATIC_NODE="${PHCTL_TEST_STATIC_NODE:-0}" -v "$work:/fixture:ro" -v "$panel/core/migrations:/sql:ro" \
  phctl-static-test:local bash -eo pipefail -c '
    install -m 755 /fixture/worker.test /usr/local/bin/worker.test
    pg_ctlcluster 15 main start
    runuser -u postgres -- createuser root
    runuser -u postgres -- createdb -O root static_test
    for migration in /sql/*.up.sql; do echo "BEGIN;"; cat "$migration"; echo; echo "COMMIT;"; done | psql -X -q -v ON_ERROR_STOP=1 static_test
    cd /tmp
    /fixture/panel.test -test.run "^TestCLIPublish$" -test.v -test.timeout 3m
  '
