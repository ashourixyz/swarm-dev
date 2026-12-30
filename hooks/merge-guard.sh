#!/usr/bin/env bash
# merge-guard.sh — the plugin's PreToolUse hook on Bash and Monitor (hooks/hooks.json). It hands each call to the
# swarm binary, `<binary> _guard merge|other <root>` (cmd/swarm/guard.go), passes on exit 0 and refuses on exit 2
# with a `merge-guard: ` line. docs/reference-merging.md § Merging has each rule. It cannot be Go: it must answer
# when there is no binary. It finds one with bin/binary.sh and never fetches or builds one. When none runs, or it
# cannot judge the call (exit 3), cannot_run refuses by a short rule, stricter than the guard's own.
set -uo pipefail
input="$(cat)"
caller_lc_all="${LC_ALL-}" caller_lc_set="${LC_ALL+set}"
LC_ALL=C   # byte by byte: in a UTF-8 locale glibc's regex takes seconds of CPU on a 3 MB call
# Only the command is read, never the cwd or the description. With no command string, the whole input is.
command="${input}" unread=1 inside=""
re='"command"[[:space:]]*:[[:space:]]*"(([^"\\]|\\.)*)"'
if [[ ${input} =~ ${re} ]]; then command="${BASH_REMATCH[1]}" unread=""; fi   # loose-match: ok re is a fixed regex
# J parts a word's letters (quotes, backslashes, a line continuation), B starts a word and E ends one. The
# command is still JSON, so a newline in it is a backslash and an n.
J='([^[:alnum:]]|\\[bfnrtv])*' B='(^|[^[:alnum:]]|\\[bfnrtv])' E='([^[:alnum:]]|$)' says=other
MERGE="[Mm]${J}[Ee]${J}[Rr]${J}[Gg]${J}[Ee]"
if [[ ${command} =~ ${MERGE} ]]; then says=merge; fi   # loose-match: ok MERGE is a fixed regex

# spell <word>[|<word>...] — sets re to a regex of the words, their letters parted by J.
spell() {
  local i; re="${1:0:1}"
  for ((i = 1; i < ${#1}; i++)); do [[ ${1:i-1:2} == *\|* ]] || re+="${J}"; re+="${1:i:1}"; done
}
# in_project — a .claude/swarm folder, or a .git file or link (a worktree), is at or above the call's cwd, made
# physical. A cwd it cannot tell, and a call the binary could not judge (inside), count as in a project.
in_project() {
  local d cwd='"cwd"[[:space:]]*:[[:space:]]*"(/[^"\\]*)"'
  [[ -z ${inside} && ${input} =~ ${cwd} ]] || return 0   # loose-match: ok cwd is a fixed regex
  d="$(cd -P -- "${BASH_REMATCH[1]}" 2>/dev/null && pwd -P)" || return 0
  while [[ ! -e ${d}/.claude/swarm && ! -f ${d}/.git && ! -L ${d}/.git ]]; do [[ -n ${d} ]] || return 1; d="${d%/*}"; done
}
# loses_work — sets what to the words of the command that can lose work, if it has them.
loses_work() {
  local git; spell git; git="${B}${re}${E}"; spell 'checkout|switch|restore|reset|stash|clean'
  if [[ ${command} =~ ${git} && ${command} =~ ${B}(${re})${E} ]]; then what="git with checkout, switch, restore, reset, stash or clean"; return; fi   # loose-match: ok fixed regexes
  spell cd   # group 3 is all that follows the first cd
  if [[ ${command} =~ ${B}${re}([^[:alnum:]].*) && ${BASH_REMATCH[3]} == *\;* ]]; then what="a cd before ;"; return; fi   # loose-match: ok fixed regexes
  spell 'kill|killall'   # with no B, since env -Spkill runs pkill
  if [[ -n ${SWARM_AGENT:-} && ${command} =~ (${re})${E} ]]; then what="an agent's kill, killall or pkill"; fi   # loose-match: ok fixed regexes
}
# cannot_run <cause> <fix> — refuses, in one line and with no event line, what the short rule names.
cannot_run() {
  local what="" u='(^|[^\\])(\\\\)*\\u'
  LC_ALL=C   # the binary ran with the hook's own
  if [[ -n ${unread} || ${command} =~ ${u} ]]; then what="a call it cannot read"   # loose-match: ok u is a fixed regex
  elif [[ ${says} == merge ]]; then what="a call that says merge"
  elif in_project; then loses_work; fi
  [[ -n ${what} ]] || exit 0
  echo "merge-guard: the guard cannot run ($1), so ${what} is refused: $2" >&2; exit 2
}
# fix <binary, or nothing> — what a refusal says to do.
fix() {
  if [[ -n ${SWARMDEV_BIN+set} ]]; then echo "set SWARMDEV_BIN to a swarm binary that runs, or unset it"
  elif binary_source_tree "${root}"; then echo "run go build ./cmd/swarm in ${root}"
  elif [[ -z $1 ]]; then echo "run swarm.sh version, which fetches it"
  else echo "delete $1, then run swarm.sh version"; fi
}

here="${0%/*}"; [[ ${here} != "$0" ]] || here=.
root="$(cd "${here:-/}/.." 2>/dev/null && pwd)" lib="${root}/bin/binary.sh"
# shellcheck source=bin/binary.sh
if [[ ! -f ${lib} ]] || ! . "${lib}" 2>/dev/null; then cannot_run "${lib} cannot be read" "reinstall swarm-dev"; fi
bin="$(binary_find "${root}" 2>&1)" || cannot_run "${bin#binary: }" "$(fix "")"
[[ ${bin} == */* ]] || bin="./${bin}"
if [[ -z ${SWARMDEV_BIN+set} ]]; then
  why="$(binary_present "${root}" 2>&1)"
  [[ $? -ne 2 ]] || cannot_run "${why#binary: }" "$(fix "${bin}")"
fi
if [[ -n ${caller_lc_set} ]]; then LC_ALL="${caller_lc_all}"; else unset LC_ALL; fi
err="$("${bin}" _guard "${says}" "${root}" 2>&1 >/dev/null <<< "${input}")"; rc=$?
[[ ${rc} -ne 0 ]] || exit 0
why="${err%%$'\n'*}"
if [[ ${rc} -eq 2 && ${why} == "merge-guard: "* ]]; then printf '%s\n' "${err}" >&2; exit 2; fi
[[ ${rc} -ne 3 ]] || inside=1
[[ ${rc} -eq 3 && ${why} == "merge-guard: "* ]] || why="the swarm binary exited ${rc}"
cannot_run "${why#merge-guard: }" "$(fix "${bin}")"
