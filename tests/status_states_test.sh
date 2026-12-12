#!/usr/bin/env bash
# status_states_test.sh — status's agent states from Claude Code's sessions and herdr, in a project
# whose panes are w2's: a working agent whose pane is on the usage-limit dialog is usage-limit, and
# one idle under the usage-limit waiting line is idle. An agent list that is not JSON is no agent list.
# A conductor herdr reads done whose session reads busy with only its own background swarm.sh watch live
# is idle, between turns, and next's why says so; one with a background make test live stays working.
# status --all's graph reads start the binary once a loop, on a small board and a bigger one alike.
# herdr, gh and claude are stubs on PATH.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SWARM="${HERE}/../bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

# The claude stub goes first on PATH, so no run here reaches the real claude. herdr lists the
# project's agents; its agent read of s-limit's pane (w2:p10) shows the usage-limit dialog, or with
# LIMIT_WAITING the waiting line after it; with GARBLED its agent list is not JSON. gh fails.
mkdir -p "${ROOT}/bin" "${ROOT}/projects/p" "${ROOT}/tmp"
cp "${HERE}/claude_stub.sh" "${ROOT}/bin/claude"
cat > "${ROOT}/bin/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") if [ -n "${GARBLED:-}" ]; then echo 'not json'; else echo '{"result":{"agents":[{"name":"s-limit","agent_status":"working","pane_id":"w2:p10"},{"name":"conduct-w","agent_status":"done","pane_id":"w2:p11"}]}}'; fi ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w2:p10"},{"pane_id":"w2:p11"}]}}' ;;
  "agent read") [ "$3" = w2:p10 ] || exit 0
    if [ -n "${LIMIT_WAITING:-}" ]; then printf '%s\n' '⏺ Working on it.' '⚠ Usage limit reached · limit resets 3pm' '  Continuing shortly'
    else printf '%s\n' '⏺ Working on it.' '❯ 1. Stop and wait for limit to reset' '  2. Wait here, then continue automatically'; fi ;;
  *) exit 1 ;;
esac
STUB
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/gh"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh"
export PATH="${ROOT}/bin:${PATH}" CLAUDE_PROJECTS_DIR="${ROOT}/projects" TMPDIR="${ROOT}/tmp"

S="${ROOT}/s"; mkdir -p "${S}/.swarm/state" "${S}/docs/stories"; git -C "${S}" init -q; touch "${S}/docs/stories/README.md"
printf 'w2:p10 s-limit\nw2:p11 conduct-w\n' > "${S}/.swarm/state/t"
printf '2026-10-13\tcode\ts-limit\tclaude\topus\thigh\tlimit\n2026-12-08\tconduct\tconduct-w\tclaude\topus\thigh\tcw\n' > "${S}/.swarm/agents.tsv"
status() { # <session status> [status args] — swarm.sh status in S, with s-limit's session in that state, conduct-w's busy
  printf '[{"sessionId":"limit","status":"%s"},{"sessionId":"cw","status":"busy"}]' "$1" > "${ROOT}/s.json"; shift
  (cd "${S}" || exit 1; HERDR_ENV=1 CLAUDE_STUB_AGENTS="${ROOT}/s.json" bash "${SWARM}" status "$@" 2>&1 || true)
}

st="$(status busy)"
check "status shows usage-limit for a working agent whose pane is on the usage-limit dialog" grep -qE '^  s-limit +usage-limit  \[' <<< "${st}"
st="$(LIMIT_WAITING=1 status idle --all)"
check "an idle agent under the usage-limit waiting line is idle in status" grep -qE '^  s-limit +idle: ' <<< "${st}"
st="$(GARBLED=1 status busy)"
check "with an agent list that is not JSON, status says herdr gave none" grep -qF "(herdr gave no agent list)" <<< "${st}"

