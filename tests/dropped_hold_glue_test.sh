#!/usr/bin/env bash
# dropped_hold_glue_test.sh — merge's dropped_hold (bin/lib/merge.sh) is glue around the binary's
# _dropped-hold entry, and fails closed: an entry that fails, or prints no outcome merge can read, holds
# the PR unchecked, records the hold on the item in review and writes hold=dropped-lines, so a broken
# binary never lets a PR past the dropped-lines check. The binary here is a wrapper that answers
# _dropped-hold as each case says and passes every other entry to make test's binary. On
# merge_fixture.sh, as merge_test.sh is; merge_rules_gates_test.sh holds the hold's real outcomes.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

# The wrapper: _dropped-hold prints ${ROOT}/hold.out and exits ${ROOT}/hold.rc; any other entry runs the
# real binary. SWARMDEV_BIN names the real one under make test.
[[ -x "${SWARMDEV_BIN:-}" ]] || { echo "FAIL dropped_hold_glue_test.sh needs SWARMDEV_BIN, as make test sets it"; exit 1; }
# shellcheck disable=SC2016 # the wrapper's own $1, $(...) and $@
printf '#!/bin/sh\nif [ "$1" = _dropped-hold ]; then cat %q; exit "$(cat %q)"; fi\nexec %q "$@"\n' \
  "${ROOT}/hold.out" "${ROOT}/hold.rc" "${SWARMDEV_BIN}" > "${ROOT}/wrapped"
chmod +x "${ROOT}/wrapped"
ST="${P}/.swarm/board-state/stories/s"
# hold <exit> [line]... — the wrapper's _dropped-hold prints the lines and exits <exit>; then merge.
hold() {
  printf '%s\n' "${@:2}" > "${ROOT}/hold.out"; echo "$1" > "${ROOT}/hold.rc"
  fresh; merge SWARMDEV_BIN="${ROOT}/wrapped" "${URL}"
}
recorded() { grep -qF "protected: ${URL} ${H1} " "${ST}" && grep -qF "$1" "${ST}"; }
# last_merge — the last merge line of events.tsv.
last_merge() { awk -F'\t' '$2 == "merge" { l = $0 } END { print l }' "${P}/.swarm/events.tsv"; }
held_field() { grep -q 'hold=dropped-lines' <<< "$(last_merge)"; }
no_hold_field() { ! grep -q 'hold=' <<< "$(last_merge)"; }

UNCHECKED="merge: held: s (dropped base lines unchecked: _dropped-hold exited"
for c in "1|exits 1, printing nothing" "0 nonsense|prints a kind merge does not know" "0 pass x|prints a record line that is neither - nor =" \
         "137 pass - |is killed after printing a pass"; do
  args="${c%%|*}"; name="${c#*|}"
  # shellcheck disable=SC2086 # the case's exit and lines, split on purpose
  hold ${args}
  refused "the entry ${name}" "${UNCHECKED}"
  check "the entry ${name}: holds with the user's step" said "with no outcome merge can read); the user checks the merge by hand and merges it, or runs swarm.sh merge again"
  check "the entry ${name}: recorded on the item in review" recorded "dropped base lines unchecked: _dropped-hold exited"
  check "the entry ${name}: hold=dropped-lines" held_field
done

# A good outcome is passed on: a pass merges, a hold holds with its what, a refusal refuses with no hold.
hold 0 pass = ""
is "a pass: exits 0" 0 "${rc}"
check "a pass: merged" merged
hold 0 held "=dropped base lines: 1, first f: x" "dropped base lines: 1, first f: x"
refused "a hold" "merge: held: s (dropped base lines: 1, first f: x); the builder restores them in a commit of its own"
check "a hold: recorded" recorded "dropped base lines: 1, first f: x"
hold 0 refuse - "the head moved: review the new head"
refused "a refusal" "merge: the head moved: review the new head"
check "a refusal: no hold=" no_hold_field

finish dropped-hold-glue
