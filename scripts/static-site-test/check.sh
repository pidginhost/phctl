#!/usr/bin/env bash
set -euo pipefail
export PHCTL_NO_UPDATE_CHECK=1
site() {
    /fixture/phctl static --deploy-url "$DEPLOY_URL" --ca-file /tmp/test-ca.pem -o json --timeout 40s "$@"
}
check() {
    for attempt in {1..30}; do
        if [[ "$(curl -fsS -H 'Host: demo.example.test' "http://127.0.0.1/$1")" == "$2" ]]; then
            echo "nginx /$1 returned $2"
            return
        fi
        sleep 0.1
    done
    echo "Expected /$1 to return $2" >&2
    exit 1
}
mkdir dist
printf 'first' > dist/index.html
printf 'spa = true\n' > dist/pidgin.toml
printf 'asset' > dist/app.js
dd if=/dev/urandom of=dist/blob bs=1048576 count=9 status=none
site deploy dist --note first > first.json
first="$(jq -er 'select(.state=="active") | .id' first.json)"
site status "$first" | jq -e --arg v "$first" '.state=="active" and .id==$v'
check '' first
check app.js asset
curl -fsS -H 'Host: demo.example.test' http://127.0.0.1/blob | cmp - dist/blob
echo 'The served 9 MiB asset matches the build.'
check deep/link first
printf 'second' > dist/index.html
tar czf next.tar.gz -C dist index.html app.js
site deploy next.tar.gz --note second > second.json
second="$(jq -er 'select(.state=="active") | .id' second.json)"
[[ "$first" != "$second" ]]
check '' second
site releases | jq -e --arg v "$second" 'length==2 and any(.[]; .live and .id==$v)'
site activate "$first" --force | jq -e --arg v "$first" '.live and .id==$v'
check '' first
check deep/link first
printf 'spa = [\n' > dist/pidgin.toml
if site deploy dist >bad.json 2>bad.log; then
    echo 'invalid configuration was accepted' >&2
    exit 1
fi
grep -q 'config_invalid' bad.log
check '' first
echo 'PASS: deploy, update, rollback and rejected version'
