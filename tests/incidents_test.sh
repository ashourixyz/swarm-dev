#!/usr/bin/env bash
# incidents_test.sh — the incident events. swarm.sh wait runs for real, with herdr and claude stubs on
# PATH: its timeout writes one wait-timeout line (not for an agent still working: a busy session, or
# herdr's route timing out with nothing printed and herdr saying working; nor for a conductor's slice,
# nor for herdr's wait failing early), with activity= naming the stall reads that are 1 (or none) only
# when the agent made no commit and wrote no own work to its session log during the wait. An expired
# login writes one login line however often it is waited on, and one more after an ok findings, nudge,
# resume or bare tell (matched through agent_name, so a long slug's counts), or a start of the name (a
# story, an agent, or a conduct or review-agent whose name cuts to it), but not after a note, a failed
# tell or a stalled, sign-blocked or sign-clear incident; a wait --stall on a builder whose name is cut
# at 32 characters logs its stalled incident with its story's whole slug. Then stall_reads' cases, read off
# the escalate line of a swarm.sh step-up <slug> stalled run by hand on stall_scene's builder with
# escalate_ladder set. Then, with bin/lib sourced and its helpers stubbed, a close that ends a stuck builder's build with no open or
# merged PR one idle-no-pr line (its waits none), and none for a stalled, paused, cleared-on-error or
# impossible close or a build with an open PR. The close's and the login's lines carry the builder's
# slug= and role= (agent_fields, whose cases come next: a review agent, a conductor, a retired -done2
# name, a name with no agents.tsv line and one cut at 32 characters). With escalate_ladder set, a wait --stall that
# steps a stalled builder up for real prints step-up's lines, then the longest-running line with its PID
# warning, and one while another step-up holds the story's lock prints the busy line, then that line as read. Then flow's incidents section over
# a fixture events.tsv holding six kinds on two days prints the per-day count of each. Over the same
# fixture, with intervene lines of two causes and stalled incidents added, it counts per kind and cause,
# lists each stalled incident's bg, test and sign (- when not measured) and counts the false stalls.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}

# As swarm.sh sets them, for the libraries sourced alone below.
export AGENT_NAME_MAX=32 BUILDER_ROLES="code code-risky code-sonnet docs chore escalate verify" CFG_stall_minutes=30
# swarm.sh's agent_name, for the same.
agent_name() { local n; n=$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]' | tr -c 'a-z0-9_-' '-'); [[ "${n}" =~ ^[a-z] ]] || n="s${n}"; printf '%s' "${n:0:32}"; }
# lib_frame — binary_run's frame as swarm.sh sets it (binary.sh, die, the die file and the settings), for a
# harness below whose bin/lib call may run the binary. BOARD is the harness's own.
lib_frame() {
  # shellcheck source=bin/lib/binary.sh
  source "${REPO}/bin/lib/binary.sh"
  die() { echo "$*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; board_rel() { :; }; BOARD_IN_REPO=0
}
# sites <case> — run one close case in a fresh project, in a subshell with agents.sh and lifecycle.sh
# sourced and their helpers stubbed, and print the incident lines' command, target and outcome (without
# its tail). Agent a is a code builder in agents.tsv.
sites() (
  PROJECT_DIR="${ROOT}/p-$1"; SWARM_HOME="${REPO}"; BOARD="${PROJECT_DIR}/board"; CFG_goal=off; CFG_step_up_findings=3; CFG_top_rung_rounds=2
  mkdir -p "${PROJECT_DIR}/.swarm"
  printf '2026-10-30\tcode\ta\tclaude\topus\thigh\t-\n' > "${PROJECT_DIR}/.swarm/agents.tsv"
  # shellcheck source=bin/lib/agents.sh
  source "${REPO}/bin/lib/agents.sh"
  # shellcheck source=bin/lib/lifecycle.sh
  source "${REPO}/bin/lib/lifecycle.sh"
  lib_frame
  impossible_refused() { return 1; }
  impossible_story() { :; }
  json() { python3 -c "import json,os,sys; d=json.load(sys.stdin); e=os.environ; print($1)"; }
  own_target() { echo w:1; }
  session_state() { echo idle; }
  login_expired() { return 1; }
  nudge_reason() { echo "you are idle and story/a has no PR"; }
  herdr() { :; }
  archive_session() { :; }
  close_panes() { :; }
  clear_build() { :; }
  held_story() { :; }
  escalate_story() { :; }
  get_fm() { :; }
  set_fm() { :; }
  stub_prs='[{"state":"CLOSED"}]'
  failed_build() { echo "${stub_prs}"; }
  case "$1" in
    stuck) settle() { echo idle; }; wait_agent a 1000; wait_agent a 1000; close_agent a met ;;
    stalled|paused|cleared-on-error|impossible) close_agent a "$1" ;;
    open-pr) stub_prs='[{"state":"OPEN"}]'; close_agent a ;;
  esac >/dev/null 2>&1 || true
  awk -F'\t' -v OFS='\t' "${EVENT_OUTCOME_AWK}"'$2 == "incident" { print $2, $3, outcome($5) }' "${EVENTS_LOG}" 2>/dev/null || true
)
# site_fields <case> — the fields() of each incident line sites <case> wrote, as `<outcome kind> <k=v>...`
# (keys sorted), one line each.
site_fields() { incident_fields "${ROOT}/p-$1/.swarm/events.tsv"; }
# incident_fields <events.tsv> [key...] — the same over any events.tsv, keeping only the keys named, else
# every key but version= (the plugin's own version, on every line swarm.sh writes).
incident_fields() {
  python3 -I -c 'import sys; sys.path.insert(0, sys.argv[1])
from events_outcome import fields, outcome
keep = sys.argv[3:]
for line in open(sys.argv[2]):
    row = line.rstrip("\n").split("\t")
    if row[1] == "incident":
        kv = sorted((k, v) for k, v in fields(row).items() if (k in keep if keep else k != "version"))
        print(" ".join([outcome(row).split(":")[0]] + ["%s=%s" % p for p in kv]))' \
    "${REPO}/bin/lib" "$@"
}

