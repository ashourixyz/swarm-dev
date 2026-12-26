#!/usr/bin/env bash
# merge-guard.sh — the plugin's PreToolUse hook on Bash and Monitor (hooks/hooks.json), the tools that run
# a shell command, each in its input's command field. Claude Code before 2.1.314 runs a hook matching Bash alone on no
# Monitor command. It is a wrapper: the guard is the swarm binary's `_guard` entry (cmd/swarm/guard.go, its
# rules in internal/guard), which reads the tool call's JSON on stdin. Inside a swarm project
# (a .claude/swarm/ at or above the call's cwd, or above its main checkout when the cwd is a git
# worktree) the guard stops careless merges, so a PR merges through a lone `swarm.sh merge <PR URL>`; it is
# no defence against deliberate evasion. It exits 2, naming
# the form, on gh pr merge, gh api .../pulls/<n>/merge, a graphql mergePullRequest, any of them in
# code handed to a shell or an interpreter (-c, eval, a heredoc, a here-string, a pipe) or written
# to a file, and on swarm.sh merge joined to another command. A mention in echo, printf or grep
# passes. It also exits 2 on commands that lose work: a cd followed by ; (outside $( ), and not in a
# while, until or if condition; for a lone `cd <dir>; <rest>` its message ends with the command rewritten), a git
# checkout that overwrites uncommitted changes, a git reset --hard, restore or clean that would drop
# work in a swarm project's main checkout and, in a swarm agent's session (SWARM_AGENT set), git
# checkout, switch, restore, reset --hard, stash or clean run in the project's main checkout, a pkill,
# killall, kill $(pgrep ...) or kill of PID 0 or a negative one, a gh pr checks --watch or loop, a make
# test with no TESTS= where scripts/select-tests.sh runs, and a git merge or pull of another story's
# branch that no Stacked line or restack nudge named. In an agent's session, in a swarm project or out of
# one, it exits 2 on any command that holds the word --asked. In every session it refuses a kill, pkill or
# killall that sends a stop signal. docs/reference-merging.md § Merging has each rule. Each block
# appends an incident line to the project's .swarm/events.tsv, which the binary writes, leaving out the
# checkout the tests run from.
#
# The wrapper finds the binary with bin/lib/binary.sh's binary_find on its own root, the folder above this
# file's, and never fetches or builds one: SWARMDEV_BIN when it is set (a bare name is a file in the cwd,
# never a PATH lookup), else <root>/swarm. With SWARMDEV_BIN unset it then asks binary_present, whose 2
# (macOS's quarantine mark) counts as a binary that cannot run. It runs `<binary> _guard <says> <root>` on
# the call, says being merge when the command says merge (MERGE, below) and other otherwise. Exit 0 passes
# the call. Exit 2 whose first stderr line starts `merge-guard: ` is the guard's answer: the wrapper prints
# that stderr and exits 2. Every other outcome means the guard cannot run here, and the wrapper refuses by
# word (cannot_run): no bin/lib/binary.sh, no binary, a quarantine mark, exit 126 or 127, a signal, exit 1,
# an exit 2 without that line (a Go runtime fault, or an older binary with no _guard) and exit 3, the
# binary's cannot judge (a rule missing, a git cut short, a recovered panic). It starts no python3, sed,
# tr, awk or perl: cat to read the call, the binary, and on macOS binary_present's xattr.
set -uo pipefail

input="$(cat)"
# The words are matched in the C locale, byte by byte. In a UTF-8 locale glibc's regex reads its input as
# wide characters on each =~, so the few matches below take seconds of CPU on a 3 MB call. Every word they
# match is ASCII, and a byte that is no ASCII letter or digit parts words in the C locale, so it refuses by
# word all that a UTF-8 locale would, and more. The binary gets back the LC_ALL the hook was given.
caller_lc_all="${LC_ALL-}" caller_lc_set="${LC_ALL+set}"
LC_ALL=C
# The words read the command alone, never the call's cwd, transcript path or description. Input with
# no command string to find is read whole, so it still says merge when it does.
command="${input}"
re='"command"[[:space:]]*:[[:space:]]*"(([^"\\]|\\.)*)"'
[[ ${input} =~ ${re} ]] && command="${BASH_REMATCH[1]}"   # loose-match: ok re is a fixed regex

