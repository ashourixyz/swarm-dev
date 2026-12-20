# shellcheck shell=bash
# diff_fixtures_pull_board.sh — tests/diff_run.sh's fixtures for reconcile's pull of the main checkout: the
# binary's _pull-board-repo entry (cmd/swarm/pull_board.go), which bash's pull_board_repo
# (bin/lib/lifecycle.sh) runs. Both run on rcn_project's clone of a bare origin
# (diff_fixtures_reconcile.sh), whose board has no PR to read, so reconcile makes no gh call.
# fx_pull_board_reconcile is the parity proof, through swarm.sh reconcile. fx_pull_board_body runs the
# entry alone, for tests/nopy_list.txt: the tree's binary, straight, with the SWARMDEV_ frame set here
# and never through swarm.sh, whose frame starts awk. The snapshot skips .git, so each prints HEAD and git's
# status after a pull. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob;
# its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# PULL_BOARD_BODY_LINE: what the pull says of e's key edit, and nopy_test.sh's FX_EXPECT.
PULL_BOARD_BODY_LINE="reconcile: docs/stories/e.md changed only swarm.sh's own keys; they are in its board state now, and the file is checked out"

# pull_board_project — rcn_project with stories d and e, whose origin's main is one commit past the
# checkout (it adds story n), and whose branch next is one more past it (a line added to d and to e).
pull_board_project() {
  local up="${ROOT}/up"
  rcn_project d e
  git clone -q "${ROOT}/origin.git" "${up}"
  bw_item "${up}/docs/stories" n "status: ready" "kind: code"
  git -C "${up}" add -A; git -C "${up}" commit -q -m "add n"; git -C "${up}" push -q origin main
  echo "the base's line" | tee -a "${up}/docs/stories/d.md" >> "${up}/docs/stories/e.md"
  git -C "${up}" commit -q -a -m "edit d and e"; git -C "${up}" push -q origin main:next
}

# pull_board_key_edit <story> — an edit to the story's kind: alone, one of swarm.sh's own keys.
pull_board_key_edit() { bw_item "${ROOT}/proj/docs/stories" "$1" "status: ready" "kind: lead"; }

# Three reconciles: one fast-forwards to n's commit; one, with origin's main moved to next, stops on a hand
# edit to d (its pull-failed incident); and one, with d checked out and only e's kind: edited, moves that
# key to e's state and pulls.
fx_pull_board_reconcile() {
  pull_board_project
  pull_board_key_edit e; mv "${ROOT}/proj/docs/stories/e.md" "${ROOT}/e.edit"
  git -C "${ROOT}/proj" checkout -q -- docs/stories/e.md
  # shellcheck disable=SC2016 # the inner bash expands $1 and $2
  FX_CMD=(bash -c 'run() { echo "== $2"; bash "$1" reconcile; echo "exit=$?"; git log -1 --format=%H; git status --porcelain; }
    run "$1" "a fast-forward"
    git -C "$2/origin.git" update-ref refs/heads/main refs/heads/next
    echo "by hand" >> docs/stories/d.md
    run "$1" "a stop"
    git checkout -q -- docs/stories/d.md
    cp "$2/e.edit" docs/stories/e.md
    run "$1" "a key edit"' _ "${TREE}/bin/swarm.sh" "${ROOT}")
  FX_CALLS=()
}

# PULL_BOARD_BODY: run the pull ("$@" past the project), then print HEAD, git's status and e's state, and take
# the checkout back to the commit it was at, with no .swarm/, so the files stream is the same on every tree,
# one whose pull is run by reconcile, which logs its own line, included.
# shellcheck disable=SC2016 # the inner bash expands its own variables
PULL_BOARD_BODY='proj="$1"; shift
old="$(git rev-parse HEAD)" || exit 1
"$@" || exit 1
git log -1 --format=%H; git status --porcelain; printf "%s\n" "$(< "${proj}/.swarm/board-state/stories/e")"
git reset -q --hard "${old}" && git clean -fdxq'

# A pull that moves e's kind: to its state, then goes in. A tree with the entry's marker runs its binary; an
# older one runs bash's pull through the _pull-board-repo arm, or through reconcile where it has no arm.
fx_pull_board_body() {
  local p="${ROOT}/proj" form=reconcile
  pull_board_project
  git -C "${ROOT}/origin.git" update-ref refs/heads/main refs/heads/next
  pull_board_key_edit e
  FX_CALLS=()
  FX_EXPECT="${PULL_BOARD_BODY_LINE}"
  if [[ -f "${TREE}/bin/ported/_pull-board-repo" ]]; then
    FX_ENV=(SWARMDEV_HOME="${TREE}" SWARMDEV_PROJECT="${p}" SWARMDEV_BOARD="${p}/docs" SWARMDEV_BOARD_REL=docs/
      SWARMDEV_BOARD_IN_REPO=1 SWARMDEV_BOARD_PATHS=docs/stories/)
    FX_CMD=(bash -c "${PULL_BOARD_BODY}" _ "${p}" "$(config_bin)" _pull-board-repo)
    return 0
  fi
  ! grep -q '^    _pull-board-repo)' "${TREE}/bin/swarm.sh" || form=_pull-board-repo
  FX_CMD=(bash -c "${PULL_BOARD_BODY}" _ "${p}" bash "${TREE}/bin/swarm.sh" "${form}")
}
