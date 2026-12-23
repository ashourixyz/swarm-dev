# shellcheck shell=bash
# diff_fixtures_restart.sh — tests/diff_run.sh's fixtures for `swarm.sh restart <slug>`: restart_build
# (bin/lib/lifecycle.sh) starts a ready story's builder again once herdr no longer lists it. When the
# builder's recorded Claude session has a resume command and its log holds a user prompt (restart_took),
# it reopens that session; else it starts a fresh builder with a handover brief. A base whose
# restart_took runs its inline Python and a head that runs the binary's _restart-took entry must print
# the same lines, leave the same files and make the same herdr and gh calls. So must a base and a head
# that port restart itself: the manual mode, each refusal, a failed reopen, the late read, the /goal and
# the read bound have a fixture each, and the files compared hold the brief and the lead's manual mark.
# Each fixture runs restart s1 in a project with one story, s1, its worktree on story/s1 and its
# builder's agents.tsv line, with herdr, gh and claude stubs. A fixture with more than one run
# (fx_restart_refused) builds a project per case under ROOT/<case> and runs each in turn. The claude stub is written here, not copied from tests/claude_stub.sh,
# since diff_run_test.sh runs fixtures in trees that hold few other test files. A python3 on PATH
# before the real one answers a new session's uuid4 with a fixed id, which differs on each run, and
# runs the real python3 for every other call; SWARM_SESSION_PIN gives the binary's start that id. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The log lines the fixtures' session logs hold: the brief as a user prompt, and a sidechain's prompt.
RESTART_BRIEF='{"type":"user","message":{"role":"user","content":"Implement the story."}}'
RESTART_SIDECHAIN='{"type":"user","isSidechain":true,"message":{"role":"user","content":"Read the file."}}'
# RESTART_SUMMARY: a log line that is no prompt.
RESTART_SUMMARY='{"type":"summary","summary":"none"}'
# RESTART_GIT_DATE: the author and committer date of the project's two commits. diff_run.sh builds the
# two trees' projects side by side, and a commit made at the clock's time gets another hash when the two
# builds fall either side of a second: the fresh builder's brief names its base by that hash.
RESTART_GIT_DATE=2026-10-01T00:00:00Z
# RESTART_NEW: the session id a fresh builder's start gets (the python3 pin and SWARM_SESSION_PIN).
RESTART_NEW=00000000-0000-4000-8000-000000000001

# restart_project <log line>... — the project and its origin, their commits dated RESTART_GIT_DATE,
# story s1 started in its worktree, its builder's agents.tsv line naming session sess-s1, the resume
# command resume_file writes for it, and sess-s1's log holding <log line>s. The stubs: herdr lists ${ROOT}/agents ("<name> <pane>" lines, none
# at first) and adds one on agent start; gh lists one open PR on story/s1; claude gives its version and
# an empty agent list, as tests/claude_stub.sh does; python3 as the header says. A file under ROOT
# turns a stub's answer, absent by default (a count file is lowered by one on each call it covers):
#   list-fail, list-hang  herdr's agent list exits 1, or sleeps 30 s
#   start-fail            a count: herdr refuses that many agent starts
#   report-fail           herdr refuses the pane report-agent
#   unshown               herdr's agent prompt replies with no status, as one sent but not shown taken up
#   idle-reads            a count: herdr's agent get reads idle that many times, then working
#   goal-on               the brief's prompt lists RESTART_NEW busy (claude agents --json, from
#                         started.json), and a /goal's appends its goal_status to RESTART_NEW's log, with
#                         events.tsv as it stood then copied to events-at-goal
#   merged                gh lists story/s1's PR merged
# The command is `swarm.sh restart s1` from the project, in herdr workspace w. A head tree's binary is
# built here, in the fixture's build, so the run times restart and not the build.
restart_project() {
  local git=(env GIT_AUTHOR_DATE="${RESTART_GIT_DATE}" GIT_COMMITTER_DATE="${RESTART_GIT_DATE}"
    git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
  local resume="${ROOT}/claude-config/swarm-dev/resume" stubs="${ROOT}/stub-bin" l py
  P="${ROOT}/proj"
  "${git[@]}" init -q --bare "${ROOT}/origin.git"
  "${git[@]}" clone -q "${ROOT}/origin.git" "${P}" 2>/dev/null
  mkdir -p "${P}/docs/stories" "${P}/.claude/swarm" "${P}/.swarm" "${resume}" "${stubs}" \
    "${ROOT}/claude-config/projects/p"
  printf '%s\n' --- "status: ready" "kind: code" --- "" "# s1" "" "**Done when:**" "- it holds" > "${P}/docs/stories/s1.md"
  : > "${P}/.claude/swarm/config"
  "${git[@]}" -C "${P}" add -A && "${git[@]}" -C "${P}" commit -qm init && "${git[@]}" -C "${P}" push -q origin main
  "${git[@]}" -C "${P}" worktree add -q -b story/s1 "${ROOT}/proj-wt/s1" origin/main
  echo s1-WORK > "${ROOT}/proj-wt/s1/work.txt"
  "${git[@]}" -C "${ROOT}/proj-wt/s1" add work.txt && "${git[@]}" -C "${ROOT}/proj-wt/s1" commit -qm work
  printf '2026-10-01\tcode\ts1\tclaude\tsonnet\thigh\tsess-s1\n' > "${P}/.swarm/agents.tsv"
  printf '%s\n' python3 -I "${resume}/sess-s1.py" claude --resume sess-s1 --model sonnet --effort high \
    --permission-mode auto > "${resume}/sess-s1.argv"
  for l in "$@"; do printf '%s\n' "${l}"; done > "${ROOT}/claude-config/projects/p/sess-s1.jsonl"
  : > "${ROOT}/agents"
  { printf '#!/bin/sh\nH=%q\n' "${ROOT}"
    cat <<'STUB'
case "$*" in
  --version) echo '2.1.296 (Claude Code)' ;;
  "agents --json") cat "$H/started.json" 2>/dev/null || echo '[]' ;;
  *) echo "claude stub: unexpected call: $*" >&2; exit 1 ;;
