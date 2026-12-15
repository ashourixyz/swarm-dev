#!/usr/bin/env bash
# agent_state_test.sh — structural: herdr's agent_status is read only where the agent-state epic
# allows, so a Claude agent's state always comes from its session (tidy_panes, the one caller with no
# session, is also run below: its pane-closed lines). An awk walk over swarm.sh,
# bin/lib/*.sh and bin/lib/*.py tracks the enclosing bash function (a .py file is named for the one it runs for);
# every non-comment line naming
# agent_status must sit in an allowlisted place. Also: agent_state is called without a session only
# from tidy_panes, and no `herdr agent read ... |` pipeline scrapes a pane. Run on another file with
# `bash tests/agent_state_test.sh <swarm.sh>`.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

iso="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${iso}"' EXIT
export CLAUDE_CONFIG_DIR="${iso}/claude-config"   # under its own root, so parallel runs share no ~/.claude

SWARM="${1:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh}"
LIB="$(dirname "${SWARM}")/lib"
fails=0

check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

# The bash functions that may read agent_status, each with its reason.
ALLOWED="
deliver_prompt  the taken-up gate: herdr's working or blocked after a prompt, for any agent (out of the epic's scope)
prompt_once     deliver_prompt's prompt: herdr's working or blocked in its reply
last_json       prompt_once's reader: the status or error code in herdr's reply to the prompt
agent_info      deliver_prompt's own read (herdr agent get): before a prompt, and after one herdr named no status for (prompt_settle)
agent_field     the definition: the one reader of herdr's agent list
list_field      agent_field's reader, for a caller that reads herdr's list once and must tell a failed read from a gone agent (tell_queue_pass)
agent_status    the definition: herdr's status for an agent, used only by the fallbacks here
read_state      the reader's herdr fallback for tell and free_agent_name: codex, or no session recorded
herdr_wait      wait's herdr fallback: codex, or no session recorded
herdr_step      herdr_wait's step, its stream or herdr agent wait: codex, or no session recorded
herdr_events    herdr_wait's event stream (the binary's _herdr-events): codex, or no session recorded
close_lists     close's guard, read once per close: herdr's word for an agent no session answers for
merged_review   reconcile's close of a merged story's review agent: herdr's word when its session is gone, as close_lists reads it
close_idle_wait close_when_idle's close of a review pane retired under its own merge: herdr's word when no session answers for it (none recorded, or gone), as merged_review reads it
turn_ended      an API-error or auto-denied stop: herdr's done or idle, while open background shells keep the session busy
upgrade_herdr_status upgrade_state's herdr word, read afresh within a deadline: read_state's fallback for an agent no session answers for, and turn_ended's done or idle for upgrade_api_stopped
tell_state      tell's between-turns check: herdr's done or idle in tell's one list, while background shells keep the session busy; the session log (between_turns) decides
between_turns   a turn that ended on the agent's own swarm.sh waits: herdr's done or idle, while those background shells keep the session busy; its session log (_bg-running --between) decides
turn_stopped    a conductor's wait --idle: herdr's done or idle, its session log's turn over and no background task live (_turn-stopped) decide, however Claude Code reads the session
resend_pass     wait --lead's resend: herdr's idle in the poll's one list picks whose pane to read; the session log (turn_since) decides
prompt_lines    wait --lead's prompt: lines: herdr's blocked, idle or done in the poll's one list picks whose pane to read; the pane (stuck_kind) decides
prompt_wanted   wait --lead's skip of prompt_lines: herdr's blocked, idle or done on this project's panes says whether to look at all
next_bridge_reads the _next-reads arm's report kind: agent_field's agent_status any over the one list next read, a name check for the binary's next (does any project's agent hold the name), never an agent's state
"
# Allowed anywhere, with no list entry:
#   `-z "$(agent_field <name> agent_status any)"`, or list_field's on a list already read
#   (`-z "$(list_field <name> agent_status any <<< "${list}")"`) — a name check: does any agent hold
#   the name. Any other use of the `any` form reads herdr's status.
# The one function that may call agent_state with no session (its no-entry fallback):
#   tidy_panes — closes empty panes and retired ones, and retired is retire_agent's rename in
#   herdr, which no session reports. herdr's done or idle closes a pane only once its story or epic
#   has left the board and its worktree holds nothing to lose.
NO_SESSION_CALLER=tidy_panes
# The one function that may call herdr_wait, which has no session guard of its own:
#   settle — calls it only when session_state answered `herdr` (codex, or no session recorded).
HERDR_WAIT_CALLER=settle

