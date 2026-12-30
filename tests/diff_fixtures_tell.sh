# shellcheck shell=bash
# diff_fixtures_tell.sh — tests/diff_run.sh's fixtures for `swarm.sh tell` (tell_agent, bin/lib/agents.sh),
# its queue's check (`swarm.sh _tell-queue-check`, tell_queue_check) and a note's wake (note_wake). A
# base and a head that port tell must print the same lines (told, queued:, replaced:, noted and each
# refusal), exit the same way, write the same files (the queue under .swarm/tells, the inbox, events.tsv)
# and make the same herdr calls, the check's and the note's later wake among them as steps of their own.
# Each runs in a project with builder b1 in pane w:9 (session sb) and conductor conduct-e in w:7, under a
# herdr stub that keeps its state in ROOT/h and a claude stub (tests/claude_stub.sh) that logs each call
# to ROOT/h/claude.log. The queue's born, a .sent's born, the check's token and the epoch seconds in
# .woke and .later are masked by diff_run.sh. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034,SC2016 # diff_run.sh reads the FX_ settings; each command (a bash -c) expands its own names

# TELL_PANES: tests/fixtures/panes, the screens herdr gives for a pane read.
TELL_PANES="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)/fixtures/panes"
# TELL_CLAUDE: tests/claude_stub.sh, the claude every fixture here runs.
TELL_CLAUDE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)/claude_stub.sh"

# tell_herdr_stub — write ROOT/herdr-stub, a herdr over ROOT/h (H):
#   agent list        H/agents' "<name> <pane> <status>" lines; exit 1 with H/nolist
#   agent get         the status H/agents gives the pane
#   agent read        H/screen
#   agent prompt      refused as agent_blocked once with H/refuse (taken away); else Claude Code lists
#                     sb busy (H/claude.json) and, for a /goal, sb's log gets its goal_status entry
#   anything else     {"result":{}}
tell_herdr_stub() {
  { printf '#!/bin/sh\nH=%q; L=%q\n' "${ROOT}/h" "${ROOT}/claude-config/projects/proj/sb.jsonl"
    cat <<'STUB'
case "$1 $2" in
  "agent list") [ ! -f "$H/nolist" ] || exit 1
    awk 'BEGIN { printf "{\"result\":{\"agents\":[" } { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2, $3 }
      END { print "]}}" }' "$H/agents" ;;
  "agent get") printf '{"result":{"agent":{"agent_status":"%s"}}}\n' "$(awk -v p="$3" '$2 == p { print $3 }' "$H/agents")" ;;
  "agent read") cat "$H/screen" ;;
  "agent prompt")
    if [ -f "$H/refuse" ]; then rm -f "$H/refuse"; echo '{"error":{"code":"agent_blocked","message":"agent is blocked"}}' >&2; exit 1; fi
    [ "$3" != w:9 ] || echo '[{"sessionId": "sb", "status": "busy"}]' > "$H/claude.json"
    case "$4" in "/goal "*) c=$(printf '%s' "${4#/goal }" | sed 's/\\/\\\\/g; s/"/\\"/g' | awk 'NR > 1 { printf "\\n" } { printf "%s", $0 }')
      printf '{"type":"attachment","timestamp":"2099-01-01T00:00:00.000Z","attachment":{"type":"goal_status","met":false,"sentinel":true,"condition":"%s"}}\n' "$c" >> "$L" ;;
    esac
    echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  chmod +x "${ROOT}/herdr-stub"
}

