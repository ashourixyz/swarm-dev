#!/usr/bin/env bash
# swarm_commands.sh — the one reader of the command names bin/swarm.sh runs, for the tests that check a
# name against them: doc_check_test.sh, skill_test.sh, port_names_test.sh and events_test.sh; and for
# tests/diff_run.sh, whose stage run skips the compare of a fixture whose command tree a lacks. It also has
# tree_runs, by which a fixture picks what it runs, and tree_binary_sh, by which it finds the tree's binary.sh,
# for diff_run.sh and speed_run.sh, which build the fixtures.
# Only they and diff_run_skip_test.sh, which checks it, source it. A test takes the reach of each helper it names
# (tests/port_tests_list_test.sh), so this reader in tests/test_helpers.sh, which every test sources,
# would give every test text reach.
#
# The names come from the binary's own table, through its _commands entry (cmd/swarm/commands.go). A tree
# whose bin/swarm.sh still has a dispatch(), such as the release tag a stage run starts from, is read from
# its bash.

# swarm_commands <tree> — every command <tree>'s bin/swarm.sh runs, one a line, sorted: what its binary's
# _commands prints, or swarm_commands_bash's read for a tree with a dispatch() or no bin/swarm.sh. Fails,
# with a FAIL line on stderr, when there is no binary to run or _commands fails or prints nothing.
swarm_commands() {
  local src="$1/bin/swarm.sh" bin names
  if [[ ! -f "${src}" ]] || awk '/^dispatch\(\) \{/ { d = 1 }
    END { exit !d }' "${src}"; then swarm_commands_bash "$1"; return; fi
  bin="$(swarm_commands_bin "$1")" || return 1
  names="$("${bin}" _commands)" || { echo "FAIL swarm_commands: ${bin} _commands failed" >&2; return 1; }
  [[ -n "${names}" ]] || { echo "FAIL swarm_commands: ${bin} _commands printed no command" >&2; return 1; }
  LC_ALL=C sort -u <<< "${names}"
}

# swarm_commands_bin <tree> — the binary <tree>'s swarm.sh runs. A git checkout of the source builds its
# own, as tests/diff_run.sh's build_tree_binaries does, since SWARMDEV_BIN is this checkout's and not
# that tree's. This checkout, and a tree with no .git or no Go source, takes SWARMDEV_BIN, which make test
# sets. Fails, naming SWARMDEV_BIN, when that is no executable file.
swarm_commands_bin() {
  local here; here="$(dirname "${BASH_SOURCE[0]}")/.."
  if [[ -e "$1/.git" && -f "$(tree_binary_sh "$1")" && -f "$1/go.mod" && -d "$1/cmd/swarm" ]] \
     && ! [[ -n "${SWARMDEV_BIN:-}" && "$1" -ef "${here}" ]]; then
    # shellcheck disable=SC2016 # the child bash expands $1
    env -u SWARMDEV_BIN bash -c 'source "$2" && binary_path "$1"' _ "$1" "$(tree_binary_sh "$1")"
    return
  fi
  [[ -f "${SWARMDEV_BIN:-}" && -x "${SWARMDEV_BIN}" ]] || {
    echo "FAIL swarm_commands: SWARMDEV_BIN names '${SWARMDEV_BIN:-}', which is no swarm binary to run for $1: make test sets it" >&2
    return 1
  }
  [[ "${SWARMDEV_BIN}" == */* ]] || { printf './%s\n' "${SWARMDEV_BIN}"; return; }   # never a PATH lookup, as binary_exe
  printf '%s\n' "${SWARMDEV_BIN}"
}

# swarm_commands_bash <tree> — the same list read from <tree>'s bash: dispatch's arms, the early case's
# names (version and update, which run before a project is looked for), and the name of each file under
# bin/ported/, a ported command's marker. No bin/ported/ is no marker, and neither is a dotfile there.
# Fails, with a FAIL line on stderr naming what it found empty, when dispatch's arms and the markers give
# no name (whatever the early case gives), and when the early case gives none.
swarm_commands_bash() {
  local src="$1/bin/swarm.sh" ported="$1/bin/ported" early arms marks="" f
  [[ -f "${src}" ]] || { echo "FAIL swarm_commands: there is no ${src}" >&2; return 1; }
  # shellcheck disable=SC2016 # the ${1:-} is the literal text of swarm.sh's early case
  early="$(awk '/^case "\$\{1:-\}" in$/ { e = 1; next } e && /^esac/ { exit }
    e && match($0, /^  [a-z_-]+\)/) { print substr($0, 3, RLENGTH - 3) }' "${src}")"
  arms="$(awk '/^dispatch\(\) \{/ { d = 1; next } d && /^  esac/ { exit }
    d && match($0, /^    [a-z_|-]+\)/) { a = substr($0, 5, RLENGTH - 5); gsub(/\|/, "\n", a); print a }' "${src}")"
  if [[ -d "${ported}" ]]; then
    for f in "${ported}"/*; do [[ -f "${f}" ]] && marks="${marks}${f##*/}"$'\n'; done
  fi
  if [[ -z "${arms}${marks}" ]]; then
    echo "FAIL swarm_commands: found no command in ${src}'s dispatch arms or the markers under ${ported}/" >&2
    return 1
  fi
  if [[ -z "${early}" ]]; then
    echo "FAIL swarm_commands: the early case (case \"\${1:-}\" in) of ${src} gave no command" >&2
    return 1
  fi
  printf '%s\n%s\n%s' "${arms}" "${early}" "${marks}" | grep -v '^$' | LC_ALL=C sort -u
}

# tree_binary_sh <tree> — the path of the file that defines binary_path in <tree>: bin/binary.sh, or in a tree
# from before it moved there, such as the tag a stage run or a PR's tag run starts from, bin/lib/binary.sh.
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
# comment means a tree this is true for. It is here and not in diff_run.sh because speed_run.sh builds the
# fixtures too, and sourcing diff_run.sh would start a run. Whatever builds fixtures sources this file and sets TREE_A, TREE_B,
# and NAMES_A and NAMES_B to tree_names' answer for each, once the two trees' binaries are built.
tree_runs() {
  local list="${NAMES_B}"
  [[ "$1" != "${TREE_A}" ]] || list="${NAMES_A}"
  [[ $'\n'"${list}"$'\n' == *$'\n'"$2"$'\n'* ]] || [[ -f "$1/bin/ported/$2" ]]
}
