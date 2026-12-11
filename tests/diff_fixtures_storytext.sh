# shellcheck shell=bash
# diff_fixtures_storytext.sh — tests/diff_run.sh's fixture for story_text (bin/lib/agents.sh): a story's
# file on the board or, once a merge deleted it, its last version in the board's git history. outcomes,
# dataset, flow_sections and the step-up brief read stories through it. A tree with
# bin/ported/_story-text has the binary's _story-text entry (internal/storytext); an older one has the
# bash. It makes no gh or herdr call, so FX_CALLS names none. diff_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The body: story_text on a story on the board (on-board), then on one a merge deleted (merged),
# whose last version holds the FX_EXPECT line. On a tree with the marker it runs the tree's binary
# directly, with the frame set here, never through swarm.sh, whose own start runs awk, so
# tests/nopy_list.txt can bar awk, sed and perl for it. On a tree without the marker it runs that
# tree's own bash story_text, taken from its bin/lib/agents.sh with sed, with BOARD set as swarm.sh
# sets it. reader_plugin_bin (diff_fixtures_plugin.sh) finds the tree's binary.
fx_storytext_body() {
  local p
  diff_gate_git_env
  git init -q -b main "${ROOT}/proj"
  p="$(cd "${ROOT}/proj" && pwd -P)"
  mkdir -p "${p}/docs/stories"
  printf '# the board\n' > "${p}/docs/stories/README.md"
  printf -- '---\nkind: code\n---\n\n# on the board\r\n' > "${p}/docs/stories/on-board.md"
  printf -- '---\nkind: code\nrepo: svc\n---\n\n# a merged story\n\n' > "${p}/docs/stories/merged.md"
  git -C "${p}" add -A
  git -C "${p}" commit -q -m board
  git -C "${p}" checkout -q -b story/merged
  git -C "${p}" rm -q docs/stories/merged.md
  git -C "${p}" commit -q -m "the story is done"
  git -C "${p}" checkout -q main
  git -C "${p}" merge -q --no-ff -m "Merge story/merged" story/merged
  FX_CWD="${p}"
  FX_EXPECT="# a merged story"
  if [[ -f "${TREE}/bin/ported/_story-text" ]]; then
    FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs")
    # shellcheck disable=SC2016 # the inner bash expands $1
    FX_CMD=(bash -c '"$1" _story-text on-board && "$1" _story-text merged' _ "$(reader_plugin_bin)")
  else
    # shellcheck disable=SC2016 # the inner bash expands $1, $2 and BOARD
    FX_CMD=(bash -c 'BOARD="$2"; eval "$(sed -n "/^story_text() /,/^}/p" "$1/bin/lib/agents.sh")" &&
      story_text on-board && story_text merged' _ "${TREE}" "${p}/docs")
  fi
}