esac
STUB
  } > "${stubs}/claude"
  py="$(command -v python3)"
  { printf '#!/bin/sh\n'
    printf 'case "$*" in\n'
    printf '  %q) echo %s ;;\n' "-I -c import uuid; print(uuid.uuid4())" "${RESTART_NEW}"
    printf '  *) exec %q "$@" ;;\nesac\n' "${py}"
  } > "${stubs}/python3"
  { printf '#!/bin/sh\nH=%q\nS=%q\n' "${ROOT}" "${RESTART_NEW}"
    cat <<'STUB'
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 10) + 1)); echo "$n" > "$H/n"; }
# take <file>: succeed, lowering its count, while <file> counts above 0.
take() { n=$(cat "$1" 2>/dev/null || echo 0); [ "$n" -gt 0 ] || return 1; echo $((n - 1)) > "$1"; }
# goal <condition>: the goal_status line Claude Code writes once a /goal for <condition> sets.
goal() {
  c=$(printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g')
  printf '{"type":"attachment","timestamp":"2099-01-01T00:00:00.000Z","attachment":{"type":"goal_status","met":false,"sentinel":true,"condition":"%s"}}\n' "$c"
}
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create")   next; echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane split")   next; echo "{\"result\":{\"pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane run"|"pane wait-output") [ -n "$3" ] || exit 1 ;;
  "pane report-agent") [ ! -e "$H/report-fail" ] || exit 1 ;;
  "pane close")   echo '{"result":{}}' ;;
  "agent start")  if take "$H/start-fail"; then echo '{"error":{"code":"start_failed","message":"the start failed"}}' >&2; exit 1; fi
                  echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/')" >> "$H/agents" ;;
  "agent prompt") if [ -e "$H/goal-on" ]; then
                    case "$4" in
                      "/goal "*) cp "$H/proj/.swarm/events.tsv" "$H/events-at-goal"
                                 goal "${4#/goal }" >> "$H/claude-config/projects/p/$S.jsonl" ;;
                      *) echo "[{\"sessionId\":\"$S\",\"status\":\"busy\"}]" > "$H/started.json" ;;
                    esac
                  fi
                  if [ -e "$H/unshown" ]; then echo '{"result":{}}'; else echo '{"result":{"agent":{"agent_status":"working"}}}'; fi ;;
  "agent get")    awk -v p="$3" '$2 == p { f = 1 } END { exit !f }' "$H/agents" || exit 1
                  if [ -e "$H/idle-reads" ] && ! take "$H/idle-reads"; then echo '{"result":{"agent":{"agent_status":"working"}}}'
                  else echo '{"result":{"agent":{"agent_status":"idle"}}}'; fi ;;
  "agent list")   [ ! -e "$H/list-fail" ] || exit 1
                  [ ! -e "$H/list-hang" ] || exec sleep 30
                  awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                    { printf "%s{\"name\":\"%s\",\"agent_status\":\"idle\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                    END { print "]}}" }' "$H/agents" ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  { printf '#!/bin/sh\nH=%q\n' "${ROOT}"
    cat <<'STUB'