# The words are read on the command as its JSON holds it, with bash's =~ alone, no sed or tr: bash 3.2's
# ${x//...} takes minutes on a 3 MB command. Q is a quote or a backslash, which the shell drops from a word.
# X is what parts two words: a character that is no letter, digit, _, quote or backslash, or a backslash
# before n, r, t, v, f or _ (JSON's \n, \r, \t, \v and \f, and env -S's \_). B is a word's start and E its
# end. A word also ends at env -S's \c, which ends its string: env -S 'pkill\cx' runs pkill.
Q="[\"'\\\\]"
X="([^[:alnum:]_\"'\\\\]|\\\\[nrtvf_])"
B="(^|[^[:alnum:]_\"'\\\\]|\\\\[nrtvf_])"
E="${Q}*([^[:alnum:]_\"'\\\\]|\\\\[nrtvf_]|\\\\[\"']*c|\$)"
# MERGE — the command says merge, in either case, through quotes and backslashes (mer"ge, me''rge, mer\ge),
# but with no backslash right before its r: JSON's \r is a carriage return, which parts the word. A
# backslash before R stays.
MERGE="[Mm]${Q}*[Ee](${Q}*R|(${Q}*[\"'])?r)${Q}*[Gg]${Q}*[Ee]"
says=other
if [[ ${command} =~ ${MERGE} ]]; then says=merge; fi   # loose-match: ok MERGE is a fixed regex

