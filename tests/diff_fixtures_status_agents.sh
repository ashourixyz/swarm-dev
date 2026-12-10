# shellcheck shell=bash
# diff_fixtures_status_agents.sh — tests/diff_run.sh's fixtures for the Agents rows of `swarm.sh status`:
# status_report (bin/lib/merge.sh) hands this project's tab records, herdr's lists, the session list and
# the report's deadline to a reader that shows each agent's state and where its pane is, reading each
# pane once. A base whose reader is bin/lib/status_report.py and a head that runs the binary's
# _status-agents entry must print the same lines, exit the same way and make the same herdr calls. Each
# fixture runs status in a git project with a herdr stub that answers each list, and each agent read, from
# a file under ROOT, and a claude stub (tests/claude_stub.sh) that lists the sessions. fx_status_agents_body
# runs the reader alone. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The sessions agents.tsv records: sb's, whose log ends on an expired login; sc's, waiting; se's, busy on
# the usage-limit dialog; and sf's, idle under the line Claude Code shows while it waits out a limit.
SA_SID_B=00000000-0000-4000-8000-0000000000b1
SA_SID_C=00000000-0000-4000-8000-0000000000c1
SA_SID_E=00000000-0000-4000-8000-0000000000e1
SA_SID_F=00000000-0000-4000-8000-0000000000f1

# SA_SEEN: when pane_check first saw each pane (SWARM_WAIT_STARTED, epoch seconds), so the time it writes in
# the pane file is the same on every run.
SA_SEEN=1796600000

# sa_bin — build the tree's binary as binary_path finds or builds it, so a run times status and not the
# build. A tree that is a git checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with
# no .git takes make test's. It prints the binary's path.
# shellcheck disable=SC2016 # the inner bash expands $1
sa_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )
}

# sa_agent <pane> <name> <status> — one agent of herdr's list, in workspace w1 and tab w1:t<n>, where
# <n> is the pane id's last character.
sa_agent() { printf '{"pane_id":"%s","name":"%s","agent_status":"%s","workspace_id":"w1","tab_id":"w1:t%s"}' "$1" "$2" "$3" "${1: -1}"; }

# sa_project — the project and both stubs. The tab record ta names w1:p1 to w1:p4 and tb names w1:p5 to
# w1:p9; agents.tsv records claude sessions for sb, sc, se and sf, and codex for sg. herdr lists:
#   w1:p1 sa   no agent: EMPTY
#   w1:p2 sb   idle, its session idle and its log ending on an expired login: auth
#   w1:p3 sc   its session waiting on "approve the plan": WAITING
#   w1:p4 sd-done  idle with no session: retired, a quiet row
#   w1:p5 se   its session busy, its pane on the usage-limit dialog: usage-limit
#   w1:p6 sf   its session idle, its pane under the usage-limit waiting line: idle, a quiet row
#   w1:p7 sg   codex, herdr has it working
#   w1:p8 sh   idle with no session, in tab w1:t8, which herdr's tab list gives no label: tab tb (w1:t8)
# w1:p9 is in a record but in no herdr pane list, and w2:p1 is another project's. The workspace list
# labels w1, and the tab list labels every tab but w1:t8. The command is `swarm.sh status`, from the
# project's own pane, with a deadline of an hour so no read is cut on a slow host, and SA_SEEN.
sa_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state" "${P}/docs/stories" "${ROOT}/lists" "${ROOT}/screens" \
    "${ROOT}/bin" "${ROOT}/projects/p"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"
  printf '%s\n' "w1:p1 sa" "w1:p2 sb" "w1:p3 sc" "w1:p4 sd" > "${P}/.swarm/state/ta"
  printf '%s\n' "w1:p5 se" "w1:p6 sf" "w1:p7 sg" "w1:p8 sh" "w1:p9 si" > "${P}/.swarm/state/tb"
  printf '2026-11-01\tcode\t%s\t%s\topus\thigh\t%s\n' sb claude "${SA_SID_B}" sc claude "${SA_SID_C}" \
    se claude "${SA_SID_E}" sf claude "${SA_SID_F}" sg codex - > "${P}/.swarm/agents.tsv"
  { printf '{"type":"user","isSidechain":false,"message":{"role":"user","content":"From the conductor: a prompt."}}\n'
    printf '{"type":"assistant","isSidechain":false,"error":"authentication_failed","message":{"role":"assistant","content":[{"type":"text","text":"Login expired · Please run /login"}]}}\n'
  } > "${ROOT}/projects/p/${SA_SID_B}.jsonl"
  printf '[{"sessionId":"%s","status":"idle"},{"sessionId":"%s","status":"waiting","waitingFor":"approve the plan"},{"sessionId":"%s","status":"busy"},{"sessionId":"%s","status":"idle"}]\n' \
    "${SA_SID_B}" "${SA_SID_C}" "${SA_SID_E}" "${SA_SID_F}" > "${ROOT}/sessions.json"
  printf '{"result":{"agents":[%s]}}\n' "$(sa_agent w1:p2 sb idle),$(sa_agent w1:p3 sc idle),$(sa_agent w1:p4 sd-done idle),$(sa_agent w1:p5 se working),$(sa_agent w1:p6 sf idle),$(sa_agent w1:p7 sg working),$(sa_agent w1:p8 sh idle),$(sa_agent w2:p1 sx idle)" \
    > "${ROOT}/lists/agent"
  printf '{"result":{"panes":[%s]}}\n' '{"pane_id":"w1:p1","workspace_id":"w1","tab_id":"w1:t1"},{"pane_id":"w1:p2"},{"pane_id":"w1:p3"},{"pane_id":"w1:p4"},{"pane_id":"w1:p5"},{"pane_id":"w1:p6"},{"pane_id":"w1:p7"},{"pane_id":"w1:p8"},{"pane_id":"w2:p1"}' \
    > "${ROOT}/lists/pane"
  echo '{"result":{"workspaces":[{"workspace_id":"w1","label":"proj"}]}}' > "${ROOT}/lists/workspace"
  echo '{"result":{"tabs":[{"tab_id":"w1:t1","label":"ta-1"},{"tab_id":"w1:t2","label":"ta-2"},{"tab_id":"w1:t3","label":"ta-3"},{"tab_id":"w1:t4","label":"ta-4"},{"tab_id":"w1:t5","label":"tb-5"},{"tab_id":"w1:t6","label":"tb-6"},{"tab_id":"w1:t7","label":"tb-7"},{"tab_id":"w1:t8"}]}}' \
    > "${ROOT}/lists/tab"
  printf '%s\n' '⏺ Working on it.' '' "You've hit your usage limit · resets 3pm" '' '❯ 1. Stop and wait for limit to reset' \
    '  2. Wait here, then continue automatically' > "${ROOT}/screens/w1:p5"
  printf '%s\n' '⏺ Working on it.' 'Usage limit reached · Continuing shortly' > "${ROOT}/screens/w1:p6"
  { printf '#!/bin/sh\nL=%q\nS=%q\n' "${ROOT}/lists" "${ROOT}/screens"
    cat <<'STUB'
case "$1 $2" in
  "agent read") [ ! -f "${S}/$3" ] || cat "${S}/$3" ;;
  *) if [ "$2" = list ] && [ -f "${L}/$1" ]; then cat "${L}/$1"; else echo '{"result":{}}'; fi ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  cp "${BASH_SOURCE[0]%/*}/claude_stub.sh" "${ROOT}/bin/claude"
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/bin/claude"
  [[ ! -f "${TREE}/bin/ported/_status-agents" ]] || sa_bin > /dev/null 2>&1 || true
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" "CLAUDE_PROJECTS_DIR=${ROOT}/projects" "CLAUDE_STUB_AGENTS=${ROOT}/sessions.json"
    HERDR_ENV=1 HERDR_PANE_ID=w1:lead SWARM_REPORT_SECONDS=3600 "SWARM_WAIT_STARTED=${SA_SEEN}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" status)
  FX_CALLS=("herdr agent list" "herdr pane list" "herdr workspace list" "herdr tab list" "herdr agent read w1:p5")
}

