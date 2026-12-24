#!/usr/bin/env bash
# events_tail_test.sh — whole commands read events.tsv the same with a key=value tail on every row. Two
# stand-in projects (events_tail_helpers.sh) hold the v0.29.1 fixture plus a few synthetic rows, the second
# with ` ~~ k=v` on every row, and the same board; same_output compares, over the two:
#   - the lead's queue, as one `swarm.sh wait --lead 0` reads it: with no seen file yet, it saves the whole
#     queue in .swarm/lead/seen, which is what is compared. Its heads pass asks the gh stub, which fails,
#     and the drive is off (test_helpers.sh), so the read writes nothing else that differs.
# herdr lists two builders working in this project's panes; gh, stty and tput fail; claude is the stub.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO="$(cd "${HERE}/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
pids=()
cleanup() { for p in "${pids[@]+"${pids[@]}"}"; do kill "${p}" 2>/dev/null || true; done; stop_test_group; rm -rf "${ROOT}"; }
trap cleanup EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=tests/events_tail_helpers.sh
. "${HERE}/events_tail_helpers.sh"
fails=0

check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}
lacks() { ! grep -qF -- "$1" <<< "$2"; }

STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}" "${ROOT}/tmp" "${ROOT}/projects"
cp "${HERE}/claude_stub.sh" "${STUB_BIN}/claude"
for c in stty tput gh; do printf '#!/bin/sh\nexit 1\n' > "${STUB_BIN}/${c}"; done
cat > "${STUB_BIN}/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"zzlqa","agent_status":"working","pane_id":"w1:p1"},{"name":"zzlqb","agent_status":"working","pane_id":"w1:p2"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w1:p1"},{"pane_id":"w1:p2"}]}}' ;;
  *) exit 1 ;;
esac
STUB
chmod +x "${STUB_BIN}"/*
echo '[]' > "${ROOT}/claude.json"
unset COLUMNS LINES NO_COLOR
export PATH="${STUB_BIN}:${PATH}" CLAUDE_STUB_AGENTS="${ROOT}/claude.json" CLAUDE_PROJECTS_DIR="${ROOT}/projects" \
  TMPDIR="${ROOT}/tmp"

# The fixture, then two builders at work whose review agents' starts failed after their briefs: zzlqa's
# review is owed (a no-review: line), and zzlqb's is under way again, a findings tell having followed.
# Less the fixture's merge lines of zzcl and zzep: wait --lead drops the lines of a story that merged, which
# stays on the board until reconcile, so with them their no-agent: lines would never reach the queue.
EVENTS="${ROOT}/events.tsv"
awk -F'\t' '!($2 == "merge" && ($3 == "zzcl" || $3 == "zzep"))' "${EVENTS_FIXTURE}" > "${EVENTS}"
printf '2026-10-29T02:00:%02dZ\t%s\t%s\twa:pa\t%s\n' \
  1 story zzlqa ok 2 review-agent zzlqa 'review-agent: review-zzlqa did not start' \
  3 story zzlqb ok 4 review-agent zzlqb 'review-agent: review-zzlqb did not start' 5 tell:findings zzlqb ok >> "${EVENTS}"

story() { # <project> <slug> <front-matter line>...
  local f="$1/docs/stories/$2.md"; shift 2
  { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${f##*/}"; } > "${f}"
}
# setup <project> [<tail>] — the project, its board: zzcl and zzep, started and closed in the fixture with
# their builds left (a no-agent: line each), and zzlqa and zzlqb in the panes herdr lists.
setup() {
  local p="$1" s
  events_project "${p}" "${EVENTS}" "${2:-}" || return 1
  touch "${p}/docs/stories/README.md"
  for s in zzcl zzep; do story "${p}" "${s}" 'status: ready' 'kind: code'; mkdir -p "${p}-wt/${s}"; done
  story "${p}" zzlqa 'status: ready' 'kind: code' 'prs: [https://github.com/o/r/pull/40]'
  story "${p}" zzlqb 'status: ready' 'kind: code' 'prs: [https://github.com/o/r/pull/41]'
  mkdir -p "${p}/.swarm/state" && printf 'w1:p1 zzlqa\nw1:p2 zzlqb\n' > "${p}/.swarm/state/tab"
}
PLAIN="${ROOT}/plain/proj"; TAILED="${ROOT}/tailed/proj"
if ! setup "${PLAIN}" || ! setup "${TAILED}" ' ~~ k=v'; then echo "FAIL could not set up the stand-in projects"; exit 1; fi

# Each project's queue is read once, the two projects side by side: the seen file its wait --lead 0
# saved goes into a file in the directory above it, with the run's exit status beside it; queue prints
# that file and returns that status.
for p in "${PLAIN}" "${TAILED}"; do
  (cd "${p}" || exit 1; rc=0; env -u SWARM_PROJECT HERDR_ENV=1 bash "${SWARM}" wait --lead 0 > /dev/null 2>&1 || rc=$?
   cp .swarm/lead/seen ../queue 2>/dev/null || : > ../queue; echo "${rc}" > ../queue.rc) &
  pids+=("$!")
done
for p in "${pids[@]}"; do wait "${p}" || true; done
queue() { cat ../queue; return "$(cat ../queue.rc)"; }

check "the lead's queue holds the same lines with a tail" same_output "${PLAIN}" "${TAILED}" queue
out="$(cd "${PLAIN}" && queue)" || true
check "the queue untailed: no-agent: for zzcl and zzep, closed with their builds left" \
  test "$(grep -oE '^no-agent: zz[a-z]+' <<< "${out}" | paste -sd' ' -)" = "no-agent: zzcl no-agent: zzep"
check "the queue untailed: no-review: for zzlqa, whose review start failed" \
  grep -qxF 'no-review: zzlqa https://github.com/o/r/pull/40, exit: swarm.sh review-agent zzlqa https://github.com/o/r/pull/40, or the fallback reviewer' <<< "${out}"
check "the queue untailed: none for zzlqb, a findings tell after its failed start" lacks zzlqb "${out}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
