# shellcheck shell=bash
# diff_fixtures_unblock_scan.sh — tests/diff_run.sh's fixtures for unblock's board read: swarm.sh
# unblock and unblock --startable on a board with one story for each rule the binary's _unblock-scan
# reads (internal/unblockscan), and unblock --startable on a generated board, which
# tests/speed_list.txt times. A tree with the _unblock-scan marker reads the board in the binary; an
# older tree reads it story by story in bash. Both must print the same lines, write the same state and
# log the same events. No fixture makes a gh or herdr call, so FX_CALLS names none. diff_run.sh
# sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a
# fixture sets. internal/unblockscan's Go test builds the same board through unblock_scan_board.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# unblock_scan_item <dir> <slug> <front matter line>... — a story or epic file under <dir>.
unblock_scan_item() {
  local dir="$1" slug="$2"; shift 2
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# %s\n' "${slug}"; } > "${dir}/${slug}.md"
}

# unblock_scan_project <proj> — an empty swarm project at <proj>: a git repo with no commit, a config
# and the board's folders (board_dir docs).
unblock_scan_project() {
  mkdir -p "$1/.claude/swarm" "$1/.swarm/board-state/stories" "$1/docs/stories" "$1/docs/epics"
  git -C "$1" init -q
  : > "$1/.claude/swarm/config"
}

# unblock_scan_board <proj> — the rules board. unblock readies free (its dep is gone), split-closed
# (its dep is a split epic whose child is done), stacked-gone (its stacked_on overlay names a gone
# story), stacked (its overlay names rev, in review with a PR, so it starts stacked on rev), afteronly
# (its dep is an epic with only an after: story open), hist (likewise, with no story counted in the
# epic, so the history decides: none, so planned) and held (held_by: with no worktree, so dropped). It
# leaves waits (an open dep), epicwait (its epic waits on an open epic), split-open (a split epic
# with an open child), handstep (a dep that is no slug), nodeps and every story not blocked. It asks
# stacked_on about zchain, whose dep free it readied earlier in the run, and leaves it, as free has no PR.
unblock_scan_board() {
  local s="$1/docs/stories" e="$1/docs/epics"
  unblock_scan_project "$1"
  printf '# the board\n' > "${s}/README.md"
  unblock_scan_item "${e}" e1 "status: active"
  unblock_scan_item "${s}" free "status: blocked" "epic: e1" "depends_on: [gone-dep]"
  unblock_scan_item "${s}" ready-one "status: ready" "epic: e1" "depends_on: [gone-dep]"
  unblock_scan_item "${s}" waits "status: blocked" "epic: e1" "depends_on: [opendep]"
  unblock_scan_item "${s}" opendep "status: blocked" "epic: e1"
  unblock_scan_item "${s}" nodeps "status: blocked" "epic: e1"
  unblock_scan_item "${e}" ew "status: active" "depends_on: [openepic]"
  unblock_scan_item "${e}" openepic "status: active"
  unblock_scan_item "${s}" oe-story "status: ready" "epic: openepic"
  unblock_scan_item "${s}" epicwait "status: blocked" "epic: ew" "depends_on: [gone-dep]"
  unblock_scan_item "${e}" sp "status: split"
  unblock_scan_item "${e}" spc "status: active" "parent: sp"
  unblock_scan_item "${s}" spc-story "status: ready" "epic: spc"
  unblock_scan_item "${s}" split-open "status: blocked" "depends_on: [sp]"
  unblock_scan_item "${e}" sp2 "status: split"
  unblock_scan_item "${e}" sp2c "status: done" "parent: sp2"
  unblock_scan_item "${s}" split-closed "status: blocked" "depends_on: [sp2]"
  unblock_scan_item "${s}" rev "status: review" "epic: e1" "prs: https://github.com/o/r/pull/1"
  unblock_scan_item "${s}" stacked "status: blocked" "epic: e1"
  printf 'stacked_on: rev\n' > "$1/.swarm/board-state/stories/stacked"
  unblock_scan_item "${s}" stacked-gone "status: blocked" "epic: e1"
  printf 'stacked_on: [gone-dep]\n' > "$1/.swarm/board-state/stories/stacked-gone"
  unblock_scan_item "${s}" handstep "status: blocked" "epic: e1" "depends_on: [operator:planted-proof]"
  unblock_scan_item "${e}" ao "status: active"
  unblock_scan_item "${s}" ao-done "status: done" "epic: ao"
  unblock_scan_item "${s}" ao-lead "status: blocked" "kind: lead" "epic: ao" "after: ao"
  unblock_scan_item "${s}" afteronly "status: blocked" "depends_on: [ao]"
  unblock_scan_item "${e}" hep "status: active"
  unblock_scan_item "${s}" hep-lead "status: blocked" "kind: lead" "epic: hep" "after: [hep]"
  unblock_scan_item "${s}" hist "status: blocked" "depends_on: [hep]"
  unblock_scan_item "${s}" held "status: blocked" "epic: e1" "depends_on: [gone-dep]" "held_by: other" "prs: https://github.com/o/r/pull/2"
  unblock_scan_item "${s}" zchain "status: blocked" "epic: e1" "depends_on: [free]"
}

# unblock_scan_generate <proj> <n> — a board of <n> stories shaped like a large real one: ten active
# epics, the odd ones waiting on the even one before them, and each story blocked on the next in its
# chain, so unblock leaves almost all of them. Every twentieth story's dep is gone, so it is readied.
unblock_scan_generate() {
  local s="$1/docs/stories" e="$1/docs/epics" i dep
  unblock_scan_project "$1"
  for i in 0 1 2 3 4 5 6 7 8 9; do
    if (( i % 2 )); then unblock_scan_item "${e}" "g${i}" "status: active" "depends_on: [g$((i - 1))]"
    else unblock_scan_item "${e}" "g${i}" "status: active"; fi
  done
  for (( i = 0; i < $2; i++ )); do
    dep="s$((i + 1))"; (( i % 20 )) || dep=gone-dep
    unblock_scan_item "${s}" "s${i}" "status: blocked" "epic: g$((i % 10))" "depends_on: [${dep}]"
  done
}

# The rules board, unblock alone: the ready: lines above, in board order, and their state and events.
fx_unblock_scan_body() {
  unblock_scan_board "${ROOT}/proj"
  FX_CWD="${ROOT}/proj"; FX_CMD=(bash "${TREE}/bin/swarm.sh" unblock)
}

# The rules board, unblock --startable e1: the ready: lines, then a startable: line for each ready
# story of e1 with no build, stacked's marked (stacked on rev).
fx_unblock_scan_startable() {
  unblock_scan_board "${ROOT}/proj"
  FX_CWD="${ROOT}/proj"; FX_CMD=(bash "${TREE}/bin/swarm.sh" unblock --startable e1)
}

# A generated board of 200 stories, unblock --startable g0: what a conductor runs before each build.
fx_unblock_scan() {
  unblock_scan_generate "${ROOT}/proj" 200
  FX_CWD="${ROOT}/proj"; FX_CMD=(bash "${TREE}/bin/swarm.sh" unblock --startable g0)
}
