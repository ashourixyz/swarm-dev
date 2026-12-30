# shellcheck shell=bash
# diff_fixtures_tidy.sh — tests/speed_run.sh's fixtures for swarm.sh tidy --yes's first half, tidy_panes
# (bin/lib/lifecycle.sh): the panes it lists and closes, from this project's tab records and herdr's
# agent and pane lists. Each runs in a git project with no worktrees, from the lead's pane (w:1), with a
# herdr stub (tidy_stub) that answers the two lists from files under ROOT and closes every pane but one
# named in ${ROOT}/stuck. So which panes are closed, the records left and the pane-closed lines are
# compared between a base that picks the panes with bin/lib/tidy_panes.py and a head that runs the
# binary's _tidy-panes entry. Below them, tidy's second half,
# tidy_worktrees, gets a project with worktrees, and
# tidy --board a board in git and one outside it. speed_run.sh sources this file,
# and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# tidy_project — the project, its empty tab record folder, the stub and the command: tidy --yes from
# w:1. A fixture writes the records with tidy_record and herdr's lists with tidy_lists. A tree with the
# _tidy-panes marker builds its binary here, so the command itself builds nothing.
tidy_project() {
  P="${ROOT}/proj"
  mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state"
  git -C "${P}" init -q
  : > "${P}/.claude/swarm/config"; : > "${ROOT}/stuck"
  tidy_stub
  ! tree_runs "${TREE}" _tidy-panes || tidy_bin > /dev/null
  FX_CWD="${P}"; FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=(HERDR_ENV=1 HERDR_PANE_ID=w:1)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" tidy --yes)
  FX_CALLS=("herdr agent list" "herdr pane list")
}

# tidy_stub — write ${ROOT}/herdr-stub: `agent list` and `pane list` print ${ROOT}/agents.json and
# ${ROOT}/panes.json, `pane close <id>` fails for an id on a line of ${ROOT}/stuck and succeeds for any
# other, and every other call fails.
tidy_stub() {
  printf '#!/bin/sh\nI="%s"\n' "${ROOT}" > "${ROOT}/herdr-stub"
  cat >> "${ROOT}/herdr-stub" <<'STUB'
case "$1 $2" in
  "agent list") cat "$I/agents.json" ;;
  "pane list") cat "$I/panes.json" ;;
  "pane close") ! grep -qxF -- "$3" "$I/stuck" ;;
  *) exit 1 ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
}

# tidy_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as speed_run.sh passes it no SWARMDEV_BIN; one with no .git takes make
# test's.
# shellcheck disable=SC2016 # the inner bash expands $1
tidy_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# tidy_record <tab> <line>... — the tab record file <tab>, one "<pane> <name>" line each.
tidy_record() {
  local tab="$1"; shift
  printf '%s\n' "$@" > "${P}/.swarm/state/${tab}"
}

# tidy_lists <agents> <pane id>... — herdr's agent list, its agents the JSON objects <agents> joins,
# and its pane list, one pane for each id.
tidy_lists() {
  local agents="$1" ids="" id; shift
  for id in "$@"; do ids+="${ids:+,}{\"pane_id\":\"${id}\"}"; done
  printf '{"result":{"agents":[%s]}}\n' "${agents}" > "${ROOT}/agents.json"
  printf '{"result":{"panes":[%s]}}\n' "${ids}" > "${ROOT}/panes.json"
}

# tidy_agent <pane> <name> <status> — one agent of herdr's list, as tidy_lists joins them.
tidy_agent() { printf '{"pane_id":"%s","name":"%s","agent_status":"%s"}' "$1" "$2" "$3"; }

# tidy_mixed — the records and lists the tidy fixtures share. Listed: w:2 (no agent),
# w:3 and w:4 (retired, and herdr refuses to close w:4), and w:5, whose agent herdr names "" and whose
# record names sd-done. Kept: w:1, the pane tidy runs in, with no agent; w:6, an idle agent; w:7, a
# live pane no record names; and w:8, in a .tmp record.
tidy_mixed() {
  tidy_record ta "w:1 lead" "w:2 sa" "w:3 sb" "w:4 sc"
  tidy_record tb "w:5 sd-done" "w:6 se"
  tidy_record tc.tmp "w:8 sf"
  tidy_lists "$(tidy_agent w:3 sb-done idle),$(tidy_agent w:4 sc-done idle),$(tidy_agent w:5 "" idle),$(tidy_agent w:6 se idle)" \
    w:1 w:2 w:3 w:4 w:5 w:6 w:7 w:8
  echo w:4 > "${ROOT}/stuck"
}

# Three panes closed, one herdr refuses to close, and four kept: the listed lines, the records left,
# the pane-closed lines and `closed 3`.
fx_tidy() { tidy_project; tidy_mixed; FX_EXPECT="closed 3"; }

# The done-agent rule (internal/drive's DoneOffBoard): one done or idle agent, off or on origin's board,
# whose session log shows what it still runs in the background. CLAUDE_CONFIG_DIR names
# ${ROOT}/claude, which holds the fake session logs, so no fixture reads ~/.claude/projects.

# tidy's second half, tidy_worktrees: the worktrees under <repo>-wt/ it removes and keeps. The project
# has a bare origin at ${ROOT}/proj.git, and its gh stub (tidy_gh) lists the heads in
# ${ROOT}/open-heads as the open PRs. Commits get diff_gate_git_env's fixed author and date, so each
# kept line's short HEAD is the same on both trees.