# walk — one line per violation: "<file>:<line>: <function>: <what>".
walk() {
  awk -v allowed="$(awk 'NF {print $1}' <<< "${ALLOWED}" | tr '\n' ' ')" -v nosess="${NO_SESSION_CALLER}" -v hwait="${HERDR_WAIT_CALLER}" '
    BEGIN { n = split(allowed, a, " "); for (i = 1; i <= n; i++) ok[a[i]] = 1 }
    # no_session(line) — the line calls agent_state with fewer than three arguments, or a None third.
    function no_session(line,   args, f) {
      if (!match(line, /agent_state\(/)) return 0
      args = substr(line, RSTART + RLENGTH)
      while (gsub(/\([^()]*\)/, "", args)) {}
      args = substr(args, 1, index(args ")", ")") - 1)
      return split(args, f, ",") < 3 || f[3] ~ /^ *(s *= *)?None *$/
    }
    FNR == 1 { sh = FILENAME !~ /\.py$/; fn = sh ? "" : FILENAME; sub(/.*\//, "", fn); sub(/\.py$/, "", fn) }
    sh && match($0, /^[A-Za-z0-9_]+\(\) *\{/) { fn = substr($0, 1, index($0, "(") - 1); one = ($0 ~ /\}[ \t]*(#.*)?$/) }
    {
      where = fn
      if ($0 !~ /^[ \t]*#/) {
        l = $0; gsub(/-z "\$\((agent_field|list_field) "[^"]*" agent_status any( <<< "\$[^"]*")?\)"/, "", l)
        if (l ~ /agent_status/ && !ok[fn])
          print FILENAME ":" FNR ": " where ": reads agent_status"
        if ($0 !~ /^def / && no_session($0) && fn != nosess)
          print FILENAME ":" FNR ": " where ": calls agent_state with no session"
        if ($0 ~ /(^|[^A-Za-z0-9_])herdr_wait([ \t]|$)/ && fn != hwait)
          print FILENAME ":" FNR ": " where ": calls herdr_wait"
        cmd = cmd " " $0 # a command continued with \ is checked whole, on its last line
        if ($0 !~ /\\$/) {
          if (cmd ~ /herdr agent read[^|]*\|([^|]|$)/) print FILENAME ":" FNR ": " where ": pipes herdr agent read"
          cmd = ""
        }
      }
    }
    one { fn = ""; one = 0 }
    sh && /^\}/ { fn = "" }
  ' "${SWARM}" "${LIB}"/*.sh "${LIB}"/*.py
}

out="$(walk)"
[[ -z "${out}" ]] || printf '%s\n' "${out}"
none() { ! grep -q "$1" <<< "${out}"; }
check "agent_status is read only in allowlisted places" none ': reads agent_status$'
check "agent_state is called with no session only from ${NO_SESSION_CALLER}" none ': calls agent_state with no session$'
check "herdr_wait is called only from ${HERDR_WAIT_CALLER}" none ': calls herdr_wait$'
check "no herdr agent read output is piped" none ': pipes herdr agent read$'
# The walk is only as good as its anchors: each allowlisted place must exist, or a rename would pass.
for fn in $(awk 'NF {print $1}' <<< "${ALLOWED}") "${NO_SESSION_CALLER}" "${HERDR_WAIT_CALLER}"; do
  check "allowlisted ${fn} is defined" grep -Eq "^${fn}\(\) *\{" "${SWARM}" "${LIB}"/*.sh
done

# --- tidy --yes, tidy_panes run: one pane-closed line per pane it closes, its target the retired
# agent's name, with pane= and agent_fields' slug= and role= (a -done name reads the name before it).
# w:2 and w:3 hold retired builders; herdr refuses to close w:4 (its pane id is in ${iso}/stuck), which
# gets no line. herdr is a stub on PATH that answers from the files under ${iso}.
p="${iso}/proj"; mkdir -p "${p}/.claude/swarm" "${p}/.swarm/state" "${iso}/bin"; : > "${p}/.claude/swarm/config"
printf '%s\n' "w:2 ta" "w:3 tb" "w:4 tc" > "${p}/.swarm/state/t"; echo w:4 > "${iso}/stuck"
printf '2026-10-01\tcode\t%s\tclaude\topus\thigh\tsess-%s\n' ta ta tb tb tc tc > "${p}/.swarm/agents.tsv"
echo '{"result":{"panes":[{"pane_id":"w:2"},{"pane_id":"w:3"},{"pane_id":"w:4"}]}}' > "${iso}/panes.json"
echo '{"result":{"agents":[{"pane_id":"w:2","name":"ta-done","agent_status":"idle"},{"pane_id":"w:3","name":"tb-done","agent_status":"idle"},{"pane_id":"w:4","name":"tc-done","agent_status":"idle"}]}}' > "${iso}/agents.json"
printf '#!/bin/sh\nI="%s"\n' "${iso}" > "${iso}/bin/herdr"
cat >> "${iso}/bin/herdr" <<'STUB'
case "$1 $2" in
  "agent list") cat "$I/agents.json" ;;
  "pane list") cat "$I/panes.json" ;;
  "pane close") if grep -qxF "$3" "$I/stuck"; then exit 1; fi ;;
esac
STUB
chmod +x "${iso}/bin/herdr"
(cd "${p}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:0 PATH="${iso}/bin:${PATH}" bash "${SWARM}" tidy --yes >/dev/null 2>&1) || true
closed="$(awk -F'\t' '$2 == "pane-closed" { print $3 "|" $5 }' "${p}/.swarm/events.tsv" 2>/dev/null | no_version | sort)"
check "tidy --yes over two retired panes writes two pane-closed lines, one per pane id, slug= and role= from the name before -done" \
  test "${closed}" = "ta-done|ok ~~ pane=w:2 slug=ta role=code"$'\n'"tb-done|ok ~~ pane=w:3 slug=tb role=code"
check "a pane herdr could not close (w:4) writes no pane-closed line, and stays on record" \
  test "$(grep -c 'pane=w:4' <<< "${closed}")|$(cat "${p}/.swarm/state/t")" = "0|w:4 tc"

# --- tidy, then tidy --yes, over done agents whose story or epic left origin's board. origin is a bare
# repo whose board holds story on-board and epic live-epic. Builder gone (w:21) and its review agent
# (w:22) run in proj-wt/gone, pushed and clean; conductor w:23 is in tab old-epic. Each session log,
# under CLAUDE_CONFIG_DIR in the test root, shows its turn ended with only a swarm.sh watch live: the
# builders' sessions are agents.tsv's, the conductor's is the one herdr names. All three close.
# Builder unpushed (w:24) has a commit origin lacks, so it is kept and named. on-board's builder (w:25),
# live-epic's conductor (w:26) and the backlog conductor (w:27) are not listed at all. If tidy stopped
# reading origin's board, w:25 and w:26 would be listed; if it stopped checking the worktree, w:24 would
# close; if it dropped the backlog check, w:27 would close.
q="${iso}/done"; mkdir -p "${q}/home"
printf '[user]\n\tname = t\n\temail = t@t\n[commit]\n\tgpgsign = false\n[init]\n\tdefaultBranch = main\n' > "${q}/home/.gitconfig"
qgit() { GIT_CONFIG_GLOBAL="${q}/home/.gitconfig" GIT_CONFIG_NOSYSTEM=1 git "$@" >/dev/null 2>&1; }
p="${q}/proj"; mkdir -p "${p}/docs/stories" "${p}/docs/epics" "${p}/.claude/swarm" "${p}/.swarm/state"
: > "${p}/.claude/swarm/config"; echo .swarm/ > "${p}/.gitignore"
echo x > "${p}/docs/stories/on-board.md"; echo x > "${p}/docs/epics/live-epic.md"
qgit init --bare "${q}/origin.git"
qgit -C "${p}" init; qgit -C "${p}" add -A; qgit -C "${p}" commit -m board
qgit -C "${p}" remote add origin "${q}/origin.git"; qgit -C "${p}" push -u origin main; qgit -C "${p}" remote set-head origin main
for s in gone unpushed on-board; do
  qgit -C "${p}" worktree add -b "story/${s}" "${q}/proj-wt/${s}" main
  echo "${s}" > "${q}/proj-wt/${s}/work"; qgit -C "${q}/proj-wt/${s}" add work; qgit -C "${q}/proj-wt/${s}" commit -m "${s}"
  [[ "${s}" == unpushed ]] || qgit -C "${q}/proj-wt/${s}" push -u origin "story/${s}"
done
printf '%s\n' "w:21 gone" "w:22 review-gone" "w:24 unpushed" "w:25 on-board" > "${p}/.swarm/state/epic-a"
echo "w:23 conductor" > "${p}/.swarm/state/old-epic"
echo "w:26 conductor" > "${p}/.swarm/state/live-epic"
backlog="$(cd "${p}" && env -u SWARM_PROJECT bash "${SWARM}" _conductor backlog)"
echo "w:27 conductor" > "${p}/.swarm/state/${backlog}"
# done_agent <pane> <cwd> [session] — one done agent of herdr's list, naming the session when given.
done_agent() {
  local s=""
  [[ -z "${3:-}" ]] || s=",\"agent_session\":{\"value\":\"$3\"}"
  printf '{"pane_id":"%s","agent_status":"done","cwd":"%s"%s}' "$1" "$2" "${s}"
}
mkdir -p "${q}/claude/projects/p"
for s in gone review-gone conductor; do
  printf '%s\n' '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"u1","name":"Bash","input":{"command":"swarm.sh watch","run_in_background":true}}]}}' \
    '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"u1","content":"Command running in background with ID: b1"}]},"toolUseResult":{"backgroundTaskId":"b1"}}' \
    '{"type":"assistant","message":{"content":[{"type":"text","text":"waiting"}],"stop_reason":"end_turn"}}' > "${q}/claude/projects/p/sess-${s}.jsonl"
done
printf '2026-10-01\tcode\t%s\tclaude\topus\thigh\tsess-%s\n' gone gone review-gone review-gone > "${p}/.swarm/agents.tsv"
echo "{\"result\":{\"agents\":[$(done_agent w:21 "${q}/proj-wt/gone"),$(done_agent w:22 "${q}/proj-wt/gone"),$(done_agent w:23 "${p}" sess-conductor),$(done_agent w:24 "${q}/proj-wt/unpushed"),$(done_agent w:25 "${q}/proj-wt/on-board"),$(done_agent w:26 "${p}"),$(done_agent w:27 "${p}")]}}" > "${iso}/agents.json"
echo '{"result":{"panes":[{"pane_id":"w:21"},{"pane_id":"w:22"},{"pane_id":"w:23"},{"pane_id":"w:24"},{"pane_id":"w:25"},{"pane_id":"w:26"},{"pane_id":"w:27"}]}}' > "${iso}/panes.json"
printf '#!/bin/sh\nexit 1\n' > "${iso}/bin/gh"; chmod +x "${iso}/bin/gh"
run_tidy() { (cd "${p}" && env -u SWARM_PROJECT -u CLAUDE_PROJECTS_DIR CLAUDE_CONFIG_DIR="${q}/claude" GIT_CONFIG_GLOBAL="${q}/home/.gitconfig" GIT_CONFIG_NOSYSTEM=1 HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:0 PATH="${iso}/bin:${PATH}" bash "${SWARM}" tidy "$@" 2>&1) || true; }
# A pane line ends with its [<tab> <pane>]; tidy_worktrees' own keep lines do not.
listed="$(run_tidy | grep -E ' \[[^ ]+ w:[0-9]+\]$' || true)"
want="  close gone (done; its story left the board)  [epic-a w:21]
  close review-gone (done; its story left the board)  [epic-a w:22]
  close conductor (done; its epic left the board)  [old-epic w:23]
  keep unpushed (done; its story left the board, but its worktree has commits not on origin)  [epic-a w:24]"
check "tidy lists the done builder, review agent and conductor whose item left origin's board as close lines, and keeps and names the one with unpushed work" \
  test "${listed}" = "${want}"
[[ "${listed}" == "${want}" ]] || printf 'tidy listed:\n%s\n' "${listed}"
yes_out="$(run_tidy --yes)"
check "tidy --yes closes those three, and keeps the unpushed, on-board and live-epic panes on record" \
  test "$(grep -c '^closed 3$' <<< "${yes_out}")|$(cat "${p}/.swarm/state/epic-a")|$(cat "${p}/.swarm/state/live-epic")|$([[ -e "${p}/.swarm/state/old-epic" ]] || echo gone)" \
  = "1|w:24 unpushed"$'\n'"w:25 on-board|w:26 conductor|gone"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
