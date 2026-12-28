#!/usr/bin/env bash
# swarm.sh — run agents in herdr panes so every one can be watched.
#
# This file finds the swarm binary for the copy of the plugin it sits in and execs it. The commands, the
# project, its settings and the usage (cmd/swarm/usage.txt) are the binary's: cmd/swarm. Only version and
# update do more here, as each must say something in a copy that has no binary yet. It starts no program
# itself: bin/lib/binary.sh starts find and go build in a git checkout, xattr on macOS, and what a fetch
# needs in an installed copy with no binary. It must run on macOS's bash 3.2.
set -euo pipefail

# The plugin's root: the folder above this file's.
case "${BASH_SOURCE[0]}" in */*) SWARM_HOME="${BASH_SOURCE[0]%/*}/.." ;; *) SWARM_HOME=.. ;; esac
SWARM_HOME="$(cd "${SWARM_HOME}" && pwd)"

# plugin_id <plugin root> — set PLUGIN, the plugin's ID in Claude Code (<plugin>@<marketplace>), and
# MARKETPLACE, the marketplace it was installed from, from <root>'s path. Claude Code installs a plugin
# at <dir>/plugins/cache/<marketplace>/<plugin>/<version>, so swarm-dev@swarm-dev-pre sits at
# plugins/cache/swarm-dev-pre/swarm-dev/<version>. Only whole path segments count: the two above
# <marketplace> must be exactly plugins, then cache, and PLUGIN_CACHED is then set. Any other path (a
# git checkout, a test's tree) leaves swarm-dev@swarm-dev and swarm-dev, and PLUGIN_CACHED empty: an
# update or a release's upgrade reads the install from Claude Code's record then (plugin.Installed in
# the update and _release-upgrade entries). It uses parameter expansion alone, as every call pays for it.
PLUGIN=swarm-dev@swarm-dev
MARKETPLACE=swarm-dev
PLUGIN_CACHED=""
plugin_id() {
  local up="${1%/*}" plugin market
  plugin="${up##*/}"; up="${up%/*}"
  market="${up##*/}"; up="${up%/*}"
  [[ -n "${plugin}" && -n "${market}" && "${up}" == */plugins/cache ]] || return 0
  PLUGIN="${plugin}@${market}"; MARKETPLACE="${market}"; PLUGIN_CACHED=1
}
plugin_id "${SWARM_HOME}"

# plugin_version — the top-level "version" string of the plugin.json on stdin, as python3's json.load
# reads it, in bash builtins alone: each process start counts in the speed job. It scans the text,
# keeping a stack of the open objects and arrays and reading each string to its closing quote, escapes
# included, so a "version" key in a nested object is never taken. With two top-level "version" keys the
# last wins, as in json.load. It exits 1 with nothing on stdout when the input is empty or not an
# object, the object never closes or has more than whitespace after it, it has no top-level "version",
# or that value is not a string. A \u escape in the value outside ASCII, or of NUL, also exits 1: bash
# 3.2's printf has no \u. It checks the brackets pair up and the escapes are JSON's, and no more of the
# grammar than that.
plugin_version() {
  local ws=$' \t\n\r' s rest c str chunk esc oct ch
  local stack="" key=0 want=0 found=0 bad ver="" closed=0
  local stop="[]\"{}[,:${ws}]"
  IFS= read -r -d '' s || true
  rest="${s#"${s%%[!"${ws}"]*}"}"
  [[ "${rest:0:1}" == "{" ]] || return 1
  while [[ -n "${rest}" ]]; do
    c="${rest:0:1}"
    case "${c}" in
      '"')
        rest="${rest:1}"; str=""; bad=0
        while :; do
          chunk="${rest%%[\"\\]*}"; str+="${chunk}"; rest="${rest:${#chunk}}"
          [[ -n "${rest}" ]] || return 1
          [[ "${rest:0:1}" == '"' ]] && { rest="${rest:1}"; break; }
          esc="${rest:1:1}"; rest="${rest:2}"
          case "${esc}" in
            '"'|"\\"|/) str+="${esc}" ;;
            b) str+=$'\b' ;;
            f) str+=$'\f' ;;
            n) str+=$'\n' ;;
            r) str+=$'\r' ;;
            t) str+=$'\t' ;;
            u)
              chunk="${rest:0:4}"; rest="${rest:4}"
              [[ "${chunk}" == [0-9a-fA-F][0-9a-fA-F][0-9a-fA-F][0-9a-fA-F] ]] || return 1
              if (( 16#${chunk} > 0 && 16#${chunk} < 128 )); then
                printf -v oct '%03o' "$((16#${chunk}))"; printf -v ch '%b' "\\0${oct}"; str+="${ch}"
              else
                bad=1
              fi ;;
            *) return 1 ;;
          esac
        done
        if [[ "${stack}" == "{" ]] && (( key )); then
          key=0; want=0
          if [[ "${str}" == version ]] && (( ! bad )); then want=1; fi
        elif (( want )); then
          want=0; ver="${str}"; found=$(( ! bad ))
        fi ;;
      '{'|'[')
        (( want )) && { want=0; found=0; }
        stack+="${c}"; key=0; [[ "${stack}" == "{" ]] && key=1
        rest="${rest:1}" ;;
      '}'|']')
        case "${stack:${#stack}-1}${c}" in '{}'|'[]') ;; *) return 1 ;; esac
        stack="${stack%?}"; key=0; rest="${rest:1}"
        [[ -n "${stack}" ]] || { closed=1; break; } ;;
      ,)
        [[ "${stack}" == "{" ]] && key=1
        rest="${rest:1}" ;;
      :|' '|$'\t'|$'\n'|$'\r')
        rest="${rest:1}" ;;
      *)
        (( want )) && { want=0; found=0; }
        # shellcheck disable=SC2295 # stop is a pattern: the characters a scalar ends at
        chunk="${rest%%${stop}*}"; rest="${rest:${#chunk}}" ;;
    esac
  done
  (( closed && found )) && [[ -z "${rest//["${ws}"]/}" ]] || return 1
  printf '%s\n' "${ver}"
}

