#!/usr/bin/env bash
# swarm_commands.sh — the bash tests' reader of the command names bin/swarm.sh runs. Only events_test.sh
# sources it.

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
