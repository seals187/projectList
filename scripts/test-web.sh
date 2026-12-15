#!/bin/sh
# Runs frontend checks in Docker (no Node needed on the host). node_modules
# lives in a named volume (Linux binaries), separate from the host's.
# usage: scripts/test-web.sh ["<command>" | quick]   default: svelte-check + vitest (all)
# e.g.   scripts/test-web.sh "npx vitest run src/lib/projectQuery.test.ts"
#        scripts/test-web.sh quick   only the tests that import a file changed since
#                                    the last commit (vitest related), no svelte-check:
#                                    while working; the full run before a commit
# The last line is "RESULT: ok" or "RESULT: FAIL (exit N)" with the failing lines.
set -e
cd "$(dirname "$0")/.."
. scripts/result.sh
cmd=$1
if [ "$cmd" = quick ]; then
  changed=$( { git diff --name-only HEAD -- web/src web/e2e; git ls-files --others --exclude-standard -- web/src; } \
    | grep -E '\.(ts|svelte)$' | sed 's#^web/##' | sort -u | tr '\n' ' ')
  [ -n "$changed" ] || { echo "no changed frontend files"; echo "RESULT: ok"; exit 0; }
  cmd="npx vitest related --run --passWithNoTests $changed"
fi
cd web
run_with_result 'FAIL|Error:|svelte-check found [1-9]' \
  docker run --rm -v "$(pwd -W 2>/dev/null || pwd):/web" -w /web \
  -v projectlist-webnm:/web/node_modules -v projectlist-npm:/root/.npm \
  node:26-alpine sh -c "[ package-lock.json -ot node_modules/.installed ] || { npm ci --no-audit --no-fund >/dev/null && touch node_modules/.installed; }; npx svelte-kit sync && ${cmd:-npm run check -- --threshold error && npm test}"
