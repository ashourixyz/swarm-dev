#!/usr/bin/env bash
# tell_arms_test.sh — the dispatch arms the Go tell bridges for bash rules other epics own: each is one
# call of its function, printing and exiting as it does, and none is logged. _upgrade-state (idle, busy,
# gone, herdr's answer, and the round's list from UPGRADE_HERDR with no herdr list call), _conduct-epic (a
# cut conductor name, the backlog's), _review-round, _top-rung, _top-rung-since, _top-rung-hold (taken,
# and refused on escalated_from:), _findings-goal (the /goal sent to TELL_PANE), _record-incident (slug=
# and role=), _restart-session (resume_file's shape and not), _api-stopped, _stall-reads (a pane that runs
# a test suite and one that does not), and _ladder-step with a findings file, which reaches _step-up's
# brief, and STEP_UP_BUSY under a held lock.
# herdr, gh, ps and claude (tests/claude_stub.sh) are stubs on PATH.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects" TZ=UTC
export CLAUDE_STUB_AGENTS="${ROOT}/claude.json" SWARM_PROMPT_TIMEOUT_MS=3000
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}" "${ROOT}/projects/p"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# herdr: logs every call; panes are w:<n>; agents lists "<name> <pane> [<session>|-] [<status>]" lines
# (idle by default); agent read <pane> prints screen-<pane>. A prompt to a started session (sid) writes, for a /goal,
# its goal_status set entry, and else an assistant entry, then Claude Code lists the session idle.
printf '#!/bin/sh\nH="%s"\n' "${ROOT}" > "${STUB_BIN}/herdr"
cat >> "${STUB_BIN}/herdr" <<'EOF'
echo "$*" >> "$H/herdr.log"
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 10) + 1)); echo "$n" > "$H/n"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create")   next; echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane split")   next; echo "{\"result\":{\"pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "tab list")     echo '{"result":{"tabs":[{"tab_id":"w:t1","label":"s1"}]}}' ;;
  "tab close")    : > "$H/agents" ;;
  "agent start")  echo "$*" | sed -n 's/.*--session-id \([^ ]*\).*/\1/p' > "$H/sid"
                  echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/')" >> "$H/agents" ;;
  "agent read")   cat "$H/screen-$3" 2>/dev/null ;;
  "pane process-info") cat "$H/pi-$4" 2>/dev/null ;;
  "agent prompt") if [ -s "$H/sid" ]; then
                    sid=$(cat "$H/sid")
                    python3 -c 'import datetime, json, sys
now = datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="milliseconds").replace("+00:00", "Z")
t = sys.argv[1]
if t.startswith("/goal "):
    print(json.dumps({"type": "attachment", "timestamp": now, "attachment": {"type": "goal_status", "met": False, "sentinel": True, "condition": t[6:]}}))
else:
    print(json.dumps({"type": "assistant", "timestamp": now, "message": {"model": "m", "content": []}}))' "$4" >> "$CLAUDE_PROJECTS_DIR/p/$sid.jsonl"
                    case "$4" in "/goal "*) ;; *) sleep 1; echo "[{\"sessionId\":\"$sid\",\"status\":\"idle\"}]" > "$CLAUDE_STUB_AGENTS" ;; esac
                  fi
                  echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list")   awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                    { s = (NF > 2 && $3 != "-") ? sprintf(",\"agent_session\":{\"value\":\"%s\"}", $3) : ""
                      printf "%s{\"name\":\"%s\",\"agent_status\":\"%s\",\"pane_id\":\"%s\"%s}", (NR > 1 ? "," : ""), $1, (NF > 3 ? $4 : "idle"), $2, s }
                    END { print "]}}" }' "$H/agents" ;;
esac
EOF
# gh: story/s1 has one open PR.
printf '#!/bin/sh\nH="%s"\n' "${ROOT}" > "${STUB_BIN}/gh"
cat >> "${STUB_BIN}/gh" <<'EOF'
case "$*" in
  "pr list"*"--state all"*) echo '[{"url":"https://github.com/o/proj/pull/5","state":"OPEN"}]' ;;
  "repo view"*) echo o/proj ;;
esac
EOF
# ps: with ps-tree there, its process tree for test_running's read; any other call runs the real ps.
printf '#!/bin/sh\nH="%s"; PS="%s"\n' "${ROOT}" "$(command -v ps)" > "${STUB_BIN}/ps"
cat >> "${STUB_BIN}/ps" <<'EOF'
if [ "$*" = "-A -o pid=,ppid=,etime=,command=" ] && [ -f "$H/ps-tree" ]; then cat "$H/ps-tree"; else exec "$PS" "$@"; fi
EOF
chmod +x "${STUB_BIN}/herdr" "${STUB_BIN}/gh" "${STUB_BIN}/ps"

