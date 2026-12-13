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
#     unprompted (Probe), which sign_blocked runs.
#   internal/statusagents: status's Agents rows (the binary's _status-agents entry), which show an idle
#     Claude agent whose login expired as auth, and one whose pane is on the usage-limit screen as usage-limit.

# The stall rule and agent-to-story mapping that `wait --stall` and its readers share live in the
# binary's internal/stall, run through stall_py (the _stall entry, cmd/swarm/stall.go). herdr gives no
# time an agent entered its state, so a builder's last sign of life stands in for it.
#   stall.StoryFor -> the slug whose agent is <name> (cut at 32 characters, any -doneN dropped),
#     preferring a story not done, over story_rows. None if none.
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
# STATE_DIR). herdr lists every project's agents; a pane id says which are this project's.
# Only lines shaped like a tab record ("<pane> [name]", a pane id like w1:p6K) count: STATE_DIR also
# holds codex briefs, watch-seen and .tmp files, and a list of those to skip would fail open. Only
# regular files are read, since it may also hold a directory, and it always succeeds: a cat that
# failed on a directory used to fail it under pipefail, so a caller reading its status saw none.
own_panes() {
  local f
  for f in "${STATE_DIR}"/*; do
    if [[ -f "${f}" ]]; then cat "${f}" 2>/dev/null || true; fi
  done | awk 'NF <= 2 && $1 ~ /^[A-Za-z0-9]+:[A-Za-z0-9]+$/ {print $1}'
}

require_herdr() { [[ "${HERDR_ENV:-}" == 1 ]] || die "not running inside a herdr pane (HERDR_ENV != 1)"; }

# require_trusted <cwd> — stop unless Claude Code already trusts <cwd>. In an untrusted folder,
# Claude Code opens its "do you trust this folder?" prompt, and the agent stalls there unseen.
# Claude Code keys trust on the git root, and for a worktree on its main checkout, so a new story
# worktree is covered once its repo is trusted. Outside git, a trusted ancestor covers it. Trust
# lives in ~/.claude.json, which every running session rewrites, so this only reads it; if the
# file cannot be read, the start goes ahead. The binary's _require-trusted entry (cmd/swarm/trusted.go)
# reads it and decides: one process start.
require_trusted() {
  local cwd="$1" in_git="" root gitdir common
  if root=$(git -C "${cwd}" rev-parse --show-toplevel 2>/dev/null); then
    in_git=git
    # A linked worktree's git dir differs from the shared one: trust is keyed on the main checkout.
    # A submodule's are the same (.git/modules/<name>), so it keeps its own top level.
    gitdir=$(git -C "${cwd}" rev-parse --path-format=absolute --git-dir)
    common=$(git -C "${cwd}" rev-parse --path-format=absolute --git-common-dir)
    [[ "${gitdir}" == "${common}" ]] || root="$(dirname "${common}")"
  else
    root="$(cd "${cwd}" && pwd -P)"
  fi
  binary_run _require-trusted "${root}" "${CLAUDE_CONFIG_DIR:-${HOME}}/.claude.json" "${in_git}" \
    || die "Claude Code does not trust ${root} yet, so the agent would stall on its trust prompt. Run claude in ${root} once, accept the prompt, then try again."
}

# MIN_CLAUDE: the oldest Claude Code with both `--session-id` and `claude agents --json`, which every
# Claude agent's state is read through (pinned by experiment; README's Requirements names it too).
MIN_CLAUDE=2.1.145
# shellcheck disable=SC2034 # read in another file
GOAL_MIN_CLAUDE=2.1.269   # the oldest with /goal, which goal = N needs (the epic's floor; the spike ran 2.1.299)
CLAUDE_CHECKED=""   # set once require_claude passes, so a run checks once

# require_claude [min] — stop unless the installed Claude Code is <min> (default MIN_CLAUDE) or later
# (`claude --version` prints `2.1.145 (Claude Code)`). When the caller is a Claude session herdr knows (the pane it runs
# in), that session must also be in Claude Code's own list (require_listed), or the readers would
# find no agent there. From a plain shell with no session, only the version is checked. Once a
# check passes, later calls in the same run return at once: `story` checks before its worktree (with
# goal on, for GOAL_MIN_CLAUDE), then start_agent asks again.
# shellcheck disable=SC2120 # another file's callers pass it
require_claude() {
  local min="${1:-${MIN_CLAUDE}}" have session
  [[ -z "${CLAUDE_CHECKED:-}" ]] || return 0
  command -v claude >/dev/null || die "Claude Code (claude) is not on PATH; swarm.sh needs ${min} or later."
  have="$(claude --version 2>/dev/null)" || have=""
  version_at_least "${have}" "${min}" \
    || die "swarm.sh needs Claude Code ${min} or later, and claude --version says '${have%%$'\n'*}'. Update it (claude update), then try again."
  session="$(session_for_pane "${HERDR_PANE_ID:-}")"
  [[ -z "${session}" ]] || require_listed "${session}"
  CLAUDE_CHECKED=1
}

# version_at_least <text> <min> — succeed when <text> starts (after any blanks) with an x.y.z that is
# <min> or later; fail when it is older or <text> starts with anything else, such as a warning that
# names another version.
version_at_least() {
  python3 -I -c '
import re, sys
m = re.match(r"\s*(\d+)\.(\d+)\.(\d+)", sys.argv[1])
sys.exit(0 if m and tuple(map(int, m.groups())) >= tuple(map(int, sys.argv[2].split("."))) else 1)' "$1" "$2"
}

# MIN_HERDR: the oldest herdr that keeps the resume command an agent reports (0.9.2's release notes).
# An older one takes the report and drops the command, so a restart would bring the agent back
# without its guards.
MIN_HERDR=0.9.2
HERDR_CHECKED=""   # set once require_herdr_version passes, so a run checks once

# require_herdr_version — stop unless herdr --version (`herdr 0.9.5`) names MIN_HERDR or later; one
# that names no version stops it too.
require_herdr_version() {
  local have
  [[ -z "${HERDR_CHECKED}" ]] || return 0
  have="$(herdr --version 2>/dev/null)" || have=""
  version_at_least "${have#herdr }" "${MIN_HERDR}" \
    || die "swarm.sh needs herdr ${MIN_HERDR} or later, or a restart brings agents back without their guards, and herdr --version says '${have%%$'\n'*}'. Update it (herdr update), then try again."
  HERDR_CHECKED=1
}

# require_listed <session> — stop unless <session> is in claude agents --json. A list that cannot be
# read stops too, and says so (its first error line, or what it printed instead of a JSON list).
require_listed() {
  local err list rc=0 why found
  err="$(mktemp "${TMPDIR:-/tmp}/swarm-agents.XXXXXX")" || die "could not make a temporary file to read claude agents --json"
  list="$(claude_agents "${err}")" || rc=$?
  why="$(head -1 "${err}")"; rm -f "${err}"
  [[ ${rc} -eq 0 ]] || die "could not read claude agents --json (${why:-it exited ${rc}}), so this session (${1}) cannot be found in it. Check that the command works here, then try again."
  found="$(printf '%s' "${list}" | python3 -c '
import json, sys
text = sys.stdin.read()
try:
    entries = json.loads(text)
except ValueError:
    entries = None
if not isinstance(entries, list):
    print("empty output" if not text.strip() else "not a JSON list")
else:
    print("yes" if any(isinstance(e, dict) and e.get("sessionId") == sys.argv[1] for e in entries) else "no")' "$1")" || found=""
  case "${found}" in
    yes) ;;
    no) die "this session (${1}) is not in claude agents --json: the interactive listing every agent's state is read from is missing. Restart Claude Code on ${MIN_CLAUDE} or later, then try again." ;;
    *) die "could not read claude agents --json (${found:-python3 could not parse it}), so this session (${1}) cannot be found in it. Check that the command works here, then try again." ;;
  esac
}

# prune_dead_panes <state> — drop the panes herdr no longer has (closed by hand), so the next split
# targets a live pane. Left alone when herdr cannot list its panes.
prune_dead_panes() {
  local live
  live=$(herdr pane list 2>/dev/null | json "' '.join(p['pane_id'] for p in d['result']['panes'])" 2>/dev/null) || return 0
  awk -v live=" ${live} " 'index(live, " " $1 " ")' "$1" > "$1.tmp" && mv "$1.tmp" "$1"
}

# LEAD_AGENTS_LABEL: the label after `<project> · ` of the workspace the lead's own agents open in (next_pane).
LEAD_AGENTS_LABEL=lead-agents
# LEAD_AGENTS_RECORD: the file under .swarm/lead (LEAD_DIR) that holds that workspace's "<id>\t<label>" (lead_agents_workspace).
LEAD_AGENTS_RECORD="agents-workspace"
# LEAD_AGENTS_HERDR_WAIT: seconds each herdr call that finds, makes, reads or trims that workspace may take (within), as lead_label's.
LEAD_AGENTS_HERDR_WAIT=5
# LEAD_AGENTS_LOCK_WAIT: seconds a start waits for the record's lock (lead_agents_lock): the three bounded herdr calls of the start holding it, and some.
LEAD_AGENTS_LOCK_WAIT=20
# PANE_WORKSPACE: the workspace next_pane opens in when its caller names one (start_conductor's), else empty.
PANE_WORKSPACE=""

# lead_starts_pane — true when next_pane opens a pane for the lead's own session (lead_caller), inside herdr
# (HERDR_ENV and its socket, which the tests drop, as lead_rename).
lead_starts_pane() { [[ "${HERDR_ENV:-}" == 1 && -S "${HERDR_SOCKET_PATH:-}" ]] && lead_caller; }

# lead_agents_lock <record> — take <record>.lock (mkdir through perl, as note_lock), so two first agent
# starts at once share one workspace: the second waits for the first's record. One a killed start left
# over a minute ago is cleared; fails after LEAD_AGENTS_LOCK_WAIT seconds.
lead_agents_lock() {
  local i
  mkdir -p "$(dirname "$1")" 2>/dev/null || return 1
  for ((i = 0; i < LEAD_AGENTS_LOCK_WAIT * 10; i++)); do
    perl -e 'mkdir shift or exit 1' "$1.lock" 2>/dev/null && return 0
    find "$1.lock" -maxdepth 0 -mmin +1 -exec rmdir {} \; 2>/dev/null || true
    sleep 0.1
  done
  return 1
}

# lead_agents_workspace — "<id>\t<workspace label>\t<placeholder tab>", as epic_workspace prints it, for
# the workspace the lead's own agents open in: lead_agents_lookup, under the record's lock
# (lead_agents_lock), so of two first starts at once the second finds the first's record rather than
# making a workspace of its own. Fails as lead_agents_lookup does, or when the lock is not had in time,
# with the reason printed.
lead_agents_workspace() {
  local rec="${LEAD_DIR}/${LEAD_AGENTS_RECORD}" rc=0
  lead_agents_lock "${rec}" || { echo "another agent start has held the lead-agents workspace record (${rec}.lock) for ${LEAD_AGENTS_LOCK_WAIT} s"; return 1; }
  lead_agents_lookup "${rec}" || rc=$?
  rmdir "${rec}.lock" 2>/dev/null || true
  return "${rc}"
}

# lead_agents_lookup <record> — the one <record> holds while herdr still lists it under the label
# recorded with it (one relabelled, or an id herdr gave again, is dropped, as lead_rename drops a
# workspace herdr no longer lists), else epic_workspace's `<project> · lead-agents`, found or made,
# which it records. The record is what keeps the workspace once its panes are all in other repos'
# worktrees, whose paths do not say whose they are (herdr_workspaces), where a conductor's would be
# made again. Fails as epic_workspace does, with its reason printed, less the conductor's prefix.
lead_agents_lookup() {
  local rec="$1" id="" label="" out list
  [[ ! -f "${rec}" ]] || IFS=$'\t' read -r id label < "${rec}" || true
  if [[ -n "${id}" && -n "${label}" ]] && list="$(herdr_workspaces)" \
    && [[ "$(I="${id}" awk -F'\t' '$1 == ENVIRON["I"] { print $2; exit }' <<< "${list}")" == "${label}" ]]; then
    printf '%s\t%s\t\n' "${id}" "${label}"; return
  fi
  out="$(epic_workspace "${LEAD_AGENTS_LABEL}")" || { echo "${out#conduct: }"; return 1; }
  IFS=$'\t' read -r id label _ <<< "${out}"
  { mkdir -p "${LEAD_DIR}" && printf '%s\t%s\n' "${id}" "${label}" > "${rec}"; } 2>/dev/null || true
  printf '%s\n' "${out}"
}

# project_pane <dir> — true when a pane in <dir> marks its workspace as this project's (herdr_workspaces):
# the project dir, or a story worktree of it (<project>-wt/<slug>).
project_pane() { local d="${1%/}"; [[ "${d}" == "${PROJECT_DIR}" || "$(dirname "${d}")" == "${PROJECT_DIR}-wt" ]]; }

# workspace_dir <workspace> — <workspace>'s directory as herdr_workspaces reads it: the cwd of its first
# pane herdr_workspaces does not skip (another repo's story worktree, or no cwd), PROJECT_DIR for one in
# this project's own story worktree, empty with no such pane. Fails when herdr gives no list.
workspace_dir() {
  local list
  list="$(herdr_workspaces)" || return 1
  W="$1" awk -F'\t' '$1 == ENVIRON["W"] { print $3; exit }' <<< "${list}"
}

# next_pane <tab-label> <cwd> — a fresh shell pane in a tab with room, creating tabs as needed, in
# PANE_WORKSPACE when set, else in this project's `<project> · lead-agents` (lead_agents_workspace) for
# an agent the lead starts (lead_starts_pane), else in HERDR_WORKSPACE_ID, so a conductor's agents stay in
# its workspace. A tab whose recorded panes are in another workspace (<workspace>:<pane>) has no room, so
# a stale record in a workspace an older swarm.sh shared between projects is never split. A new
# lead-agents workspace's placeholder tab is closed once the pane is open, or once herdr has refused it,
# unless the pane's <cwd> is outside the project (project_pane): the workspace's directory is its first
# pane's (herdr_workspaces, workspace_dir), and a pane outside the project ahead of every other would make
# it another project's and hash this project's labels, so then the workspace's first pane must be at the
# project: the placeholder (relabelled lead-agents), one already first, or, in a workspace with no pane
# herdr_workspaces reads, one made at PROJECT_DIR. A pane made now goes after the others, so in a
# workspace whose first pane is outside the project none can be put first, and the agent opens in
# HERDR_WORKSPACE_ID. That happens once the panes at the project ahead of an outside one have all closed:
# the kept pane, or a project agent's own pane that an earlier outside start found first (an HLD
# co-author, a builder) and that closed when the agent retired. A project pane opened after the outside
# one does not help, since it goes after it. Each herdr call that
# finds, makes, reads or trims the lead-agents workspace is bounded (LEAD_AGENTS_HERDR_WAIT), and when the
# lookup, the read of its first pane or the pane that must be made at PROJECT_DIR fails, the pane opens in
# HERDR_WORKSPACE_ID as before, with the reason on stderr: a hung or failing herdr stops no start, and
# never leaves the workspace's first pane outside the project.
next_pane() {
  local label="$1" cwd="$2" name="${3:-}" n=1 state panes count pane ws="${PANE_WORKSPACE:-${HERDR_WORKSPACE_ID:-}}" placeholder="" keep="" out dir
  if [[ -z "${PANE_WORKSPACE}" ]] && lead_starts_pane; then
    # shellcheck disable=SC2329 # herdr is called inside lead_agents_workspace and workspace_dir
    if out="$(herdr() { within "${LEAD_AGENTS_HERDR_WAIT}" herdr "$@"; }; lead_agents_workspace)"; then
      IFS=$'\t' read -r ws _ placeholder <<< "${out}"
      if ! project_pane "${cwd}"; then
        keep=1
        if [[ -n "${placeholder}" ]]; then
          within "${LEAD_AGENTS_HERDR_WAIT}" herdr tab rename "${placeholder}" "${LEAD_AGENTS_LABEL}" >/dev/null 2>&1 </dev/null || true
        elif ! dir="$(herdr() { within "${LEAD_AGENTS_HERDR_WAIT}" herdr "$@"; }; workspace_dir "${ws}")"; then
          echo "swarm: herdr gave no workspace or pane list, so the lead-agents workspace's first pane could not be read ahead of this one, outside the project; the agent opens in this workspace instead" >&2
          ws="${HERDR_WORKSPACE_ID:-}"; keep=""
        elif [[ -n "${dir}" && "${dir}" != "${PROJECT_DIR}" ]]; then
          echo "swarm: the lead-agents workspace's first pane is at ${dir}, outside the project, and a pane made at ${PROJECT_DIR} would go after it; the agent opens in this workspace instead" >&2
          ws="${HERDR_WORKSPACE_ID:-}"; keep=""
        elif [[ -z "${dir}" ]] && ! within "${LEAD_AGENTS_HERDR_WAIT}" herdr tab create --workspace "${ws}" --cwd "${PROJECT_DIR}" --label "${LEAD_AGENTS_LABEL}" --no-focus >/dev/null 2>&1 </dev/null; then
          echo "swarm: herdr would not open a pane at ${PROJECT_DIR} in the lead-agents workspace ahead of this one, outside the project; the agent opens in this workspace instead" >&2
          ws="${HERDR_WORKSPACE_ID:-}"; keep=""
        fi
      fi
    else
      echo "swarm: ${out}; the agent opens in this workspace instead" >&2
    fi
  fi
  mkdir -p "${STATE_DIR}"
  while :; do
    local tab_label="${label}"; [[ ${n} -gt 1 ]] && tab_label="${label}-${n}"
    state="${STATE_DIR}/${tab_label}"
    [[ -f "${state}" ]] && prune_dead_panes "${state}"
    count=0; [[ -f "${state}" ]] && count=$(wc -l < "${state}" | tr -d ' ')
    if [[ -n "${ws}" && ${count} -gt 0 ]]; then
      pane="$(awk 'NR == 1 { print $1 }' "${state}")"
      [[ "${pane}" != *:* || "${pane%%:*}" == "${ws}" ]] || count=${PANES_PER_TAB}
    fi
    if [[ ${count} -lt ${PANES_PER_TAB} ]]; then
      if [[ ${count} -eq 0 ]]; then
        # A create herdr refuses leaves pane empty rather than ending next_pane under errexit (a direct
        # call's; a command substitution drops it), so a new workspace's placeholder is closed before the die.
        pane=$(herdr tab create --workspace "${ws}" --cwd "${cwd}" --label "${tab_label}" --no-focus \
          | json "d['result']['root_pane']['pane_id']") || pane=""
      else
        # 2x2: 2nd splits the first to the right, 3rd splits the first down, 4th splits the second down.
        read -r -a panes <<< "$(awk '{ print $1 }' "${state}" | tr '\n' ' ')"
        case ${count} in
          1) pane=$(herdr pane split "${panes[0]}" --direction right --cwd "${cwd}" --no-focus | json "d['result']['pane']['pane_id']") ;;
          2) pane=$(herdr pane split "${panes[0]}" --direction down  --cwd "${cwd}" --no-focus | json "d['result']['pane']['pane_id']") ;;
          3) pane=$(herdr pane split "${panes[1]}" --direction down  --cwd "${cwd}" --no-focus | json "d['result']['pane']['pane_id']") ;;
        esac
      fi
      [[ -z "${placeholder}" || -n "${keep}" ]] || within "${LEAD_AGENTS_HERDR_WAIT}" herdr tab close "${placeholder}" >/dev/null 2>&1 </dev/null || true
      [[ -n "${pane}" ]] || die "herdr could not open a pane in tab ${tab_label}"
      [[ -z "${name}" ]] || herdr pane rename "${pane}" "${name}" >/dev/null 2>&1 || true
      echo "${pane}${name:+ ${name}}" >> "${state}"
      echo "${pane}"
      return
    fi
    n=$((n + 1))
  done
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
# every agent itself (launch_file).
AGENT_ENV="PATH HOME TERM USER LOGNAME TMPDIR LANG CLAUDE_CONFIG_DIR CLAUDE_PROJECTS_DIR CODEX_HOME GH_CONFIG_DIR GIT_CONFIG_GLOBAL GNUPGHOME DBUS_SESSION_BUS_ADDRESS SSH_AUTH_SOCK GIT_SSH_COMMAND HTTPS_PROXY HTTP_PROXY NO_PROXY https_proxy http_proxy no_proxy SSL_CERT_FILE NODE_EXTRA_CA_CERTS CLAUDE_CODE_USE_BEDROCK CLAUDE_CODE_USE_VERTEX CLAUDE_CODE_USE_FOUNDRY ANTHROPIC_MODEL ANTHROPIC_SMALL_FAST_MODEL AWS_REGION AWS_PROFILE CLOUD_ML_REGION ANTHROPIC_VERTEX_PROJECT_ID"
AGENT_PREFIXES="LC_ SWARM_ XDG_"
AGENT_SET="SHELL ZDOTDIR GPG_TTY"
# HERDR_PANE_ENV: herdr's variables for a pane, which the agent's swarm.sh and herdr's hooks read.
# Only the new pane's shell has its values, so the launch line names them and that shell expands them.
HERDR_PANE_ENV="HERDR_PANE_ID HERDR_TAB_ID HERDR_WORKSPACE_ID HERDR_SOCKET_PATH HERDR_BIN_PATH"
# AGENT_SHELL: what the pane runs once its environment is clean, and (its first word) the agent's
# SHELL. No rc file, which could export a secret again. SWARM_AGENT_SHELL overrides it, for tests.
# ponytail: zsh as the spike ran it; a Linux pane with no /bin/zsh needs another shell here.
AGENT_SHELL="${SWARM_AGENT_SHELL:-/bin/zsh -f}"
ENV_READY="swarm: agent environment ready"
# ENV_READY_MS: how long clean_env waits for a pane's shell to print ENV_READY. A cold shell took 14 s
# when measured (#688); what saves a start whose shell never prints it is start_agent's one retry in a
# fresh pane, not a longer wait.
ENV_READY_MS=60000
# HERDR_START_MS: how long each of start_agent's herdr agent start tries waits for the agent.
HERDR_START_MS=60000
# NOT_FOUND_RETRIES: how many more times start_agent tries a step herdr refused because it found no
# agent or pane yet (start_retryable's pane not found or agent_not_found), as it can under load (#688):
# herdr agent start, and the brief while herdr has sent nothing (deliver_prompt). START_BACKOFF: the
# seconds before the first such retry; each later one waits that much longer (3 s, then 6 s).
# A bash fix until start-agent-go and deliver-prompt-go port these steps to Go.
NOT_FOUND_RETRIES=2
START_BACKOFF=3
# BRIEF_RETRIES: deliver_prompt's not-found retries. 0 for every prompt but a start's brief, which
# start_agent sets to NOT_FOUND_RETRIES for its own call; a tell still fails at once.
BRIEF_RETRIES=0
# OUTER_START_RETRY: set by a caller that starts the agent again itself when a start runs nothing
# (build_story and review_agent, up to STARTS_PER_REVIEW starts, each in a fresh pane), so
# start_agent's own fresh-pane retry stays off and the two never nest. Never from the environment.
OUTER_START_RETRY=""
# CLEAN_ENV_ERR: why clean_env's try mode found the pane's shell had not taken the environment, or empty.
CLEAN_ENV_ERR=""

# story_env <story> — the names under its env:, a one-line [A, B] list (quotes, commas and a trailing
# # comment gone). A story holds names, never values. Refused, with the reason printed and 1
# returned: any other form (a block list, a list over several lines, a bare name), which would read
# as no names or the wrong ones; a name that is not [A-Z_][A-Z0-9_]*; a reserved one (reserved_env);
# and one swarm.sh's environment does not have, without which the builder would fail later and burn
# an attempt. A conductor has only the names its stories had when it started, so that refusal says
# how one picks up a story's new name.
story_env() {
  local v n words out="" exported list='^\[[^][]*\]$' epic
  v="$(get_fm "$1" env)"; v="${v%%#*}"; v="${v%"${v##*[![:space:]]}"}"
  # An empty env: is no names, unless - items follow it (a block list, at any indent).
  if { [[ -n "${v}" ]] && [[ ! "${v}" =~ ${list} ]]; } ||   # loose-match: ok list is a fixed regex
      { [[ -z "${v}" ]] && awk '/^---$/ && ++n == 2 { exit }
      n == 1 && bare && /^[ \t]*-([ \t]|$)/ { f = 1; exit } n == 1 { bare = /^env:[ \t]*(#.*)?$/ } END { exit !f }' "$1"; }; then
    echo "$1: env: is not a one-line list; write it as env: [NAME, ...]"; return 1
  fi
  v="${v#\[}"; v="${v%\]}"; v="${v//,/ }"; v="${v//\"/}"; v="${v//\'/}"
  read -r -a words <<< "${v}"   # read, not a bare word list, so a * is never globbed
  exported=" $(compgen -e | tr '\n' ' ') "   # the environment only, never swarm.sh's own variables
  for n in ${words[@]+"${words[@]}"}; do
    [[ "${n}" =~ ^[A-Z_][A-Z0-9_]*$ ]] || { echo "$1: env: '${n}' is not a variable name ([A-Z_][A-Z0-9_]*)"; return 1; }
    ! reserved_env "${n}" \
      || { echo "$1: env: ${n} is reserved: every agent gets it already, herdr or the lead's own session sets it, or it loads code, so a story cannot name it"; return 1; }
    [[ "${exported}" != *" ${n} "* ]] || { out+=" ${n}"; continue; }
    epic="$(fm "$1" epic)"
    echo "$1: env: ${n} is not set here, so its builder would start without it. Export it in the session that runs swarm.sh, then try again. A conductor has only the names its stories had when it started: if one runs this, the lead restarts it with \`swarm.sh conduct ${epic:---backlog}\` so it picks the name up"
    return 1
  done
  printf '%s' "${out# }"
}

# reserved_env <name> — true for a name a story cannot add: one every agent gets already (AGENT_ENV,
# AGENT_SET, AGENT_PREFIXES), herdr's (HERDR_*), the lead's own Claude Code session's (CLAUDECODE,
# CLAUDE_CODE_*, CLAUDE_PID), and one that loads code into what the agent runs (BASH_ENV, ENV, DYLD_*,
# LD_*).
reserved_env() {
  local p
  [[ " ${AGENT_ENV} ${AGENT_SET} " != *" $1 "* ]] || return 0
  for p in ${AGENT_PREFIXES}; do [[ "$1" != "${p}"* ]] || return 0; done   # loose-match: ok AGENT_PREFIXES are prefixes by design
  case "$1" in HERDR_*|CLAUDECODE|CLAUDE_CODE_*|CLAUDE_PID|BASH_ENV|ENV|DYLD_*|LD_*) return 0 ;; esac
  return 1
}

# agent_env_names — agent_env's names that this session has, for every agent of every role. load_config
# and reserved_env have checked them. One it lacks is skipped with a warning, not refused, so a board
# set up for a provider (Foundry's key, say) still runs from a session without it. With
# CLAUDE_CODE_USE_FOUNDRY on (1 or true), the session's ANTHROPIC_FOUNDRY_* and ANTHROPIC_DEFAULT_*_MODEL
# names are added unasked: Foundry's endpoint and key live only in the environment, so without them
# every agent stops at its first request, and the session has already chosen to use them. With
# CLAUDE_CODE_USE_BEDROCK on (1 or true), the session's AWS_BEARER_TOKEN_BEDROCK (Bedrock's API key) and
# ANTHROPIC_DEFAULT_*_MODEL names are added the same way: without them an agent hangs at its first
# request. AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY and AWS_SESSION_TOKEN are not: profile and SSO
# logins reach agents through HOME and AWS_PROFILE, and an exported secret stays opt-in through agent_env.
agent_env_names() {
  local n exported out=""
  exported=" $(compgen -e | tr '\n' ' ') "   # the environment only, never swarm.sh's own variables
  # shellcheck disable=SC2154 # assigned in another file
  for n in ${CFG_agent_env}; do
    if [[ "${exported}" == *" ${n} "* ]]; then out+=" ${n}"; else echo "swarm: warning: agent_env: ${n} is not set here, so the agent starts without it" >&2; fi
  done
  if [[ "${CLAUDE_CODE_USE_FOUNDRY:-}" == 1 || "${CLAUDE_CODE_USE_FOUNDRY:-}" == true ]]; then
    for n in ${exported}; do
      [[ "${n}" =~ ^ANTHROPIC_FOUNDRY_[A-Z0-9_]+$ || "${n}" =~ ^ANTHROPIC_DEFAULT_[A-Z0-9]+_MODEL$ ]] || continue
      [[ "${out} " == *" ${n} "* ]] || out+=" ${n}"
    done
  fi
  if [[ "${CLAUDE_CODE_USE_BEDROCK:-}" == 1 || "${CLAUDE_CODE_USE_BEDROCK:-}" == true ]]; then
    for n in ${exported}; do
      [[ "${n}" == AWS_BEARER_TOKEN_BEDROCK || "${n}" =~ ^ANTHROPIC_DEFAULT_[A-Z0-9]+_MODEL$ ]] || continue
      [[ "${out} " == *" ${n} "* ]] || out+=" ${n}"
    done
  fi
  printf '%s' "${out# }"
}

# launch_file <file> <names> <marker> <zdotdir> — write clean_env's wrapper: it deletes itself,
# exports AGENT_ENV, AGENT_PREFIXES' variables and <names> with swarm.sh's values, sets AGENT_SET
# (GPG_TTY to the pane's own terminal, so pinentry asks there, never in the lead's), unsets the
# HERDR_PANE_ENV variables the pane left empty (so a ${NAME-default} applies), prints <marker>, and
# execs AGENT_SHELL. SHELL is AGENT_SHELL's zsh and ZDOTDIR <zdotdir>
# (clean_env's, empty), so every shell the agent starts later (Claude Code's Bash tool, codex's
# commands) is that zsh, and it reads its user startup files, and Claude Code its snapshot's .zshrc,
# from there: never ~/.bashrc, ~/.bash_profile or HOME's zsh files, which could export a secret
# again. 0600, made by its owner alone.
launch_file() {
  local exported n v
  exported=" $(compgen -e | tr '\n' ' ') "
  mkdir -p "${1%/*}"; rm -f "$1"
  (umask 077; {
    printf '/bin/rm -f -- %q\n' "$1"
    for n in ${AGENT_ENV} $(compgen -e | grep -E "^(${AGENT_PREFIXES// /|})" || true) $2; do   # loose-match: ok AGENT_PREFIXES are env name prefixes, a regex alternation
      [[ "${exported}" == *" ${n} "* ]] || continue
      v="${!n}"; [[ "${n}" != SWARM_PROJECT ]] || v="${PROJECT_DIR}"   # resolved, so a relative one holds from any cwd
      printf 'export %s=%q\n' "${n}" "${v}"
    done
    printf 'export SHELL=%q ZDOTDIR=%q\n' "${AGENT_SHELL%% *}" "$4"
    # The agent's name (its ZDOTDIR's): gh-shim logs its calls under it, and not as the starting
    # command's (its SWARM_GH_VIA, which only swarm.sh's own calls carry). Nor does the agent keep a
    # timed run's SWARM_RUN_TIMED (next starts conductors), so its own status and next log rows.
    printf 'export SWARM_GH_CALLER=%q\nunset SWARM_GH_VIA SWARM_RUN_TIMED\n' "${4##*/}"
    # shellcheck disable=SC2016 # the wrapper's own bash expands them
    printf '%s\n' 't="$(tty 2>/dev/null)" && export GPG_TTY="${t}"' \
      "for n in ${HERDR_PANE_ENV}; do [ -n \"\${!n}\" ] || unset \"\${n}\"; done"
    printf 'echo %q\nexec %s\n' "$3" "${AGENT_SHELL}"
  } > "$1")
}

