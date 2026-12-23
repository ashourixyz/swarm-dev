# shellcheck shell=bash

# The readers of this project's panes and of its agents' sessions are Go, which the binary's entries
# run (binary_run):
#   internal/panes: the tab records STATE_DIR keeps for the panes this project opened (PaneRecords,
#     FirstRecord), where a pane sits (Labels.PaneWhere) and an agent's state (AgentState: its session's
#     word, else herdr's for codex, no session recorded or a retired <name>-done).
#   internal/sessions: Claude Code's own list and each agent's transcript, by the session id SessionID
#     reads from agents.tsv: SessionState, LoginExpired, IsPrompt and TurnSince.
#   internal/screen: what a pane shows: Claude Code's usage-limit dialog (UsageLimit), its input box and a
#     brief left unsent in it (InputBox, UnsentBrief), and what a stuck pane waits on (StuckKind).
#   internal/signing: whether the signer git uses in a worktree can sign its uncommitted work
#     unprompted (Probe), which the stall reads' sign hold asks (cmd/swarm/stall_reads.go).
#   internal/statusagents: status's Agents rows (the binary's _status-agents entry), which show an idle
#     Claude agent whose login expired as auth, and one whose pane is on the usage-limit screen as usage-limit.

# The stall rule and agent-to-story mapping that `wait --stall` and its readers share live in the
# binary's internal/stall, which the wait (cmd/swarm/wait.go) and the stall reads (cmd/swarm/stall_reads.go)
# run in process. herdr gives no time an agent entered its state, so a builder's last sign of life
# stands in for it.
#   stall.StoryFor -> the slug whose agent is <name> (cut at 32 characters, any -doneN dropped),
#     preferring a story not done, over the board's story rows. None if none.
#   stall.SignTime -> an events.tsv line's epoch when it is a sign of life, else none. A
#     nudge is not one, so `nudge` and `resume` (wait's), `resend` (wait --lead's Enter on a brief left in
#     an idle pane's input box) and `tell:nudge` (the lead's) lines are skipped, as are
#     `tell:note` lines (a note the lead left a conductor says nothing about whether it works), and so
#     is any other tell whose outcome is not ok: it never reached the builder. A `board-pr:<step>`
#     line is the lead's board edit, whose name may be a story's slug, so it is never one either, and
#     nor is a `usage-limit` line (wait's, about the agent) or an `incident` line, which wait and close write about the agent, not the agent itself,
#     or a `pr-opened` or `first-green` line, which watch and wait-pr write when they see the PR open or go green.
#   stall.LastSeen -> each target's newest sign of life in events.tsv, read once.
#   stall.Age -> minutes before now of the newest
#     of: the slug's or the name's last seen (started, findings sent ...) and each of signs: epoch seconds (a
#     worktree's last commit or edit, an agent's newest own work in its session log or its subagents'
#     logs, the time a wait began) or ISO times (a PR's updatedAt). None when there is no sign at all.
#   A working builder whose age reaches stall_minutes is stalled?.

# own_panes — the herdr panes this project opened (next_pane records "<pane> [name]" per tab in
# STATE_DIR), one a line. herdr lists every project's agents; a pane id says which are this project's.
# The binary's _own-panes entry (cmd/swarm/agentnames.go, internal/agentnames' OwnPanes) reads each
# regular file there and keeps only lines shaped like a tab record, so codex briefs, watch-seen and
# .tmp files name no pane. It always succeeds.
own_panes() { ( binary_run _own-panes "${STATE_DIR}" ) 2>/dev/null || true; }

require_herdr() { [[ "${HERDR_ENV:-}" == 1 ]] || die "not running inside a herdr pane (HERDR_ENV != 1)"; }

# require_trusted <cwd> — stop unless Claude Code already trusts <cwd>. In an untrusted folder,
# Claude Code opens its "do you trust this folder?" prompt, and the agent stalls there unseen.
# Claude Code keys trust on the git root, and for a worktree on its main checkout, so a new story
# worktree is covered once its repo is trusted. Outside git, a trusted ancestor covers it. Trust
# lives in ~/.claude.json, which every running session rewrites, so this only reads it; if the
# file cannot be read, the start goes ahead. The binary's _require-trusted entry (cmd/swarm/trusted.go)
# finds the root (internal/trust/root.go), reads the file, decides and prints the die line: one process start.
require_trusted() { binary_run _require-trusted "$1" "${CLAUDE_CONFIG_DIR:-${HOME}}/.claude.json" || exit 1; }

CLAUDE_CHECKED=""   # set once require_claude passes, so a run checks once

# require_claude [min] — stop unless the installed Claude Code is <min> (default the binary's
# startcheck.MinClaude) or later. When the caller is a Claude session herdr knows (the pane it runs in,
# HERDR_PANE_ID), that session must also be in Claude Code's own list, or the readers would find no
# agent there. From a plain shell with no session, only the version is checked. The binary's
# _require-claude entry (cmd/swarm/startcheck.go, internal/startcheck) checks and dies. Once a check
# passes, later calls in the same run return at once: `story` checks before its worktree (goal_preflight's
# _goal-preflight, with goal on for internal/goal's MinClaude), then start_agent hands CLAUDE_CHECKED to
# the binary's start, which checks again only when it is empty.
# shellcheck disable=SC2120 # another file's callers pass it
require_claude() {
  [[ -z "${CLAUDE_CHECKED:-}" ]] || return 0
  binary_run _require-claude ${1:+"$1"} || exit 1
  CLAUDE_CHECKED=1
}

HERDR_CHECKED=""   # set once require_herdr_version passes, so a run checks once

# require_herdr_version — stop unless herdr --version (`herdr 0.9.5`) names the binary's
# startcheck.MinHerdr or later; one that names no version stops it too. The binary's
# _require-herdr-version entry (cmd/swarm/startcheck.go) checks and dies.
require_herdr_version() {
  [[ -z "${HERDR_CHECKED}" ]] || return 0
  binary_run _require-herdr-version || exit 1
  HERDR_CHECKED=1
}