P="${ROOT}/proj"; WT="${ROOT}/proj-wt/s1"
# fresh <model> — a project whose story s1 is built on <model> since 09:00 by builder sess-1, idle in
# pane w:1, with story/s1 in a worktree and one findings tell at 09:30; escalate_ladder = sonnet,opus.
fresh() {
  rm -rf "${ROOT}/origin.git" "${P}" "${ROOT}/proj-wt" "${ROOT}/sid"; : > "${ROOT}/herdr.log"
  "${GIT[@]}" init -q --bare "${ROOT}/origin.git"
  "${GIT[@]}" clone -q "${ROOT}/origin.git" "${P}" 2>/dev/null
  mkdir -p "${P}/docs/stories" "${P}/docs/epics" "${P}/.claude/swarm" "${P}/.swarm/state"
  printf '%s\n' --- "status: ready" "kind: code" --- "" "# s1" "" "**Done when:**" "- it holds" > "${P}/docs/stories/s1.md"
  "${GIT[@]}" -C "${P}" add -A && "${GIT[@]}" -C "${P}" commit -qm init && "${GIT[@]}" -C "${P}" push -q origin main
  "${GIT[@]}" -C "${P}" worktree add -q -b story/s1 "${WT}" origin/main
  echo work > "${WT}/work.txt"; "${GIT[@]}" -C "${WT}" add work.txt; "${GIT[@]}" -C "${WT}" commit -qm work
  printf '2026-10-18\tcode\ts1\tclaude\t%s\thigh\tsess-1\n' "$1" > "${P}/.swarm/agents.tsv"
  printf '2026-10-18T09:00:00Z\tstory\ts1\tw:1\tok\n2026-10-18T09:30:00Z\ttell:findings\ts1\tw:1\tok\n' > "${P}/.swarm/events.tsv"
  echo "w:1 s1" > "${P}/.swarm/state/s1"; echo "s1 w:1" > "${ROOT}/agents"
  echo '[{"sessionId":"sess-1","status":"idle"}]' > "${CLAUDE_STUB_AGENTS}"
  echo "escalate_ladder = sonnet,opus" > "${P}/.claude/swarm/config"
}
# arm <args...> — swarm.sh <args> in the project, with ARM_ENV's variables: what it printed (stdout and
# stderr), a |, then its exit code.
ARM_ENV=()
arm() {
  local out rc=0
  out="$(cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${STUB_BIN}:${PATH}" \
    ${ARM_ENV[@]+"${ARM_ENV[@]}"} bash "${SWARM}" "$@" 2>&1)" || rc=$?
  printf '%s|%s' "${out}" "${rc}"
}
lists() { grep -c '^agent list' "${ROOT}/herdr.log" || true; }
lines() { wc -l < "${P}/.swarm/events.tsv" | tr -d ' '; }
echo "add the missing guard" > "${ROOT}/f.md"

fresh sonnet
# _upgrade-state: Claude Code's state for the session herdr has in the pane.
echo "s1 w:1 sess-1 working" > "${ROOT}/agents"
check "_upgrade-state of a session Claude Code lists idle: idle" "idle|0" "$(arm _upgrade-state s1 w:1)"
echo '[{"sessionId":"sess-1","status":"busy"}]' > "${CLAUDE_STUB_AGENTS}"
check "_upgrade-state of a busy session with no stop and no turn ended: busy" "busy|0" "$(arm _upgrade-state s1 w:1)"
echo '[]' > "${CLAUDE_STUB_AGENTS}"
check "_upgrade-state of a session Claude Code no longer lists: gone" "gone|0" "$(arm _upgrade-state s1 w:1)"
# No session anywhere (x9 has no agents.tsv line, herdr lists none): herdr's own status answers.
echo "x9 w:9 - done" > "${ROOT}/agents"
check "_upgrade-state with no session anywhere takes herdr's done: idle" "idle|0" "$(arm _upgrade-state x9 w:9)"
# The round's list in UPGRADE_HERDR stands: herdr's own list would give sess-x, which is gone.
echo "s1 w:1 sess-x" > "${ROOT}/agents"; echo '[{"sessionId":"sess-1","status":"idle"}]' > "${CLAUDE_STUB_AGENTS}"
: > "${ROOT}/herdr.log"
ARM_ENV=('UPGRADE_HERDR={"result":{"agents":[{"name":"s1","pane_id":"w:1","agent_session":{"value":"sess-1"}}]}}')
check "_upgrade-state reads the session from UPGRADE_HERDR, with no herdr list call" "idle|0|0" "$(arm _upgrade-state s1 w:1)|$(lists)"
ARM_ENV=()

