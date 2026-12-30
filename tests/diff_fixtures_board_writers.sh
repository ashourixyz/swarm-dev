# shellcheck shell=bash
# diff_fixtures_board_writers.sh — tests/speed_run.sh's fixtures for four commands that write the board:
# swarm.sh plan-unasked, reset, dialog and unblock (unblock --startable too). Each fixture runs one of
# them on a fixture board, so the run compares its stdout, stderr and exit, what it wrote under
# .swarm/board-state/ and .swarm/escalated/, and its .swarm/events.tsv line. The stories that port
# these commands to Go compare their trees against these. fx_plan_unasked, fx_reset, fx_dialog and
# fx_unblock are each command's main case, which tests/speed_list.txt times. Only the fixtures on
# unblock's rules board make a gh call, `gh pr list` on story/<dep> for each open dep, which their stub
# answers and FX_CALLS names. The binary's unblock makes them on the foreground path; the bash it
# replaced made them in a background step, as it ran its walk as a background job under its deadline.
# Every other fixture makes no gh or herdr call, so FX_CALLS names none. speed_run.sh sources this file, and
# every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# bw_item <dir> <slug> <front matter line>... — a story or epic file under <dir>.
bw_item() {
  local dir="$1" slug="$2"; shift 2
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${slug}"; } > "${dir}/${slug}.md"
}

# bw_state <slug> <line>... — story <slug>'s board-state file, as set_fm leaves one: each line a
# <key>: <value> or the <key>@base: line beside it.
bw_state() {
  local slug="$1"; shift
  printf '%s\n' "$@" > "${ROOT}/proj/.swarm/board-state/stories/${slug}"
}

# bw_event <command> <target> <outcome> — a line of the project's events.tsv at a fixed time, as
# append_event writes one.
bw_event() {
  printf '2026-12-01T10:00:00Z\t%s\t%s\t-\t%s\n' "$1" "$2" "$3" >> "${ROOT}/proj/.swarm/events.tsv"
}

# bw_project — a project at ${ROOT}/proj, the command's cwd: a git repo with one commit on main and a
# local bare origin at ${ROOT}/proj.git, so a base read (story_base) never leaves the machine and
# open_pr has an origin to name. An empty config (board_dir docs), the board's folders, and
# .swarm/board-state/stories/. Commits get diff_gate_git_env's fixed author and no signing.
bw_project() {
  local p="${ROOT}/proj"
  diff_gate_git_env
  git init -q -b main "${p}"
  git -C "${p}" commit -q --allow-empty -m first
  git clone -q --bare "${p}" "${ROOT}/proj.git"
  git -C "${p}" remote add origin "${ROOT}/proj.git"
  git -C "${p}" fetch -q origin
  mkdir -p "${p}/.claude/swarm" "${p}/.swarm/board-state/stories" "${p}/docs/stories" "${p}/docs/epics"
  : > "${p}/.claude/swarm/config"
  printf '# the board\n' > "${p}/docs/stories/README.md"
  FX_CWD="${p}"
}

# bw_cmd <args>... — the command: the tree's swarm.sh with <args>.
bw_cmd() { FX_CMD=(bash "${TREE}/bin/swarm.sh" "$@"); }

# --- plan-unasked: an epic's unasked_plan:, in its board-state file.

# bw_epics — bw_project, with a later epic lt (it depends on a done epic, as next offers it) and an
# active epic act.
bw_epics() {
  bw_project
  mkdir -p "${ROOT}/proj/.swarm/board-state/epics"
  bw_item "${ROOT}/proj/docs/epics" lt "status: later" "depends_on: [gone-epic]"
  bw_item "${ROOT}/proj/docs/epics" act "status: active"
}

# A later epic: unasked_plan: <today>, and the line that says so.
fx_plan_unasked() { bw_epics; bw_cmd plan-unasked lt; }

# --- reset: attempts:, kind: and escalated_from: in a story's board-state file, held_for: too, and the
# escalated block's file under .swarm/escalated/.

# A story with attempts: alone: attempts: dropped, kind as it was (none, so code).
fx_reset() {
  bw_project
  bw_item "${ROOT}/proj/docs/stories" s1 "status: ready"
  bw_state s1 "attempts: 2" "attempts@base:"
  bw_cmd reset s1 re-scoped to one file
}