# PANE_WORKSPACE: the workspace next_pane opens in when its caller names one, else empty. No bash caller names
# one now: the conduct entry's start (cmd/swarm/conduct.go) names the conductor's in process.
PANE_WORKSPACE=""

# next_pane <tab-label> <cwd> [name] — a fresh shell pane in a tab with room, creating tabs as needed, in
# PANE_WORKSPACE when set, else in this project's `<project> · lead-agents` for an agent the lead starts,
# else in HERDR_WORKSPACE_ID, so a conductor's agents stay in its workspace. The binary's _next-pane
# (internal/nextpane) decides and opens it, pruning each tab record of the panes herdr no longer has,
# and finding or making the lead-agents workspace under .swarm/lead/agents-workspace.lock; its header
# says how. It prints the pane, or dies with why.
next_pane() {
  binary_run _next-pane "${PROJECT_DIR}" "${STATE_DIR}" "${LEAD_DIR}" "${WORKSPACE_SEP}" "${PANES_PER_TAB}" "${PANE_WORKSPACE}" "$@"
}

# AGENT_ENV: the variables every agent starts with besides those AGENT_PREFIXES name (the locale,
# swarm.sh's own SWARM_* settings, SWARM_PROJECT as PROJECT_DIR, absolute, and the XDG_* directories),
# each with swarm.sh's own value when it has one: the env-allowlist spike's (herdr 0.9.1); where
# claude, codex, gh, git and gpg keep their logins, config and logs; the session bus, through which
# gh's keyring token and git-credential-libsecret reach the Secret Service on Linux; the ssh agent's
# socket and git's ssh command, so a push works; the proxy and CA settings, so an agent behind a
# proxy or an intercepting CA reaches GitHub; and which provider and model Claude Code uses (Bedrock,
# Vertex, Foundry), whose credentials come from the provider's own login or profile files. Settings
# and paths, not secrets (a proxy URL with a password in it passes too). Any other variable reaches
# an agent only by name, through a story's env: (story_env) or agent_env (agent_env_names). AGENT_SET are the ones swarm.sh sets for
# every agent itself (clean_env).
# HERDR_PANE_ENV: herdr's variables for a pane, which the agent's swarm.sh and herdr's hooks read.
# Only the new pane's shell has its values, so the launch line names them and that shell expands them.
# The four lists, and ZDOT_ENV and ZDOT_PROFILE, live once, in internal/agentenv/lists.txt, which the
# Go embeds (agentenv.Load). agent_lists reads it below, once, when this file is sourced.

# agent_lists <file> — set AGENT_ENV, AGENT_PREFIXES, AGENT_SET, HERDR_PANE_ENV, ZDOT_ENV and
# ZDOT_PROFILE from <file>'s NAME=value lines, # lines and blank lines skipped, with builtins only, so
# sourcing starts no process. A file it cannot read, a key missing, doubled, empty or unknown, or a
# list (any key but the two ZDOT_ ones) that is not names with one space between each prints why,
# naming the file, and returns 1, as internal/agentenv's Load refuses the same file, so bash and the
# binary never read two different lists.
agent_lists() {
  local keys="AGENT_ENV AGENT_PREFIXES AGENT_SET HERDR_PANE_ENV ZDOT_ENV ZDOT_PROFILE" seen=" " line k n=0 why=""
  local names='^[A-Za-z_][A-Za-z0-9_]*( [A-Za-z_][A-Za-z0-9_]*)*$'
  [[ -f "$1" && -r "$1" ]] || { echo "swarm: $1: it cannot be read" >&2; return 1; }
  while IFS= read -r line || [[ -n "${line}" ]]; do
    n=$((n + 1)); k="${line%%=*}"
    [[ -n "${line}" && "${line}" != "#"* ]] || continue
    if [[ "${line}" != *=* || "${k}" == *[![:upper:]_]* || " ${keys} " != *" ${k} "* ]]; then
      why=":${n}: not one of ${keys}=<value>: ${line}"; break
    elif [[ "${seen}" == *" ${k} "* ]]; then why=":${n}: ${k} is set twice"; break
    elif [[ -z "${line#*=}" ]]; then why=":${n}: ${k} is empty"; break
    elif [[ "${k}" != ZDOT_* && ! "${line#*=}" =~ ${names} ]]; then   # loose-match: ok names is a fixed regex
      why=":${n}: ${k} is not names with one space between each: ${line#*=}"; break
    fi
    printf -v "${k}" '%s' "${line#*=}"; seen+="${k} "
  done < "$1"
  for k in ${keys}; do [[ -n "${why}" || "${seen}" == *" ${k} "* ]] || why=": ${k} is missing"; done
  [[ -z "${why}" ]] || { echo "swarm: $1${why}" >&2; return 1; }
}
agent_lists "${BASH_SOURCE[0]%/*}/../../internal/agentenv/lists.txt" || exit 1
# AGENT_SHELL: what the pane runs once its environment is clean, and (its first word) the agent's
# SHELL. No rc file, which could export a secret again. SWARM_AGENT_SHELL overrides it, for tests.
# resume_file's binary reads it through binary_run's frame; clean_env's binary reads the same override
# (internal/startenv's DefaultShell).
# ponytail: zsh as the spike ran it; a Linux pane with no /bin/zsh needs another shell here.
# shellcheck disable=SC2034 # read in another file
AGENT_SHELL="${SWARM_AGENT_SHELL:-/bin/zsh -f}"
# ENV_READY_MS: how long clean_env waits for a pane's shell to print its marker, which PLAN_START_GRACE
# counts: internal/startenv's EnvReadyWait, which the binary waits, so the two stay equal.
# shellcheck disable=SC2034 # read in another file
ENV_READY_MS=60000
# HERDR_START_MS: how long each of start_agent's herdr agent start tries waits for the agent; binary_run
# hands it to the binary's start (internal/start).
# shellcheck disable=SC2034 # read in another file
HERDR_START_MS=60000
# START_BACKOFF: the seconds before deliver_prompt's first retry of a brief herdr refused because it
# found no agent or pane yet; each later one waits that much longer. internal/start's backoff is the
# same 3 s for a start's own retries.
START_BACKOFF=3
# BRIEF_RETRIES: deliver_prompt's not-found retries: 0, so a tell fails at once. A start's brief gets
# internal/start's notFoundRetries.
BRIEF_RETRIES=0
# OUTER_START_RETRY: set by a caller that starts the agent again itself when a start runs nothing
# (review-agent's and the story command's Go, internal/reviewagent's Start and internal/story's Build, up to STARTS_PER_REVIEW starts, each in a fresh pane), so
# start_agent's own fresh-pane retry stays off and the two never nest. Never from the environment.
OUTER_START_RETRY=""