# through <word> — sets thru to <word> as a regex read through quotes and backslashes: any run of them before each
# character. That reads a word through a backslash before r or t too, which X parts at: the shell runs
# git \restore as git restore, so the word match refuses it.
through() {
  local i
  thru=""
  for ((i = 0; i < ${#1}; i++)); do thru+="${Q}*${1:i:1}"; done
}

# either <word>... — sets alts to a regex of the words, each as through reads it and in a group of its own.
either() {
  local w
  alts=""
  for w in "$@"; do through "${w}"; alts+="${alts:+|}(${thru})"; done
}

# named <n> <word>... — sets word to the <word> whose group matched, the first being BASH_REMATCH[<n>], or to
# nothing. It names a match by its group, never by the text it matched: that text may hold megabytes of
# quotes, and a ${x//...} strip of them would take bash 3.2 minutes.
named() {
  local n="$1" w
  shift; word=""
  for w in "$@"; do
    if [[ -n ${BASH_REMATCH[n]} ]]; then word="${w}"; return; fi
    n=$((n + 1))
  done
}

# swarm_above <dir> — a .claude/swarm/ at or above <dir>, an absolute path, as the guard's project lookup.
swarm_above() {
  local d="$1"
  [[ ${d} == /* ]] || return 1
  while [[ ! -d ${d}/.claude/swarm ]]; do
    [[ -n ${d} ]] || return 1   # the root had none
    d="${d%/*}"
  done
}

# in_project — the call runs in a swarm project, told as the guard tells it: a .claude/swarm/ at or
# above its cwd (the JSON's, made physical; the hook's own when the JSON names no folder it can enter), else
# above the cwd's place in its repo's main checkout, when git says the cwd is in a worktree. bash 3.2 has no
# bound to put on that git, so cannot_run asks only for a command a word matched, and the git runs only with
# no .claude/swarm/ above the cwd.
in_project() {
  local d="" out top cwd='"cwd"[[:space:]]*:[[:space:]]*"(([^"\\]|\\.)*)"' esc='^([^\\]*)\\(.)(.*)$'
  if [[ ${input} =~ ${cwd} ]]; then   # loose-match: ok cwd is a fixed regex
    cwd="${BASH_REMATCH[1]}"
    while [[ ${cwd} =~ ${esc} ]]; do   # loose-match: ok esc is a fixed regex: JSON's \" \\ and \/, the escapes a path holds
      d+="${BASH_REMATCH[1]}${BASH_REMATCH[2]}"; cwd="${BASH_REMATCH[3]}"
    done
    d="$(cd -P -- "${d}${cwd}" 2>/dev/null && pwd -P)"
  fi
  [[ -n ${d} ]] || d="$(pwd -P)"
  swarm_above "${d}" && return 0
  out="$(git -C "${d}" rev-parse --path-format=absolute --show-toplevel --git-common-dir 2>/dev/null)" || return 1
  top="${out%%$'\n'*}"; out="${out#*$'\n'}"   # the checkout's top, then the repo's .git, whose folder is the main checkout
  swarm_above "$(cd -P -- "${out%/*}" 2>/dev/null && pwd -P)${d#"${top}"}"
}

# git_rest — the first git word matched, and BASH_REMATCH holds what follows it: set what to the first of the commands that
# lose work that follows. Each regex reads the call once and stops at its match, and reset and --hard are two regexes:
# one with a .* between them reads the call to its end. Each reads its operand from BASH_REMATCH, since
# a copy of a 3 MB call into a variable of its own costs as much as a scan of it.
git_rest() {
  local hard n=$((${#BASH_REMATCH[@]} - 1))
  through --hard; hard="${thru}"; through reset
  if [[ ${BASH_REMATCH[n]} =~ ${B}${thru}${Q}*${X}(.*) ]] && [[ ${BASH_REMATCH[${#BASH_REMATCH[@]} - 1]} =~ (^|${X})${hard}${E} ]]; then   # loose-match: ok B, thru, Q, X, hard and E are fixed regexes
    what="git reset --hard"; return
  fi
  either checkout switch restore stash clean; through git
  # The first match again, since the two above replaced it. Groups 3 to 7 are the five subcommands.
  [[ ${command} =~ ${B}${thru}${Q}*${X}(.*) ]] || return   # loose-match: ok B, thru, Q and X are fixed regexes
  if [[ ${BASH_REMATCH[${#BASH_REMATCH[@]} - 1]} =~ ${B}(${alts})${E} ]]; then named 3 checkout switch restore stash clean; what="git ${word}"; fi   # loose-match: ok B, alts and E are fixed regexes
}

# inside — set when the binary answered that it cannot judge the call (exit 3): its own lookup found a swarm
# project or was cut short, so cannot_run counts the call as inside one and runs no git of its own.
inside=""

# cannot_run <cause> <fix> — the guard cannot run here: refuse by word, in one line,
# `merge-guard: the guard cannot run (<cause>), so <what> is refused: <fix>`, and write no event line.
# Anywhere, a call that says merge (MERGE). Inside a swarm project, the commands that lose
# work: the word cd followed later by ;, and the word git followed later by the word checkout, switch, restore,
# stash or clean, or by reset and then --hard. There, in an agent's session (SWARM_AGENT), a kill by name too:
# a word ending in pkill or killall, and a word ending in kill followed later by $(pgrep, $(pidof or a
# backticked one. A kill is read at a word's end: env -Spkill runs pkill.
# Every other call passes: a gh pr checks loop, a bare make test, the lead's pkill, a stop signal, a git pull of
# a story's branch, and any of these words outside a swarm project. It refuses more than the guard would
# (git checkout -b, git stash list, echo git clean), since a word is all it reads.
cannot_run() {
  local cause="$1" fix="$2" what="" rest
  LC_ALL=C   # the binary may have run with the hook's own locale
  # $( or a backtick, then any blanks, as the JSON holds them: internal/guard/stop.go's stopByName reads past them too.
  # shellcheck disable=SC2016 # the $( is the command's text
  local by_name='(\$\(|`)([[:space:]]|\\[nrtvf_])*'
  if [[ ${says} == merge ]]; then
    echo "merge-guard: the guard cannot run (${cause}), so a call that says merge is refused: ${fix}" >&2; exit 2
  fi
  through cd
  # A ; must be there for one to follow the cd: with none, the scan with a .* to it is skipped.
  if [[ ${command} == *\;* && ${command} =~ ${B}${thru}${Q}*(;|${X}.*;) ]]; then what="a cd before ;"; fi   # loose-match: ok B, thru, Q and X are fixed regexes
  through git
  if [[ -z ${what} && ${command} =~ ${B}${thru}${Q}*${X}(.*) ]]; then   # loose-match: ok B, thru, Q and X are fixed regexes
    git_rest   # what follows the first git word, which every later word follows
  fi
  if [[ -z ${what} && -n ${SWARM_AGENT:-} ]]; then
    either pkill killall
    if [[ ${command} =~ (${alts})${E} ]]; then   # loose-match: ok alts and E are fixed regexes
      named 2 pkill killall; what="an agent's ${word}"
    else
      through kill
      if [[ ${command} =~ ${thru}${E}(.*) ]]; then   # loose-match: ok thru and E are fixed regexes
        rest="${BASH_REMATCH[${#BASH_REMATCH[@]} - 1]}"; either pgrep pidof
        # by_name has two groups, so pgrep is group 4 and pidof group 5.
        if [[ ${rest} =~ ${by_name}(${alts}) ]]; then named 4 pgrep pidof; what="an agent's kill by ${word}"; fi   # loose-match: ok by_name and alts are fixed regexes
      fi
    fi
  fi
  [[ -n ${what} ]] || exit 0
  [[ -n ${inside} ]] || in_project || exit 0
  echo "merge-guard: the guard cannot run (${cause}), so ${what} is refused: ${fix}" >&2; exit 2
}

# The plugin root, the folder above this file's, as lead-stop.sh finds it.
here="${0%/*}"
[[ "${here}" != "$0" ]] || here=.
[[ -n "${here}" ]] || here=/
root="$(cd "${here}/.." 2>/dev/null && pwd)"
lib="${root}/bin/lib/binary.sh"
# shellcheck source=bin/lib/binary.sh
if [[ ! -f ${lib} ]] || ! . "${lib}" 2>/dev/null; then
  cannot_run "${lib} cannot be read" "reinstall swarm-dev"
fi

# fix <binary> — the fix a cannot-run line names: SWARMDEV_BIN's when it is set; in a source tree
# (binary_source_tree), the build, which writes over a binary that is there; in an installed copy with no
# binary (no <binary>), swarm.sh version, which fetches it; and for an installed copy's binary that cannot
# run, its delete first, since swarm.sh version keeps a binary that is there.
fix() {
  if [[ -n ${SWARMDEV_BIN+set} ]]; then echo "set SWARMDEV_BIN to a swarm binary that runs, or unset it"
  elif binary_source_tree "${root}"; then echo "run go build ./cmd/swarm in ${root}"
  elif [[ -z ${1} ]]; then echo "run swarm.sh version, which fetches it"
  else echo "delete ${1}, then run swarm.sh version"
  fi
}

bin="$(binary_find "${root}" 2>&1)" || cannot_run "${bin#binary: }" "$(fix "")"
[[ "${bin}" == */* ]] || bin="./${bin}"
if [[ -z ${SWARMDEV_BIN+set} ]]; then
  why="$(binary_present "${root}" 2>&1)"
  [[ $? -ne 2 ]] || cannot_run "${why#binary: }" "$(fix "${bin}")"
fi

# The LC_ALL the hook was given, set or unset, for the binary and the git it runs.
if [[ -n ${caller_lc_set} ]]; then LC_ALL="${caller_lc_all}"; else unset LC_ALL; fi
err="$("${bin}" _guard "${says}" "${root}" 2>&1 >/dev/null <<< "${input}")"
rc=$?
[[ ${rc} -ne 0 ]] || exit 0
if [[ ${rc} -eq 2 && ${err} == "merge-guard: "* ]]; then printf '%s\n' "${err}" >&2; exit 2; fi
if [[ ${rc} -eq 3 ]]; then
  inside=1
  why="${err%%$'\n'*}"
  [[ ${why} != "merge-guard: "* ]] || cannot_run "${why#merge-guard: }" "$(fix "${bin}")"
fi
cannot_run "the swarm binary exited ${rc}" "$(fix "${bin}")"