# ZDOT_ENV, ZDOT_PROFILE: the .zshenv and .zprofile in an agent's own ZDOTDIR (clean_env), written
# again whenever a restart restores the agent (resume_file's wrapper).
# shellcheck disable=SC2016 # the agent's zsh expands them
ZDOT_ENV='__swarm_path="${PATH}"' ZDOT_PROFILE='[[ -z "${__swarm_path}" ]] || export PATH="${__swarm_path}"'

# clean_env <pane> <name> <names> [keep|try] — before an agent starts in <pane>, its shell swaps itself through
# env -i for launch_file's wrapper. herdr passes no env and the agent inherits the pane's shell, which
# holds the user's whole environment. The wrapper is a 0600 file under .swarm/launch, so no value
# reaches argv, herdr's typed line or the scrollback. story_env has checked <names>. A shell that
# never takes it (no ENV_READY marker within ENV_READY_MS, or herdr refused both runs) closes the
# pane and dies; keep (upgrade's restart, where the pane is the agent's own) leaves the pane. try
# (start_agent's retry) neither closes it nor dies: it sets CLEAN_ENV_ERR to why and returns 0, so
# its caller decides, with errexit still on inside it (a condition would turn it off).
clean_env() {
  local pane="$1" base="${PROJECT_DIR}/.swarm/launch/$2" zdot="${PROJECT_DIR}/.swarm/zdotdir/$2" n line out try marker typed=""
  CLEAN_ENV_ERR=""
  # The agent's own ZDOTDIR, made afresh and 0700, so nothing an earlier agent wrote there runs. A
  # login shell runs /etc/zprofile between .zshenv and .zprofile, and its path_helper (macOS) puts
  # /usr/bin and /bin ahead of the lead's own git, python3 and bash: .zshenv keeps the PATH the shell
  # was given, and .zprofile puts it back. Neither holds a value, and a shell that is not a login one
  # keeps its PATH as it came.
  rm -rf "${zdot}"
  (umask 077; mkdir -p "${zdot}"; printf '%s\n' "${ZDOT_ENV}" > "${zdot}/.zshenv"; printf '%s\n' "${ZDOT_PROFILE}" > "${zdot}/.zprofile")
  # A freshly split pane is not always ready (as for agent start): retry a failed run once. A failed
  # run may still have typed its line, so each try has its own wrapper and marker, and the wait is for
  # the last one's: two typed lines run both wrappers in turn, and the second leaves the clean shell.
  for try in 1 2; do
    marker="${ENV_READY} $$.${try}"
    launch_file "${base}.${try}" "$3" "${marker}" "${zdot}"
    line="exec /usr/bin/env -i HERDR_ENV=1"
    for n in ${HERDR_PANE_ENV}; do line+=" ${n}=\"\$${n}\""; done
    line+=" /bin/bash $(printf '%q' "${base}.${try}")"
    if out="$(herdr pane run "${pane}" "${line}" 2>&1)"; then typed=1; break; fi
    [[ ${try} -eq 2 ]] || nap 3
  done
  if [[ -z "${typed}" ]] || ! out="$(herdr pane wait-output "${pane}" --match "${marker}" --timeout "${ENV_READY_MS}" 2>&1)"; then
    rm -f "${base}.1" "${base}.2"
    out="$2: the pane's shell did not take the agent's environment: ${out}"
    [[ "${4:-}" != try ]] || { CLEAN_ENV_ERR="${out}"; return 0; }
    [[ "${4:-}" == keep ]] || herdr pane close "${pane}" >/dev/null 2>&1 || out="${out} (and pane ${pane} could not be closed: close it by hand)"
    die "${out}"
  fi
  rm -f "${base}.1" "${base}.2"   # gone already, unless a shell never ran one
}

