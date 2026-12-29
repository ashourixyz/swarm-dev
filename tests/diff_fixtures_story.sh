# shellcheck shell=bash
# diff_fixtures_story.sh — tests/diff_run.sh's fixtures for `swarm.sh story <slug>` (build_story,
# bin/lib/build.sh) on its stacked and goal paths: a story stacked on two parents with one left out on a
# conflict, stacked on one parent cleanly, one whose parent has no open PR, goal = 3, and a stacked start
# whose first try fails retryably. tests/diff_fixtures_start_callers.sh's fx_start_story has the plain
# start, which this file does not repeat. A base and a head that port story must print the same lines,
# exit the same way, write the same files (the brief, the .goal.md file, events.tsv's lines and the
# board's state) and make the same gh and herdr calls. The stacked fixtures run in callers_project's
# project with diff_fixtures_start.sh's herdr and claude stubs; the goal ones in diff_fixtures_goal.sh's
# goal_project. `_brief` never shows the stack lines (bin/swarm.sh's _brief arm), so these run story.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# story_left — the scene where s is stacked on p and q, whose branches both write a.txt: s starts on
# story/p, the merge of story/q conflicts and is aborted, so q is left out. The brief names the left-out
# q and both PRs, and events.tsv has `stacked s ok (on p; left q: conflicts with p in a.txt)`.
story_left() {
  callers_project ready code
  story_parent p a.txt p open; story_parent q a.txt q open
  story_scene "p, q"
}

# story_one — the scene where s is stacked on p alone, which has an open PR: s starts on story/p.
story_one() {
  callers_project ready code
  story_parent p p.txt p open
  story_scene p
}

# Stacked on two parents, q left out on its conflict with p: exit 0, the builder started on story/p.
fx_story_stacked_left() {
  story_left
  FX_CALLS=("gh pr list -R <root>/origin.git --head story/p" "gh pr list -R <root>/origin.git --head story/q"
    "herdr agent start s" "herdr agent prompt")
}

# Stacked on one parent cleanly: exit 0, `stacked s ok (on p)`, and the brief's stacked lines with no
# left-out one.
fx_story_stacked_one() {
  story_one
  FX_CALLS=("gh pr list -R <root>/origin.git --head story/p" "herdr agent start s" "herdr agent prompt")
}

# The parent p has no open PR: s is blocked again (its board state), nothing is made (no worktree, no
# brief, no agent), and the command exits 1 with the line saying so, which events.tsv's story line ends.
fx_story_no_pr_parent() {
  callers_project ready code
  story_parent p p.txt p
  story_scene p
  FX_CALLS=("gh pr list -R <root>/origin.git --head story/p")
}

# Stacked on p, the first pane's shell never prints the marker: the try fails retryably, so a story
# event ending (try 1 of 3) and a second `stacked s ok (on p)` follow, as the same worktree still sits
# on p, and the fresh pane of the second try takes it: exit 0.
fx_story_stacked_retry() {
  story_one
  echo 1 > "${H}/mark-fail"
  FX_CALLS=("herdr pane wait-output" "herdr pane close w:1" "herdr agent start s" "herdr agent prompt")
}

# goal = 3: the .goal.md file beside the brief holds the condition, its turn bound `stop after 3 more
# turns`, and the /goal sets: exit 0.
fx_story_goal() { goal_project set; echo "goal = 3" > "${ROOT}/proj/.claude/swarm/config"; }

