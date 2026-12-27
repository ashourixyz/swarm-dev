#!/usr/bin/env bash
# lead-stop.sh — the plugin's Stop hook for the lead (hooks/hooks.json). A Claude Code session acts
# only when a message or a notification wakes it, so a lead that ends its turn promising the step
# `next` names leaves that step waiting until the user asks. The decision is the swarm binary's,
# `_lead-stop <plugin root> <pwd>` (cmd/swarm/lead_stop.go), which reads the hook's stdin, finds the
# lead's project from the session folder (internal/leadsession), and prints the block decision, when
# there is one, on the hook's stdout. docs/reference-lead.md says when it blocks, and internal/leadstop
# holds the rule.
# What is left here is the gate before the binary. In an agent's session (SWARM_AGENT or
# SWARM_GH_CALLER) it exits before it starts anything. The binary is found by bin/lib/binary.sh's
# binary_find rule, written here in sh, as agent-state.sh finds it: SWARMDEV_BIN when it is set (a
# bare name is a file in the cwd, never a PATH lookup), else <root>/swarm, the root one level up from
# this file's folder; it must be an executable file, and it is never fetched or built. With no binary
# the hook allows the stop. It exits 0 whatever the binary exits, with the binary's stderr dropped:
# Claude Code reads a Stop hook's exit 2 as a block, and a Go panic, or a stale binary with no
# _lead-stop, exits 2.
set -uo pipefail

# Checked before anything else: every agent's turn ends with this hook, and in an agent's session it
# then forks and starts nothing. The binary's lead lookup still checks it.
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