# resume_refusal <arg>... — when herdr would refuse <arg>... as a resume command, print why and
# succeed: more than 64 arguments or 8 KiB (the command joined, a separator between arguments), or
# an argument with an apostrophe or a control character (herdr's rules; its first word, python3, is a
# plain command name).
resume_refusal() {
  local a opt="" bytes
  [[ $# -le 64 ]] || { echo "$# arguments, more than 64"; return 0; }
  bytes="$(printf '%s' "$*" | LC_ALL=C wc -c | tr -d ' ')"
  [[ ${bytes} -le 8192 ]] || { echo "${bytes} bytes, more than 8 KiB"; return 0; }
  for a in "$@"; do
    [[ "${a}" != --* ]] || opt="${a}"
    [[ "${a}" != *"'"* ]] || { echo "${opt:-$1} ${a} has an apostrophe"; return 0; }
    [[ "${a}" != *[[:cntrl:]]* ]] || { echo "${opt:-$1} has a control character"; return 0; }
  done
  return 1
}

# RESUME_DIR: resume_file's files, one pair per Claude session. Outside the project, so its path,
# which may hold an apostrophe herdr refuses, is never in a resume command.
RESUME_DIR="${CLAUDE_CONFIG_DIR:-${HOME}/.claude}/swarm-dev/resume"

# resume_file <name> <session> <names> <arg>... — what herdr runs to resume agent <name> (Claude
# session <session>) after a restart, in RESUME_DIR: <session>.argv, its resume command <arg>... one
# argument a line, whose --resume the plugin's hooks keep at the pane's own session and attach to
# each report (SWARM_RESUME); and <session>.py, the wrapper that command starts with (python3 -I
# <wrapper> claude --resume ...). A restored pane's shell holds the user's whole environment, so the
# wrapper keeps only the variables clean_env's agent starts with (AGENT_ENV, AGENT_PREFIXES', herdr's
# and <names>), with the restored pane's own values, so no value is written down or put on a command
# line; sets AGENT_SET as launch_file does, with SWARM_PROJECT, SWARM_RESUME and gh-shim's
# SWARM_GH_LOG and SWARM_GH_CALLER (its folder first on PATH, so the agent's gh calls log; no
# SWARM_GH_VIA, and no SWARM_RUN_TIMED, as launch_file); and execs its arguments. Python, not bash, so neither a BASH_ENV nor an exported
# function in that environment runs before the scrub or changes it, as none can on a first start through env -i. It also makes the
# session's own ZDOTDIR (<session>.zdotdir) afresh at 0700 with clean_env's two files, so nothing
# written there since runs in the restored agent's shells; it empties the folder rather than
# removing it, so two restores at once both finish, and a folder that is not this user's, or holds
# anything else once made, stops the restore before claude starts. Both files 0600,
# and like that folder a session's own, so a later agent of the same name, or its restore, never
# changes them.
resume_file() {
  local name="$1" session="$2" names="$3"
  shift 3
  mkdir -p "${RESUME_DIR}"
  (umask 077
    printf '%s\n' "$@" > "${RESUME_DIR}/${session}.argv"
    python3 -I - "${RESUME_DIR}/${session}.py" "HERDR_ENV ${HERDR_PANE_ENV} ${AGENT_ENV} ${names}" "${AGENT_PREFIXES}" \
      "${HERDR_PANE_ENV}" "${PROJECT_DIR}" "${RESUME_DIR}/${session}.argv" "${AGENT_SHELL%% *}" "${RESUME_DIR}/${session}.zdotdir" \
      "${ZDOT_ENV}" "${ZDOT_PROFILE}" "${name}" "${SWARM_GH_LOG:-}" "${SWARM_HOME}/bin/gh-shim" <<'PY'
import sys
path, keep, prefixes, pane, project, resume, shell, zdotdir, zshenv, zprofile, name, gh_log, gh_shim = sys.argv[1:]
open(path, "w").write(f"""# swarm.sh's restore wrapper (resume_file): the session's ZDOTDIR made afresh, as clean_env makes an
# agent's, and its allowlisted environment, then its arguments.
import os, shutil, stat, sys
z = {zdotdir!r}
old = os.umask(0o077)
try:
    os.mkdir(z, 0o700)
except FileExistsError:
    pass
st = os.lstat(z)
if not stat.S_ISDIR(st.st_mode) or st.st_uid != os.getuid():
    sys.exit("swarm: " + z + " is not a folder of this user's, so the agent is not restored")
os.chmod(z, 0o700)
for e in os.listdir(z):
    p = os.path.join(z, e)
    if os.path.isdir(p) and not os.path.islink(p):
        shutil.rmtree(p, ignore_errors=True)
    else:
        try:
            os.unlink(p)
        except FileNotFoundError:
            pass
for f, text in ((".zshenv", {zshenv!r}), (".zprofile", {zprofile!r})):
    with os.fdopen(os.open(os.path.join(z, f), os.O_WRONLY | os.O_CREAT | os.O_TRUNC | os.O_NOFOLLOW, 0o600), "w") as out:
        out.write(text + "\\n")
if set(os.listdir(z)) - {{".zprofile", ".zshenv"}}:
    sys.exit("swarm: " + z + " holds more than its two files, so the agent is not restored")
os.umask(old)
keep = {sorted(set(keep.split()))!r}
env = {{k: v for k, v in os.environ.items() if k in keep or k.startswith({tuple(prefixes.split())!r})}}
env.update(SWARM_PROJECT={project!r}, SWARM_RESUME={resume!r}, SHELL={shell!r}, ZDOTDIR={zdotdir!r},
           SWARM_GH_LOG={gh_log!r}, SWARM_GH_CALLER={name!r}, PATH=":".join(p for p in ({gh_shim!r}, env.get("PATH", "")) if p))
env.pop("SWARM_GH_VIA", None)
env.pop("SWARM_RUN_TIMED", None)
try:
    env["GPG_TTY"] = os.ttyname(0)
except OSError:
    pass
for n in {pane.split()!r}:
    if not env.get(n):
        env.pop(n, None)
os.execvpe(sys.argv[1], sys.argv[1:], env)
""")
PY
  ) || die "${name}: could not write its restore wrapper in ${RESUME_DIR}"
}

# agent_cmd <tab> <name> <cwd> <role> <prompt-file> [pane-name] — `swarm.sh agent`: start_agent, with
# the story's env: names (story_env) when it starts a builder of a story on the board (<name> is the
# story's slug and <role> a building one), as a conductor's restart of a stacked child does. Refused,
# starting nothing, when another agent of this project runs under <name>'s agent name, cut to 32
# characters (name_clash).
agent_cmd() {
  local names="" story="${BOARD}/stories/${2:-}.md"
  if [[ -f "${story}" && " ${BUILDER_ROLES} " == *" ${4:-} "* ]]; then names="$(story_env "${story}")" || die "${names}"; fi
  [[ -z "${2:-}" ]] || name_clash agent "$2" "${6:-$2}"
  start_agent "${1:-}" "${2:-}" "${3:-}" "${4:-}" "${5:-}" "${6:-${2:-}}" "${names}"
}

# start_agent <tab> <name> <cwd> <role> <prompt-file> [pane-name] [env-names] [model] — an agent in a
# fresh pane with a clean environment (clean_env), plus the variables <env-names> names, which its
# caller has checked with story_env, and agent_env's (agent_env_names), which its restart wrapper keeps
# too (resume_file). Never read from the environment, where any value could stand in.
# [model] runs <role> on another model than its policy's, at its policy's effort (step_up's rung).
start_agent() {
  local tab="$1" name cwd="$3" role="$4" prompt_file="$5" pane_name="${6:-$2}" names="${7:-}" kind model effort pane line
  name="$(agent_name "$2")"   # the one place names are mapped, so `wait <same name>` always finds it
  [[ -f "${prompt_file}" ]] || die "no prompt file ${prompt_file}"
  # Checked before anything starts: a policy that could not be read (its line above) starts nothing.
  line="$(binary_run policy "${role}")" || die "${name}: swarm.sh policy ${role} gave no model and effort (see above); nothing was started"
  read -r kind model effort <<< "${line}"
  model="${8:-${model}}"   # a step-up's rung: the role's family on another model
  local extra; extra="$(agent_env_names)"; names="${extra}${extra:+ }${names}"
  # Before the pane opens, so a refusal leaves no empty pane behind. A claude agent's session id is
  # minted here, once, so a retry reuses it and agents.tsv holds it from the start; codex has none.
  local session=- flags=() resume=()
  # SWARM_RESUME: where the plugin's hooks find a Claude agent's resume command (resume_file).
  # clean_env passes it on with every SWARM_ variable, so it is never on a command line; empty for codex.
  local -x SWARM_RESUME=""
  if [[ "${kind}" == claude ]]; then
    require_trusted "${cwd}"
    # shellcheck disable=SC2119 # takes no argument here
    require_claude
    require_herdr_version
    session="$(python3 -I -c 'import uuid; print(uuid.uuid4())')" || die "${name}: could not mint a session id (python3)"
    SWARM_RESUME="${RESUME_DIR}/${session}.argv"
    # No agent can run `gh pr merge`, a conductor with merge = agent included: it merges through
    # swarm.sh merge, whose gh the guard never reaches. `gh api` could still merge, so the briefs say it too.
    # The session's env goes through --settings, since herdr passes no env. SWARM_AGENT tells the
    # plugin's guard hook the session is an agent's, kept out of the main checkout (hooks/merge-guard.sh).
    # builder_subagent_model: without _FORCE the model setting leaves an Explore subagent on the
    # parent's model (opusplan-spike).
    local env=(SWARM_AGENT "${name}") deny=("Bash(gh pr merge:*)") settings why
    # The fallback reviewer stands in for codex's read-only sandbox: no file tools, no commit or push.
    [[ "${role}" != review-fallback ]] || deny+=(Edit Write NotebookEdit "Bash(git commit:*)" "Bash(git push:*)")
    [[ -n "${CFG_builder_subagent_model}" && " ${BUILDER_ROLES} " == *" ${role} "* ]] \
      && env+=(CLAUDE_CODE_SUBAGENT_MODEL "${CFG_builder_subagent_model}" CLAUDE_CODE_SUBAGENT_MODEL_FORCE 1)
    settings="$(python3 -I -c 'import json, sys; a = sys.argv[1:]; print(json.dumps({"env": dict(zip(a[::2], a[1::2]))}, separators=(",", ":")))' "${env[@]}")" \
      || die "${name}: could not write its --settings (python3)"
    flags=(--model "${model}" --effort "${effort}" --permission-mode auto --disallowedTools "${deny[@]}" --settings "${settings}")
    # What herdr runs to resume the agent after a restart: resume_file's wrapper, then claude as it started.
    resume=(python3 -I "${RESUME_DIR}/${session}.py" claude --resume "${session}" "${flags[@]}")
    why="$(resume_refusal "${resume[@]}")" \
      && die "${name}: herdr would refuse the command that resumes the agent after a restart: ${why}"
  fi
  free_agent_name "${name}"
  rm -f "${PANE_DIR:?}/${name}"   # the last holder's pane record (pane_check), which a retired one took along
  # Once the name is free, so a start refused there leaves no resume files behind.
  [[ "${kind}" != claude ]] || resume_file "${name}" "${session}" "${names}" "${resume[@]}"
  # Before the pane opens, so an agent whose start fails, or whose pane next_pane later prunes from the
  # tab record, is still one its plan's attempt expects (the lead queue's plan lines).
  plan_mark "${tab}" "${pane_name}"
  pane=$(next_pane "${tab}" "${cwd}" "${pane_name}")
  if [[ -n "${OUTER_START_RETRY}" ]]; then
    clean_env "${pane}" "${name}" "${names}"
  else
    # Nothing starts this agent again (swarm.sh agent, conduct, step-up, restart's fresh builder,
    # the fallback reviewer), so a pane whose shell did not take the environment (a cold shell, runs
    # herdr refused; #688) is closed and the start tried once more in a fresh pane. A pane that cannot
    # be closed may still be open: no second pane then. herdr agent start never runs in a pane whose
    # marker was not seen. One start-retry event says whether the fresh pane saved the start, and
    # one whose fresh pane herdr would not open is logged as not saved.
    local first
    clean_env "${pane}" "${name}" "${names}" try
    if [[ -n "${CLEAN_ENV_ERR}" ]]; then
      first="${CLEAN_ENV_ERR//$'\n'/ }"
      herdr pane close "${pane}" >/dev/null 2>&1 || die "${first} (and pane ${pane} could not be closed: close it by hand)"
      echo "swarm: ${first}; pane ${pane} is closed, and the start is tried once more in a fresh pane" >&2
      if ! pane=$(next_pane "${tab}" "${cwd}" "${pane_name}"); then   # next_pane said why
        record_event start-retry "${name}" "${first}; herdr could not open a fresh pane"
        die "${name}: the start was tried once more, but herdr could not open a fresh pane (see above)"
      fi
      clean_env "${pane}" "${name}" "${names}" try
      if [[ -n "${CLEAN_ENV_ERR}" ]]; then
        herdr pane close "${pane}" >/dev/null 2>&1 || CLEAN_ENV_ERR+=" (and pane ${pane} could not be closed: close it by hand)"
        record_event start-retry "${name}" "${CLEAN_ENV_ERR}"
        die "${CLEAN_ENV_ERR}"
      fi
      record_event start-retry "${name}" "ok (${first})"
    fi
  fi
  # A pane codex's settings beside its sandbox (set in the loop below): codex_web_search's flags, which
  # internal/codexstart's Args gives with the reason for each (no update check, hooks off, approvals
  # never, the effort and the web search). Worked out once per start, so its stderr line is said once.
  local codex_args=() codex_lines flag
  if [[ "${kind}" == codex ]]; then
    codex_lines="$(codex_web_search "${name}" "${effort}")" \
      || die "${name}: could not work out the pane codex's start flags (the binary's _codex-web failed)"
    while IFS= read -r flag; do codex_args+=("${flag}"); done <<< "${codex_lines#*$'\n'}"
  fi
  # A freshly split pane is not always an available shell yet (agent_pane_busy): retry once. A refusal
  # that found no agent or pane (start_retryable) gets NOT_FOUND_RETRIES in all, each after a longer
  # nap and said on stderr, in words that hold none of herdr's codes: build_story and review_agent read
  # those codes from this stderr to decide whether the whole start may go again.
  local try out=""
  for (( try = 1; ; try++ )); do
    if [[ ${try} -gt 1 && "${out}" == *agent_not_ready* ]]; then
      # A first start herdr refused as not ready still holds the name in its pane (the agent started,
      # then blocked on a dialog), so a retry there fails as agent_name_taken. Close that pane and
      # start again in a fresh one. Any other refusal (agent_pane_busy) retries in the same pane.
      herdr pane close "${pane}" >/dev/null 2>&1 \
        || die "${name}: herdr refused the start as not ready (${out}), and pane ${pane}, which may hold the name, could not be closed: close it by hand"
      pane=$(next_pane "${tab}" "${cwd}" "${pane_name}")
      clean_env "${pane}" "${name}" "${names}"
    fi
    if [[ "${kind}" == codex ]]; then
      # A planning codex must write its one answer file, and read-only made it ask the user for every
      # write: it runs workspace-write rooted (-C) at its tab's output dir, so it reads as before and
      # writes only there. Any other tab stays read-only.
      local sandbox=(-s read-only) dir root
      dir="$(codex_out_dir "${tab}")"
      if [[ -n "${dir}" ]]; then mkdir -p "${dir}"; sandbox=(-s workspace-write -C "${dir}"); fi
      # Codex asks whether to trust a folder inside a git repo it has not trusted, and the start
      # then fails as not ready, its brief never sent. Trust the repo for this session only: a -c
      # override, never written to ~/.codex/config.toml. The inline table, as a dotted key would
      # split a path holding a dot. A path holding a quote, backslash or control character gets no
      # override, and neither does a repo the user marked untrusted in codex's own config.
      root="$(git -C "${dir:-${cwd}}" rev-parse --show-toplevel 2>/dev/null)" || root=""
      if [[ -n "${root}" && "${root}" != *[\"\\[:cntrl:]]* ]] && ! codex_distrusts "${root}"; then
        sandbox+=(-c "projects={\"${root}\"={trust_level=\"trusted\"}}")
      fi
      out=$(herdr agent start "${name}" --kind codex --pane "${pane}" --timeout "${HERDR_START_MS}" -- \
        "${sandbox[@]}" "${codex_args[@]}" 2>&1) && break
    else
      out=$(herdr agent start "${name}" --kind claude --pane "${pane}" --timeout "${HERDR_START_MS}" -- \
        --session-id "${session}" "${flags[@]}" 2>&1) && break
    fi
    if [[ ${try} -gt ${NOT_FOUND_RETRIES} ]] || { [[ ${try} -gt 1 ]] && ! start_retryable "${out}" >/dev/null; }; then
      # Close the pane rather than leave an empty shell; next_pane prunes it from the tab record.
      herdr pane close "${pane}" >/dev/null 2>&1 || out="${out} (and pane ${pane} could not be closed: close it by hand)"
      die "${name}: herdr could not start the agent: ${out}"
    fi
    if start_retryable "${out}" >/dev/null; then
      echo "swarm: ${name}: herdr found no agent or pane to start it in; trying again in $((START_BACKOFF * try)) s (try $((try + 1)) of $((NOT_FOUND_RETRIES + 1)))" >&2
    fi
    nap $((START_BACKOFF * try))
  done
  # herdr resumes a Claude pane with `claude --resume <id>` alone, which drops every flag above, the
  # guards included, in the pane's whole environment. Reporting the whole command makes a restart
  # resume the agent as it started. As soon as herdr has started it, before the brief, so a pane
  # whose brief is never taken up still has it; as idle, which it is, with the time as its --seq, so
  # the plugin's hooks (hooks/agent-state.sh, which attach the same command) report over it from the
  # brief on. The agent has done nothing yet, so a refusal closes its pane and stops the start.
  local seq
  if [[ "${kind}" == claude ]]; then
    seq="$(python3 -I -c 'import time; print(time.time_ns())')" || seq=""
    if [[ -z "${seq}" ]] || ! out=$(herdr pane report-agent "${pane}" --source swarm --agent claude --state idle \
        --seq "${seq}" --agent-session-id "${session}" -- "${resume[@]}" 2>&1); then
      herdr pane close "${pane}" >/dev/null 2>&1 || out="${out} (and pane ${pane} could not be closed: close it by hand)"
      die "${name}: herdr did not take the command that resumes the agent, so a restart would drop its guards: ${out:-could not read the clock (python3)}"
    fi
  fi
  # Before the brief, so an agent whose brief is not taken up is still on record.
  record_agent "${role}" "${name}" "${kind}" "${model}" "${effort}" "${session}"
  if [[ "${kind}" == codex && -n "$(codex_out_dir "${tab}")" ]]; then
    # Its working directory is the output dir, so say where the brief's relative paths start.
    local brief="${STATE_DIR}/brief-${name}.md"
    mkdir -p "${STATE_DIR}"
    { echo "The project is ${PROJECT_DIR}; every relative path below is relative to it. You can write only in $(codex_out_dir "${tab}")."; echo; cat "${prompt_file}"; } > "${brief}"
    prompt_file="${brief}"
  fi
  # Fable's brief gets SLOW_PROMPT_TIMEOUT_MS in all: herdr's wait stays as it is, and longer reads
  # after it make each of deliver_prompt's two tries half of it. Local, so a later prompt keeps the default.
  local SETTLE_READS="${SETTLE_READS}"
  [[ "${model}" != fable || -n "${SWARM_PROMPT_TIMEOUT_MS:-}" ]] \
    || SETTLE_READS=$(((SLOW_PROMPT_TIMEOUT_MS / 2 - PROMPT_TIMEOUT_MS) / 5000))
  # Local, so a later prompt (a tell) still fails at once on a refusal that found no agent.
  local BRIEF_RETRIES="${NOT_FOUND_RETRIES}"
  deliver_prompt "${name}" "${prompt_file}" "${pane}"
  echo "${name} ${pane} ${kind}:${model}:${effort}"
}

# plan_mark <tab> <name> — for a planning tab (codex_out_dir), touch .swarm/<epic>/started/<name>, <name> as
# the tab record holds it: the attempt's own record of the agents it starts, which the plan lines read beside
# the tab record, since next_pane prunes failed and closed panes from that. Its time is the start's, so a
# mark older than the planner's resume reference is an earlier attempt's. Any other tab, or a <name> that is
# no file name, marks nothing; a mark that cannot be written is said on stderr and stops no start.
plan_mark() {
  local dir
  dir="$(codex_out_dir "$1")"
  [[ -n "${dir}" && -n "$2" && "$2" != */* && "$2" != .* ]] || return 0
  mkdir -p "${dir}/started" 2>/dev/null && touch "${dir}/started/$2" 2>/dev/null \
    || echo "swarm: could not write ${dir}/started/$2, so wait --lead will not say if $2 ends without its output" >&2
}

# codex_distrusts <root> — true when codex's own config marks <root> untrusted
# ([projects."<root>"] with trust_level = "untrusted"), so the start leaves that choice alone.
codex_distrusts() {
  local cfg="${CODEX_HOME:-${HOME}/.codex}/config.toml"
  [[ -f "${cfg}" ]] || return 1
  awk -v want="[projects.\"$1\"]" '
    /^[[:space:]]*\[/ { sec = $0; sub(/^[[:space:]]+/, "", sec); sub(/[[:space:]]+$/, "", sec); next }
    sec == want && /^[[:space:]]*trust_level[[:space:]]*=[[:space:]]*"untrusted"/ { found = 1 }
    END { exit !found }' "${cfg}"
}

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

# codex_out_dir <tab> — where a planning tab's agents write their answers: .swarm/<epic> for
# scope-<epic>, .swarm/<hld> for plan-<hld>; empty for any other tab.
codex_out_dir() {
  case "$1" in
    scope-?*) echo "${PROJECT_DIR}/.swarm/${1#scope-}" ;;
    plan-?*) echo "${PROJECT_DIR}/.swarm/${1#plan-}" ;;
  esac
}

# CLAUDE_PROJECTS: Claude Code's per-project folders (session transcripts, memory), read by cost, outcomes
# and wait's login_expired.
CLAUDE_PROJECTS="${CLAUDE_PROJECTS_DIR:-${CLAUDE_CONFIG_DIR:-${HOME}/.claude}/projects}"

# AGENTS_LOG: one line per agent started (date, role, name, kind, model, effort, session), so
# `cost` can attribute every token to a role. Beside state/, not in it: state/ holds tab records.
AGENTS_LOG="${PROJECT_DIR}/.swarm/agents.tsv"

# SESSIONS_DIR: archive_session's gzip copies of closed agents' session logs, which cost and outcomes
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

# read_state <name> — <name>'s state for a reader that does not wait (tell, free_agent_name):
# session_state's word for a Claude agent, or `herdr:<herdr's status>` for one herdr answers for
# (codex, or no session recorded). The one place such a reader takes herdr's status.
read_state() {
  local s
  s="$(session_state "$1")"
  [[ "${s}" != herdr ]] || s="herdr:$(agent_status "$1")"
  echo "${s}"
}

# waiting_for <state> — what a waiting agent waits for (read_state's `waiting: <waitingFor>`), or
# "a prompt" when its state does not say.
waiting_for() { local w="${1#waiting: }"; [[ "${w}" != "$1" ]] || w="a prompt"; echo "${w}"; }

# login_expired <name> — succeed when <name>'s Claude session stopped on an expired login: only the
# user's /login clears it, so nudging or waiting on it is wasted. The binary's _login-expired entry
# (cmd/swarm/login_expired.go) reads it by internal/sessions' LoginExpired, the last assistant entry or
# prompt in the session's log, sidechain entries left out, with CLAUDE_PROJECTS taken as a glob pattern.
login_expired() { binary_run _login-expired "${AGENTS_LOG}" "$1" "${CLAUDE_PROJECTS}"; }

# record_agent <role> <name> <kind> <model> <effort> <session> — append the agent's line; session is
# '-' for codex.
record_agent() {
  local rc=0
  mkdir -p "$(dirname "${AGENTS_LOG}")"
  # Under the log's lock, so start_rung's drop of an unstarted rung (a read, then a replace) never
  # loses this line.
  state_lock "${AGENTS_LOG}.lock"
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$(date +%F)" "$1" "$2" "$3" "$4" "$5" "${6:--}" >> "${AGENTS_LOG}" || rc=$?
  state_unlock "${AGENTS_LOG}.lock"
  # The version it starts on, for upgrade to print; one it cannot write reads as unknown there.
  # Read first, so a failed read never leaves an empty file in place of the last one.
  local v
  v="$(plugin_version < "${SWARM_HOME}/.claude-plugin/plugin.json" 2>/dev/null)" || v=""
  [[ -z "${v}" ]] || { mkdir -p "${VERSIONS_DIR}" && echo "${v}" > "${VERSIONS_DIR}/$2"; } 2>/dev/null || true
  return "${rc}"
}

# VERSIONS_DIR: the plugin version the agent holding each name started on (record_agent, upgrade).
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
# line was not written, for a command whose only output is that line (intervene). The outcome loses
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
# role is agents.tsv's column 2 on <name>'s last line there (as tell_gone reads it), <name> read as
# agent_name gives it (a slug that starts with a digit is s<slug> there). A name with none that ends in -done<N> (a retired agent, renamed with no line of its
# own) and is under AGENT_NAME_MAX reads the name before the rename, when that has a line; a longer one
# may hold a cut name and gives neither field. The slug is [slug], the one the call site
# has; else it comes from the name, only when the name is whole: agent_name cuts at AGENT_NAME_MAX, so a
# name that long may be cut and gives none rather than a wrong one. A builder's name (its role a
# building one, or no role and a story on the board holding the name) is the slug, whatever it starts
# with; but agent_name puts an s before a slug that starts with no letter, so a name s<not a letter>...
# is the slug only when the board holds a story of that name and none without the s, the slug without
# the s for the reverse, and gives none when the board does not say. Otherwise review-<slug> gives <slug> and conduct-<epic> <epic>, when the role is review or
# conduct or unknown; the backlog's conductor (conductor_name backlog, exactly) gives none, and so does
# any other agent. <name> - or empty is no agent: only [slug] is given. With [whole] non-empty, <name> is
# known whole (a tab record's, which next_pane writes as given, never cut): its slug comes from it at
# any length.
agent_fields() {
  local n="${1:-}" s="${2:-}" whole="${3:-}" role="" r b k st="${BOARD}/stories"
  [[ "${n}" != - ]] || n=""
  if [[ -n "${n}" ]]; then
    # As cut_record: a name already in agent_name's form, the usual one, skips its forks.
    if [[ "${n}" =~ ^[a-z][a-z0-9_-]*$ ]]; then k="${n:0:${AGENT_NAME_MAX}}"; else k="$(agent_name "${n}")"; n="${k}"; fi
    role="$(awk -F'\t' -v n="${k}" '$3 == n { r = $2 } END { print r }' "${AGENTS_LOG}" 2>/dev/null)" || role=""
    # retire_agent cuts the name it renames to 26 or 27 characters before -done<N>, so a retired name of
    # AGENT_NAME_MAX characters or more may hold a cut that another agent's whole name equals: only a
    # shorter one is read as the name before it.
    if [[ -z "${role}" && "${n}" =~ -done[0-9]*$ && ${#n} -lt ${AGENT_NAME_MAX} ]]; then
      r="$(awk -F'\t' -v n="${n%-done*}" '$3 == n { r = $2 } END { print r }' "${AGENTS_LOG}" 2>/dev/null)" || r=""
      [[ -z "${r}" ]] || { role="${r}"; n="${n%-done*}"; }
    fi
    if [[ -z "${s}" && ( ${#n} -lt ${AGENT_NAME_MAX} || -n "${whole}" ) ]]; then
      if [[ "${n}" =~ ^s[^a-z] && ( ( -n "${role}" && " ${BUILDER_ROLES} " == *" ${role} "* ) || -z "${role}" ) ]]; then
        if [[ -f "${st}/${n}.md" && ! -f "${st}/${n#s}.md" ]]; then s="${n}"
        elif [[ -f "${st}/${n#s}.md" && ! -f "${st}/${n}.md" ]]; then s="${n#s}"; fi
      elif [[ -n "${role}" && " ${BUILDER_ROLES} " == *" ${role} "* ]] || [[ -z "${role}" && -f "${st}/${n}.md" ]]; then s="${n}"
      elif [[ "${n}" == review-?* && "${role:-review}" == review ]]; then s="${n#review-}"
      elif [[ "${n}" == conduct-?* && "${role:-conduct}" == conduct ]]; then
        # Not the backlog's conductor; with conductor_name not loaded, no conduct-backlog- name either.
        b="$(conductor_name backlog 2>/dev/null)" || b=""
        [[ "${n}" == "${b}" || ( -z "${b}" && "${n}" == conduct-backlog-* ) ]] || s="${n#conduct-}"
      fi
    fi
  fi
  echo "${s:+slug=${s}}${s:+${role:+ }}${role:+role=${role}}"
}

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
# it), and how long start_rung reads a new rung again before closing it (rung_late).
PROMPT_TIMEOUT_MS="${SWARM_PROMPT_TIMEOUT_MS:-60000}"
# HERDR_BLOCKED_UNSENT: deliver_prompt's words when herdr refused a prompt before sending anything
# because it reads the agent blocked (agent_blocked); tell_deliver matches them to clear that.
HERDR_BLOCKED_UNSENT="herdr did not send it the brief: it is blocked on a question (agent_blocked)"
SLOW_PROMPT_TIMEOUT_MS=300000

# deliver_baseline <name> <target> <prompt-file> — deliver_prompt's baseline, taken before a send:
# herdr's status and completion seq (status, before), and Claude Code's own view, for an agent started
# with a Claude session on record (AGENTS_LOG): the session to read (sess, mark, line). Read idle before
# the send, its busy or waiting is the prompt's work, and the prompt may go again when nothing shows
# (resend). Not listed yet (a new agent), busy, waiting or unreadable before, only its log can say
# (logonly): a new session can be busy on its own start-up, not the prompt. Sets deliver_prompt's locals.
deliver_baseline() {
  local was
  read -r status before <<< "$(agent_info "$2")"
  sess="" mark="" line="" resend="" logonly=""
  if awk -F'\t' -v n="$1" 'NF == 7 && $3 == n && $4 == "claude" { f = 1 } END { exit !f }' "${AGENTS_LOG}" 2>/dev/null; then
    was="$(session_state "$1")"
    if mark="$(session_mark "$1")"; then
      sess="$1" line="${DELIVER_LINE:-$(awk 'NF { print; exit }' "$3")}"
      if [[ "${was}" == idle ]]; then resend=yes; else logonly=yes; fi
    fi
  fi
}

# deliver_prompt <name> <prompt-file> [<pane>] [once] — submit the brief and confirm the agent acted on it.
# `agent start` returns once the agent is ready, but a slow starter (Fable at xhigh) could
# still drop a prompt sent at once, leaving it idle at an empty prompt while every later
# `wait` returned immediately. So the submission waits until herdr sees the agent working
# (or blocked on a question), and fails loudly rather than reporting success. It reports the
# prompt taken on evidence: herdr's reply, or prompt_settle (working, blocked, a turn finished since,
# or, for an agent with a Claude session on record, that session showing it: busy or waiting when it
# read idle before the send, else only the prompt in its log since: DELIVER_LINE, else the file's
# first non-blank line). herdr reading it idle or `unclear` does not outweigh that session: a new
# review agent reads so through the turn it is on. It sends it
# again only on evidence it was not taken: prompt_settle found the agent idle or done with no turn
# finished since, and, if herdr sent it, that Claude session, read idle before, showed no sign of it. herdr's screen can
# read idle through a whole turn (plan-hld-command's four findings tells on 2026-10-24, each sent
# twice), so a prompt herdr sent to any other agent (codex, or a session Claude Code does not list
# yet, or reads busy, waiting or not at all) is never sent again: when prompt_settle finds it idle or
# done with no turn finished since, it succeeds with a warning that herdr sent it the brief and did
# not show the turn start. A
# prompt herdr refused before sending fails at once, naming herdr's code; a start's brief refused as
# agent_not_found or pane_not_found is sent again first, up to BRIEF_RETRIES times. Anything else (no read
# before the prompt, no status) fails saying it may or may not have it.
# With once, it is sent a single time and the caller confirms it: a /goal sent again would reset
# a goal that set, and whether it set is in the session log, not in herdr's status.
deliver_prompt() {
  local name="$1" prompt_file="$2" target="${3:-}" reply verdict status before try sent=0 unread=0 sess="" mark="" line="" resend="" logonly=""
  [[ -n "${target}" ]] || target="${TELL_PANE:-$(own_target "${name}")}"
  if [[ "${4:-}" == once ]]; then
    herdr agent prompt "${target}" "$(cat "${prompt_file}")" >/dev/null 2>&1 \
      || die "${name}: herdr could not send it the prompt; see herdr agent read ${name}"
    return
  fi
  deliver_baseline "${name}" "${target}" "${prompt_file}"
  local nf=0
  for try in 1 2; do
    reply="$(prompt_once "${target}" "${prompt_file}")"
    # A start's brief that herdr refused because it found no agent or pane yet, with nothing sent so
    # far: up to BRIEF_RETRIES more sends, each after a longer nap, from a fresh baseline taken after
    # the nap, herdr's and the session's: what the agent did during it is not the brief's work. Said
    # in words that hold none of herdr's codes (start_agent's loop).
    while [[ ${nf} -lt ${BRIEF_RETRIES} && $((sent + unread)) -eq 0 && ( "${reply}" == agent_not_found || "${reply}" == pane_not_found ) ]]; do
      nf=$((nf + 1))
      echo "swarm: ${name}: herdr found no agent to send the brief to, and sent nothing; sending it again in $((START_BACKOFF * nf)) s (retry ${nf} of ${BRIEF_RETRIES})" >&2
      nap $((START_BACKOFF * nf))
      deliver_baseline "${name}" "${target}" "${prompt_file}"
      reply="$(prompt_once "${target}" "${prompt_file}")"
    done
    case "${reply}" in
      working|blocked) return 0 ;;
      sent) sent=$((sent + 1)) ;;
      unread) unread=$((unread + 1)) ;;
      agent_blocked) [[ ${sent} -eq 0 ]] || return 0   # blocked on a question about the one herdr sent
        [[ ${unread} -eq 0 ]] || die "${name}: it may or may not have the brief: $(sent_note 0 "${unread}"), then herdr refused the next: it is blocked on a question (agent_blocked); it was not sent again, see herdr agent read ${name}"
        die "${name}: ${HERDR_BLOCKED_UNSENT}; answer it, see herdr agent read ${name}" ;;
      *) [[ $((sent + unread)) -gt 0 ]] || die "${name}: herdr did not send it the brief (${reply}); see herdr agent read ${name}"
         die "${name}: $(sent_note "${sent}" "${unread}"), then could not send it again (${reply}); see herdr agent read ${name}" ;;
    esac
    verdict="$(prompt_settle "${target}" "${status}" "${before}" "${sess}" "${mark}" "${line}" "${logonly}")"
    case "${verdict}" in
      taken) return 0 ;;
      again\ *) if [[ ${sent} -gt 0 && -z "${resend}" ]]; then
          echo "warning: ${name}: $(sent_note "${sent}" "${unread}"), and herdr did not show the turn start (it reads it ${verdict#again } with no turn finished since); it was not sent again, see herdr agent read ${name}" >&2
          return 0
        fi ;;
      *) die "${name}: it may or may not have the brief: $(sent_note "${sent}" "${unread}"), then ${verdict#unsure }; it was not sent again, see herdr agent read ${name}" ;;
    esac
  done
  die "${name}: the brief was not taken up: $(sent_note "${sent}" "${unread}"), and herdr reads it ${verdict#again } with no turn finished since; see herdr agent read ${name}"
}

# count_word <n> — once or twice.
count_word() { if [[ "$1" -eq 1 ]]; then echo once; else echo twice; fi; }

# sent_note <sent> <unread> — what deliver_prompt knows went out: the prompts herdr sent, and those
# whose reply could not be read (sent or not, no one knows).
sent_note() {
  if [[ "$1" -gt 0 && "$2" -gt 0 ]]; then echo "herdr sent it the brief once, and its reply to the other try could not be read"
  elif [[ "$1" -gt 0 ]]; then echo "herdr sent it the brief $(count_word "$1")"
  elif [[ "$2" -gt 0 ]]; then echo "herdr's reply to the brief could not be read $(count_word "$2")"
  else echo "herdr sent it nothing"; fi
}

# prompt_once <target> <prompt-file> — submit the prompt once, wait for it to be taken up, and print
# what came of it: working or blocked; herdr's code when it refused before sending anything
# (agent_blocked, agent_not_found, pane_not_found, or server_unavailable: no herdr to send it); sent,
# for any other error (timeout, agent_prompt_stalled, agent_prompt_failed or a code a newer herdr adds:
# herdr may have sent it) or a reply with no status; unread, when herdr failed with no error it could
# read (it may be down: whether it sent anything is unknown).
# herdr's reply (stdout) or error (stderr) is the last JSON line of the two read together: no temp
# file for a TERM to leave behind, and a line herdr adds (warning:, server_binary_stale:) is skipped.
prompt_once() {
  local all r rc=0
  all="$(herdr agent prompt "$1" "$(cat "$2")" --wait --until working --until blocked \
    --timeout "${PROMPT_TIMEOUT_MS}" 2>&1)" || rc=$?
  r="$(last_json "${all}")"
  case "${r}" in
    working:*|blocked:*) echo "${r%%:*}" ;;
    *:agent_blocked|*:agent_not_found|*:pane_not_found|*:server_unavailable) echo "${r#*:}" ;;
    :) if [[ ${rc} -eq 0 ]]; then echo sent; else echo unread; fi ;;
    *) echo sent ;;
  esac
}

# last_json <text> — "<agent_status>:<error code>" from the last line of <text> that is a JSON object,
# either part empty when it has none.
last_json() {
  python3 -I -c 'import json, sys
r = {}
for line in sys.argv[1].splitlines():
    try:
        o = json.loads(line)
    except ValueError:
        continue
    if isinstance(o, dict):
        r = o
a, e = r.get("result") or {}, r.get("error") or {}
print("%s:%s" % ((a.get("agent") or {}).get("agent_status") or "", e.get("code") or ""))' "$1" 2>/dev/null || echo :
}

# agent_info <target> — "<status> <completion_seq>" from herdr agent get, either one - when herdr gives
# none (so read keeps them apart). herdr 0.9.5 gives completion_seq only to a done agent, equal to its
# state_change_seq when the turn completed; any other status has no such key.
agent_info() {
  local s seq
  read -r s seq <<< "$(herdr agent get "$1" 2>/dev/null | json "'%s %s' % (d['result']['agent'].get('agent_status') or '-', d['result']['agent'].get('completion_seq', '-'))" 2>/dev/null)"
  echo "${s:--} ${seq:--}"
}

# SETTLE_READS: how many times prompt_settle reads an agent, 5 s apart: for PROMPT_TIMEOUT_MS, as long
# as a prompt has to be taken up, so a slow starter still idle after herdr's 5 s is not sent it again.
SETTLE_READS=$((PROMPT_TIMEOUT_MS / 5000 > 1 ? PROMPT_TIMEOUT_MS / 5000 : 1))

# prompt_settle <target> <status-before> <completion-before> [<name> <mark> <line> [logonly]] — after a prompt
# that went out (or may have) with no status in herdr's reply, read the agent (agent_info) until it
# shows it took it, and print what came of it, against agent_info's read before the prompt (a status
# of - or unknown there is no baseline). taken: working, blocked, a completion_seq that was not there
# before (a turn finished since), or, given <name>, its Claude session showing it took the prompt
# (session_took past <mark>, for <line>; with logonly, its log alone), so a turn herdr's screen misses
# or reads as unclear, or a short one between two reads, counts. "again <status>": no turn ran: idle before and on the last read with no
# completion_seq, or done with the same completion_seq. Else "unsure <why>": two failed reads in a
# row (herdr down), no baseline, or anything else.
prompt_settle() {
  local s="-" c="-" i misses=0 known=yes
  case "$2" in idle|done|working|blocked) ;; *) known="" ;; esac
  for ((i = 1; i <= SETTLE_READS; i++)); do
    nap 5
    read -r s c <<< "$(agent_info "$1")"
    case "${s}" in
      working|blocked) echo taken; return ;;
      -) misses=$((misses + 1)); if [[ ${misses} -ge 2 ]]; then break; fi; continue ;;
    esac
    misses=0
    if [[ -n "${known}" && "${c}" != - && "${c}" != "$3" ]]; then echo taken; return; fi
    if [[ -n "${4:-}" ]] && session_took "$4" "$5" "$6" "${7:-}"; then echo taken; return; fi
  done
  if [[ -n "${known}" && "${c}" == "$3" ]] && [[ ( "${s}" == idle && "$2" == idle ) || ( "${s}" == "done" && "${c}" != - ) ]]; then echo "again ${s}"
  elif [[ "${s}" == - ]]; then echo "unsure herdr gave no status for it"
  elif [[ -z "${known}" ]]; then echo "unsure herdr reads it ${s}, with nothing from before the prompt to compare it with"
  else echo "unsure herdr reads it ${s} with no turn finished since"; fi
}

# session_mark <name> — the byte size of <name>'s own Claude session log (its agents.tsv session id,
# report.SessionLog's main log), 0 when it has none yet, for session_took to read past. The binary's
# _session-mark entry (cmd/swarm/session_took.go) reads it; it fails, printing nothing on stdout, when
# it finds a log it cannot stat, or when there is no binary (binary_run's die line, on stderr).
session_mark() {
  binary_run _session-mark "${AGENTS_LOG}" "$1" "${CLAUDE_PROJECTS}"
}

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

# IDLE_NUDGES: how many times one `wait` re-prompts a builder that went idle before its story has a
# PR (its turn died on a dropped stream, or it stopped early): nothing else would wake it. Enough to ride
# out a dropped stream; few enough that a builder that is truly stuck still comes back to the lead.
IDLE_NUDGES=3

# nudge_reason <name> — when <name> builds a ready code, docs or chore story that has no open or
# merged PR (a closed one is an earlier attempt's, closed by a counted close), print why a nudge is
# sent and succeed. A name with no story (a conductor, hld, a planner) is never nudged, and a repo
# that cannot be resolved, or a gh or git call that fails, counts as having a PR.
nudge_reason() {
  local slug f src url n
  slug="$(stall_py story "$1")"; [[ -n "${slug}" ]] || return 1
  f="${BOARD}/stories/${slug}.md"
  case "$(fm "${f}" kind)" in ""|code|docs|chore) ;; *) return 1 ;; esac
  [[ "$(fm "${f}" status)" == ready ]] || return 1   # a story being built stays ready until review
  src="$(repo_dir "$(fm "${f}" repo)")" || return 1
  url="$(git -C "${src}" remote get-url origin 2>/dev/null)" || return 1
  n="$(gh pr list -R "${url}" --head "story/${slug}" --state all --json state -q '[.[] | select(.state != "CLOSED")] | length' 2>/dev/null)" || return 1
  [[ "${n}" == 0 ]] || return 1
  echo "you are idle and story/${slug} has no PR"
}

# API_RESUMES: how many API-error stops in a row one `wait` resumes before it returns `stuck: api
# error` for the lead. An API error is transient; one that keeps coming back is not.
API_RESUMES=3
API_RESUME_MSG="Your last turn stopped on an API error; carry on where you stopped."

# pane_text <target> — the recent text of the agent's pane, or nothing when herdr cannot read it.
pane_text() { herdr agent read "$1" --source recent-unwrapped 2>/dev/null || true; }

# pane_sum <target> — the checksum of pane_text, as pane_check takes it.
pane_sum() { printf '%s' "$(pane_text "$1")" | cksum; }

# PANE_DIR: per agent, a file kept by pane_check: its pane's checksum, when status or
# wait first saw the pane so (epoch seconds), and the id of the logged stop its turn ended on (stop_id). It
# moves with the agent when it retires (retire_agent), so its renamed pane logs nothing again, and goes
# when a new agent takes its name.
PANE_DIR="${PROJECT_DIR}/.swarm/panes"

# pane_stop — read pane text on stdin and print "<line number>\t<kind>\t<prompt>\t<line>" for the stop
# its last turn ended on: no reply (⏺ or ●) and no submitted prompt (`> text`) after it. <prompt> is
# the line number of the last submitted prompt above it, 0 for none. The stop is Claude Code's own
# `API Error:` line (or `API Error (<model>):`), after ⏺ or ● at the margin (api-error), or the tool
# result Claude Code gives for a denial, `Error: Permission for this action was denied by the Claude
# Code auto mode classifier.` (auto-denied). An API error whose status is 400 or 404 and whose text
# names the model (model ID, model identifier, inference profile, model_not_found) is model-error: the
# provider refused the model the session asks for, so a resume in that session fails the same way. An agent's own indented text, or a tool's output (⎿) that prints `API Error:` or
# quotes the denial, is neither. The input box at the bottom is not read: a suggestion or half-typed text
# there is no prompt. It is the last two border lines (─ at the margin) with no reply from the upper
# one down; a box higher up (a banner, a dialog) is read as any line.
pane_stop() {
  awk '{ l[NR] = $0 } /^(╭|╰)?─/ { t = b; b = NR }
    END {
      n = NR; if (!t) t = b
      if (t) { n = t - 1; for (i = t; i <= NR; i++) if (l[i] ~ /^(⏺|●)/) n = NR }
      for (i = 1; i <= n; i++) {
        if (l[i] ~ /^(⏺|●)[[:space:]]*API Error( \([^)]*\))?:/) {
          s = i; e = l[i]; sub(/^(⏺|●)[[:space:]]*API Error( \([^)]*\))?:[[:space:]]*/, "", e)
          k = (e ~ /^40[04]([^0-9]|$)/ && tolower(e) ~ /model id([^a-z]|$)|model identifier|inference profile|model_not_found/) ? "model-error" : "api-error"
        }
        else if (l[i] ~ /^[[:space:]]*(⏺|●)/) s = 0
        else if (l[i] ~ /^(>|❯) +[^ ]/) { s = 0; q = i }
        else if (l[i] ~ /^[[:space:]]*⎿[[:space:]]*Error: Permission for this action was denied by the Claude Code auto mode classifier/) { s = i; k = "auto-denied" }
        if (s == i) p = q + 0
      }
      if (s) { x = l[s]; sub(/^[[:space:]]*(⎿|⏺|●)?[[:space:]]*/, "", x); print s "\t" k "\t" p "\t" x }
    }'
}

# turn_ended <name> — succeed when herdr says <name> is done or idle. Its session can still read busy
# after a stop: background shells it left open keep it so.
turn_ended() { [[ "$(agent_status "$1")" =~ ^(done|idle)$ ]]; }

# stop_id <text> <n> <prompt> <line> — a stop's id, <turn>/<line>: the checksum of <text>'s lines from
# the prompt above the stop to the stop (n), `-` with no prompt (0), and the checksum of its line.
stop_id() {
  local turn=-
  [[ "$3" -eq 0 ]] || turn="$(sed -n "$3,$2p" <<< "$1" | cksum | tr ' ' -)"
  printf '%s/%s\n' "${turn}" "$(printf '%s' "$4" | cksum | tr ' ' -)"
}

# pane_check <name> <target> [<sum>] — read <target>'s pane once, keep PANE_DIR/<name>, and set the
# caller's pane_at (when the pane last changed; with no file yet, when the wait began, or now; when
# the screen has the caller's pane_sum, the checksum settle's poll_loop last read, its pane_seen, the
# loop's clock, unless the file's time is newer, as another reader may have moved it meanwhile; else,
# for a pane changed since the file, now),
# pane_kind (the stop its turn ended on, pane_stop, once turn_ended; else empty) and pane_line (that
# stop's line). With <sum> (the pane's
# checksum when wait last resumed it, pane_sum), a pane still that same text is no new stop: the resume
# has not shown yet. A stop is logged as an api-error, model-error or auto-denied incident for <name> with its line
# (record_incident, so with <name>'s slug= and role=)
# unless the record holds it already: the record keeps the stop's id (stop_id) until a read finds no
# stop. It is the same stop when its turn is, or, with no prompt above it left in the window (the
# window scrolled), when its line is. So a stop after a new prompt (a resume) is logged even with no
# stop-free read between. The read and the write are under PANE_DIR/<name>.lock (mkdir(2), through
# perl, as uutils mkdir lets two racers both through), so of concurrent readers one logs and the rest only read. Only status and wait call it. An empty read sets
# both empty.
# ponytail: a lock a killed reader left is broken after a minute.
pane_check() {
  local f="${PANE_DIR}/$1" lock="${PANE_DIR}/$1.lock" text sum seen="" logged="" hit n p line now t new=""
  pane_kind="" pane_at="" pane_line=""
  [[ -n "$1" ]] || return 0
  mkdir -p "${PANE_DIR}" 2>/dev/null || true
  perl -e 'mkdir shift or exit 1' "${lock}" || { find "${lock}" -maxdepth 0 -mmin +1 -exec rmdir {} \; 2>/dev/null; perl -e 'mkdir shift or exit 1' "${lock}"; } || lock=""
  text="$(pane_text "$2")"
  if [[ -n "${text}" ]]; then
    sum="$(printf '%s' "${text}" | cksum)"
    [[ ! -f "${f}" ]] || IFS=$'\t' read -r seen pane_at logged < "${f}" || true
    if [[ -z "${seen}" ]]; then pane_at="${SWARM_WAIT_STARTED:-$(date +%s)}"
    elif [[ -n "${pane_seen:-}" && "${sum}" == "${pane_sum:-}" ]]; then
      [[ "${pane_at}" =~ ^[0-9]+$ && ${pane_at} -ge ${pane_seen} ]] || pane_at="${pane_seen}"
    elif [[ "${sum}" != "${seen}" || -z "${pane_at}" ]]; then pane_at="$(date +%s)"; fi
    hit="$(pane_stop <<< "${text}")"; now="${logged}"; [[ -n "${hit}" ]] || now=""
    if [[ -n "${hit}" ]] && turn_ended "$1" && [[ -z "${3:-}" || "${sum}" != "$3" ]]; then
      IFS=$'\t' read -r n pane_kind p line <<< "${hit}"; pane_line="${line}"; now="$(stop_id "${text}" "${n}" "${p}" "${line}")"
      [[ -n "${logged}" && ( ( "${now%/*}" != - && "${now%/*}" == "${logged%/*}" ) || ( "${now%/*}" == - && "${now#*/}" == "${logged#*/}" ) ) ]] || new=1
    fi
    if [[ -n "${lock}" ]]; then
      { t="$(mktemp "${f}.XXXXXX")" && printf '%s\t%s\t%s\n' "${sum}" "${pane_at}" "${now}" > "${t}" && mv -f "${t}" "${f}"; } 2>/dev/null || true
      [[ -z "${new}" ]] || record_incident "$1" "${pane_kind}: ${line}"
    fi
  fi
  [[ -z "${lock}" ]] || rmdir "${lock}" 2>/dev/null || true
}

# stop_kind <name> <target> — print pane_stop's api-error or model-error when <name>'s turn ended
# (turn_ended) on that `API Error` line; else print nothing and fail. api_stopped succeeds on either.
# They only read, for next and tell; wait reads through pane_check, which logs the stop.
stop_kind() {
  local k
  k="$(pane_text "$2" | pane_stop | cut -f2)"
  [[ "${k}" =~ ^(api|model)-error$ ]] && turn_ended "$1" && echo "${k}"
}
api_stopped() { stop_kind "$1" "$2" > /dev/null; }

# outage_stopped <target> — succeed when <target>'s pane shows its turn ended on a network error and the
# agents' API answers: the binary's _stuck-kinds reads it as outage (leadqueue.OutageKind), whatever
# herdr's status. In a subshell, so a die in binary_run (no binary) ends only it, and fails.
outage_stopped() {
  local f rc=1
  f="$(mktemp "${TMPDIR:-/tmp}/swarm-outage.XXXXXX")" || return 1
  pane_text "$1" > "${f}"
  [[ "$(binary_run _stuck-kinds "${f}" 2>/dev/null)" != outage* ]] || rc=0
  rm -f "${f}"; return "${rc}"
}

# MODEL_ERROR_CHARS: how much of a model-error stop's line `stuck: model error (<line>)` keeps.
MODEL_ERROR_CHARS=200
# model_stuck <line> — wait's line for a model-error stop (pane_stop), its line cut to MODEL_ERROR_CHARS.
model_stuck() { echo "stuck: model error (${1:0:${MODEL_ERROR_CHARS}})"; }

# resume_agent <name> <target> — send API_RESUME_MSG once through deliver_prompt (once: no retry,
# which would send it twice when the resumed turn errors before herdr shows it working); succeed when
# herdr took it. Its line then stands in the pane after the error, so api_stopped no longer holds
# until a new error. deliver_prompt's die ends only the subshell here.
resume_agent() {
  local f rc=0
  f="$(mktemp "${TMPDIR:-/tmp}/swarm-resume.XXXXXX")" || return 1
  printf '%s\n' "${API_RESUME_MSG}" > "${f}"
  (deliver_prompt "$1" "${f}" "$2" once) >/dev/null 2>&1 || rc=$?
  rm -f "${f}"; return "${rc}"
}

# bg_running <name> [<stall_minutes> [<now>]] — succeed when <name>'s Claude session has a background
# task (a shell, an async subagent, a monitor) it started and has not yet been told the end of: it is
# waiting on it. The binary's _bg-running entry (cmd/swarm/bg_running.go, internal/bgtasks) answers,
# over the session's transcript (<projects>/*/<session>.jsonl, as login_expired finds it). A task is a
# tool result's backgroundTaskId, an async_launched agentId or a Monitor call's taskId (a task-list
# tool's taskId is none). A <task-notification> for its <task-id> with a <status> ends it; a check-in on
# a running shell has no <status> and ends nothing. Sidechain entries are skipped, and a transcript that
# cannot be read has none. Only a task launched less than TEST_RUN_STALLS (internal/bgtasks'
# TestRunStalls) times <stall_minutes> (default the config's stall_minutes) before <now> (epoch;
# default the clock) counts, so a task hung for good stops hiding a stall: a review agent's background
# shell sat on a read for 17.5 hours, and nothing reported it (#891). A launch entry with no UTC
# timestamp is too old to count. A background Bash call that is only swarm.sh waits (internal/bgtasks'
# SwarmWait: wait, watch, wait-pr or merge, each with an end of its own, and shell glue) counts at any
# age, so a conductor on a long watch is not stuck. A background Bash task whose launch result names its
# output file (.../tasks/<id>.output) counts only while a process holds that file open (over /proc or
# lsof): once the task's shell and all it started have exited it is no life, notified or not, as on
# 2026-11-15, when three builders sat idle for 3 hours on test runs that had ended. A file that is gone,
# or a process list that cannot be read, leaves the task counting. A test suite still running in the
# pane has no age limit (test_running). binary_run runs in a subshell of its own: with no binary, or a
# build that fails, it dies, and that ends the subshell alone, so the session reads as waiting on no task.
bg_running() {
  # shellcheck disable=SC2154 # assigned in another file
  ( binary_run _bg-running "${AGENTS_LOG}" "$1" "${CLAUDE_PROJECTS}" "${2:-${CFG_stall_minutes}}" "${3:-}" )
}

# between_turns <name> [<herdr status> [<session>]] — succeed when <name> is between turns, though
# Claude Code may read its session busy: herdr's status for it (<herdr status>, else agent_status) is
# done or idle, its session's log shows its turn ended (only a check-in on a background task, which
# ends nothing, may follow), and every background task still live there is a swarm.sh wait, watch or
# wait-pr (with shell glue), which returns on its own; a background swarm.sh merge keeps it busy. A conductor that ended its turn
# on its own watch reads so, where bg_running counts the watch at any age (issue 1502). The session is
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

# turn_stopped <name> — print herdr's status for <name> and succeed when its turn is over with nothing
# live to wake it, however Claude Code reads its session: herdr's status for it (agent_status) is done or idle, its session's log shows its turn ended, and no background task
# is live there, a swarm.sh wait or watch included (a task no process holds the output file of has
# ended). The session is the one agents.tsv records, as session_state reads. The binary's _turn-stopped
# entry (cmd/swarm/turn_stopped.go, internal/bgtasks' Stopped) answers; no session, or a log it cannot
# read, fails. In a subshell, so a die in binary_run (no binary) ends only it, and fails.
turn_stopped() {
  local st
  st="$(agent_status "$1")"
  [[ "${st}" =~ ^(done|idle)$ ]] || return 1
  ( binary_run _turn-stopped "${AGENTS_LOG}" "$1" "${CLAUDE_PROJECTS}" "${st}" ) || return 1
  echo "${st}"
}

# WAIT_STOPPED: set (to anything) for the length of one wait_agent by a conductor's wait --idle
# (wait_conductor's idle). settle then ends on a busy or unknown session read too, printing herdr's done
# or idle, once the turn is over with nothing live (turn_stopped): Claude Code can still read the session
# busy after a background task ended with no notice, which no read of it ever clears.
WAIT_STOPPED=""

# WAIT_IDLE: `idle` for the length of one wait_agent by a builder's wait --idle (wait_command), else
# empty. settle then ends on a busy or unknown read too, printing idle, once turn_idle says the turn is
# over, as tell reads it: background shells, a test run among them, keep the session busy long after.
WAIT_IDLE=""

# sign_blocked <worktree> — print blocked, clear or unknown for whether the signer git is set to use in
# <worktree> can sign its uncommitted work unprompted, over git and gpg-agent or ssh-agent, never a pane,
# and succeed only on blocked. The binary's _sign-blocked entry (cmd/swarm/sign_blocked.go,
# internal/signing) answers. blocked only when the worktree's effective git config has commit.gpgsign
# true, git status --porcelain is not empty and that signer cannot sign: for gpg.format openpgp (the
# default), gpg-agent caches no passphrase for the keygrip of the (sub)key `gpg -u` signs with
# (user.signingkey, else the committer's `Name <email>`, as git passes it; the newest signing subkey
# before the primary, or the one a trailing ! names), asked with KEYINFO of the gpg-connect-agent beside
# the gpg git runs (gpg.program or gpg.openpgp.program, else gpg on PATH), never one found on PATH; for
# ssh, user.signingkey is a public key (a key:: or ssh- literal, or a .pub path with no file at its
# private key path beside it) that ssh-add -L does not list (an empty or locked agent included). clear
# with gpgsign off or a clean tree (before any signer call), a cached key, one with no passphrase, or a
# listed ssh key. unknown for x509, a private ssh key file (never opened; nor is the one beside a .pub,
# only checked to exist), an agent ssh-add cannot reach, anything else it cannot read, and a call past
# 5 s (killed with its process group). It never signs or prompts, never runs gpg.ssh.program, prints no
# key, writes no file and takes no lock. binary_run runs in a subshell of its own: with no binary, or a
# build that fails, it dies, and that ends the subshell alone, so the caller reads no verdict.
sign_blocked() { ( binary_run _sign-blocked "$1" ); }

# test_running <target> — succeed when a process under pane <target>'s shell runs a test suite, however
# long ago it started: the agent is working, however quiet (no TEST_RUN_STALLS limit: a builder's own full
# suite can run for hours). The binary's _test-running entry (cmd/swarm/test_running.go, internal/testrun)
# answers, over herdr's process info for the pane and one `ps -A -o pid=,ppid=,etime=,command=` read: a
# test suite is make with a test or check argument, a shell running scripts/test.sh, or the script itself,
# and a ppid walk goes up from it to herdr's shell_pid. Info or ps that cannot be read is no run. Never
# prints a command. binary_run runs in a subshell of its own: with no binary, or a build that fails, it
# dies, and that ends the subshell alone, so the pane reads as running no test suite.
test_running() {
  ( binary_run _test-running "$(herdr pane process-info --pane "$1" 2>/dev/null || true)" )
}

# usage_state <target> — print `dialog <option>` or `waiting` and succeed when the agent's pane is on
# Claude Code's usage limit (the binary's _usage-limit, internal/screen's UsageLimit); fail otherwise.
# With no binary, binary_run's die ends only its side of the pipe, so the pane reads as no limit.
usage_state() { pane_text "$1" | binary_run _usage-limit; }

# usage_event <name> — log a usage-limit event for <name>, unless its newest events.tsv line is one.
# ponytail: one wait logs once per limit (its own flag); a new limit with no other event for <name>
# since the last is not logged again. A reset time in the event would tell them apart.
usage_event() {
  awk -F'\t' -v n="$1" '$3 == n { k = $2 } END { exit k == "usage-limit" ? 0 : 1 }' "${EVENTS_LOG}" 2>/dev/null \
    || record_event usage-limit "$1"
}

# is_builder <name> — succeed when <name>'s newest agents.tsv line has a building role (BUILDER_ROLES).
is_builder() {
  local r
  r="$(awk -F'\t' -v n="$1" '$3 == n { r = $2 } END { print r }' "${AGENTS_LOG}" 2>/dev/null)"
  [[ -n "${r}" && " ${BUILDER_ROLES} " == *" ${r} "* ]]
}

# pane_quiet <name> <target> — after pane_check: succeed when the caller's pane_at is stall_minutes
# old, the agent runs no background task (bg_running, one whose process still runs, launched less than
# TEST_RUN_STALLS times stall_minutes ago or a swarm.sh wait at any age) and its pane runs no test suite (test_running, at any age), setting the caller's
# state to `stuck: no output for <N>m (<target>)`. An empty read says nothing.
pane_quiet() {
  local min
  [[ -n "${pane_at}" ]] || return 1
  min=$((($(date +%s) - pane_at) / 60))
  # shellcheck disable=SC2154 # assigned in another file
  [[ ${min} -ge ${CFG_stall_minutes} ]] || return 1
  ! bg_running "$1" || return 1
  ! test_running "$2" || return 1
  state="stuck: no output for ${min}m ($2)"
}

# STALL_PATHS: how many of a worktree's changed and untracked files story_work_time reads the mtime of.
STALL_PATHS=300

# story_work_time <slug> — the epoch time a story's worktree last showed work: the newer of its last
# commit and the newest mtime among its changed and untracked files (git status, the first
# STALL_PATHS of them), so a builder holding its diff uncommitted is not stalled; empty when it has
# neither (not started, or its repo is not here).
story_work_time() {
  local src wt ct
  src="$(repo_dir "$(fm "${BOARD}/stories/$1.md" repo 2>/dev/null)")" || return 0
  wt="$(worktree_for "${src}" "$1")"
  ct="$(git -C "${wt}" log -1 --format=%ct 2>/dev/null || true)"
  { GIT_OPTIONAL_LOCKS=0 git -C "${wt}" status --porcelain -z --untracked-files=all 2>/dev/null || true; } \
    | python3 -c '
import os, sys
wt, cap, best = sys.argv[1], int(sys.argv[2]), [float(sys.argv[3])] if sys.argv[3] else []
es, i = sys.stdin.read().split("\0"), 0
while i < len(es) and cap > 0:
    e, i = es[i], i + 1
    if len(e) < 4:
        continue
    i += e[0] in "RC"   # a rename or copy: its source path follows
    cap -= 1
    try:
        best.append(os.lstat(os.path.join(wt, e[3:])).st_mtime)
    except OSError:   # deleted
        pass
print(int(max(best)) if best else "")' "${wt}" "${STALL_PATHS}" "${ct}" || echo "${ct}"
}

# story_rows — one "slug<TAB>agent name<TAB>status<TAB>prs" line per story, for stall_py story.
story_rows() {
  local f r
  while IFS= read -r f; do
    r="$(basename "${f}" .md)"
    printf '%s\t%s\t%s\t%s\n' "${r}" "$(agent_name "${r}")" "$(fm "${f}" status)" "$(fm "${f}" prs)"
  done < <(board stories)
}

# stall_py <mode> <args...> — run the binary's _stall entry (cmd/swarm/stall.go, its rules in
# internal/stall) over EVENTS_LOG: `story <name>` prints the agent's story (stall.StoryFor, over
# story_rows on its stdin); `age <slug> <name> <sign>...` prints stall.Age, or nothing. With no
# binary, binary_run's die ends the $(...) a caller runs this in, which then reads nothing.
stall_py() {
  local rows=""
  [[ "$1" != story ]] || rows="$(story_rows)"
  binary_run _stall "${EVENTS_LOG}" "$@" <<< "${rows}"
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

# longest_child <name> <target> — what a builder's foreground Bash tool call runs, from the binary's
# _longest-child entry (cmd/swarm/longest_child.go, its rules in internal/longestchild) over ps,
# herdr's process info for pane <target> and its last own work (session_mtime):
# `longest-running: pid <PID>, <N> min: <program> (under <its parents>)`, program names only, or
# `longest-running: none named (<why>)`: a codex builder (agents.tsv), whose commands are not traced,
# no Bash tool call running a command, none started since its last own work, or a process list that
# could not be read. With no binary, binary_run's die ends only the $(...), and the fallback line
# names none.
longest_child() {
  local out
  if [[ "$(awk -F'\t' -v n="$1" '$3 == n { h = $4 } END { print h }' "${AGENTS_LOG}" 2>/dev/null)" == codex ]]; then
    echo "longest-running: none named (a codex builder)"; return
  fi
  out="$(binary_run _longest-child "$(herdr pane process-info --pane "$2" 2>/dev/null)" "$(session_mtime "$1")")" || true
  echo "${out:-longest-running: none named (its processes could not be read)}"
}

# agent_stalled <name> <since> <target> — when <name> is a story's builder that has shown no sign of
# life for stall_minutes (stall.Age, through stall_py), counting <since> (epoch: when the wait began), its worktree's last
# commit or edit (story_work_time) and its newest own work across its session log and its subagents'
# logs (session_mtime) as signs, print how many minutes and succeed. Only once the rest already
# looks stalled is pane <target> asked whether it runs a test suite (test_running, at any age), and its
# transcript whether it waits on a background task of its own (bg_running, one whose process still runs,
# launched less than TEST_RUN_STALLS times stall_minutes ago): either is work, so no stall. Only then are its PRs asked
# for their updatedAt, so gh is rarely called. Last, with no PR update either, its worktree is asked
# whether its signer can sign its uncommitted work (sign_held): a builder that cannot, whose own last
# sign of life (the wait's start left out) is less than TEST_RUN_STALLS times stall_minutes old, waits
# on a person, so no stall.
# After the minutes it prints those three reads as stall_reads words them, `bg=0 test=0 sign=0`: each
# read 0 to get there, and none is read again after the verdict.
agent_stalled() {
  local slug url age own ct sl prs=()
  slug="$(stall_py story "$1")"
  [[ -n "${slug}" ]] || return 1
  ct="$(story_work_time "${slug}")"; sl="$(session_mtime "$1")"
  age="$(stall_py age "${slug}" "$1" "$2" "${ct}" "${sl}")"
  # shellcheck disable=SC2154 # assigned in another file
  [[ -n "${age}" && "${age}" -ge "${CFG_stall_minutes}" ]] || return 1
  ! test_running "$3" || return 1
  ! bg_running "$1" "${CFG_stall_minutes}" || return 1
  for url in $(fm "${BOARD}/stories/${slug}.md" prs | grep -o 'https://github.com/[^] ,"]*/pull/[0-9]*'); do
    prs+=("$(gh pr view "${url}" --json updatedAt -q .updatedAt 2>/dev/null || true)")
  done
  age="$(stall_py age "${slug}" "$1" "$2" "${ct}" "${sl}" "${prs[@]+"${prs[@]}"}")"
  [[ -n "${age}" && "${age}" -ge "${CFG_stall_minutes}" ]] || return 1
  # The builder's own age, with the wait's start ($2) left out: that start keeps age under the wait's
  # length, and a 60-minute wait would hold a builder quiet for a day.
  own="$(stall_py age "${slug}" "$1" "${ct}" "${sl}" "${prs[@]+"${prs[@]}"}")"
  ! sign_held "$1" "${slug}" "${own}" || return 1
  echo "${age} bg=0 test=0 sign=0"
}

# stall_reads <name> <target> — print `bg=0|1 test=0|1 sign=0|1`, read fresh with the checks
# agent_stalled makes once the rest looks stalled: <name>'s session waits on a background task
# (bg_running, its process still running, within TEST_RUN_STALLS times stall_minutes), pane <target> runs a test suite
# (test_running, at any age), and its story's worktree holds work its signer cannot sign (sign_held,
# which logs a change of state as agent_stalled's read does). sign is read only for an agent with a story
# (stall_py story), at the builder's own age from its worktree and session log; its PRs are not asked,
# so no gh call.
stall_reads() {
  local slug own bg=0 test=0 sign=0
  # shellcheck disable=SC2154 # assigned in another file
  ! bg_running "$1" "${CFG_stall_minutes}" || bg=1
  ! test_running "$2" || test=1
  slug="$(stall_py story "$1")" || slug=""
  if [[ -n "${slug}" ]]; then
    own="$(stall_py age "${slug}" "$1" "$(story_work_time "${slug}")" "$(session_mtime "$1")")"
    ! sign_held "$1" "${slug}" "${own}" || sign=1
  fi
  echo "bg=${bg} test=${test} sign=${sign}"
}

# wait_activity <name> <target> <since> — when <name> made no progress since <since> (epoch: when the
# wait began; a sign in that same second counts as progress), neither a commit or edit in its story's worktree (story_work_time) nor its own work in
# its session log (session_mtime), as agent_stalled reads them, print `activity=<x>`: the stall_reads
# that are 1, comma-joined, or none. Print nothing when it made progress.
wait_activity() {
  local slug t on="" r
  slug="$(stall_py story "$1")" || slug=""
  for t in "$([[ -z "${slug}" ]] || story_work_time "${slug}")" "$(session_mtime "$1")"; do
    [[ ! "${t}" =~ ^[0-9]+$ || "${t}" -lt "$3" ]] || return 0   # the wait's own second counts: a sign then is progress
  done
  for r in $(stall_reads "$1" "$2"); do
    [[ "${r#*=}" == 0 ]] || on+="${on:+,}${r%%=*}"
  done
  echo "activity=${on:-none}"
}

# sign_held <name> <slug> <age> — succeed when <slug>'s worktree (found as story_work_time finds it)
# holds uncommitted work its signer cannot sign unprompted (sign_blocked says blocked) and <age>, the
# minutes since the builder's own last sign of life (its worktree, session log, PRs and the swarm's
# actions on its story; never the wait's start), is under TEST_RUN_STALLS times stall_minutes: past
# that, or with no sign at all (an empty <age>), the builder may be hung on something else, so the probe
# is not asked and it stalls. Each change of
# the probe's state is an incident for <name> (record_incident, its slug= <slug>), since both callers of agent_stalled run it in $(...) and
# keep nothing between polls: on blocked, `sign-blocked: <slug> (unsigned work since <time>)`, <time> the
# worktree's last commit in ISO UTC, unless the newest sign-blocked or sign-clear incident for <name> is
# that same line; on clear, `sign-clear: <slug>` when the newest is a sign-blocked one. So blocked,
# clear, blocked logs two, and a new commit before the next block logs another. unknown logs nothing and
# fails. The newest is read and the line written under PANE_DIR/<name>.sign.lock (mkdir(2), as in
# pane_check, a lock a killed wait left broken after a minute), after the probe: of two waits on one
# builder at once, the one that takes the lock logs, and the other logs nothing but holds or fails on
# its own probe.
sign_held() {
  local src wt cap state at line lock="${PANE_DIR}/$1.sign.lock" last
  cap="$(binary_run _bg-running --cap)" || return 1
  [[ -n "$3" && "$3" -lt $((cap * CFG_stall_minutes)) ]] || return 1
  src="$(repo_dir "$(fm "${BOARD}/stories/$2.md" repo 2>/dev/null)")" || return 1
  wt="$(worktree_for "${src}" "$2")"
  [[ -d "${wt}" ]] || return 1
  state="$(sign_blocked "${wt}")" || true
  case "${state}" in
    blocked)
      at="$(TZ=UTC git -C "${wt}" log -1 --format=%cd --date=format-local:%Y-%m-%dT%H:%M:%SZ 2>/dev/null || true)"
      line="sign-blocked: $2 (unsigned work since ${at:-no commit})" ;;
    clear) line="sign-clear: $2" ;;
    *) return 1 ;;
  esac
  mkdir -p "${PANE_DIR}" 2>/dev/null || true
  if perl -e 'mkdir shift or exit 1' "${lock}" \
    || { find "${lock}" -maxdepth 0 -mmin +1 -exec rmdir {} \; 2>/dev/null; perl -e 'mkdir shift or exit 1' "${lock}"; }; then
    last="$(awk -F'\t' -v n="$1" "${EVENT_OUTCOME_AWK}"'
      $2 == "incident" && $3 == n && outcome($5) ~ /^sign-(blocked|clear):/ { l = outcome($5) } END { print l }' \
      "${EVENTS_LOG}" 2>/dev/null || true)"
    if [[ "${state}" == blocked && "${last}" != "${line}" ]] || [[ "${state}" == clear && "${last}" == sign-blocked:* ]]; then
      record_incident "$1" "${line}" "$2"
    fi
    rmdir "${lock}" 2>/dev/null || true
  fi
  [[ "${state}" == blocked ]]
}

# STALL_POLL_MS: how often `wait --stall` checks whether the agent it waits on has stalled.
STALL_POLL_MS="${SWARM_STALL_POLL_MS:-60000}"
# WAIT_STALLED: the exit code of `wait --stall` when it returns because the agent stalled.
WAIT_STALLED=3
# WAIT_STUCK: the exit code of any `wait` that returns "stuck: ..." (an API error resumes did not
# clear, or a pane quiet for stall_minutes): distinct from a stall, which a conductor closes on.
WAIT_STUCK=4
# WAIT_NOT_IDLE: the exit code of `wait --idle` when the wait ended 0 on anything but idle or done.
# shellcheck disable=SC2034 # read in another file
WAIT_NOT_IDLE=5
# WAIT_ENDED: the exit code of `wait --stall` when it ends because its agent was closed or retired,
# or its story left the board: the line it prints starts `ended: ` (wait_ends).
WAIT_ENDED=6
# WAIT_HELD: the exit code of `wait --stall` when another wait --stall on the same agent, run from the
# same pane, still runs: the line it prints starts `already waiting: ` and names that wait's pid.
WAIT_HELD=7

# WAIT_STORY: the slug of the story a wait --stall's agent builds, read once as the wait began
# (stall_py story), so the wait can tell once it has left the board; empty on any other wait.
WAIT_STORY=""
# WAIT_CLAIM: the agent a wait --stall holds the claim on (wait_claim), for its EXIT trap to release.
WAIT_CLAIM=""

# wait_ends <name> <target> — on a wait --stall, print the line the wait ends on and succeed, or fail
# printing nothing while it waits on: the binary's _wait-ends check (cmd/swarm/wait_ends.go, its rules
# internal/stall's WaitEnds), over one read of herdr's agent list. `ended: ...` when herdr lists no
# agent of that name in pane <target> (closed, or retired as its -done name) or WAIT_STORY left the
# board; herdr's done or idle when the agent's turn is over with nothing live, as turn_stopped reads it.
# In a subshell, so a die in binary_run (no binary) ends only it, and the wait goes on.
wait_ends() {
  ( binary_run _wait-ends check "$1" "$2" "${WAIT_STORY:--}" "${AGENTS_LOG}" "${CLAUDE_PROJECTS}" ) 2>/dev/null
}

# wait_claim <name> — make this run (its pid, $$) the one wait --stall on <name> from the caller's pane
# (HERDR_PANE_ID), through the binary's _wait-ends claim, and set an EXIT trap that releases it. When
# another such wait still runs, print its `already waiting: ...` line and fail with WAIT_HELD. A claim
# that cannot be made is said on stderr, and the wait runs unclaimed.
wait_claim() {
  local out rc=0
  out="$(binary_run _wait-ends claim "$1" "${HERDR_PANE_ID:--}" "$$")" || rc=$?
  if [[ ${rc} -ne 0 && "${out}" == "already waiting: "* ]]; then echo "${out}"; return "${WAIT_HELD}"; fi
  [[ ${rc} -eq 0 ]] || return 0
  WAIT_CLAIM="$1"
  trap 'wait_release' EXIT
}

# wait_release — the EXIT trap wait_claim sets: drop this run's claim on WAIT_CLAIM, if it still holds it.
wait_release() {
  [[ -z "${WAIT_CLAIM}" ]] || ( binary_run _wait-ends release "${WAIT_CLAIM}" "${HERDR_PANE_ID:--}" "$$" ) >/dev/null 2>&1 || true
}

# timed_out <stderr file> — true when herdr's failed agent wait only timed out.
timed_out() { grep -q '"timeout"' "$1"; }

# herdr_events <target> <timeout-ms> — the binary's _herdr-events (internal/herdrwait) on herdr's event
# stream at HERDR_SOCKET_PATH (herdr sets it in every pane): print idle, blocked, done or gone the
# moment the agent reaches it, or fail with 3 at the timeout; any other failure (2 with no socket or no
# stream, when _herdr-events prints how much of <timeout-ms> is left) sends the caller to herdr agent wait.
herdr_events() {
  [[ -S "${HERDR_SOCKET_PATH:-}" ]] || return 2
  binary_run _herdr-events "${HERDR_SOCKET_PATH}" "$1" "$2"
}

# poll_loop <target> <name> <ms> <deadline> [<since>] — settle's wake-up: the binary's _poll-loop
# (cmd/swarm/poll_loop.go, its rules internal/herdrwait's PollLoop) on herdr's event stream at
# HERDR_SOCKET_PATH, one process for as many slices as it can. Its first slice is <ms>, each after it
# STALL_POLL_MS, none past <deadline> (as now_ms). It sleeps through a slice where herdr gives no word
# and every read it makes without a process says a pass would end nothing: Claude Code's session file
# says busy, pane_check's file says the pane changed under stall_minutes ago, the pane shows no usage
# limit, and on a wait --stall (<since>) WAIT_STORY is on the board and the builder's age is under
# stall_minutes, and the pane still holds the agent <name>. On a wait --idle (WAIT_IDLE), the session's
# log must not end the turn either (turn_over's read). Succeeds when a pass is due, printing the
# loop's clock for the pane, `<epoch> <cksum line>`: when the pane last changed, by pane_check's file
# and the loop's reads of the screen, and the checksum of the screen it last read; nothing when it read
# none. pane_check takes the time when the screen it reads has that checksum.
# With no socket, on a wait --past, or when the stream fails, it prints how long herdr agent wait is
# to wait (what was left of the slice, else <ms>) and fails; after a stream that failed, the loop's
# clock follows on the same line.
poll_loop() {
  local out="" rc=1
  if [[ -z "${PAST_SHA}" && -S "${HERDR_SOCKET_PATH:-}" ]]; then
    out="$( (binary_run _poll-loop "${HERDR_SOCKET_PATH}" "$1" "$2" "$3" "${STALL_POLL_MS}" "$4" "${5:--}" "${WAIT_STORY:--}" \
      "${CFG_stall_minutes}" "${AGENTS_LOG}" "${CLAUDE_PROJECTS}" "${CLAUDE_CONFIG_DIR:-${HOME}/.claude}/sessions" "${WAIT_IDLE:--}") 2>/dev/null)" && rc=0
  fi
  if [[ ${rc} -eq 0 ]]; then [[ ! "${out}" =~ ^[0-9]+\ [0-9]+\ [0-9]+$ ]] || echo "${out}"; return 0; fi
  [[ "${out}" =~ ^[0-9]+(\ [0-9]+\ [0-9]+\ [0-9]+)?$ ]] || out="$3"
  echo "${out}"; return 1
}

# herdr_step <target> <ms> <err> — one step of herdr_wait: herdr's event stream (herdr_events) for
# <ms>, or, when it has no stream or fails any other way, herdr agent wait for what is left of the
# step, its stderr in <err>. Prints the agent's state and succeeds; fails with 1 when the step timed
# out, and 2 when herdr failed or answered with no agent status.
herdr_step() {
  local target="$1" ms="$(($2 > 1 ? $2 : 1))" err="$3" out rc=0
  : > "${err}"
  out="$(herdr_events "${target}" "${ms}")" || rc=$?
  case "${rc}" in
    0) echo "${out}"; return 0 ;;
    3) return 1 ;;
  esac
  [[ ! "${out}" =~ ^[0-9]+$ ]] || ms="${out}"   # what _herdr-events left of the step
  if out="$(herdr agent wait "${target}" --timeout "${ms}" 2>"${err}")"; then
    json "d['result']['agent']['agent_status']" <<< "${out}" && return 0
    return 2
  fi
  timed_out "${err}" && return 1
  return 2
}