# conduct_log <command> — conduct-w's log: a background Bash call of <command> launched, its turn's end,
# then a check-in on the shell with no <status>, which ends neither the task nor the log's turn.
conduct_log() {
  printf '%s\n' \
    '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t9","name":"Bash","input":{"command":"'"$1"'","run_in_background":true}}],"stop_reason":"tool_use"}}' \
    '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t9","content":"Command running in background with ID: b9"}]},"toolUseResult":{"backgroundTaskId":"b9"}}' \
    '{"type":"assistant","message":{"content":[{"type":"text","text":"waiting"}],"stop_reason":"end_turn"}}' \
    '{"type":"user","message":{"content":"<task-notification><task-id>b9</task-id></task-notification>"}}' \
    > "${ROOT}/projects/p/cw.jsonl"
}
conduct_log "swarm.sh watch --epic w"
st="$(status busy --all)"
check "a conductor herdr reads done with only its swarm.sh watch live is between turns in status" grep -qE '^  conduct-w +idle: between turns, only its own swarm.sh wait or watch runs  \[' <<< "${st}"
check "next's why for that conductor says it is between turns" grep -qF "the conductor conduct-w is between turns, on its own swarm.sh wait or watch (it has not written its report); swarm.sh tell conduct-w note <file> prompts it" <<< "${st}"
conduct_log "make test"
st="$(status busy --all)"
check "a conductor herdr reads done with a make test live stays working in status" grep -qE '^  conduct-w +working  \[' <<< "${st}"
check "next's why for that conductor says it is still working" grep -qF "the conductor conduct-w is still working (it has not written its report)" <<< "${st}"

# status --all's graph reads start the binary once a loop, however big the board. Its waiting rows and
# its next lines are the binary's _next-form forms, which read the blocked stories' reasons and the
# active epics' after-only and open answers in their own process; the costs tags of the stories in
# review are bash's (costs_tags, through the forms' rows read), one money-walk start for them all. A SWARMDEV_BIN that logs each run's form, then runs
# the real binary, counts them on a board with one blocked story, one such epic and one costs hold, and on
# one with five, two and two. If a loop went back to a binary start per item, the bigger board starts
# more, and this goes red. Outside herdr, so no agent is read.
REAL_BIN="${SWARMDEV_BIN:?make test hands every test the swarm binary in SWARMDEV_BIN}"
# shellcheck disable=SC2016 # the wrapper expands $1, $2 and GRAPH_LOG when it runs
printf '#!/bin/sh\necho "$1 $2" >> "${GRAPH_LOG}"\nexec "%s" "$@"\n' "${REAL_BIN}" > "${ROOT}/bin/swarm-logged"
chmod +x "${ROOT}/bin/swarm-logged"
# graph_item <file> <front matter line>... — a story or epic file.
graph_item() { local f="$1"; shift; { echo ---; printf '%s\n' "$@"; echo ---; echo; echo "# ${f##*/}"; } > "${f}"; }
# graph_forms <blocked> <epics> <holds> — the graph forms status --all ran on such a board, sorted, one
# line each.
graph_forms() {
  local g="${ROOT}/g$1$2$3" i
  mkdir -p "${g}/docs/stories" "${g}/docs/epics" "${g}/.claude/swarm"; git -C "${g}" init -q
  : > "${g}/.claude/swarm/config"; : > "${g}/docs/stories/README.md"; : > "${ROOT}/graph-$1$2$3.log"
  graph_item "${g}/docs/stories/open-one.md" "status: ready" "kind: code"
  for ((i = 1; i <= $1; i++)); do graph_item "${g}/docs/stories/blk-${i}.md" "status: blocked" "kind: code" "depends_on: [open-one]"; done
  for ((i = 1; i <= $2; i++)); do graph_item "${g}/docs/epics/ep-${i}.md" "status: active" "depends_on: [open-one]"; done
  for ((i = 1; i <= $3; i++)); do graph_item "${g}/docs/stories/rev-${i}.md" "status: review" "kind: code" "costs: money" "prs: https://github.com/o/r/pull/${i}"; done
  (cd "${g}" || exit 1; env -u HERDR_ENV GRAPH_LOG="${ROOT}/graph-$1$2$3.log" SWARMDEV_BIN="${ROOT}/bin/swarm-logged" bash "${SWARM}" status --all > /dev/null 2>&1 || true)
  grep -E '^_reader (blocked-why|open-deps|open-parents|open-item|has-child-epics|epic-after-only|money-walk|money-why|costs-money|costs-value)$' "${ROOT}/graph-$1$2$3.log" | sort || true
}
graph_one="$(graph_forms 1 1 1)"
check "status --all on one blocked story, epic and costs hold runs money-walk once, and the other graph forms in-process" \
  [ "${graph_one}" == "_reader money-walk" ]
