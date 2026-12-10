# shellcheck shell=bash
# diff_fixtures_flow_body.sh — tests/diff_run.sh's flow_body, which runs one flow section alone, and
# fx_flow_body_self, its own fixture. A body fixture runs the section with no flow runner around it, so
# it shows what the section alone prints and starts.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# flow_body <name> [<since> <until> <epic>] — set FX_CMD to run flow section <name> over the project
# ${ROOT}/proj (build it first), with the 12 context arguments flow_sections passes its runner: since,
# until and epic (0000-00-00, 9999-12-30 and "" when not given), then that project's log paths, the
# builder roles, Claude's projects dir, close's session copies, no lead session and the lead's own
# Claude Code directory. On a tree with a marker bin/sections/flow/<name> it runs `swarm.sh _section
# flow <name>` with them; on one without, `python3 bin/lib/flow_report.py` with them and <name>, its
# first line (`## <name>`) dropped. Every section has its marker now, so the Python form is for an
# older tree only, such as the release tag a stage's exit run diffs from, whose sections are all
# Python: there the tree runs the Python and the head the Go, and the two print alike. FX_ENV starts
# with the environment flow_sections gives its runner, each setting at its default and each list empty;
# a word the fixture set in FX_ENV before the call (SWARM_ROWS=..., say) comes after them, so it wins.
# Both forms log a section's gh calls to the project's .swarm/gh-calls.tsv through bin/gh-shim, as
# `swarm.sh flow` does: SWARM_GH_VIA names flow, which swarm.sh keeps when it is set, and the Python
# form puts the shim first on PATH and sets SWARM_GH_LOG itself, as swarm.sh does for the Go form. Its
# inputs must never make the section fail: a failing section prints a traceback in Python and its own
# error line in Go, and exits 1 against ExitReported, so a failure is compared only through swarm.sh
# flow, where both go through the runner.
flow_body() {
  local name="$1" P="${ROOT}/proj" projects="${ROOT}/claude-config/projects" args
  args=("${2:-0000-00-00}" "${3:-9999-12-30}" "${4:-}" "${P}/.swarm/agents.tsv" "${P}/.swarm/events.tsv"
    "${P}/.swarm/findings.tsv" "${P}/docs/features.tsv" "code code-risky code-sonnet docs chore escalate verify"
    "${projects}" "${P}/.swarm/sessions" "" "${projects}/${P//[^A-Za-z0-9]/-}")
  : > "${ROOT}/gh-state"
  # The backlog conductor's name is a stand-in: both forms read the same one, and no body fixture's
  # section compares it with a real conductor's.
  FX_ENV=(SWARM_GOAL=off SWARM_STALL_MINUTES=30 "SWARM_GH_STATE=${ROOT}/gh-state" "SWARM_BOARD=${P}/docs"
    SWARM_BACKLOG_CONDUCTOR=conduct-backlog-proj-000000 "SWARM_REPOS_DIR=${ROOT}"
    "SWARM_AGENT_KINDS=code docs chore" "SWARM_NO_AGENT_STARTS=story escalate agent step-up _step-up restart review-agent"
    SWARM_AGENT_NAME_MAX=32 "SWARM_FINDING_REVIEWERS=codex fallback code-review ci conductor lead skeptic critic split-critic escaped"
    SWARM_LADDER= SWARM_ROWS= SWARM_DEPS= SWARM_STORIES= SWARM_REPO_DIRS= "SWARM_GH_CACHE=${P}/.swarm/gh-cache" SWARM_GH_FRESH= "SWARM_GH_VIA=swarm.sh flow"
    ${FX_ENV[@]+"${FX_ENV[@]}"})
  if [[ -e "${TREE}/bin/sections/flow/${name}" ]]; then
    FX_CMD=(bash "${TREE}/bin/swarm.sh" _section flow "${name}" "${args[@]}")
  else
    # python3 is the command itself (exec), not a pipe's end, so diff_run places its gh calls on the
    # foreground path, as it places flow's; tail drops the heading from a process substitution.
    # shellcheck disable=SC2016 # the inner shell expands its own arguments
    FX_CMD=(bash -c 'PATH="$1:${PATH}" SWARM_GH_LOG="$2" exec python3 "${@:3}" > >(tail -n +2)' flow_body
      "${TREE}/bin/gh-shim" "${P}/.swarm/gh-calls.tsv" "${TREE}/bin/lib/flow_report.py" "${args[@]}" "${name}")
  fi
}

# flow_body's own fixture: epic_totals, a section that calls no gh, over two epics' builds in the window
# and one before it. Its stdout holds the section's header line and no `## ` line. A tree with
# epic_totals' marker runs its Go through _section, and one without runs the Python, so a head whose
# marker names no Go section, or whose Go prints otherwise, is red.
fx_flow_body_self() {
  diff_empty_project
  local t=$'\t'
  FX_ENV=("SWARM_ROWS=date${t}epic${t}pr${t}pr_state${t}merged_at${t}main_merges${t}cost_usd${t}start_to_pr_min${t}pr_to_merge_min
2026-11-12${t}alpha${t}https://github.com/o/r/pull/1${t}MERGED${t}2026-11-12T11:00:00Z${t}1${t}1.50${t}30${t}60
2026-11-13${t}beta${t}https://github.com/o/r/pull/2${t}OPEN${t}${t}0${t}${t}20${t}
2026-10-01${t}alpha${t}https://github.com/o/r/pull/3${t}MERGED${t}2026-10-01T11:00:00Z${t}0${t}9.00${t}5${t}5")
  flow_body epic_totals 2026-11-01 2026-11-19
}