# stalled_state <agent_stalled's output> — the state a wait ends on when its agent stalled: the line
# `stalled: working <min> min ...`, then a second line with agent_stalled's three reads, which only
# wait_agent reads.
stalled_state() {
  echo "stalled: working ${1%% *} min with no commit, edit, own work in the session log or PR update"
  [[ "$1" != *" "* ]] || echo "${1#* }"
}

# PAST_SHA, PAST_WT, PAST_BRANCH, PAST_ORIGIN: what `wait --past <sha> <slug>` set (past_target): the
# commit the wait looks past, and the story's worktree, branch and repo origin. Empty on any other wait.
PAST_SHA=""; PAST_WT=""; PAST_BRANCH=""; PAST_ORIGIN=""
# PAST_GH_WAIT: the most seconds past_pushed's gh read of the PR's head may take before that poll counts as
# not pushed; less when the wait has less left, but never under PAST_GH_MIN, the time a gh call needs to
# answer on a busy machine.
PAST_GH_WAIT=30
PAST_GH_MIN=5

# past_pushed <end-ms> — on a wait --past, print the worktree's HEAD and succeed once the builder has
# pushed past PAST_SHA: HEAD is another commit, the worktree is clean (git status --porcelain prints
# nothing, as review_at_head requires) and the PR's head (gh pr view --json headRefOid) is HEAD, with
# HEAD and the clean worktree read again once gh has answered. git reads the worktree on every call;
# gh is asked only once HEAD has moved and the worktree is clean, so a poll with nothing new costs no
# GitHub call. That call may take PAST_GH_WAIT, or what is left until <end-ms> (the wait's deadline, as
# now_ms) when that is less, but never under PAST_GH_MIN, so a slow GitHub cannot hold the wait long
# past its timeout and a read at the deadline still asks. Fails, printing nothing, otherwise, and on
# any other wait.
past_pushed() {
  local at st pr secs
  [[ -n "${PAST_SHA}" ]] || return 1
  at="$(git -C "${PAST_WT}" rev-parse HEAD 2>/dev/null)" || return 1
  [[ "${at}" =~ ^[0-9a-f]{40}$ && "${at}" != "${PAST_SHA}" ]] || return 1
  st="$(git -C "${PAST_WT}" status --porcelain 2>/dev/null)" || return 1
  [[ -z "${st}" ]] || return 1
  secs=$((($1 - $(now_ms) + 999) / 1000))
  [[ ${secs} -le ${PAST_GH_WAIT} ]] || secs=${PAST_GH_WAIT}
  [[ ${secs} -ge ${PAST_GH_MIN} ]] || secs=${PAST_GH_MIN}
  pr="$(within "${secs}" gh pr view "${PAST_BRANCH}" -R "${PAST_ORIGIN}" --json headRefOid --jq .headRefOid \
    </dev/null 2>/dev/null)" || return 1
  [[ "${pr}" == "${at}" ]] || return 1
  # The builder may have committed or edited while gh answered: HEAD and a clean worktree are read again.
  [[ "$(git -C "${PAST_WT}" rev-parse HEAD 2>/dev/null)" == "${at}" ]] || return 1
  st="$(git -C "${PAST_WT}" status --porcelain 2>/dev/null)" && [[ -z "${st}" ]] || return 1
  echo "${at}"
}

