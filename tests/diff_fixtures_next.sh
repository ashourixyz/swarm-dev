# shellcheck shell=bash
# diff_fixtures_next.sh — tests/speed_run.sh's fixtures for every step next_step prints (bin/lib/board.sh):
# one board per arm, built with tests/next_fixture.sh's helpers (item, merged_as, retro_file, COMMIT and
# its REL_GH gh stub), never by sourcing bin/lib. Each fx_next_step_* command runs swarm.sh _step (the step
# alone, as the lead's Stop hook reads it) and then swarm.sh next on the same board, so a port of either
# must print the same lines, write the same files and make the same calls. The board's project is
# ${ROOT}/proj, its worktrees under ${ROOT}/proj-wt, and each commit has a fixed author, committer and
# date, so both trees' runs see the same SHAs. A fixture inside herdr (HERDR_ENV=1) answers herdr from
# ${ROOT}/bin/herdr, and the claude stub (tests/claude_stub.sh) goes first on PATH, so no run reaches the
# real claude. A release fixture's project has an origin at ${ROOT}/origin.git, tagged v1.2.0 at
# plugin.json's 1.2.0, and its gh is next_fixture.sh's REL_GH stub; it has no .swarm/, where next would
# keep a release memo stamped with the time, and the patch gate's cache goes to ${ROOT}/gh-cache.
# tests/speed_list.txt's next_board row times diff_fixtures_graph.sh's fx_next_board, a board with many
# stories, so no fixture here takes that name or adds a speed row.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; next_fixture.sh sets REL_GH and the rest

NXF_TESTS="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# NXF_BOTH: the command's script, run as bash -c with swarm.sh as $1: _step, then next, each with its
# exit, under a heading line.
# shellcheck disable=SC2016 # the inner bash expands $1 and $?
NXF_BOTH='echo "== _step"; bash "$1" _step; echo "exit $?"; echo "== next"; bash "$1" next; echo "exit $?"'

# The project at ${ROOT}/proj, a git repo with an empty board under docs/ and the cwd from
# here on, with next_fixture.sh loaded (its stubs under ${ROOT}/nf) and the claude stub at
# ${ROOT}/bin/claude. Every commit from here on has a fixed author, committer and date, and none signs.

# NXF_GIT, NXF_BUILT: next_test.sh's built epic e1, its only story s1 planned, then deleted by its merge
# on the board's history (committed 2026-01-01).
NXF_GIT=(git -c user.name=t -c user.email=t@t -c commit.gpgsign=false)
NXF_BUILT=("item epics/e1.md 'status: active'" "item stories/s1.md 'status: review' 'kind: code' 'epic: e1'"
  "\"\${NXF_GIT[@]}\" add -A && \"\${NXF_GIT[@]}\" commit -qm plan"
  "git rm -q docs/stories/s1.md && GIT_COMMITTER_DATE=2026-01-01T00:00:00Z \"\${NXF_GIT[@]}\" commit -qm 'Merge story/s1'")
# NXF_GRANTED: next_test.sh's staged drafts, under an agreed HLD h that grants epics.
NXF_GRANTED="item hld/h.md 'status: agreed' 'grants: [epics]'"
# NXF_STAGE, NXF_REVIEW: next_release_test.sh's active stage epic e1 with a story in review.
NXF_STAGE="item epics/e1.md 'status: active' 'stage: v1.3.0'"
NXF_REVIEW="item stories/s1.md 'status: review' 'kind: code' 'epic: e1'"

# --- next reads the release tag from origin, as merge --release's gate does. Each fixture's local
# twin (a tag only this clone has) prints the step on a tree that read local tags, and none here.

# NXF_KEPT: the command's script, run as bash -c with swarm.sh as $1 and the fixture root as $2: next
# once per step, under a heading line, as origin's tags change. .swarm/origin-tags keeps the answer
# for 300 s, by its file's time, which old sets far back where the file is there.
# shellcheck disable=SC2016 # the inner bash expands $1, $2 and its own names
NXF_KEPT='s="$1" o="$2/origin.git" k=.swarm/origin-tags
old() { [ ! -f "${k}" ] || touch -t 202001010000 "${k}"; }
run() { echo "== $1"; bash "${s}" next; echo "exit $?"; }
run "origin has no tag"
git push -q origin v1.2.0; run "v1.2.0 pushed, the kept answer fresh"
old; run "the kept answer old"
git push -q origin :refs/tags/v1.2.0; run "v1.2.0 deleted, the kept answer fresh"
old; run "the kept answer old"
git push -q origin v1.2.0; old; mv "${o}" "${o}.gone"; run "origin cannot be read"
mv "${o}.gone" "${o}"; run "origin answers again"'

# The bodies: next's and _step's Go, run as the tree's binary with the frame its swarm.sh hands it,
# never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check), so
# tests/nopy_list.txt can bar python3, awk, sed, perl and curl for them.
# SWARMDEV_HOME names a stub plugin root, whose swarm.sh answers the one read a base tree's binary asks
# for on this board with the lines its `_next-reads red` gives there (main green, no no-agent line with
# HERDR_ENV unset, the board's own folder excluded), starts no program, and fails every other call. The
# head makes that read in process and calls no swarm.sh. The real reads keep
# their own cover: their output in the fx_next_step_* fixtures above, and their deadline in
# cmd/swarm/moved_watch_next_test.go. The board has a ready one-off a.

# nxf_bin — the tree's binary, as its swarm.sh finds it under speed_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from the
# tree. A tree with no binary.sh (v0.31.2, the stage run's) has no binary: it prints nothing.
# Run in the fixture's build, which keeps the real programs.
nxf_bin() {
  local drop=()
  [[ -f "$(tree_binary_sh "${TREE}")" ]] || return 0
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}
