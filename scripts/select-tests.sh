#!/usr/bin/env bash
# select-tests.sh --run — a stand-in for the test selector that is gone, for an agent whose brief still names
# it. It runs go test over the folders of the .go files changed since the merge base with origin/main,
# committed or not, that still hold one, but for ./cmd/swarm, whose tests take many minutes: it prints the
# command to run there. A TERM, INT or HUP ends the test binaries too, which a kill of go alone leaves
# running, and exits 128+N. guard-make-test-delete removes this file.
set -euo pipefail
[[ "$*" == --run ]] || { echo "usage: scripts/select-tests.sh --run" >&2; exit 2; }
cd "$(git rev-parse --show-toplevel)"
base="$(git merge-base HEAD origin/main)" || { echo "select-tests: HEAD has no merge base with origin/main" >&2; exit 1; }
changed="$(git diff --name-only --no-renames "${base}" -- '*.go'; git ls-files -o --exclude-standard -- '*.go')"
go_test=(go test -p 4 -parallel 4 -timeout 30m) dirs=()
while IFS= read -r d; do
  if [[ "${d}" == ./cmd/swarm ]]; then echo "select-tests: ./cmd/swarm is left out: run ${go_test[*]} -run '<your tests>' ./cmd/swarm"
  elif [[ "${d}/" != */testdata/* ]] && compgen -G "${d}/*.go" > /dev/null; then dirs+=("${d}"); fi
done <<< "$(sed -nE 's,^(.*/)?[^/]+$,./\1,; s,/$,,p' <<< "${changed}" | sort -u)"
[[ ${#dirs[@]} -gt 0 ]] || { echo "select-tests: no changed Go package is left to run"; exit 0; }
# stop <signal number> — TERM the run's process group, KILL what is left of it after 5 s, and exit 128+N.
stop() {
  trap '' TERM INT HUP
  kill -TERM -- "-$!" 2> /dev/null || true
  for ((i = 50; i > 0; i--)); do kill -0 -- "-$!" 2> /dev/null || break; sleep 0.1; done
  kill -KILL -- "-$!" 2> /dev/null || true
  exit $((128 + $1))
}
trap 'stop 15' TERM; trap 'stop 2' INT; trap 'stop 1' HUP
echo "select-tests: ${go_test[*]} ${dirs[*]}"
set -m   # go test leads a process group of its own, which stop ends
env -u SWARM_PROJECT -u HERDR_ENV -u HERDR_SOCKET_PATH "${go_test[@]}" "${dirs[@]}" < /dev/null &
wait "$!"