case "$1 $2" in
  "pr list") if [ -e "$H/merged" ]; then echo '[{"state":"MERGED","url":"https://github.com/o/proj/pull/7","autoMergeRequest":null}]'
             else echo '[{"state":"OPEN","url":"https://github.com/o/proj/pull/7","autoMergeRequest":null}]'; fi ;;
  "pr checks") ;;
  *) exit 1 ;;
esac
STUB
  } > "${ROOT}/gh-stub"
  chmod +x "${stubs}/claude" "${stubs}/python3" "${ROOT}/herdr-stub" "${ROOT}/gh-stub"
  [[ ! -f "${TREE}/bin/ported/_restart-took" ]] || restart_bin > /dev/null 2>&1 || true
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"; FX_GH="${ROOT}/gh-stub"
  FX_ENV=("PATH=${stubs}:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead TZ=UTC
    "SWARM_SESSION_PIN=${RESTART_NEW}")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" restart s1)
  FX_CALLS=("herdr agent list" "gh pr list" "herdr agent start")
}

# restart_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
restart_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "${TREE}" )
}

# A log whose brief landed as a user prompt, past a line that is no prompt: the last session reopens.
fx_restart_took() { restart_project "${RESTART_SUMMARY}" "${RESTART_BRIEF}"; }

# A log that holds only a sidechain's prompt, which is no prompt of the builder's own: a fresh builder
# starts, with a handover brief.
fx_restart_took_none() { restart_project "${RESTART_SUMMARY}" "${RESTART_SIDECHAIN}"; }

# The body: swarm.sh _restart-took on fx_restart_took's log, which a head tree runs in the binary, with
# its stdout, stderr and exit status dropped, so tests/nopy_list.txt can bar python3 for it. A tree with
# no bin/ported/_restart-took runs nothing, so both trees match.
fx_restart_took_body() {
  restart_project "${RESTART_SUMMARY}" "${RESTART_BRIEF}"
  # No python3 pin on PATH: it runs the real python3 by its path, which nopy_test.sh's stub cannot see.
  FX_CALLS=(); FX_ENV=()
  if [[ -f "${TREE}/bin/ported/_restart-took" ]]; then
    # shellcheck disable=SC2016 # the inner bash expands $@
    FX_CMD=(bash -c 'bash "$@" > /dev/null 2>&1; exit 0' _ "${TREE}/bin/swarm.sh" _restart-took \
      "${ROOT}/claude-config/projects" sess-s1)
  else
    FX_CMD=(true)
  fi
}

# restart_case <case> <setup>... — restart_project under ROOT/<case> (its own origin, worktree, stubs and
# toggle files), with the brief in sess-s1's log, then <setup> run there, all in a subshell with ROOT and
# P that case's.
restart_case() {
  local c="$1"; shift
  mkdir -p "${ROOT}/${c}"
  ( ROOT="${ROOT}/${c}" restart_case_build "$@" ) > /dev/null
}
# restart_case_build <setup>... — restart_case's body, under the case's ROOT.
restart_case_build() { restart_project "${RESTART_BRIEF}"; "$@"; }

