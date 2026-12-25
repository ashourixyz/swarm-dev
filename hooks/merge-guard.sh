#!/usr/bin/env bash
# merge-guard.sh — the plugin's PreToolUse hook on Bash and Monitor (hooks/hooks.json), the tools that run
# a shell command, each in its input's command field. Claude Code before 2.1.314 runs a hook matching Bash alone on no
# Monitor command. Inside a swarm project
# (a .claude/swarm/ at or above the call's cwd, or above its main checkout when the cwd is a git
# worktree) it stops careless merges, so a PR merges through a lone `swarm.sh merge <PR URL>`; it is
# no defence against deliberate evasion. It reads the tool call's JSON on stdin and exits 2, naming
# the form, on gh pr merge, gh api .../pulls/<n>/merge, a graphql mergePullRequest, any of them in
# code handed to a shell or an interpreter (-c, eval, a heredoc, a here-string, a pipe) or written
# to a file, and on swarm.sh merge joined to another command. A mention in echo, printf or grep
# passes. It also exits 2 on commands that lose work: a cd followed by ; (outside $( ), and not in a
# while, until or if condition; for a lone `cd <dir>; <rest>` its message ends with the command rewritten), a git
# checkout that overwrites uncommitted changes, a git reset --hard, restore or clean that would drop
# work in a swarm project's main checkout (a tracked file's change, an untracked or ignored file in the
# way of a file reset --hard or restore --source writes, or for clean a file its own dry run lists)
# and, in a swarm agent's session (SWARM_AGENT set), git
# checkout, switch, restore, reset --hard, stash or clean run in the project's main checkout (the
# call's cwd, a cd or a -C); stash list and show and clean -n pass. A swarm agent's pkill, killall or
# kill $(pgrep ...) / $(pidof ...) is refused too, as is a kill of PID 0 or a negative one (every
# process, or a group): either can hit another session's process, so the message says to kill by PID. So is its gh pr checks --watch, or a
# gh pr checks in a while/until loop's condition or body (not a while read loop): swarm.sh wait-pr exits on red, a conflict and a deadline.
# That rule reads past env, timeout, nohup, time or exec before gh.
# So is its make test (or make -C <dir> test) with no TESTS=, where make runs in a checkout with
# scripts/select-tests.sh: select-tests.sh --run runs the tests a change maps to, and CI's sharded run is the full suite.
# So is its git merge or pull of another story's branch (story/<slug>, behind a remote or not) that no Stacked line or
# restack nudge named for the story/<slug> branch it runs on, read past an if or loop condition and env, timeout or
# nohup: the swarm binary's `_stack-allow check` (cmd/swarm/stack_allow.go) decides, from the .swarm/stack/<slug>
# of the board that started the agent (SWARM_PROJECT), else of the project the merge runs in. A slug with no record
# (a build from before the guard) and a call with no binary to ask pass. This rule alone also reads an agent's call
# outside any swarm project, when its SWARM_PROJECT names a board: a story whose repo: is another repo.
# In every session, the lead's too, it refuses a kill, pkill or killall that sends a stop signal (-STOP, -TSTP, -s STOP
# or its number), since a frozen agent breaks its pane's terminal. The swarm binary's `_kill-check`
# (cmd/swarm/kill_check.go) decides that rule and the agent's kill rules above; with no binary to ask, they pass.
# Those rules fail open on an error of their own. When the check itself cannot run (no python3, or one that exits
# other than 0 or 2), the hook refuses by word (cannot_run, below): a call that says merge anywhere and, inside a
# swarm project, a cd before a ;, a git checkout, switch, restore, stash, clean or reset --hard and an agent's kill
# by name, in one line and with no incident line. Each block appends an incident line, `merge-blocked: <form>` or `guard-blocked:
# <form>`, to the project's .swarm/events.tsv, with slug= and role= for an agent's call and version= the plugin's, unless the
# project is the checkout the tests run from (SWARM_FORBID_PROJECT). Outside a swarm project it allows all but the rule on another story's branch.
set -uo pipefail

