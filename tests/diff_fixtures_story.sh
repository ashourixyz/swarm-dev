# shellcheck shell=bash
# diff_fixtures_story.sh — tests/speed_run.sh's fixtures for `swarm.sh story <slug>` (build_story,
# bin/lib/build.sh) on its stacked and goal paths: a story stacked on two parents with one left out on a
# conflict, stacked on one parent cleanly, one whose parent has no open PR, goal = 3, and a stacked start
# whose first try fails retryably. the plain start is covered elsewhere, and
# this file does not repeat it. A base and a head that port story must print the same lines,
# exit the same way, write the same files (the brief, the .goal.md file, events.tsv's lines and the
# board's state) and make the same gh and herdr calls. The stacked fixtures run in callers_project's
# project with diff_fixtures_start.sh's herdr and claude stubs; the goal ones in diff_fixtures_goal.sh's
# goal_project. `_brief` never shows the stack lines (bin/swarm.sh's _brief arm), so these run story.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# STORY_PR: the PR URLs gh gives the parents' open PRs, one per parent after a slash.
STORY_PR=https://github.com/o/proj/pull

# story_parent <p> <file> <text> [open] — story p of epic e on the board in review, its branch story/p
# on origin one commit past main writing <text> to <file>; with open, gh's pr list for story/p on
# origin gives ${STORY_PR}/<p>, as the binary's _reader parent-branch asks it. With no open, gh has no
# answer for it, so the parent has no open PR. The board file is committed by story_scene.
story_parent() {
  local up="${ROOT}/up"
  printf '%s\n' --- "status: review" "kind: code" "epic: e" --- "" "# $1" > "${P}/docs/stories/$1.md"
  [[ -d "${up}" ]] || callers_git clone -q "${ROOT}/origin.git" "${up}" 2>/dev/null
  callers_git -C "${up}" checkout -q -b "story/$1" origin/main
  printf '%s\n' "$3" > "${up}/$2"
  callers_git -C "${up}" add "$2"
  callers_git -C "${up}" commit -qm "$1"
  callers_git -C "${up}" push -q origin "story/$1" 2>/dev/null
  [[ -z "${4:-}" ]] || echo "pr list -R ${ROOT}/origin.git --head story/$1 --state open|${STORY_PR}/$1" >> "${ROOT}/gh"
}

# story_scene <parents> — callers_project's ready code story s, with depends_on: [<parents>] (a
# comma-separated list), committed and pushed to main with the parents' board files, which
# story_parent writes first. The command is `swarm.sh story s`, with a git identity of its own: with
# no config git guesses one from the host on macOS and refuses stack_start's merge on Linux.
story_scene() {
  printf '%s\n' --- "status: ready" "kind: code" "epic: e" "env: [FX_TOKEN]" "touches: [a.sh]" "depends_on: [$1]" --- \
    "" "# s" "" "**Done when:**" "- s holds" > "${P}/docs/stories/s.md"
  callers_git -C "${P}" add -A
  callers_git -C "${P}" commit -qm board
  callers_git -C "${P}" push -q origin main 2>/dev/null
  FX_ENV+=(GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" story s)
}

# story_one — the scene where s is stacked on p alone, which has an open PR: s starts on story/p.
story_one() {
  callers_project ready code
  story_parent p p.txt p open
  story_scene p
}

# Stacked on one parent cleanly: exit 0, `stacked s ok (on p)`, and the brief's stacked lines with no
# left-out one.
fx_story_stacked_one() {
  story_one
  FX_CALLS=("gh pr list -R <root>/origin.git --head story/p" "herdr agent start s" "herdr agent prompt")
}