# story_env <story> — the names under its env:, a one-line [A, B] list, on one line; refused, with the
# reason printed on stdout and 1 returned, for any other form, a name that is no variable name or is
# reserved, and one swarm.sh's environment lacks. The binary's _story-env entry (cmd/swarm/story_env.go,
# internal/agentenv's StoryEnv and Reserved) decides; its header says how.
story_env() { binary_run _story-env "$1"; }

# agent_env_names — agent_env's names that this session has, for every agent of every role, with a
# warning on stderr for each it lacks, and the Foundry and Bedrock names their flags add unasked. The
# binary's _agent-env-names entry (cmd/swarm/story_env.go, internal/agentenv's AgentEnvNames) decides.
agent_env_names() { binary_run _agent-env-names; }

# ZDOT_ENV, ZDOT_PROFILE: the .zshenv and .zprofile in an agent's own ZDOTDIR (clean_env), written
# again whenever a restart restores the agent (resume_file's wrapper). agent_lists sets both from
# internal/agentenv/lists.txt.

# clean_env <pane> <name> <names> [keep] — before an agent starts in <pane>, its shell swaps itself through
# env -i for a launch wrapper: the binary's _clean-env (cmd/swarm/clean_env.go, internal/startenv), the
# wrapper's text internal/agentenv's LaunchText. herdr passes no env and the agent inherits the pane's
# shell, which holds the user's whole environment. The wrapper is a 0600 file under .swarm/launch, so
# no value reaches argv, herdr's typed line or the scrollback. It exports AGENT_ENV, AGENT_PREFIXES'
# variables and <names> with swarm.sh's values (SWARM_PROJECT as PROJECT_DIR), sets AGENT_SET (SHELL
# and ZDOTDIR the agent's own, made afresh at 0700 under .swarm/zdotdir) and SWARM_GH_CALLER to the
# agent's name, so gh-shim logs its calls under it, and unsets SWARM_GH_VIA and SWARM_RUN_TIMED, the
# starting command's, so the agent's own status and next log their rows. story_env has checked
# <names>. A shell that never takes it (no marker within ENV_READY_MS, or herdr refused both runs)
# closes the pane and dies; keep (upgrade's restart, where the pane is the agent's own) leaves the
# pane. A die of the binary's exits here, as die does. The binary's start runs _clean-env's try mode
# in its own process (internal/start), for its retry in a fresh pane.
clean_env() {
  binary_run _clean-env "$$" "$1" "$2" "$3" ${4:+"$4"} || exit 1
}

# resume_refusal <arg>... — when herdr would refuse <arg>... as a resume command, print why and
# succeed: more than 64 arguments or 8 KiB (the command joined, a separator between arguments), or
# an argument with an apostrophe or a control character (herdr's rules; its first word, python3, is a
# plain command name). The binary's _resume-refusal decides (internal/agentenv's ResumeRefusal): exit 0
# when herdr would take it, the reason and exit 3 when it would refuse. Any other exit fails closed:
# upgrade_one runs it in a $(...), where a die would end only that subshell and its && would go on to
# start the agent, so it prints that it could not check as the reason and succeeds, and the caller dies.
# Its own subshell keeps a die of binary_run's from ending the caller's $(...) with 1 the same way.
resume_refusal() {
  local rc=0
  ( binary_run _resume-refusal "$@" ) || rc=$?
  case "${rc}" in
    3) return 0 ;;
    0) return 1 ;;
    *) echo "swarm.sh could not check it, as _resume-refusal exited ${rc}"; return 0 ;;
  esac
}

# RESUME_DIR: resume_file's files, one pair per Claude session. Outside the project, so its path,
# which may hold an apostrophe herdr refuses, is never in a resume command.
# shellcheck disable=SC2034 # read in another file
RESUME_DIR="${CLAUDE_CONFIG_DIR:-${HOME}/.claude}/swarm-dev/resume"

# resume_file <name> <session> <names> <arg>... — what herdr runs to resume agent <name> (Claude
# session <session>) after a restart, in RESUME_DIR: <session>.argv, its resume command <arg>... one
# argument a line, whose --resume the plugin's hooks keep at the pane's own session and attach to
# each report (SWARM_RESUME); and <session>.py, the wrapper that command starts with (python3 -I
# <wrapper> claude --resume ...). A restored pane's shell holds the user's whole environment, so the
# wrapper keeps only the variables clean_env's agent starts with (AGENT_ENV, AGENT_PREFIXES', herdr's
# and <names>), with the restored pane's own values, so no value is written down or put on a command
# line; sets AGENT_SET as clean_env's wrapper does, with SWARM_PROJECT, SWARM_RESUME and gh-shim's
# SWARM_GH_LOG and SWARM_GH_CALLER (its folder first on PATH, so the agent's gh calls log; no
# SWARM_GH_VIA, and no SWARM_RUN_TIMED, as clean_env's wrapper); and execs its arguments. Python, not bash, so neither a BASH_ENV nor an exported
# function in that environment runs before the scrub or changes it, as none can on a first start through env -i. It also makes the
# session's own ZDOTDIR (<session>.zdotdir) afresh at 0700 with clean_env's two files, so nothing
# written there since runs in the restored agent's shells; it empties the folder rather than
# removing it, so two restores at once both finish, and a folder that is not this user's, or holds
# anything else once made, stops the restore before claude starts. Both files 0600,
# and like that folder a session's own, so a later agent of the same name, or its restore, never
# changes them. The binary's _resume-file writes both (cmd/swarm/restore.go), the wrapper's text
# internal/agentenv's RestoreText, each 0600 whatever the umask; the wrapper is still Python that the
# restore runs. A file it cannot write dies, naming the agent and RESUME_DIR.
resume_file() {
  binary_run _resume-file "$1" "$2" "$3" "${SWARM_GH_LOG:-}" "${@:4}" || exit 1
}