# story_body <arg>... — the body's command: a tree with bin/ported/story runs its binary directly as
# `story <arg>...`, with the frame bash's binary_run hands it and the tree's bin/gh-shim first on PATH,
# before diff_run.sh's shims, as swarm.sh puts it. It never runs through swarm.sh, whose own start runs
# awk, so tests/nopy_list.txt can bar python3, awk, sed and perl for it. The frame comes from the
# tree's swarm.sh story run in the build, from FX_CWD with FX_ENV, with SWARMDEV_BIN a wrapper that
# writes its environment for `story` and runs the tree's binary for every other entry: the SWARMDEV_
# frame (its die and fields files empty, as at a nested level, less SWARMDEV_DISPATCHED) and the gh shim's SWARM_GH_ settings.
# That run's .swarm/ (bash main's events.tsv line, and the folder itself in a fresh project, which lets the
# gh shim log) is put back as it was, so the command starts on the project the build made.
# An older tree runs `swarm.sh story <arg>...`, the bash, then drops bash main's events.tsv line, its last
# (and the file, left empty where it had none): swarm.sh logs story's outcome, and the binary run
# straight never does. So stdout, stderr, exit, files and calls are all compared, on this tree and on the one
# that ports story, with events.tsv holding the lines story itself wrote.
# shellcheck disable=SC2016 # the wrapper's and the inner bash's own shells expand their variables
story_body() {
  local wrap="${ROOT}/story-frame" out="${ROOT}/story-frame.env" sw="${FX_CWD:?story_body needs FX_CWD}/.swarm" kept="${ROOT}/story-frame.swarm" bin line
  if ! tree_runs "${TREE}" story; then
    FX_CMD=(bash -c 'ev=$1; shift; had=; t="$(printf "\t")"; [ -e "${ev}" ] && had=1; bash "$@"; rc=$?
      case "$(tail -n 1 "${ev}" 2>/dev/null)" in
        *"${t}story${t}${!#}${t}"*) sed "\$d" "${ev}" > "${ev}.tmp" && mv "${ev}.tmp" "${ev}"
          [ -s "${ev}" ] || [ -n "${had}" ] || rm -f "${ev}" ;;
      esac
      exit "${rc}"' _ "${sw}/events.tsv" "${TREE}/bin/swarm.sh" story "$@")
    return 0
  fi
  bin="$(moved_bin)"
  printf '%s\n' '#!/bin/sh' '[ "$1" = story ] || exec "${STORY_FRAME_REAL}" "$@"' 'env > "${STORY_FRAME_OUT}"' > "${wrap}"
  chmod +x "${wrap}"
  rm -rf "${kept}"; [[ ! -e "${sw}" ]] || cp -Rp "${sw}" "${kept}"
  (cd "${FX_CWD:-${ROOT}}" && env -i HOME="${HOME}" TMPDIR="${ROOT}" CLAUDE_CONFIG_DIR="${ROOT}/claude-config" \
    HERDR_BIN_PATH="${FX_HERDR}" "${FX_ENV[@]}" SWARMDEV_BIN="${wrap}" STORY_FRAME_REAL="${bin}" STORY_FRAME_OUT="${out}" \
    bash "${TREE}/bin/swarm.sh" story "$@") > /dev/null 2>&1 || true
  rm -rf "${sw}"; [[ ! -e "${kept}" ]] || mv "${kept}" "${sw}"
  rm -f "${wrap}"
  [[ -s "${out}" ]] || { echo "story body: ${TREE}/bin/swarm.sh story $* never ran the binary's story" >&2; return 1; }
  while IFS= read -r line; do FX_ENV+=("${line}"); done < <(grep -E '^(SWARMDEV_|SWARM_GH_)' "${out}" \
    | grep -vE '^SWARMDEV_(BIN|DIE_FILE|FIELDS_FILE|DISPATCHED)='; printf '%s\n' SWARMDEV_DIE_FILE= SWARMDEV_FIELDS_FILE=)
  rm -f "${out}"
  FX_CMD=(bash -c 'PATH="$1:${PATH}"; b=$2; shift 2; exec "${b}" story "$@"' _ "${TREE}/bin/gh-shim" "${bin}" "$@")
}

# The body of fx_story_stacked_left: q left out, through the binary on a tree that ports story.
fx_story_stacked_body() { fx_story_stacked_left; story_body s; }

# The body of fx_story_goal: goal = 3, through the binary on a tree that ports story.
fx_story_goal_body() { fx_story_goal; story_body gl1; FX_EXPECT="gl1 w:1 claude:opus:high"; }
