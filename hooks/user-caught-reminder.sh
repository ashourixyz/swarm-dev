#!/usr/bin/env bash
# user-caught-reminder.sh — the plugin's UserPromptSubmit hook for the lead (hooks/hooks.json). The
# lead is told to log `swarm.sh intervene user-caught` the moment the user finds a problem the swarm
# missed (commands/swarm.md), but a rule it must remember gets skipped: on 2026-10-25 the user caught
# three and none was logged until they asked. So each prompt in the lead's session gets one line of
# context saying so.
# The hook is a wrapper: the swarm binary's `_user-caught-reminder <pwd>` (cmd/swarm/user_caught.go)
# reads the hook's JSON on stdin, finds the lead as lead-stop.sh finds it (internal/leadsession), and
# prints the line in the lead's session alone. The binary is found by bin/lib/binary.sh's binary_find
# on the plugin root, the folder above this file's, which never fetches or builds one: with no binary
# the hook prints nothing. It exits 0 whatever the binary exits, with the binary's stderr dropped: a
# UserPromptSubmit hook's exit 2 drops the prompt, and a Go panic, or a stale binary with no
# _user-caught-reminder, exits 2. It starts no program but the binary: no python3, cat or dirname.
set -uo pipefail

here="${0%/*}"
[[ "${here}" != "$0" ]] || here=.
[[ -n "${here}" ]] || here=/
# shellcheck source=bin/lib/binary.sh
. "${here}/../bin/lib/binary.sh" 2>/dev/null || exit 0
bin="$(binary_find "${here}/.." 2>/dev/null)" || exit 0
[[ "${bin}" == */* ]] || bin="./${bin}"
"${bin}" _user-caught-reminder "${PWD}" 2>/dev/null
exit 0