# tell_project <b1's status> <sb's status> — the project ROOT/proj (P): b1 a story's builder in w:9 and
# conduct-e epic e's conductor in w:7, herdr listing them with <b1's status> and idle, Claude Code
# listing sb as <sb's status>, b1's pane an empty box, and sb's resume command on record. The command,
# from P, runs ROOT/msg's text through `swarm.sh tell b1 <kind>` (tell_cmd) or a fixture's own.
# The tree's binary is built here, where a git checkout builds it, so the command does not build it.
tell_project() {
  local r="${ROOT}/claude-config/swarm-dev/resume"
  P="${ROOT}/proj" H="${ROOT}/h"
  mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/docs/epics" "${P}/.swarm/state" "${H}" "${ROOT}/bin" "${r}" \
    "${ROOT}/claude-config/projects/proj"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  printf '%s\n' --- "status: building" "kind: code" "epic: e" --- "" "# b1" > "${P}/docs/stories/b1.md"
  printf '%s\n' --- "status: active" --- "" "# e" > "${P}/docs/epics/e.md"
  printf 'w:9 b1\nw:7 conduct-e\n' > "${P}/.swarm/state/tab"
  printf '2026-12-17\tcode\tb1\tclaude\topus\thigh\tsb\n' > "${P}/.swarm/agents.tsv"
  printf '%s\n' python3 -I "${r}/sb.py" claude --resume sb --model opus > "${r}/sb.argv"
  : > "${ROOT}/claude-config/projects/proj/sb.jsonl"
  printf 'b1 w:9 %s\nconduct-e w:7 idle\n' "$1" > "${H}/agents"
  echo "[{\"sessionId\": \"sb\", \"status\": \"$2\"}]" > "${H}/claude.json"
  cp "${TELL_PANES}/empty-box.txt" "${H}/screen"
  printf 'Fix the flaky test: seed 1234567890123456789 failed.\n' > "${ROOT}/msg"
  cp "${TELL_CLAUDE}" "${ROOT}/bin/claude"; chmod +x "${ROOT}/bin/claude"
  tell_herdr_stub
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" ) \
    > /dev/null 2>&1 || true
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" HERDR_ENV=1 "CLAUDE_STUB_AGENTS=${H}/claude.json" "CLAUDE_STUB_LOG=${H}/claude.log"
    "CLAUDE_PROJECTS_DIR=${ROOT}/claude-config/projects" SWARM_NOTE_WAKE_SECS=1 SWARM_PROMPT_TIMEOUT_MS=5000 SWARM_SLEEP_SCALE=0.01)
  FX_CALLS=("herdr agent list")
}

# tell_cmd <kind> [after] — the command: tell b1 <kind> ROOT/msg, then the bash [after], with q the queue's
# folder (.swarm/tells), exiting as tell did.
tell_cmd() {
  FX_CMD=(bash -c 'rc=0; bash "${@:1:5}" || rc=$?; q=.swarm/tells; '"${2:-:}"'; exit "${rc}"' _ "${TREE}/bin/swarm.sh" tell b1 "$1" "${ROOT}/msg")
}

# TELL_CHECK_GONE: [after] for a fixture whose check must not deliver: the check's token in b1.later is
# taken (as a new check's would be), under the queue's lock, so the check ends at its first look.
TELL_CHECK_GONE='mkdir "$q/b1.lock"; echo "$(date +%s) $$.1 -" > "$q/b1.later"; rmdir "$q/b1.lock"'
# TELL_UNTIL_GONE: [after] that waits (20 s at most) for b1's check to end: it removes b1.later.
TELL_UNTIL_GONE='for i in $(seq 100); do [ -e "$q/b1.later" ] || break; sleep 0.2; done'