# _conduct-epic: a conductor name herdr cut at 32 characters is matched to its brief's epic.
long=an-epic-with-a-slug-long-enough-to-cut
mkdir -p "${P}/.swarm/briefs"; : > "${P}/.swarm/briefs/conduct-${long}.md"
cut="conduct-${long}"; cut="${cut:0:32}"
check "_conduct-epic of a cut conductor name: its epic" "${long}|0" "$(arm _conduct-epic "${cut}")"
backlog="$(arm _conductor backlog)"; backlog="${backlog%|*}"
check "_conduct-epic of the backlog's conductor: backlog" "backlog|0" "$(arm _conduct-epic "${backlog}")"

# _review-round: one more than the findings tells since the build started.
printf '2026-10-18T09:00:00Z\tstory\tr1\tw:2\tok\n' >> "${P}/.swarm/events.tsv"
check "_review-round with no findings told yet: round 1" "1|0" "$(arm _review-round r1)"
printf '2026-10-18T09:10:00Z\ttell:findings\tr1\tw:2\tok\n' >> "${P}/.swarm/events.tsv"
check "_review-round after one findings tell: round 2" "2|0" "$(arm _review-round r1)"

# _top-rung and _top-rung-since: t1 builds on opus, the sonnet,opus ladder's top; s1 on sonnet.
printf '2026-10-18\tcode\tt1\tclaude\topus\thigh\tsess-t\n' >> "${P}/.swarm/agents.tsv"
printf '2026-10-18T09:00:00Z\tstory\tt1\tw:3\tok\n2026-10-18T11:00:00Z\treset\tt1\t-\tok\n' >> "${P}/.swarm/events.tsv"
check "_top-rung of a build on the ladder's top rung exits 0" "|0" "$(arm _top-rung t1)"
check "_top-rung of a build with a rung above it exits 1" "|1" "$(arm _top-rung s1)"
check "_top-rung-since prints the lead's reset after the build started" "2026-10-18T11:00:00Z|0" "$(arm _top-rung-since t1)"
check "_top-rung-since with no reset prints the build's start" "2026-10-18T09:00:00Z|0" "$(arm _top-rung-since s1)"

# _record-incident: an incident line with agent_fields' slug= and role=.
printf '2026-10-18\treview\treview-s1\tclaude\topus\thigh\tsess-r\n' >> "${P}/.swarm/agents.tsv"
before="$(lines)"
check "_record-incident prints nothing and exits 0" "|0" "$(arm _record-incident review-s1 "wait-timeout: quiet")"
check "_record-incident writes one incident line with slug= and role=, and no line of its own" \
  "$((before + 1))|incident|review-s1|wait-timeout: quiet ~~ slug=s1 role=review" \
  "$(lines)|$(tail -1 "${P}/.swarm/events.tsv" | awk -F'\t' '{ print $2 "|" $3 "|" $5 }' | no_version)"

# _restart-session: the --resume argument of resume_file's argv, and a failure for any other shape.
rd="${CLAUDE_CONFIG_DIR}/swarm-dev/resume"; mkdir -p "${rd}"
printf '%s\n' python3 -I "${rd}/sess-1.py" claude --resume sess-2 > "${rd}/sess-1.argv"
check "_restart-session of resume_file's argv prints its --resume session" "sess-2|0" "$(arm _restart-session sess-1)"
printf '%s\n' python3 "${rd}/sess-3.py" claude --resume sess-4 > "${rd}/sess-3.argv"
check "_restart-session of an argv of another shape prints nothing and exits 1" "|1" "$(arm _restart-session sess-3)"

# _api-stopped: the pane's turn ended on an API Error, and herdr reads the agent idle.
echo "s1 w:1 sess-1 idle" > "${ROOT}/agents"
printf '%s\n' '> fix it' '⏺ API Error: 500 {"type":"error","error":{"type":"api_error"}}' > "${ROOT}/screen-w:1"
check "_api-stopped of a turn ended on an API Error exits 0" "|0" "$(arm _api-stopped s1 w:1)"
printf '%s\n' '> fix it' '⏺ Done.' > "${ROOT}/screen-w:1"
check "_api-stopped of a turn that ended on a reply exits 1" "|1" "$(arm _api-stopped s1 w:1)"
rm -f "${ROOT}/screen-w:1"

