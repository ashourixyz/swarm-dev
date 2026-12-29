# shellcheck shell=bash
# diff_fixtures_protected.sh — tests/diff_run.sh's fixture for the binary's protected-path forms of
# _reader (cmd/swarm/reader_protected.go): protected, own-repo, own-dir and unlifted, which bash's
# protected_paths, own_repo, own_unknown and protected_unlifted run. What they decide through swarm.sh
# is diff_fixtures_grants.sh's and diff_fixtures_merge_readers.sh's to compare. fx_reader_protected_body
# runs the four forms alone, for tests/nopy_list.txt: on the tree's binary, straight, with the
# SWARMDEV_ frame set here and never through swarm.sh, whose own start runs awk (bin/swarm.sh's
# SWARM_SLEEP_SCALE check). diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh,
# by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# protected_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make
# test's SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from
# the tree. Run in the fixture's build, which keeps the real programs.
# shellcheck disable=SC2016 # the inner bash expands $1
protected_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# PROTECTED_BODY: the forms on the binary in $1, each answer checked against what the form must give,
# with builtins alone: the plugin's own repo (plugin-repo, from the tree's plugin.json) holds an
# every-repo path and an own-repo one in any case and lets bin/x.sh go; own-repo calls it the plugin's;
# merge_protected = code keeps .claude-plugin/ and lifts internal/merge/; own-dir keeps the own-repo
# path in any case; own-dir --list prints a list. It exits 1 at the first form that fails or answers
# otherwise, and its streams go nowhere.
# shellcheck disable=SC2016 # the inner bash expands $1 and the rest
PROTECTED_BODY='b="$1"; printf -v nl "\n"
own="$("$b" _reader plugin-repo 2> /dev/null)" && [[ -n "${own}" ]] || exit 1
out="$("$b" _reader protected "${own}" any-case 2> /dev/null <<< "Hooks/x.sh${nl}Internal/Merge/x.go${nl}bin/x.sh")" || exit 1
[[ "${out}" == "Hooks/x.sh${nl}Internal/Merge/x.go" ]] || exit 1
"$b" _reader own-repo "${own}" 2> /dev/null || exit 1
out="$("$b" _reader unlifted 2> /dev/null <<< "internal/merge/x.go${nl}.claude-plugin/plugin.json")" || exit 1
[[ "${out}" == .claude-plugin/plugin.json ]] || exit 1
out="$("$b" _reader own-dir 2> /dev/null <<< "Internal/Guard/x.go${nl}hooks/x.sh")" || exit 1
[[ "${out}" == Internal/Guard/x.go ]] || exit 1
out="$("$b" _reader own-dir --list 2> /dev/null)" && [[ -n "${out}" ]]'

# The body: the four forms, run as the tree's binary with the frame set here, and merge_protected =
# code handed over as binary_run hands a setting. A tree with no cmd/swarm/reader_protected.go runs
# nothing, so both trees match and the run shows only whether a form starts a program it must not.
fx_reader_protected_body() {
  local p
  diff_empty_project
  if [[ ! -f "${TREE}/cmd/swarm/reader_protected.go" ]]; then FX_CMD=(true); return 0; fi
  p="$(cd "${ROOT}/proj" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs"
    "SWARMDEV_CFG_merge_protected=code" "SWARMDEV_SRC_merge_protected=config")
  FX_CMD=(bash -c "${PROTECTED_BODY}" _ "$(protected_bin)")
}