# herdr_wait <target> <name> <timeout-ms> [<since>] — the wait for an agent with no Claude session to
# read (codex, or no session recorded), and the one place a wait takes herdr's own status: herdr_step
# in STALL_POLL_MS steps. With <since>, between steps an agent stalled since then (agent_stalled)
# ends the wait with "stalled: ..." (stalled_state), and so does a pane quiet for stall_minutes (pane_check, then
# pane_quiet). A step that fails other than by timing out ends the stepping, and the last step, for
# what is left of <timeout-ms>, then fails as one unbroken wait does: 1, with herdr's stderr from the
# step that failed (why) and the last. On a wait --past, after every step, the last too, a builder that
# pushed past PAST_SHA (past_pushed) ends it first, with "pushed <sha>". With <since>, after each step
# that timed out, wait_ends' line (`ended: ...`, or herdr's done or idle) ends it before any stall check,
# and so does it after a last step that failed or timed out, in place of that failure.
herdr_wait() {
  local target="$1" name="$2" left="$3" since="${4:-}" err min state rc end why="" pane_kind="" pane_at="" pane_line="" out pushed
  end=$(($(now_ms) + left))
  err="$(mktemp "${TMPDIR:-/tmp}/swarm-wait.XXXXXX")"
  while [[ ${left} -gt ${STALL_POLL_MS} ]]; do
    rc=0; out="$(herdr_step "${target}" "${STALL_POLL_MS}" "${err}")" || rc=$?
    if [[ -n "${PAST_SHA}" ]] && pushed="$(past_pushed "${end}")"; then rm -f "${err}"; echo "pushed ${pushed}"; return 0; fi
    [[ ${rc} -ne 0 ]] || { rm -f "${err}"; echo "${out}"; return 0; }
    [[ ${rc} -eq 1 ]] || { why="$(cat "${err}")"; left=$((end - $(now_ms))); break; }
    left=$((left - STALL_POLL_MS))
    if [[ -n "${since}" ]] && out="$(wait_ends "${name}" "${target}")"; then rm -f "${err}"; echo "${out}"; return 0; fi
    if [[ -n "${since}" ]] && min="$(agent_stalled "${name}" "${since}" "${target}")"; then
      rm -f "${err}"; stalled_state "${min}"; return
    fi
    pane_check "${name}" "${target}"
    if pane_quiet "${name}" "${target}"; then rm -f "${err}"; echo "${state}"; return; fi
  done
  rc=0; out="$(herdr_step "${target}" "${left}" "${err}")" || rc=1
  if [[ -n "${PAST_SHA}" ]] && pushed="$(past_pushed "${end}")"; then rm -f "${err}"; echo "pushed ${pushed}"; return 0; fi
  if [[ ${rc} -ne 0 && -n "${since}" ]] && pushed="$(wait_ends "${name}" "${target}")"; then rm -f "${err}"; echo "${pushed}"; return 0; fi
  [[ -z "${out}" ]] || echo "${out}"
  [[ ${rc} -eq 0 ]] || { [[ -z "${why}" ]] || echo "${why}" >&2; cat "${err}" >&2; }
  rm -f "${err}"; return "${rc}"
}

# SETTLED: the session states a wait returns on.
SETTLED='^(idle|waiting|gone)(:|$)'

# now_ms — the time in milliseconds (bash 3.2 has no EPOCHREALTIME). sleep_ms <ms> — sleep that
# long; nothing for zero or less.
now_ms() { python3 -c 'import time; print(int(time.time() * 1000))'; }
sleep_ms() { [[ $1 -le 0 ]] || sleep "$(($1 / 1000)).$(printf '%03d' $(($1 % 1000)))"; }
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

# settle <target> <name> <timeout-ms> [<since>] [wake] — block until the agent settles and print its
# state. A Claude agent has settled when its session says so (session_state: idle, waiting or gone);
# herdr is only the wake-up, in STALL_POLL_MS slices (poll_loop, else herdr's agent wait), and its
# status is never parsed: poll_loop runs on through each slice no pass would end on, and returns at a slice's end.
# The session is read before the first wake and right after each; every decision is taken on that
# read. Settled, it returns at once. A herdr wait that fails other than by timing out fails the wait.
# A busy agent whose pane is on the usage limit (usage_state) ends it with "usage-limit <usage_state>",
# before any other pane check. Each other busy read also reads the pane once (pane_check, past the
# caller's resumed_sum): a turn that stopped on an API error ends it with "api error", one that stopped
# on a model error (pane_stop's model-error) with "model error <line>", and a
# pane that has not changed for stall_minutes (pane_quiet) with "stuck: no output ...".
# With <since>, a busy builder stalled since then (agent_stalled) ends it with "stalled: ..."
# (stalled_state). Busy or
# unknown (said once on stderr), it sleeps out the rest of the slice, the last one only to the
# deadline (now plus <timeout-ms>), where it reads once more, prints that state and fails. With
# wake (after a nudge), an idle read ends the wait only once a whole slice has passed, unless the
# session read busy (or waiting, or gone) in between: two nudges are never closer than a slice.
# On a wait --past, every read, the first and the last too, first asks past_pushed: a builder that pushed
# past PAST_SHA ends the wait with "pushed <sha>", whatever its session says. herdr_wait asks it after each step.
# With WAIT_STOPPED set, a busy or unknown read, the first too, ends the wait with herdr's done or idle
# once turn_stopped says the turn is over with nothing live. With <since> (a wait --stall), a busy or
# unknown read, the first too, ends it on wait_ends' line: `ended: ...` for an agent closed or retired
# or a story gone from the board, or herdr's done or idle once the turn is over with nothing live.
# With WAIT_IDLE set (a builder's wait --idle), a busy read, the first too, ends the wait with idle once
# turn_idle says the turn is over as tell reads it, background shells live or not; after a nudge
# (wake), only once a whole slice has passed, so the turn's end before the nudge never counts.
settle() {
  local target="$1" name="$2" since="${4:-}" wake="${5:-}" state deadline t0 end err min said="" rc=0 hold=0 lim pushed stopped ms
  local pane_kind="" pane_at="" pane_line="" pane_seen="" pane_sum="" crc len idle_at=0
  state="$(session_state "${name}")"
  if [[ -n "${PAST_SHA}" ]] && pushed="$(past_pushed "$(($(now_ms) + $3))")"; then echo "pushed ${pushed}"; return 0; fi
  [[ "${state}" != herdr ]] || { herdr_wait "${target}" "${name}" "$3" "${since}"; return; }
  if [[ -n "${WAIT_STOPPED}" && "${state}" =~ ^(busy|unknown)$ ]] && stopped="$(turn_stopped "${name}")"; then echo "${stopped}"; return 0; fi
  if [[ -n "${since}" && "${state}" =~ ^(busy|unknown)$ ]] && stopped="$(wait_ends "${name}" "${target}")"; then echo "${stopped}"; return 0; fi
  if [[ -n "${WAIT_IDLE}" && -z "${wake}" && "${state}" == busy ]] && turn_idle "${name}"; then echo idle; return 0; fi
  err="$(mktemp "${TMPDIR:-/tmp}/swarm-wait.XXXXXX")"; deadline=$(($(now_ms) + $3))
  [[ -z "${wake}" ]] || { hold=$(($(now_ms) + STALL_POLL_MS)); idle_at=${hold}; }
  while [[ ${hold} -gt 0 || ! "${state}" =~ ${SETTLED} ]]; do   # loose-match: ok SETTLED is a fixed regex
    t0="$(now_ms)"; end=$((t0 + STALL_POLL_MS < deadline ? t0 + STALL_POLL_MS : deadline))
    pane_seen=""; pane_sum=""; crc=""; len=""
    if [[ ${end} -gt ${t0} ]]; then
      if ms="$(poll_loop "${target}" "${name}" $((end - t0)) "${deadline}" "${since}")"; then read -r pane_seen crc len <<< "${ms}"
      else
        read -r ms pane_seen crc len <<< "${ms}"
        herdr agent wait "${target}" --timeout "${ms}" >/dev/null 2>"${err}" || timed_out "${err}" || rc=1
      fi
      pane_sum="${crc:+${crc} ${len}}"
    fi
    state="$(session_state "${name}")"
    if [[ -n "${PAST_SHA}" ]] && pushed="$(past_pushed "${deadline}")"; then state="pushed ${pushed}"; rc=0; break; fi
    if [[ -n "${WAIT_STOPPED}" && "${state}" =~ ^(busy|unknown)$ ]] && stopped="$(turn_stopped "${name}")"; then state="${stopped}"; rc=0; break; fi
    if [[ -n "${since}" && "${state}" =~ ^(busy|unknown)$ ]] && stopped="$(wait_ends "${name}" "${target}")"; then state="${stopped}"; rc=0; break; fi
    if [[ -n "${WAIT_IDLE}" && "${state}" == busy ]] && { [[ ${idle_at} -eq 0 ]] || [[ $(now_ms) -ge ${idle_at} ]]; } && turn_idle "${name}"; then
      state=idle; rc=0; break
    fi
    [[ "${state}" =~ ^(idle|unknown)$ ]] || hold=0
    if [[ "${state}" =~ ${SETTLED} ]] && [[ ${hold} -eq 0 || $(now_ms) -ge ${hold} ]]; then rc=0; break; fi   # loose-match: ok SETTLED is a fixed regex
    if [[ ${rc} -ne 0 ]]; then cat "${err}" >&2; break; fi
    if [[ "${state}" == unknown && -z "${said}" ]]; then
      said=1; echo "swarm: ${name}: Claude Code gives no state for its session (unknown); waiting on" >&2
    fi
    if [[ "${state}" == busy ]] && lim="$(usage_state "${target}")"; then state="usage-limit ${lim}"; break; fi
    [[ "${state}" != busy ]] || pane_check "${name}" "${target}" "${resumed_sum:-}"
    if [[ "${state}" == busy && "${pane_kind}" == api-error ]]; then state="api error"; break; fi
    if [[ "${state}" == busy && "${pane_kind}" == model-error ]]; then state="model error ${pane_line}"; break; fi
    if [[ "${state}" == busy && -n "${since}" ]] && min="$(agent_stalled "${name}" "${since}" "${target}")"; then
      state="$(stalled_state "${min}")"; break
    fi
    if [[ "${state}" == busy ]] && pane_quiet "${name}" "${target}"; then break; fi
    t0="$(now_ms)"
    if [[ ${t0} -ge ${deadline} ]]; then rc=1; break; fi
    sleep_ms $((end - t0))
  done
  rm -f "${err}"; echo "${state}"; return "${rc}"
}

# wait_agent <name> <timeout-ms> [--stall] — block until the agent settles (settle) and print its
# state; at the timeout, print the last one and fail. On a wait --past (PAST_SHA set), settle's
# `pushed <sha>` (past_pushed) ends it at once with 0, before any stall, nudge or resume. A builder whose session is idle before its
# story has a PR (nudge_reason) has not settled: tell it why, log `nudge <name>`, and wait again, up
# to IDLE_NUDGES times. An idle agent whose transcript ends on an expired login (login_expired) is
# never nudged: wait prints `auth`, with a line on stderr naming it. With goal on, no builder is
# nudged: a nudge would bury the reply and goal entry the conductor reads the cause from, so wait
# returns idle. A nudge herdr could not
# deliver is neither logged nor counted: wait stops nudging and returns the idle state. With --stall, a builder that shows no sign of life
# for stall_minutes after the wait began also ends it: it prints "stalled: ...", ending in
# `; longest-running: ...` (longest_child, which says why when it names none), logs that line as an incident (record_incident,
# its slug= the builder's story from the board, stall_py story, and bg= test= sign= as agent_stalled read them)
# and returns WAIT_STALLED; with escalate_ladder set it steps the build up instead (ladder_step stalled, passing
# the same three reads in SWARM_STALL_READS for its escalate line) and prints
# step-up's `stepped up: ...` and returns 0, or its `step-up failed: ...` and returns 1, each followed
# by the `longest-running: ...` line, which says the step-up closed the pane the PID was read in. Any wait returns WAIT_STUCK with "stuck: no output ..." on a busy agent's pane quiet
# for stall_minutes (settle), without a nudge. SWARM_WAIT_STARTED (epoch) overrides when
# the wait began, for tests.
# With --stall, only one wait --stall on an agent runs from one pane (wait_claim): a second prints
# `already waiting: ...`, naming the first one's pid, and returns WAIT_HELD at once. It reads the
# builder's story once as it begins (WAIT_STORY), and a wait that settle or herdr_wait ended on
# wait_ends' `ended: ...` line (its agent closed or retired, or its story left the board) prints that
# line and returns WAIT_ENDED; so does one that settled idle, waiting or gone, read once more then.
# An agent whose turn stopped on an API error (settle's "api error", or idle and pane_check's) is sent
# API_RESUME_MSG and waited on again, logged as a resume (not a nudge: the API failed, the builder did not stop short), up to API_RESUMES stops in a row (a turn that
# ends otherwise resets the count); the next one, or a resume not taken up, returns "stuck: api error"
# (wait keeps the pane's checksum from each resume, resumed_sum: until the pane moves past it, the old
# error is no new stop, and an idle session still on it a slice later never took the resume up)
# and WAIT_STUCK. With goal on a builder (is_builder) is never resumed: the conductor reads the stop
# from the transcript, which must still end on the error (goal_rule's cleared-on-error), so it returns
# stuck at once. A conductor or review agent is resumed as with goal off. An expired login
# (login_expired) on a busy session's API-error stop is auth, as on an idle one, and never resumed.
# A model error (pane_stop's model-error: a 400 or 404 naming the model) is never resumed, as the same
# session would send the same model again: wait returns "stuck: model error (<line>)" (model_stuck) and
# WAIT_STUCK at once, busy (settle's "model error <line>") or idle, goal on or off; the lead restarts the
# agent in a fresh session. An expired login behind it is auth first, as behind an API error.
# An agent whose pane is on Claude Code's usage limit (settle's "usage-limit", or idle or waiting and
# usage_state; an idle session under the waiting line is idle) is neither a stop nor a stall: on its
# dialog wait sends the option "Wait here, then continue automatically" (the user's standing choice)
# once (a send herdr failed is tried again a pass later), not again while that dialog stands, taking
# settle's read when settle ended on it, logs one usage-limit event for that limit
# (usage_event), counts no nudge or resume, and waits on, a slice at a time, never past its timeout,
# where it prints usage-limit and fails. A pane that already waits after that choice is the same,
# with nothing sent; pane_quiet never sees it, so it is never stuck however long it sits.
# A wait that ran out logs a wait-timeout incident (record_incident), unless SWARM_WAIT_SLICE is set (the caller waits again)
# or the agent is still working, which is no fault: settle's last read is busy, or it is empty (herdr_wait
# times out printing nothing) and read_state says busy or herdr:working (tell's working values). The
# line names that read, and carries activity= (wait_activity, read then and never per poll) when the
# agent made no progress since the wait began. One that failed sooner is herdr's wait failing, and logs none. auth logs a
# login incident (login_incident).
wait_agent() {
  local name="$1" timeout="$2" stall="${3:-}" status nudges=0 resumes=0 target since="" rc wake="" reason t0 lim limited="" deadline out
  local answered="" resumed_sum="" pane_kind pane_at pane_line hung seen story began act reads=()
  deadline=$(($(now_ms) + timeout)); began="${SWARM_WAIT_STARTED:-$(date +%s)}"
  [[ -z "${stall}" ]] || since="${began}"
  target="$(own_target "${name}")" || return 1
  if [[ -n "${stall}" ]]; then
    wait_claim "${name}" || return
    WAIT_STORY="$(stall_py story "${name}")" || WAIT_STORY=""
  fi
  while :; do
    t0="$(now_ms)"; rc=0; status="$(settle "${target}" "${name}" "${timeout}" "${since}" "${wake}")" || rc=$?
    # wait --past: the builder pushed past PAST_SHA (settle's past_pushed), so there is nothing more to wait on.
    if [[ "${status}" == "pushed "* ]]; then echo "${status}"; return 0; fi
    # wait --stall: its agent was closed or retired, or its story left the board (wait_ends), read
    # again on a settled session too: retire_agent renames only a finished agent, so its session is
    # idle or gone by then, and its name may already be another agent's.
    if [[ -n "${stall}" && ${rc} -eq 0 && "${status}" =~ ^(idle|waiting|gone) ]] && out="$(wait_ends "${name}" "${target}")" \
      && [[ "${out}" == "ended: "* ]]; then status="${out}"; fi
    if [[ "${status}" == "ended: "* ]]; then echo "${status}"; return "${WAIT_ENDED}"; fi
    if [[ "${status}" == stalled:* ]]; then
      # stalled_state's second line: agent_stalled's reads, passed on as read.
      [[ "${status}" != *$'\n'* ]] || { read -r -a reads <<< "${status#*$'\n'}"; status="${status%%$'\n'*}"; }
      hung="$(longest_child "${name}" "${target}")"
      [[ -z "${hung}" ]] || status="${status}; ${hung}"
      # The builder's story from the board (stall_py story), which knows a name cut at 32 characters.
      story="$(stall_py story "${name}")" || story=""
      record_incident "${name}" "${status}" "${story}" "${reads[@]+"${reads[@]}"}"
      rc=0; out="$(SWARM_STALL_READS="${reads[*]+"${reads[*]}"}" ladder_step "${story}" stalled)" || rc=$?
      # Stepped up, the next rung builds in the same worktree: the hung command is still the conductor's to stop.
      # Another step-up or a restart still running (STEP_UP_BUSY) closed no pane yet: the line is printed as it was read.
      [[ ${rc} == "${STEP_UP_BUSY}" ]] && out="stepping up: ${story}: another step-up or a restart of it is running; wait on its builder again"
      if [[ ${rc} == 0 || ${rc} == "${STEP_UP_PARTWAY}" || ${rc} == "${STEP_UP_BUSY}" ]]; then
        echo "${out}"
        if [[ ${rc} != "${STEP_UP_BUSY}" && "${hung}" == "longest-running: pid "* ]]; then echo "${hung}; read before the step-up closed its pane, so the PID may be gone: check it with ps first"
        else echo "${hung}"; fi
        [[ ${rc} != "${STEP_UP_PARTWAY}" ]] || return 1
        return 0
      fi
      echo "${status}"; return "${WAIT_STALLED}"
    fi
    if [[ "${status}" == stuck:* ]]; then echo "${status}"; return "${WAIT_STUCK}"; fi
    if [[ ${rc} -ne 0 ]]; then
      if [[ -z "${SWARM_WAIT_SLICE:-}" && $(($(now_ms) - t0)) -ge ${timeout} ]]; then
        seen="${status:-$(read_state "${name}")}"
        if [[ "${seen}" != busy && "${seen}" != herdr:working ]]; then
          act="$(wait_activity "${name}" "${target}" "${began}")"
          record_incident "${name}" "wait-timeout: ${seen}" "" ${act:+"${act}"}
        fi
      fi
      echo "${status}"; return "${rc}"
    fi
    lim=""   # settle's own read when it ended on the usage limit; else, idle or waiting, a read here
    if [[ "${status}" == usage-limit* ]]; then lim="${status#usage-limit }"
    elif [[ "${status}" =~ ^(idle|waiting) ]] && lim="$(usage_state "${target}")" && [[ "${lim}" == dialog* || "${status}" != idle ]]; then :
    else lim=""; fi
    if [[ -n "${lim}" ]]; then
      if [[ "${lim}" != dialog* ]]; then answered=""
      elif [[ -z "${answered}" ]]; then   # answered only once herdr took the key; a failed send is tried again
        if herdr pane send-keys "${target}" "${lim#dialog }" >/dev/null 2>&1; then answered=1
        else echo "swarm: ${name}: could not answer its usage-limit dialog; trying again" >&2; fi
      fi
      [[ -n "${limited}" ]] || { usage_event "${name}"; echo "swarm: ${name}: on the usage limit; it continues by itself once the limit resets" >&2; }
      limited=1; t0=$((deadline - $(now_ms)))
      if [[ ${t0} -le 0 ]]; then echo usage-limit; return 1; fi
      sleep_ms $((t0 < STALL_POLL_MS ? t0 : STALL_POLL_MS)); continue
    fi
    limited=""; answered=""
    if [[ "${status}" == idle || "${status}" == "api error" || "${status}" == "model error"* ]] && login_expired "${name}"; then
      echo "swarm: ${name}: its login expired (Login expired · Please run /login); only your /login clears it" >&2
      login_incident "${name}"
      echo auth; return 0
    fi
    pane_kind=""; [[ "${status}" != idle ]] || pane_check "${name}" "${target}"
    if [[ "${status}" == "model error"* ]]; then pane_kind="model-error"; pane_line="${status#model error}"; pane_line="${pane_line# }"; fi
    if [[ "${pane_kind}" == model-error ]]; then model_stuck "${pane_line}"; return "${WAIT_STUCK}"; fi
    if [[ "${status}" == "api error" || "${pane_kind}" == api-error ]]; then
      # Idle on the very pane it was resumed from (settle held a slice): the resume was not taken up.
      [[ -z "${resumed_sum}" || "$(pane_sum "${target}")" != "${resumed_sum}" ]] || { echo "stuck: api error"; return "${WAIT_STUCK}"; }
      resumed_sum="$(pane_sum "${target}")"
      # shellcheck disable=SC2154 # assigned in another file
      if { [[ "${CFG_goal}" != off ]] && is_builder "${name}"; } || [[ ${resumes} -ge ${API_RESUMES} ]] || ! resume_agent "${name}" "${target}"; then
        echo "stuck: api error"; return "${WAIT_STUCK}"
      fi
      resumes=$((resumes + 1)); wake=1
      record_event resume "${name}"
      echo "swarm: ${name}: its turn stopped on an API error; told it to carry on (${resumes}/${API_RESUMES})" >&2
      continue
    fi
    resumes=0; resumed_sum=""
    # Only a Claude session is nudged: herdr's idle (a codex agent's) gives settle no session to hold on.
    [[ "${status}" == idle && ${nudges} -lt ${IDLE_NUDGES} && "$(session_state "${name}")" == idle ]] || break
    # With goal on, the conductor reads why the builder stopped from its reply and session log.
    # shellcheck disable=SC2154 # assigned in another file
    [[ "${CFG_goal}" == off ]] || break
    reason="$(nudge_reason "${name}")" || break
    if ! herdr agent prompt "${target}" "From swarm: ${reason}. Carry on from where you stopped and finish the story, or say what blocks you." \
      >/dev/null 2>&1; then
      echo "swarm: ${name}: ${reason}, but the nudge could not be delivered; returning ${status}" >&2; break
    fi
    nudges=$((nudges + 1)); wake=1   # settle holds a slice, or until busy, before it takes idle again
    record_event nudge "${name}"
    echo "swarm: ${name}: ${reason}; told it to carry on (${nudges}/${IDLE_NUDGES})" >&2
  done
  echo "${status}"
}