# restart_cases <case>... — the command over the cases restart_case built: from each case's project, in
# turn, `swarm.sh restart s1` with its own stubs (FX_HERDR and FX_GH run the case's, which RESTART_CASE
# names), its stdout and stderr each headed by the case's name, then `<case>: exit <n>`.
restart_cases() {
  # shellcheck disable=SC2016 # the stubs expand their own variables
  printf '%s\n' '#!/bin/sh' 'exec "${RESTART_CASE}/herdr-stub" "$@"' > "${ROOT}/herdr-by-case"
  # shellcheck disable=SC2016 # the stubs expand their own variables
  printf '%s\n' '#!/bin/sh' 'exec "${RESTART_CASE}/gh-stub" "$@"' > "${ROOT}/gh-by-case"
  chmod +x "${ROOT}/herdr-by-case" "${ROOT}/gh-by-case"
  FX_CWD="${ROOT}"; FX_HERDR="${ROOT}/herdr-by-case"; FX_GH="${ROOT}/gh-by-case"
  FX_ENV=("PATH=${ROOT}/$1/stub-bin:${PATH}" HERDR_ENV=1 HERDR_WORKSPACE_ID=w HERDR_PANE_ID=w:lead TZ=UTC
    "SWARM_SESSION_PIN=${RESTART_NEW}")
  # shellcheck disable=SC2016 # the inner bash expands its own variables
  FX_CMD=(bash -c 'sh="$1"; shift
for c in "$@"; do echo "== ${c}"; echo "== ${c}" >&2
  (cd "${c}/proj" && RESTART_CASE="${PWD%/proj}" exec bash "${sh}" restart s1); echo "${c}: exit $?"; done' _ \
    "${TREE}/bin/swarm.sh" "$@")
}

# restart_edit <file> <sed program> — <file> rewritten by <sed program>, on GNU and BSD sed alike.
restart_edit() { sed -e "$2" "$1" > "$1.tmp" && mv "$1.tmp" "$1"; }

# restart_write <file> <line> — <file> made, its folder too, holding <line>.
restart_write() { mkdir -p "${1%/*}" && printf '%s\n' "$2" > "$1"; }

# A builder wait --lead marked in manual mode in the session agents.tsv records (.swarm/lead/manual/s1
# naming sess-s1), though that session took its brief: a fresh builder starts, with restart-manual's
# note in its brief naming the open PR and the branch head, and the mark goes.
fx_restart_manual() {
  restart_project "${RESTART_BRIEF}"
  mkdir -p "${P}/.swarm/lead/manual"; echo sess-s1 > "${P}/.swarm/lead/manual/s1"
  FX_CALLS=("herdr agent start s1 --kind claude --pane w:11 --timeout 60000 -- --session-id")
}

# A manual mark naming an earlier session (sess-old): no longer its state, so sess-s1 reopens, and the
# mark goes.
fx_restart_manual_old() {
  restart_project "${RESTART_BRIEF}"
  mkdir -p "${P}/.swarm/lead/manual"; echo sess-old > "${P}/.swarm/lead/manual/s1"
  FX_CALLS=("herdr agent start s1 --kind claude --pane w:11 --timeout 60000 -- --resume sess-s1")
}

# Each refusal restart makes before it starts anything, one run each, every other check passing: s1
# not ready, kind: lead, held_for:, held_by:, under the lead's hold (a hold line with outcome lead), a
# .step-up marker, no worktree, an index.lock left in its git dir, its worktree detached off
# story/s1, its builder still listed, herdr's list failing, no builder in agents.tsv, a merged PR on
# story/s1, and its step lock held (a lock folder still waiting for its pid, which step_lock never
# takes over). Each prints its own refusal and exits 1, and nothing is started.
fx_restart_refused() {
  local wt="proj-wt/s1"
  restart_case notready restart_edit "${ROOT}/notready/proj/docs/stories/s1.md" 's/^status: ready$/status: building/'
  restart_case lead restart_edit "${ROOT}/lead/proj/docs/stories/s1.md" 's/^kind: code$/kind: lead/'
  restart_case heldfor restart_edit "${ROOT}/heldfor/proj/docs/stories/s1.md" 's/^kind: code$/kind: code\
held_for: the design/'
  restart_case heldby restart_edit "${ROOT}/heldby/proj/docs/stories/s1.md" 's/^kind: code$/kind: code\
held_by: [p]/'
  restart_case hold restart_write "${ROOT}/hold/proj/.swarm/events.tsv" $'2026-11-01T00:00:00Z\thold\ts1\t-\tlead (waits for the design)'
  restart_case stepup restart_write "${ROOT}/stepup/proj/.swarm/briefs/s1.step-up" "stalled sonnet opus code"
  restart_case nowt git -C "${ROOT}/nowt/proj" worktree remove --force "${ROOT}/nowt/${wt}"
  restart_case indexlock touch "${ROOT}/indexlock/proj/.git/worktrees/s1/index.lock"
  restart_case detached git -C "${ROOT}/detached/${wt}" checkout -q --detach
  restart_case listed restart_write "${ROOT}/listed/agents" "s1 w:5"
  restart_case listfail touch "${ROOT}/listfail/list-fail"
  restart_case noagents cp /dev/null "${ROOT}/noagents/proj/.swarm/agents.tsv"
  restart_case merged touch "${ROOT}/merged/merged"
  restart_case locked mkdir -p "${ROOT}/locked/proj/.swarm/locks/step-up-s1"
  restart_cases notready lead heldfor heldby hold stepup nowt indexlock detached listed listfail noagents merged locked
  FX_CALLS=("gh pr list -R <root>/merged/origin.git" "herdr agent list")
}

# herdr refuses both starts of the session being reopened: the pane it opened is closed, and restart
# dies saying so, with no restart ok line.
fx_restart_reopen_fails() {
  restart_project "${RESTART_BRIEF}"
  echo 2 > "${ROOT}/start-fail"
  FX_CALLS=("herdr pane close w:11")
}

# herdr refuses the report of the reopened session's resume command: a herdr restart would drop its
# guards, so its pane is closed and restart dies, with no restart ok line.
fx_restart_report_refused() {
  restart_project "${RESTART_BRIEF}"
  touch "${ROOT}/report-fail"
  FX_CALLS=("herdr pane report-agent w:11" "herdr pane close w:11")
}

# herdr sends the reopened session its prompt to carry on but shows no turn start (deliver_prompt's
# warning); the late read (restart_settle's rung_late) then finds it working: restart says it took up its
# prompt after all, and logs its ok line.
fx_restart_late() {
  restart_project "${RESTART_BRIEF}"
  touch "${ROOT}/unshown"; echo 13 > "${ROOT}/idle-reads"
  FX_ENV+=(SWARM_SLEEP_SCALE=0.01)
  FX_CALLS=("herdr agent get w:11")
}

# goal on (goal = 7), a fresh builder: its /goal goes once the restart line is logged (events-at-goal
# holds it) and printed, and sets. FX_CALLS names the brief's prompt: the /goal's call is one argument
# with no space past its %q escapes, which a named call cannot match.
fx_restart_goal() {
  restart_project "${RESTART_SUMMARY}" "${RESTART_SIDECHAIN}"
  echo "goal = 7" > "${P}/.claude/swarm/config"
  touch "${ROOT}/goal-on"
  FX_ENV+=(SWARM_SLEEP_SCALE=0.01 SWARM_PROMPT_TIMEOUT_MS=3000)
  FX_CALLS=("herdr agent prompt w:11")
}

# SWARM_RESTART_READ_WAIT=1 with herdr's agent list hung: the bounded read stops after 1 s, and restart
# refuses, naming that bound, with nothing started.
fx_restart_read_wait() {
  restart_project "${RESTART_BRIEF}"
  touch "${ROOT}/list-hang"
  FX_ENV+=(SWARM_RESTART_READ_WAIT=1)
  FX_CALLS=("herdr agent list")
}

# The body, for tests/nopy_list.txt: on a tree with bin/ported/restart, fx_restart_took_none's fresh
# restart through the tree's binary straight, as `restart s1`, with the frame that tree's swarm.sh hands
# it (oc_frame, tests/diff_fixtures_outcomes_cmd.sh) and swarm.sh's gh shim first on its PATH, never
# through swarm.sh, whose own start runs awk. Its stderr and exit are dropped and its stdout kept, which
# nopy_test.sh reads for FX_EXPECT. A tree without the marker runs nothing, so two such trees match.
fx_restart_body() {
  local line
  FX_EXPECT="restarted: s1, a fresh code builder on sonnet in <root>/proj-wt/s1"
  if [[ ! -f "${TREE}/bin/ported/restart" ]]; then FX_CMD=(true); return 0; fi
  restart_project "${RESTART_SUMMARY}" "${RESTART_SIDECHAIN}"
  oc_frame "${ROOT}/restart-frame.env" restart
  while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/restart-frame.env"
  rm -f "${ROOT}/restart-frame.env"
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'PATH="$1/bin/gh-shim:${PATH}"; shift; (exec -a swarm.sh "$@") 2> /dev/null; exit 0' _
    "${TREE}" "$(restart_bin)" restart s1)
  FX_CALLS=("herdr agent start s1 --kind claude --pane w:11 --timeout 60000 -- --session-id")
}