# _stall-reads: stall_reads' line. Pane w:1's shell 4242 has a make test under it; pane w:2's shell 5555
# has none. s1's session has no log (bg=0) and its worktree's signer is off (sign=0).
printf '%s\n' "    1     0 10-00:00:00 /sbin/launchd" " 4242     1    02:00:00 -zsh" " 5555     1    02:00:00 -zsh" \
  " 6000  4242    01:59:00 claude" " 6100  6000    00:30:00 make test JOBS=4" > "${ROOT}/ps-tree"
echo '{"result":{"process_info":{"shell_pid":4242,"foreground_job":null}}}' > "${ROOT}/pi-w:1"
echo '{"result":{"process_info":{"shell_pid":5555,"foreground_job":null}}}' > "${ROOT}/pi-w:2"
check "_stall-reads of a pane that runs a test suite prints test=1" "bg=0 test=1 sign=0|0" "$(arm _stall-reads s1 w:1)"
check "_stall-reads of a pane that runs none prints test=0" "bg=0 test=0 sign=0|0" "$(arm _stall-reads s1 w:2)"
rm -f "${ROOT}/ps-tree" "${ROOT}/pi-w:1" "${ROOT}/pi-w:2"
check "_stall-reads logs no line of its own" "0" "$(awk -F'\t' '$2 == "_stall-reads"' "${P}/.swarm/events.tsv" | wc -l | tr -d ' ')"
check "no arm above logged a line of its own" "$((before + 1))" "$(lines)"

# _findings-goal: with goal on, the /goal naming the review agent's findings goes to TELL_PANE, and the
# session log shows it set.
echo "goal = 4" >> "${P}/.claude/swarm/config"; echo sess-1 > "${ROOT}/sid"; : > "${ROOT}/herdr.log"
echo '[{"sessionId":"sess-1","status":"busy"}]' > "${CLAUDE_STUB_AGENTS}"
ARM_ENV=(TELL_PANE=w:7)
check "_findings-goal sends the /goal to TELL_PANE and exits 0" "|0|1" \
  "$(arm _findings-goal s1 "$(date +%s)" "${ROOT}/goal.md" review)|$(grep -c "^agent prompt w:7 /goal The goal: the review agent's findings, sent to you just before this goal, are addressed" "${ROOT}/herdr.log")"
ARM_ENV=()
check "_findings-goal writes its goal file" "1" "$(grep -c 'It is met once both hold, or stop after 4 more turns.' "${ROOT}/goal.md")"

# _top-rung-hold: t1-like s1 on opus, its 2nd findings round held for the lead; refused once held.
fresh opus
check "_top-rung-hold holds the story for the lead and exits 0" "0|lead|top-rung" \
  "$(out="$(arm _top-rung-hold s1 "${ROOT}/f.md" 2)"; echo "${out##*|}")|$(sed -n 's/^kind: *//p' "${P}/.swarm/board-state/stories/s1")|$(sed -n 's/^held_for: *//p' "${P}/.swarm/board-state/stories/s1")"
got="$(arm _top-rung-hold s1 "${ROOT}/f.md" 3)"
check "_top-rung-hold of a story held already (escalated_from:) is refused, saying why, exit 1" \
  "swarm: tell: s1 was not told: it is held for the lead already (escalated_from:); the lead decides it|1" "${got}"

# _ladder-step: a findings file reaches _step-up, whose stepped-up builder's brief pastes it.
fresh sonnet
got="$(arm _ladder-step s1 findings-3 "${ROOT}/f.md")"
check "_ladder-step with a findings file steps up and exits 0, the brief holding the findings" "0|yes" \
  "${got##*|}|$(grep -q 'add the missing guard' "${ROOT}/herdr.log" && echo yes || echo no)"
fresh sonnet
mkdir -p "${P}/.swarm/locks/step-up-s1"; echo "$$" > "${P}/.swarm/locks/step-up-s1/pid"
check "_ladder-step with the story's lock held exits STEP_UP_BUSY" "|5" "$(arm _ladder-step s1 findings-3 "${ROOT}/f.md")"

if [[ ${fails} -gt 0 ]]; then echo "${fails} check(s) failed"; exit 1; fi
echo "all passed"
