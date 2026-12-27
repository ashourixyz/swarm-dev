# shellcheck shell=bash
# diff_fixtures_unknown.sh — swarm.sh run with a name that is no command: it prints the usage and exits 2,
# as it does with no command. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by
# a glob; its header says what a fixture sets. They are not in diff_fixtures_cmds.sh, whose
# diff_empty_project most fixture files call, so an edit there puts them all in a PR's tag run.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# usage_same <arg> — swarm.sh <arg> prints what this tree's swarm.sh prints with no command: `the usage`
# when it does, else what it printed; its stderr and exit code are the command's. fx_usage holds the text
# itself, so an allow entry for a usage line stays on that one fixture.
usage_same() {
  diff_empty_project
  # shellcheck disable=SC2016 # expanded by the bash it starts
  FX_CMD=(bash -c 'want="$(bash "$1")"; rc=0; got="$(bash "$1" "$2")" || rc=$?
    if [[ -n "${got}" && "${got}" == "${want}" ]]; then echo "the usage"; else printf "%s\n" "${got}"; fi
    exit "${rc}"' _ "${TREE}/bin/swarm.sh" "$1")
}
fx_usage_unknown() { usage_same bogus; }
fx_usage_help() { usage_same --help; }
