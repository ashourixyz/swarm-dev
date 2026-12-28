# shellcheck shell=bash
# diff_fixtures_status.sh — tests/diff_run.sh's fixtures for the sections of `swarm.sh status` around its
# Agents rows (status_report, bin/lib/merge.sh): the No agent section and its not-checked lines, the Agents
# section's fallbacks when herdr gives no list, the Upgrade block, Waiting on you (its question: rows, its
# blocked stories counted or listed, and nothing), Next with its idle: lines, and the report's deadline,
# which skips a section due past it. The Agents rows themselves are diff_fixtures_status_agents.sh's, and
# fx_lead_noagent_status (diff_fixtures_lead_noagent.sh) has a no-agent: row beside a step-up failed: row.
# Each fixture is a project built by tests/diff_fixtures_lead_prs.sh's lp_project (origin o/r, its gh and ps
# stubs), with this file's herdr stub, and runs status through sf_status_script's status.sh. diff_run.sh
# sources every tests/diff_fixtures_*.sh before any fixture runs, so the lp_ and na_ helpers are there. Its
# header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# SF_SLEEP: how long a slow herdr read sleeps, far past any deadline here, so both trees cut it alike.
SF_SLEEP=120
# SF_CUT: the deadline of a fixture whose slow read comes after other reads, long enough that those
# finish first on a loaded host. A fixture whose slow read is status's first keeps 1 s.
SF_CUT=15
# SF_WORK, SF_WORK_EPOCH: the time of the own work in an agent's session log, and that time as an epoch.
SF_WORK=2026-12-01T10:00:00Z
SF_WORK_EPOCH=1796119200

# sf_project [config line]... — lp_project's project, with sf_herdr_stub's herdr and the command: `swarm.sh
# status` from the lead's pane, through status.sh. herdr lists conduct-e working in w:c, its tab record e's.
sf_project() {
  lp_project "$@"
  sf_herdr_stub; sf_status_script
  FX_ENV+=(SWARM_REPORT_SECONDS=240)
  FX_CMD=(bash "${ROOT}/status.sh" "$(nr_backlog_name)" "${TREE}/bin/swarm.sh" status)
  FX_CALLS=("herdr agent list" "herdr pane list")
}

# sf_herdr_stub — the herdr stub, answering from ${FXD}: agent list from agents (conduct-e working in w:c when
# it is missing), pane list from panes (an empty result when it is missing), agent read <pane> from
# read.<pane>, and an empty result for anything else. A read whose first two words, joined by a dot, name a
# file <kind>.fail (agent.list.fail) fails, and one naming <kind>.sleep sleeps SF_SLEEP s in its place
# (exec: the sleep is the read, so the deadline's cut ends it).
sf_herdr_stub() {
  printf '#!/bin/sh\nFX=%s; SLEEP=%s\n' "${FXD}" "${SF_SLEEP}" > "${ROOT}/herdr-stub"
  cat >> "${ROOT}/herdr-stub" <<'STUB'
k="$1.$2"
[ ! -e "${FX}/${k}.fail" ] || { echo "herdr: no server" >&2; exit 1; }
[ ! -e "${FX}/${k}.sleep" ] || exec sleep "${SLEEP}"
case "$1 $2" in
  "agent list") cat "${FX}/agents" 2>/dev/null || echo '{"result":{"agents":[{"name":"conduct-e","agent_status":"working","pane_id":"w:c"}]}}' ;;
  "pane list") cat "${FX}/panes" 2>/dev/null || echo '{"result":{}}' ;;
  "agent read") cat "${FX}/read.$3" 2>/dev/null || echo '{"result":{}}' ;;
  *) echo '{"result":{}}' ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
}