# login_incident <name> — log a login incident for <name> (record_incident), once per expired login: not when its last
# incident in events.tsv (an api-error, model-error, auto-denied, stalled, sign-blocked or sign-clear one aside) is
# one already and no ok tell that sends a prompt (findings, nudge, resume, or a bare tell from before
# kinds) nor a start of <name> (story, agent, conduct, review-agent) came after it. Targets are matched through agent_name (an), as a tell logs the raw slug; a conduct
# --backlog through conductor_name (b).
login_incident() {
  awk -F'\t' -v n="$1" -v b="$(conductor_name backlog)" "${EVENT_OUTCOME_AWK}"'
    function an(x) { x = tolower(x); gsub(/[^a-z0-9_-]/, "-", x); if (x !~ /^[a-z]/) x = "s" x; return substr(x, 1, 32) }
    { o = outcome($5) }
    $2 == "incident" && $3 == n && o !~ /^(api-error|model-error|auto-denied|stalled|sign-blocked|sign-clear):/ { login = o ~ /^login:/ }
    o == "ok" && ($2 ~ /^tell(:(findings|nudge|resume))?$/ || $2 == "story" || $2 == "agent") && an($3) == n { login = 0 }
    o == "ok" && ($2 == "conduct" || $2 == "review-agent") && ($3 == "--backlog" && $2 == "conduct" ? b : an(($2 == "conduct" ? "conduct-" : "review-") $3)) == n { login = 0 }
    END { exit login ? 0 : 1 }' "${EVENTS_LOG}" 2>/dev/null \
    || record_incident "$1" "login: Login expired"
}

# wait_conductor <agent> <timeout-ms> [report] [idle] — a conductor is idle whenever it waits on its own
# builders, so idle is not settled: wait on until its report exists, it is waiting on a prompt or
# gone, or its login expired (wait_agent's auth). With idle (a conductor's wait --idle), an idle or
# done read also ends it, report or not, once its turn is over with no background task live
# (turn_stopped): such a conductor writes no report until someone prompts it. Its wait_agent runs with
# WAIT_STOPPED set, so a session Claude Code still reads busy or unknown ends it the same way, as done
# or idle. A review agent is waited
# on the same way, with its findings file as <report>: it goes idle while its waits (wait-pr,
# dropped-lines, wait --stall) run in the background, and writes the file only once done.
# <timeout-ms> is the whole wait, so a conductor that stopped without a report cannot hang it.
# <timeout-ms> 0 (`wait --until-report`) has no deadline: each wait_agent slice is
# SWARM_CONDUCTOR_SLICE_MS (an hour), and a slice that ran out with the session still busy (or
# unknown, or on the usage limit) waits again. Such a return before the slice ran out is herdr's wait failing, and ends it.
wait_conductor() {
  local name="$1" report="${3:-}" idle="${4:-}" forever="" status deadline=$((SECONDS + $2 / 1000)) poll rc ms t0
  [[ $2 -ne 0 ]] || forever=1
  while :; do
    ms=$(( (deadline - SECONDS) * 1000 > 1000 ? (deadline - SECONDS) * 1000 : 1000 ))
    [[ -z "${forever}" ]] || ms="${SWARM_CONDUCTOR_SLICE_MS:-3600000}"
    t0="$(now_ms)"; rc=0; status="$(SWARM_WAIT_SLICE="${forever}" WAIT_STOPPED="${idle}" wait_agent "${name}" "${ms}")" || rc=$?
    [[ -z "${forever}" || ${rc} -ne 1 || ! "${status}" =~ ^(busy|unknown|usage-limit)$ || $(($(now_ms) - t0)) -lt ${ms} ]] || continue
    [[ "${status}" =~ ^(idle|done)$ && ! -f "${report:-$(conductor_report "${name}")}" ]] || break
    [[ -z "${idle}" ]] || ! turn_stopped "${name}" >/dev/null || break
    [[ -n "${forever}" || ${SECONDS} -lt ${deadline} ]] || break
    poll="${SWARM_CONDUCTOR_POLL:-30}"; [[ -n "${forever}" ]] || (( poll <= deadline - SECONDS )) || poll=$((deadline - SECONDS))
    sleep "${poll}"
  done
  echo "${status}"
  return "${rc}"
}

# is_tell_kind <word> — true for a kind tell takes: findings, nudge, resume or note.
is_tell_kind() { case "$1" in findings|nudge|resume|note) return 0 ;; esac; return 1; }

# NOTE_WAKE_SECS: the least time between two wake prompts to one conductor (note_wake), so a burst of
# notes wakes it once.
NOTE_WAKE_SECS="${SWARM_NOTE_WAKE_SECS:-60}"
# NOTE_WOKE: set to 1 when note_wake_now sent the conductor its wake prompt, so tell's noted line says so.
NOTE_WOKE=""

# note_wake <name> <base> <pane> — after a note to the conductor <name> (its inbox <base>.md): wake it
# now (note_wake_now), and keep one later check pending (note_wake_later), so a note held back by the
# minute, or a wake that was dropped or answered without reading, is not left for a wait to find. A
# lock held past note_lock's wait means another note is at it: that one keeps the check.
note_wake() { local rc=0; note_wake_now "$@" || rc=$?; [[ ${rc} -eq 2 ]] || note_wake_later "$1" "$2"; }

# note_wake_now <name> <base> <pane> — prompt the conductor <name> to process <base>.md now, as its
# brief says, when the inbox is there, no wake went out in the last NOTE_WAKE_SECS (<base>.woke holds the
# last one's time, set under note_lock, so of two notes at once one wins) and its turn has ended
# (upgrade_state's idle: idle, or busy only with background jobs, whose waits can run long before one
# returns; or upgrade_state's busy where herdr reads it done or idle, its log's turn ended and only
# swarm.sh waits live, between_turns over the session upgrade_sid finds, as a conductor on its own watch reads). Sent once, not confirmed, so tell returns at
# once. None goes to one mid-turn (it reads the inbox when its wait returns), one that wrote its report (nobody reads its inbox), or one paused for
# upgrade's handover (<base>.upgrade, under an hour old). A lock it cannot take (exit 2), or a prompt that
# fails, is warned of, and the failed one's stamp is taken back: the note is in the inbox either way.
# A prompt that went sets NOTE_WOKE.
note_wake_now() {
  local t f rc=0 arg st
  [[ -f "$2.md" && ! -f "$(conductor_report "$1")" && -z "$(find "$2.upgrade" -mmin -60 2>/dev/null)" ]] || return 0
  note_wake_due "$2" || return 0
  st="$(upgrade_state "$1" "$3")"
  [[ "${st}" == idle ]] || { [[ "${st}" == busy ]] && between_turns "$1"; } || return 0
  note_lock "$2" || { echo "warning: ${1} was not prompted to read its inbox (${2}.lock is held); it reads it after its wait" >&2; return 2; }
  t="$(date +%s)"
  { note_wake_due "$2" && echo "${t}" > "$2.woke"; } 2>/dev/null || rc=1
  rmdir "$2.lock"
  [[ ${rc} -eq 0 ]] || return 0
  arg="$(conduct_epic "$1")"; [[ "${arg}" != backlog ]] || arg=--backlog
  if f="$(mktemp "${TMPDIR:-/tmp}/swarm-wake.XXXXXX")"; then
    printf 'From swarm: the lead left you a note in %s. Process your inbox now, as your brief says: if %s is there, read it, act on it and delete it first; then mv the inbox to %s, read that copy, act on it and delete it. Then run swarm.sh unblock --startable %s and start each story it prints as startable:, by the rule in your brief. Then end your turn, leaving any wait or watch you have running alone; start one only if none runs.\n' "$2.md" "$2.reading.md" "$2.reading.md" "${arg}" > "${f}"
    (deliver_prompt "$1" "${f}" "$3" once) 2>/dev/null || rc=$?
    rm -f "${f}"
  else rc=1; fi
  [[ ${rc} -ne 0 ]] || { NOTE_WOKE=1; return 0; }
  if note_lock "$2"; then [[ "$(cat "$2.woke" 2>/dev/null)" != "${t}" ]] || rm -f "$2.woke"; rmdir "$2.lock"; fi
  echo "warning: ${1} was not prompted to read its inbox; it reads it after its wait" >&2
}

# note_wake_due <base> — succeed when no wake went out in the last NOTE_WAKE_SECS (<base>.woke).
note_wake_due() {
  local last
  last="$(cat "$1.woke" 2>/dev/null)" || last=0
  [[ "${last}" =~ ^[0-9]+$ ]] || last=0
  (( $(date +%s) - last >= NOTE_WAKE_SECS ))
}

# note_wake_later <name> <base> — unless one is pending already (<base>.later, which holds its start
# time and a token; one older than twice NOTE_WAKE_SECS and a minute was killed), start one check in
# the background, its output dropped: once NOTE_WAKE_SECS have passed since the last wake (or from
# now, with none due), note_wake_now on the pane that holds <name> then, so a conductor started
# meanwhile is the one woken, never the one it replaced. That wakes only if the inbox is still there
# and no wake went out meanwhile. A wake sent meanwhile, inside the minute, moves the check once to
# the end of that minute, so it is retried too. It never starts another, and removes <base>.later only
# while that still holds its own token: a new conduct may have cleared it.
note_wake_later() {
  local rc=0 tok was later="$2.later"
  tok="$(date +%s).${RANDOM}"
  note_lock "$2" || return 0
  was="$(cut -d. -f1 "${later}" 2>/dev/null)" || was=""
  [[ ! "${was}" =~ ^[0-9]+$ ]] || (( $(date +%s) - was <= 2 * NOTE_WAKE_SECS + 60 )) || rm -f "${later}"
  (set -C; echo "${tok}" > "${later}") 2>/dev/null || rc=1
  rmdir "$2.lock"
  [[ ${rc} -eq 0 ]] || return 0
  ( trap '[[ "$(cat "${later}" 2>/dev/null)" != "${tok}" ]] || rm -f "${later}"' EXIT
    sleep "$(note_wake_left "$2")"
    note_wake_due "$2" || sleep "$(note_wake_left "$2")"
    pane="$(agent_field "$1" pane_id)"
    [[ -z "${pane}" ]] || note_wake_now "$1" "$2" "${pane}" ) </dev/null >/dev/null 2>&1 &
}

# note_wake_left <base> — the seconds until NOTE_WAKE_SECS have passed since the last wake
# (<base>.woke), or NOTE_WAKE_SECS with none inside the minute.
note_wake_left() {
  local left
  left=$(( $(cat "$1.woke" 2>/dev/null || echo 0) + NOTE_WAKE_SECS - $(date +%s) ))
  (( left > 0 && left <= NOTE_WAKE_SECS )) || left="${NOTE_WAKE_SECS}"
  echo "${left}"
}

# note_lock <base> — take <base>.lock (mkdir(2) through perl, as uutils mkdir lets two racers both through), clearing one a killed tell
# left over a minute ago; fails after 5 s.
note_lock() {
  local i
  for ((i = 0; i < 50; i++)); do
    perl -e 'mkdir shift or exit 1' "$1.lock" && return 0
    find "$1.lock" -maxdepth 0 -mmin +1 -exec rmdir {} \; 2>/dev/null || true
    sleep 0.1
  done
  return 1
}

# tell_gone <name> <why> [pane] — refuse a tell to <name>, which has no pane or whose session has ended:
# `could not reach <name>: <why>`, final, naming where the lead finds its exit. That is by its role in
# agents.tsv, or by its name when it has no line there: a review agent's is wait --lead's no-review:
# line, a conductor's is next, which starts a new one or names why not in a `no conductor started:`
# line, and a story's builder's (a story on the board holds its name) is wait --lead's no-agent: line.
# Any other agent (an epic or HLD writer, a planner, a skeptic) has no such line: it is started again
# by the command that started it. Each of those lines waits while herdr lists the name, so with
# [pane], still open, the refusal says to read and close it first. main logs the refusal with state=gone
# when [pane] is given (its session has ended), else state=none (no agent this project started holds
# the name).
tell_gone() {
  local role where
  role="$(awk -F'\t' -v n="$1" '$3 == n { r = $2 } END { print r }' "${AGENTS_LOG}" 2>/dev/null)" || role=""
  [[ -n "${role}" ]] || case "$1" in conduct-*) role=conduct ;; review-*) role=review ;; esac
  case "${role}" in
    conduct) where="swarm.sh next starts a new conductor, or its no conductor started: line says why not" ;;
    review) where="swarm.sh wait --lead's no-review: line names its exit" ;;
    *) if [[ -f "${BOARD}/stories/$1.md" ]]; then where="swarm.sh wait --lead's no-agent: line names its exit"
       else where="it is no story's builder, review agent or conductor, so no swarm.sh line names its exit: start it again with the command that started it, or tell the user"; fi ;;
  esac
  [[ -z "${3:-}" ]] || where="its pane $3 is still open: read it (herdr agent read $1) and close it; after that, ${where}"
  if [[ -n "${3:-}" ]]; then event_fields state=gone; else event_fields state=none; fi
  die "could not reach $1: $2; this refusal is final, so do not tell it again: ${where}"
}

# tell_agent <slug> <kind> <file> — send an agent a file's contents through deliver_prompt (it
# retries, and counts a permission prompt as taken up). <kind> says why (findings, nudge or resume;
# main logs it as tell:<kind>). A header line comes first, so findings that begin with '-' are never
# read as a flag. Only an idle agent is told (tell_state): one mid-turn (findings sent then would be
# counted as taken up at once) has the tell queued for its next idle instead (tell_queue), except a resume
# to one whose pane shows its turn ended on a network error while the network answers (outage_stopped),
# which goes at once; a tell
# sent at once replaces a queued one of its kind (tell_unqueue). The newer of two tells of a kind is
# the one that read the agent's state later (born, time.time_ns): under the queue's lock, a tell is
# the older when a tell of its kind that read the state after it has since gone, or is queued or on
# its way now, and it is dropped as replaced (tell_newer_sent, tell_replaced) whether it found the
# agent busy or idle. The lock covers that decision, not the send, so a tell is marked on its way
# until herdr has it (tell_inflight: .claimed.<token> for a queued one, .direct.<pid> for one sent at
# once), and a newer tell of its kind that reads the agent idle meanwhile is queued behind it, not
# sent at once. So a tell of a kind lands after every older one that went and before every newer
# one, and the older of two that overlap counts no round after the newer. It refuses one waiting on a prompt
# (the text would land in the dialog), gone, or of unknown state, rather than waiting on it. A
# delivery from the queue (tell_queue_send) names the pane it was queued for, sent to no other, and
# its sender and token (SWARM_TELL_QUEUED), and sends nothing once a newer tell replaced it
# (tell_claim). A dialog the user cleared can leave an agent listed as waiting or blocked, so for
# those it reads the pane once (pane_clear) and refuses only when the pane is not clear, saying what
# the read found. herdr refusing the tell itself as blocked is tell_deliver's to clear (tell_unblock).
# Each refusal on the state it read logs it as state= (event_fields): gone, unknown, herdr:unknown,
# waiting:<what> (waiting_for's), herdr:blocked, or herdr:<status> for any other status; none and gone
# come from tell_gone. A refusal before the state is read, or on the queue's lock, logs no state=.
# A findings tell that counts as a review round logs round= (review_round's, read before it counts) and
# verdict=findings (tell_round_fields): one that went (its ok line, or a failure that says herdr sent it
# the brief) and one whose findings went in a step-up's handover brief instead. One that was never sent,
# held at the top rung (top_rung_story writes its round end), or whose goal step failed after it went (the
# trap's ok line carries them) logs none on its own line.
# With goal on, findings get a fresh goal (findings_goal).
# With escalate_ladder set, a builder's STEP_UP_FINDINGS-th findings since its build started, or any
# after (findings_told), are not sent: the build is stepped up (ladder_step findings-<N>) with them in
# the handover brief, and the tell fails, saying so; a step-up that closed nothing sends them as usual.
# On or above the ladder's top rung (top_rung) the TOP_RUNG_FINDINGS-th since it got there or the lead
# last reset the story (top_rung_since), or any after, are not sent either: the story is held for the
# lead with them (top_rung_hold), and the tell fails, naming the round; where a step-up could not run
# (step_up_story), nothing is held and they are sent as usual.
# An agent with no pane, or whose session has ended, is refused once as could not reach, naming its
# exit (tell_gone); a note to a conductor whose session has ended is refused the same way. When herdr
# cannot list its agents, nothing shows the agent gone, so the tell is refused as one to send again.
# A note goes only to a live conductor of this project: it is appended to .swarm/inbox/<name>.md,
# which the conductor reads after each wait (conduct_brief), busy or not; one whose turn has ended
# is also prompted to read it now (note_wake), and the noted line then ends `, and prompted it to read
# its inbox now`.
# The text sent says who it is from (tell_from, read once, so its header and its /goal agree): the
# review agent from review-<slug>'s pane, else the conductor. Either counts the same: rounds, step-ups
# and holds do not ask who sent the findings.
tell_agent() {
  local kind="$2" f="$3" list name msg state since inbox rc pane line n from who found qpane qfrom qtok born inflight="" inflight_q=""
  # Unset once read, so no agent this tell starts (a step-up) inherits it.
  read -r qpane qfrom qtok <<< "${SWARM_TELL_QUEUED:-}"; unset SWARM_TELL_QUEUED
  is_tell_kind "${kind}" || die "tell: the kind must be findings, nudge or resume, not '${kind}' (or note, to a conductor) (swarm.sh tell <slug> <kind> <file>)"
  [[ -f "${f}" ]] || die "no such file '${f}'"
  name="$(agent_name "$1")"
  [[ "${kind}" != note || ( "${name}" == conduct-* && ! "${name}" =~ -done[0-9]*$ ) ]] \
    || die "${name}: a note goes only to a conductor (conduct-<epic>); tell a builder findings, nudge or resume"
  # A list herdr could not give, or gave with no agents in it (a restart, another socket), is no proof
  # the agent is gone; both reads below take this one list, so neither can fail on its own.
  list="$(herdr agent list 2>/dev/null)" || list=""
  [[ "$(json 'len(d["result"]["agents"])' <<< "${list}" 2>/dev/null)" =~ ^[1-9][0-9]*$ ]] \
    || die "tell: ${name} was not told: herdr could not list its agents; tell it again"
  pane="$(list_field "${name}" pane_id <<< "${list}")"
  if [[ -z "${pane}" ]]; then
    [[ -z "$(list_field "${name}" agent_status any <<< "${list}")" ]] || die "${name}: the agent holding this name is not one this project started; it is never told from here"
    tell_gone "${name}" "no agent this project started holds the name"
  fi
  if [[ "${kind}" == note ]]; then
    # Before the note lands; note_wake reads the state again after, so a turn begun since is seen.
    [[ "$(upgrade_state "${name}" "${pane}")" != gone ]] || tell_gone "${name}" "its Claude session has ended (gone)" "${pane}"
    inbox="$(conductor_inbox "${name}").md"; mkdir -p "${inbox%/*}"
    # Built first, then one append: the conductor's mv between the open and a slow write would
    # take the note into a copy it has already read.
    msg="$(printf 'From the lead (%s):\n\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"; cat "${f}")"
    printf '%s\n\n' "${msg}" >> "${inbox}"
    queued_sent "${f}"   # a queued: line sent is one watch and next send no more
    # A review agent's stop note that reached a conductor: the stopped: lines hide it while that one runs.
    case "${f}" in "${PROJECT_DIR}/.swarm/reviews/"*.stop.md) echo "${name}" > "${f%.md}.told" 2>/dev/null || true ;; esac
    note_wake "${name}" "${inbox%.md}" "${pane}"
    echo "noted ${name}${NOTE_WOKE:+, and prompted it to read its inbox now}"; return
  fi
  [[ -z "${qpane}" || "${pane}" == "${qpane}" ]] || die "${name}: its queued ${kind} tell was for pane ${qpane}, and ${name} is in ${pane} now; it is not sent to another pane"
  born="$(python3 -c 'import time; print(time.time_ns())')" || born=0
  state="$(tell_state "${name}" "${pane}" "${list}")"
  case "${state}" in
    idle|herdr:idle|herdr:done) ;;
    # A resume to an agent whose turn ended on a network error goes now once the network answers
    # (outage_stopped): its state can still read busy then, as two did after the 2026-12-08 outage.
    busy|herdr:working) if [[ "${kind}" != resume ]] || ! outage_stopped "${pane}"; then
        tell_queue "$1" "${name}" "${kind}" "${f}" "${pane} ${qfrom:-$(tell_from "$1")}" "${born}" "${qpane}"; return
      fi ;;
    waiting*|herdr:blocked) rc=0; found="$(pane_clear "${pane}")" || rc=$?
      if [[ ${rc} -ne 0 ]]; then
        if [[ "${state}" == herdr:blocked ]]; then event_fields "state=${state}"; else event_fields "state=waiting:$(waiting_for "${state}")"; fi
        die "${name} is waiting on $(waiting_for "${state}"), and ${found}; answer it (herdr agent read ${name}), then tell it"
      fi ;;
    gone) tell_gone "${name}" "its Claude session has ended (gone)" "${pane}" ;;
    unknown) event_fields state=unknown; die "${name}: Claude Code gives no state for its session (unknown); look at it (herdr agent read ${name}) before telling it" ;;
    herdr:unknown) event_fields state=herdr:unknown; die "${name}: herdr gives no state for it (unknown); look at it (herdr agent read ${name}) before telling it" ;;
    *) event_fields "state=${state}"; die "could not reach ${name} (status '${state#herdr:}'): is its pane still open?" ;;
  esac
  if [[ -z "${qpane}" ]]; then
    rc=0; tell_unqueue "${name}" "${kind}" "${born}" || rc=$?
    case "${rc}" in
      0) inflight="${TELL_QUEUE}/${name}.${kind}.direct.$$"   # tell_unqueue left it: on its way until this tell ends
         inflight_q="$(printf '%q' "${inflight}")"   # %q, not quotes: the project's path may hold a quote
         # shellcheck disable=SC2064 # expand now: the path is this tell's own
         trap "rm -f ${inflight_q}" EXIT ;;
      1) die "tell: ${name} was not told: its queue's lock (${TELL_QUEUE}/${name}.lock) could not be taken, so a ${kind} tell queued earlier could not be replaced; tell it again" ;;
      2) tell_replaced "${name}" "${kind}"; return ;;
      *) tell_queue "$1" "${name}" "${kind}" "${f}" "${pane} $(tell_from "$1")" "${born}"; return ;;   # one of its kind is on its way: this goes behind it
    esac
  else
    rc=0; tell_claim "${name}" "${kind}" "${qtok}" || rc=$?
    if [[ ${rc} -eq 3 ]]; then tell_outcome "queued: ${name} (a ${kind} tell is already on its way to it); sent at the next look"; return
    elif [[ ${rc} -ne 0 ]]; then
      if [[ -e "${TELL_QUEUE}/${name}.${kind}.sending.${qtok}" ]]; then tell_outcome "queued: ${name} (its queue's lock is held); sent at the next look"
      else tell_outcome "replaced: ${name}'s queued ${kind} tell, by a newer one; not sent"; fi
      return
    fi
  fi
  TELL_ROUND=""; [[ "${kind}" != findings ]] || TELL_ROUND="$(review_round "$1")"
  if [[ "${kind}" == findings ]] && top_rung "$1"; then
    n=$(( $(findings_told "$1" "$(top_rung_since "$1")") + 1 ))
    if (( n >= TOP_RUNG_FINDINGS )); then
      # Outside any condition, with set +e: top_rung_hold's subshell runs under set -e.
      set +e; top_rung_hold "$1" "${f}" "${n}"; rc=$?; set -e
      [[ ${rc} != 0 ]] || die "tell: ${name} was not told: these were findings round ${n} on or above the ladder's top rung, so $1 is held for the lead (held_for: top-rung, kind: lead) with them in its block; its builder and PR are kept"
    fi
  fi
  if [[ "${kind}" == findings ]] && (( $(findings_told "$1") >= STEP_UP_FINDINGS - 1 )); then
    rc=0; ladder_step "$1" "findings-${STEP_UP_FINDINGS}" "${f}" || rc=$?
    [[ ${rc} != 0 ]] || { tell_round_fields; die "tell: ${name} was not told: these were findings round ${STEP_UP_FINDINGS} of its build, so it was stepped up, with them in its handover brief; wait on it, and do not tell it again"; }
    [[ ${rc} != "${STEP_UP_PARTWAY}" ]] || die "tell: ${name} was not told: its step-up failed partway, after its builder was closed; wait --lead tells the lead, so leave it alone"
    [[ ${rc} != "${STEP_UP_BUSY}" ]] || die "tell: ${name} was not told: another step-up or a restart of it is running; wait on it, then tell it"
  fi
  from="${qfrom:-$(tell_from "$1")}"; who="the conductor"; [[ "${from}" != review ]] || who="the review agent"
  msg="$(mktemp "${TMPDIR:-/tmp}/swarm-tell.XXXXXX")"
  # shellcheck disable=SC2064 # expand now: msg is local, and deliver_prompt may exit through die
  trap "rm -f '${msg}' '${msg}.goal' ${inflight_q}" EXIT
  { echo "From ${who}:"; echo; cat "${f}"; } > "${msg}"
  # The file's own first line is what its session log is read for: every tell starts with the header.
  line="$(awk 'NF { print; exit }' "${f}")"
  if [[ "${CFG_goal}" == off || "${kind}" != findings ]]; then DELIVER_LINE="${line}" TELL_PANE="${qpane}" tell_deliver "${name}" "${msg}" "${kind}" "${pane}"; tell_round_fields; echo "told ${name}"; return; fi
  since="$(python3 -c 'import time; print(time.time())')"   # to the sub-second: an earlier tell's goal may share the second
  DELIVER_LINE="${line}" TELL_PANE="${qpane}" tell_deliver "${name}" "${msg}" "${kind}" "${pane}"
  # The findings reached the builder: if the goal step fails, log that delivery as an ok tell
  # (outcomes and the stall rule count only ok ones), beside main's line for the failure.
  # shellcheck disable=SC2064 # expand now, as above
  trap "rc=\$?; rm -f '${msg}' '${msg}.goal' ${inflight_q}; [[ \${rc} -eq 0 ]] || record_event tell:findings '$1' ok round=${TELL_ROUND} verdict=findings" EXIT
  TELL_PANE="${qpane}" findings_goal "$1" "${since}" "${msg}.goal" "${from}"   # its /goal to the same pane
  tell_round_fields
  echo "told ${name}"
}

# TELL_ROUND: the review round a findings tell ends (review_round's, read before the tell counts), set
# by tell_agent, empty for any other kind. tell_round_fields keeps round= and verdict=findings for main's
# line (event_fields) when it is set: only on the exits where the tell counts as a round.
TELL_ROUND=""
tell_round_fields() {
  [[ -z "${TELL_ROUND}" ]] || event_fields "round=${TELL_ROUND}" verdict=findings
}