# --- swarm.sh wait, driven from outside. herdr and claude (tests/claude_stub.sh) are stubs on PATH.
# herdr lists each "<name> <pane>" line of W/agents with the status in W/hstatus (working by default);
# its agent wait runs W/on-wait when it exists, then fails at once with W/waitfail, else times out after
# its --timeout; its process-info prints W/pi when it exists; it reads every pane as empty.
W="${ROOT}/w"; WB="${W}/bin"; mkdir -p "${WB}" "${W}/projects/p"
cp "${REPO}/tests/claude_stub.sh" "${WB}/claude"
printf '#!/bin/sh\nH="%s"\n' "${W}" > "${WB}/herdr"
cat >> "${WB}/herdr" <<'STUB'
echo "$*" >> "$H/herdr.log"
case "$1 $2" in
  "agent list") st=$(cat "$H/hstatus" 2>/dev/null || echo working)
    awk -v s="$st" 'BEGIN { printf "{\"result\":{\"agents\":[" }
      { printf "%s{\"name\":\"%s\",\"agent_status\":\"%s\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, s, $2 }
      END { print "]}}" }' "$H/agents" ;;
  "agent wait") [ -x "$H/on-wait" ] && "$H/on-wait"
    [ -e "$H/waitfail" ] && { echo '{"error":{"code":"agent_not_found"}}' >&2; exit 1; }
    ms=$(echo "$*" | sed -n 's/.*--timeout \([0-9]*\).*/\1/p')
    sleep "$(awk -v m="${ms:-0}" 'BEGIN { printf "%.3f", m / 1000 }')"
    echo '{"error":{"code":"timeout"}}' >&2; exit 1 ;;
  "pane process-info") [ -e "$H/pi" ] && cat "$H/pi" ;;
