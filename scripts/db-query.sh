#!/bin/sh
# Read-only SQL on the database of the local container "projectlist" (volume
# projectlist_projectlist-data): to see real data, e.g. what a user's lists
# look like. Opens the file read-only; the running app is not touched.
# usage: scripts/db-query.sh "<sql>"   e.g. scripts/db-query.sh "select id, title, display from checklists"
#        scripts/db-query.sh ".schema checklist_items"
# sqlite comes from a small local image (official Alpine + sqlite), built once
# on the first call and reused afterwards.
set -e
export MSYS_NO_PATHCONV=1 # Git Bash: pass /data/… to Docker unchanged
[ -n "$1" ] || { echo "usage: scripts/db-query.sh \"<sql>\""; exit 2; }
IMAGE=projectlist-sqlite:local
docker image inspect "$IMAGE" >/dev/null 2>&1 || printf 'FROM alpine:3.22\nRUN apk add --no-cache sqlite\n' | docker build -q -t "$IMAGE" - >/dev/null
docker run --rm -v projectlist_projectlist-data:/data:ro "$IMAGE" sqlite3 -readonly -header -column /data/projectlist.db "$1"