check "status --all on five blocked stories, two epics and two costs holds starts the binary's graph forms no more often" \
  [ "$(graph_forms 5 2 2)" == "${graph_one}" ]

# A graph form that fails holds the most back: the costs walk's answer is a hold. A SWARMDEV_BIN whose
# blocked-why, money-walk and money-why exit 1 (crashed), or that takes its own execute bit away on the
# first of them, so binary_run dies on every run after it (gone), still tags a story in review with
# costs: none as costs money; the real binary leaves it untagged. If prs_held read a PR as free when its
# walk gave no answer (crashed), or when pr_stories could not read its stories (gone), a row goes red.
# graph_failing <crashed|gone|real> — status --all's awaiting row for rev-none, on a board with it and a
# story blocked on it. It keeps the whole of status's stdout in gf-<how>.out.
graph_failing() {
  local g="${ROOT}/gf-$1" bin="${REAL_BIN}"
  mkdir -p "${g}/docs/stories" "${g}/.claude/swarm"; git -C "${g}" init -q
  : > "${g}/.claude/swarm/config"; : > "${g}/docs/stories/README.md"
  graph_item "${g}/docs/stories/rev-none.md" "status: review" "kind: code" "costs: none" "prs: https://github.com/o/r/pull/1"
  graph_item "${g}/docs/stories/blk-1.md" "status: blocked" "kind: code" "depends_on: [rev-none]"
  if [[ "$1" != real ]]; then
    bin="${ROOT}/bin/swarm-$1"
    # shellcheck disable=SC2016 # the wrapper expands $0, $1, $2 and $@ when it runs
    printf '#!/bin/sh\ncase "$1 $2" in "_reader blocked-why"|"_reader money-walk"|"_reader money-why") %sexit 1 ;; esac\nexec "%s" "$@"\n' \
      "$([[ "$1" == gone ]] && echo 'chmod -x "$0"; ')" "${REAL_BIN}" > "${bin}"
    chmod +x "${bin}"
  fi
  (cd "${g}" || exit 1; env -u HERDR_ENV SWARMDEV_BIN="${bin}" bash "${SWARM}" status --all 2>/dev/null || true) > "${ROOT}/gf-$1.out"
  grep '^  awaiting your merge' "${ROOT}/gf-$1.out" || true
}
check "status --all with the real binary: rev-none, costs: none, is not tagged" \
  [ "$(graph_failing real)" == "  awaiting your merge: rev-none https://github.com/o/r/pull/1" ]
for how in crashed gone; do
  check "status --all with the graph forms ${how}: rev-none reads as costs money" \
    [ "$(graph_failing "${how}")" == "  awaiting your merge (costs money): rev-none https://github.com/o/r/pull/1" ]
done
# The blocked row of the same three runs, which graph_failing kept in gf-<how>.out. The waiting rows are
# the binary's waiting-on-user form, which reads blk-1's reason in its own process, so the stand-in's
# failing blocked-why reaches none of them: the row names rev-none on all three. internal/next's
# WaitingOnUser says `why it waits could not be read` for a reason it cannot read.
for how in real crashed gone; do
  check "status --all with the graph forms ${how}: blk-1 waits on rev-none" \
    [ "$(grep '^  blocked: ' "${ROOT}/gf-${how}.out")" == "  blocked: blk-1 (by rev-none)" ]
done

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
