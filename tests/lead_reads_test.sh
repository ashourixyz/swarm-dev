#!/usr/bin/env bash
# lead_reads_test.sh — swarm.sh _lead-reads <kind>, the one bash arm the binary asks for the reads the
# lead's PR lines make of bash (lead_bridge_reads, read by cmd/swarm/lead_reads.go). It runs each kind on
# a fixture project from outside, and checks its records: a held and an unheld PR (holds), a
# dropped-lines entry and a path (dropped-what), a passing and a failing review pair (review-pass), a
# conductor, a label record, and red checks and CI lines cut by ci_data. Every kind but clear-red leaves
# events.tsv as it was, and clear-red adds only the main-green line clear_red_main logs.
# The agent kinds: a claude stub's listing and one that hangs past the bound, a herdr process-info stub,
# a builder's model on record and none, a worktree and none, an upgrade running and gone, manual-slug for
# a ready story's builder, a builder whose story is not ready and an agent that is no builder, and
# pr-held for an unheld PR, a costs: money story's and one while a story cannot be read.
# gh is a stub on PATH that reads every head's checks as passed.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
up_pid=""
trap '[[ -z "${up_pid}" ]] || kill "${up_pid}" 2>/dev/null || true; stop_test_group; chmod -R u+rw "${ROOT}" 2>/dev/null || true; rm -rf "${ROOT}"' EXIT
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
# herdr answers `pane process-info --pane <pane>` from process-info-<pane>, and fails every other call.
# claude answers `agents --json` from agents.json, after a 30 s sleep while claude.hang exists.
# shellcheck disable=SC2016 # the stubs' $1 and $* are theirs, expanded when they run
printf '#!/bin/sh\n[ "$1 $2 $3" = "pane process-info --pane" ] || exit 1\nexec cat "%s/process-info-$4"\n' "${ROOT}" > "${ROOT}/bin/herdr"
# shellcheck disable=SC2016 # as above
printf '#!/bin/sh\n[ ! -e "%s/claude.hang" ] || sleep 30\n[ "$*" = "agents --json" ] || exit 1\nexec cat "%s/agents.json"\n' "${ROOT}" "${ROOT}" > "${ROOT}/bin/claude"
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr" "${ROOT}/bin/claude"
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

# --- The agent kinds. Each only reads, so events.tsv stays as it was.
before="$(events)"
printf '{"agents": [\n  {"name": "sb", "status": "idle"}\n]}\n' > "${ROOT}/agents.json"
# The answered read's time is swarm.sh's own start, which a loaded machine slows: the hang's limit adds it,
# so only the read's bound and 5 s are what the hang may take on top.
t0="$(date +%s)"; out="$(reads claude-agents 5)" || out="exited $?"; fast=$(( $(date +%s) - t0 ))
check "claude-agents gives claude agents --json's listing, a record a line" \
  "$(printf 'claude-agents\t{"agents": [\nclaude-agents\t  {"name": "sb", "status": "idle"}\nclaude-agents\t]}')" "${out}"
touch "${ROOT}/claude.hang"
t0="$(date +%s)"; rc=0; out="$(reads claude-agents 2 2>&1)" || rc=$?; took=$(( $(date +%s) - t0 ))
check "a claude agents --json that hangs past the bound exits 1, saying so" "1|yes" "${rc}|$([[ "${out}" == *"gave no answer within 2 s"* ]] && echo yes)"
check "and ends within the bound plus 5 s, past swarm.sh's own start" yes "$([[ ${took} -le $(( fast + 2 + 5 )) ]] && echo yes || echo "no, ${took} s against ${fast} s for an answered read")"
rm -f "${ROOT}/claude.hang"; rm -f "${ROOT}/agents.json"
rc=0; out="$(reads claude-agents 5 2>/dev/null)" || rc=$?
check "a claude agents --json that fails exits 1 and prints no record" "1|" "${rc}|${out}"
printf 'claude --session-id x\n\nbash scripts/test.sh\n' > "${ROOT}/process-info-w:p1"
check "process-info gives herdr's process info for the pane, its blank line too" \
  "$(printf 'process-info\tclaude --session-id x\nprocess-info\t\nprocess-info\tbash scripts/test.sh')" "$(reads process-info w:p1 5)"
