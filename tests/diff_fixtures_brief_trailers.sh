# shellcheck shell=bash
# diff_fixtures_brief_trailers.sh — tests/diff_run.sh's body fixture for brief_trailers
# (bin/lib/lifecycle.sh), the trailers board-pr open's commit and merge's own merge of the base end with,
# which the binary's _brief-trailers entry (cmd/swarm/brief_trailers.go, internal/brief's BriefTrailers)
# prints: commit_trailers first, then each one the project's brief names, each once. A tree with
# bin/ported/_brief-trailers runs its binary straight, with the frame set here, never through swarm.sh,
# whose own start runs awk, so tests/nopy_list.txt can bar awk and grep for it. An older tree runs its own
# bash brief_trailers, with the same setting and brief. Once the entry is on main every base has the
# marker, so that side runs only on the PR that ported it and against an older tag. diff_run.sh sources
# this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# BRIEF_TRAILERS_CONFIG: commit_trailers, two with blanks around each, the second one the brief has too.
BRIEF_TRAILERS_CONFIG='Signed-off-by: C <c@example.com> ;  Co-Authored-By: A B <a@example.com>'

# BRIEF_TRAILERS_OLD: the sed program that prints an older lifecycle.sh's config_trailers, one line or
# many, and the brief_trailers right after it.
BRIEF_TRAILERS_OLD='/^config_trailers() {/,/^brief_trailers() {/{/^brief_trailers/!p;}
/^brief_trailers() {/,/^}/p'

# The body: a brief with a trailer the setting has, one quoted and one backticked in a sentence, two on
# one line, a placeholder and a name with a colon. FX_EXPECT is the backticked one's line.
fx_brief_trailers_body() {
  local p
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  # shellcheck disable=SC2016 # the backticks are the brief's own
  printf '%s\n' '# Brief' 'Co-Authored-By: A B <a@example.com>' \
    'End each commit with "Co-Authored-By: Quoted Bot <quoted@example.com>" and the footer.' \
    'A merge carries `Reviewed-by: Ticked Bot <ticked@example.com>` too.' \
    'Both: Acked-by: One <one@example.com>, Acked-by: Two <two@example.com>.' \
    'Never the template Co-Authored-By: <who> <email>, nor Acked-by: Team: Bot <team@example.com>.' \
    > "${p}/.claude/swarm/brief.md"
  FX_EXPECT='Reviewed-by: Ticked Bot <ticked@example.com>'
  if tree_runs "${TREE}" _brief-trailers; then
    FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs"
      "SWARMDEV_PROJECT_BRIEF=${p}/.claude/swarm/brief.md" "SWARMDEV_CFG_commit_trailers=${BRIEF_TRAILERS_CONFIG}")
    FX_CMD=("$(reader_plugin_bin)" _brief-trailers)
    return 0
  fi
  # The two functions alone, as lifecycle.sh's top level reads every setting. The globals are
  # bin/swarm.sh's: an older config_trailers is bash, or runs the binary's `_rule config-trailers`,
  # which binary_run hands the frame.
  # shellcheck disable=SC2016 # the inner bash expands its own names
  FX_CMD=(bash -c 'set -euo pipefail
SWARM_HOME="$1" PROJECT_DIR="$2" BOARD="$2/docs" PROJECT_BRIEF="$2/.claude/swarm/brief.md"
die() { echo "swarm: $*" >&2; exit 1; }; DIE_FILE=""; DIE_LEVEL=-1; board_rel() { echo docs/; }; BOARD_IN_REPO=1
CONFIG_KEYS=commit_trailers CFG_commit_trailers="$3" SRC_commit_trailers=config
source "$5"
eval "$(sed -n "$4" "$1/bin/lib/lifecycle.sh")"
brief_trailers' _ "${TREE}" "${p}" "${BRIEF_TRAILERS_CONFIG}" "${BRIEF_TRAILERS_OLD}" "$(tree_binary_sh "${TREE}")")
}