# An idle builder is told findings, a nudge and a resume.
fx_tell_findings() { tell_project idle idle; tell_cmd findings; FX_CALLS+=("herdr agent prompt w:9"); }
fx_tell_nudge() { tell_project idle idle; tell_cmd nudge; FX_CALLS+=("herdr agent prompt w:9"); FX_EXPECT="told b1"; }
fx_tell_resume() { tell_project idle idle; tell_cmd resume; FX_CALLS+=("herdr agent prompt w:9"); }
# With goal on, findings are followed by their /goal, which sb's log shows set.
fx_tell_goal() {
  tell_project idle idle; echo "goal = 3" > "${P}/.claude/swarm/config"; tell_cmd findings
  FX_CALLS+=("herdr agent prompt w:9")
}
# A busy builder: the tell is queued (b1.findings, its line's born masked and the 19 digits of its text
# kept) and its check started; the check, at its first look 4 s on, finds its token taken and ends.
fx_tell_queued() {
  tell_project working busy
  FX_ENV+=(SWARM_NOTE_WAKE_SECS=4)
  tell_cmd findings "${TELL_CHECK_GONE}"
}
# A .sent whose born (2033's, under bash's largest number) is after this tell's: it is the older of two,
# so it is replaced, never sent.
fx_tell_replaced() {
  tell_project idle idle; mkdir -p "${P}/.swarm/tells"; echo 1999999999999999999 > "${P}/.swarm/tells/b1.nudge.sent"
  tell_cmd nudge
}
# A nudge queued for a busy builder; it goes idle, and the check delivers it at its first look. Its calls
# are compared as one background stream (FX_STEPS=one): which of tell's processes and the check's own they
# fall under depends on whether tell has exited by the check's first look.
fx_tell_delivered() {
  tell_project working busy
  FX_STEPS=one
  tell_cmd nudge 'printf "b1 w:9 idle\nconduct-e w:7 idle\n" > "$6/agents"; echo "[{\"sessionId\": \"sb\", \"status\": \"idle\"}]" > "$6/claude.json"; '"${TELL_UNTIL_GONE}"
  FX_CMD+=("${H}")
  FX_CALLS+=("herdr agent prompt w:9")
}

# TELL_API_STOP: a pane whose last turn ended on an API error.
TELL_API_STOP='⏺ Running the tests.
⏺ API Error: 529 Overloaded'
# A builder Claude Code reads busy, whose turn ended on an API error with herdr reading it idle: told at once.
fx_tell_api_stopped() {
  tell_project idle busy; echo "${TELL_API_STOP}" > "${H}/screen"
  tell_cmd nudge; FX_CALLS+=("herdr agent read w:9" "herdr agent prompt w:9")
}
# The queue's check on that builder, with a nudge queued for it: it finds the stop at its first look and
# delivers the nudge. It runs in the foreground, as _stop-kind, which a base with the _api-stopped arm runs,
# gives herdr SIGINT back in a background run, and diff_run.sh then cannot place the check's calls.
fx_tell_check_api_stopped() {
  tell_project idle busy; echo "${TELL_API_STOP}" > "${H}/screen"
  mkdir -p "${P}/.swarm/tells"
  printf 'b1 w:9 lead 1700000000000000000\nFix the flaky test.\n' > "${P}/.swarm/tells/b1.nudge"
  echo "1 7.7 -" > "${P}/.swarm/tells/b1.later"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _tell-queue-check b1 7.7)
  FX_CALLS+=("herdr agent read w:9" "herdr agent prompt w:9")
}