# Every case above, the quiet rows only counted: five rows, the two quiet ones left out, and the hint.
fx_status_agents() { sa_project; }

# The same, every row shown, the name column as wide as sd-done.
fx_status_agents_all() { sa_project; FX_CMD+=(--all); }

# An agent list that is not JSON: status's No agent line says so, and the Agents section is the reader's
# one line that herdr gave no list.
fx_status_agents_not_json() { sa_project; echo 'herdr: not a list' > "${ROOT}/lists/agent"; FX_CALLS=("herdr agent list" "herdr pane list"); }

# The reader alone, on a herdr list with a waiting agent (sc) and an empty pane (w1:p1): `swarm.sh
# _status-agents` with the variables status_report sets, on a tree with its marker, so the run starts only
# swarm.sh's bash and the binary it hands the entry to. The binary is built first. On an older tree it runs
# nothing. Its stdout, stderr and exit status are dropped, as the base runs nothing to compare them with.
# tests/nopy_list.txt bars python3 from it.
fx_status_agents_body() {
  local agents panes
  sa_project
  printf '{"result":{"agents":[%s]}}\n' "$(sa_agent w1:p3 sc idle)" > "${ROOT}/lists/agent"
  agents="$(cat "${ROOT}/lists/agent")"; panes="$(cat "${ROOT}/lists/pane")"
  FX_CALLS=()
  if [[ -f "${TREE}/bin/ported/_status-agents" ]]; then
    sa_bin > /dev/null 2>&1 || true
    # A deadline long past: the waiting agent's pane read never starts, so the run calls no herdr, as the
    # base makes no call, and with no skip file it records nothing.
    # A tree with cmd/swarm/stdin_lists.go takes the five lists on stdin, a NUL between each two (no
    # workspace or tab list here); an older one takes the agent and pane lists as arguments.
    if [[ -f "${TREE}/cmd/swarm/stdin_lists.go" ]]; then
      printf '%s\0%s\0\0\0%s' "${agents}" "${panes}" "$(cat "${ROOT}/sessions.json")" > "${ROOT}/lists.in"
      FX_STDIN="${ROOT}/lists.in"
      FX_ENV=("SWARM_OWN=w1:p1 w1:p3" SWARM_REPORT_END=1)
      # shellcheck disable=SC2016 # the inner bash expands $@
      FX_CMD=(bash -c 'bash "$@" > /dev/null 2>&1; exit 0' _ "${TREE}/bin/swarm.sh" _status-agents "${P}/.swarm/state" \
        "" "${P}/.swarm/agents.tsv" "${ROOT}/projects")
    else
      FX_ENV=("SWARM_OWN=w1:p1 w1:p3" "SWARM_SESSIONS=$(cat "${ROOT}/sessions.json")" SWARM_REPORT_END=1)
      # shellcheck disable=SC2016 # the inner bash expands $@
      FX_CMD=(bash -c 'bash "$@" > /dev/null 2>&1; exit 0' _ "${TREE}/bin/swarm.sh" _status-agents "${P}/.swarm/state" \
        "${agents}" "${panes}" "" "${P}/.swarm/agents.tsv" "${ROOT}/projects")
    fi
  else
    FX_ENV=()
    FX_CMD=(true)
  fi
}