esac
exit 0
STUB
chmod +x "${WB}/herdr"
# ps, on PATH only for act-test: pane w:1's shell (100) runs claude, whose tool shell runs make test.
PS_BIN="${W}/ps-bin"; mkdir -p "${PS_BIN}"
printf '%s\n' '#!/bin/sh' "printf '%s\\n' '100 1 20:00 -zsh' '200 100 20:00 claude' '300 200 10:00 /bin/zsh -c make test' '310 300 10:00 make test'" > "${PS_BIN}/ps"
chmod +x "${PS_BIN}/ps"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
P="${W}/proj"; OLD=$(($(date +%s) - 7200))
# scene <slug> <agent> <role> <session status|-> — a fresh project P: a git repo with ready code story
# <slug> on its board, built in worktree P-wt/<slug> whose one commit is 2 hours old; agent <agent>, of
# <role>, open in pane w:1. With a status, its Claude session sess-a is listed so, and its log holds one
# tool call, 2 hours old; with -, it has no session and herdr answers for it.
scene() {
  rm -rf "${P}" "${P}-wt" "${W}/on-wait" "${W}/waitfail" "${W}/pi" "${W}/hstatus" "${W}/once" "${W}/projects/p" "${W}/claude.json"
  mkdir -p "${W}/projects/p"
  "${GIT[@]}" init -q "${P}"; mkdir -p "${P}/docs/stories" "${P}/.claude/swarm" "${P}/.swarm/state"
  : > "${P}/.claude/swarm/config"
  printf '%s\n' --- "status: ready" "kind: code" --- "" "# $1" > "${P}/docs/stories/$1.md"
  "${GIT[@]}" -C "${P}" add -A; "${GIT[@]}" -C "${P}" commit -qm init
  "${GIT[@]}" -C "${P}" worktree add -q -b "story/$1" "${P}-wt/$1"
  echo work > "${P}-wt/$1/work.txt"; "${GIT[@]}" -C "${P}-wt/$1" add work.txt
  GIT_COMMITTER_DATE="@${OLD}" "${GIT[@]}" -C "${P}-wt/$1" commit -qm work
  echo "w:1 $2" > "${P}/.swarm/state/$1"; echo "$2 w:1" > "${W}/agents"; : > "${P}/.swarm/events.tsv"
  if [[ "$4" == - ]]; then
    printf '2026-10-30\t%s\t%s\tclaude\topus\thigh\t-\n' "$3" "$2" > "${P}/.swarm/agents.tsv"
  else
    printf '2026-10-30\t%s\t%s\tclaude\topus\thigh\tsess-a\n' "$3" "$2" > "${P}/.swarm/agents.tsv"
    echo "[{\"sessionId\":\"sess-a\",\"status\":\"$4\"}]" > "${W}/claude.json"
    say "${OLD}"
  fi
}
# say <epoch> — a tool call at <epoch> in sess-a's log: its own work, a sign of life.
say() {
  printf '{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus-5-5","content":[{"type":"tool_use","id":"t1","name":"Bash"}]}}\n' \
    "$(TZ=UTC date -r "$1" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || TZ=UTC date -d "@$1" +%Y-%m-%dT%H:%M:%SZ)" >> "${W}/projects/p/sess-a.jsonl"
}
# on_wait <shell> — run <shell> in herdr's agent wait, the first time only.
on_wait() { printf '#!/bin/sh\n%s\nrm -f "%s/on-wait"\n' "$1" "${W}" > "${W}/on-wait"; chmod +x "${W}/on-wait"; }
# wait_on <args...> — swarm.sh wait <args> in P, its output dropped.
wait_on() {
  (cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 CLAUDE_PROJECTS_DIR="${W}/projects" CLAUDE_STUB_AGENTS="${W}/claude.json" \
    PATH="${WB}:${PATH}" bash "${REPO}/bin/swarm.sh" wait "$@") >/dev/null 2>&1 || true
}
# incidents — P's incident lines: command, target and outcome (without its tail).
incidents() { awk -F'\t' -v OFS='\t' '$2 == "incident" { sub(/ ~~ .*/, "", $5); print $2, $3, $5 }' "${P}/.swarm/events.tsv"; }
# event <command> <target> [outcome] — an events.tsv line in P, as swarm.sh logs one (outcome ok).
event() { printf '%s\t%s\t%s\tw:1\t%s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "$2" "${3:-ok}" >> "${P}/.swarm/events.tsv"; }
# timeout_scene <case> — one wait whose session (or herdr) never settles, by <case>, then its incidents.
# Claude Code lists a status swarm.sh does not know (blocked) as unknown.
timeout_scene() {
  case "$1" in
    blocked|busy) scene a a code "$1"; wait_on a 1000 ;;
    herdr:*) scene a a code -; echo "${1#herdr:}" > "${W}/hstatus"; wait_on a 1000 ;;
    slice) scene a conduct-e conduct blocked
      # Its second slice's herdr wait finds the session gone, which ends the wait.
      printf '#!/bin/sh\n[ -e "%s/once" ] && echo "[]" > "%s/claude.json"\ntouch "%s/once"\n' "${W}" "${W}" "${W}" > "${W}/on-wait"
      chmod +x "${W}/on-wait"; SWARM_CONDUCTOR_SLICE_MS=1000 SWARM_CONDUCTOR_POLL=0 wait_on --until-report conduct-e ;;
    herdr-fails) scene a a code blocked; touch "${W}/waitfail"; wait_on a 60000 ;;
  esac
  incidents
}
# act <case> — a timeout on builder a, unknown to Claude Code, whose worktree's last commit and last own
# work in its log are 2 hours old, then its incidents' fields: act-test with make test in its pane,
# act-commit with a commit made during the wait, act-same with one in the second the wait began,
# act-session with a tool call in its log during the wait, act-none with none of these.
act() {
  local at
  scene a a code blocked
  case "$1" in
    act-test) echo '{"result":{"process_info":{"pane_id":"w:1","shell_pid":100}}}' > "${W}/pi"; PATH="${PS_BIN}:${PATH}" wait_on a 1000 ;;
    act-commit) on_wait "sleep 1; cd '${P}-wt/a' && echo more >> work.txt && git -c user.name=t -c user.email=t@t -c commit.gpgsign=false commit -qam more"; wait_on a 1000 ;;
    act-same) at="$(date +%s)"; echo same >> "${P}-wt/a/work.txt"
      GIT_COMMITTER_DATE="@${at}" "${GIT[@]}" -C "${P}-wt/a" commit -qam same; SWARM_WAIT_STARTED="${at}" wait_on a 1000 ;;
    act-session) on_wait "sleep 1; printf '{\"type\":\"assistant\",\"timestamp\":\"%s\",\"message\":{\"model\":\"m\",\"content\":[{\"type\":\"tool_use\",\"id\":\"t2\",\"name\":\"Bash\"}]}}\\n' \"\$(date -u +%Y-%m-%dT%H:%M:%SZ)\" >> '${W}/projects/p/sess-a.jsonl'"
      wait_on a 1000 ;;
    act-none) wait_on a 1000 ;;
  esac
  incident_fields "${P}/.swarm/events.tsv"
}
# login <agent> <role> — a fresh scene whose agent <agent>, of <role>, is idle on an expired login
# (tests/fixtures/login-expired.jsonl as its log), waited on once.
login() {
  scene a "$1" "$2" idle; cp "${REPO}/tests/fixtures/login-expired.jsonl" "${W}/projects/p/sess-a.jsonl"; wait_on "$1" 1000
}
# login_ends <command> <target> [<agent> <role>] — login's agent (builder a by default) waited on twice, then
# an ok <command> <target> line logged, then waited on again; its incidents.
login_ends() { login "${3:-a}" "${4:-code}"; wait_on "${3:-a}" 1000; event "$1" "$2"; wait_on "${3:-a}" 1000; incidents; }

