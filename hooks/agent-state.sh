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
# release then would drop the command that restores the agent. herdr runs in the background, so a
# herdr that hangs never holds a prompt, and the hook always exits 0 and prints nothing, since a
# UserPromptSubmit hook's output reaches the agent's context. So each printf of the input into a pipe
# sends its own stderr to /dev/null: a stale binary exits without reading its stdin, and where SIGPIPE
# is ignored, a printf that writes after that exit says so on stderr.
# working, idle and blocked first ask the swarm binary's _agent-idle, which reads the input, takes the
# seq and decides the report, so a report starts no python3 or sed. The binary is found by
# bin/lib/binary.sh's binary_find rule, written here in sh: SWARMDEV_BIN when it is set (a bare name
# is a file in the cwd, never a PATH lookup), else <root>/swarm, the root two levels up from $0; it
# must be an executable file. The binary runs in the foreground, so the seq is still taken before
# herdr forks. Only when it exits 0 and its last line is `end` does the hook start herdr, with the
# lines before it as the args after `pane`. Anything else (no binary, a stale one with no
# _agent-idle, `sh` for a /clear, no report) falls through to the sh path below. That path reads the
# input as JSON by python3 -I (so no json.py in the agent's folder stands in for the stdlib's), and
# alone handles a /clear's marker and move, and release.
# ponytail: a herdr that never answers leaves its call running; give it a timeout if one ever piles up.
input="$(cat)"
[ -n "${SWARM_AGENT:-}" ] && [ -n "${HERDR_PANE_ID:-}" ] && [ -f "${SWARM_RESUME:-}" ] || exit 0
h="${HERDR_BIN_PATH:-herdr}" state="$1" nl='
'
case "${state}" in
  working|idle|blocked)
    if [ -n "${SWARMDEV_BIN+set}" ]; then bin="${SWARMDEV_BIN}"; else bin="${0%/*}"; bin="${bin%/*}/swarm"; fi
    case "${bin}" in */*) ;; *) bin="./${bin}" ;; esac
    # A binary that exits before it reads its stdin, as a stale one does, fails printf's write. With
    # SIGPIPE ignored, printf then says so on stderr, so its stderr goes to the null device too.
    if [ -f "${bin}" ] && [ -x "${bin}" ] \
        && out="$(printf '%s' "${input}" 2>/dev/null | "${bin}" _agent-idle "${state}" "${SWARM_RESUME}" "${HERDR_PANE_ID}" 2>/dev/null)"; then
      case "${out}" in
        *"${nl}end")
          set --
          while IFS= read -r a; do set -- "$@" "${a}"; done <<EOF
${out%?end}
EOF
          "${h}" pane "$@" < /dev/null > /dev/null 2>&1 &
          exit 0 ;;
      esac
    fi ;;
esac
out="$(printf '%s' "${input}" 2>/dev/null | python3 -I -c '
import json, sys, time
print(time.time_ns())
try:
    d = json.load(sys.stdin)
except ValueError:
    d = None
d = d if isinstance(d, dict) else {}
for k in ("session_id", "hook_event_name", "source", "reason"):
    v = d.get(k)
    print(v if isinstance(v, str) and "\n" not in v else "")' 2>/dev/null)" || exit 0
{ read -r seq; read -r id; read -r event; read -r source; read -r reason; } <<EOF
${out}
EOF
[ -n "${id}" ] || exit 0
pane="$(sed -n '/^--resume$/{n;p;q;}' "${SWARM_RESUME}")" clearing="${SWARM_RESUME%.argv}.clearing"
if [ "${event}" = SessionEnd ] && [ "${reason}" = clear ]; then
  [ "${id}" != "${pane}" ] || (umask 077; printf '%s\n' "${id}" > "${clearing}")
  exit 0
fi
if [ "${event}" = SessionStart ] && [ "${source}" = clear ] && [ -n "$(find "${clearing}" -mmin -1 2>/dev/null)" ]; then
  rm -f "${clearing}"
  tmp="${SWARM_RESUME}.$$"
  if ! { (umask 077; awk -v id="${id}" 'p == "--resume" { $0 = id } { p = $0; print }' "${SWARM_RESUME}" > "${tmp}") \
      && mv -f "${tmp}" "${SWARM_RESUME}"; }; then
    rm -f "${tmp}"; exit 0
  fi
  pane="${id}"
fi
[ "${id}" = "${pane}" ] || exit 0
case "${state}" in
  release) [ "${reason}" = prompt_input_exit ] || [ "${reason}" = logout ] || exit 0
           set -- release-agent --source swarm --agent claude --seq "${seq}" "${HERDR_PANE_ID}" ;;
  working|idle|blocked)
           set -- report-agent --source swarm --agent claude --state "${state}" --seq "${seq}" --agent-session-id "${id}" "${HERDR_PANE_ID}" --
           while IFS= read -r a; do set -- "$@" "${a}"; done < "${SWARM_RESUME}" ;;
  *) exit 0 ;;
esac
"${h}" pane "$@" < /dev/null > /dev/null 2>&1 &
exit 0
