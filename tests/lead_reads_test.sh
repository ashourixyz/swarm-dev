#!/usr/bin/env bash
# lead_reads_test.sh — swarm.sh _lead-reads <kind>, the one bash arm the binary asks for the reads the
# lead's PR lines make of bash (lead_bridge_reads, read by cmd/swarm/lead_reads.go). It runs each kind on
# a fixture project from outside, and checks its records: a held and an unheld PR (holds), a
# dropped-lines entry and a path (dropped-what), a passing and a failing review pair (review-pass), a
# conductor, a label record, and red checks and CI lines cut by ci_data. Every kind but clear-red leaves
# events.tsv as it was, and clear-red adds only the main-green line clear_red_main logs.
# gh is a stub on PATH that reads every head's checks as passed.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test's is (sleep_scale_test.sh)
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$2") <(echo "$3") || true; fails=$((fails + 1)); fi
}

# gh: every commit changes bin/x and has no parent, its one check run, test, passed, and it has no
# workflow run or status; the base's rules and protection cannot be read, so every check counts.
mkdir -p "${ROOT}/bin"
cat > "${ROOT}/bin/gh" <<'STUB'
#!/bin/sh
case "$*" in
  *check-runs*) echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","completed_at":"2020-01-01T00:00:00Z","html_url":"u"}]}' ;;
  */status*) echo '{"total_count":0,"statuses":[]}' ;;
  */actions/runs*) echo '{"total_count":0,"workflow_runs":[]}' ;;
  */protection) echo 'Branch not protected (HTTP 404)' >&2; exit 1 ;;
  */rules/branches/*) echo "stub: no rules" >&2; exit 1 ;;
  */commits/*) echo '{"files":[{"filename":"bin/x"}],"parents":[]}' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/herdr"
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr"
export PATH="${ROOT}/bin:${PATH}"

# The project: s1 of epic e, held on PR 8 at head aaa; s2 of no epic, held on PR 9 at head bbb, which
# the last heads pass read at ccc after the hold, so that hold is stale. s1's review passed on H1.
P="${ROOT}/p"
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics" "${P}/.swarm/reviews" "${P}/.swarm/lead" "${P}/.swarm/board-state/stories"
git -C "${P}" init -q; git -C "${P}" remote add origin https://github.com/o/r.git
: > "${P}/.claude/swarm/config"; touch "${P}/docs/stories/README.md"
printf -- '---\nstatus: active\n---\n\n# e\n' > "${P}/docs/epics/e.md"
printf -- '---\nkind: code\nstatus: review\nepic: e\n---\n\n# s1\n' > "${P}/docs/stories/s1.md"
printf -- '---\nkind: code\nstatus: review\n---\n\n# s2\n' > "${P}/docs/stories/s2.md"
U8=https://github.com/o/r/pull/8; U9=https://github.com/o/r/pull/9
echo "protected: ${U8} aaa 1000 .github/workflows/ci.yml" > "${P}/.swarm/board-state/stories/s1"
echo "protected: ${U9} bbb 1000 dropped base lines: 2, first a.sh: x" > "${P}/.swarm/board-state/stories/s2"
echo "${U9} ccc 2000" > "${P}/.swarm/lead/held"
H1=1111111111111111111111111111111111111111; H2=2222222222222222222222222222222222222222
printf 'head: %s\n\n## Findings\n\nnone\n' "${H1}" > "${P}/.swarm/reviews/s1.md"
R=3333333333333333333333333333333333333333
EV="${P}/.swarm/events.tsv"
printf '2026-12-01T00:00:00Z\tmain-red\t%s\t-\to/r main test (failure)\n' "${R}" > "${EV}"

# reads <kind> [arg...] — the arm's records in the project, outside any herdr, its stdin the caller's.
reads() { ( cd "${P}" || exit 1 && env -u SWARM_PROJECT -u HERDR_ENV -u HERDR_WORKSPACE_ID bash "${SWARM}" _lead-reads "$@" ); }
events() { cksum < "${EV}"; }
before="$(events)"

check "holds names the held PR with what it changes, and leaves out the hold the builder pushed past" \
  "$(printf 'hold\t%s .github/workflows/ci.yml' "${U8}")" "$(reads holds)"
check "dropped-what is 0 for a dropped-lines entry, unchecked or not, and 1 for a path" \
  "$(printf 'dropped-what\t0\ndropped-what\t0\ndropped-what\t1')" \
  "$(reads dropped-what 'dropped base lines: 2, first a.sh: x' 'dropped base lines unchecked: no clone' .github/workflows/ci.yml)"
check "review-pass answers every pair: 0 for the head the review passed, 1 for another head or a story with no review" \
  "$(printf 'review-pass\ts1\t%s\t0\nreview-pass\ts1\t%s\t1\nreview-pass\ts2\t%s\t1' "${H1}" "${H2}" "${H1}")" \
  "$(reads review-pass s1 "${H1}" s1 "${H2}" s2 "${H1}")"
# The backlog conductor's name carries the project's own tag (conductor_name), which _conductor prints.
check "conductor names an epic story's conductor and a backlog story's" \
  "$(printf 'conductor\ts1\tconduct-e\nconductor\ts2\t%s' "$( cd "${P}" || exit 1 && env -u SWARM_PROJECT bash "${SWARM}" _conductor backlog )")" \
  "$(reads conductor s1 s2)"
S="${P}/.swarm/state"
check "label-record is 0 for the label's record and its overflow, 1 for a longer label's" \
  "$(printf 'label-record\t%s\t0\nlabel-record\t%s\t0\nlabel-record\t%s\t1' "${S}/ce" "${S}/ce-2" "${S}/ce-foo")" \
  "$(reads label-record ce "${S}/ce" "${S}/ce-2" "${S}/ce-foo")"
long="$(printf 'a%.0s' $(seq 1 400))"
check "red-checks takes each check's URL off and cuts each line to 300 characters" \
  "$(printf 'red-checks\ttest (failure); build (linux) (cancelled)\nred-checks\t%s' "${long:0:300}")" \
  "$(printf '%s\n%s (failure) https://u\n' 'test (failure) https://github.com/o/r/actions/runs/1; build (linux) (cancelled) https://x/2' "${long}" | reads red-checks)"
check "ci-data takes control characters off each line, a tab too" \
  "$(printf 'ci-data\txyz\nci-data\tplain')" "$(printf 'x\001y\tz\nplain' | reads ci-data)"
check "no kind but clear-red changes events.tsv" "${before}" "$(events)"

rc=0; reads holds >/dev/null || rc=$?
check "a kind that answers exits 0" 0 "${rc}"
rc=0; reads review-pass s1 >/dev/null 2>&1 || rc=$?
check "review-pass with half a pair exits 1" 1 "${rc}"
rc=0; reads nosuch >/dev/null 2>&1 || rc=$?
check "an unknown kind exits 1" 1 "${rc}"

check "clear-red for a base with no red main clears nothing" "$(printf 'clear-red\t0')" "$(reads clear-red "o/r dev" "${H1}" "CI on dev is green")"
check "and logs nothing" "${before}" "$(events)"
lines="$(wc -l < "${EV}" | tr -d ' ')"
check "clear-red for the red base, its head now green, exits 0" "$(printf 'clear-red\t0')" "$(reads clear-red "o/r main" "${R}" "CI on main is green at 3333333")"
check "and adds one line, clear_red_main's main-green naming the red it clears" "$(( lines + 1 ))|$(printf 'main-green\t%s\to/r main %s' "${R}" "${R}")" \
  "$(wc -l < "${EV}" | tr -d ' ')|$(tail -1 "${EV}" | cut -f2,3,5 | no_version)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
