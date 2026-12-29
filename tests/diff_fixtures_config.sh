# shellcheck shell=bash
# diff_fixtures_config.sh — tests/diff_run.sh's fixtures for `swarm.sh config`. fx_config_show runs it
# the way a user does, for two projects: one whose repos_dir is relative and one with it unset. Each run
# prints every setting with its source, the settings table, each one key, and a key that is none, with
# the exit status of each. A base tree prints these from bash; a head tree whose bin/ported/config marker
# is there prints them from the binary's config entry, and both must print the same bytes.
# fx_config_body runs that entry alone, for tests/nopy_list.txt: the tree's binary, straight, with the
# SWARMDEV_ frame set here and never through swarm.sh, printing its merge line, which FX_EXPECT names.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# config_project <name> <config line>... — a git repo at ${ROOT}/<name> with those lines in its config.
config_project() {
  local dir="${ROOT}/$1"; shift
  mkdir -p "${dir}/.claude/swarm" "${dir}/.swarm"
  git -C "${dir}" init -q
  printf '%s\n' "$@" > "${dir}/.claude/swarm/config"
}

# config_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
config_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# config_runs — what the command runs in each project: the swarm.sh call, its output and its status.
# shellcheck disable=SC2016 # the inner bash expands $1 and $2
CONFIG_RUNS='
for dir in "$2/rel" "$2/unset"; do
  cd "${dir}" || exit 1
  for args in "" "--table" "project" "board_dir" "repos_dir" "nokey"; do
    echo "== ${dir##*/}: config ${args}"
    bash "$1" config ${args} 2>&1
    echo "exit=$?"
  done
done
exit 0
'

# Both projects with a board_dir and repos_dir the config sets (relative, which bash resolves against the
# project) and with neither, so the entry prints the resolved paths the frame hands it.
fx_config_show() {
  config_project rel "board_dir = board" "repos_dir = repos" "merge = agent" "stall_minutes = 45"
  mkdir -p "${ROOT}/rel/board"
  config_project unset
  FX_CWD="${ROOT}"
  FX_CMD=(bash -c "${CONFIG_RUNS}" _ "${TREE}/bin/swarm.sh" "${ROOT}")
}

# The entry alone: on a tree with bin/ported/config the command fails when the entry exits non-zero or
# prints nothing, and prints its merge line alone; a tree with no marker prints that line itself.
# shellcheck disable=SC2016 # the inner bash expands $1 to $4
fx_config_body() {
  config_project body "merge = agent"
  FX_CWD="${ROOT}/body"
  FX_EXPECT="merge = agent    (config)"
  if tree_runs "${TREE}" config; then
    local bin; bin="$(config_bin)"
    FX_CMD=(bash -c 'out="$(env -i PATH="$PATH" SWARMDEV_HOME="$1" SWARMDEV_PROJECT="$2" SWARMDEV_BOARD="$2/docs" \
      SWARMDEV_CFG_board_dir="$2/docs" SWARMDEV_SRC_board_dir=default SWARMDEV_CFG_repos_dir="$2/.." SWARMDEV_SRC_repos_dir=default \
      SWARMDEV_CFG_merge=agent SWARMDEV_SRC_merge=config "${@:3}" 2> /dev/null)" || exit 1
      while IFS= read -r l; do [[ "${l}" != "merge = "* ]] || printf "%s\n" "${l}"; done <<< "${out}"' _ "${TREE}" "${ROOT}/body" "${bin}" config)
  else
    FX_CMD=(printf '%s\n' "${FX_EXPECT}")
  fi
}