# sf_status_script — write ${ROOT}/status.sh <backlog name> <swarm.sh> <args>...: run swarm.sh with <args> in
# the cwd and exit as it did, with its stdout and stderr, and each file it left under .swarm/, through the
# same mask: the backlog conductor's name, which holds a hash of the project's path and so differs between
# two runs, becomes <backlog>. Then each epoch second in the second column of .swarm/panes/<agent>
# (pane_check's record of when the pane last changed) becomes <epoch>, as a run on each tree writes its own.
sf_status_script() {
  cat > "${ROOT}/status.sh" <<'STATUS'
#!/usr/bin/env bash
b="$1"; shift
mask() { B="${b}" perl -pe 's/\Q$ENV{B}\E/<backlog>/g'; }
out="$(mktemp)"; err="$(mktemp)"; rc=0
bash "$@" > "${out}" 2> "${err}" || rc=$?
[[ ! -d .swarm ]] || find .swarm -type f -exec env B="${b}" perl -pi -e 's/\Q$ENV{B}\E/<backlog>/g' {} +
for p in .swarm/panes/*; do [[ ! -f "${p}" ]] || perl -pi -e 's/^([^\t]*\t)\d{10}(\t|$)/$1<epoch>$2/' "${p}"; done
mask < "${out}"; mask < "${err}" >&2
rm -f "${out}" "${err}"
exit "${rc}"
STATUS
}

# sf_slow <kind> <deadline> — herdr's <kind> read (agent.list, pane.list, agent.read) sleeps far past a
# deadline of <deadline> s.
sf_slow() { touch "${FXD}/$1.sleep"; FX_ENV+=("SWARM_REPORT_SECONDS=$2"); }

# --- No agent and the Agents fallbacks.

# Outside herdr: both not-checked lines, the No agent one and the Agents one, and no herdr call. The board is
# empty, so Waiting on you says nothing.
fx_status_outside() {
  sf_project
  FX_ENV=("CLAUDE_PROJECTS_DIR=${ROOT}/claude-config/projects" "PATH=${ROOT}/bin:${PATH}" SWARM_REPORT_SECONDS=240)
  FX_CALLS=()
}
# Inside herdr, its agent list fails: the No agent and Agents lines say herdr gave no agent list.
fx_status_no_agent_list() { sf_project; touch "${FXD}/agent.list.fail"; FX_CALLS=("herdr agent list"); }
# herdr gives an agent list and no pane list: No agent is read from the list, and Agents says it has no
# pane list.
fx_status_no_pane_list() {
  sf_project
  na_closed sf-np
  touch "${FXD}/pane.list.fail"
}
# A no-agent: row and a step-up failed: row, as status rewrites them (the step-up one labelled), with --all.
fx_status_no_agent_all() {
  sf_project
  na_closed sf-na
  na_closed sf-ns; na_marker sf-ns "${NA_GONE}"
  FX_CMD+=(--all)
}
# An upgrade of every agent runs here (upgrade_holder, through na_ps_pids' ps): under the Agents rows, the
# Upgrade block names its scope, pid and log; the story it restarts gets no no-agent: row, and a failed
# step-up still gets its row.
fx_status_upgrade() {
  sf_project
  na_ps_pids
  na_closed sf-up
  na_closed sf-us; na_marker sf-us "${NA_GONE}"
  echo "4200 bash /x/bin/swarm.sh upgrade" > "${FXD}/ps"
  echo "4200 - /x/upgrade.log" > "${P}/.swarm/upgrade.pid"
}

# --- The Agents section's reads of each agent: its pane check and Claude Code's list.

# sf_stopped — agent sf-s idle in this project's pane w:s1, its turn ended on an API error.
sf_stopped() {
  sf_project
  echo "w:s1 sf-s" > "${P}/.swarm/state/sf-s"
  lp_agents sf-s idle w:s1
  printf '{"result":{"panes":[{"pane_id":"w:c"},{"pane_id":"w:s1"}]}}\n' > "${FXD}/panes"
  printf '%s\n' '> go on' '⏺ API Error: 500 internal server error' > "${FXD}/read.w:s1"
  FX_CALLS+=("herdr agent read w:s1")
}
# The pane check keeps sf-s's pane file with the stop's id and logs it in events.tsv as an incident.
fx_status_stopped() { sf_stopped; }
# The first pane check's read sleeps past the deadline: it is cut, the later reads are skipped, each
# named on the last line, and no pane file is kept nor a stop logged.
fx_status_pane_cut() { sf_stopped; sf_slow agent.read "${SF_CUT}"; FX_CALLS=("herdr agent list" "herdr pane list" "herdr agent read"); }
# Claude Code's list sleeps past the deadline: it is cut and named, and every pane check after it.
fx_status_claude_cut() {
  sf_stopped
  printf '#!/bin/sh\nexec sleep %s\n' "${SF_SLEEP}" > "${ROOT}/bin/claude"; chmod +x "${ROOT}/bin/claude"
  FX_ENV+=("SWARM_REPORT_SECONDS=${SF_CUT}"); FX_CALLS=("herdr agent list" "herdr pane list")
}
# Claude Code's list fails: the rows and the pane checks go on without it.
fx_status_claude_fails() {
  sf_stopped
  printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/claude"; chmod +x "${ROOT}/bin/claude"
}

# --- Waiting on you.

# sf_question <name> <pane> — agent <name>, a conductor, blocked in this project's <pane> since a prompt wait
# --lead found 11 minutes ago (question_minutes is 5): its agents.tsv line and session log, whose newest own
# work (SF_WORK) is the record's key, and its .swarm/lead/stuck record. The record's time is 11 minutes and 5
# seconds back, so its row says 11 min while the run starts within 55 s of the build.
sf_question() {
  local sid="sess-$1"
  mkdir -p "${ROOT}/claude-config/projects/proj"
  printf '%s %s\n' "$2" "$1" > "${P}/.swarm/state/$1"
  printf '2026-12-01\tconduct\t%s\tclaude\topus\thigh\t%s\n' "$1" "${sid}" >> "${P}/.swarm/agents.tsv"
  printf '{"type":"assistant","timestamp":"%s","message":{"model":"claude-opus-5-5","content":[]}}\n' "${SF_WORK}" \
    > "${ROOT}/claude-config/projects/proj/${sid}.jsonl"
  printf '%s\t%s\tblocked:%s\tprompt\t%s\t%s\n' "$1" "$2" "${SF_WORK_EPOCH}" "${LP_EPOCH}" "$(( $(date +%s) - 665 ))" \
    >> "${P}/.swarm/lead/stuck"
}
# An agent wait --lead found on a prompt question_minutes ago, herdr's list still showing it blocked and its
# session log showing no work since: its question: row heads Waiting on you, its exit the user's answer in
# its pane.
fx_status_question() {
  sf_project "question_minutes = 5"
  sf_question sf-q w:q1
  lp_agents sf-q blocked w:q1
  printf '{"result":{"panes":[{"pane_id":"w:c"},{"pane_id":"w:q1"}]}}\n' > "${FXD}/panes"
  FX_CALLS+=("herdr agent read w:q1")
}
# sf_blocked — stories sf-b1 and sf-b2, blocked on sf-a, which is in review with its PR, so Waiting on you
# also has its merge.
sf_blocked() {
  sf_project
  lp_review sf-a "${LP_URL}"
  lp_item sf-b1 "kind: code" "status: blocked" "depends_on: [sf-a]"
  lp_item sf-b2 "kind: code" "status: blocked" "depends_on: [sf-a]"
}
# Without --all the two blocked stories are only counted.
fx_status_blocked() { sf_blocked; }
# With --all each is listed.
fx_status_blocked_all() { sf_blocked; FX_CMD+=(--all); }

# --- Next and its idle: lines.

# Active epics e and f have no stories and no plan running, and no conductor works: next's step plans e, so
# f gets its idle: line and e, the step's own epic, none.
fx_status_idle() {
  sf_project
  printf '{"result":{"agents":[]}}\n' > "${FXD}/agents"
  rm -f "${P}/.swarm/state/e"
  lp_epic e active; lp_epic f active
}
# The user's merges: a plain story's PR, one held for a protected path, one that costs money, a story with two
# PRs and an epic's own PR, each an awaiting your merge row.
fx_status_merge_rows() {
  sf_project
  lp_review sf-m1 https://github.com/o/r/pull/1
  lp_review sf-m2 https://github.com/o/r/pull/2
  lp_review sf-m3 https://github.com/o/r/pull/3 "costs: money"
  lp_review sf-m4 https://github.com/o/r/pull/4 https://github.com/o/r/pull/5
  lp_epic f review "prs: https://github.com/o/r/pull/6"
  mkdir -p "${P}/.swarm/board-state/stories"
  echo "protected: https://github.com/o/r/pull/2 abc1234 1796119200 bin/swarm.sh" > "${P}/.swarm/board-state/stories/sf-m2"
}
# A ready backlog story with no build, an hour on the board, while the backlog conductor runs (its ok conduct
# --backlog line in events.tsv): its idle: line's exit is a note to that conductor, named as idle_warned's
# backlog argument gives it, which status.sh writes as <backlog>.
fx_status_backlog() {
  sf_project
  lp_item sf-bk "kind: code" "status: ready"
  lp_old 60 "${P}/docs/stories/sf-bk.md"
  na_ev conduct --backlog ok
}

# --- The report's deadline.

# The section budget: herdr's pane list sleeps past a SF_CUT s deadline, after the agent list came in time.
# The Agents section started before the deadline and runs to its end, saying herdr gave no pane list; Stacked,
# Waiting on you and Next, due past it, are skipped, and the last line names the cut read, then them.
fx_status_budget() { sf_project; sf_slow pane.list "${SF_CUT}"; }
# The time limit: herdr's agent list, status's first read, sleeps past a 1 s deadline, so the deadline has
# passed before Stacked, Waiting on you and Next: each says skipped (over 1 s), and the last line names them.
fx_status_time_limit() { sf_project; sf_slow agent.list 1; FX_CALLS=("herdr agent list"); }
