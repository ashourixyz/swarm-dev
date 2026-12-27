#!/usr/bin/env bash
# swarm_commands.sh — the one reader of the command names bin/swarm.sh runs, for the tests that check a
# name against them: doc_check_test.sh, skill_test.sh, port_names_test.sh and events_test.sh; and for
# tests/diff_run.sh, whose stage run skips the compare of a fixture whose command tree a lacks. Only they
# and diff_run_skip_test.sh, which checks it, source it. A test takes the reach of each helper it names
# (tests/port_tests_list_test.sh), so this reader in tests/test_helpers.sh, which every test sources,
# would give every test text reach.
#
# The names come from the binary's own table, through its _commands entry (cmd/swarm/commands.go). A tree
# from before that entry, such as the release tag a stage run starts from, is read from its bash.

# COMMANDS_STILL_BASH: dispatch's arms the binary has no entry for, so _commands cannot name them. A PR
# that drops an arm drops its name here, and the last one takes the list with it. diff_run_skip_test.sh
# fails when this and _commands together differ from what this checkout's bash and markers give.
COMMANDS_STILL_BASH="_api-stopped _board-rel _close-idle-start _epic-planned _lead-reads _lead-starts _mtime _name _next-reads _pane _record-incident _restack-children _target _trusted"

# swarm_commands <tree> — every command <tree>'s bin/swarm.sh runs, one a line, sorted. For a tree whose
# binary has _commands (its marker, bin/ported/_commands), that is what _commands prints and
# COMMANDS_STILL_BASH; for any other, swarm_commands_bash's read. Fails, with a FAIL line on stderr, when
# there is no binary to run or _commands fails or prints nothing.
swarm_commands() {
  local bin names
  [[ -f "$1/bin/ported/_commands" ]] || { swarm_commands_bash "$1"; return; }
  bin="$(swarm_commands_bin "$1")" || return 1
  names="$("${bin}" _commands)" || { echo "FAIL swarm_commands: ${bin} _commands failed" >&2; return 1; }
  [[ -n "${names}" ]] || { echo "FAIL swarm_commands: ${bin} _commands printed no command" >&2; return 1; }
  { printf '%s\n' "${names}"; tr ' ' '\n' <<< "${COMMANDS_STILL_BASH}"; } | LC_ALL=C sort -u
}

# swarm_commands_bin <tree> — the binary <tree>'s swarm.sh runs. A git checkout of the source builds its
# own, as tests/diff_run.sh's build_tree_binaries does, since SWARMDEV_BIN is this checkout's and not
# that tree's. This checkout, and a tree with no .git or no Go source, takes SWARMDEV_BIN, which make test
# sets. Fails, naming SWARMDEV_BIN, when that is no executable file.
swarm_commands_bin() {
  local here; here="$(dirname "${BASH_SOURCE[0]}")/.."
  if [[ -e "$1/.git" && -f "$1/bin/lib/binary.sh" && -f "$1/go.mod" && -d "$1/cmd/swarm" ]] \
     && ! [[ -n "${SWARMDEV_BIN:-}" && "$1" -ef "${here}" ]]; then
    # shellcheck disable=SC2016 # the child bash expands $1
    env -u SWARMDEV_BIN bash -c 'source "$1/bin/lib/binary.sh" && binary_path "$1"' _ "$1"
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
