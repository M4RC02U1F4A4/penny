#!/usr/bin/env bash
# Starts a Penny image the way production runs it and checks it works:
#   1. read-only root, no capabilities, /data on a tmpfs owned by the runtime
#      user: it logs the expected version, /healthz answers (and so does
#      `penny healthcheck`, the image's HEALTHCHECK), the page and an
#      app route are served, the API answers 401 as problem+json with
#      no-store, the first user can register and sign in, and a transaction
#      can be written and read back;
#   2. SIGTERM stops it cleanly;
#   3. a configuration it cannot use stops it with exit code 2 and a message
#      naming the variable.
# Usage: smoke-test.sh IMAGE VERSION [PORT]
set -euo pipefail

image=${1:?usage: smoke-test.sh IMAGE VERSION [PORT]}
version=${2:?usage: smoke-test.sh IMAGE VERSION [PORT]}
port=${3:-18080}
name="penny-smoke-$$"
base="http://127.0.0.1:${port}"
jar=$(mktemp)

cleanup() {
  docker rm -f "$name" "${name}-config" >/dev/null 2>&1 || true
  rm -f "$jar"
}
trap cleanup EXIT

fail() {
  echo "::error::$*"
  docker logs "$name" 2>&1 || true
  exit 1
}

docker run -d --name "$name" \
  --read-only --cap-drop ALL --security-opt no-new-privileges:true \
  --tmpfs /data:uid=65532,gid=65532 \
  -e PENNY_SECURE_COOKIES=false \
  -p "127.0.0.1:${port}:8080" \
  "$image" >/dev/null

health=""
for _ in $(seq 1 30); do
  if health=$(curl -fsS "${base}/healthz" 2>/dev/null); then
    break
  fi
  sleep 1
done
case "$health" in
  *'"status":"ok"'*"\"version\":\"${version}\""*) echo "healthz: ok, version ${version}" ;;
  *) fail "/healthz did not answer ok with version ${version}: ${health}" ;;
esac

docker logs "$name" 2>&1 | grep -q "\"msg\":\"listening\".*\"version\":\"${version}\"" \
  || fail "the start line does not report version ${version}"

docker exec "$name" /penny healthcheck || fail "/penny healthcheck failed inside the container"
echo "healthcheck command: ok"

page=$(curl -fsS "${base}/") || fail "GET / failed"
case "$page" in
  *"<title>Penny</title>"*) echo "page: served" ;;
  *) fail "GET / is not the app's page" ;;
esac
code=$(curl -s -o /dev/null -w '%{http_code}' "${base}/movimenti")
[ "$code" = "200" ] || fail "an app route answered ${code}, want 200 (the app's page)"
echo "app route: served"

headers=$(curl -s -D - -o /dev/null "${base}/api/v1/me")
echo "$headers" | grep -q '^HTTP/1.1 401' || fail "GET /api/v1/me without a session is not 401"
echo "$headers" | grep -qi '^content-type: application/problem+json' || fail "the 401 is not problem+json"
echo "$headers" | grep -qi '^cache-control: no-store' || fail "the 401 is not no-store"
echo "API: 401 problem+json, no-store"

curl -fsS "${base}/api/v1/openapi.json" | grep -q '"openapi":"3.1.0"' || fail "no OpenAPI document"
echo "OpenAPI: served"

json=(-H 'Content-Type: application/json' -b "$jar" -c "$jar")
curl -fsS "${json[@]}" -X POST "${base}/api/v1/auth/register" \
  -d '{"username":"alice","password":"una password lunga"}' | grep -q '"role":"admin"' \
  || fail "the first user did not become administrator"
account=$(curl -fsS "${json[@]}" -X POST "${base}/api/v1/accounts" \
  -d '{"name":"Conto corrente","kind":"cash","subtype":"current","opening_balance":100000}' \
  | sed -E 's/.*"id":"([^"]+)".*/\1/') || fail "creating an account failed"
curl -fsS "${json[@]}" -X POST "${base}/api/v1/transactions" \
  -d "{\"account_id\":\"${account}\",\"date\":\"$(date -u +%Y-%m-%d)\",\"amount\":-6412,\"merchant\":\"Supermercato\"}" >/dev/null \
  || fail "creating a transaction failed"
curl -fsS "${json[@]}" "${base}/api/v1/accounts/${account}" | grep -q '"balance":93588' \
  || fail "the balance does not reflect the transaction"
echo "API: register, account, transaction, balance"

docker stop "$name" >/dev/null
docker logs "$name" 2>&1 | grep -q '"msg":"stopped"' || fail "no clean stop on SIGTERM"
echo "SIGTERM: clean stop"

# It must stop at once; a binary that starts anyway would hang the job.
# `timeout` stops the client only (exit 124), cleanup removes the container.
set +e
out=$(timeout 60 docker run --rm --name "${name}-config" -e PENNY_LOG_LEVEL=verbose "$image" 2>&1)
code=$?
set -e
echo "$out"
[ "$code" -ne 124 ] || fail "a bad configuration was still running after 60 s, want exit 2"
[ "$code" -eq 2 ] || fail "bad configuration exited with $code, want 2"
case "$out" in
  *PENNY_LOG_LEVEL*) echo "bad configuration: exit 2, variable named" ;;
  *) fail "bad configuration message does not name PENNY_LOG_LEVEL" ;;
esac

echo "Image ${image} starts, serves and stops as expected."
