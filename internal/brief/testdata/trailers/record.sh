#!/usr/bin/env bash
# record.sh — records what bash's brief_trailers (bin/lib/lifecycle.sh, as v0.48.2 has it) printed, one
# <case>.out file per case beside this script, for internal/brief's trailers_test.go to compare
# BriefTrailers with. A case is the files named for it: <case>.config holds commit_trailers, <case>.md the
# project's brief, and one that is missing is an empty setting or no brief file. brief-trailers-go moved
# the function to Go and deleted its bash, so this reads the bash from the tag. Run it from anywhere in a
# checkout that has the tag: bash internal/brief/testdata/trailers/record.sh
# shellcheck disable=SC2034 # the sourced brief_trailers reads the setting and the brief's path
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
scratch="$(mktemp -d)"
trap 'rm -rf "${scratch}"' EXIT
git -C "${here}" show v0.48.2:bin/lib/lifecycle.sh |
  sed -n '/^config_trailers() {/,/^}/p; /^brief_trailers() {/,/^}/p' > "${scratch}/trailers.sh"
# shellcheck source=/dev/null
source "${scratch}/trailers.sh"

for out in none config_only quoted placeholder colon_name both crlf shapes; do
  CFG_commit_trailers="$(cat "${here}/${out}.config" 2>/dev/null || true)"
  PROJECT_BRIEF="${here}/${out}.md"
  brief_trailers > "${here}/${out}.out"
done