# tidy_gh — write ${ROOT}/gh-stub: `pr list` prints ${ROOT}/open-heads, and every other call fails.
tidy_gh() {
  # shellcheck disable=SC2016 # the stub expands $1 and $2
  printf '#!/bin/sh\n[ "$1 $2" = "pr list" ] || exit 1\ncat %q\n' "${ROOT}/open-heads" > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/gh-stub"
  : > "${ROOT}/open-heads"
}

# tidy_wt_project — tidy_project's project on main, its board holding the story aboard, *.bin ignored,
# pushed to its origin; and the worktrees, each made by tidy_wt. The command is tidy, from w:1.
tidy_wt_project() {
  tidy_project
  diff_gate_git_env
  git -C "${P}" symbolic-ref HEAD refs/heads/main
  mkdir -p "${P}/docs/stories"
  echo '*.bin' > "${P}/.gitignore"
  printf -- '---\nstatus: ready\n---\n' > "${P}/docs/stories/aboard.md"
  git -C "${P}" add .gitignore docs
  git -C "${P}" commit -q -m init
  git init -q --bare "${ROOT}/proj.git"
  git -C "${ROOT}/proj.git" symbolic-ref HEAD refs/heads/main
  git -C "${P}" remote add origin "${ROOT}/proj.git"
  git -C "${P}" push -q -u origin main
  tidy_gh
  echo '{"result":{"agents":[]}}' > "${ROOT}/agents.json"
  FX_GH="${ROOT}/gh-stub"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" tidy)
}

# tidy_wt <name> <branch> [reason]... — the worktree ${ROOT}/proj-wt/<name> on a new <branch> from
# origin/main, which hits each reason given and nothing more: locked (git locks it), pane (pane
# w:<n> is open in it, n its place in herdr's list), pr (its branch's PR is open), dirty (it holds an
# untracked file) and ahead (it has a commit origin lacks, made before the untracked file). The panes
# gather in TIDY_PANES, which tidy_wt_all writes to herdr's pane list after w:1, tidy's own.
tidy_wt() {
  local name="$1" branch="$2" w="${ROOT}/proj-wt/$1" r panes; shift 2
  git -C "${P}" worktree add -q -b "${branch}" "${w}" origin/main
  for r in "$@"; do
    case "${r}" in
      locked) git -C "${P}" worktree lock "${w}" ;;
      pane) TIDY_PANE_N=$((TIDY_PANE_N + 1)); TIDY_PANES+=",{\"pane_id\":\"w:${TIDY_PANE_N}\",\"cwd\":\"${w}\"}" ;;
      pr) echo "${branch}" >> "${ROOT}/open-heads" ;;
      ahead) echo "${name}" > "${w}/f-${name}"; git -C "${w}" add -A; git -C "${w}" commit -q -m "${name}" ;;
      dirty) echo scratch > "${w}/scratch.txt" ;;
    esac
  done
}

# tidy_wt_all — one removable worktree, gone: its story off the board, clean, HEAD on origin/main,
# holding big.bin, an ignored 1.5 MB file, so the freed size is in MB. Then one kept for each reason,
# in tidy_worktrees' order, each also hitting every later reason, so a swap of two reasons changes
# the reason a line names: aboard (its story is on the board), locked, bprnew (a board/ branch origin
# has no ref for: its board PR is not opened yet), pane, pr, dirty and ahead (HEAD not on origin).
# The first three are board/ branches with no origin ref, so the board-PR reason is a later reason
# of the first two too.
tidy_wt_all() {
  TIDY_PANES='{"pane_id":"w:1"}' TIDY_PANE_N=1
  tidy_wt gone story/gone
  head -c 1572864 /dev/zero > "${ROOT}/proj-wt/gone/big.bin"
  tidy_wt aboard board/aboard locked pane pr ahead dirty
  tidy_wt locked board/locked locked pane pr ahead dirty
  tidy_wt bprnew board/bprnew pane pr ahead dirty
  tidy_wt pane story/pane pane pr ahead dirty
  tidy_wt pr story/pr pr ahead dirty
  tidy_wt dirty story/dirty ahead dirty
  tidy_wt ahead story/ahead ahead
  printf '{"result":{"panes":[%s]}}\n' "${TIDY_PANES}" > "${ROOT}/panes.json"
}

# tidy alone: gone listed to remove, the seven kept each with its first reason, and nothing removed.
fx_tidy_worktrees() {
  tidy_wt_project; tidy_wt_all
  FX_CALLS+=("gh pr list")
  FX_EXPECT="(swarm.sh tidy --yes removes the 1 marked remove)"
}

# tidy --board: the stories and epics to go through with the user, then the lead's decided calls.
# The clock is pinned at TIDY_NOW: SWARM_DASH_NOW pins the binary's (internal/clock), and a date stub
# first on the command's PATH answers the bash's `date +%s` and `date +%Y-%m-%d` from it. Commits are
# dated whole days before it, so every age and day is the same on both trees, on any day.

# TIDY_NOW: the pinned instant, 2026-12-01T12:00:00Z in epoch seconds.
TIDY_NOW=1796126400
