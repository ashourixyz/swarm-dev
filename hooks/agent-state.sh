#!/bin/sh
# agent-state.sh <working|idle|blocked|release> — reports an agent's state to herdr (hooks/hooks.json).
# The swarm binary's _agent-idle decides what to report from the hook's stdin (internal/agentstate). It
# prints herdr's arguments, a line each, then `end`; anything else (no binary, a stale one) reports nothing.
# herdr runs in the background, so a hung one never holds a prompt. The hook prints nothing and exits 0.
# It finds the binary by binary_find's rule (bin/binary.sh), written in sh: SWARMDEV_BIN when set (a bare
# name is the cwd's file), else <root>/swarm. It cannot be Go: the binary may be missing or stale.
# ponytail: a herdr that never answers leaves its call running; give it a timeout if one ever piles up.
[ -n "${SWARM_AGENT:-}" ] && [ -n "${HERDR_PANE_ID:-}" ] && [ -f "${SWARM_RESUME:-}" ] || exit 0
if [ -n "${SWARMDEV_BIN+set}" ]; then bin="${SWARMDEV_BIN}"; else bin="${0%/*}"; bin="${bin%/*}/swarm"; fi
case "${bin}" in */*) ;; *) bin="./${bin}" ;; esac
[ -f "${bin}" ] && [ -x "${bin}" ] || exit 0
out="$("${bin}" _agent-idle "$1" "${SWARM_RESUME}" "${HERDR_PANE_ID}" 2>/dev/null)" || exit 0
nl='
'
case "${out}" in *"${nl}end") ;; *) exit 0 ;; esac
set --
while IFS= read -r a; do set -- "$@" "${a}"; done <<EOF
${out%?end}
EOF
"${HERDR_BIN_PATH:-herdr}" pane "$@" < /dev/null > /dev/null 2>&1 &
exit 0