# tell_refused <b1's status> <sb's status> — a nudge refused on the state it read, with no prompt.
tell_refused() { tell_project "$1" "$2"; tell_cmd nudge; }
# No agent of this project holds b1: herdr lists only the conductor.
fx_tell_none() { tell_refused idle idle; echo "conduct-e w:7 idle" > "${H}/agents"; }
# sb is gone from Claude Code's list.
fx_tell_gone() { tell_refused idle idle; echo '[]' > "${H}/claude.json"; }
# Claude Code's list cannot be read.
fx_tell_unknown() { tell_refused idle idle; rm -f "${H}/claude.json"; }
# No session on record, and herdr lists b1 with no status it knows (unknown), blocked or odd.
fx_tell_herdr_unknown() { tell_refused unknown idle; : > "${P}/.swarm/agents.tsv"; }
fx_tell_herdr_blocked() { tell_refused blocked idle; : > "${P}/.swarm/agents.tsv"; cp "${TELL_PANES}/prompt.txt" "${H}/screen"; }
fx_tell_herdr_odd() { tell_refused sleeping idle; : > "${P}/.swarm/agents.tsv"; }
# sb waits on a dialog, and the pane shows one: refused, naming what the pane shows.
fx_tell_waiting() {
  tell_refused blocked idle; cp "${TELL_PANES}/prompt.txt" "${H}/screen"
  echo '[{"sessionId": "sb", "status": "waiting", "waitingFor": "dialog open"}]' > "${H}/claude.json"
  FX_CALLS+=("herdr agent read w:9")
}
# herdr cannot list its agents.
fx_tell_nolist() { tell_refused idle idle; : > "${H}/nolist"; }
# herdr lists b1 in a pane no record of this project names: another project's agent.
fx_tell_foreign() { tell_refused idle idle; printf 'b1 w:3 idle\nconduct-e w:7 idle\n' > "${H}/agents"; }
# herdr lists b1 blocked over a clear pane and refuses the nudge as blocked once: the pane is read, b1
# is reported idle (the stale-blocked incident) and the second try goes.
fx_tell_stale_blocked() {
  tell_project blocked idle; tell_cmd nudge; : > "${H}/refuse"
  FX_CALLS+=("herdr agent read w:9" "herdr pane report-agent w:9" "herdr agent prompt w:9")
}

