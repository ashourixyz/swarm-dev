#!/usr/bin/env bash
# swarm_commands.sh — the one reader of the command names bin/swarm.sh runs, for the tests that check a
# name against them: doc_check_test.sh, skill_test.sh, port_names_test.sh and events_test.sh. It also has
# tree_runs, by which a fixture picks what it runs, and tree_binary_sh, by which it finds the tree's binary.sh,
# for diff_run.sh and speed_run.sh, which build the fixtures.
# Only they and diff_run_skip_test.sh, which checks it, source it.
#
# The names come from the binary's own table, through its _commands entry (cmd/swarm/commands.go). A tree
# whose bin/swarm.sh still has a dispatch(), such as the release tag a stage run starts from, is read from
# its bash.

# swarm_commands — every command this checkout's bin/swarm.sh runs, one a line, sorted: what the _commands
# entry (cmd/swarm/commands.go) of SWARMDEV_BIN, the binary make test builds of it, prints. A caller names
# the checkout as an argument, which is not read. Fails, with a FAIL line on stderr, when SWARMDEV_BIN is
# no executable file, or _commands fails or prints nothing.
swarm_commands() {
  local bin="${SWARMDEV_BIN:-}" names
  [[ -f "${bin}" && -x "${bin}" ]] || {
    echo "FAIL swarm_commands: SWARMDEV_BIN names '${bin}', which is no swarm binary to run: make test sets it" >&2
    return 1
  }
  [[ "${bin}" == */* ]] || bin="./${bin}"   # never a PATH lookup, as binary_exe
  names="$("${bin}" _commands)" || { echo "FAIL swarm_commands: ${bin} _commands failed" >&2; return 1; }
  [[ -n "${names}" ]] || { echo "FAIL swarm_commands: ${bin} _commands printed no command" >&2; return 1; }
  LC_ALL=C sort -u <<< "${names}"
}

# tree_binary_sh <tree> — the path of the file that defines binary_path in <tree>: bin/binary.sh, or in a tree
# from before it moved there, such as an old tag a speed run by hand names, bin/lib/binary.sh.
# It prints that second path for a tree with neither, so a caller that must tell checks the file is there.
tree_binary_sh() {
  if [[ -f "$1/bin/binary.sh" ]]; then printf '%s\n' "$1/bin/binary.sh"; else printf '%s\n' "$1/bin/lib/binary.sh"; fi
}

# tree_names <tree> — each name the tree's binary runs, one a line, as its _commands entry prints them. The
# binary is the one a body fixture runs (nxf_bin): the tree's own for a git checkout, else SWARMDEV_BIN's
# when it is set. It prints nothing for a tree with no binary or one from before _commands, whose markers
# tree_runs reads. A tree whose source has _commands and gives no name stops the run, exit 2: read as a tree
# that runs nothing, each body fixture would run nothing on it and could still compare the same.
tree_names() {
  local bin="" list="" drop=()
  [[ ! -e "$1/.git" ]] || drop=(-u SWARMDEV_BIN)
  if [[ -f "$(tree_binary_sh "$1")" ]]; then
    # shellcheck disable=SC2016 # the child bash expands $1
    bin="$(env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "$1" "$(tree_binary_sh "$1")" 2>/dev/null)" || bin=""
  fi
  [[ -z "${bin}" || "${bin}" == */* ]] || bin="./${bin}"   # never a PATH lookup, as binary_exe
  [[ -z "${bin}" ]] || list="$("${bin}" _commands 2>/dev/null)" || list=""
  [[ -n "${list}" || ! -f "$1/cmd/swarm/commands.go" ]] || { echo "BUILD-FAIL tree $1: its binary's _commands gave no name" >&2; exit 2; }
  printf '%s\n' "${list}"
}

# tree_runs <tree> <name> — whether <tree>, TREE_A or TREE_B, runs <name> in its binary: the binary lists it in
# _commands, or the tree has its marker, bin/ported/<name>, as a tree from before _commands does. A fixture
# (tests/diff_fixtures_*.sh) picks what it runs by it, and "a tree with bin/ported/<name>" in a fixture's
# comment means a tree this is true for. Whatever builds fixtures sources this file and sets TREE_A, TREE_B,
# and NAMES_A and NAMES_B to tree_names' answer for each, once the two trees' binaries are built.
tree_runs() {
  local list="${NAMES_B}"
  [[ "$1" != "${TREE_A}" ]] || list="${NAMES_A}"
  [[ $'\n'"${list}"$'\n' == *$'\n'"$2"$'\n'* ]] || [[ -f "$1/bin/ported/$2" ]]
}