# TELL_QUEUE: tells queued for busy agents (tell_queue). <name>.<kind> holds one: a line `<slug> <pane>
# <from> <born>` (what it was told as, the pane it was for, tell_from's word, and when it read the
# agent's state, time.time_ns), then the file told; it is <name>.<kind>.sending.<token> while a check
# sends it, the token that delivery's own, and <name>.<kind>.tries counts the deliveries that failed
# before they claimed it. <name>.<kind>.sent holds the born of the last tell of <kind> that went, sent
# at once (tell_unqueue) or claimed by its delivery (tell_claim); <name>.<kind>.direct.<pid> marks one
# sent at once on its way, until the tell ends (tell_inflight), as .claimed.<token> marks a queued one;
# and <name>.listfail the looks in a row that got no agent list from herdr, each
# check's own (tell_queue_later starts it afresh). Beside them
# <name>.lock (note_lock) and <name>.later (its check: tell_check_live); and for a tell no check
# delivered, <name>.<kind>.undelivered (the line wait --lead prints) and <name>.<kind>.undelivered.md
# (its text).
TELL_QUEUE="${PROJECT_DIR}/.swarm/tells"
# TELL_QUEUE_TRIES: how many deliveries of one queued tell may fail before they claim it (a missing
# plugin version, herdr down) before it goes to the lead. TELL_CHECK_DEAD_SECS: how long a check may go
# without stamping <name>.later (a look does, each NOTE_WAKE_SECS, and so does a delivery while it
# runs: tell_queue_stamp) before it counts as stopped.
TELL_QUEUE_TRIES=3
TELL_CHECK_DEAD_SECS=600
# TELL_LIST_TRIES: how many looks in a row may find no agent list from herdr (its count in
# <name>.listfail, each check's own) before the check hands every tell it holds to the lead.
TELL_LIST_TRIES=5

# tell_state <name> <pane> <list> — read_state's word for <name>, busy read as idle once its turn is over,
# though open background shells keep its session busy: it stopped on an API error (api_stopped), its
# session log ends on a reply that ended the turn (turn_over, as upgrade_state reads a conductor for a
# note's wake), as a builder at its prompt with a test running in the background does, or herdr reads
# it done or idle with only swarm.sh waits live (between_turns), as a builder on its own wait-pr does.
# Those last two are turn_idle's, which a builder's wait --idle asks too.
# herdr's status comes from <list>, the agent list the caller read, so a busy agent herdr reads working
# costs no herdr call more.
tell_state() {
  local s
  s="$(read_state "$1")"
  [[ "${s}" != busy ]] || ! { api_stopped "$1" "$2" || turn_idle "$1" "$(list_field "$1" agent_status <<< "$3")"; } || s=idle
  echo "${s}"
}

# turn_idle <name> [<herdr status>] — succeed when <name>'s turn is over, though background shells may
# keep its session busy: its session log ends on a reply that ended the turn (turn_over over
# recorded_session), or herdr reads it done or idle with only swarm.sh waits live (between_turns, given
# <herdr status> or reading agent_status). tell_state and a builder's wait --idle (settle, WAIT_IDLE)
# both ask it, so a nudge's wait and its tell agree.
turn_idle() { turn_over "$(recorded_session "$1")" || between_turns "$1" "${2:-}"; }

# tell_queue <slug> <name> <kind> <file> <pane from> <born> [queued] — queue <file> for <name>, busy
# in <pane>, as TELL_QUEUE/<name>.<kind>, replacing one of that kind not yet sent, queued or on its way
# (.sending.<token>, tell_take's): the newer goes. Under the queue's lock, so one check stays pending
# (tell_queue_later), and so that a tell older than one of its kind sent at once, queued or on its way
# since it read the state (tell_newer_sent) goes nowhere (tell_replaced): the agent went idle and
# busy again meanwhile, or two tells read it busy at once. A tell that read <name> idle while one of
# its kind was on its way (tell_inflight) is queued here too, behind it. [queued], a delivery that
# found <name> busy again, writes nothing: its check puts the tell back (tell_queue_send). Either way
# it ends with the queued: line (tell_outcome), so findings count as a round only once they are sent.
tell_queue() {
  local q="${TELL_QUEUE}/$2" tmp=""
  if [[ -z "${7:-}" ]]; then
    if ! { mkdir -p "${TELL_QUEUE}" && tmp="$(mktemp "${q}.$3.XXXXXX")" && { echo "$1 $5 $6"; cat "$4"; } > "${tmp}"; }; then
      rm -f "${tmp}"; die "tell: $2 is busy, and its tell could not be queued in ${TELL_QUEUE}"
    fi
    note_lock "${q}" || { rm -f "${tmp}"; die "tell: $2 is busy, and its queue's lock (${q}.lock) is held; tell it again"; }
    if tell_newer_sent "$2" "$3" "$6"; then rm -f "${tmp}"; rmdir "${q}.lock"; tell_replaced "$2" "$3"; return; fi
    rm -f "${q}.$3.sending."* "${q}.$3.tries"
    mv -f "${tmp}" "${q}.$3" || { rm -f "${tmp}"; rmdir "${q}.lock"; die "tell: $2 is busy, and its tell could not be queued as ${q}.$3"; }
    tell_queue_later "$2"
    rmdir "${q}.lock"
  fi
  tell_outcome "queued: $2 (busy); delivered when its turn ends, so do not tell it again"
}

# tell_outcome <line> — print <line>, the end of a tell that sent nothing, and leave it in DIE_FILE for
# main to log in place of ok, so findings it held count as no round.
tell_outcome() { { printf '%s\n' "$1" > "${DIE_FILE:-/dev/null}"; } 2>/dev/null || true; echo "$1"; }

# tell_replaced <name> <kind> — the end of a tell of <kind> that read <name>'s state before a tell of
# its kind sent at once, queued or on its way since did (tell_newer_sent): the older, it goes nowhere.
tell_replaced() { tell_outcome "replaced: $1's $2 tell, by a newer one sent or queued meanwhile; not sent"; }

# tell_unqueue <name> <kind> <born> — for a tell of <kind> about to be sent at once, under the queue's
# lock: drop <name>'s tell of <kind> queued or on its way (.sending.<token>, not yet claimed by its
# delivery), since a tell sent at once is the newer, and the queued one sent after it would count a
# findings round twice; and record <born>, when this tell read the state, as <name>.<kind>.sent, so
# a tell that read it before, and takes the lock after, knows it is the older; and mark this tell on
# its way (<name>.<kind>.direct.<pid>, the caller's to remove when it ends), so a newer tell of the kind
# that reads <name> idle before herdr has this one queues behind it. Fails with 1 when it cannot take
# the lock, so nothing is sent; with 2 when this tell is itself the older (tell_newer_sent), when
# nothing is dropped and it is not sent; and with 3 when a tell of <kind> is on its way (tell_inflight),
# when nothing is dropped and the caller queues it.
tell_unqueue() {
  local rc=0
  mkdir -p "${TELL_QUEUE}" 2>/dev/null || true
  note_lock "${TELL_QUEUE}/$1" || return 1
  if tell_newer_sent "$1" "$2" "$3"; then rc=2
  elif tell_inflight "$1" "$2"; then rc=3
  else
    rm -f "${TELL_QUEUE}/$1.$2" "${TELL_QUEUE}/$1.$2.sending."* "${TELL_QUEUE}/$1.$2.tries"
    echo "$3" > "${TELL_QUEUE}/$1.$2.sent" 2>/dev/null || true
    : > "${TELL_QUEUE}/$1.$2.direct.$$" 2>/dev/null || true
  fi
  rmdir "${TELL_QUEUE}/$1.lock"
  return "${rc}"
}

# tell_inflight <name> <kind> — with the queue's lock held: succeed while a tell of <kind> is on its way
# to <name>, from the lock that let it go until herdr has it: a queued one its delivery claimed
# (<name>.<kind>.claimed.<token>, the token's first part its check's pid, which waits on the delivery)
# or one sent at once (<name>.<kind>.direct.<pid>, the tell's own), its process alive. A mark whose
# process has died counts for nothing: a .direct is removed (its tell was killed sending), a .claimed
# is left for the lead (tell_queue_strays).
tell_inflight() {
  local f pid rc=1
  for f in "${TELL_QUEUE}/$1.$2.claimed."* "${TELL_QUEUE}/$1.$2.direct."*; do
    [[ -e "${f}" ]] || continue
    if [[ "${f}" == *.claimed.* ]]; then pid="${f##*.claimed.}"; pid="${pid%%.*}"; else pid="${f##*.}"; fi
    if [[ "${pid}" =~ ^[0-9]+$ ]] && kill -0 "${pid}" 2>/dev/null; then rc=0
    elif [[ "${f}" == *.direct.* ]]; then rm -f "${f}"; fi
  done
  return "${rc}"
}

# tell_newer_sent <name> <kind> <born> — with the queue's lock held: succeed when a tell of <kind> that
# read <name>'s state after <born> (time.time_ns) did has gone since, sent at once or claimed by its
# delivery (<name>.<kind>.sent), or is queued or on its way (the fourth word of its line). A line with
# no such word (an older version's) counts as no newer tell.
tell_newer_sent() {
  local f t
  [[ "$3" =~ ^[0-9]+$ ]] || return 1
  for f in "${TELL_QUEUE}/$1.$2.sent" "${TELL_QUEUE}/$1.$2" "${TELL_QUEUE}/$1.$2.sending."*; do
    [[ -e "${f}" ]] || continue
    if [[ "${f}" == *.sent ]]; then read -r t 2>/dev/null < "${f}" || t=""; else read -r _ _ _ t 2>/dev/null < "${f}" || t=""; fi
    [[ ! "${t}" =~ ^[0-9]+$ ]] || (( t <= $3 )) || return 0
  done
  return 1
}

# tell_claim <name> <kind> <token> — for a delivery from the queue, once <name> reads idle: rename its
# own <name>.<kind>.sending.<token> to .claimed.<token> under the queue's lock, so no tell after this
# replaces it and its check knows it was claimed, and record its born as the last of its kind that
# went (<name>.<kind>.sent, as tell_unqueue does for a tell sent at once), so a direct tell that read
# the state before it and stalled is dropped as the older, not sent after it. Fails with 1 when a
# newer tell replaced it first (tell_queue, tell_unqueue, or a later check that put it back), or the
# lock is held (its check puts it back); and with 3 while a tell of <kind> is on its way already
# (tell_inflight: one sent at once, or another check's), when it is left on its way for the next look.
# The token keeps a delivery from claiming another's: two checks overlap when one stalled past its .later.
tell_claim() {
  local rc=1 t=""
  [[ -n "$3" ]] || return 1
  note_lock "${TELL_QUEUE}/$1" || return 1
  if [[ -e "${TELL_QUEUE}/$1.$2.sending.$3" ]] && tell_inflight "$1" "$2"; then rc=3
  elif [[ -e "${TELL_QUEUE}/$1.$2.sending.$3" ]] && mv -f "${TELL_QUEUE}/$1.$2.sending.$3" "${TELL_QUEUE}/$1.$2.claimed.$3"; then
    rc=0
    read -r _ _ _ t 2>/dev/null < "${TELL_QUEUE}/$1.$2.claimed.$3" || t=""
    [[ ! "${t}" =~ ^[0-9]+$ ]] || tell_newer_sent "$1" "$2" "${t}" || echo "${t}" > "${TELL_QUEUE}/$1.$2.sent" 2>/dev/null || true
  fi
  rmdir "${TELL_QUEUE}/$1.lock"
  return "${rc}"
}

# tell_queued <name> — the paths of <name>'s queued tells, oldest first.
tell_queued() { ls -1tr "${TELL_QUEUE}/$1".{findings,nudge,resume} 2>/dev/null || true; }

# tell_queue_later <name> — with <name>'s queue lock held: unless a live check holds <name>.later
# (tell_check_live), start one, its output dropped, and record its last look's time, token and pid
# there. It starts with no looks that got no agent list on its count (<name>.listfail): one a check
# that ended left behind would hand its tells to the lead short of TELL_LIST_TRIES. The check is its
# own process (swarm.sh _tell-queue-check, tell_queue_check), so no reader of the process list takes
# it for a tell under way (resend_busy, no_agent_lines).
tell_queue_later() {
  local later="${TELL_QUEUE}/$1.later" tok pid
  ! tell_check_live "$1" || return 0
  rm -f "${TELL_QUEUE}/$1.listfail"
  tok="$$.${RANDOM}"
  echo "$(date +%s) ${tok} -" > "${later}" || return 0
  SWARM_PROJECT="${PROJECT_DIR}" "${BASH}" "${SWARM_HOME}/bin/swarm.sh" _tell-queue-check "$1" "${tok}" </dev/null >/dev/null 2>&1 &
  pid=$!
  echo "$(date +%s) ${tok} ${pid}" > "${later}" || true
}

# tell_check_live <name> — succeed while a check holds <name>.later: its pid runs and it has looked in
# the last TELL_CHECK_DEAD_SECS.
tell_check_live() {
  local was tok pid
  read -r was tok pid 2>/dev/null < "${TELL_QUEUE}/$1.later" || return 1
  [[ "${was}" =~ ^[0-9]+$ && "${pid}" =~ ^[0-9]+$ ]] && kill -0 "${pid}" 2>/dev/null && (( $(date +%s) - was <= TELL_CHECK_DEAD_SECS ))
}

# tell_queue_check <name> <token> — swarm.sh _tell-queue-check: every NOTE_WAKE_SECS, the note wake's
# minute, look at <name>'s queue (tell_queue_pass) until it is empty, <token> is no longer the one in
# <name>.later, or this plugin version's files are gone (tell_queue_look); on the way out, remove
# <name>.later while it still holds <token>.
TQ_NAME=""; TQ_TOK=""
tell_queue_check() {
  [[ -n "${1:-}" && -n "${2:-}" ]] || die "usage: swarm.sh _tell-queue-check <name> <token>"
  TQ_NAME="$1"; TQ_TOK="$2"
  trap '[[ "$(cut -d" " -f2 "${TELL_QUEUE:?}/${TQ_NAME:?}.later" 2>/dev/null)" != "${TQ_TOK}" ]] || rm -f "${TELL_QUEUE:?}/${TQ_NAME:?}.later"' EXIT
  while sleep "${NOTE_WAKE_SECS}" && tell_queue_look "$1" "$2"; do tell_queue_pass "$1" || true; done
}

# tell_queue_look <name> <token> — under <name>'s queue lock, succeed while <name>.later holds <token>
# and a tell is queued or left on its way (.sending.<token>), stamping the time and this check's pid
# there; else fail, ending the check, and remove <name>.later when it holds <token>. A lock held past
# note_lock's wait skips the stamp, not the look. With this plugin version's files gone (an update) it
# fails too, and its queue goes to the lead (tell_queue_strays).
tell_queue_look() {
  local later="${TELL_QUEUE}/$1.later" rc=0
  [[ -f "${SWARM_HOME}/bin/swarm.sh" ]] || return 1
  if ! note_lock "${TELL_QUEUE}/$1"; then [[ -d "${TELL_QUEUE}" ]]; return; fi
  if [[ "$(cut -d' ' -f2 "${later}" 2>/dev/null)" != "$2" ]]; then rc=1
  elif [[ -z "$(tell_queued "$1")" ]] && ! compgen -G "${TELL_QUEUE}/$1.*.sending.*" >/dev/null; then rm -f "${later}"; rc=1
  else echo "$(date +%s) $2 $$" > "${later}" || true; fi
  rmdir "${TELL_QUEUE}/$1.lock"
  return "${rc}"
}

# tell_queue_stamp <name> — for a check (TQ_TOK) while its delivery runs: under the queue's lock, stamp
# the time and this check's pid in <name>.later while it still holds the check's token, so the check
# reads as live (tell_check_live) through a delivery longer than TELL_CHECK_DEAD_SECS. A lock held past
# note_lock's wait skips the stamp; the next one comes a NOTE_WAKE_SECS later.
tell_queue_stamp() {
  [[ -n "${TQ_TOK}" ]] || return 0
  note_lock "${TELL_QUEUE}/$1" || return 0
  [[ "$(cut -d' ' -f2 "${TELL_QUEUE}/$1.later" 2>/dev/null)" != "${TQ_TOK}" ]] || echo "$(date +%s) ${TQ_TOK} $$" > "${TELL_QUEUE}/$1.later" || true
  rmdir "${TELL_QUEUE}/$1.lock"
}

# tell_queue_strays — for wait --lead: hand the lead each queued tell whose agent's check has stopped
# (tell_check_live fails: its process died with a pane, a herdr or machine restart, or a plugin
# update), so none sits unseen (tell_queue_stray).
tell_queue_strays() {
  local f n seen=" "
  [[ -d "${TELL_QUEUE}" ]] || return 0
  for f in "${TELL_QUEUE}"/*.findings "${TELL_QUEUE}"/*.nudge "${TELL_QUEUE}"/*.resume "${TELL_QUEUE}"/*.sending.* "${TELL_QUEUE}"/*.claimed.*; do
    [[ -e "${f}" ]] || continue
    n="${f##*/}"; n="${n%%.*}"
    [[ "${seen}" != *" ${n} "* ]] || continue
    seen+="${n} "
    tell_check_live "${n}" || tell_queue_stray "${n}"
  done
}

# tell_queue_stray <name> — tell_queue_handoff for an agent whose check has stopped, while it still has
# no live check.
tell_queue_stray() {
  tell_queue_handoff "$1" "its queue's check has stopped (its process ended: a closed pane, a restart or a plugin update), so it was never sent" live
}

# tell_queue_handoff <name> <why> [live] — under <name>'s queue lock (with live, only while no check is
# live: tell_check_live): take each of its queued tells, one left on its way first, out of the queue
# and hand it to the lead (tell_undelivered) with <why>, never sent. A tell a delivery claimed
# (.claimed.<token>) whose check stopped before it saw the delivery end goes too, as one that may or may
# not have arrived, and goes first: the lead has one line per kind, so a newer tell queued behind it
# is the one the lead sees.
tell_queue_handoff() {
  local f top body i kinds=() tops=() bodies=() whys=()
  note_lock "${TELL_QUEUE}/$1" || return 0
  if [[ -n "${3:-}" ]] && tell_check_live "$1"; then rmdir "${TELL_QUEUE}/$1.lock"; return 0; fi
  for f in "${TELL_QUEUE}/$1".*.sending.*; do [[ ! -e "${f}" ]] || { mv -n "${f}" "${f%.sending.*}" 2>/dev/null || true; rm -f "${f}"; }; done
  for f in "${TELL_QUEUE}/$1".*.claimed.*; do
    [[ -e "${f}" ]] || continue
    body="$(mktemp "${TMPDIR:-/tmp}/swarm-tell-queued.XXXXXX")" || continue
    if top="$(head -1 "${f}" 2>/dev/null)" && [[ -n "${top}" ]] && tail -n +2 "${f}" > "${body}" && rm -f "${f}"; then
      f="${f%.claimed.*}"; kinds+=("${f##*.}"); tops+=("${top}"); bodies+=("${body}"); whys+=("its check stopped while a delivery of it ran, so $1 may or may not have the brief")
    else rm -f "${body}"; fi
  done
  while IFS= read -r f; do
    body="$(mktemp "${TMPDIR:-/tmp}/swarm-tell-queued.XXXXXX")" || continue
    if top="$(head -1 "${f}" 2>/dev/null)" && [[ -n "${top}" ]] && tail -n +2 "${f}" > "${body}" && rm -f "${f}" "${f}.tries"; then
      kinds+=("${f##*.}"); tops+=("${top}"); bodies+=("${body}"); whys+=("")
    else rm -f "${body}"; fi
  done < <(tell_queued "$1")
  rmdir "${TELL_QUEUE}/$1.lock"
  for ((i = 0; i < ${#kinds[@]}; i++)); do
    read -r top _ _ <<< "${tops[i]}"
    tell_undelivered "$1" "${top}" "${kinds[i]}" "${bodies[i]}" "${whys[i]:-$2}" log
    rm -f "${bodies[i]}"
  done
}

# tell_queue_pass <name> — one look at <name>'s queued tells, from one read of herdr's list (none, when
# that read fails), after putting back a tell a dead or stalled check left on its way (.sending.<token>:
# a look never starts while its own check sends, so any there is another's). A look with no list drops
# nothing, the agent may still be there, but after TELL_LIST_TRIES such looks in a row (tell_count) the
# check hands every tell it holds to the lead (tell_queue_handoff). Each queued for a pane that
# no longer holds <name> (closed, or a new agent of the name in another), or every one once its Claude
# session has ended (gone), goes to the lead (tell_drop), never to another pane. Else, once <name> reads
# idle as tell reads it (tell_state; waiting or blocked over a clear pane, pane_clear), the oldest is
# sent (tell_queue_send); busy, waiting on a prompt or unknown, they wait for the next look.
tell_queue_pass() {
  local list pane state="" f at
  # A tell on its way at the start of a look was left by a check that died or stalled sending it: put it back.
  for f in "${TELL_QUEUE}/$1".*.sending.*; do [[ ! -e "${f}" ]] || tell_requeue "$1" "${f%.sending.*}" "${f}"; done
  if ! { list="$(herdr agent list 2>/dev/null)" && [[ "${list}" == *'"agents"'* ]]; }; then
    (( $(tell_count "${TELL_QUEUE}/$1.listfail") >= TELL_LIST_TRIES )) || return 0
    rm -f "${TELL_QUEUE}/$1.listfail"
    tell_queue_handoff "$1" "herdr gave its check no agent list for ${TELL_LIST_TRIES} looks in a row, so it was never sent"
    return 0
  fi
  rm -f "${TELL_QUEUE}/$1.listfail"
  pane="$(list_field "$1" pane_id <<< "${list}")"
  [[ -z "${pane}" ]] || state="$(tell_state "$1" "${pane}" "${list}")"
  while IFS= read -r f; do
    read -r _ at _ 2>/dev/null < "${f}" || continue
    if [[ -z "${pane}" || "${at}" != "${pane}" ]]; then tell_drop "$1" "${f}" "${at}" "$1 is no longer in pane ${at}"
    elif [[ "${state}" == gone ]]; then tell_drop "$1" "${f}" "${at}" "$1's Claude session in pane ${at} has ended (gone)"; fi
  done < <(tell_queued "$1")
  case "${state}" in
    idle|herdr:idle|herdr:done) tell_queue_send "$1" "${pane}" ;;
    waiting*|herdr:blocked) ! pane_clear "${pane}" >/dev/null || tell_queue_send "$1" "${pane}" ;;
  esac
}

# tell_take <name> <entry> <body> <pane> [token] — under <name>'s queue lock, copy a queued tell's text
# to <body>, take it out of the queue and print its line (`<slug> <pane> <from> <born>`). With [token] it
# becomes <entry>.sending.<token>, on its way, which a newer tell of its kind can still replace until
# the delivery claims it (tell_claim). Fails when it is gone (sent, or dropped for a tell sent at once)
# or, replaced meanwhile, is for another pane than <pane>.
tell_take() {
  local top="" at rc=1
  note_lock "${TELL_QUEUE}/$1" || return 1
  if top="$(head -1 "$2" 2>/dev/null)" && read -r _ at _ <<< "${top}" && [[ "${at}" == "$4" ]] \
     && tail -n +2 "$2" > "$3"; then
    if [[ -n "${5:-}" ]]; then mv -f "$2" "$2.sending.$5" && rc=0; else rm -f "$2" && rc=0; fi
  fi
  rmdir "${TELL_QUEUE}/$1.lock"
  [[ ${rc} -ne 0 ]] || echo "${top}"
  return "${rc}"
}

# tell_drop <name> <entry> <pane> <why> — take a queued tell for <pane> (tell_take) and hand it to the
# lead (tell_undelivered) with <why>.
tell_drop() {
  local body top slug
  body="$(mktemp "${TMPDIR:-/tmp}/swarm-tell-queued.XXXXXX")" || return 0
  if top="$(tell_take "$1" "$2" "${body}" "$3")"; then
    read -r slug _ _ <<< "${top}"
    rm -f "$2.tries"
    tell_undelivered "$1" "${slug}" "${2##*.}" "${body}" "$4" log
  fi
  rm -f "${body}"
}

# tell_queue_send <name> <pane> — send <name>'s oldest queued tell, if it is for <pane>, through a tell
# of its own (swarm.sh tell, logged as any tell, so findings count as a round now) to <pane> alone, from
# the sender that queued it (SWARM_TELL_QUEUED). It is on its way meanwhile (tell_take's
# .sending.<token>, this delivery's own), and the check stamps itself live while the tell runs
# (tell_queue_stamp). One that tell never claimed (tell_claim: it read <name> busy
# again, or not idle) goes back in the queue for the next look, until TELL_QUEUE_TRIES deliveries of it
# have failed so (tell_count), when it goes to the lead; and so does one it claimed while a
# step-up, restart or hold of its story held the story's lock. One a step-up or top-rung hold took (its
# handover or lead block holds the findings), or a step-up that failed partway (wait --lead names it),
# is done. One it claimed and failed otherwise goes to the lead (tell_undelivered) with its error, which
# that tell logged itself; one a newer tell replaced on its way is gone (neither .sending nor .claimed is
# left), and that tell sent nothing, so nothing goes to the lead, whatever its exit.
tell_queue_send() {
  local f top slug from body out outf child rc=0 why tok back=""
  f="$(tell_queued "$1" | head -1)"
  [[ -n "${f}" ]] || return 0
  tok="$$.${RANDOM}${RANDOM}"
  body="$(mktemp "${TMPDIR:-/tmp}/swarm-tell-queued.XXXXXX")" || return 0
  if ! top="$(tell_take "$1" "${f}" "${body}" "$2" "${tok}")"; then rm -f "${body}"; return 0; fi
  read -r slug _ from _ <<< "${top}"   # the fourth word, born, stays out of from
  outf="$(mktemp "${TMPDIR:-/tmp}/swarm-tell-queued.XXXXXX")" || { tell_requeue "$1" "${f}" "${f}.sending.${tok}"; rm -f "${body}"; return 0; }
  SWARM_TELL_QUEUED="$2 ${from} ${tok}" SWARM_PROJECT="${PROJECT_DIR}" "${BASH}" "${SWARM_HOME}/bin/swarm.sh" tell "${slug}" "${f##*.}" "${body}" </dev/null > "${outf}" 2>&1 &
  child=$!
  # Stamped live while the delivery runs (deliver_prompt's tries can outlast TELL_CHECK_DEAD_SECS), so
  # wait --lead never hands a tell being sent to the lead as a stopped check's.
  while sleep "${NOTE_WAKE_SECS}" && kill -0 "${child}" 2>/dev/null; do tell_queue_stamp "$1"; done
  wait "${child}" || rc=$?
  out="$(cat "${outf}" 2>/dev/null)"; rm -f "${outf}"
  if [[ -e "${f}.sending.${tok}" ]] && { [[ ${rc} -eq 0 ]] || (( $(tell_count "${f}.tries") < TELL_QUEUE_TRIES )); }; then
    tell_requeue "$1" "${f}" "${f}.sending.${tok}"; back=1
  elif [[ -e "${f}.sending.${tok}" ]]; then
    why="$(grep '^swarm: ' <<< "${out}" | tail -1)" || why=""
    why="${why#swarm: }"
    tell_unsend "$1" "${f}.sending.${tok}" && rm -f "${f}.tries" \
      && tell_undelivered "$1" "${slug}" "${f##*.}" "${body}" "${why:-its tell exited ${rc}}; its delivery failed before sending it ${TELL_QUEUE_TRIES} times" log
  elif [[ -e "${f}.claimed.${tok}" ]]; then
    rm -f "${f}.claimed.${tok}"
    [[ ${rc} -ne 0 ]] || { rm -f "${f}.tries"; rm -f "${body}"; return 0; }
    why="$(grep '^swarm: ' <<< "${out}" | tail -1)" || why=""
    why="${why#swarm: }"
    case "${why}" in
      *" was not told: another step-up or a restart of it is running"*|*" was not told: a step-up, restart or hold of it is running"*)
        { echo "${top}"; cat "${body}"; } > "${f}.sending.${tok}" && tell_requeue "$1" "${f}" "${f}.sending.${tok}"; back=1 ;;
      *"so it was stepped up, with them in its handover brief"*|*"is held for the lead (held_for: top-rung"*|*"its step-up failed partway, after its builder was closed"*) ;;
      *) tell_undelivered "$1" "${slug}" "${f##*.}" "${body}" "${why:-its tell failed (exit ${rc})}" ;;
    esac
  fi
  [[ -n "${back}" ]] || rm -f "${f}.tries"   # claimed, replaced or handed on: its count is done
  rm -f "${body}"
}