# start_agent <tab> <name> <cwd> <role> <prompt-file> [pane-name] [env-names] [model] — an agent in a
# fresh pane with a clean environment, plus the variables <env-names> names, which its caller has checked
# with story_env, and agent_env's, which its restart wrapper keeps too: the binary's _start-agent
# (cmd/swarm/agent.go, internal/start), handed CLAUDE_CHECKED, HERDR_CHECKED, OUTER_START_RETRY and
# PANE_WORKSPACE as its caller holds them, and CALL_LINE for the agents.tsv lock's holder file. [model]
# runs <role> on another model than its policy's, at its policy's effort (restart_fresh's last model). It prints
# `<name> <pane> <kind>:<model>:<effort>`, and a failure exits as die does.
start_agent() { SWARM_CALL_LINE="${CALL_LINE:-}" binary_run _start-agent "${CLAUDE_CHECKED}" "${HERDR_CHECKED}" "${OUTER_START_RETRY}" "${PANE_WORKSPACE}" "$@" || exit 1; }

# codex_web_search <name> <effort> — the web_search value a pane codex starts with, on its first line,
# then the settings it starts with beside its sandbox, one word a line: the binary's _codex-web entry
# (cmd/swarm/codex_web.go). codex_web = off: disabled. live: live, unless the top-level model_provider
# of codex's config.toml (CODEX_HOME, else ~/.codex) is Bedrock, where a turn with search on fails
# ("web search is not supported for this request"): then disabled, with one line on stderr saying why.
# internal/codexstart's Provider reads only that key, so no other line of the file (which may hold a
# provider's token) reaches the shell. Fails when the binary does.
codex_web_search() {
  binary_run _codex-web "$1" "$2" "${CODEX_HOME:-${HOME}/.codex}/config.toml"
}

# CLAUDE_PROJECTS: Claude Code's per-project folders (session transcripts, memory), read by cost, outcomes
# and wait's login check (cmd/swarm/wait.go).
CLAUDE_PROJECTS="${CLAUDE_PROJECTS_DIR:-${CLAUDE_CONFIG_DIR:-${HOME}/.claude}/projects}"

# AGENTS_LOG: one line per agent started (date, role, name, kind, model, effort, session), so
# `cost` can attribute every token to a role. Beside state/, not in it: state/ holds tab records.
AGENTS_LOG="${PROJECT_DIR}/.swarm/agents.tsv"

# SESSIONS_DIR: close's (archive_session's) gzip copies of closed agents' session logs, which cost and outcomes
# read once Claude Code has deleted the original.
# shellcheck disable=SC2034 # read in another file
SESSIONS_DIR="${PROJECT_DIR}/.swarm/sessions"

# session_for_pane <pane> — the Claude session id herdr reports for the agent in <pane>, or nothing:
# the binary's _session-for-pane entry (cmd/swarm/session_for_pane.go), which reads herdr's agent list
# within its sessionForPaneBound. The subshell holds binary_run's die when there is no binary, so the
# || true keeps a caller under set -e going with nothing, as when herdr fails or the list cannot be read.
session_for_pane() {
  ( binary_run _session-for-pane "$1" ) 2>/dev/null || true
}

# recorded_session <name> — <name>'s Claude session id as agents.tsv recorded it (the binary's
# _session-id entry, cmd/swarm/session_state.go), or nothing: none, or a codex agent. The subshell holds
# binary_run's die when there is no binary, so the || true keeps a caller under set -e going with
# nothing.
recorded_session() {
  ( binary_run _session-id "${AGENTS_LOG}" "$1" ) 2>/dev/null || true
}

# claude_agents [err-file] [seconds] — Claude Code's own list of its sessions, as JSON; fails when it
# cannot be read. Its errors go to <err-file>, else nowhere. With <seconds>, the read runs within them
# (within, bin/lib/merge.sh), and a read the deadline cuts off fails with within's 142.
# shellcheck disable=SC2120 # another file's callers pass them
claude_agents() {
  if [[ -n "${2:-}" ]]; then within "$2" claude agents --json 2>"${1:-/dev/null}"; else claude agents --json 2>"${1:-/dev/null}"; fi
}