check "wait_agent's timeout on a blocked agent writes one wait-timeout line" "$(timeout_scene blocked)" $'incident\ta\twait-timeout: unknown'
check "wait_agent's timeout on a busy agent writes none" "$(timeout_scene busy)" ""
check "herdr's wait timing out on an agent herdr says is working writes none" "$(timeout_scene herdr:working)" ""
check "herdr's wait timing out on an agent herdr says is blocked writes its state" "$(timeout_scene herdr:blocked)" \
  $'incident\ta\twait-timeout: herdr:blocked'
check "a conductor's hour slice running out (SWARM_WAIT_SLICE) writes none" "$(timeout_scene slice)" ""
check "herdr's wait failing before the timeout writes none" "$(timeout_scene herdr-fails)" ""
check "a timeout with no commit or session write in the wait and a test run going logs activity=test" "$(act act-test)" \
  "wait-timeout activity=test role=code slug=a"
check "a timeout with no commit or session write in the wait and nothing running logs activity=none" "$(act act-none)" \
  "wait-timeout activity=none role=code slug=a"
check "a timeout after a commit made during the wait logs no activity=" "$(act act-commit)" "wait-timeout role=code slug=a"
check "a timeout after a commit in the second the wait began logs no activity=" "$(act act-same)" \
  "wait-timeout role=code slug=a"
check "a timeout after an own-work line in the session log during the wait, with no commit, logs no activity=" \
  "$(act act-session)" "wait-timeout role=code slug=a"

login2="$(printf '%s\n' $'incident\ta\tlogin: Login expired' $'incident\ta\tlogin: Login expired')"
check "an expired login waited on twice writes one login line, and a resume then another" "$(login_ends tell:resume a)" "${login2}"
check "each login line carries the builder's slug and role" "$(incident_fields "${P}/.swarm/events.tsv")" \
  "$(printf '%s\n' 'login role=code slug=a' 'login role=code slug=a')"
long="story-with-a-name-longer-than-32-chars"; cut="story-with-a-name-longer-than-32"
check "a resume for a slug over 32 characters ends its agent's login episode" \
  "$(login_ends tell:resume Story-With-A-Name-Longer-Than-32-Chars "${cut}" code)" \
  "$(printf '%s\n' $'incident\tstory-with-a-name-longer-than-32\tlogin: Login expired' $'incident\tstory-with-a-name-longer-than-32\tlogin: Login expired')"
check "a note or a failed tell does not end a login episode" \
  "$(login a code; event tell:note a; event tell:resume a "tell: a is busy"; wait_on a 1000; incidents)" $'incident\ta\tlogin: Login expired'
check "the agent's start line ends a login episode" "$(login_ends story a)" "${login2}"
check "an ok findings tell ends a login episode" "$(login_ends tell:findings a)" "${login2}"
check "an ok nudge tell ends a login episode" "$(login_ends tell:nudge a)" "${login2}"
check "an ok bare tell (logged before tell had kinds) ends a login episode" "$(login_ends tell a)" "${login2}"
check "an agent start of the name ends a login episode" "$(login_ends agent a)" "${login2}"
c="conduct-an-epic-whose-name-runs-past-32-chars"
check "a conduct start whose conductor name cuts to the agent's ends a login episode" \
  "$(login_ends conduct "${c#conduct-}" "${c:0:32}" conduct)" \
  "$(printf 'incident\t%s\tlogin: Login expired\n' "${c:0:32}" "${c:0:32}")"
r="review-a-story-whose-name-runs-past-32-chars"
check "a review-agent start whose name cuts to the agent's ends a login episode" \
  "$(login_ends review-agent "${r#review-}" "${r:0:32}" review)" \
  "$(printf 'incident\t%s\tlogin: Login expired\n' "${r:0:32}" "${r:0:32}")"
check "a stalled incident between two waits does not end a login episode" \
  "$(login a code; event incident a "stalled: working 40 min; longest-running: pid 1, 40 min: sleep 9"; wait_on a 1000; incidents)" \
  "$(printf '%s\n' $'incident\ta\tlogin: Login expired' $'incident\ta\tstalled: working 40 min; longest-running: pid 1, 40 min: sleep 9')"
check "a sign-blocked then a sign-clear incident between two waits do not end a login episode" \
  "$(login a code; event incident a "sign-blocked: a (unsigned work since 2026-10-29T10:00:00Z)"; event incident a "sign-clear: a"; wait_on a 1000; incidents)" \
  "$(printf '%s\n' $'incident\ta\tlogin: Login expired' $'incident\ta\tsign-blocked: a (unsigned work since 2026-10-29T10:00:00Z)' $'incident\ta\tsign-clear: a')"
# A wait --stall on a builder whose name is cut at 32 characters, quiet since 40 minutes before the wait
# began (SWARM_WAIT_STARTED) and its worktree's commit older still: stalled.
scene "${long}" "${cut}" code -
SWARM_WAIT_STARTED=$(($(date +%s) - 2400)) SWARM_STALL_POLL_MS=200 wait_on --stall "${cut}" 3000
check "a stalled incident on a builder's name cut at 32 characters carries its story's whole slug, from the board" \
  "$(incident_fields "${P}/.swarm/events.tsv" role slug)" "stalled role=code slug=story-with-a-name-longer-than-32-chars"

# --- stall_reads and the ladder, driven from outside: swarm.sh step-up and wait --stall on stall_scene's
# builder a (tests/diff_fixtures_stall_scene.sh), 46 minutes quiet, its build on sonnet, with
# escalate_ladder = sonnet,opus, so the step-up runs for real over stubs and logs its escalate line.
# shellcheck source=tests/diff_fixtures_stall_scene.sh
source "${REPO}/tests/diff_fixtures_stall_scene.sh"
# shellcheck source=tests/diff_fixtures_sign.sh
source "${REPO}/tests/diff_fixtures_sign.sh"
SU="$(cd "${ROOT}" && pwd -P)/su" SU_PS="${ROOT}/su-ps"
# herdr for su_scene: a w:7 until its pane or tab closes, then each started agent in w:8; process-info
# prints pi when it exists; agent wait returns done at once.
printf '#!/bin/sh\nH="%s"\n' "${SU}" > "${ROOT}/su-herdr"
cat >> "${ROOT}/su-herdr" <<'STUB'
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"w:8"}}}' ;;
  "pane split") echo '{"result":{"pane":{"pane_id":"w:8"}}}' ;;
  "tab list") echo '{"result":{"tabs":[]}}' ;;
  "tab close") : > "$H/agents" ;;
  "pane close") grep -v " $3\$" "$H/agents" > "$H/agents.x"; mv "$H/agents.x" "$H/agents" ;;
  "agent start") echo "$3 w:8" >> "$H/agents" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list") awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
      { printf "%s{\"name\":\"%s\",\"agent_status\":\"working\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
      END { print "]}}" }' "$H/agents" ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w:7"}]}}' ;;
  "pane process-info") [ -e "$H/pi" ] && cat "$H/pi" ;;
  "agent read") echo 'Running.' ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"done"}}}' ;;