# The binary's lib comes first: binary_ensure, below, in the version and update arms, runs before a
# project is looked for. It starts no process when sourced.
# shellcheck source=bin/lib/binary.sh
source "${SWARM_HOME}/bin/lib/binary.sh"

# Neither needs a project: they run before one is looked for. update runs in this copy's binary, as
# every other ported call does: with none, after binary_ensure's or binary_exe's line, it names the two
# claude commands to run, runs neither and exits 0. binary_ensure runs in a subshell, so the SWARMDEV_BIN
# it exports never reaches the new copy's swarm.sh version, which must fetch that copy's own binary.
case "${1:-}" in
  # version prints the installed version; then, in an installed copy with no binary, binary_ensure fetches
  # this version's binary or builds it from source; then the binary's version entry (cmd/swarm/version.go)
  # looks up the published version on the ref MARKETPLACE follows, or at SWARM_LATEST_URL, and warns when
  # it is newer. No failure is an error, so /swarm-dev:swarm still runs: with no binary, what binary_ensure
  # or binary_exe printed stays on stderr and version stops there, exit 0; a failed lookup prints nothing.
  # The binary gets no frame: there is no project yet.
  version)
    have="$(plugin_version < "${SWARM_HOME}/.claude-plugin/plugin.json")"
    echo "swarm-dev ${have}"
    binary_ensure "${SWARM_HOME}" || exit 0
    version_bin="$(binary_exe)" || exit 0
    "${version_bin}" version "${SWARM_HOME}" "${MARKETPLACE}" "${SWARM_LATEST_URL:-}"; exit ;;
  # update execs the binary's update entry (cmd/swarm/update.go) with no frame, so a TERM, HUP or INT to
  # swarm.sh reaches the binary, which stops the claude or new copy it runs. It passes the plugin ID and
  # marketplace plugin_id set, whether the copy is in the plugin cache, and SWARM_UPDATE_WAIT's raw value.
  update)
    if ! (binary_ensure "${SWARM_HOME}") || ! update_bin="$(binary_exe)"; then
      echo "warning: the plugin was not updated: this copy has no swarm binary to run the update; run claude plugin marketplace update ${MARKETPLACE}, then claude plugin update ${PLUGIN}"
      exit 0
    fi
    exec "${update_bin}" update "${PLUGIN}" "${MARKETPLACE}" "${PLUGIN_CACHED}" "${SWARM_UPDATE_WAIT:-}" ;;
esac

# no_binary — what a call exits with when there is no binary to run. wait-pr's exit 1 says a check is red,
# and dropped-lines' that base lines were dropped, so those two exit 2.
no_binary=1
case "${1:-}" in wait-pr|dropped-lines) no_binary=2 ;; esac

# An installed copy first gets its checked binary, whose one line is the call's last when it cannot.
binary_ensure "${SWARM_HOME}" || exit "${no_binary}"
bin="$(binary_exe 2>&1)" || { echo "swarm: ${bin}" >&2; exit "${no_binary}"; }

# The binary builds its own frame, the project, the board and the settings, from SWARMDEV_HOME
# (cmd/swarm/main.go's mainBuild). So every SWARMDEV_ name a caller left, such as the frame of a swarm
# binary that runs this file, goes first. Two stay: SWARMDEV_BIN, the binary a test or a make test names,
# and SWARMDEV_REPORT_BUDGET, which tests/test_helpers.sh sets for the reports.
for name in "${!SWARMDEV_@}"; do
  case "${name}" in SWARMDEV_BIN|SWARMDEV_REPORT_BUDGET) ;; *) unset "${name}" ;; esac
done
# SWARMDEV_DISPATCHED tells the binary this is the command swarm.sh was given, which events.tsv logs.
export SWARMDEV_HOME="${SWARM_HOME}" SWARMDEV_DISPATCHED=1
# merge's release upgrade (cmd/swarm/merge_tail.go) reads the install plugin_id found, and whether stdin
# and stderr are terminals, which no Go file may ask.
if [[ "${1:-}" == merge ]]; then
  export SWARMDEV_PLUGIN="${PLUGIN}" SWARMDEV_MARKETPLACE="${MARKETPLACE}" SWARMDEV_PLUGIN_CACHED="${PLUGIN_CACHED}" \
    SWARMDEV_STDIN_TTY="" SWARMDEV_STDERR_TTY=""
  [[ ! -t 0 ]] || SWARMDEV_STDIN_TTY=1
  [[ ! -t 2 ]] || SWARMDEV_STDERR_TTY=1
fi

# The exec leaves one process, so a signal to swarm.sh's pid or group reaches the binary, and its exit code
# is final. It runs as swarm.sh, the name every reader of a ps line looks for: the lead's holder check
# (internal/pidlock's LeadHolder), next's NoWaitCommand and the no-agent busy checks (internal/noagent).
exec -a swarm.sh "${bin}" "$@"