# session_state <name> [listing] — the state Claude Code reports for <name>'s session (the binary's
# _session-state entry, cmd/swarm/session_state.go, over one claude_agents call, its listing on stdin,
# or over <listing>, one a caller read once for many agents, empty when that read failed): busy, idle,
# waiting[: <waitingFor>], unknown or gone; `herdr` when herdr answers for the agent instead (codex, or
# no session recorded). A reader that fails, or prints nothing, is unknown, never herdr: so is a run
# with no binary, whose die ends only the pipeline it runs in.
session_state() {
  local list read=ok out
  if [[ $# -gt 1 ]]; then list="$2"; [[ -n "$2" ]] || read=failed; else list="$(claude_agents)" || read=failed; fi
  out="$(printf '%s' "${list}" | binary_run _session-state "${AGENTS_LOG}" "$1" "${read}")" || out=""
  echo "${out:-unknown}"
}

# waiting_for <state> — what a waiting agent waits for (internal/agentnames' ReadState's `waiting: <waitingFor>`), or
# "a prompt" when its state does not say.
waiting_for() { local w="${1#waiting: }"; [[ "${w}" != "$1" ]] || w="a prompt"; echo "${w}"; }

# VERSIONS_DIR: the plugin version the agent holding each name started on (a start's record, upgrade).
# shellcheck disable=SC2034 # read in another file
VERSIONS_DIR="${PROJECT_DIR}/.swarm/versions"

# EVENTS_LOG: an append-only audit of every command that changes state, one line each (time, command,
# target, the actor's herdr pane, outcome). Names and paths only, never a brief's or a message's contents;
# outcome alone can hold free text (a reset's or drop's reason, a dialog's answer, a failed command's error).
EVENTS_LOG="${PROJECT_DIR}/.swarm/events.tsv"

# record_event <command> <target> [outcome] — append one line. A log that cannot be written never
# fails the command it records.
record_event() { append_event "$@" || true; }

# EVENT_SEP: what parts the outcome column's free text from its key=value tail (append_event). No
# outcome held it when it was chosen; bin/lib/events_outcome.py's SEP is the same token.
EVENT_SEP=" ~~ "
# EVENT_OUTCOME_AWK: an awk function, outcome(s), that returns column 5 without its tail: the text
# before the first EVENT_SEP, or all of it. Put it in front of an awk program that reads $5. POSIX
# index and substr only, so macOS's awk and Linux's agree.
# shellcheck disable=SC2034 # for the awk readers of events.tsv; tests/events_test.sh reads it
EVENT_OUTCOME_AWK="function outcome(s,  i) { i = index(s, \"${EVENT_SEP}\"); return i ? substr(s, 1, i - 1) : s }"
# EVENT_VERSION: the plugin's version for append_event's version= field, read from
# ${SWARM_HOME}/.claude-plugin/plugin.json with plugin_version (bin/swarm.sh) at the first append, once per
# process (EVENT_VERSION_READ says it was); empty when that read failed or gave no version without whitespace.
EVENT_VERSION=""; EVENT_VERSION_READ=""

# append_event <command> <target> [outcome] [key=value...] — record_event's append, failing when the
# line was not written, for a caller that undoes its own step when it was not. The outcome loses
# every EVENT_SEP it holds (each becomes a space) and a trailing EVENT_SEP without its last space,
# which the tail's EVENT_SEP would complete, and then its trailing spaces; so the tail's EVENT_SEP
# is the first. Fields follow it, space-separated. A pair whose key is not [a-z_]+, or whose value is
# empty or holds whitespace, is left out with a warning on stderr; the line is still written, with the
# valid pairs. Every line ends its tail in version=, the installed plugin's version (EVENT_VERSION),
# after the caller's pairs; a plugin.json that cannot be read gives no version=, never an empty one.
append_event() {
  local x o="${3:-ok}" tail="" cols=() cut="${EVENT_SEP% }"
  if [[ -z "${EVENT_VERSION_READ}" ]]; then
    EVENT_VERSION_READ=1
    EVENT_VERSION="$({ plugin_version < "${SWARM_HOME:-}/.claude-plugin/plugin.json"; } 2>/dev/null)" || EVENT_VERSION=""
    [[ "${EVENT_VERSION}" =~ ^[^[:space:]]+$ ]] || EVENT_VERSION=""
  fi
  o="${o//[$'\t\n\r']/ }"
  while [[ "${o}" == *"${EVENT_SEP}"* || "${o}" == *"${cut}" ]]; do   # loose-match: ok the separator anywhere in the outcome, or at its end
    o="${o//"${EVENT_SEP}"/ }"; o="${o%"${cut}"}"; o="${o%"${o##*[! ]}"}"
  done
  for x in "${@:4}" ${EVENT_VERSION:+"version=${EVENT_VERSION}"}; do
    if [[ "${x}" =~ ^[a-z_]+=[^[:space:]]+$ ]]; then tail+="${tail:+ }${x}"
    else echo "append_event: left out ${x%%[$'\t\n\r']*}: a field is key=value, the key [a-z_]+, the value not empty and with no whitespace" >&2; fi
  done
  for x in "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "${2:--}" "${HERDR_PANE_ID:--}" "${o}${tail:+${EVENT_SEP}${tail}}"; do cols+=("${x//[$'\t\n\r']/ }"); done
  { mkdir -p "${EVENTS_LOG%/*}" && printf '%s\t%s\t%s\t%s\t%s\n' "${cols[@]}" >> "${EVENTS_LOG}"; } 2>/dev/null
}

# name_to_slug <name> <prefix> — the one slug on stdin (a slug a line, or a board file as `board` lists
# it) whose agent name, <prefix><slug> as agent_name cuts it, is <name>: a long epic's conductor runs as
# conduct-<epic> cut at AGENT_NAME_MAX characters, and this maps the cut back. Fails, printing nothing,
# when no slug matches or two share the cut. The binary's _name-slug entry (cmd/swarm/names.go) decides.
name_to_slug() { binary_run _name-slug "$1" "$2"; }

# agent_fields <name> [slug] — the fields an incident or reap line on agent <name> carries, on one line
# for append_event's tail: slug=<slug> role=<role>. A field it cannot know is left out, never empty.
# [slug] is the slug when the call site has it; <name> - or empty is no agent, so only [slug] is given.
# The binary's _agent-fields (cmd/swarm/close_records.go, internal/agentnames' Fields) reads the rest
# from agents.tsv and the board.
agent_fields() { binary_run _agent-fields "$@"; }

# record_incident <name> <outcome> [slug] [key=value...] — record_event's incident line on agent <name>,
# with agent_fields' slug= and role= in its tail, then any key=value fields given.
record_incident() {
  local kv=()
  read -r -a kv <<< "$(agent_fields "$1" "${3:-}")"
  record_event incident "$1" "$2" "${kv[@]+"${kv[@]}"}" "${@:4}"
}

# story_text <slug> — the story file on the board or, once a merge deleted it, its last version in
# the board's git history; nothing when neither has it, or when git fails. The binary's _story-text
# entry reads it (internal/storytext), bounding each git run.
story_text() { binary_run _story-text "$1"; }

# PROMPT_TIMEOUT_MS: how long a prompt has to be taken up (deliver_prompt), and a /goal to show in
# the session log (send_goal). SLOW_PROMPT_TIMEOUT_MS: how long start_agent gives a fable brief in all,
# since fable at xhigh can take over 60 s to show it is working (SWARM_PROMPT_TIMEOUT_MS overrides
# it), and how long a step-up's rung (internal/rung's Start) reads a new rung again before closing it (internal/rung's Late).
PROMPT_TIMEOUT_MS="${SWARM_PROMPT_TIMEOUT_MS:-60000}"
# PROMPT_TIMEOUT_SET: 1 when SWARM_PROMPT_TIMEOUT_MS is set and not empty, which keeps a fable brief on
# SETTLE_READS (start_agent), else 0. binary_run hands it to the binary.
# shellcheck disable=SC2034 # read in another file
{ PROMPT_TIMEOUT_SET=0; [[ -z "${SWARM_PROMPT_TIMEOUT_MS:-}" ]] || PROMPT_TIMEOUT_SET=1; }
# shellcheck disable=SC2034 # read in another file
SLOW_PROMPT_TIMEOUT_MS=300000

# deliver_prompt <name> <prompt-file> [<pane>] [once] — submit the brief and confirm the agent acted on it.
# `agent start` returns once the agent is ready, but a slow starter (Fable at xhigh) could
# still drop a prompt sent at once, leaving it idle at an empty prompt while every later
# `wait` returned immediately. So the submission waits until herdr sees the agent working
# (or blocked on a question), and fails loudly rather than reporting success. It reports the
# prompt taken on evidence: herdr's reply, or the settle's reads (working, blocked, a turn finished
# since, or, for an agent with a Claude session on record, that session showing it: busy or waiting
# when it read idle before the send, else only the prompt in its log since: DELIVER_LINE, else the
# file's first non-blank line). herdr reading it idle or `unclear` does not outweigh that session: a
# new review agent reads so through the turn it is on. It sends it
# again only on evidence it was not taken: the settle found the agent idle or done with no turn
# finished since, and, if herdr sent it, that Claude session, read idle before, showed no sign of it. herdr's screen can
# read idle through a whole turn (plan-hld-command's four findings tells on 2026-10-24, each sent
# twice), so a prompt herdr sent to any other agent (codex, or a session Claude Code does not list
# yet, or reads busy, waiting or not at all) is never sent again: when the settle finds it idle or
# done with no turn finished since, it succeeds with a warning that herdr sent it the brief and did
# not show the turn start. A
# prompt herdr refused before sending fails at once, naming herdr's code; a start's brief refused as
# agent_not_found or pane_not_found is sent again first, up to BRIEF_RETRIES times, START_BACKOFF s
# longer each time. Anything else (no read before the prompt, no status) fails saying it may or may
# not have it (sent_note's words, which start_unclear matches, in internal/prompt's SentNote).
# With once, it is sent a single time and the caller confirms it: a /goal sent again would reset
# a goal that set, and whether it set is in the session log, not in herdr's status.
# The binary's _deliver-prompt entry (cmd/swarm/deliver_prompt.go, internal/prompt's Deliver) does it
# all, with the pane (<pane>, else TELL_PANE, else own_target's, whose die stops it under set -e as
# before) and the caller's DELIVER_LINE, SETTLE_READS and BRIEF_RETRIES passed on. Its failure exits
# as die did, its line on stderr and in the die file.
deliver_prompt() {
  local target="${3:-}"
  [[ -n "${target}" ]] || target="${TELL_PANE:-$(own_target "$1")}"
  binary_run _deliver-prompt "$1" "$2" "${target}" "${4:-}" "${DELIVER_LINE:-}" "${SETTLE_READS}" "${BRIEF_RETRIES}" "${START_BACKOFF}" || exit 1
}

# SETTLE_READS: how many times deliver_prompt reads an agent, 5 s apart: for PROMPT_TIMEOUT_MS, as long
# as a prompt has to be taken up, so a slow starter still idle after herdr's 5 s is not sent it again.
# DEFAULT_SETTLE_READS keeps that value for binary_run to hand the binary, whatever SETTLE_READS a
# caller holds; the binary's start reads it as fable's rule leaves it (prompt.FableReads).
DEFAULT_SETTLE_READS=$((PROMPT_TIMEOUT_MS / 5000 > 1 ? PROMPT_TIMEOUT_MS / 5000 : 1))
SETTLE_READS="${DEFAULT_SETTLE_READS}"

# session_took <name> <mark> <line> [logonly] — succeed when <name>'s Claude session shows it took a
# prompt: Claude Code reads it busy or waiting (one claude_agents call; not with logonly, for a session
# that was not idle before the prompt, which makes no call), or its main log has, past byte
# <mark>, a user prompt (sessions.IsPrompt, not a Task subagent's entry) whose text holds <line>
# (whitespace aside). Not a tool result, an automated prompt or another tell's: a turn the prompt did
# not start writes those too. The binary's _session-took entry (cmd/swarm/session_took.go) decides,
# the listing on its stdin; with no binary, binary_run's die fails it, read as not taken.
session_took() {
  { [[ -n "${4:-}" ]] || claude_agents || true; } \
    | binary_run _session-took "${AGENTS_LOG}" "$1" "${CLAUDE_PROJECTS}" "$2" "$3" "${4:-}" 2>/dev/null
}

# PANE_DIR: per agent, a file kept by pane_check: its pane's checksum, when status or
# wait first saw the pane so (epoch seconds), and the id of the logged stop its turn ended on (stop_id). It
# moves with the agent when it retires (retire_agent), so its renamed pane logs nothing again, and goes
# when a new agent takes its name.
# shellcheck disable=SC2034 # binary_run (bin/lib/binary.sh) hands it to the binary, and lifecycle.sh reads it
PANE_DIR="${PROJECT_DIR}/.swarm/panes"

# pane_stop — read pane text on stdin and print "<line number>\t<kind>\t<prompt>\t<line>" for the stop
# its last turn ended on, nothing for none: no reply (⏺ or ●) and no submitted prompt (`> text`) after
# it. <prompt> is the line number of the last submitted prompt above it, 0 for none. The stop is Claude
# Code's own `API Error:` line (or `API Error (<model>):`), after ⏺ or ● at the margin (api-error), or
# the tool result Claude Code gives for a denial, `Error: Permission for this action was denied by the
# Claude Code auto mode classifier.` (auto-denied). An API error whose status is 400 or 404 and whose
# text names the model is model-error: the provider refused the model the session asks for, so a resume
# in that session fails the same way. The input box at the bottom is not read. The binary's _pane-stop
# entry (cmd/swarm/pane_check.go, internal/screen's Stop) answers.
pane_stop() { binary_run _pane-stop; }

# stop_id <text> <n> <prompt> <line> — a stop's id, <turn>/<line>: the checksum of <text>'s lines from
# the prompt above the stop to the stop (n), `-` with no prompt (0), and the checksum of its line. The
# binary's _stop-id entry (cmd/swarm/pane_check.go, internal/screen's StopID) answers.
stop_id() { binary_run _stop-id "$2" "$3" "$4" <<< "$1"; }

# pane_check <name> <target> — read <target>'s pane once, keep PANE_DIR/<name>, and log a new stop its
# turn ended on (pane_stop, once herdr says <name> is done or idle) as an incident for <name>, with
# <name>'s slug= and role=. The binary's _pane-check entry (cmd/swarm/pane_check.go, internal/panecheck's
# Check) does it all, under PANE_DIR/<name>.lock, so of concurrent readers one logs. It reads herdr itself,
# within 10 s (paneCheckBound), or in the _next-reads arm within the report's deadline and over its one agent
# list. Only the _next-reads arm calls it: the wait runs the same Check in process (cmd/swarm/wait.go). In a
# subshell, so a die in binary_run (no binary) ends only it.
pane_check() {
  [[ -n "$1" ]] || return 0
  ( binary_run _pane-check "$1" "$2" ) > /dev/null || true
}

# stop_kind <name> <target> — print pane_stop's api-error or model-error when <name>'s turn ended
# (herdr says done or idle, though background shells it left open can keep its session busy) on that
# `API Error` line; else print nothing and fail. api_stopped succeeds on either.
# They only read, for next and tell; wait reads through pane_check, which logs the stop. The binary's
# _stop-kind entry (cmd/swarm/pane_check.go, internal/panecheck's StopKind) answers, reading herdr as
# _pane-check does. In a subshell, so a die in binary_run (no binary) ends only it, and fails.
stop_kind() { ( binary_run _stop-kind "$1" "$2" ); }
api_stopped() { stop_kind "$1" "$2" > /dev/null; }

# between_turns <name> [<herdr status> [<session>]] — succeed when <name> is between turns, though
# Claude Code may read its session busy: herdr's status for it (<herdr status>, else agent_status) is
# done or idle, its session's log shows its turn ended (only a check-in on a background task, which
# ends nothing, may follow), and every background task still live there is a swarm.sh wait, watch or
# wait-pr (with shell glue), which returns on its own; a background swarm.sh merge keeps it busy. A conductor that ended its turn
# on its own watch reads so, where internal/bgtasks' Running counts the watch at any age (issue 1502). The session is
# <session>, one the caller read, else the one upgrade_sid finds now (herdr's for the agent's pane, or
# where a /clear moved agents.tsv's), else agents.tsv's. A status other than done or idle fails before
# anything more is read. Inside a report (status, next: REPORT_END set), a probe due at or past its
# deadline is not run and fails, named `between_turns <name>` in the report's skipped line (report_due).
# The binary's `_bg-running --between` (cmd/swarm/bg_running.go, internal/bgtasks' Between) answers;
# any other live task keeps the agent busy, and so does a session with no log to read. tell-switch
# moves tell's caller to Go. In a subshell, so a die in binary_run (no binary) ends only it, and fails:
# busy.
between_turns() {
  local st="${2:-}" sid="${3:-}"
  [[ -n "${st}" ]] || st="$(agent_status "$1")"
  [[ "${st}" =~ ^(done|idle)$ ]] || return 1
  [[ -z "${REPORT_END:-}" ]] || report_due "between_turns $1" || return 1
  [[ -n "${sid}" ]] || sid="$(upgrade_sid "$1" "$(agent_field "$1" pane_id)")"
  ( binary_run _bg-running --between "${AGENTS_LOG}" "$1" "${CLAUDE_PROJECTS}" "${st}" "${sid}" ) >/dev/null
}

# is_builder <name> — succeed when <name>'s newest agents.tsv line has a building role (BUILDER_ROLES).
# The binary's _is-builder entry (cmd/swarm/is_builder.go, internal/waitagent's IsBuilder) answers.
is_builder() {
  binary_run _is-builder "$1"
}

# session_mtime <name> — the epoch of the newest entry in <name>'s Claude session log (its agents.tsv
# session id, report.py's session_log) that is its own work: an assistant message, a tool call or a
# tool result, in the log or its Task subagents' logs (<session>/subagents/*.jsonl). A compaction,
# summary or background-task notice, which a hung session still writes, is no sign of life. Empty when
# it has none. Never close's copy (SESSIONS_DIR): an archive says nothing
# about a live agent. The binary's _session-mtime entry (cmd/swarm/session_mtime.go) reads it. With no
# binary, binary_run's die ends the $(...) a caller runs this in, which then reads no sign.
session_mtime() {
  binary_run _session-mtime "${AGENTS_LOG}" "$1" "${CLAUDE_PROJECTS}" || true
}

# stall_reads <name> <target> — print `bg=0|1 test=0|1 sign=0|1`, read fresh with the checks
# internal/stall's AgentStalled makes once the rest looks stalled: <name>'s session waits on a background task, pane
# <target> runs a test suite, and its story's worktree holds work its signer cannot sign. sign is read
# only for an agent with a story, at the builder's own age from its worktree and session log; its PRs are
# not asked, so no gh call. The binary's _stall-reads entry (cmd/swarm/stall_reads.go, internal/stall's
# Reads) reads them. With no binary, binary_run's die ends only the subshell, which prints nothing.
stall_reads() { ( binary_run _stall-reads "$1" "$2" ); }

# now_ms — the time in milliseconds (bash 3.2 has no EPOCHREALTIME).
now_ms() { python3 -c 'import time; print(int(time.time() * 1000))'; }
# scaled <seconds> — <seconds> times SWARM_SLEEP_SCALE (default 1; make test sets 0.01, and swarm.sh
# checks it at startup), to the millisecond, but at least a tenth of a second, so no scaled poll (nap,
# poll_while, merge's CI reads) comes near a busy one. nap <seconds> — sleep that long.
scaled() { awk -v s="$1" -v k="${SWARM_SLEEP_SCALE:-1}" 'BEGIN { t = s * k; printf "%.3f\n", (t < 0.1 ? 0.1 : t) }'; }
nap() { sleep "$(scaled "$1")"; }
# poll_while <seconds> <command...> — run <command> while it succeeds, every second scaled, for
# <seconds> unscaled: the scale quickens the polling, never the wait, and each step is slept in full,
# so it is never shorter than at scale 1.
poll_while() {
  local step n
  step="$(scaled 1)"
  n="$(awk -v s="$1" -v t="${step}" 'BEGIN { n = int(s / t); if (n < s / t) n++; print n }')"
  shift
  while ((n-- > 0)) && "$@"; do sleep "${step}"; done
}

# wait_conductor <agent> <timeout-ms> [report] — codex_fallback's wait on its fallback review agent: the
# binary's _wait-conductor (cmd/swarm/wait.go, internal/waitagent's Conductor), which waits on until
# <report> (else the conductor's own report) exists, the agent is waiting on a prompt or gone, its login
# expired, or <timeout-ms> has passed. It prints the state it ended on and returns its exit code.
wait_conductor() { binary_run _wait-conductor "$1" "$2" "${3:-}"; }

# is_tell_kind <word> — true for a kind tell takes: findings, nudge, resume or note.
is_tell_kind() { case "$1" in findings|nudge|resume|note) return 0 ;; esac; return 1; }

# tell_agent <slug> <kind> <file> — swarm.sh tell for a caller inside a command's own process (restack's
# nudge, upgrade_say): the binary's _tell (cmd/swarm/tell.go, internal/tell's Tell). binary_run hands the
# die file over only at the command's own level, so --outcome-file names it too: a nested caller's die
# file still gets the queued: or replaced: line of a tell that sent nothing.
tell_agent() { binary_run _tell --outcome-file "${DIE_FILE:-}" "$@"; }

# free_agent_name <name> — herdr refuses a name already in use (agent_name_taken), so a second run
# reusing a name still held (a second epic's `lead`) would fail and leave an empty pane. herdr's holder decides first: with none, the name is free,
# whatever an old session says. A holder this project started is retired only when it has finished
# (internal/agentnames' ReadState: idle, its session gone, or herdr's idle or done) and refused in any other state,
# naming it, so a live agent is never renamed. Names are unique across every herdr workspace, so a holder in another project is
# refused, never retired: it is that project's agent. Runs before any pane opens. The binary's
# _free-agent-name entry (cmd/swarm/free_name.go, internal/agentnames' FreeName) decides and dies with the refusal.
# free_agent_name <name> <command> <full-name> first refuses, retiring nothing, as name_clash <command>
# <full-name> would, on the same read of herdr (the conductor start's, now internal/agentnames' FreeNameUnclashed in process).
free_agent_name() { binary_run _free-agent-name "$@" || exit 1; }

# agent_field <name> <field> [any] — <field> (agent_status, pane_id) of this project's agent called
# <name> (its pane is one own_panes recorded), or nothing. With "any", of whichever project's agent
# holds the name: herdr names are unique across all workspaces. bash reads herdr's list, so a herdr
# wrapped as a function (report_wrappers) answers it.
agent_field() { herdr agent list 2>/dev/null | list_field "$@" || true; }

# list_field <name> <field> [any] — agent_field over herdr's agent list on stdin, read once by a caller
# that must tell a failed read from an agent that is gone. The binary's _agent-field
# entry (cmd/swarm/agentnames.go, internal/agentnames' Field) reads it.
list_field() { ( binary_run _agent-field "${STATE_DIR}" "$@" ) 2>/dev/null || true; }

# agent_status <name> — herdr's status for this project's agent called <name>, or nothing if there is none.
agent_status() { agent_field "$1" agent_status; }

# own_target <name> — the pane of this project's agent called <name>, to address herdr by: a name
# alone could reach another project's agent, since herdr names span workspaces.
own_target() {
  local pane
  pane="$(agent_field "$1" pane_id)"
  [[ -n "${pane}" ]] || die "$1: no agent this project started holds this name now: it has exited or its pane was closed, or another project holds the name, which is never addressed"
  echo "${pane}"
}

# RETIRED_LOG: one line per retirement, "<pane><tab><new name><tab><old name>": the name the pane's
# tab record held before retire_agent cut it to <new name> (<name> as given when no record held it, or
# held `conductor`), so pane_closed reads the whole name back on an exact pane and name.
# shellcheck disable=SC2034 # binary_run hands it to _retire-agent as SWARMDEV_RETIRED_LOG; lifecycle.sh reads it
RETIRED_LOG="${PROJECT_DIR}/.swarm/retired.tsv"

# retire_agent <name> — leave <name>'s pane open, but free its name for the next agent (a story
# retried, a new conductor for the epic): herdr renames the agent <name>-done (the first suffix free in
# any project, by pane, so only this project's agent), and the pane keeps its slot in the tab's state
# under that name, so no later agent is split into it. Only that pane's tab record line changes: the
# state folder holds codex briefs too. The name the tab record held goes to RETIRED_LOG, and the pane
# record moves with it. The binary's _retire-agent entry (cmd/swarm/free_name.go, internal/agentnames'
# Retire) does it, and dies when herdr does not rename it.
retire_agent() { binary_run _retire-agent "$1" || exit 1; }