# tell_note [after] — ROOT/msg as a note to conduct-e, then the bash [after], with q the inbox's folder
# (.swarm/inbox), exiting as tell did.
tell_note() {
  FX_CMD=(bash -c 'rc=0; bash "$1" tell conduct-e note "$2" || rc=$?; q=.swarm/inbox; '"${1:-:}"'; exit "${rc}"' _ "${TREE}/bin/swarm.sh" "${ROOT}/msg")
}
# TELL_LATER_GONE: [after] that waits (20 s at most) for the note's later check to end.
TELL_LATER_GONE='for i in $(seq 100); do [ -e "$q/conduct-e.later" ] || break; sleep 0.2; done'
# An idle conductor: noted and prompted now; the later check, a second on, prompts it once more, as its
# inbox is still there.
fx_tell_note_wake() { tell_project idle idle; tell_note "${TELL_LATER_GONE}"; FX_CALLS+=("herdr agent prompt w:7"); }
# One mid-turn (herdr reads it working, and no session is on record): noted, never prompted.
fx_tell_note_busy() { tell_project idle idle; printf 'b1 w:9 idle\nconduct-e w:7 working\n' > "${H}/agents"; tell_note "${TELL_LATER_GONE}"; }
# One that wrote its report: refused, naming the exit, and nothing written.
fx_tell_note_report() { tell_project idle idle; echo "done" > "${P}/.swarm/conduct-e.report.md"; tell_note "${TELL_LATER_GONE}"; }
# TELL_TWO_SECS: the wake's minute for the fixtures of two notes. The second note must land inside it: one that
# lands after it finds the later check gone and starts another, which makes calls of its own, so a short minute
# makes the number of calls depend on the machine. TELL_TWO_GONE waits (40 s at most) for that check to end.
TELL_TWO_SECS=15
TELL_TWO_GONE='for i in $(seq 200); do [ -e .swarm/inbox/conduct-e.later ] || break; sleep 0.2; done'
# Two notes inside the wake's minute: the first prompts it, the second does not, and the
# later check prompts it once the minute is up.
fx_tell_note_two() {
  tell_project idle idle
  FX_ENV+=(SWARM_NOTE_WAKE_SECS="${TELL_TWO_SECS}")
  FX_CMD=(bash -c 'rc=0; bash "$1" tell conduct-e note "$2" || rc=$?; bash "$1" tell conduct-e note "$2" || rc=$?
'"${TELL_TWO_GONE}"'; exit "${rc}"' _ "${TREE}/bin/swarm.sh" "${ROOT}/msg")
  FX_CALLS+=("herdr agent prompt w:7")
}
# Two notes to a conductor paused for upgrade's handover, so neither prompts it: the first from epic f's
# conductor's pane, the second from review-b1's. Each is headed with its sender's name. The later check
# (TELL_TWO_SECS on) is still pending when the second lands, so one check runs.
fx_tell_note_sender() {
  tell_project idle idle; mkdir -p "${P}/.swarm/inbox"; : > "${P}/.swarm/inbox/conduct-e.upgrade"
  echo "w:5 conductor" > "${P}/.swarm/state/f"; echo "w:6 review-b1" > "${P}/.swarm/state/b1"
  printf '2026-12-17\tconduct\tconduct-f\tclaude\topus\thigh\tsf\n2026-12-17\treview\treview-b1\tclaude\topus\thigh\tsr\n' >> "${P}/.swarm/agents.tsv"
  printf 'conduct-f w:5 idle\nreview-b1 w:6 idle\n' >> "${H}/agents"
  FX_STEPS=one
  FX_ENV+=(SWARM_NOTE_WAKE_SECS="${TELL_TWO_SECS}")
  FX_CMD=(bash -c 'rc=0; HERDR_PANE_ID=w:5 bash "$1" tell conduct-e note "$2" || rc=$?; HERDR_PANE_ID=w:6 bash "$1" tell conduct-e note "$2" || rc=$?
'"${TELL_TWO_GONE}"'; exit "${rc}"' _ "${TREE}/bin/swarm.sh" "${ROOT}/msg")
}

# tell_lead <line> <check> — a nudge queued for b1 as <line> (`<slug> <pane> <from> <born>`), and b1.later
# as <check> leaves it. The command, from the lead's pane, is `swarm.sh _tell-queue-check b1 1.1` when
# <check> holds that token (its exit printed), then one `swarm.sh wait --lead 0` poll, which prints the
# queue's lines; it deletes .swarm/lead/events-at, whose events.tsv inode differs between two runs, and
# writes the epoch second that ends each line of .swarm/lead/stuck as <epoch>, as diff_fixtures_resend.sh does.
tell_lead() {
  tell_project idle idle
  mkdir -p "${P}/.swarm/tells" "${P}/.swarm/lead"
  { echo "$1"; cat "${ROOT}/msg"; } > "${P}/.swarm/tells/b1.nudge"
  echo "$2" > "${P}/.swarm/tells/b1.later"
  # ps: the real one, but a process list (-A) keeps only this run's processes (their command lines name
  # ROOT): the other tree's run telling its own b1 at the same time would skip b1 here (resend_busy).
  printf '#!/bin/sh\ncase " $* " in *" -A "*) %s "$@" | grep -F %q; exit 0 ;; esac\nexec %s "$@"\n' \
    "$(command -v ps)" "${ROOT}" "$(command -v ps)" > "${ROOT}/bin/ps"
  chmod +x "${ROOT}/bin/ps"
  FX_ENV+=(HERDR_PANE_ID=w:lead)
  FX_CMD=(bash -c 'rc=0; [[ "$(cut -d" " -f2 .swarm/tells/b1.later)" != 1.1 ]] || { bash "$1" _tell-queue-check b1 1.1; echo "check exit=$?"; }
bash "$1" wait --lead 0 || rc=$?
rm -f .swarm/lead/events-at; [[ ! -f .swarm/lead/stuck ]] || perl -pi -e "s/\t\d+\$/\t<epoch>/" .swarm/lead/stuck; exit "${rc}"' _ "${TREE}/bin/swarm.sh")
}
# Queued for w:8, which b1 no longer holds: the check (run here in the foreground) hands it to the lead
# as undelivered, and wait --lead prints its line.
fx_tell_moved() { tell_lead "b1 w:8 conductor 1000000000000000000" "$(date +%s) 1.1 -"; }
# Its check stopped (b1.later names a pid that has ended): wait --lead hands the tell to the lead.
fx_tell_stopped() { tell_lead "b1 w:9 conductor 1000000000000000000" "$(date +%s) 2.2 $(bash -c 'echo $$')"; }
