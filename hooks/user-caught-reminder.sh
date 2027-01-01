#!/usr/bin/env bash
# user-caught-reminder.sh — on each prompt of the lead's, a line that says to log a problem the user caught
# (hooks/hooks.json), and, on a prompt or a typed command, a line in events.tsv while .swarm/lead/prompt-log
# is there. The swarm binary's _user-caught-reminder does both (cmd/swarm/user_caught.go), found
# by bin/binary.sh's binary_find, never fetched or built. This cannot be Go: with the binary missing or stale
# it must let the prompt through. So it exits 0 and drops stderr: a 2, a Go panic's code, drops the prompt.
set -uo pipefail

here="${0%/*}"
[[ "${here}" != "$0" ]] || here=.
[[ -n "${here}" ]] || here=/
# shellcheck source=bin/binary.sh
. "${here}/../bin/binary.sh" 2>/dev/null || exit 0
bin="$(binary_find "${here}/.." 2>/dev/null)" || exit 0
[[ "${bin}" == */* ]] || bin="./${bin}"
"${bin}" _user-caught-reminder "${PWD}" 2>/dev/null
exit 0
