# shellcheck shell=bash
# diff_fixtures_conduct.sh — tests/diff_run.sh's fixtures for `swarm.sh conduct` past its start
# (internal/conduct's Start, which the binary's conduct entry runs, cmd/swarm/conduct.go): its body
# alone for tests/nopy_test.sh, a later epic set active, a board state that cannot be written, and a
# TERM that lands mid-start. diff_fixtures_start_callers.sh's fx_start_conduct, diff_fixtures_rules.sh's
# conduct fixtures and diff_fixtures_clash.sh's cover the rest. Each runs in
# diff_fixtures_start_callers.sh's callers_project, with diff_fixtures_start.sh's herdr and claude stubs.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# CONDUCT_LINE: conduct e's last stdout line, its workspace, which epic_workspace makes as `proj · e` (L).
CONDUCT_LINE="workspace proj · e (L)"

# conduct_cmd — FX_CMD: `swarm.sh conduct e`, and the calls its start makes in workspace L.
conduct_cmd() {
  FX_CMD=(bash "${TREE}/bin/swarm.sh" conduct e)
  FX_CALLS=("herdr workspace create" "herdr tab create --workspace L" "herdr agent start conduct-e" "herdr tab close L:t")
}

# The body: fx_start_conduct's start alone. A tree with bin/ported/conduct runs its binary straight as
# `conduct e`, with the frame that tree's swarm.sh hands it (oc_frame, tests/diff_fixtures_outcomes_cmd.sh)
# and swarm.sh's gh shim first on its PATH, as swarm.sh puts it, never through swarm.sh, whose own start
# runs awk, so tests/nopy_list.txt can bar python3, awk, sed, perl and the rest for it. An older tree
# runs `swarm.sh conduct e`, the bash, so only what main adds around it differs: its events.tsv line,
# which the binary's run leaves to main (the build's frame read writes a line of its own). FX_EXPECT is
# the workspace line.
fx_conduct_body() {
  local line
  callers_project ready code
  conduct_cmd
  FX_EXPECT="${CONDUCT_LINE}"
  tree_runs "${TREE}" conduct || return 0
  oc_frame "${ROOT}/conduct-frame.env" conduct
  while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/conduct-frame.env"
  rm -f "${ROOT}/conduct-frame.env"
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c 'PATH="$1:${PATH}" exec "${@:2}"' _ "${TREE}/bin/gh-shim" "$(moved_bin)" conduct e)
}

# conduct_later — callers_project's project with epic e at status: later, in its file.
conduct_later() {
  callers_project ready code
  printf '%s\n' --- "status: later" --- "" "# e" > "${P}/docs/epics/e.md"
  conduct_cmd
}

# A later epic's conductor: it starts, then e is set active in .swarm/board-state/epics/e.md, never in
# its file, and stdout says so after the workspace line.
fx_conduct_later() { conduct_later; }

# A later epic's conductor whose board state cannot be written (.swarm/board-state/epics is read-only):
# it starts all the same, e stays later, and stderr says to set it by hand, with set_fm's reason; exit 0.
# A tree's run as root, which writes there anyway, is no such case, so it says so and runs nothing.
fx_conduct_state_unwritable() {
  conduct_later
  mkdir -p "${P}/.swarm/board-state/epics"
  chmod a-w "${P}/.swarm/board-state/epics"
  if [[ -w "${P}/.swarm/board-state/epics" ]]; then FX_CMD=(echo "root writes a read-only folder: no case"); FX_CALLS=(); fi
}

# A TERM to the conductor's own process as its agent starts, as a stop of its whole tree sends one to
# each process: the binary that took swarm.sh's place, in an older tree the binary under swarm.sh, or in
# one without it the dispatch subshell that runs bash's start_conductor, the child of the top swarm.sh.
# The first logs interrupted, and swarm.sh logged the others as failed (exit 143). The herdr stub's agent
# start sends it, and a TERM to its own caller too (bash's _start-agent, or the $( ) an older bash
# start_agent ran herdr in; the binary's start is in process), waits for that caller to end, and fails.
# The placeholder tab L:t that epic_workspace made is closed all the same, by bash's EXIT trap or the
# binary's catch, and the run exits 143. The command's stderr drops bash's notice of a job a signal
# ended (`<file>: line <n>: <pid> Terminated ...`), as its pid differs on every run: main prints it for
# bash's subshell, which the TERM ends, and not for the binary's, which exits 143 itself.
# shellcheck disable=SC2016 # the stub and the inner bash expand their own
fx_conduct_term() {
  callers_project ready code
  conduct_cmd
  { printf '#!/bin/sh\nREAL=%q\n' "${ROOT}/herdr-stub"
    cat <<'STUB'
[ "$1 $2" = "agent start" ] || exec "${REAL}" "$@"
p="${PPID}" prev="" to="" below=""
while [ -n "${p}" ] && [ "${p}" -gt 1 ]; do
  case "$(ps -o args= -p "${p}")" in
    *swarm.sh" conduct e") below="${prev:-${p}}" ;;
    *" conduct e") [ -n "${to}" ] || to="${p}" ;;
  esac
  prev="${p}" p="$(ps -o ppid= -p "${p}" | tr -d ' ')"
done
[ -n "${to}" ] || to="${below}"
[ -n "${to}" ] || { echo "herdr stub: no conduct e above pid $$" >&2; exit 1; }
kill -TERM "${to}"
[ "${PPID}" = "${to}" ] || kill -TERM "${PPID}"
i=0
while kill -0 "${PPID}" 2>/dev/null && [ "${i}" -lt 300 ]; do sleep 0.1; i=$((i + 1)); done
exit 1
STUB
  } > "${ROOT}/herdr-term"
  chmod +x "${ROOT}/herdr-term"
  FX_HERDR="${ROOT}/herdr-term"
  FX_CMD=(bash -c 'exec 2> >(sed -E "/: line [0-9]+: +[0-9]+ Terminated/d" >&2); exec bash "$@"' _ "${TREE}/bin/swarm.sh" conduct e)
}
