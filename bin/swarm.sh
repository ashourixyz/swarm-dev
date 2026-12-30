#!/usr/bin/env bash
# swarm.sh — run agents in herdr panes so every one can be watched.
#
# It finds the swarm binary of the plugin copy it sits in and execs it: the commands, the project and the settings
# are the binary's (cmd/swarm). It cannot be Go, as an installed copy has no binary until bin/binary.sh fetches one,
# and version and update must say something without one. An older version's binary runs a new copy's `swarm.sh
# version` and `swarm.sh upgrade`, so both keep their arguments, output and exit codes. It runs on bash 3.2.
set -euo pipefail

case "${BASH_SOURCE[0]}" in */*) SWARM_HOME="${BASH_SOURCE[0]%/*}/.." ;; *) SWARM_HOME=.. ;; esac
SWARM_HOME="$(cd "${SWARM_HOME}" && pwd)"

# plugin_id <root>: the install its path names, as Claude Code puts one at plugins/cache/<marketplace>/<plugin>/<version>.
# For any other path the binary reads the install from Claude Code's record.
PLUGIN=swarm-dev@swarm-dev MARKETPLACE=swarm-dev PLUGIN_CACHED=""
plugin_id() {
  [[ "$1" =~ /plugins/cache/([^/]+)/([^/]+)/[^/]+$ ]] || return 0
  MARKETPLACE="${BASH_REMATCH[1]}" PLUGIN="${BASH_REMATCH[2]}@${BASH_REMATCH[1]}" PLUGIN_CACHED=1
}
plugin_id "${SWARM_HOME}"

# plugin_version: the version in the plugin.json on stdin, for the layout this repo ships: a top-level string before
# any nested object, the one "version" in the file, and no backslash, which could spell a second. Else it fails.
plugin_version() {
  local text re='^[[:space:]]*\{[^{}]*"version"[[:space:]]*:[[:space:]]*"([^"]+)"[[:space:]]*(,.*)?\}[[:space:]]*$'
  IFS= read -r -d '' text || true
  [[ "${text}" =~ ${re} && "${text}" != *\\* && "${text#*\"version\"}" != *'"version"'* ]] || return 1   # loose-match: ok a fixed regex
  printf '%s\n' "${BASH_REMATCH[1]}"
}

# shellcheck source=bin/binary.sh
source "${SWARM_HOME}/bin/binary.sh"

# no_binary [<why>]: ends a call with no binary to run. wait-pr's and dropped-lines' own exit 1 is an answer.
no_binary() {
  local say="${1:+swarm: $1}" code=1
  case "${command}" in version|update) say="${1:-}" code=0 ;; wait-pr|dropped-lines) code=2 ;; esac
  [[ -z "${say}" ]] || echo "${say}" >&2
  [[ "${command}" != update ]] || echo "warning: the plugin was not updated: this copy has no swarm binary to run the update; run claude plugin marketplace update ${MARKETPLACE}, then claude plugin update ${PLUGIN}"
  exit "${code}"
}

command="${1:-}" named="${SWARMDEV_BIN+set}"
if [[ "${command}" == version ]]; then have="$(plugin_version < "${SWARM_HOME}/.claude-plugin/plugin.json")"; echo "swarm-dev ${have}"; fi
binary_ensure "${SWARM_HOME}" || no_binary
bin="$(binary_exe 2>&1)" || no_binary "${bin}"
case "${command}" in
  version) exec "${bin}" version "${SWARM_HOME}" "${MARKETPLACE}" "${SWARM_LATEST_URL:-}" ;;
  update) [[ -n "${named}" ]] || unset SWARMDEV_BIN   # the new copy's swarm.sh version must fetch its own
    exec "${bin}" update "${PLUGIN}" "${MARKETPLACE}" "${PLUGIN_CACHED}" "${SWARM_UPDATE_WAIT:-}" ;;
esac

# The binary builds its own frame, so every SWARMDEV_ name a caller left goes, but the two a test sets.
for name in "${!SWARMDEV_@}"; do
  case "${name}" in SWARMDEV_BIN|SWARMDEV_REPORT_BUDGET) ;; *) unset "${name}" ;; esac
done
export SWARMDEV_HOME="${SWARM_HOME}" SWARMDEV_DISPATCHED=1   # DISPATCHED: events.tsv logs this command
if [[ "${command}" == merge ]]; then   # for its release upgrade: no Go file may ask whether a file is a terminal
  export SWARMDEV_PLUGIN="${PLUGIN}" SWARMDEV_MARKETPLACE="${MARKETPLACE}" SWARMDEV_PLUGIN_CACHED="${PLUGIN_CACHED}" SWARMDEV_STDIN_TTY="" SWARMDEV_STDERR_TTY=""
  [[ ! -t 0 ]] || SWARMDEV_STDIN_TTY=1
  [[ ! -t 2 ]] || SWARMDEV_STDERR_TTY=1
fi
# In place, so a signal to swarm.sh reaches the binary and its exit code is final. ps readers look for swarm.sh.
exec -a swarm.sh "${bin}" "$@"