# --- dialog: it writes nothing but its events.tsv line.

# bw_dialog <args>... — bw_project with a story s1, and swarm.sh dialog <args>.
bw_dialog() {
  bw_project
  bw_item "${ROOT}/proj/docs/stories" s1 "status: ready"
  bw_cmd dialog "$@"
}
# Accepted: logged.
fx_dialog() { bw_dialog s1 accepted; }

# --- unblock: status, held_by: and prs: in board-state, an unblock line in events.tsv for each story it
# readies.

# BW_PR: the open PR the gh stub names for story/opr.
BW_PR=https://github.com/o/r/pull/41
# BW_PR_CALL and BW_NO_PR_CALL: the calls unblock makes for story/opr and story/nop, as a step's
# line logs them, the origin's path as <root>.
BW_PR_CALL='gh pr list -R <root>/proj.git --head story/opr'
BW_NO_PR_CALL='gh pr list -R <root>/proj.git --head story/nop'

# bw_gh_stub — ${ROOT}/gh-stub, FX_GH: on `pr list` for --head story/opr it prints BW_PR, on any other
# pr list nothing (no open PR), and any other call fails.
bw_gh_stub() {
  # shellcheck disable=SC2016 # $1, $@ and a are the stub's, expanded when it runs
  printf '#!/bin/sh\n[ "$1 $2" = "pr list" ] || { echo "gh: no stub for $*" >&2; exit 1; }\nfor a in "$@"; do [ "$a" = story/opr ] && { echo %s; exit 0; }; done\nexit 0\n' \
    "${BW_PR}" > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/gh-stub"
  FX_GH="${ROOT}/gh-stub"
}

# bw_unblock_board — bw_project with epic e1 and a story for each of unblock's rules. It readies free
# (every dep done or gone), stk (its open dep opr is ready with an open PR, so stacked on opr), held-wt
# (held_by: with its worktree there, so it keeps held_by: and is told to merge the base in) and
# held-gone (held_by: with no worktree, so held_by: and prs: go). It leaves nopr (its open dep nop is
# ready with no PR), built (its dep opr has a PR, but story/built is there already: not stacked),
# hand (a hand step) and nodeps (blocked for a reason no merge clears), and every story not blocked.
bw_unblock_board() {
  local s="${ROOT}/proj/docs/stories"
  bw_project
  bw_gh_stub
  bw_item "${ROOT}/proj/docs/epics" e1 "status: active"
  bw_item "${s}" d1 "status: done" "epic: e1"
  bw_item "${s}" free "status: blocked" "epic: e1" "depends_on: [d1, gone-dep]"
  bw_item "${s}" opr "status: ready" "epic: e1"
  bw_item "${s}" stk "status: blocked" "epic: e1" "depends_on: [opr]"
  bw_item "${s}" nop "status: ready" "epic: e1"
  bw_item "${s}" nopr "status: blocked" "epic: e1" "depends_on: [nop]"
  bw_item "${s}" built "status: blocked" "epic: e1" "depends_on: [opr]"
  git -C "${ROOT}/proj" branch story/built
  bw_item "${s}" held-wt "status: blocked" "epic: e1" "depends_on: [gone-dep]" "prs: https://github.com/o/r/pull/7"
  bw_state held-wt "held_by: opr" "held_by@base:"
  mkdir -p "${ROOT}/proj-wt/held-wt"
  bw_item "${s}" held-gone "status: blocked" "epic: e1" "depends_on: [gone-dep]" "prs: https://github.com/o/r/pull/8"
  bw_state held-gone "held_by: opr" "held_by@base:"
  bw_item "${s}" hand "status: blocked" "epic: e1" "depends_on: [operator:planted-proof]"
  bw_item "${s}" nodeps "status: blocked" "epic: e1"
  FX_CALLS=("${BW_PR_CALL}" "${BW_NO_PR_CALL}")
}

# The rules board, unblock: the ready: lines and the not stacked: line, and their state and events.
fx_unblock() { bw_unblock_board; bw_cmd unblock; }