esac
exit 0
STUB
# ps for the ladder: pane w:7's shell (100) runs claude, whose Bash tool shell has run sleep for 45 minutes.
mkdir -p "${SU_PS}"
cat > "${SU_PS}/ps" <<'EOF'
#!/bin/sh
case "$*" in
  *comm=*) printf '%s\n' '100 zsh' '200 claude' '300 zsh' '400 sleep' ;;
  *) printf '%s\n' '100 1 50:00 -zsh' '200 100 50:00 claude' '300 200 45:00 /bin/zsh -c source /h/shell-snapshots/s.sh && eval sleep' \
       '400 300 45:00 sleep 9999' ;;
esac
EOF
chmod +x "${SU_PS}/ps"
# su_scene — a fresh stall_scene builder a under SU, on sonnet with escalate_ladder = sonnet,opus: a bare
# origin whose main is the project's commit, its worktree trusted, su-herdr as herdr, a gh listing no PR,
# a claude that knows its version, and the signer stubs (sg_stubs) under SG, set to nothing.
su_scene() {
  local g
  rm -rf "${SU}"
  stall_scene "${SU}" a 46
  g=("${GIT[@]}" -C "${SCENE_PROJ}")
  printf '2026-10-22\tcode\ta\tclaude\tsonnet\thigh\tsess-a\n' > "${SCENE_PROJ}/.swarm/agents.tsv"
  mkdir -p "${SCENE_PROJ}/.claude/swarm" "${SU}/cc"; echo "escalate_ladder = sonnet,opus" > "${SCENE_PROJ}/.claude/swarm/config"
  "${GIT[@]}" init -q --bare "${SU}/origin.git"
  "${g[@]}" add -A; "${g[@]}" commit -qm init; "${g[@]}" remote add origin "${SU}/origin.git"; "${g[@]}" push -q origin HEAD:main
  printf '{"projects": {"%s": {"hasTrustDialogAccepted": true}}}' "${SCENE_WT}" > "${SU}/cc/.claude.json"
  cp "${ROOT}/su-herdr" "${SCENE_BIN}/herdr"; echo "a w:7" > "${SU}/agents"
  # shellcheck disable=SC2016 # the stubs expand them when they run
  printf '#!/bin/sh\ncase "$1 $2" in "pr list") echo "[]" ;; *) exit 1 ;; esac\n' > "${SCENE_BIN}/gh"
  # shellcheck disable=SC2016
  printf '#!/bin/sh\ncase "$*" in "--version") echo "2.1.300 (Claude Code)" ;; "agents --json") cat "${CLAUDE_STUB_AGENTS}" ;; *) exit 1 ;; esac\n' > "${SCENE_BIN}/claude"
  chmod +x "${SCENE_BIN}/gh"
  SG="${SU}/sign"; sg_stubs
}
# su_pi — herdr's process info for w:7: its shell is pid 100.
su_pi() { echo '{"result":{"process_info":{"pane_id":"w:7","shell_pid":100}}}' > "${SU}/pi"; }
# su_run <ps dir|-> <args...> — swarm.sh <args> in su_scene's project, with <ps dir>'s ps first on PATH.
su_run() {
  local pre=""
  [[ "$1" == - ]] || pre="$1:"
  shift
  (cd "${SCENE_PROJ}" && env -u HERDR_SOCKET_PATH "${SCENE_ENV[@]}" CLAUDE_CONFIG_DIR="${SU}/cc" \
    PATH="${pre}${SG}/bin:${SCENE_BIN}:${PATH}" bash "${REPO}/bin/swarm.sh" "$@")
}
# reads <on> — swarm.sh step-up a stalled, run by hand, on su_scene's builder with <on> going (bg: a
# background task launched an hour ago, still live; test: make test under its pane's shell; sign: its
# uncommitted work.txt, which its signer cannot sign, as gpgsign is on and the subkey's passphrase is not
# cached; none: nothing), then the bg, test and sign its escalate line carries, as stall_reads read them.
reads() {
  local ps=- ago
  su_scene
  case "$1" in
    bg) ago=$(($(date +%s) - 3600))
      printf '{"type":"user","timestamp":"%s","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t2","content":"Command running in background with ID: b2"}]},"toolUseResult":{"backgroundTaskId":"b2"}}\n' \
        "$(TZ=UTC date -r "${ago}" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || TZ=UTC date -d "@${ago}" +%Y-%m-%dT%H:%M:%SZ)" >> "${SCENE_LOG}" ;;
    test) su_pi; ps="${PS_BIN}" ;;
    sign) git -C "${SCENE_WT}" config commit.gpgsign true; git -C "${SCENE_WT}" config user.name Builder
      git -C "${SCENE_WT}" config user.email builder@example.test; sg_gpg stub - P ;;
  esac
  su_run "${ps}" step-up a stalled >/dev/null 2>&1 || true
  { awk -F'\t' '$2 == "escalate" { print $5 }' "${SCENE_PROJ}/.swarm/events.tsv" | grep -oE '(bg|test|sign)=[01]' | paste -sd' ' -; } || true
}
check "stall_reads with a background task running reads bg=1 only" "$(reads bg)" "bg=1 test=0 sign=0"
check "stall_reads with a test suite running reads test=1 only" "$(reads test)" "bg=0 test=1 sign=0"
check "stall_reads with work its signer cannot sign reads sign=1 only" "$(reads sign)" "bg=0 test=0 sign=1"
check "stall_reads with nothing running reads all 0" "$(reads none)" "bg=0 test=0 sign=0"