input="$(cat)"
# The rules read the command alone, never the call's cwd, transcript path or description. Input with
# no command string to find is read whole, so it still fails closed if it says merge.
command="${input}"
re='"command"[[:space:]]*:[[:space:]]*"(([^"\\]|\\.)*)"'
[[ ${input} =~ ${re} ]] && command="${BASH_REMATCH[1]}"   # loose-match: ok re is a fixed regex
# Fast path: a command that never says merge, nor git or cd as a word, nor kill or killall at a word's end, nor both gh and checks or make and test, not even through quotes and
# backslashes (mer"ge, me''rge, mer\ge; JSON's \n and \t, and env -S's \_, split words), has nothing to block.
plain="$(printf '%s' "${command}" | sed 's/\\[nrtvf_]/ /g' | tr -d "\"'\\\\")"
word='(^|[^[:alnum:]_])(git|cd)([^[:alnum:]_]|$)|kill(all)?([^[:alnum:]_]|$)'  # a kill also ends a word: env -Skill
# env -S's \c ends its string, so kill\cx runs kill. It is read on the command with its quotes gone and its
# backslashes kept (env -S "ki''ll\cx" is kill\cx), never on plain: splitting plain at \c would break \cd and
# \checks, which the shell runs as cd and checks. tr strips the quotes, and only for a command plain says kill
# in: bash 3.2's ${x//...} takes minutes on a 100 KB command.
killc='kill(all)?\\+c'
gh='(^|[^[:alnum:]_])gh([^[:alnum:]_]|$)'; checks='(^|[^[:alnum:]_])checks([^[:alnum:]_]|$)'
make='(^|[^[:alnum:]_])g?make([^[:alnum:]_]|$)'; test='(^|[^[:alnum:]_])test([^[:alnum:]_]|$)'
if [[ ${plain} == *[Mm][Ee][Rr][Gg][Ee]* ]]; then says=merge
elif [[ ${plain} =~ ${word} ]] || { [[ ${plain} == *kill* ]] && [[ "$(printf '%s' "${command}" | tr -d "\"'")" =~ ${killc} ]]; } || [[ ${plain} =~ ${gh} && ${plain} =~ ${checks} ]] || [[ ${plain} =~ ${make} && ${plain} =~ ${test} ]]; then says=other   # loose-match: ok word, killc, gh, checks, make and test are fixed regexes
else exit 0
fi
# When the check cannot run (python3 is missing, or exits other than 0 or 2) the hook refuses by word, with no
# parser and no reading of the tree. It reads the command as its JSON holds it with bash's =~ alone, no sed or
# tr: bash 3.2's ${x//...} takes minutes on a 3 MB command. Words are parted as plain parts them. Q is a quote
# or a backslash, which plain drops. X is what parts two words: a character that is no letter, digit, _, quote
# or backslash, or a backslash before n, r, t, v, f or _, where the fast path's sed puts a space. B is a word's
# start and E its end. A word also ends at env -S's \c, which ends its string, as the fast path's killc reads
# it: env -S 'pkill\cx' runs pkill.
Q="[\"'\\\\]"
X="([^[:alnum:]_\"'\\\\]|\\\\[nrtvf_])"
B="(^|[^[:alnum:]_\"'\\\\]|\\\\[nrtvf_])"
E="${Q}*([^[:alnum:]_\"'\\\\]|\\\\[nrtvf_]|\\\\[\"']*c|\$)"

# through <word> — sets thru to <word> as a regex read through quotes and backslashes: any run of them before each
# character. That reads a word through a backslash before r or t too, where plain parts it: the shell runs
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

# swarm_above <dir> — a .claude/swarm/ at or above <dir>, an absolute path, as the Python's swarm_dir.
swarm_above() {
  local d="$1"
  [[ ${d} == /* ]] || return 1
  while [[ ! -d ${d}/.claude/swarm ]]; do
    [[ -n ${d} ]] || return 1   # the root had none
    d="${d%/*}"
  done
}

# in_project — the call runs in a swarm project, told as the Python's project tells it: a .claude/swarm/ at or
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

# cannot_run <cause> — the check cannot run, <cause> being `python3 is missing` or `the check exited <rc>`: refuse
# by word, in one line that names the cause and the word, and write no event line. Anywhere, a call that says
# merge, in either case, as the fast path's says=merge tells it. Inside a swarm project, the commands that lose
# work: the word cd followed later by ;, and the word git followed later by the word checkout, switch, restore,
# stash or clean, or by reset and then --hard. There, in an agent's session (SWARM_AGENT), a kill by name too:
# a word ending in pkill or killall, and a word ending in kill followed later by $(pgrep, $(pidof or a
# backticked one. A kill is read at a word's end, as the fast path reads it: env -Spkill runs pkill.
# Every other call passes: a gh pr checks loop, a bare make test, the lead's pkill, and any of these words
# outside a swarm project. It refuses more than the check would (git checkout -b, git stash list, echo git
# clean), since a word is all it reads.
cannot_run() {
  local cause="$1" what="" rest reset
  # merge as plain holds it, so as the fast path tells it: no backslash right before its r, where the sed puts a
  # space; a backslash before R stays.
  local merge="[Mm]${Q}*[Ee](${Q}*R|(${Q}*[\"'])?r)${Q}*[Gg]${Q}*[Ee]"
  # $( or a backtick, then any blanks, as the JSON holds them: internal/guard/stop.go's stopByName reads past them too.
  # shellcheck disable=SC2016 # the $( is the command's text
  local by_name='(\$\(|`)([[:space:]]|\\[nrtvf_])*'
  if [[ ${command} =~ ${merge} ]]; then   # loose-match: ok merge is a fixed regex
    echo "merge-guard: ${cause}, so a call that says merge is refused" >&2; exit 2
  fi
  through cd
  if [[ ${command} =~ ${B}${thru}${Q}*(;|${X}.*;) ]]; then what="a cd before ;"; fi   # loose-match: ok B, thru, Q and X are fixed regexes
  through git
  if [[ -z ${what} && ${command} =~ ${B}${thru}${Q}*${X}(.*) ]]; then   # loose-match: ok B, thru, Q and X are fixed regexes
    rest="${BASH_REMATCH[${#BASH_REMATCH[@]} - 1]}"   # what follows the first git word, which every later word follows
    either checkout switch restore stash clean; through reset; reset="${thru}"; through --hard
    # Groups 3 to 7 are the five subcommands; none of them matched means reset and --hard did.
    if [[ ${rest} =~ ${B}(${alts}|${reset}${Q}*${X}(.*${X})?${thru})${E} ]]; then   # loose-match: ok B, alts, reset, Q, X, thru and E are fixed regexes
      named 3 checkout switch restore stash clean; what="git ${word:-reset --hard}"
    fi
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
  in_project || exit 0
  echo "merge-guard: ${cause}, so ${what} is refused" >&2; exit 2
}
command -v python3 >/dev/null || cannot_run "python3 is missing"

IFS= read -r -d '' prog <<'PY' || true
import itertools, json, os, re, subprocess, sys, time

# A merge in text that runs as code nothing here parses (an interpreter's, a file's, a pipe's).
RAW = re.compile(r"\bgh\W+pr\W+merge\b|pulls/[^/\s]+/merge\b|mergePullRequest|enablePullRequestAutoMerge")
SHELLS = {"bash", "sh", "zsh", "dash", "ksh"}
INTERPRETER = re.compile(r"python[0-9.]*|node|perl|ruby|php|deno|bun|osascript")
SHELL_CODE = re.compile(r"-[A-Za-z]*c[A-Za-z]*")
INTERPRETER_CODE = re.compile(r"-[A-Za-z]*[ceEp]|--eval|--print")
MENTIONS = {"echo", "printf", "grep", "egrep", "fgrep", "rg"}
ASSIGNMENT = re.compile(r"[A-Za-z_][A-Za-z0-9_]*=")
REDIRECT = re.compile(r"<<<|<<-?|&>>?|>>|>[|&]?|<[&>]?")
QUIET = {"/dev/null", "/dev/stdout", "/dev/stderr"}
QUOTING = re.compile(r"[\"'\\]")
OPENERS = {"do", "then", "else"}  # words that can start a line before its command
# Words before a command in a condition or a group too; only the loop rule reads past them, so the
# cd and git rules never see a condition's cd or git.
LEADS = OPENERS | {"while", "until", "!", "if", "elif", "{"}
LOOPS = {"while", "until"}  # loops that poll their condition; for and select open a loop too, closed by done
MOVES = {"checkout", "switch", "restore", "stash", "clean"}  # git subcommands that move or reset a checkout
UNQUOTE = str.maketrans("", "", "'\"\\")  # quotes and backslashes, which env -S drops from its string
SEPARATORS = re.compile(r"\\[_tnvfrc]")  # the escapes env -S reads as a space, \c ending its string: kill\_-STOP
KILL_ENDS = ("kill", "killall")  # a token ending in one may run a kill, so it goes to the binary's _kill-check: /bin/kill, pkill, env -Skill
# A leading cd with one argument, a ;, then the rest: the one form a cd refusal rewrites (cd_rewrite).
SIMPLE_CD = re.compile(r"cd[ \t]+([^\s;&|<>()'\"\\#]+|\"[^\"\\`]*\"|'[^']*')[ \t]*;[ \t]*([^\s#].*?)[ \t]*")
LONE_AMP = re.compile(r"(?<![&<>|])&(?![&>])")  # a & that backgrounds a command: not &&, >&, &> or |&
MAKES = {"make", "gmake"}
WRAPPERS = {"env", "exec", "nohup", "time", "timeout"}  # commands that run the command after their options
WRAPPER_VALUES = {"-a", "-u", "--unset", "-S", "--split-string", "-k", "--kill-after", "-s", "--signal"}  # options with a value
WRAPPER_DIRS = {"-C", "--chdir"}  # env's options whose value is the folder the command runs in
DURATION = re.compile(r"\d+(\.\d+)?[smhd]?")  # timeout's duration, before its command
MAKE_DIRS = {"-C", "--directory"}  # make options whose value is the folder it runs in
MAKE_VALUES = MAKE_DIRS | {"-f", "--file", "--makefile", "-I", "--include-dir", "-o", "--old-file", "-W", "--what-if"}
SELECT_TESTS = os.path.join("scripts", "select-tests.sh")  # a checkout that has it runs a change's tests with --run
UNMERGED = {"DD", "AU", "UD", "UA", "DU", "AA", "UU"}  # git status codes of a conflict, which --ours/--theirs resolves
DROPS = {"restore", "clean"}  # git subcommands that, with reset --hard, can drop work in the main checkout
SHOWN = 5  # paths a refusal names before "and N more"
SEP = " ~~ "  # what parts an events.tsv outcome from its key=value tail: agents.sh's EVENT_SEP
FIELD = re.compile(r"[a-z_]+=\S+")  # a tail field append_event keeps: key [a-z_]+, value with no whitespace
NAME_MAX = 32  # swarm.sh's AGENT_NAME_MAX: agent_name cuts an agent's name to this many characters
BUILDER_ROLES = {"code", "code-risky", "code-sonnet", "docs", "chore", "escalate", "verify"}  # swarm.sh's BUILDER_ROLES
# git's own options that take the next word as their value (git --git-dir <dir> merge ...)
GIT_VALUES = {"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--super-prefix", "--config-env", "--attr-source"}
STORY_MERGES = {"merge", "pull"}  # git subcommands that take a branch in, which _stack-allow check reads
STACK_REFUSED = 3  # _stack-allow check's exit for a refused merge (cmd/swarm/stack_allow.go's stackAllowRefused)
STACK_SECONDS = 10  # how long the binary's check may take before the rule lets the call through
KILL_REFUSED = 3  # _kill-check's exit for a refused kill (cmd/swarm/kill_check.go's killCheckRefused)
KILL_SECONDS = 10  # how long the binary's kill check may take before the rule lets the command through
PIPES = itertools.count()
MESSAGE = """merge-guard: blocked ({}). In a swarm project only `swarm.sh merge <PR URL>`, run alone,
merges a PR (docs/reference.md § Merging). Text that only mentions a merge, such as a PR body, can go
through the Write tool or --body "$(cat <<'EOF' ... EOF)"."""


class Blocked(Exception):
    """A merge any way but a lone swarm.sh merge; its argument names the form."""
    kind = "merge-blocked"

    def message(self):
        return MESSAGE.format(self.args[0])


class Unsafe(Blocked):
    """A command that can lose work; its arguments name the form, the fix and, where the guard can
    write it, the command rewritten in the allowed form, which ends the message on a line of its own."""
    kind = "guard-blocked"

    def message(self):
        text = "merge-guard: blocked ({}). {}.".format(*self.args[:2])
        return text + ("\nRun it as:\n" + self.args[2] if len(self.args) > 2 and self.args[2] else "")


def cd_rewrite(code):
    """code as `cd <dir> || exit 1 && <rest>` when it is `cd <dir>; <rest>`: a leading cd with one
    argument (a bare word, or one quoted with no quote inside), then the code's only ;, and a rest on
    one line that runs no lone & (which would put the cd in a background subshell), is no comment and
    has no backslash (trimming the code could drop an escaped space at its end). None for anything
    else, which keeps the plain refusal."""
    m = SIMPLE_CD.fullmatch(code.strip())
    if not m or code.count(";") != 1 or "\n" in code or "\\" in m.group(2) or LONE_AMP.search(m.group(2)):
        return None
    return "cd %s || exit 1 && %s" % (m.group(1), m.group(2))


class Shell:
    """Just enough of a shell parser to find the simple commands in a Bash call, those in $( ),
    backticks, process substitutions and unquoted heredocs included. Each is a dict: words (quotes
    removed), bodies (its heredocs and here-strings), file (it writes a file), pipe (its pipeline),
    nested (in a substitution) and end (the operator after it)."""

    def __init__(self, s):
        self.s, self.i, self.cmds, self.heredocs = s, 0, [], []

    def new(self, nested, pipe=None):
        cmd = {"words": [], "bodies": [], "file": False, "nested": nested, "end": "",
               "pipe": next(PIPES) if pipe is None else pipe}
        self.cmds.append(cmd)
        return cmd

    def parse(self, nested=False, closes=False):
        """Read commands to the end, or past the ) that closes the $( ) being read (closes). A ( )
        or { } group is one pipeline, so whatever any command in it prints feeds a pipe after it."""
        cmd, depth = self.new(nested), 0
        while self.i < len(self.s):
            c = self.s[self.i]
            if c in " \t":
                self.i += 1
            elif c == "#":
                j = self.s.find("\n", self.i)
                self.i = len(self.s) if j < 0 else j
            elif c in "<>" or self.s.startswith("&>", self.i):
                self.redirect(cmd)
            elif c == ")" and closes and depth == 0:
                self.i += 1
                return
            elif c in "\n;&|()":
                depth += (c == "(") - (c == ")" and depth > 0)
                cmd = self.op(cmd, nested, depth > 0)
            else:
                w = self.word()
                if w in ("{", "}") and not cmd["words"]:
                    depth += 1 if w == "{" else -(depth > 0)
                elif not (w.isdigit() and self.s[self.i:self.i + 1] in ("<", ">")):  # else a redirect's fd
                    cmd["words"].append(w)

    def op(self, cmd, nested, grouped):
        two = self.s[self.i:self.i + 2]
        cmd["end"] = two if two in ("&&", "||", ";;", "|&") else two[:1]
        self.i += len(cmd["end"])
        if cmd["end"] == "\n":
            self.read_heredocs()
        keep = grouped or cmd["end"] in ("|", "|&", "(", ")")
        return self.new(nested, cmd["pipe"] if keep else None)

    def word(self):
        """One word, quotes removed; a substitution in it stays as its source text."""
        out = ""
        while self.i < len(self.s) and self.s[self.i] not in " \t\n;&|()<>":
            c = self.s[self.i]
            self.i += 1
            if c == "\\":
                out += self.s[self.i:self.i + 1].strip("\n")
                self.i += 1
            elif c == "'":
                j = self.s.find("'", self.i)
                j = len(self.s) if j < 0 else j
                out, self.i = out + self.s[self.i:j], j + 1
            elif c == '"':
                out += self.dquote()
            elif c == "`" or (c == "$" and self.s[self.i:self.i + 1] == "("):
                out += self.sub(c)
            else:
                out += c
        return out

    def dquote(self, end='"'):
        """Text up to end (to the end of the text when None), parsing each substitution in it."""
        out = ""
        while self.i < len(self.s):
            c = self.s[self.i]
            self.i += 1
            if c == end:
                break
            if c == "\\" and self.s[self.i:self.i + 1] in ('"', "\\", "$", "`", "\n"):
                out += self.s[self.i].strip("\n")
                self.i += 1
            elif c == "`" or (c == "$" and self.s[self.i:self.i + 1] == "("):
                out += self.sub(c)
            else:
                out += c
        return out

    def sub(self, c):
        """Parse a $( ), <( ), >( ) or backtick substitution's code as nested commands."""
        start = self.i - 1
        if c == "`":
            j = self.s.find("`", self.i)
            j = len(self.s) if j < 0 else j
            inner = Shell(self.s[self.i:j])
            inner.parse(nested=True)
            self.cmds += inner.cmds
            self.i = j + 1
        else:
            self.i += 1
            self.parse(nested=True, closes=True)
        return self.s[start:self.i]

    def redirect(self, cmd):
        op = REDIRECT.match(self.s, self.i).group()
        self.i += len(op)
        if op in ("<", ">") and self.s[self.i:self.i + 1] == "(":
            cmd["words"].append(self.sub(op))
            return
        while self.s[self.i:self.i + 1] in (" ", "\t"):
            self.i += 1
        start = self.i
        target = self.word()
        if op == "<<<":
            cmd["bodies"].append(target)
        elif op.startswith("<<"):
            quoted = any(q in self.s[start:self.i] for q in "'\"\\")
            self.heredocs.append((target, op == "<<-", cmd, quoted))
        elif ">" in op and target not in QUIET and not (op.endswith("&") and re.fullmatch(r"\d*-?", target)):
            cmd["file"] = True

    def read_heredocs(self):
        for delim, strip, cmd, quoted in self.heredocs:
            body = []
            while self.i < len(self.s):
                j = self.s.find("\n", self.i)
                j = len(self.s) if j < 0 else j
                line, self.i = self.s[self.i:j], j + 1
                if (line.lstrip("\t") if strip else line) == delim:
                    break
                body.append(line)
            cmd["bodies"].append("\n".join(body))
            if not quoted:  # bash runs the $( ) and backticks in an unquoted heredoc
                inner = Shell(cmd["bodies"][-1])
                inner.dquote(end=None)
                self.cmds += inner.cmds
        self.heredocs = []


def raw(s):
    """RAW in s seen through quotes and backslashes (mer\"ge, me''rge, mer\\ge), as a shell would run it."""
    return RAW.search(QUOTING.sub("", s))


def text(cmd):
    return " ".join(cmd["words"] + cmd["bodies"])


def check(code, via=""):
    """Raise Blocked, naming the form, when shell code merges a PR other than by a lone swarm.sh merge."""
    sh = Shell(code.strip())
    sh.parse()
    cmds = [c for c in sh.cmds if c["words"] or c["bodies"]]
    for n, cmd in enumerate(cmds):
        fed = [text(c) for c in cmds[:n] if c["pipe"] == cmd["pipe"]] + cmd["bodies"]
        check_cmd(cmd, fed, via, len(cmds) > 1 or via != "" or cmd["nested"] or cmd["end"] == "&")


def check_cmd(cmd, fed, via, joined):
    """One simple command; fed is the text piped or heredoc'd into it."""
    args = list(itertools.dropwhile(ASSIGNMENT.match, cmd["words"]))
    if cmd["file"] and raw(" ".join([text(cmd)] + fed)):
        raise Blocked("a merge written to a file")
    if not args or os.path.basename(args[0]) in MENTIONS:
        return
    for i, w in enumerate(args):
        b, rest = os.path.basename(w), args[i + 1:]
        if b == "gh":
            check_gh(rest, fed, via)
        elif b == "swarm.sh" and rest[:1] == ["merge"] and joined:
            raise Blocked("swarm.sh merge joined to another command" + via)
        elif b == "tee" and raw(" ".join(fed)):
            raise Blocked("a merge written to a file")
        elif b in SHELLS or b == "eval" or INTERPRETER.fullmatch(b):
            check_code(b, rest, fed)


def check_gh(rest, fed, via):
    """gh pr merge, or gh api with a merge in its words or in what is fed to it."""
    args = gh_words(rest)
    if args[:2] == ["pr", "merge"]:
        raise Blocked("gh pr merge" + via)
    if args[:1] == ["api"] and raw(" ".join(rest + fed)):
        raise Blocked("gh api merge" + via)


def gh_words(rest):
    """gh's words with its flags dropped, and the value of a separate -R or --repo (-Ro/r is one flag)."""
    args, value = [], False
    for w in rest:
        if not value and not w.startswith("-"):
            args.append(w)
        value = not value and w in ("-R", "--repo")
    return args


def check_code(b, rest, fed):
    """A shell, eval or an interpreter: its code is the argument after its code flag (-c, -e), and
    whatever reaches its stdin through a pipe, a heredoc or a here-string, flag or not."""
    if b == "eval":
        return check(" ".join(rest), " via eval")
    flag = SHELL_CODE if b in SHELLS else INTERPRETER_CODE
    k = next((k for k, w in enumerate(rest[:-1]) if flag.fullmatch(w)), None)
    if k is not None and b in SHELLS:
        check(rest[k + 1], " via %s %s" % (b, rest[k]))
    elif k is not None and raw(rest[k + 1]):
        raise Blocked("a merge in %s code" % b)
    if raw(" ".join(fed)):
        raise Blocked("a merge fed to %s" % b)


def guard(code, cwd, stories_only=False):
    """Raise Unsafe on a command that can lose work: a cd before ;, git checkout over a file with
    uncommitted changes, git reset --hard, restore or clean dropping work in a swarm project's main
    checkout, a stop signal (kill_check) and, in a swarm agent's session, git moving or resetting the
    main checkout, a kill by pattern (kill_check), a CI wait of its own, a make test of the whole suite
    and a merge of another story's branch (story_merge). With stories_only, for an agent's call outside
    any swarm project, only the last rule runs, and a cd only moves where the commands after it run."""
    home = cwd if os.environ.get("SWARM_AGENT") else None
    sh = Shell(code.strip())
    sh.parse()
    d = cwd  # where the next command runs; None once a cd goes where this cannot tell
    loops = []  # the loops open around the command, innermost last
    for cmd in sh.cmds:
        lead = list(itertools.takewhile(lambda w: ASSIGNMENT.match(w) or w in LEADS, cmd["words"]))
        inner = cmd["words"][len(lead):]
        opens = [w for w in lead if w in LOOPS] + inner[:1] * (inner[:1] in (["for"], ["select"]))
        if opens and [w for w in lead if not ASSIGNMENT.match(w)][-1:] == opens[-1:] and inner[:1] == ["read"]:
            opens[-1] = "read"  # while read: one pass per line read, not a poll
        loops += opens
        if inner[:1] == ["done"]:
            loops = loops[:-1]
        args = list(itertools.dropwhile(lambda w: ASSIGNMENT.match(w) or w in OPENERS, cmd["words"]))
        name = os.path.basename(args[0]) if args else ""
        if home:
            story_git(d, cmd["words"])
        if not stories_only:
            kill_check(d, cmd["words"], home)
        if name == "cd" and not cmd["nested"]:  # a cd in $( ) moves nothing outside it
            if cmd["end"] == ";" and not stories_only:
                raise Unsafe("cd before ;", "If the cd fails, the rest runs where you were: use `cd <dir> || exit 1 &&`", cd_rewrite(code))
            # ponytail: no subshell scoping, so a cd inside ( ) still moves d for the commands after it.
            t = next((w for w in args[1:] if w == "-" or not w.startswith("-")), "~")
            d = None if t == "-" else at(d, t)
        elif stories_only:
            continue
        elif name == "git":
            check_git(d, args[1:], home)
        elif home and polls_checks(d, cmd["words"], LOOPS & set(loops)):
            raise Unsafe("gh pr checks loop", "Wait on CI with `swarm.sh wait-pr <PR URL>` in the background: it exits on red, on a conflict and at a deadline")
        elif home and runs_suite(d, cmd["words"]):
            raise Unsafe("make test with no TESTS", "It runs the whole suite, for an hour or more: run `scripts/select-tests.sh --run` for the tests your change maps to, or `make test TESTS=<files>`. CI's sharded run is the full suite")


def unwrap(d, words):
    """Where words, one simple command run from d, start the command they run, and the folder it runs
    in: (folder, index). It reads past assignments and LEADS before it, and past WRAPPERS with their
    options and values (env -u X, timeout -k 10 600). It follows env's -C and --chdir; the folder is
    None when that cannot be told."""
    k = next((j for j, w in enumerate(words) if not (ASSIGNMENT.match(w) or w in LEADS)), len(words))
    while k < len(words) and os.path.basename(words[k]) in WRAPPERS:
        b, k = os.path.basename(words[k]), k + 1
        while k < len(words):
            w, name, eq, value = words[k], *words[k].partition("=")
            if w in WRAPPER_DIRS and k + 1 < len(words):
                d, k = at(d, words[k + 1]), k + 2
            elif name in WRAPPER_DIRS and eq:
                d, k = at(d, value), k + 1
            elif w in WRAPPER_VALUES:
                k += 2
            elif w.startswith("-") or ASSIGNMENT.match(w) or (b == "timeout" and DURATION.fullmatch(w)):
                k += 1
            else:
                break
    return d, k


def polls_checks(d, words, looped):
    """Whether words, one simple command run from d, are a gh pr checks that polls: in a while or until
    loop (looped), or with --watch. It reads past what unwrap reads past (timeout 600 gh pr checks)."""
    gh = words[unwrap(d, words)[1]:]
    return (bool(gh) and os.path.basename(gh[0]) == "gh" and gh_words(gh[1:])[:2] == ["pr", "checks"]
            and (bool(looped) or any(w.startswith("--watch") for w in gh)))


def runs_suite(d, words):
    """Whether words, one simple command run from d, run make's test target with no TESTS= (or an
    empty one; the last one counts) where make runs in a checkout with SELECT_TESTS. It reads past
    what unwrap reads past (assignments, LEADS, WRAPPERS with their options and values) to make, and
    follows env's -C and --chdir, and make's -C and --directory. False when that folder cannot be told."""
    d, k = unwrap(d, words)
    if k >= len(words) or os.path.basename(words[k]) not in MAKES:
        return False
    value, targets, k = "", [], k + 1
    for w in words[:k - 1]:
        value = w[len("TESTS="):] if w.startswith("TESTS=") else value
    while k < len(words):
        w, k = words[k], k + 1
        name, eq, attached = w.partition("=")
        if w.startswith("TESTS="):
            value = attached
        elif w in MAKE_VALUES and k < len(words):
            d, k = (at(d, words[k]) if w in MAKE_DIRS else d), k + 1
        elif w.startswith("--") and eq and name in MAKE_DIRS:
            d = at(d, attached)
        elif w.startswith("-C") and len(w) > 2:
            d = at(d, w[2:])
        elif not (w.startswith("-") or ASSIGNMENT.match(w)):
            targets.append(w)
    return "test" in targets and not value and d is not None and os.path.isfile(os.path.join(d, SELECT_TESTS))


def kill_check(d, words, home):
    """Raise Unsafe when the swarm binary's `_kill-check <lead|agent> <words>` (cmd/swarm/kill_check.go)
    refuses words, one simple command run from d, read past its assignments and LEADS (the binary reads
    the wrappers, env and timeout among them, with their options): in every session a
    stop signal, and in an agent's (home set) a pkill, a killall and a kill by pattern or of PID 0 or a
    negative PID. It asks only when a word, or a part of one between spaces or SEPARATORS with its
    quotes and backslashes dropped (env -S "'kill' -STOP 1"), ends in kill or killall (/bin/kill,
    pkill, env -Skill).
    With no
    binary, a check past KILL_SECONDS, an error of the rule's own or any exit but KILL_REFUSED with a form
    and a reason, it lets this command through and leaves the other rules to run, as story_git does."""
    if not any(t.translate(UNQUOTE).endswith(KILL_ENDS) for w in words for t in SEPARATORS.sub(" ", w).split()):
        return
    b = sys.argv[3] if len(sys.argv) > 3 else ""
    if not (b and os.path.isfile(b) and os.access(b, os.X_OK)):
        return
    try:
        k = next((j for j, w in enumerate(words) if not (ASSIGNMENT.match(w) or w in LEADS)), len(words))
        r = subprocess.run([b, "_kill-check", "agent" if home else "lead", *words[k:]], stdin=subprocess.DEVNULL,
                           capture_output=True, text=True, timeout=KILL_SECONDS)
    except Exception:
        return
    form, _, reason = r.stdout.strip().partition("\n")
    if r.returncode == KILL_REFUSED and form and reason:
        raise Unsafe(form, reason)


def check_git(d, words, home):
    """One git command run from d; home is the call's cwd in a swarm agent's session, else None."""
    d, words, _ = git_args(d, words)
    if d is None or not words:
        return
    sub, rest = words[0], words[1:]
    if home and not reads_only(sub, rest) and (sub in MOVES or (sub == "reset" and "--hard" in rest)):
        here, ours = git_dirs(d), git_dirs(home)
        if here and ours and here[0] == ours[1]:
            raise Unsafe("git %s in the main checkout" % sub,
                         "A swarm agent never moves or resets the project's main checkout: run it in a worktree")
    hard = sub == "reset" and "--hard" in rest
    lost = main_drops(d, sub, rest) if (sub in DROPS or hard) and not reads_only(sub, rest) else []
    if lost:
        more = len(lost) - SHOWN
        named = ", ".join(lost[:SHOWN]) + (" and %d more" % more if more > 0 else "")
        raise Unsafe("git %s would drop work in the main checkout" % ("reset --hard" if hard else sub),
                     "It drops %s: commit them in a board PR, or back them up with cp" % named)
    if sub == "checkout" and drops_changes(d, rest):
        raise Unsafe("git checkout over uncommitted changes",
                     "git checkout drops them: back up with cp, then restore from the copy")


def git_args(d, words):
    """git's words past its own options, from its subcommand on, the folder it runs in (d, or where -C
    moves it; None when that cannot be told) and those options as given. An option in GIT_VALUES takes
    the next word as its value, unless = joins it."""
    k = 0
    while k < len(words) and words[k].startswith("-"):  # git's own options, before the subcommand
        if words[k] == "-C" and k + 1 < len(words):
            d = at(d, words[k + 1])
        k += 2 if words[k] in GIT_VALUES else 1
    return d, words[k:], words[:k]


def story_git(d, words):
    """story_merge for words, one simple command run from d in an agent's session, when it is a git
    merge or pull: read past what unwrap reads past (if git merge ..., env X=1 git merge ...,
    timeout 60 git pull ...) and git's own options. An error of the rule's own, a binary that cannot
    run or a check past STACK_SECONDS, lets this command through and leaves the other rules to run on
    the rest of the call."""
    d, k = unwrap(d, words)
    if d is None or k >= len(words) or os.path.basename(words[k]) != "git":
        return
    at_d, words, opts = git_args(d, words[k + 1:])
    if at_d is not None and words[:1] and words[0] in STORY_MERGES:
        try:
            story_merge(d, opts, at_d, words)
        except Unsafe:
            raise
        except Exception:
            pass


def story_merge(d, opts, at_d, words):
    """Raise Unsafe when an agent's git <opts> <words> (merge or pull), run from d, takes in another
    story's branch that no Stacked line or restack nudge named for the branch it merges into: the
    branch git <opts> reads from d, so -C, --git-dir and --work-tree count. The binary decides, as
    `_stack-allow check <project> <branch> <words>` (cmd/swarm/stack_allow.go), from the project's
    .swarm/stack/<slug>. The project is the board that started the agent (SWARM_PROJECT, which
    swarm.sh sets for every agent and which a story in another repo needs), else the one the checkout
    git <opts> works in is in (at_d, where -C moves the call, when git cannot say). A call none of whose words says story/ never reaches the binary. With no
    binary, or any exit but STACK_REFUSED, it allows, as the other rules here fail open."""
    if not any("story/" in w for w in words[1:]):
        return
    b = sys.argv[3] if len(sys.argv) > 3 else ""
    p = os.environ.get("SWARM_PROJECT") or ""
    if not (os.path.isabs(p) and os.path.isdir(p)):
        top = (git(d, *opts, "rev-parse", "--show-toplevel") or "").strip()
        p = project(top or at_d)
        p = p and (main_checkout(p) or p)
    if not (b and os.path.isfile(b) and os.access(b, os.X_OK)) or not p:
        return
    branch = (git(d, *opts, "symbolic-ref", "--quiet", "--short", "HEAD") or "").strip()
    r = subprocess.run([b, "_stack-allow", "check", p, branch, *words], stdin=subprocess.DEVNULL,
                       capture_output=True, text=True, timeout=STACK_SECONDS)
    if r.returncode == STACK_REFUSED and r.stdout.strip():
        raise Unsafe("merge of another story's branch", r.stdout.strip())


def reads_only(sub, rest):
    """git stash list or show, or git clean whose last -n, --dry-run or --no-dry-run is a dry run:
    they change nothing."""
    if sub == "stash":
        return rest[:1] in (["list"], ["show"])
    dry = False
    for w in clean_args(rest)[0] if sub == "clean" else []:
        if w == "-n" or long_option(w, "--dry-run"):
            dry = True
        elif long_option(w, "--no-dry-run"):
            dry = False
    return dry


def clean_args(rest):
    """git clean <rest> as its options, a cluster split into one word each and -e or --exclude
    joined to its pattern (-e<pattern>, --exclude=<pattern>), and its paths."""
    opts, paths, k = [], [], 0
    while k < len(rest):
        w, k = rest[k], k + 1
        if w == "--":
            return opts, paths + rest[k:]
        if w.startswith("--"):
            if "=" not in w and long_option(w, "--exclude") and k < len(rest):
                w, k = w + "=" + rest[k], k + 1
            opts.append(w)
        elif w.startswith("-") and len(w) > 1:
            flags, e, pattern = w[1:].partition("e")  # -e takes a pattern: the rest of the word, or the next one
            if e and not pattern and k < len(rest):
                pattern, k = rest[k], k + 1
            opts += ["-" + c for c in flags] + ["-e" + pattern] * (e == "e")
        else:
            paths.append(w)
    return opts, paths


def long_option(w, name):
    """Whether w is the long option name, or a prefix of it git takes (--dry for --dry-run)."""
    w = w.split("=")[0]
    return len(w) > 2 and name.startswith(w)


def drops_changes(d, rest):
    """Whether git checkout <rest>, run in d, overwrites a change: an unstaged one, or a staged one
    too when it checks out from a commit (HEAD -- f, main f). A conflicted path is not counted."""
    if "--" in rest:
        k = rest.index("--")
        src, paths = [w for w in rest[:k] if not w.startswith("-")], rest[k + 1:]
    else:
        paths = [w for w in rest if not w.startswith("-")]
        src = paths[:1]  # git reads the first word as a commit when it names one
    if not paths:
        return False
    commit = any(git(d, "rev-parse", "--verify", "--quiet", w + "^{tree}") for w in src)
    return bool(overwrites(d, paths, commit))


def overwrites(d, paths, staged):
    """The files under paths, run in d, whose change a checkout or restore overwrites: an unstaged
    one, or a staged one too when staged. A conflicted path is not counted."""
    return [line[3:] for line in status(d, paths) if line[:2] not in UNMERGED and (staged or line[1] != " ")]


def status(d, paths=()):
    """git status --porcelain's lines for tracked files in d with a change, under paths when given."""
    # --no-optional-locks: a status that refreshes the index would take index.lock from another git.
    return (git(d, "--no-optional-locks", "status", "--porcelain", "--untracked-files=no", "--", *paths)
            or "").splitlines()


def main_drops(d, sub, rest):
    """The files git reset --hard, restore or clean <rest>, run in d, drops in a swarm project's main
    checkout: for reset each tracked file with a change, and each untracked or ignored one in the way
    of a file the commit it resets to has (it keeps the rest); for a restore of the working tree each
    file with a change it overwrites, and with --source each untracked or ignored one in the way of a
    file it writes; and each one clean's own dry run lists, ignored ones too under -x or -X. None in a
    worktree or outside a swarm project."""
    dirs = git_dirs(d)
    if not dirs or not os.path.isfile(os.path.join(dirs[0], ".claude", "swarm", "config")) \
            or not os.path.isdir(os.path.join(dirs[0], ".git")):  # a linked worktree's .git is a file
        return []
    if sub == "reset":
        target = next((w for w in rest if not w.startswith("-")), "HEAD")
        return list(dict.fromkeys([line[3:] for line in status(d)] + displaced(dirs[0], target)))
    if sub == "clean":
        out = git(d, "--no-optional-locks", "clean", *dry_run(rest)) or ""
        return [line[len("Would remove "):] for line in out.splitlines() if line.startswith("Would remove ")]
    worktree, staged, source, paths = restore_args(rest)
    if any(w.startswith("--pathspec-from-file") for w in rest):
        paths = [":/"]  # the paths are in a file: a change anywhere in the checkout counts
    if not (worktree and paths):
        return []
    # The source's files the paths name, as root-relative paths: ls-files matches pathspecs as restore does.
    named = git(d, "ls-files", "--full-name", "-z", "--with-tree=" + source, "--", *paths) if source else None
    extra = displaced(dirs[0], source, set(named.split("\0"))) if named else []
    return list(dict.fromkeys(overwrites(d, paths, staged) + extra))


def displaced(top, target, keep=None):
    """The files in top that the index lacks, untracked or ignored, that writing commit target's
    files deletes or overwrites: each one in the way of a file target has and the index lacks, of
    those in keep when given. That is a folder at the file's path, a file at one of its folders, or a
    file at its path with other content; a file that cannot be hashed counts as other content."""
    index = set((git(top, "ls-files", "-z") or "").split("\0"))
    blobs = {}  # path: the blob the commit has there, for each path the index lacks
    for e in (git(top, "ls-tree", "-r", "-z", target) or "").split("\0"):
        meta, _, path = e.partition("\t")
        if path and path not in index and (keep is None or path in keep):
            blobs[path] = meta.split()[-1]
    lost, same = [], []
    for path in blobs:
        here = os.path.join(top, path)
        folders = [path[:i] for i, c in enumerate(path) if c == "/"]
        if os.path.isdir(here) and not os.path.islink(here):
            lost.append(path)
        elif os.path.lexists(here):
            same.append(path)
        else:
            lost += [f for f in folders if f not in index and os.path.lexists(os.path.join(top, f))
                     and not os.path.isdir(os.path.join(top, f))]
    # One path per hash-object: a path it cannot read fails the call, and must not hide the others.
    return lost + [p for p in same if (git(top, "hash-object", "--", p) or "").strip() != blobs[p]]


def restore_args(rest):
    """git restore <rest> as (working tree, index, source, paths): it writes the working tree unless
    --staged (-S) comes without --worktree (-W), and the index with --staged, from --source (-s) when
    given. Long options may be cut short."""
    staged = worktree = False
    source, paths, k = None, [], 0
    while k < len(rest):
        w, k = rest[k], k + 1
        if w == "--":
            return worktree or not staged, staged, source, paths + rest[k:]
        if w.startswith("--"):
            name, eq, value = w.partition("=")
            staged |= long_option(name, "--staged")
            worktree |= long_option(name, "--worktree")
            takes, attached = long_option(name, "--source") and not long_option(name, "--staged"), eq == "="
        elif w.startswith("-") and len(w) > 1:
            flags, s, value = w[1:].partition("s")  # -s takes the source: the rest of the word, or the next one
            staged |= "S" in flags
            worktree |= "W" in flags
            takes, attached = s == "s", value != ""
        else:
            paths.append(w)
            continue
        if takes:
            if not attached and k < len(rest):
                value, k = rest[k], k + 1
            source = value
    return worktree or not staged, staged, source, paths


def dry_run(rest):
    """git clean <rest> as a dry run that lists all it would remove, and never removes: -n first and
    last among the options (the last of -n and --no-dry-run wins), -i (it asks), -q (it lists
    nothing) and --no-dry-run dropped, -f kept, since -ff lists nested repositories too."""
    opts, paths = clean_args(rest)
    drop = ("--interactive", "--quiet", "--no-dry-run")
    keep = [w for w in opts if w not in ("-i", "-q") and not any(long_option(w, n) for n in drop)]
    return ["-n"] + keep + ["-n", "--"] + paths


def at(d, path):
    """path from directory d, with ~ and $VARs expanded; None when that cannot be told."""
    p = os.path.expandvars(os.path.expanduser(path))
    if "$" in p or "`" in p or (d is None and not os.path.isabs(p)):
        return None
    return os.path.normpath(os.path.join(d or "/", p))


def git(d, *args):
    """git's output, run in d, or None when it fails. LC_ALL=C keeps its messages in English."""
    try:
        return subprocess.run(["git", "-C", d, *args], capture_output=True, text=True, check=True,
                              env=dict(os.environ, LC_ALL="C")).stdout
    except (OSError, subprocess.CalledProcessError):
        return None


def git_dirs(d):
    """The checkout d is in and its repository's main checkout, or None outside a git repository."""
    out = git(d, "rev-parse", "--path-format=absolute", "--show-toplevel", "--git-common-dir")
    if not out:
        return None
    top, common = out.split("\n")[:2]
    return os.path.realpath(top), os.path.realpath(os.path.dirname(common))


def main_checkout(d):
    """d as it sits in its repo's main checkout, as swarm.sh's main_checkout; None outside git."""
    dirs = git_dirs(d)
    return dirs and dirs[1] + d[len(dirs[0]):]


def swarm_dir(d):
    """The nearest folder at or above d with a .claude/swarm/ (swarm.sh init makes it), or None."""
    while d and not os.path.isdir(os.path.join(d, ".claude", "swarm")):
        d = None if d == os.path.dirname(d) else os.path.dirname(d)
    return d


def project(cwd):
    """The swarm project cwd is in: looked for from cwd, then from its main checkout, since a story
    worktree sits beside its repo and has no untracked .claude/swarm/."""
    d = os.path.realpath(cwd)
    return swarm_dir(d) or swarm_dir(main_checkout(d))


def agent_board():
    """The board that started a swarm agent, SWARM_PROJECT as swarm.sh sets it, when it holds a
    .claude/swarm/config; None in the lead's session (no SWARM_AGENT) or when it names none. A story
    whose repo: is another repo has its worktree outside every swarm project, where only story_merge
    reads the call, through this board."""
    p = os.environ.get("SWARM_PROJECT") or ""
    if os.environ.get("SWARM_AGENT") and os.path.isabs(p) and os.path.isfile(os.path.join(p, ".claude", "swarm", "config")):
        return os.path.realpath(p)
    return None


def forbidden(d):
    """d, a main checkout, is the checkout the tests run from (SWARM_FORBID_PROJECT, which
    tests/test_helpers.sh and scripts/test.sh set), compared by physical path as swarm.sh compares it."""
    f = os.environ.get("SWARM_FORBID_PROJECT")
    return bool(f) and os.path.isdir(f) and os.path.realpath(f) == os.path.realpath(d)


def agent_slug(name, role):
    """The story an agent's name stands for, by agents.sh's agent_fields rule as far as the hook can
    follow it without the board; empty for none. role is the agent's agents.tsv role, "" with no line
    and None with agents.tsv unread. A name that may have been cut (agent_name cuts at NAME_MAX
    characters) gives none, and so does s<not a letter>..., which only the board can settle. A building
    role keeps the whole name. Otherwise review-<slug> gives <slug> and conduct-<epic> <epic> when the
    role is review or conduct or unknown, and the backlog's conductor (conduct-backlog-...) gives none.
    With the role unknown any other name is the slug, as a builder's is; with any other role it is none."""
    if len(name) >= NAME_MAX or re.match(r"s[^a-z]", name):
        return ""
    if role in BUILDER_ROLES:
        return name
    if name.startswith("conduct-backlog-"):
        return ""
    m = re.fullmatch(r"(review|conduct)-(.+)", name)
    if m and role in (m.group(1), "", None):
        return m.group(2)
    return "" if role else name


def agent_fields(d):
    """slug= and role= for a swarm agent's call (SWARM_AGENT names it); none from the lead's session.
    The role is column 2 of the name's newest line in d's .swarm/agents.tsv, as tell_gone reads it,
    and the slug is agent_slug's for the name and that role. A field it cannot read is left out."""
    name = os.environ.get("SWARM_AGENT") or ""
    if not name:
        return []
    role = None
    try:
        with open(os.path.join(d, ".swarm", "agents.tsv"), encoding="utf-8") as f:
            role = ""
            for line in f:
                c = line.rstrip("\n").split("\t")
                if len(c) > 2 and c[2] == name:
                    role = c[1]
    except Exception:
        role = None
    slug = agent_slug(name, role)
    return (["slug=" + slug] if slug else []) + ([] if role is None else ["role=" + role])


def version_field():
    """version= from the plugin's .claude-plugin/plugin.json, whose path the shell passes as the
    second argument; nothing when it cannot be read or holds no version."""
    try:
        with open(sys.argv[2], encoding="utf-8") as f:
            v = json.load(f).get("version")
        return ["version=" + v] if isinstance(v, str) else []
    except Exception:
        return []


def record(d, outcome):
    """Append the incident to events.tsv in record_event's five fields: time, command, target, the
    actor's pane, outcome. The outcome, one of the guard's own forms, which never hold SEP, ends in
    append_event's tail: SEP, then agent_fields' and version_field's fields, each FIELD-shaped.
    A worktree logs to its main checkout, as swarm.sh does, and the checkout the tests run from gets
    nothing. Any failure here, of a read or of the write, is caught: it never changes the verdict."""
    try:
        d = main_checkout(d) or d
        if forbidden(d):
            return
        tail = " ".join(x for x in agent_fields(d) + version_field() if FIELD.fullmatch(x))
        fields = [time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()), "incident", "-",
                  os.environ.get("HERDR_PANE_ID") or "-", outcome + (SEP + tail if tail else "")]
        os.makedirs(os.path.join(d, ".swarm"), exist_ok=True)
        with open(os.path.join(d, ".swarm", "events.tsv"), "a") as f:
            f.write("\t".join(re.sub(r"[\t\n\r]", " ", x) for x in fields) + "\n")
    except Exception:
        pass


def main():
    try:
        call = json.load(sys.stdin)
        code = (call.get("tool_input") or {}).get("command")
        cwd = os.path.realpath(call.get("cwd") or os.getcwd())
        d = project(cwd)
        stories_only = not d
        d = d or agent_board()
        if not d or not isinstance(code, str):
            return 0
        if not stories_only:
            check(code)
        try:
            guard(code, cwd, stories_only)
        except Unsafe:
            raise
        except Exception:  # the lose-work rules fail open: an error of theirs never refuses a call
            pass
    except Blocked as b:
        record(d, "%s: %s" % (b.kind, b.args[0]))
        print(b.message(), file=sys.stderr)
        return 2
    except Exception as e:  # fail closed when the call says merge: nothing here vouches for it
        if sys.argv[1:2] != ["merge"]:
            return 0
        print("merge-guard: the check failed (%s), so a call that says merge is refused" % type(e).__name__,
              file=sys.stderr)
        return 2
    return 0


sys.exit(main())
PY

# The swarm binary, by bin/lib/binary.sh's binary_find rule as lead-stop.sh writes it: SWARMDEV_BIN when it
# is set (a bare name is a file in the cwd, never a PATH lookup), else <root>/swarm. The rule that reads
# it checks that it is an executable file.
if [[ -n "${SWARMDEV_BIN+set}" ]]; then bin="${SWARMDEV_BIN}"; else bin="$(dirname "$0")/../swarm"; fi
[[ "${bin}" == */* ]] || bin="./${bin}"
python3 -I -c "${prog}" "${says}" "$(dirname "$0")/../.claude-plugin/plugin.json" "${bin}" <<< "${input}"
rc=$?
[[ ${rc} -ne 0 && ${rc} -ne 2 ]] || exit "${rc}"
cannot_run "the check exited ${rc}"
