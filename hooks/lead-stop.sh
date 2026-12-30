#!/usr/bin/env bash
# lead-stop.sh — the Stop hook that keeps the lead's turn going while a step waits (hooks/hooks.json).
# The swarm binary's _lead-stop decides, and prints the block (cmd/swarm/lead_stop.go). It is found as
# agent-state.sh finds it, never fetched or built. This cannot be Go: with the binary missing or stale it
# must allow the stop. So it exits 0 and drops stderr: Claude Code takes a 2, a Go panic's code, as a block.
set -uo pipefail

# Every agent's turn ends with this hook too: in an agent's session it starts nothing.
[[ -z "${SWARM_AGENT:-}" && -z "${SWARM_GH_CALLER:-}" ]] || exit 0
here="${0%/*}"
[[ "${here}" != "$0" ]] || here=.
[[ -n "${here}" ]] || here=/
root="$(cd "${here}/.." && pwd)" || exit 0
if [[ -n "${SWARMDEV_BIN+set}" ]]; then bin="${SWARMDEV_BIN}"; else bin="${root}/swarm"; fi
[[ "${bin}" == */* ]] || bin="./${bin}"
[[ -f "${bin}" && -x "${bin}" ]] || exit 0
"${bin}" _lead-stop "${root}" "${PWD}" 2>/dev/null
exit 0