check "a stuck builder, waited on twice (nudged) and closed, writes one idle-no-pr line, the close's" "$(sites stuck)" \
  $'incident\ta\tidle-no-pr: closed (met) with no open or merged PR on story/a'
check "the close's idle-no-pr line carries the story's slug and the builder's role" "$(site_fields stuck)" "idle-no-pr role=code slug=a"
# fields_for <name> [slug] — agent_fields over a fixture agents.tsv and a board holding stories b9 and 7-fix, with
# build.sh's conductor_name loaded; fields_for --backlog prints the backlog conductor's name instead. Its
# path_hash runs the binary's _path-hash, so it gets binary_run's frame.
fields_for() (
  PROJECT_DIR="${ROOT}/p-fields"; SWARM_HOME="${REPO}"; BOARD="${PROJECT_DIR}/board"; CFG_goal=off
  # shellcheck source=bin/lib/agents.sh
  source "${REPO}/bin/lib/agents.sh"
  # shellcheck source=bin/lib/build.sh
  source "${REPO}/bin/lib/build.sh"
  lib_frame
  if [[ "$1" == --backlog ]]; then conductor_name backlog; else agent_fields "$@"; fi
)
mkdir -p "${ROOT}/p-fields/.swarm" "${ROOT}/p-fields/board/stories"; : > "${ROOT}/p-fields/board/stories/b9.md"; : > "${ROOT}/p-fields/board/stories/7-fix.md"
cut32="a-story-slug-that-is-cut-at-32ch"  # 32 characters: agent_name's cut of a longer slug
backlog="$(fields_for --backlog)"
for l in "review review-s1" "conduct conduct-e1" "code b2" "code s7-fix" "code s123-fix" "code ${cut32}" "critic critic-e1" "conduct ${backlog}" "code mark-done" \
    "code review-event-fields" "conduct conduct-backlog-cleanup" "code add-retry-to-the-github-pager" "docs add-retry-to-the-github-pag"; do
  printf '2026-10-30\t%s\t%s\tclaude\topus\thigh\t-\n' "${l% *}" "${l#* }" >> "${ROOT}/p-fields/.swarm/agents.tsv"
done
check "a review agent gives its story's slug and role review" "$(fields_for review-s1)" "slug=s1 role=review"
check "a conductor gives its epic's slug and role conduct" "$(fields_for conduct-e1)" "slug=e1 role=conduct"
check "a retired -done2 name reads as the name before it" "$(fields_for b2-done2)" "slug=b2 role=code"
check "a retired name of 32 characters, its stem a cut that another agent's whole name equals, gives neither field" \
  "$(fields_for add-retry-to-the-github-pag-done)" ""