rc=0; reads process-info w:p9 5 >/dev/null 2>&1 || rc=$?
check "a process-info read that fails exits 1" 1 "${rc}"

# sr is a ready story with a builder; sb a story in review with a builder; review-sb a review agent;
# sn a story with no agent on record.
printf -- '---\nkind: code\nstatus: ready\n---\n\n# sr\n' > "${P}/docs/stories/sr.md"
printf -- '---\nkind: code\nstatus: review\n---\n\n# sb\n' > "${P}/docs/stories/sb.md"
printf -- '---\nkind: code\nstatus: ready\n---\n\n# sn\n' > "${P}/docs/stories/sn.md"
printf '2026-12-01\tcode\tsr\tclaude\tsonnet\thigh\tss\n2026-12-01\tcode\tsb\tclaude\tsonnet\thigh\ts1\n2026-12-02\tescalate\tsb\tclaude\topus\thigh\ts2\n2026-12-02\treview\treview-sb\tclaude\tsonnet\thigh\ts3\n' > "${P}/.swarm/agents.tsv"
check "builder-model gives the newest line's model, and nothing for a story with no builder on record" \
  "$(printf 'builder-model\tsb\topus\nbuilder-model\tsn\t')" "$(reads builder-model sb sn)"
mkdir -p "${ROOT}/p-wt/sb"
check "build-exists is 0 for a story with a worktree and 1 for one with neither a worktree nor a branch" \
  "$(printf 'build-exists\tsb\t0\nbuild-exists\tsn\t1')" "$(reads build-exists "${P}" sb sn)"
check "manual-slug names a ready story's builder's story, - for a builder whose story is not ready, and 1 for no builder" \
  "$(printf 'manual-slug\tsr\tsr\t0\nmanual-slug\tsb\t-\t0\nmanual-slug\treview-sb\t-\t1')" "$(reads manual-slug sr sb review-sb)"

# An upgrade: a process whose command line holds `swarm.sh upgrade`, named in upgrade.pid.
mkdir -p "${ROOT}/fake"; printf 'sleep 60\n' > "${ROOT}/fake/swarm.sh"
bash "${ROOT}/fake/swarm.sh" upgrade & up_pid=$!
echo "${up_pid} e /tmp/up.log" > "${P}/.swarm/upgrade.pid"
check "upgrade gives upgrade_holder's line while the upgrade runs" "$(printf 'upgrade\te pid %s, log /tmp/up.log' "${up_pid}")" "$(reads upgrade)"
kill "${up_pid}" 2>/dev/null || true; wait "${up_pid}" 2>/dev/null || true; up_pid=""
rc=0; out="$(reads upgrade)" || rc=$?
check "and no record, exiting 0, once its pid is gone" "0|" "${rc}|${out}"

U1=https://github.com/o/r/pull/11; U2=https://github.com/o/r/pull/12; U3=https://github.com/o/r/pull/13
printf -- '---\nkind: code\nstatus: review\nprs: %s\n---\n\n# su\n' "${U1}" > "${P}/docs/stories/su.md"
printf -- '---\nkind: code\nstatus: review\ncosts: money\nprs: %s\n---\n\n# sm\n' "${U2}" > "${P}/docs/stories/sm.md"
check "pr-held gives - for an unheld PR and the money why for a costs: money story's" \
  "$(printf 'pr-held\t%s\t-\npr-held\t%s\t%s' "${U1}" "${U2}" "$( cd "${P}" || exit 1 && env -u SWARM_PROJECT bash "${SWARM}" _reader money-why sm )")" "$(reads pr-held "${U1}" "${U2}")"
printf -- '---\nkind: code\nstatus: review\nprs: %s\n---\n\n# sx\n' "${U3}" > "${P}/docs/stories/sx.md"
chmod 000 "${P}/docs/stories/sx.md"
check "pr-held gives the fail-closed why while a story cannot be read" \
  "$(printf 'pr-held\t%s\t%s (a story on the board cannot be read, so whether it costs money is unknown)' "${U3}" "${U3}")" "$(reads pr-held "${U3}" 2>/dev/null)"
chmod 644 "${P}/docs/stories/sx.md"
check "no agent kind changes events.tsv" "${before}" "$(events)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
