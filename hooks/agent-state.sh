#!/bin/sh
# agent-state.sh <working|idle|blocked|release> — the plugin's Claude Code hooks, hooks/hooks.json:
# working on UserPromptSubmit and PostToolUse (a tool ran, so an answered permission prompt no longer
# blocks), idle on Stop, StopFailure (a turn that ended on an API error) and a cleared or resumed
# SessionStart, blocked on a permission Notification, release on SessionEnd. start_agent reports each
# agent's resume command to herdr with `pane report-agent --source swarm`, and each report here
# carries it again (SWARM_RESUME, resume_file's argv), so whichever report herdr keeps, a restart
# resumes the session the agent is in.
# Only the pane's own session reports: the one after --resume in that argv. A `claude -p` an agent
# runs from Bash inherits SWARM_AGENT, HERDR_PANE_ID and SWARM_RESUME, so without that check it would
# report its own state and session into the agent's pane. A /clear moves the argv to the new id, but
# only the pane's own: its SessionEnd (reason clear, the pane's session) leaves a marker, and only the
# SessionStart (source clear) that finds it within a minute moves the argv; a nested session's clear
# leaves none. The top-level session_id counts, never one in a tool's input or output. Every report
# has a --seq of the time in nanoseconds, taken before the call is forked, so herdr keeps the newest
# event's report whatever order the calls arrive in. release hands the pane back only when the user
# quits (SessionEnd's reason prompt_input_exit or logout): a herdr restart ends the session too, and a
# release then would drop the command that restores the agent.
# The swarm binary's _agent-idle decides all of that (cmd/swarm/agent_idle.go, its rules in
# internal/agentstate): it reads the hook's input on the hook's own stdin, takes the seq, writes or
# removes the /clear marker and moves the argv. What is left here is its gate, its lookup and herdr's
# start. The binary is found by bin/lib/binary.sh's binary_find rule, written here in sh:
# SWARMDEV_BIN when it is set (a bare name is a file in the cwd, never a PATH lookup), else
# <root>/swarm, the root two levels up from $0; it must be an executable file. The binary runs in the
# foreground, so the seq is taken before herdr forks, with its stderr dropped, as a stale one (no
# _agent-idle) says so there. Only when it exits 0 and its last line is `end` does the hook start
# herdr, with the lines before it as the args after `pane`. Anything else (no binary, a stale one, an
# older _agent-idle that prints `sh` for a /clear or release, no report) reports nothing. herdr runs
# in the background, so a herdr that hangs never holds a prompt, and the hook always exits 0 and
# prints nothing, since a UserPromptSubmit hook's output reaches the agent's context. It starts no
# program but the binary and herdr.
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
