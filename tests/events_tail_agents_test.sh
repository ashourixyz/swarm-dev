#!/usr/bin/env bash
# events_tail_agents_test.sh — build.sh's events.tsv reader reads the outcome column through
# EVENT_OUTCOME_AWK's outcome(), so a key=value tail on a row changes nothing it decides. Over the
# fixture (events_tail_helpers.sh), once plain and once with a tail on every row: review_rounds gives
# the same answer for every target, and the plain run gives a non-trivial one for some target. The sign
# hold's reads of sign-blocked: and sign-clear: incidents are internal/stall's SignHeld, held by its own
# Go tests (internal/stall/held_test.go), and the wait's login-incident rule is internal/waitagent's
# LoginIncident, held by internal/waitagent/rules_test.go. And the writer contract: every fixture outcome written
# through append_event with k=v reads back through events_outcome.py as the outcome and {k: v}.
# The functions run in a copy of swarm.sh without its last line (main "$@"; exit), sourced in a
# stand-in project, beside a link to the real bin/lib.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
LIB="$(cd "${HERE}/../bin/lib" && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
unset HERDR_PANE_ID
# shellcheck source=tests/events_tail_helpers.sh
. "${HERE}/events_tail_helpers.sh"
fails=0

check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}
same() { # <got> <want>
  [[ "$1" == "$2" ]] || { diff <(printf '%s\n' "$2") <(printf '%s\n' "$1") >&2 || true; return 1; }
}

# The loader: swarm.sh up to its dispatch, which a source would run.
LOADER="${ROOT}/swarm/bin/swarm.sh"
mkdir -p "${LOADER%/*}" && ln -s "${LIB}" "${LOADER%/*}/lib" && ln -s "${LIB}/../settings" "${LOADER%/*}/settings"
# shellcheck disable=SC2016 # the line itself
[[ "$(tail -1 "${LIB}/../swarm.sh")" == 'main "$@"; exit' ]] \
  || { echo "FAIL swarm.sh no longer ends in main \"\$@\"; exit, so the loader cannot cut it"; exit 1; }
sed '$d' "${LIB}/../swarm.sh" > "${LOADER}"
# in_swarm <script> [arg...] — bash <script>, its args as $1..., in the cwd's project once swarm.sh's
# functions are loaded. With TAILED set, record_event writes a k=v field, as a writer that passes
# fields will.
in_swarm() {
  # shellcheck disable=SC2016 # expanded by the inner shell
  bash -c 'L="$1" S="$2"; shift 2; args=("$@"); set --; source "${L}"
    [[ -z "${TAILED:-}" ]] || record_event() { append_event "$1" "$2" "${3:-ok}" k=v || true; }
    set -- "${args[@]+"${args[@]}"}"; eval "${S}"' _ "${LOADER}" "$@"
}
SEP="$(PROJECT_DIR="${ROOT}/src" bash -c 'source "$1/agents.sh"; printf %s "${EVENT_SEP}"' _ "${LIB}")"
check "the separator is agents.sh's EVENT_SEP" same "${SEP}" " ~~ "
TAIL="${SEP}k=v"

# The fixture.
EV="${ROOT}/events.tsv"
cp "${EVENTS_FIXTURE}" "${EV}"
# pair <name> — ${ROOT}/<name>/plain/proj and ${ROOT}/<name>/tailed/proj over EV, the second with TAIL.
pair() {
  events_project "${ROOT}/$1/plain/proj" "${EV}" && events_project "${ROOT}/$1/tailed/proj" "${EV}" "${TAIL}"
}
TARGETS="$(cut -f3 "${EV}" | sort -u)"

# --- review_rounds: "<target> <review_rounds>". findings_told's count is the Go's now
# (internal/tellrounds' FindingsTold), whose own tests hold it over a tailed row.
COUNTS_SH="$(cat <<'SH'
while IFS= read -r t; do printf '%s %s\n' "${t}" "$(review_rounds "${t}")"; done <<< "$1"
SH
)"
pair counts
plain="$(cd "${ROOT}/counts/plain/proj" && in_swarm "${COUNTS_SH}" "${TARGETS}")"
tailed="$(cd "${ROOT}/counts/tailed/proj" && in_swarm "${COUNTS_SH}" "${TARGETS}")"
check "review_rounds gives the same for every target, plain and tailed" same "${tailed}" "${plain}"
check "review_rounds is past round 1 with a review started for some target, plain" \
  grep -qE ' ([2-9]|[1-9][0-9]+) [1-9][0-9]*$' <<< "${plain}"

# --- The writer contract over the fixture: each row's outcome, through append_event with k=v.
W="${ROOT}/write/proj"
events_project "${W}" /dev/null
WRITE_SH="$(cat <<'SH'
while IFS=$'\t' read -r _ c t _ o; do append_event "${c}" "${t}" "${o}" k=v; done < "$1"
SH
)"
(cd "${W}" && in_swarm "${WRITE_SH}" "${EVENTS_FIXTURE}")
readback() {
  python3 -c 'import sys
sys.path.insert(0, sys.argv[1])
from events_outcome import fields, outcome
want = [l.rstrip("\n").split("\t") for l in open(sys.argv[2])]
got = [l.rstrip("\n").split("\t") for l in open(sys.argv[3])]
bad = [(w[4], outcome(g), fields(g)) for w, g in zip(want, got) if outcome(g) != w[4] or fields(g) != {"k": "v"}]
for b in bad[:5]:
    print("read back %r as %r, %r" % b, file=sys.stderr)
sys.exit(1 if bad or len(want) != len(got) or not want else 0)' "${LIB}" "${EVENTS_FIXTURE}" "${W}/.swarm/events.tsv"
}
check "every fixture outcome written with k=v reads back as itself and {k: v}" readback

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
