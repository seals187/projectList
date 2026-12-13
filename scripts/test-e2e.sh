#!/bin/sh
# Browser tests (Playwright, web/e2e) in Docker against a throwaway app:
# builds the :dev image, starts it with an empty database and a test admin,
# runs the tests in the Playwright image, removes the app again. The local
# container "projectlist" and its data are not touched.
# usage: scripts/test-e2e.sh ["<playwright args>"]   e.g. "e2e/simple-list.spec.ts -g section"
# The last line is "RESULT: ok" or "RESULT: FAIL (exit N)" with the failing lines;
# traces of failed tests: web/e2e/.results (npx playwright show-trace <zip>).
set -e
export MSYS_NO_PATHCONV=1 # Git Bash: pass /tmp/… and /projectlist to Docker unchanged
cd "$(dirname "$0")/.."
. scripts/result.sh
IMAGE=ghcr.io/seals187/projectlist:dev
NET=projectlist-e2e
APP=projectlist-e2e-app
EMAIL=e2e@example.test
PASSWORD=e2e-password-1234

docker build -q -t "$IMAGE" . >/dev/null
cleanup() { docker rm -f "$APP" >/dev/null 2>&1 || true; docker network rm "$NET" >/dev/null 2>&1 || true; }
trap cleanup EXIT
cleanup
docker network create "$NET" >/dev/null
docker run -d --name "$APP" --network "$NET" -e DB_PATH=/tmp/e2e.db -e LISTEN_ADDR=:8080 -e COOKIE_SECURE=false \
  -e ADMIN_EMAIL="$EMAIL" -e ADMIN_PASSWORD="$PASSWORD" "$IMAGE" >/dev/null
i=0
until docker exec "$APP" /projectlist healthcheck >/dev/null 2>&1; do
  i=$((i + 1))
  [ "$i" -lt 30 ] || { docker logs "$APP"; echo "RESULT: FAIL (app did not start)"; exit 1; }
  sleep 1
done

cd web
# node_modules in its own volume: the Playwright image is glibc, test-web.sh's is musl
run_with_result 'FAIL|failed|Error:|✘' \
  docker run --rm --network "$NET" --ipc=host -v "$(pwd -W 2>/dev/null || pwd):/web" -w /web \
  -v projectlist-e2enm:/web/node_modules -v projectlist-npm:/root/.npm \
  -e E2E_BASE_URL="http://$APP:8080" -e E2E_EMAIL="$EMAIL" -e E2E_PASSWORD="$PASSWORD" \
  mcr.microsoft.com/playwright:v1.66.0-noble \
  sh -c "[ package-lock.json -ot node_modules/.installed ] || { npm ci --no-audit --no-fund >/dev/null && touch node_modules/.installed; }; npx playwright test $1"