check "a builder whose slug ends in -done is not taken for a retired name" "$(fields_for mark-done)" "slug=mark-done role=code"
check "a name with no agents.tsv line gives no role=" "$(fields_for review-s7)" "slug=s7"
check "a bare name with no line gives its slug only when a story on the board holds it" "$(fields_for b9)|$(fields_for b8)" "slug=b9|"
check "a slug that starts with a digit finds its role under agent_name's s<slug>" "$(fields_for 123-fix 123-fix)" "slug=123-fix role=code"
check "an s<digit> builder name gives the board's story without the s, or no slug when the board does not say" \
  "$(fields_for s7-fix)|$(fields_for s123-fix)" "slug=7-fix role=code|role=code"
check "a 32-character name, which may be cut, gives no slug=" "$(fields_for "${cut32}")" "role=code"
check "an agent of no building role (a critic) gives no slug=" "$(fields_for critic-e1)" "role=critic"
check "the backlog's conductor gives no slug=, under 32 characters as its name is here" "${#backlog} $(fields_for "${backlog}")" "${#backlog} role=conduct"
check "a conductor of an epic whose slug starts backlog- gives that slug" "$(fields_for conduct-backlog-cleanup)" "slug=backlog-cleanup role=conduct"
check "a builder whose slug starts review- keeps it whole" "$(fields_for review-event-fields)" "slug=review-event-fields role=code"
check "a slug the call site has wins, and target - is no agent" "$(fields_for critic-e1 x)|$(fields_for - e)" "slug=x role=critic|slug=e"

# ladder <busy|free> — swarm.sh wait --stall a 1000 on su_scene's builder, its Bash tool call running
# sleep (SU_PS), so the wait finds it stalled and steps it up for real; with busy, this shell's live pid
# holds .swarm/locks/step-up-a, as another step-up would. Its stdout, then its exit.
ladder() {
  local rc=0
  su_scene; su_pi
  [[ "$1" != busy ]] || { mkdir -p "${SCENE_PROJ}/.swarm/locks/step-up-a"; echo "$$" > "${SCENE_PROJ}/.swarm/locks/step-up-a/pid"; }
  su_run "${SU_PS}" wait --stall a 1000 2>/dev/null || rc=$?
  echo "exit ${rc}"
}
check "another step-up still running prints the longest-running line as read" "$(ladder busy)" \
  "$(printf '%s\n' 'stepping up: a: another step-up or a restart of it is running; wait on its builder again' 'longest-running: pid 400, 45 min: sleep' 'exit 0')"
check "a stall stepped up prints the longest-running line after stepped up" "$(ladder free)" \
  "$(printf '%s\n' 'closed pane a' 'a w:8 claude:opus:high' "stepped up: a from sonnet to opus (code), in ${SU}/proj-wt/a" 'longest-running: pid 400, 45 min: sleep; read before the step-up closed its pane, so the PID may be gone: check it with ps first' 'exit 0')"
for cause in stalled paused cleared-on-error impossible; do
  check "a close with cause ${cause} and no PR writes none" "$(sites "${cause}")" ""
done
check "a close that ends a build with an open PR writes none" "$(sites open-pr)" ""

# flow's incidents section over two days (noon UTC, flow run with TZ=UTC so the local day is UTC's),
# with an ok line and a malformed one that count nothing, and a day outside --since.
P="${ROOT}/repo"; mkdir -p "${P}/.swarm"; git -C "${P}" init -q
ev() { printf '%s\tincident\ts\tw:1\t%s\n' "$1T12:00:00Z" "$2" >> "${P}/.swarm/events.tsv"; }
ev 2026-10-01 "wait-timeout: busy"
ev 2026-10-02 "wait-timeout: busy"
ev 2026-10-02 "wait-timeout: unknown"
ev 2026-10-02 "login: Login expired"
ev 2026-10-03 "login: Login expired"
ev 2026-10-02 "idle-no-pr: you are idle and story/s has no PR"
ev 2026-10-03 "idle-no-pr: closed (met) with no PR on story/s"
ev 2026-10-03 "pull-failed: docs/stories/s.md"
ev 2026-10-03 "merge-blocked: gh pr merge"
ev 2026-10-02 "codex-limit: usage limit"
ev 2026-10-03 "codex-limit: usage limit"
ev 2026-10-03 "codex-limit: usage limit"
printf '%s\n' $'2026-10-03T12:00:00Z\tmerge\ts\tw:1\tok' $'bad\tincident\ts\tw:1\tlogin: x' >> "${P}/.swarm/events.tsv"
mkdir -p "${ROOT}/bin"; printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/gh"; chmod +x "${ROOT}/bin/gh"
out="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT TZ=UTC PATH="${ROOT}/bin:${PATH}" bash "${REPO}/bin/swarm.sh" flow --since 2026-10-02)"
check "flow counts every kind's incidents per day" "$(sed -n '/^## incidents$/,/^$/p' <<< "${out}" | sed '/^$/d')" "$(printf '%s\n' \
  "## incidents" $'day\tkind\tincidents' \
  $'2026-10-02\tcodex-limit\t1' $'2026-10-02\tidle-no-pr\t1' $'2026-10-02\tlogin\t1' $'2026-10-02\twait-timeout\t2' \
  $'2026-10-03\tcodex-limit\t2' $'2026-10-03\tidle-no-pr\t1' $'2026-10-03\tlogin\t1' $'2026-10-03\tmerge-blocked\t1' \
  $'2026-10-03\tpull-failed\t1')"