# tell_count <file> — add one to the count in <file> (none is 0) and print it: a queued tell's
# deliveries that failed before they claimed it (<entry>.tries), or a check's looks in a row with no
# agent list (<name>.listfail).
tell_count() {
  local n
  n="$(cat "$1" 2>/dev/null)" || n=0
  [[ "${n}" =~ ^[0-9]+$ ]] || n=0
  n=$((n + 1)); echo "${n}" > "$1" 2>/dev/null || true
  echo "${n}"
}

# tell_unsend <name> <sending> — under <name>'s queue lock, take <sending> away; fails when it is gone
# (a newer tell replaced it), or with the lock held.
tell_unsend() {
  local rc=1
  note_lock "${TELL_QUEUE}/$1" || return 1
  if [[ -e "$2" ]] && rm -f "$2"; then rc=0; fi
  rmdir "${TELL_QUEUE}/$1.lock"
  return "${rc}"
}

# tell_requeue <name> <entry> <sending> — under <name>'s queue lock, put <sending>
# (<entry>.sending.<token>) back as <entry>, keeping its age, unless a newer tell of its kind is queued
# there now, or replaced it meanwhile (tell_unqueue took it away under the lock). A lock held past
# note_lock's wait is left alone, and the tell put back all the same: mv -n never moves it over a newer
# one.
tell_requeue() {
  local locked=""
  ! note_lock "${TELL_QUEUE}/$1" || locked=1
  mv -n "$3" "$2" 2>/dev/null || true
  rm -f "$3"
  [[ -z "${locked}" ]] || rmdir "${TELL_QUEUE}/$1.lock"
}

# tell_undelivered <name> <slug> <kind> <body> <why> [log] — hand the lead a queued tell no check
# delivered: its text, moved from <body>, as TELL_QUEUE/<name>.<kind>.undelivered.md, and the line wait
# --lead prints as <name>.<kind>.undelivered; a later one of the kind replaces both, and the drop time
# in its line wakes the lead again (wait --lead prints a line once). Its exit sends it again, unless
# <why> says herdr may have sent it (herdr sent it the brief, it may or may not have the brief, or
# herdr's reply to the brief could not be read, sent_note's words, not a pane that could not be read
# after herdr refused to send it), where findings count as a
# round already: then it follows <why> and never sends it again as <kind>. Findings delivered whose goal
# then failed (findings_goal's "the findings were delivered, but") get a `tell goal failed:` line
# instead, which says they count as a round and must not be sent again. With [log] (a drop, which no
# tell ran for) it logs tell:<kind> <slug> with `undelivered: <why>`, not ok, so it counts as no round;
# a failed delivery's tell logged its own line, which a second would count twice. The text and the line
# are written under the queue's lock, so two drops of one kind at once (two checks that overlap, or a
# check and wait --lead's stray handoff) never leave one's line over the other's text; which of the two
# the lead sees last is not ordered.
tell_undelivered() {
  local m="${TELL_QUEUE}/$1.$3.undelivered" q act what="tell undelivered" locked=""
  ! note_lock "${TELL_QUEUE}/$1" || locked=1
  mv -f "$4" "${m}.md" 2>/dev/null || { [[ -z "${locked}" ]] || rmdir "${TELL_QUEUE}/$1.lock"; return 0; }
  q="$(printf '%q' "${m}")"
  case "$5" in
    *"the findings were delivered, but"*)
      what="tell goal failed"; act="the findings were delivered and count as a round, and only their goal failed, so never send them again" ;;
    *"herdr sent it the brief"*|*"may or may not have the brief"*|*"reply to the brief could not be read"*)
      act="it may have arrived, so do as that says and never send it again as $3" ;;
    *) act="if it still applies, swarm.sh tell $2 $3 ${q}.md" ;;
  esac
  printf '%s: %s %s at %s (%s), exit: %s; then rm %s %s\n' "${what}" "$2" "$3" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$5" "${act}" \
    "${q}" "${q}.md" > "${m}" 2>/dev/null || true
  [[ -z "${locked}" ]] || rmdir "${TELL_QUEUE}/$1.lock"
  [[ -z "${6:-}" ]] || record_event "tell:$3" "$2" "undelivered: $5"
}

# tell_from <slug> — who a tell to <slug>'s builder is from: review when the pane running it
# (HERDR_PANE_ID) is review-<slug>'s by review_pane's exact record, the one merge goes by: its tab
# records name review-<slug> and no retired name, the newest agents.tsv line for that name has role
# review, and herdr's agent in the pane holds the name. Else conductor: so the builder of a story
# slugged review-<x>, whose tab record names review-<x> too, is not x's review agent, and a pane
# whose record is stale or retired is no one's. No pane id, or herdr unable to list, is the conductor.
tell_from() {
  local agents=""
  [[ -z "${HERDR_PANE_ID:-}" ]] || agents="$(herdr agent list 2>/dev/null)" || agents=""
  if [[ -n "${agents}" && "$(review_pane "${agents}")" == "$1" ]]; then echo review; else echo conductor; fi
}

# TELL_HERDR_WAIT: seconds each of tell's pane reads and its idle report gets from herdr (within),
# so a herdr that never answers fails the tell rather than hanging it.
TELL_HERDR_WAIT=10

# pane_clear <target> — succeed, printing nothing, when one read of <target>'s pane shows Claude Code's
# input box empty with nothing over it: internal/screen's StuckKind names nothing, no command runs (esc
# to interrupt) after the last reply, and the box (InputBox) holds its prompt and nothing typed. A
# suggestion shown in the box reads as typed, and a pane that is not Claude Code's (codex) has no such
# box, so neither is clear: a tell is only refused. Otherwise fail, printing what the read found as a
# clause for the refusal: with 1, `its pane shows` a prompt or dialog, a login stop, an API error stop
# or manual mode (StuckKind's prompt, login, api-error, manual), a running command, no input box, or
# text in the input box (the binary's _pane-clear, internal/screen's ClearWhy); with 2, `its pane could
# not be read` (no text from herdr within TELL_HERDR_WAIT seconds). The binary runs in a subshell, so
# with no binary its die fails only this read, never a caller outside a $(...).
pane_clear() {
  local text
  text="$(within "${TELL_HERDR_WAIT}" herdr agent read "$1" --source recent-unwrapped </dev/null 2>/dev/null)" && [[ -n "${text}" ]] \
    || { echo "its pane could not be read"; return 2; }
  ( binary_run _pane-clear ) <<< "${text}"
}

# tell_unblock <name> <pane> — after herdr refused a prompt to <name> because it reads it blocked
# (HERDR_BLOCKED_UNSENT): a dialog the user cleared fires no hook, so the blocked its hook reported
# stays. Take the time, read the pane once (pane_clear) and, with it clear, report the agent idle
# (herdr_idle) with that time as --seq, so a blocked report from a prompt raised after the read wins.
# Prints what came of it: `reported`, or why no report went, as a clause for tell_deliver's message.
# An agent herdr answers for (codex, or a Claude agent with no session on record) gets no report:
# its blocked is herdr's own read of its screen.
tell_unblock() {
  local seen found rc=0
  seen="$(python3 -I -c 'import time; print(time.time_ns())')" || { echo "the clock could not be read, so no idle report was sent"; return; }
  found="$(pane_clear "$2")" || rc=$?
  [[ ${rc} -eq 0 ]] || { echo "${found}"; return; }
  herdr_idle "$1" "$2" "${seen}" || rc=$?
  case "${rc}" in
    0) echo reported ;;
    1) echo "its pane reads clear, but herdr answers for it (no Claude session with a resume command on record), so no idle report was sent" ;;
    *) echo "its pane reads clear, but herdr did not take the idle report" ;;
  esac
}

# herdr_idle <name> <pane> <seq> — report <name> idle to herdr, as hooks/agent-state.sh does on Stop:
# the session that its agents.tsv line's resume command (resume_file's .argv) resumes
# (restart_session), and the command. <seq> is the time in nanoseconds from before its pane was read,
# so herdr keeps a hook report made since over this one. Fails with 1 when <name>'s last agents.tsv
# line is not a Claude session with such a command (codex), 2 when herdr did not take the report
# within TELL_HERDR_WAIT seconds.
herdr_idle() {
  local kind session id a resume=()
  read -r kind session <<< "$(awk -F'\t' -v n="$1" 'NF == 7 && $3 == n { l = $4 " " $7 } END { print l }' "${AGENTS_LOG}" 2>/dev/null)"
  [[ "${kind}" == claude && -f "${RESUME_DIR}/${session}.argv" ]] || return 1
  id="$(restart_session "${session}")" || return 1
  while IFS= read -r a; do resume+=("${a}"); done < "${RESUME_DIR}/${session}.argv"
  within "${TELL_HERDR_WAIT}" herdr pane report-agent "$2" --source swarm --agent claude --state idle --seq "$3" \
    --agent-session-id "${id}" -- "${resume[@]}" </dev/null >/dev/null 2>&1 || return 2
}

# tell_deliver <name> <prompt-file> <kind> <pane> — deliver_prompt, failing with its message, after any other
# stderr it printed. A findings tell herdr sent also says what to do: findings_told counts it as a
# round, so the same findings sent again as findings would count that round twice. After "may or may
# not have the brief" they are not to be sent again. After "not taken up" (read idle, no turn, twice)
# herdr may have dropped both, so the pane says whether to send them again, as a nudge: a nudge is
# not a round. When herdr refused it as blocked before sending anything (HERDR_BLOCKED_UNSENT), and
# tell_unblock reported the agent idle, it says so, logs an incident `stale-blocked` (record_incident), and delivers
# once more; a refusal says what tell_unblock found. With TELL_PANE set (a delivery from the queue) it
# goes to that pane, the one tell checked, and not to whatever pane holds the name by then.
tell_deliver() {
  local err why rc try note=""
  for try in 1 2; do
    # Not `{ ...; } || rc=$?`: on the left of || set -e is ignored inside deliver_prompt too, so an
    # own_target die in `target="$(own_target ...)"` would not stop it, and it would prompt an empty target.
    # The bare set -e after is the state tell_agent, its one caller, runs in: dispatch's set -e.
    set +e; { err="$( set -e; deliver_prompt "$1" "$2" "${TELL_PANE:-}" 2>&1 1>&3 )"; } 3>&1; rc=$?; set -e
    # A success keeps its stderr too: deliver_prompt warns when herdr sent the brief and did not show the turn start.
    if [[ ${rc} -eq 0 ]]; then [[ -z "${err}" ]] || echo "${err}" >&2; return 0; fi
    if [[ "${err}" != *"swarm: "* ]]; then [[ -z "${err}" ]] || echo "${err}" >&2; exit "${rc}"; fi
    why="${err##*swarm: }"; err="${err%swarm: *}"
    [[ -z "${err}" ]] || printf '%s' "${err}" >&2
    [[ ${try} -eq 1 && "${why}" == *"${HERDR_BLOCKED_UNSENT}"* ]] || break   # loose-match: ok quoted, so a literal substring of deliver_prompt's own message
    note="$(tell_unblock "$1" "$4")"
    [[ "${note}" == reported ]] || break
    note="it was sent again after its pane read clear and it was reported idle to herdr"
    echo "$1: herdr listed it blocked, but its pane reads clear, so it was reported idle to herdr; sending again" >&2
    record_incident "$1" "stale-blocked: herdr listed it blocked with its pane clear; reported idle"
  done
  [[ -z "${note}" ]] || why="${why}; ${note}"
  case "$3:${why}" in
    findings:*"the brief was not taken up: herdr sent it the brief"*)
      tell_round_fields
      die "${why}; the findings count as a round: read its pane (herdr agent read $1) and, if it shows they never arrived, send them again as a nudge (swarm.sh tell $1 nudge <file>), which is not a round" ;;
    findings:*"herdr sent it the brief"*) tell_round_fields; die "${why}; the findings count as delivered, a findings round of its build, so do not send them again" ;;
  esac
  die "${why}"
}

# findings_told <slug> [since] — how many findings tells (a bare tell, from logs before kinds, too) <slug>
# has had since [since], or since its build started (build_started): ok ones, and those herdr sent but deliver_prompt
# did not see taken up ("herdr sent it the brief"); not one herdr never sent. Nor one whose reply
# "could not be read" with none sent: whether it went out is unknown, so it is not counted.
findings_told() {
  awk -F'\t' -v s="$1" -v t="${2:-$(build_started "$1")}" "${EVENT_OUTCOME_AWK}"'
    $3 == s && $1 >= t && ($2 == "tell" || $2 == "tell:findings") && (outcome($5) == "ok" || outcome($5) ~ /herdr sent it the brief/) { n++ }
    END { print n + 0 }' "${EVENTS_LOG}" 2>/dev/null || echo 0
}

# free_agent_name <name> — herdr refuses a name already in use (agent_name_taken), so a second run
# reusing a name still held (a second epic's `lead`) would fail and leave an empty pane. herdr's holder decides first: with none, the name is free,
# whatever an old session says. A holder this project started is retired only when it has finished
# (read_state: idle, its session gone, or herdr's idle or done) and refused in any other state,
# naming it, so a live agent is never renamed. Names are unique across every herdr workspace, so a holder in another project is
# refused, never retired: it is that project's agent. Runs before any pane opens.
free_agent_name() {
  local state cwd
  if [[ -z "$(agent_field "$1" pane_id)" ]]; then
    [[ -z "$(agent_field "$1" agent_status any)" ]] && return 0
    cwd="$(agent_field "$1" cwd any)"   # herdr's list gives where the holder runs: name that project
    die "$1: an agent this project did not start (no tab record in .swarm/state) holds this name (herdr agent list${cwd:+; it runs in ${cwd}}); it is never retired from here. Wait for it to finish, or close its pane"
  fi
  state="$(read_state "$1")"
  case "${state}" in
    idle|gone|herdr:idle|herdr:done) ;;   # finished: the only states retired
    busy|herdr:working) die "$1: an agent with this name is still working; wait for it, or use another name" ;;
    waiting*|herdr:blocked) die "$1: an agent with this name is waiting on $(waiting_for "${state}"); answer it (herdr agent read $1), or use another name" ;;
    unknown) die "$1: Claude Code gives no state for the session holding this name (unknown); look at it (herdr agent read $1), or use another name" ;;
    herdr:unknown) die "$1: herdr gives no state for the agent holding this name (unknown); look at it (herdr agent read $1), or use another name" ;;
    *) die "$1: the agent holding this name is '${state#herdr:}', not finished, so it is not retired; look at it (herdr agent read $1), or use another name" ;;
  esac
  retire_agent "$1" >/dev/null
  [[ -z "$(agent_field "$1" pane_id)" ]] || die "$1: the name is still taken after retiring it; close its pane (herdr agent list), or use another name"
}

# agent_field <name> <field> [any] — <field> (agent_status, pane_id) of this project's agent called
# <name> (its pane is one own_panes recorded), or nothing. With "any", of whichever project's agent
# holds the name: herdr names are unique across all workspaces.
agent_field() { herdr agent list 2>/dev/null | list_field "$@" || true; }

# list_field <name> <field> [any] — agent_field over herdr's agent list on stdin, read once by a caller
# that must tell a failed read from an agent that is gone (tell_queue_pass).
list_field() {
  SWARM_NAME="$1" SWARM_FIELD="$2" SWARM_ANY="${3:-}" SWARM_PANES="$(own_panes)" json "next((a.get(e['SWARM_FIELD']) or ('unknown' if e['SWARM_FIELD']=='agent_status' else '') for a in d['result']['agents'] if a.get('name')==e['SWARM_NAME'] and (e['SWARM_ANY'] or a.get('pane_id') in e['SWARM_PANES'].split())),'')" 2>/dev/null || true
}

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

# WHERE_HERDR_WAIT: seconds each of where's herdr reads may take, as tell's pane reads get (TELL_HERDR_WAIT),
# so a herdr that never answers fails where rather than holding it. SWARM_WHERE_HERDR_WAIT, a
# whole number of seconds at least 1, sets it for tests.
WHERE_HERDR_WAIT=10
[[ ! "${SWARM_WHERE_HERDR_WAIT:-}" =~ ^[1-9][0-9]*$ ]] || WHERE_HERDR_WAIT="${SWARM_WHERE_HERDR_WAIT}"

# agent_where <agent> — agent_where_in over herdr's lists, each read once: the agent list first, so
# an unknown agent fails with no other read, then the pane, workspace and tab lists (every workspace's
# tabs). A list herdr does not give past the first leaves the workspace label - and the tab its record's
# name, with its tab id when herdr's pane or agent list gave one: the agent list already gave the pane. Fails, printing why, when herdr gives no agent list or
# lists no such agent in this project's panes. Each read gets WHERE_HERDR_WAIT seconds (within): a cut
# agent list fails as a failed one does, and a cut pane, workspace or tab list reads as one herdr did not give.
agent_where() {
  local agents out panes workspaces tabs
  agents="$(within "${WHERE_HERDR_WAIT}" herdr agent list </dev/null 2>/dev/null)" || { echo "herdr gave no agent list"; return 1; }
  out="$(agent_where_in "$1" "${agents}" "" "" "")" || { echo "${out}"; return 1; }
  panes="$(within "${WHERE_HERDR_WAIT}" herdr pane list </dev/null 2>/dev/null)" || panes=""
  workspaces="$(within "${WHERE_HERDR_WAIT}" herdr workspace list </dev/null 2>/dev/null)" || workspaces=""
  tabs="$(within "${WHERE_HERDR_WAIT}" herdr tab list </dev/null 2>/dev/null)" || tabs=""
  agent_where_in "$1" "${agents}" "${panes}" "${workspaces}" "${tabs}"
}

# swarms — every swarm herdr runs on this machine, from its workspace, pane and agent lists, each
# read under REPORT_SECONDS (within): each workspace labelled `swarm-lead · <label>` as a project,
# headed by <label> and the lead's dir, then its workspaces, the lead's first, each with its agents'
# names (one herdr gives no name as `<pane> (no name)`). A pane's dir is its cwd taken up to the
# nearest folder with .claude/swarm/config, as lead_project finds the lead's project; one in a story
# worktree (<dir>-wt/<slug>, or a folder in it) is <dir>'s when <dir> has that config. The lead's
# dir is its first pane's. A pane in a worktree of a repo with no swarm config (another repo's) is
# skipped, as herdr_workspaces skips it. Another workspace is a project's when its dir (its first
# pane's, as herdr_workspaces takes it) is the lead's, or holds the lead's dir in its board (the
# last board_dir in its config: a board kept outside the repo, where the lead runs), or the
# project's lead-agents record (LEAD_AGENTS_RECORD) holds the workspace's id and label (its panes
# may all be in other repos' worktrees: the record is read from each project some pane is in, so a
# lead whose board is outside the repo, with no pane left in the project, names no project to read
# it from, and that workspace is left out); and its label is `<part> · ...`, where <part> is the
# lead's <label>, the dir's name, or the dir's name and its own path_hash (project_label's forms).
# So never by a prefix of another project's label, nor by a dir name two projects share. A workspace
# no lead owns is left out, as is one an older swarm.sh labelled with no ` · `. Dies when herdr
# gives no workspace, pane or agent list in time, naming it, or one that is not JSON.
swarms() {
  local ws panes agents
  ws="$(swarms_read workspace)" || die "swarms: ${ws}"
  panes="$(swarms_read pane)" || die "swarms: ${panes}"
  agents="$(swarms_read agent)" || die "swarms: ${agents}"
  # The three lists go on stdin with a NUL between each two, never as variables: Linux refuses one
  # past 131,072 bytes.
  SWARM_SEP="${WORKSPACE_SEP}" SWARM_RECORD=".swarm/lead/${LEAD_AGENTS_RECORD}" python3 -I -c '
import functools, json, os, subprocess, sys
e = os.environ
sep = e["SWARM_SEP"]; lead = "swarm-lead" + sep
lists = dict(zip(("workspaces", "panes", "agents"), sys.stdin.buffer.read().decode("utf-8", "surrogateescape").split("\0")))
def items(key):
    try:
        return [x for x in json.loads(lists[key])["result"][key] if isinstance(x, dict)]
    except (ValueError, KeyError, TypeError):
        sys.exit("swarm: swarms: herdr gave a %s list that is not JSON" % key[:-1])
def ws_of(x):
    return x.get("workspace_id") or (x.get("pane_id") or "").split(":")[0]
def config(d):
    return os.path.join(d, ".claude", "swarm", "config")
def up(d, found):
    while d not in ("", "/") and not found(d):
        d = os.path.dirname(d)
    return d if d not in ("", "/") else ""
@functools.lru_cache(maxsize=None)
def project(d):
    p = up(d, lambda p: os.path.isfile(config(p))) or up(d, lambda p: os.path.dirname(p).endswith("-wt")) or d
    main = os.path.dirname(p)[:-3]
    return main if os.path.dirname(p).endswith("-wt") and os.path.isfile(config(main)) else p
@functools.lru_cache(maxsize=None)
def board(d):
    b = ""
    try:
        with open(config(d)) as f:
            for k, _, v in (l.split("#", 1)[0].partition("=") for l in f):
                if k.strip() == "board_dir" and v.strip():
                    b = v.strip()
    except OSError:
        return ""
    if b == "~" or b.startswith("~/"):
        b = e.get("HOME", "") + b[1:]
    return b and os.path.realpath(os.path.join(d, b))
@functools.lru_cache(maxsize=None)
def path_hash(d):
    out = subprocess.run(["cksum"], input=d.encode(), stdout=subprocess.PIPE, check=True).stdout.split()
    return "%06x" % (int(out[0]) % 16777216)
def home(ld, d):
    b = board(d)
    return ld == d or bool(b) and (ld == b or ld.startswith(b + "/"))
def fits(part, own, d):
    base = os.path.basename(d)
    return part in (own, base) or part == base + "-" + path_hash(d)
workspaces = [w for w in items("workspaces") if w.get("workspace_id")]
panes, agents = items("panes"), items("agents")
dirs, held = {}, {}
for p in panes:
    c = (p.get("cwd") or "").rstrip("/")
    if c and (os.path.isfile(config(project(c))) or not os.path.dirname(project(c)).endswith("-wt")):
        dirs.setdefault(ws_of(p), []).append(project(c))
for a in agents:
    if a.get("name") or a.get("pane_id"):
        held.setdefault(ws_of(a), []).append(a.get("name") or "%s (no name)" % a["pane_id"])
records = {}
for d in {d for ds in dirs.values() for d in ds}:
    try:
        with open(os.path.join(d, e["SWARM_RECORD"])) as f:
            for l in f:
                r = l.rstrip("\n").split("\t")
                if len(r) > 1:
                    records.setdefault(r[0], []).append((r[1], d))
    except OSError:
        pass
leads = [(w["workspace_id"], w["label"][len(lead):], (dirs.get(w["workspace_id"]) or [""])[0])
         for w in workspaces if (w.get("label") or "").startswith(lead)]
if not leads:
    print("no swarm runs here: herdr has no %s<project> workspace" % lead); sys.exit(0)
owned = {}
for w in workspaces:
    i, label = w["workspace_id"], w.get("label") or ""
    if label.startswith(lead) or sep not in label:
        continue
    part = label.split(sep, 1)[0]
    cands = dirs.get(i, [])[:1] + [d for l, d in records.get(i, []) if l == label]
    owner = next((li for d in cands for li, own, ld in leads if ld and fits(part, own, d) and home(ld, d)), None)
    if owner is not None:
        owned.setdefault(owner, []).append(w)
labels = {w["workspace_id"]: w.get("label") or "" for w in workspaces}
for i, own, d in leads:
    print("%s  %s" % (own, d or "(no pane)"))
    for w in [i] + [x["workspace_id"] for x in owned.get(i, [])]:
        print("  %s: %s" % (labels[w], ", ".join(held.get(w, [])) or "no agents"))' \
    < <(printf '%s\0%s\0%s' "${ws}" "${panes}" "${agents}")
}

# swarms_read <workspace|pane|agent> — herdr's <kind> list, cut at REPORT_SECONDS; prints why and
# fails when herdr gives none or the read was cut.
swarms_read() {
  local out rc=0
  out="$(within "${REPORT_SECONDS}" herdr "$1" list 2>/dev/null)" || rc=$?
  if (( rc == 142 )); then echo "herdr's $1 list was cut after ${REPORT_SECONDS} s"; return 1; fi
  (( rc == 0 )) || { echo "herdr gave no $1 list"; return 1; }
  printf '%s' "${out}"
}

# agent_where_in <agent> <agent list> <pane list> <workspace list> <tab list> — "<pane>\t<workspace
# label>\t<tab label>" of this project's agent called <agent> (a slug, review-<slug>, conduct-<epic> or a
# herdr agent name, cut as agent_name cuts it), from herdr's lists as read already, so a caller that
# looks up many agents reads each list once. Only an agent in a pane own_panes recorded counts: herdr
# lists every project's agents, and another project's may hold the name. The binary's _agent-where entry
# (cmd/swarm/agent_where.go) gives the labels by internal/panes' PaneWhere, over the pane's entries in
# the pane list and the agent list, as status prints them on each agent's row: a workspace herdr gives
# no label for, or whose list is empty or not JSON (a failed read), is -; a tab herdr gives no label for
# is the name swarm-dev gave it, its tab record's, with the tab's id when herdr gave one, `t1 (w1:t3)`.
# Fails, printing why, when the agent list is not JSON or names no such agent in this project's panes;
# an agent list whose agents are no list of objects fails it with nothing printed.
agent_where_in() {
  SWARM_TABS="$5" binary_run _agent-where "$(agent_name "$1")" "$(own_panes)" "${STATE_DIR}" "$2" "$3" "$4"
}

# RETIRED_LOG: one line per retirement, "<pane><tab><new name><tab><old name>": the name the pane's
# tab record held before retire_agent cut it to <new name> (<name> as given when no record held it, or
# held `conductor`), so pane_closed reads the whole name back on an exact pane and name.
RETIRED_LOG="${PROJECT_DIR}/.swarm/retired.tsv"

# retire_agent <name> — leave <name>'s pane open, but free its name for the next agent (a story
# retried, a new conductor for the epic): herdr renames the agent <name>-done, and the pane keeps
# its slot in the tab's state under that name, so no later agent is split into it. The name the
# tab record held goes to RETIRED_LOG.
retire_agent() {
  local name state new i pane old=""
  name="$(agent_name "$1")"
  # A name reused more than once already has a <name>-done; take the first free suffix (free in any
  # project: names are unique across workspaces).
  new="${name:0:27}-done"
  for i in 2 3 4 5 6 7 8 9; do
    [[ -z "$(agent_field "${new}" agent_status any)" ]] && break
    new="${name:0:26}-done${i}"
  done
  # By pane, and only this project's: renaming by name would rename another project's agent.
  pane="$(agent_field "${name}" pane_id)"
  if [[ -z "${pane}" ]]; then echo "no agent this project started is called $1; nothing to retire"; return 0; fi
  herdr agent rename "${pane}" "${new}" >/dev/null 2>&1 \
    || die "$1: herdr could not rename it to ${new}, so its name is not free; close its pane (herdr agent list)"
  for state in "${STATE_DIR}"/*; do
    [[ -f "${state}" ]] || continue
    [[ -n "${old}" ]] || old="$(awk -v p="${pane}" 'NF == 2 && $1 == p { print $2; exit }' "${state}")"
    # That pane's tab record only: STATE_DIR also holds codex briefs, whose prose must not change.
    awk -v p="${pane}" -v n="${new}" 'NF == 2 && $1 == p { $2 = n } { print }' "${state}" > "${state}.tmp" && mv "${state}.tmp" "${state}"
  done
  [[ -n "${old}" && "${old}" != conductor ]] || old="$1"
  { mkdir -p "${RETIRED_LOG%/*}" && printf '%s\t%s\t%s\n' "${pane}" "${new}" "${old}" >> "${RETIRED_LOG}"; } 2>/dev/null || true
  # Its pane record (pane_check) goes with it, its logged stop with it.
  mv -f "${PANE_DIR}/${name}" "${PANE_DIR}/${new}" 2>/dev/null || true
  echo "retired $1 as ${new}"
}