# The same fixture, then intervene lines that `swarm.sh intervene` writes (today) with two causes, an
# incident of another kind with cause=false-stall, and three stalled incidents: one input at 1, all 0,
# and none of the fields. part <n> prints the incidents section's n-th blank-line-separated part.
sw() { (cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT TZ=UTC PATH="${ROOT}/bin:${PATH}" bash "${REPO}/bin/swarm.sh" "$@"); }
sw intervene lead-hand false-stall "a builder was stepped up while its tests ran" >/dev/null
sw intervene user-caught false-stall "the user saw the stalled builder was working" >/dev/null
sw intervene user-caught review-rounds "the user stopped a fifth review round" >/dev/null
ev 2026-10-02 "wait-timeout: busy ~~ cause=false-stall"
ev 2026-10-02 "stalled: working 40 min with no commit ~~ bg=1 test=0 sign=0"
ev 2026-10-03 "stalled: working 40 min with no commit ~~ bg=0 test=0 sign=0"
ev 2026-10-03 "stalled: working 40 min with no commit"
out="$(sw flow --since 2026-10-02)"
part() { sed -n '/^## incidents$/,/^## /p' <<< "${out}" | sed '1d;/^## /d' | awk -v RS= -v n="$1" 'NR == n'; }
check "flow counts incidents per kind and cause, - for a line with no cause" "$(part 3)" "$(printf '%s\n' \
  $'kind\tcause\tincidents' $'codex-limit\t-\t3' $'idle-no-pr\t-\t2' $'lead-hand\tfalse-stall\t1' $'login\t-\t2' \
  $'merge-blocked\t-\t1' $'pull-failed\t-\t1' $'stalled\t-\t3' $'user-caught\tfalse-stall\t1' \
  $'user-caught\treview-rounds\t1' $'wait-timeout\t-\t2' $'wait-timeout\tfalse-stall\t1')"
check "flow lists each stalled incident with its inputs as written, - for one not measured" "$(part 4)" "$(printf '%s\n' \
  $'time\tagent\tbg\ttest\tsign\tevent' $'2026-10-02T12:00:00Z\ts\t1\t0\t0\tincident' $'2026-10-03T12:00:00Z\ts\t0\t0\t0\tincident' \
  $'2026-10-03T12:00:00Z\ts\t-\t-\t-\tincident')"
check "false stalls count stalled incidents with an input at 1 and lead-hand or user-caught lines with cause=false-stall" \
  "$(part 5)" "false stalls: 3 (1 stalled incidents or step-ups with an input at 1, 2 lead-hand or user-caught with cause=false-stall)"

# A builder of epic e1 whose review agent's name is cut at 32 characters, and that review agent retired
# to its cut -done name, stops once; escalate lines that are no stalled step-up (another trigger, a
# retry, a failed step-up) count nowhere, and the stalled step-up counts as a stall.
R="${ROOT}/rows"; long="a-story-slug-of-thirty-chars-x"; review="$(agent_name "review-${long}")"
mkdir -p "${R}/.swarm" "${R}/docs/stories"; git -C "${R}" init -q
printf -- '---\nepic: e1\n---\n' > "${R}/docs/stories/${long}.md"
printf '2026-10-02\tcode\t%s\tclaude\topus\thigh\t-\n' "${long}" > "${R}/.swarm/agents.tsv"
printf '%s\n' "2026-10-02T12:00:00Z"$'\t'"story"$'\t'"${long}"$'\tw:1\tok' \
  "2026-10-02T12:01:00Z"$'\t'"incident"$'\t'"${review:0:27}-done"$'\tw:1\tapi-error: API Error: 500' \
  $'2026-10-02T12:02:00Z\tescalate\ts\tw:1\tok (findings-3: sonnet -> opus)' \
  $'2026-10-02T12:03:00Z\tescalate\ts\tw:1\tok (attempt 2)' \
  $'2026-10-02T12:04:00Z\tescalate\ts\tw:1\tfailed (stalled: sonnet -> opus)' \
  $'2026-10-02T12:05:00Z\tescalate\ts\tw:1\tok (stalled: sonnet -> opus) ~~ bg=0 test=1 sign=0' > "${R}/.swarm/events.tsv"
out="$(cd "${R}" && env -u HERDR_ENV -u SWARM_PROJECT TZ=UTC PATH="${ROOT}/bin:${PATH}" \
  SWARM_FLOW_SECTIONS=incidents bash "${REPO}/bin/swarm.sh" flow --since 2026-10-02 --until 2026-10-02 2>&1)" || true
check "a retired review agent's cut -done name stops under its story's epic, and only stalled step-ups count" \
  "$(sed '1d' <<< "${out}" | awk -v RS= '{ print }' | sed -n '1,/^false stalls/p')" "$(printf '%s\n' \
  $'day\tkind\tincidents' $'2026-10-02\tapi-error\t1' $'epic\tkind\tstops' $'e1\tapi-error\t1' \
  $'kind\tcause\tincidents' $'api-error\t-\t1' $'time\tagent\tbg\ttest\tsign\tevent' \
  $'2026-10-02T12:05:00Z\ts\t0\t1\t0\tescalate' \
  'false stalls: 1 (1 stalled incidents or step-ups with an input at 1, 0 lead-hand or user-caught with cause=false-stall)')"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
