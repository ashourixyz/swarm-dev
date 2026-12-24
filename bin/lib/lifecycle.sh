# shellcheck shell=bash
# shellcheck disable=SC2153 # BOARD is bin/swarm.sh's; this file only reads it

# brief_trailers — the commit trailers, one per line, each once: commit_trailers, then those the project's
# brief names, wherever a line has one: the binary's `_brief-trailers` (internal/brief's BriefTrailers).
brief_trailers() { binary_run _brief-trailers; }

# archive_session <name> — keep a gzip'd copy of <name>'s Claude session log (its newest agents.tsv
# line's session) as .swarm/sessions/<date>-<name>-<session>.jsonl.gz, once per session: Claude Code
# deletes session logs after cleanupPeriodDays. The binary's _archive entry (cmd/swarm/close_records.go,
# internal/sessionarchive) does it, and says on stderr when a copy fails. It returns 0 whatever that
# entry exits, so no close or handover stops on a copy, and runs it in a subshell, so a die there (no
# binary) ends only that.
archive_session() { ( binary_run _archive "$1" ) || true; }

# CLOSE_PANE_KEPT, CLOSE_REFUSED: how the last shut_agent, close_agent or close_pane left the pane it was
# to close, for their callers to act on. CLOSE_PANE_KEPT is 1 when the pane is still open, and
# CLOSE_REFUSED is 1 too when nothing closed as the pane may be another agent's that shares the name's cut.
CLOSE_PANE_KEPT=""; CLOSE_REFUSED=""
# close_end <exit> — a _shut-agent's or _close-agent's exit (internal/closepanes' Exit codes) as their bash
# callers read it: 0 closed, 3 kept (CLOSE_PANE_KEPT), 4 refused (CLOSE_REFUSED too), 5 a die with the pane
# still open, which exits 1, as any other exit ends this shell with it: its line is said already.
close_end() {
  case "$1" in
    0) ;;
    3) CLOSE_PANE_KEPT=1 ;;
    4) CLOSE_PANE_KEPT=1; CLOSE_REFUSED=1 ;;
    5) CLOSE_PANE_KEPT=1; exit 1 ;;
    *) exit "$1" ;;
  esac
}

# shut_agent <name> — close what was opened for <name>, archive its session log and remove its ZDOTDIR
# (clean_env's), unless its pane could not be closed (close_end says what its caller reads). The binary's
# _shut-agent (cmd/swarm/close_panes.go, internal/closepanes' Shut) does it, as swarm.sh close does, and as
# the step-up (cmd/swarm/step_up.go) runs it in process.
shut_agent() {
  local rc=0
  CLOSE_PANE_KEPT=""; CLOSE_REFUSED=""
  binary_run _shut-agent "$1" || rc=$?
  close_end "${rc}"
}

# close_cut <name> — the name main logs a close under (CLOSE_NAME): as given, or the full name its cut
# stands for. herdr, wait and status print a long name cut at AGENT_NAME_MAX characters (agent_name). A
# name that long, and not itself a name this project's records hold (cut_names), is a cut: with one
# recorded name under it, it stands for that name, and stderr says so; with two or more, it stands for
# none, and the close that follows refuses it. A cut that starts with conduct- is mapped or refused so only
# when a tab record has a pane line under one of its names (a builder whose slug starts with conduct-), and
# is otherwise left to the close as given, which finds its epic. The binary's _close-cut entry
# (cmd/swarm/close_cut.go) decides. Never in a subshell, or its answer is lost.
CLOSE_NAME=""
close_cut() {
  local out
  CLOSE_NAME="$1"
  # Two lines, the name and the names a shared cut stands for; the dot keeps a newline the name ends with.
  out="$(binary_run _close-cut "$1" && echo .)" || die "close: the names recorded under $1 could not be read"
  out="${out%$'\n.'}"
  # shellcheck disable=SC2034 # read by the event line in bin/swarm.sh
  CLOSE_NAME="${out%$'\n'*}"
  return 0
}

# close_agent <name> [cause] — swarm.sh close <name> [cause] as a merged build's close, with no --drop and no
# --all. The binary's _close-agent (cmd/swarm/close.go, internal/closeagent's Close) does it, with the
# step-up or the story's write it ends in; close_end says what a caller reads.
# shellcheck disable=SC2034 # no bin/ caller reads CLOSE_PANE_KEPT or CLOSE_REFUSED since the step-up moved to Go
close_agent() {
  local rc=0
  CLOSE_PANE_KEPT=""; CLOSE_REFUSED=""
  binary_run _close-agent "$@" || rc=$?
  close_end "${rc}"
}

# TOP_RUNG_FINDINGS: the findings tell since a build reached the ladder's top rung (or started on or above it)
# that holds the story for the lead instead (the binary's tell, through internal/leadblock's Hold; the
# top_rung_rounds setting):
# past the top, only the lead.
# shellcheck disable=SC2034,SC2154 # read in another file; CFG_top_rung_rounds is assigned in another file
TOP_RUNG_FINDINGS="${CFG_top_rung_rounds}"
# STEP_UP_PARTWAY: step-up's exit status when it failed after closing the builder, and only then.
# STEP_UP_BUSY: the ladder step's (internal/stepup's LadderStep) when another step-up of the story, or a restart, holds its lock: it may be
# starting the next builder, so the caller touches nothing.
STEP_UP_PARTWAY=4
STEP_UP_BUSY=5

# restart_build <slug> check — upgrade_one's check, before it stops a builder with no session to resume:
# restart's refusals (but herdr's list, as that builder is still in its pane) and its fresh start's,
# starting nothing, through the binary's _restart-check (cmd/swarm/restart.go, internal/restart's Check),
# which dies with the refusal. `swarm.sh restart` itself runs in the binary (bin/ported/restart).
restart_build() { binary_run _restart-check "$1"; }

# restart_session <session> — the session <session>'s resume command (resume_file's .argv) resumes: its
# --resume argument, which hooks/agent-state.sh moves to the new session after a /clear. Fails when the
# file is not the shape resume_file writes. The binary's _restart-session entry
# (cmd/swarm/restart_session.go, internal/restart's Session) reads it.
restart_session() { binary_run _restart-session "$1"; }

# recorded_current <name> — the session <name> is in now by agents.tsv's record: its recorded session
# followed through its resume command (restart_session) to where a /clear moved it, or the recorded one
# itself when that file is missing or not resume_file's shape; nothing when none is recorded. The
# binary's _recorded-current entry (cmd/swarm/recorded_current.go) reads it. The subshell holds
# binary_run's die when there is no binary, so the || true leaves a caller under set -e nothing, as
# recorded_session gave.
recorded_current() { ( binary_run _recorded-current "$1" ) 2>/dev/null || true; }

# builder_model <slug> — the model of the newest agents.tsv line for <slug>'s builder, empty with none.
# The binary's _builder-model (cmd/swarm/builder_model.go, internal/ladder's BuilderModel).
builder_model() { binary_run _builder-model "$1"; }

# stepped_up_since <slug> <time> — <slug> has an ok escalate line at or after <time>. main's close epilogue
# runs it; the binary's _stepped-up-since entry (cmd/swarm/stepped_up_since.go, internal/eventreads'
# SteppedUpSince) does it.
stepped_up_since() { binary_run _stepped-up-since "$@"; }

# has_records <label> — a tab record of <label>, or of its numbered overflow, is in .swarm/state. The
# binary's _has-records (internal/panes' HasRecords) reads it.
has_records() { binary_run _has-records "$1"; }

# close_pane <pane> <name> [tab-record] [alone] — close <pane> and drop it from its tab record (found
# when not given), or close that record's own tab when it is the record's last pane, unless alone is
# given. Returns 1 when no tab record has it. A pane or tab that could not be closed, or an exit that
# does not say it closed, sets CLOSE_PANE_KEPT for the caller to act on and returns 0, since under
# errexit a failure here would stop the caller. The binary's _close-pane (cmd/swarm/close_panes.go,
# internal/closepanes' ClosePane) does it, and logs the pane's pane-closed line.
# shellcheck disable=SC2034 # no bin/ caller reads CLOSE_PANE_KEPT since the step-up moved to Go
close_pane() {
  local rc=0
  binary_run _close-pane "$@" || rc=$?
  case "${rc}" in 0) ;; 1) return 1 ;; *) CLOSE_PANE_KEPT=1 ;; esac
}

# pane_closed <pane> <name> [recorded] [slug] — events.tsv's pane-closed line for a pane this script
# closed itself. The binary's _pane-closed (cmd/swarm/close_records.go, internal/closepanes' PaneClosed)
# writes it, as it does for each pane a close closes.
pane_closed() { binary_run _pane-closed "$@"; }

# label_record <tab-record> <label> — succeed when the record is <label>'s own or its numbered
# overflow's (<label>-2 ...), never a longer label's. The binary's _label-record (internal/panes'
# LabelRecord) reads it.
label_record() { binary_run _label-record "$1" "$2"; }

# CLOSE_IDLE_SECONDS: how long close_when_idle's waiter waits for a retired review agent's turn to end
# (a conductor's, and the lead's collect of it) once the command that started the wait has exited,
# before it leaves the pane open (under 30 minutes, so a stuck agent is not waited on for long). CLOSE_CMD_SECONDS: how long it waits for that command to exit
# first; a merge's own waits end well inside it. CLOSE_IDLE_POLL: how often it looks, in seconds.
# CLOSING_DIR holds each waiter's <name>.pid while it runs, and its output, <name>.log.
CLOSE_IDLE_SECONDS="${SWARM_CLOSE_IDLE_SECONDS:-1200}"
CLOSE_CMD_SECONDS=1200
CLOSE_IDLE_POLL="${SWARM_CLOSE_IDLE_POLL:-5}"
CLOSING_DIR="${PROJECT_DIR}/.swarm/closing"

# close_when_idle <name> <pane> [pid] — close <pane> once the command running now has exited, where closing
# it now would kill that command, and once <name>'s turn has ended. <name> is either herdr's name for
# review-<slug>, which reconcile or review's hand-over just retired because that command (a swarm.sh
# merge in its pane, or its reconcile; or the swarm.sh review that hands the PR to the user) runs
# there, or a conductor, conduct-<epic>, whose Finish PR a swarm.sh merge
# --board just landed (cmd/swarm/merge.go), maybe from the conductor's own pane. So it starts the waiter,
# swarm.sh _close-when-idle (the binary's, internal/idleclose), detached: nohup, in a
# session of its own (setsid), so closing the pane does not end it, pinned to this project, and given
# [pid], the process of the command running now, or $$, this swarm.sh's, without one: the Go gives its
# own swarm.sh's pid through the _close-idle-start arm, whose $$ exits at once. It runs from PROJECT_DIR, not this command's cwd: a merge run
# in the story's worktree removes that worktree (internal/clearbuild) right after, and from a deleted
# directory `claude agents` fails, so every poll would read unknown and the pane would never close.
# Its output goes to CLOSING_DIR/<name>.log, never to this
# command's, so the agent's Bash call does not wait on it; its pid goes to CLOSING_DIR/<name>.pid.
# What it will do is said; a CLOSING_DIR it cannot make is said, and the pane stays open.
close_when_idle() {
  local how="close it with swarm.sh tidy --yes once it is done" when=" and its turn has ended"
  if [[ "$1" == conduct-* ]]; then
    how="close it with swarm.sh close $1 once it is idle"
    when=", its turn has ended and the lead has collected it (collect's swarm.sh close $1, refused or not)"
  fi
  mkdir -p "${CLOSING_DIR}" 2>/dev/null \
    || { echo "$1 stays open in pane $2: ${CLOSING_DIR} could not be made, so nothing waits to close it; ${how}"; return 0; }
  SWARM_PROJECT="${PROJECT_DIR}" nohup python3 -I -c 'import os, sys; os.chdir(os.environ["SWARM_PROJECT"]); os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
    "${BASH}" "${SWARM_HOME}/bin/swarm.sh" _close-when-idle "$1" "$2" "${3:-$$}" </dev/null > "${CLOSING_DIR}/$1.log" 2>&1 &
  echo "$!" > "${CLOSING_DIR}/$1.pid"
  echo "$1 closes once this command has exited${when}; if that has not happened ${CLOSE_IDLE_SECONDS}s after this command exits, it is left open, with a close-when-idle line in .swarm/events.tsv"
}

# init_check — refuse init anywhere but the project's git root. main runs it before logging, since a
# project found from a subdirectory is that subdirectory, and a refused run must write nothing there.
# The rule is the binary's (internal/initproject's Repo.Check, through cmd/swarm/init.go).
init_check() { binary_run _init-check; }

# wait --lead's own files and lead_rename's record, kept out of STATE_DIR, whose files close reads
# as tab records.
LEAD_DIR="${PROJECT_DIR}/.swarm/lead"
# shellcheck disable=SC2034 # board.sh reads it
LEAD_HELD="${LEAD_DIR}/held"          # "<PR URL> <sha> <epoch>" per PR a protected hold names, read by the last heads pass (_lead-heads)
LEAD_WORKSPACE="${LEAD_DIR}/workspace"   # "<herdr workspace id>\t<its label, refused or kept>[\t<note>]" per line (lead_rename)
LEAD_HERDR_WAIT="${SWARM_LEAD_HERDR_WAIT:-5}"   # seconds each herdr call of lead_label may take (within)

# The plugin ships hooks/ beside bin/; a copy of bin/ alone (a test's stand-in plugin) has no lead.
# shellcheck source=hooks/lead-session.sh
[[ ! -f "${SWARM_HOME}/hooks/lead-session.sh" ]] || source "${SWARM_HOME}/hooks/lead-session.sh"

# lead_caller — true when the lead's own session runs this command, as hooks/lead-session.sh's
# lead_project tells it: no agent's environment (SWARM_AGENT, SWARM_GH_CALLER), a cwd outside any
# worktree, and a swarm project. False without the hook.
lead_caller() { declare -F lead_project > /dev/null && lead_project "${PWD}" > /dev/null; }

# lead_rename — the lead's first command in a herdr workspace labels that workspace and its tab
# `swarm-lead · <project_label>` (lead_label) and adds the workspace to LEAD_WORKSPACE, so a later
# command from any workspace there sends herdr nothing. It sends nothing outside herdr, without
# herdr's socket (HERDR_SOCKET_PATH, which the tests drop), from a swarm.sh another one runs
# (NESTED_CALL: a release's merge runs upgrade for each project with agents), with stderr going to /dev/null (the
# Stop hook's calls, through within: a refusal said there is lost), or from anyone but the lead: one
# lead_project walk from the cwd finds the project whose folder it is, which must be this one; a
# folder in no project (a board kept outside the repo) is the lead's of SWARM_PROJECT's (lead_caller).
# It runs before every command, so the record is read before any of that.
lead_rename() {
  local ws="${HERDR_WORKSPACE_ID:-}" id rest kept="" own
  [[ "${HERDR_ENV:-}" == 1 && -n "${ws}" && -z "${NESTED_CALL}" && -S "${HERDR_SOCKET_PATH:-}" ]] || return 0
  [[ ! /dev/stderr -ef /dev/null ]] || return 0
  if [[ -f "${LEAD_WORKSPACE}" ]]; then
    while IFS=$'\t' read -r id rest; do
      [[ "${id}" != "${ws}" ]] || return 0
      kept+="${id}"$'\t'"${rest}"$'\n'
    done < "${LEAD_WORKSPACE}"
  fi
  declare -F lead_project > /dev/null || return 0
  if own="$(SWARM_PROJECT="" lead_project "${PWD}")"; then [[ "${own}" == "${PROJECT_DIR}" ]] || return 0
  else lead_caller || return 0; fi
  # A subshell, so the bounded herdr ends with it; the binary's herdr lists take the same bound.
  # shellcheck disable=SC2329 # called by name, by lead_label
  ( herdr() { within "${LEAD_HERDR_WAIT}" herdr "$@"; }; WORKSPACE_WAIT="${LEAD_HERDR_WAIT}" lead_label "${ws}" "${kept}" )
}

# lead_label <workspace> <record lines> — lead_rename's herdr part. With no workspace or pane list,
# or a list without the workspace (herdr busy or restarting), it records nothing, so the next
# command tries again. A label swarm.sh gave another workspace (`<project> · <label>`, or an older
# swarm.sh's bare `backlog` or `<epic>`) is kept, so a lead opened in a conductor's workspace never
# takes it from the conductor; so is another project's lead's `swarm-lead · <name>`, told by the
# workspace's directory (neither in this project nor in its board), so a second lead opened there
# never takes the label the first lead's record holds. Otherwise the label is
# `swarm-lead · <project_label>`, where another lead's `swarm-lead · <name>` workspace counts as
# another dir's `<name> · ...` does, so the second lead of one dir name gets a label of its own. A
# lead workspace is this project's, not another lead's, when its dir is in the project or its board,
# or the record holds its id with the label it has now. A rename herdr refuses is said once on
# stderr, naming the record to delete to try again, and recorded all the same. The record is read
# again just before it is written, keeping only workspaces herdr still lists, and a lead workspace
# only while it has the label recorded for it (a refused or kept one stays whatever its label): two
# first commands at once both label, and only writes that land at the same instant lose a line,
# whose workspace its next command labels again.
lead_label() {
  local ws="$1" kept="$2" list others cur dir theirs="" label why="" note="" out rec tmp rc
  local prefix="swarm-lead${WORKSPACE_SEP}"   # the lead's label, before its project's (build.sh sets the separator)
  list="$(herdr_workspaces)" || return 0
  cur="$(W="${ws}" awk -F'\t' '$1 == ENVIRON["W"] { print "+" $2 "\t" $3; exit }' <<< "${list}")"
  [[ -n "${cur}" ]] || return 0
  dir="${cur#*$'\t'}"; cur="${cur#+}"; cur="${cur%%$'\t'*}"
  if [[ "${cur}" == "${prefix}"* ]]; then   # loose-match: ok a lead's label is the prefix, then its project's
    # Another project's lead's when its directory is in neither this project nor its board; with no
    # directory known, it is taken as this lead's own.
    [[ -z "${dir}" || "${dir}" == "${PROJECT_DIR}" || "${dir}" == "${PROJECT_DIR}/"* || "${dir}" == "${BOARD}" || "${dir}" == "${BOARD}/"* ]] || theirs="another project's lead"
  elif [[ "${cur}" == *"${WORKSPACE_SEP}"* || "${cur}" == backlog || ( -n "${cur}" && "${cur}" == "${cur##*/}" && -f "${BOARD}/epics/${cur}.md" ) ]]; then   # loose-match: ok any other label with ` · ` is a conductor's or its agents'
    theirs="a conductor or its agents"
  fi
  if [[ -n "${theirs}" ]]; then
    rec=kept; label="${cur}"
    echo "swarm: the lead runs in ${cur}, a workspace swarm.sh labelled for ${theirs}, so it keeps that label" >&2
  else
    others="$(P="${prefix}" S="${WORKSPACE_SEP}" W="${ws}" R="${kept}" D="${PROJECT_DIR}" B="${BOARD}" awk -F'\t' -v OFS='\t' '
      function own(c) { return c == ENVIRON["D"] || index(c, ENVIRON["D"] "/") == 1 || c == ENVIRON["B"] || index(c, ENVIRON["B"] "/") == 1 }
      BEGIN { n = split(ENVIRON["R"], r, "\n"); for (i = 1; i <= n; i++) if (split(r[i], f, "\t") > 1) rec[f[1]] = f[2] }
      index($2, ENVIRON["P"]) == 1 && $1 != ENVIRON["W"] && !($1 in rec && rec[$1] == $2) && !own($3) {
        $2 = substr($2, length(ENVIRON["P"]) + 1) ENVIRON["S"] "lead"; $3 = "-" }
      { print }' <<< "${list}")"
    label="${prefix}$(project_label "${others}")"; rec="${label}"
    # A call cut off (within's 142) is no answer from herdr: nothing is recorded, so the next command
    # sends both renames again.
    rc=0; out="$(herdr workspace rename "${ws}" "${label}" 2>&1 > /dev/null < /dev/null)" || rc=$?
    (( rc != 142 )) || return 0
    if (( rc != 0 )); then
      rec=refused; why="herdr would not label the lead's workspace ${ws} ${label} (${out%%$'\n'*})"
    elif [[ -n "${HERDR_TAB_ID:-}" ]]; then
      rc=0; out="$(herdr tab rename "${HERDR_TAB_ID}" "${label}" 2>&1 > /dev/null < /dev/null)" || rc=$?
      (( rc != 142 )) || return 0
      (( rc == 0 )) || { note="tab refused"; why="herdr labelled the lead's workspace ${label} but would not label its tab ${HERDR_TAB_ID} (${out%%$'\n'*})"; }
    fi
    [[ -z "${why}" ]] || echo "swarm: ${why}; swarm.sh will not try again in this workspace until you delete ${LEAD_WORKSPACE}" >&2
    [[ -z "${note}" ]] || rec+=$'\t'"${note}"
  fi
  mkdir -p "${LEAD_DIR}" 2>/dev/null && tmp="$(mktemp "${LEAD_WORKSPACE}.XXXXXX" 2>/dev/null)" || return 0
  if {
    [[ ! -f "${LEAD_WORKSPACE}" ]] || P="${prefix}" L="${list}" W="${ws}" awk -F'\t' '
      BEGIN { n = split(ENVIRON["L"], l, "\n"); for (i = 1; i <= n; i++) if (split(l[i], f, "\t") > 1) cur[f[1]] = f[2] }
      $1 != ENVIRON["W"] && ($1 in cur) && (index($2, ENVIRON["P"]) != 1 || $2 == cur[$1])' "${LEAD_WORKSPACE}"
    printf '%s\t%s\n' "${ws}" "${rec}"
  } > "${tmp}" 2>/dev/null; then mv -f "${tmp}" "${LEAD_WORKSPACE}" 2>/dev/null || rm -f "${tmp}"
  else rm -f "${tmp}"; fi
}

# The heads pass and the lead queue's review items run the binary (cmd/swarm/lead_heads.go, the rules in
# internal/prqueue). Each function below is one of its entries under its bash name. wait --lead runs them
# in-process now, so open_story_prs, lead_bases and lead_exchange have no bash caller; they stay while
# tests/diff_run_test.sh reads open_story_prs' text.

# heads_green <pr-url>... — 0 when there is at least one PR and every one's head is green, 1 when one is
# not or a URL is not a PR, 2 when none is red but gh or ci_gate could not read one (the binary's
# _heads-green). With LEAD_FRESH set it reads every head's CI again, a cached one too. Each gh read, and
# each ci_gate head with all its reads, is cut off after LEAD_PRS_WAIT seconds and then counts as unread.
# Each green head goes to .swarm/lead/green.new.
heads_green() { binary_run _heads-green ${LEAD_FRESH:+--fresh} --wait "${LEAD_PRS_WAIT}" "$@"; }

LEAD_PRS_WAIT="${SWARM_LEAD_PRS_WAIT:-30}"   # seconds one gh read of the heads pass (open_story_prs, _lead-heads), or heads_green's ci_gate head with all its reads, may take before it counts as failed
LEAD_PRS_WARN_AFTER="${SWARM_LEAD_PRS_WARN_AFTER:-3}"   # heads passes in a row a repo's or a base's read fails before wait --lead warns
LEAD_REPOS=""                         # "<name> <owner/repo>" per repo this run resolved, so each costs one gh repo view a run
LEAD_PRS_FAILS=""                     # "<name> <n>": the heads passes in a row that could not read the repo's open PRs
LEAD_BASES="${LEAD_DIR}/bases"        # each base's head and its CI as the last heads pass read them (lead_bases), for the lead queue's main-red: lines
LEAD_BASE_OF=""                       # "<owner/repo> <base>" per repo this run resolved the base of (lead_bases)
LEAD_BASE_FAILS=""                    # "<what>\t<n>": the heads passes in a row that could not read a base (lead_bases)

# lead_exchange <var> <entry> <input> [arg]... — run the binary's <entry> (cmd/swarm/lead_bases.go) with
# [arg]..., handing it the run's memory and <input> on stdin: LEAD_REPOS, LEAD_PRS_FAILS, LEAD_BASE_OF and
# LEAD_BASE_FAILS, each after the one before by a 0x1e byte, then that byte and <input>, which the
# here-string ends with one newline. The entry prints its own output, then the memory, each value after a
# 0x1e byte. When it exits 0, this sets the four variables to the memory it printed and <var> to its own
# output, with builtins only, and returns 0. When it exits with another code after printing the memory (a
# _lead-nwo that found no owner/repo), this keeps the variables and returns that code. An answer with no
# memory at its end, as from an entry that failed or one cut short, keeps them too and returns 1. <var> is
# empty but on 0. It runs in the caller's shell, which keeps the memory across heads passes.
lead_exchange() {
  local s=$'\x1e' out rest rc=0 i v=()
  printf -v "$1" '%s' ""
  out="$(binary_run "$2" "${@:4}" <<< "${LEAD_REPOS}${s}${LEAD_PRS_FAILS}${s}${LEAD_BASE_OF}${s}${LEAD_BASE_FAILS}${s}$3")" || rc=$?
  # The memory is the last four values: the entry's own output may hold the byte (a gh answer can).
  for i in 3 2 1 0; do
    rest="${out%"${s}"*}"
    [[ "${rest}" != "${out}" ]] || return 1
    v[i]="${out##*"${s}"}"; out="${rest}"
  done
  (( rc == 0 )) || return "${rc}"
  LEAD_REPOS="${v[0]}"; LEAD_PRS_FAILS="${v[1]}"; LEAD_BASE_OF="${v[2]}"; LEAD_BASE_FAILS="${v[3]}"
  printf -v "$1" '%s' "${out}"
}

# open_story_prs — the heads pass's read of the open story PRs, for the PR lines to read each poll with no gh call
# (LEAD_PRS), through the binary's _open-story-prs (lead_exchange, internal/prqueue/repos.go) over the repos the
# stories name (stories_fm repo: its repo:, `.` for the project's own). Each repo, resolved once a run to its
# owner/name (prqueue's Nwo), prints `= <name> <owner/repo>`, then one `gh pr list` per owner/repo, each gh
# read bounded by LEAD_PRS_WAIT seconds: `+ <owner/repo> <slug> <PR URL> <head> <mergeable> <checks> <opened,
# epoch seconds>` per open story/* PR from the repo itself, never a fork's. <checks> is green when the rollup
# GitHub returns has at least one check run and every check run and status in it passed (success, skipped or
# neutral); a required check that never reported is not seen, and `swarm.sh merge` runs ci_gate's full rule. A
# repo whose read failed or timed out is `- <name>`; at LEAD_PRS_WARN_AFTER such passes in a row it warns once
# on stderr, saying who clears it. A repo with no clone or no origin has no PR to list and prints nothing. It
# fails, printing nothing, when the binary gives no answer, so the caller keeps LEAD_PRS as the last pass wrote
# it. It runs in the caller's shell, which keeps LEAD_REPOS and LEAD_PRS_FAILS across passes.
open_story_prs() {
  local rows
  lead_exchange rows _open-story-prs "$(stories_fm repo)" "${LEAD_PRS_WAIT}" "${LEAD_PRS_WARN_AFTER}" || return
  printf '%s' "${rows}"
}

# lead_bases — the heads pass's read of each base's CI, for the main-red: lines to read each poll with no gh call
# (LEAD_BASES), through the binary's _lead-bases (lead_exchange, internal/prqueue/bases.go) over red_mains'
# rows. It covers the base of the project's repo and of each repo LEAD_REPOS holds, which open_story_prs
# resolved earlier in the same pass, and the repo and base of each live red main. A repo's base is the first
# base_branches entry GitHub has, or its default branch with the list empty, resolved once a run (LEAD_BASE_OF).
# For each base it reads the head (within BASE_HEAD_WAIT) and that head's CI (ci_gate base, within
# BASE_CI_WAIT), and writes `<owner/repo> <base> <sha> <verdict> <epoch> [<red checks>]`: green, red, pending
# or unread, <epoch> when <sha> first read as <verdict>, and a red line's checks cut by ci_data. A line stands as
# last read when its head or CI cannot be read, its red head reads red or pending again, or its repo's base or
# name cannot be told; a green head is read again for two hours, then once the base moves. Each failed read
# counts towards a warning on stderr at LEAD_PRS_WARN_AFTER passes in a row (LEAD_BASE_FAILS). On a concluded
# head of a base red_mains holds, it runs clear_red_main, as reconcile's clear of its green mains does. It prints nothing on
# stdout, and when the binary gives no answer it fails with LEAD_BASES and the memory as they were.
lead_bases() {
  # shellcheck disable=SC2034 # lead_exchange sets it by name, and lead_bases reads none of its output
  local none
  lead_exchange none _lead-bases "$(red_mains)" "${LEAD_PRS_WAIT}" "${LEAD_PRS_WARN_AFTER}" "${BASE_HEAD_WAIT}" "${BASE_CI_WAIT}" "${LEAD_BASES}"
}

# Stacked children: what a parent's merge sends the stories stacked on it.
# RESTACK_DIR holds one file per child a parent's merge reached (restack_children), a line per merge:
# `<parent> <parent PR URL> <child PR URL> <child's head> <told|lead|pushed> <epoch written>`. A merge already
# in the file is not handled again. A `lead` line is wait --lead's restack: line until the restack: lines see the
# child's PR on a new head and appends a `pushed` line for that parent PR.
RESTACK_DIR="${PROJECT_DIR}/.swarm/restack"

# stacked_pr <child> <repo-dir> <parent PR URL>... — `<PR URL> <head> <parent PR URL>` for the child's open
# PR on story/<child> from the repo itself, never a fork's, when a line of its body says `Merge after` one of
# the parent's PR URLs, matched as a whole word (backticks, brackets, commas and a closing full stop around it
# dropped); nothing when no PR says so. Fails when the repo has no origin or gh cannot list the PRs.
stacked_pr() {
  local child="$1" src="$2" origin prs
  shift 2
  origin="$(git -C "${src}" remote get-url origin 2>/dev/null)" || return 1
  prs="$(gh pr list -R "${origin}" --head "story/${child}" --state open --json url,body,headRefOid,isCrossRepository </dev/null 2>/dev/null)" || return 1
  python3 -I -c '
import json, sys
want = set(sys.argv[1:])
prs = json.load(sys.stdin)
for p in prs if isinstance(prs, list) else []:
    # A fork PR whose branch is named story/<child> does not belong to the story.
    if p.get("isCrossRepository"):
        continue
    for line in (p.get("body") or "").splitlines():
        i = line.find("Merge after")
        if i < 0:
            continue
        for w in line[i + len("Merge after"):].replace(",", " ").split():
            w = w.strip("`\"()[]<>.;:*")
            if w in want:
                print(p["url"], p["headRefOid"], w)
                sys.exit(0)
' "$@" <<< "${prs}"
}

# restack_nudge <child> <parent> <parent PR URL> <child PR URL> <base> — the nudge a stacked child's builder
# gets once its parent merged: pull its branch, fetch and merge origin/<base> in, keep its own changes,
# build and vet the Go in a repo with a go.mod, push. The binary's _stack-text restack
# (cmd/swarm/stack_text.go, internal/stacktext) writes it. In a subshell, so a binary that cannot run
# fails only this call, and restack_children says the nudge could not be written.
restack_nudge() { ( binary_run _stack-text restack "$@" ); }

# restack_children <parent> <parent PR URL>... — once reconcile has seen every PR of the story <parent>
# merged: each story on the board, ready, blocked or in review, whose depends_on names <parent> and whose
# open PR says `Merge after` one of those URLs (stacked_pr) is restacked once per merge. With its builder
# open, the parent's story/<parent> goes in the child's .swarm/stack/<child> when it has one (`_stack-allow
# add`, which the guard reads; a failed write says so), and the builder is told restack_nudge's text as a nudge (tell_agent: the binary's _tell, in a background
# subshell, so a refusal fails only that tell). Only a tell that went or was queued counts. With no builder open, a base that cannot be read (base_for), or a tell that failed or
# was replaced, the child gets a `lead` line in RESTACK_DIR, which wait --lead prints as restack:. Each
# one prints what it did, and a PR it could not read says so: the child's Stacked line in swarm.sh
# status still names what to do. Those stories' story_deps are read in one start of the binary; when
# that read fails (list_lines) it says no child was told, and tells none.
restack_children() {
  local parent="$1" f child src row url head purl base nudge out how why told rc i kids=() kdeps=()
  shift
  [[ $# -gt 0 ]] || return 0
  while IFS= read -r f; do
    child="$(basename "${f}" .md)"
    [[ "${child}" != "${parent}" && "${child}" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || continue
    case "$(fm "${f}" status)" in ready|blocked|review) kids+=("${f}") ;; esac
  done < <(board stories)
  [[ ${#kids[@]} -gt 0 ]] || return 0
  if ! list_lines story_deps "${kids[@]}"; then
    echo "restack: could not read which stories depend on ${parent}, so none was told that it merged; each one's Stacked line in swarm.sh status says what to do"
    return 0
  fi
  kdeps=("${LIST_LINES[@]}")
  for i in "${!kids[@]}"; do
    f="${kids[i]}"; child="$(basename "${f}" .md)"
    [[ " ${kdeps[i]-} " == *" ${parent} "* ]] || continue
    src="$(repo_dir "$(fm "${f}" repo)")" || continue
    if ! row="$(stacked_pr "${child}" "${src}" "$@")"; then
      echo "restack: could not read ${child}'s open PR, so it was not told that ${parent} merged; its Stacked line in swarm.sh status says what to do"
      continue
    fi
    [[ -n "${row}" ]] || continue
    read -r url head purl <<< "${row}"
    ! awk -v u="${purl}" '$2 == u { f = 1 } END { exit !f }' "${RESTACK_DIR}/${child}" 2>/dev/null || continue
    mkdir -p "${RESTACK_DIR}" || { echo "restack: cannot create ${RESTACK_DIR}, so ${child} was not restacked"; continue; }
    how=lead; why=""
    nudge="${RESTACK_DIR}/${child}.nudge.md"; told="${RESTACK_DIR}/${child}.tell.out"
    if [[ "$(builder_state "${child}")" != open ]]; then
      why="has no builder to tell"
    elif ! base="$(base_for "${src}" 2>/dev/null)"; then
      why="has a builder, but its base could not be read, so it was not told"
    elif ! restack_nudge "${child}" "${parent}" "${purl}" "${url}" "${base}" > "${nudge}"; then
      why="has a builder, but ${nudge} could not be written, so it was not told"
    else
      # Beside the nudge, the parent's branch goes in the child's .swarm/stack/<child>, which the guard
      # (hooks/merge-guard.sh) reads: a merge of it is the builder's to make once the nudge names its parent.
      # A child with no record, a build from before the guard, is left with none.
      ( binary_run _stack-allow add "${child}" "story/${parent}" ) > /dev/null 2>&1 \
        || echo "restack: could not record story/${parent} in .swarm/stack/${child}, so the guard refuses ${child}'s builder a merge of it"
      # In the background, as reconcile clears its green mains, its output kept for the line it ends on.
      ( set -e; tell_agent "${child}" nudge "${nudge}" ) > "${told}" 2>&1 &
      rc=0; wait $! || rc=$?
      out="$(awk 'NF { l = $0 } END { print l }' "${told}" 2>/dev/null)" || out=""; rm -f "${told}"
      # The tell also ends 0 on `replaced: ...; not sent`, a tell that never went: only told and queued count.
      if (( rc == 0 )) && [[ "${out}" == "told "* || "${out}" == "queued: "* ]]; then
        how=told; echo "restacked: ${child} ${url} (parent ${parent} merged): ${out}"
      else
        why="has a builder, but it was not told (${out:-exit ${rc}})"
      fi
    fi
    printf '%s %s %s %s %s %s\n' "${parent}" "${purl}" "${url}" "${head}" "${how}" "$(date +%s)" >> "${RESTACK_DIR}/${child}" \
      || echo "restack: cannot write ${RESTACK_DIR}/${child}, so ${child} may be restacked again"
    [[ -z "${why}" ]] || echo "restack: ${child} ${url} (parent ${parent} merged) ${why}, so wait --lead lists it"
  done
}

# lead_bridge_reads <kind> [arg...] — the _lead-reads arm: the reads the lead's PR and agent lines make
# of bash functions that other epics port, answered for the binary in one bash start, one
# `<key><TAB><value>` record a line (cmd/swarm/lead_reads.go reads them). Kinds:
#   holds                     `hold <PR URL> <what>` for each line protected_holds prints.
#   dropped-what <entry>...   `dropped-what <exit>` for each entry: dropped_lines_what's exit, 0 for a
#                             dropped-lines entry and 1 for any other.
#   review-pass <slug> <head>...  `review-pass <slug> <head> <exit>` for each pair: review_pass's exit, 0
#                             for a pass.
#   conductor <slug>...       `conductor <slug> <name>` for each slug: story_conductor's name.
#   label-record <label> <file>...  `label-record <file> <exit>` for each file: label_record's exit, 0
#                             when the record is the label's own or its numbered overflow's.
#   red-checks                `red-checks <checks>` for each line of stdin: red_names_only, then ci_data.
#   ci-data                   `ci-data <line>` for each line of stdin, through ci_data.
#   clear-red <key> <head> <why>  `clear-red <exit>`: clear_red_main's exit. It takes the fix-main lock and
#                             logs main-green itself; its output is dropped, as the heads pass drops it.
#   claude-agents <seconds>   `claude-agents <line>` for each line `claude agents --json` prints, read
#                             within <seconds> (the stuck: lines' read, cmd/swarm/lead_stuck.go).
#   process-info <pane> <seconds>  `process-info <line>` for each line `herdr pane process-info --pane
#                             <pane>` prints, read within <seconds> (the stuck: lines' test-run read).
#   builder-model <slug>...   `builder-model <slug> <model>` for each slug: builder_model's model, empty
#                             with no builder on record.
#   build-exists <repo dir> <slug>...  `build-exists <slug> <exit>` for each slug: build_exists' exit, 0
#                             while the story's worktree, branch or origin's branch is there.
#   manual-slug <agent>...    `manual-slug <agent> <slug> <exit>` for each agent: manual_slug's slug, or -
#                             for none, and is_builder's exit, 0 for a builder.
#   pr-held <PR URL>...       `pr-held <PR URL> <why>` for each URL: pr_held's why, or - for none; a PR
#                             a story that cannot be read lists gets prs_held's fail-closed why.
# A read that fails (protected_holds, story_conductor, claude agents, herdr's process info) or hangs past
# its bound dies naming it, so the binary never takes an empty answer for a failed one. It writes
# nothing but what clear-red writes. Dies on an unknown kind or a wrong count of arguments.
lead_bridge_reads() {
  local kind="${1:-}" line rc s m
  shift || true
  case "${kind}" in
    holds)
      [[ $# -eq 0 ]] || die "_lead-reads holds: takes no arguments"
      line="$(protected_holds)" || die "_lead-reads holds: protected_holds failed"
      while IFS= read -r s; do [[ -z "${s}" ]] || printf 'hold\t%s\n' "${s}"; done <<< "${line}" ;;
    dropped-what)
      for s in "$@"; do rc=0; dropped_lines_what "${s}" || rc=$?; printf 'dropped-what\t%s\n' "${rc}"; done ;;
    review-pass)
      (( $# % 2 == 0 )) || die "_lead-reads review-pass: takes <slug> <head> pairs, not $# words"
      while [[ $# -gt 0 ]]; do
        rc=0; review_pass "$1" "$2" || rc=$?
        printf 'review-pass\t%s\t%s\t%s\n' "$1" "$2" "${rc}"
        shift 2
      done ;;
    conductor)
      for s in "$@"; do
        line="$(story_conductor "${s}")" || die "_lead-reads conductor: story_conductor ${s} failed"
        printf 'conductor\t%s\t%s\n' "${s}" "${line}"
      done ;;
    label-record)
      [[ $# -gt 0 ]] || die "_lead-reads label-record: takes <label> <file>..."
      s="$1"; shift
      for line in "$@"; do rc=0; label_record "${line}" "${s}" || rc=$?; printf 'label-record\t%s\t%s\n' "${line}" "${rc}"; done ;;
    red-checks|ci-data)
      [[ $# -eq 0 ]] || die "_lead-reads ${kind}: reads its lines on stdin and takes no arguments"
      while IFS= read -r line || [[ -n "${line}" ]]; do
        if [[ "${kind}" == red-checks ]]; then s="$(red_names_only "${line}" | ci_data)"; else s="$(ci_data <<< "${line}")"; fi
        printf '%s\t%s\n' "${kind}" "${s}"
      done ;;
    clear-red)
      [[ $# -eq 3 ]] || die "_lead-reads clear-red: takes <key> <head> <why>"
      rc=0; clear_red_main "$1" "$2" "$3" </dev/null >/dev/null 2>&1 || rc=$?
      printf 'clear-red\t%s\n' "${rc}" ;;
    claude-agents)
      [[ $# -eq 1 && "$1" =~ ^[0-9]+$ ]] || die "_lead-reads claude-agents: takes <seconds>, a whole number"
      lead_bridge_text claude-agents "$1" claude agents --json ;;
    process-info)
      [[ $# -eq 2 && -n "$1" && "$2" =~ ^[0-9]+$ ]] || die "_lead-reads process-info: takes <pane> <seconds>, a whole number"
      lead_bridge_text process-info "$2" herdr pane process-info --pane "$1" ;;
    builder-model)
      for s in "$@"; do printf 'builder-model\t%s\t%s\n' "${s}" "$(builder_model "${s}")"; done ;;
    build-exists)
      [[ $# -gt 0 ]] || die "_lead-reads build-exists: takes <repo dir> <slug>..."
      line="$1"; shift
      for s in "$@"; do rc=0; build_exists "${line}" "${s}" || rc=$?; printf 'build-exists\t%s\t%s\n' "${s}" "${rc}"; done ;;
    manual-slug)
      for s in "$@"; do
        m="$(manual_slug "${s}")"; rc=0; is_builder "${s}" || rc=$?
        printf 'manual-slug\t%s\t%s\t%s\n' "${s}" "${m:--}" "${rc}"
      done ;;
    pr-held)
      [[ $# -gt 0 ]] || return 0
      # One prs_held for every URL, so one money_walk reads their stories; the x keeps its last empty line.
      line="$(prs_held - "$@"; echo x)"; line="${line%x}"
      for s in "$@"; do
        [[ "${line}" == *$'\n'* ]] || die "_lead-reads pr-held: prs_held gave no line for ${s}"
        m="${line%%$'\n'*}"; line="${line#*$'\n'}"
        printf 'pr-held\t%s\t%s\n' "${s}" "${m:--}"
      done ;;
    *) die "_lead-reads: takes holds, dropped-what <entry>..., review-pass <slug> <head>..., conductor <slug>..., label-record <label> <file>..., red-checks, ci-data, clear-red <key> <head> <why>, claude-agents <seconds>, process-info <pane> <seconds>, builder-model <slug>..., build-exists <repo dir> <slug>..., upgrade, manual-slug <agent>... or pr-held <PR URL>..., not '${kind}'" ;;
  esac
}

# lead_bridge_text <kind> <seconds> <command>... — for lead_bridge_reads: `<kind> <line>` for each line
# the command prints, run within <seconds> with no stdin and its stderr dropped. A command that fails, or
# that runs past <seconds> (within's 142), dies naming it, printing no record.
lead_bridge_text() {
  local kind="$1" secs="$2" out rc=0 l
  shift 2
  out="$(within "${secs}" "$@" </dev/null 2>/dev/null)" || rc=$?
  [[ ${rc} -ne 142 ]] || die "_lead-reads ${kind}: $* gave no answer within ${secs} s"
  [[ ${rc} -eq 0 ]] || die "_lead-reads ${kind}: $* exited ${rc}"
  [[ -z "${out}" ]] || while IFS= read -r l; do printf '%s\t%s\n' "${kind}" "${l}"; done <<< "${out}"
}

# manual_slug <agent> — the story of a ready story's builder, the one full name its cut agent name maps
# to (cut_record, none when two share it); nothing for any other agent.
manual_slug() {
  local slug
  is_builder "$1" || return 0
  slug="$(cut_record "$1")" || return 0
  [[ -f "${BOARD}/stories/${slug}.md" && "$(fm "${BOARD}/stories/${slug}.md" status)" == ready ]] && echo "${slug}"
  return 0
}
# LEAD_MANUAL: one file per ready story's builder whose pane wait --lead last read in manual mode, named
# for the agent and holding the session agents.tsv's newest line for it records. .swarm/lead/stuck
# cannot carry it: each poll rebuilds that from the agents herdr lists, so it loses the builder once
# its pane is closed, before the restart its manual exit names. _prompt-lines writes it with the manual
# line and drops it once a read finds the agent's pane out of manual mode; swarm.sh restart
# starts a marked builder in a fresh session (internal/restart's ManualMarked), since a resumed one
# comes back in manual mode, and drops the mark. binary_run hands it to the binary.
LEAD_MANUAL="${LEAD_DIR}/manual"

# LEAD_RESUME: wait --lead's resumes of agents whose turn the machine's sleep cut off (wait_lead_resume),
# one set of files an agent: <agent>.md, the text its tell sends; <agent>.out, that tell's output;
# <agent>.pid, its pid, the stop it resumes and the pane read's sleep_sum; and <agent>.lock, held
# while a resume is started.
LEAD_RESUME="${LEAD_DIR}/resume"
# SLEEP_RESUME_MSG: what wait_lead_resume tells the agent.
SLEEP_RESUME_MSG="wait --lead: the machine this swarm runs on went to sleep mid-response, which cut your last turn off, so what it printed may be incomplete. Before you repeat any step, check again the state you were acting on (the files, the branch, the PR and its checks), then carry on from where you stopped."
# OUTAGE_RESUME_MSG: what it tells an agent whose turn ended on a network error (the outage kind).
OUTAGE_RESUME_MSG="wait --lead: your last turn ended on a network error, as the machine this swarm runs on could not reach the API; it answers again now. Before you repeat any step, check again the state you were acting on (the files, the branch, the PR and its checks), then carry on from where you stopped."
# wait_lead_resume <agent> <stop> <sum> [<kind>] — _prompt-lines' resume of <agent>, whose turn ended on Claude
# Code's "API Error: Your computer went to sleep mid-response" (its sleep kind), or on a network error
# once the network answers (<kind> outage), <stop> the time of its
# newest own work (its .swarm/lead/stuck key past the status) and <sum> the pane read's sleep_sum: write
# SLEEP_RESUME_MSG (OUTAGE_RESUME_MSG for an outage) and the time to LEAD_RESUME/<agent>.md and run
# `swarm.sh tell <agent> resume` with it, detached in a session of its own, so the poll never
# waits on it. The tell logs its own tell:resume line. Under <agent>'s lock (mkdir, tried once), as two
# polls overlap while a new wait --lead takes over: while the last such tell still runs (its pid alive),
# it starts none, and succeeds only when that tell was for <stop>. One that has ended succeeds too, starting
# none, when it was for <stop> and the same stop (same_sleep): a poll that overlapped it read the same
# stop. A new stop after a resume ends the turn that resume's prompt began, so its sum differs even when
# that turn wrote no own work. False, starting nothing, when the lock
# is held, a tell for an earlier stop still runs, or the file cannot be written: the lead's line then
# names the tell to run.
wait_lead_resume() {
  local f="${LEAD_RESUME}/$1" lock="${LEAD_RESUME}/$1.lock" pid="" stop="" psum="" rc=1 msg="${SLEEP_RESUME_MSG}"
  [[ "${4:-}" != outage ]] || msg="${OUTAGE_RESUME_MSG}"
  mkdir -p "${LEAD_RESUME}" 2>/dev/null || return 1
  perl -e 'mkdir shift or exit 1' "${lock}" 2>/dev/null || return 1
  read -r pid stop psum 2>/dev/null < "${f}.pid" || { pid=""; stop=""; psum=""; }
  if [[ "${pid}" =~ ^[0-9]+$ ]] && kill -0 "${pid}" 2>/dev/null; then [[ "${stop}" != "$2" ]] || rc=0
  elif [[ "${pid}" =~ ^[0-9]+$ && "${stop}" == "$2" ]] && same_sleep "${psum}" "$3"; then rc=0
  elif printf '%s (%s)\n' "${msg}" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "${f}.md" 2>/dev/null; then
    SWARM_PROJECT="${PROJECT_DIR}" nohup python3 -I -c 'import os, sys; os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
      "${BASH}" "${SWARM_HOME}/bin/swarm.sh" tell "$1" resume "${f}.md" </dev/null > "${f}.out" 2>&1 &
    echo "$! $2 $3" > "${f}.pid" 2>/dev/null || true
    rc=0
  fi
  rmdir "${lock}" 2>/dev/null || true
  return "${rc}"
}
# sleep_sum <file> <pane> — the sleep stop a pane read shows, as <pane>/<stop_id>: stop_id's checksums of
# the turn, from the last prompt above the stop (pane_stop) to the stop, and of the stop's line. Neither
# the input box and footer under it, whose text changes with no new turn, nor lines that scroll off above
# that prompt count. A stop in a new pane (the agent started again) is a new one, and so is one after a
# resume, whose prompt starts a new turn and carries the resume's time. Fails, printing nothing, when the
# read shows no stop.
sleep_sum() {
  local n k p line
  IFS=$'\t' read -r n k p line <<< "$(pane_stop < "$1" 2>/dev/null)" || return 1
  [[ "${n}" =~ ^[1-9][0-9]*$ && "${p}" =~ ^[0-9]+$ ]] || return 1
  printf '%s/%s\n' "$2" "$(stop_id "$(cat "$1")" "${n}" "${p}" "${line}")"
}
# same_sleep <recorded> <current> — true when two sleep_sum values name the same stop, as pane_check
# tells one stop from the next: the same pane, and the same turn or, with no prompt in either read (its
# turn is -, the window scrolled), the same stop line. True when either is empty: a sum that could not
# be read is no sign of a new stop.
same_sleep() {
  [[ -n "$1" && -n "$2" ]] || return 0
  local rpane="${1%%/*}" cpane="${2%%/*}" rturn rline cturn cline
  rturn="${1#*/}"; rline="${rturn#*/}"; rturn="${rturn%%/*}"
  cturn="${2#*/}"; cline="${cturn#*/}"; cturn="${cturn%%/*}"
  [[ "${rpane}" == "${cpane}" ]] || return 1
  if [[ "${cturn}" != - && "${rturn}" != - ]]; then [[ "${cturn}" == "${rturn}" ]]; else [[ "${cline}" == "${rline}" ]]; fi
}
# wait_lead_resumed <agent> <stop> <sum> — 0 when wait_lead_resume's last tell to <agent> was for
# <stop> and the same stop as <sum> (same_sleep); 2 when it was for <stop> but another stop; else 1.
wait_lead_resumed() {
  local pid="" stop="" psum=""
  read -r pid stop psum 2>/dev/null < "${LEAD_RESUME}/$1.pid" || return 1
  [[ "${pid}" =~ ^[0-9]+$ && "${stop}" == "$2" ]] || return 1
  same_sleep "${psum}" "$3" || return 2
}
# wait_lead_resume_outcome <agent> — once wait_lead_resume's last tell to <agent> has ended (its pid gone),
# print what its output says of the resume: nothing when it sent or queued it (tell's `told <agent>`, a
# `queued:` line the queue sends, a `replaced:` line for a newer tell of its kind, or deliver_prompt's
# warning that herdr sent it); unsure when it failed after herdr may have sent it (sent_note's "herdr sent
# it the brief" or "herdr's reply to the brief could not be read", or "may or may not have the brief");
# failed for any other end, which sent nothing. Nothing while it runs, or with no pid on record.
wait_lead_resume_outcome() {
  local f="${LEAD_RESUME}/$1" pid=""
  read -r pid _ 2>/dev/null < "${f}.pid" || return 0
  [[ "${pid}" =~ ^[0-9]+$ ]] || return 0
  ! kill -0 "${pid}" 2>/dev/null || return 0
  if grep -qxF "told $1" "${f}.out" 2>/dev/null || grep -qE "^(queued|replaced|warning): " "${f}.out" 2>/dev/null; then return 0; fi
  if grep -qE "herdr sent it the brief|herdr's reply to the brief could not be read|may or may not have the brief" "${f}.out" 2>/dev/null; then echo unsure
  else echo failed; fi
}
# lead_sleep_exit <agent> <stop> <read file> <pane> <new> <last kind> <kind> — _prompt-lines' exit for
# <agent>'s sleep or outage stop (<kind>) in <pane>, <stop> the time of its newest own work, <read file>
# the pane read it was found in, <new> 1 when the stop is new to the lead's queue (else 0) and <last kind>
# the kind its last record had. Prints `<new> <exit>`: <new> 1 when the stop is new, now also when a resume
# is on record for this own-work time but another stop (a resumed turn that hit the error again before any
# work of its own), and <exit> the line's exit.
# Resumed once per stop: one with no resume on record for it (wait_lead_resumed: the same own-work time
# and the same pane and stop, sleep_sum; a new stop after a resume ends a turn that resume started, and a
# stop a running wait hid has none) is resumed now (wait_lead_resume). The line is rebuilt from that record
# each poll, so for the same stop it reads the same and wakes the lead once; once the resume's tell has
# ended without saying it sent it (wait_lead_resume_outcome), it names the tell, or, when herdr may have
# sent it, the pane read.
lead_sleep_exit() {
  local name="$1" stop="$2" readf="$3" pane="$4" new="" lkind="$6" kind="$7" sum had rc out
  [[ "$5" != 1 ]] || new=1
  sum="$(sleep_sum "${readf}" "${pane}")" || sum=""
  had=""; rc=0; [[ -n "${new}" || "${lkind}" != "${kind}" ]] || wait_lead_resumed "${name}" "${stop}" "${sum}" || rc=$?
  if [[ -z "${new}" && "${lkind}" == "${kind}" ]]; then [[ ${rc} -ne 0 ]] || had=1; [[ ${rc} -ne 2 ]] || new=1; fi
  if [[ -n "${had}" ]] && [[ "$(wait_lead_resume_outcome "${name}")" == failed ]]; then
    out="swarm.sh tell ${name} resume <file>, since wait --lead's resume did not go (${LEAD_RESUME}/${name}.out)"
  elif [[ -n "${had}" ]] && [[ "$(wait_lead_resume_outcome "${name}")" == unsure ]]; then
    out="herdr agent read ${name}, then swarm.sh tell ${name} resume <file> only if it is still on the ${kind} stop, since wait --lead's resume may have reached it (${LEAD_RESUME}/${name}.out)"
  elif [[ -n "${had}" ]] || wait_lead_resume "${name}" "${stop}" "${sum}" "${kind}"; then out="none, wait --lead resumed it (swarm.sh tell ${name} resume <file>)"
  else out="swarm.sh tell ${name} resume <file>, which wait --lead could not start"; fi
  printf '%s %s\n' "${new:-0}" "${out}"
}
# lead_bridge_starts <kind> [arg...] — the _lead-starts arm: the start the lead's poll makes that stays in
# bash, the resume of an agent whose turn a sleep or outage stop cut off, which the binary's wiring
# leaves to bash with the rest of _prompt-lines' bridge reads. It answers the binary in one bash start,
# with one `<kind><TAB><value>` record (cmd/swarm/lead_starts.go reads it). Its one kind:
#   sleep-exit <agent> <stop> <read file> <pane> <new> <last kind> <kind>  `sleep-exit <new> <exit>`: what
#                             lead_sleep_exit prints, its two fields parted by a tab.
# A resume's tell logs its tell:resume line, as in the poll; the arm logs no line of its own
# (bin/readonly/_lead-starts). Dies on an unknown kind or a wrong count of arguments.
lead_bridge_starts() {
  local kind="${1:-}" line
  shift || true
  case "${kind}" in
    sleep-exit)
      [[ $# -eq 7 ]] || die "_lead-starts sleep-exit: takes <agent> <stop> <read file> <pane> <new> <last kind> <kind>, got $#"
      line="$(lead_sleep_exit "$@")"
      printf 'sleep-exit\t%s\t%s\n' "${line%% *}" "${line#* }" ;;
    *) die "_lead-starts: takes sleep-exit <agent> <stop> <read file> <pane> <new> <last kind> <kind>, not '${kind}'" ;;
  esac
}

# LEAD_AGENTS: a `herdr agent list` this shell has read, for no_agent_lines and builder_state; LEAD_AGENTS_OK
# is set when herdr answered, and LEAD_AGENTS_READ once the list is read. _next-reads (next_bridge_reads)
# sets them from the list the binary hands it.
LEAD_AGENTS=""; LEAD_AGENTS_OK=""
# shellcheck disable=SC2034 # board.sh's builder_state reads it
LEAD_AGENTS_READ=""

# NO_AGENT_STARTS: the commands whose ok line starts an agent on a story, and whose failed line is a start
# that failed. NO_AGENT_ASKS: the commands that, while one runs for a slug, may start or answer its agent
# (a tell pending). Each answers with its own events.tsv line, written when it exits, but _note-wake: a
# note's later wake, which a tell starts detached and main does not log, so _resend-busy still sees it
# pending. The binary reads NO_AGENT_STARTS from its frame, and no_agent_lines hands it NO_AGENT_ASKS.
# shellcheck disable=SC2034 # binary_run hands it to the binary as SWARMDEV_NO_AGENT_STARTS
NO_AGENT_STARTS="story escalate agent step-up _step-up restart review-agent"
NO_AGENT_ASKS="tell story review-agent step-up _step-up restart agent _note-wake"

# pr_words <prs value> — sets PR_WORDS to a prs: value's URLs, space-separated and spelled as the value
# spells them: the binary's _pr-words entry (cmd/swarm/pr_words.go, internal/storyprs' Words) splits it. A
# run that fails exits, so a value it could not split is never one with no PR.
PR_WORDS=""
pr_words() { PR_WORDS="$(binary_run _pr-words <<< "$1")" || exit 1; }

# story_prs <story-file> — its prs: URLs, space-separated (pr_words).
story_prs() { pr_words "$(fm "$1" prs)"; printf '%s' "${PR_WORDS}"; }

# stories_fm <key>... — one line per story on the board, read in one pass: its slug, then each key's
# value, separated by \x1f (not a tab: read merges empty fields between tabs). A value is fm's: the
# state file's (BOARD_STATE_DIR) unless the front matter changed from its <key>@base: line, else the
# front matter's first <key>: line. A story file or state file that is there but unreadable when the
# board is listed is named on stderr, its story left out, and stories_fm fails. awk then opens each
# file itself (getline) and takes one it cannot open as gone since the list, saying nothing: a story
# file a merge deleted is left out, and a state file gone (emptied or dropped) is read as none. One
# made unreadable in that gap is left out too, and the next call's check names it (a wait --lead poll
# calls stories_fm more than once).
stories_fm() {
  local f s files=() n=0 rc=0
  for f in "${BOARD}"/stories/*.md; do
    [[ -e "${f}" && "${f##*/}" != README.md ]] || continue
    s="${f##*/}"; s="${BOARD_STATE_DIR}/stories/${s%.md}"
    [[ -r "${f}" ]] || { [[ ! -e "${f}" ]] || { echo "swarm: cannot read ${f}" >&2; rc=1; }; continue; }
    [[ ! -f "${s}" || -r "${s}" ]] || { echo "swarm: cannot read ${s}" >&2; rc=1; continue; }
    files+=("${f}"); n=$((n + 1))
    [[ ! -f "${s}" ]] || files+=("${s}")
  done
  [[ ${n} -gt 0 ]] || return "${rc}"
  awk -v keys="$*" -v sdir="${BOARD_STATE_DIR}/stories/" '
    function val(l, k) { l = substr(l, length(k) + 1); sub(/^ +/, "", l); sub(/\r$/, "", l); return l }
    function flush(   i, k, v, line) {
      if (slug == "") return
      line = slug
      for (i = 1; i <= nk; i++) { k = K[i]; v = ((k in st) && (!(k in base) || base[k] == own[k])) ? st[k] : own[k]; line = line "\x1f" v }
      print line
    }
    BEGIN {
      nk = split(keys, K, " ")
      for (a = 1; a < ARGC; a++) {
        # Read here alone: POSIX lets an awk whose BEGIN calls getline read ARGV after it.
        f = ARGV[a]; delete ARGV[a]
        if (index(f, sdir) == 1) {
          while (slug != "" && (getline l < f) > 0)
            for (i = 1; i <= nk; i++) {
              if (!(K[i] in st) && index(l, K[i] ":") == 1) st[K[i]] = val(l, K[i] ":")
              if (!(K[i] in base) && index(l, K[i] "@base:") == 1) base[K[i]] = val(l, K[i] "@base:")
            }
          close(f); continue
        }
        flush(); slug = f; sub(/.*\//, "", slug); sub(/\.md$/, "", slug)
        n = 0; got = 0; split("", own); split("", st); split("", base)
        while ((r = (getline l < f)) > 0) {
          got = 1
          if (l == "---") n++
          else if (n == 1) for (i = 1; i <= nk; i++) if (!(K[i] in own) && index(l, K[i] ":") == 1) own[K[i]] = val(l, K[i] ":")
        }
        close(f)
        # Gone since the list, or empty (no line, as before): left out.
        if (r < 0 || !got) slug = ""
      }
      flush()
    }' "${files[@]}" || return
  return "${rc}"
}

# no_agent_granted <slug> — true when the agreed HLD over the story grants merge: the binary's
# _no-agent-granted (cmd/swarm/no_agent.go), over the item-grants reader granted_merge runs. Under
# merge = human the lead, not the user, merges its PR once it is reviewed, so a review agent gone
# leaves it unreviewed with no one to act. A grants: that cannot be read grants nothing.
no_agent_granted() { binary_run _no-agent-granted "$1"; }

# granted_merge <slug>... — each of these stories whose agreed HLD (item_hld) grants merge
# (hld_grants), one slug a line in their order: the binary's _reader item-grants, started once for
# them all, so a loop over stories asks it once. Board files only, no gh; a grants: that cannot be
# read grants nothing, and so does a binary that cannot run.
granted_merge() {
  local s g i=0 slugs=() files=()
  for s in "$@"; do slugs+=("${s}"); files+=("${BOARD}/stories/${s}.md"); done
  [[ ${#files[@]} -gt 0 ]] || return 0
  while IFS= read -r g && [[ ${i} -lt ${#slugs[@]} ]]; do
    [[ " ${g} " != *" merge "* ]] || echo "${slugs[i]}"
    i=$((i + 1))
  done < <(binary_run _reader item-grants "${files[@]}" 2> /dev/null)
}

# no_agent_lines [record] — `no-agent: <slug>, exit: <exit>` (internal/noagent's Exit) for each started story that
# no agent works on and that is not the user's to move: status ready, or review under merge = agent;
# of a kind an agent builds, so never kind: lead, held or escalated; not kept: or costs: money
# (waiting_on_user hands those to the user); with a build record (an ok builder start no close ended,
# or, for a slug with a start line, its worktree, story/<slug> or origin/story/<slug>, build_exists); not in the
# scope of an upgrade running here (upgrade_holder), which stops and restarts agents; no pane this
# project opened (own_panes) listed under its builder's or review-<slug>'s name; no tell pending and no
# wait-pr or merge on its PR in ps; and, for a ready story, no .swarm/briefs/<slug>.step-up
# marker. It prints one only when an event in events.tsv explains the agent's absence; with record
# set, a story with none gets a `no-agent <slug>` events.tsv line, so the next poll prints it, and
# its no-review: line may start a review agent again (leadstart's Restart, for a start cut short). A hold
# line answers the alert until a new event: the next poll writes one. A ready story with a .step-up
# marker gets `step-up failed: <slug>, exit: swarm.sh step-up --resume <slug>` instead, unless its
# step-up still runs (the pid its marker names), or a pane is listed under its builder's name while the
# marker does not say the old builder was closed (its `closed` line). Each story with a build record,
# whether its builder is listed or not, also gets `no-review: <slug> <pr>, exit: swarm.sh review-agent
# <slug> <pr>, or the fallback reviewer` when its review agent never started or started and went: a
# build a close cleared has no PR to review.
# Under merge = human, a story in review whose HLD grants merge (no_agent_granted's read, made once for
# every such story, after the cheaper checks) gets that no-review: line only once its builder's build ended (an ok
# close after its newest start): its builder's close after the handover (swarm.sh review, then close)
# is the normal path, and the lead's merge: item covers the PR. A builder started again since, to fix
# a later review's findings, and gone with no close still gets its no-agent: line.
# The binary's _no-agent-lines entry prints them (cmd/swarm/no_agent.go; the rules are internal/noagent's
# lines.go), with the herdr list its caller read (LEAD_AGENTS, _next-reads' list) on stdin and
# LEAD_AGENTS_OK, own_panes, NO_AGENT_ASKS and STARTS_PER_REVIEW as arguments. It reads the board, events.tsv
# and one ps itself, upgrade_holder in-process (internal/pidlock's UpgradeHolder), and under record restarts
# a review agent whose start was cut short in-process too (internal/leadstart's Restart). It asks bash only for
# builder_model and review_pass (_lead-reads), each only when a line needs it. No gh. A caller that holds herdr's list
# (no_agent_from) hands it in instead, in LEAD_AGENTS and LEAD_AGENTS_OK with LEAD_AGENTS_READ set, so it
# runs from outside a herdr pane too. Prints nothing and returns 2 when it could not check: no herdr list
# (outside a pane, unless a caller handed it one), or herdr's list, its JSON, ps or one of those bash reads
# failed. Returns 0 once it has checked, with or without lines.
no_agent_lines() { binary_run _no-agent-lines "${LEAD_AGENTS_OK:-0}" "$(own_panes)" "${NO_AGENT_ASKS}" "${STARTS_PER_REVIEW}" ${1:+"$1"} <<< "${LEAD_AGENTS}"; }

# no_agent_from <herdr agent list JSON> — no_agent_lines read from a list the caller already holds
# (status), so herdr is not asked again, with its exit (2: could not check). Read-only (no
# record). An empty list is one herdr did not give.
no_agent_from() { binary_run _no-agent-lines "${1:+1}" "$(own_panes)" "${NO_AGENT_ASKS}" "${STARTS_PER_REVIEW}" <<< "$1"; }

# pid_lock <pid-file> <line> <holder> — link a file holding <line> (this run's pid first) into
# <pid-file>, so it is never seen half written: the binary's `_pid-lock take` (cmd/swarm/pid_lock.go,
# internal/pidlock's Take), with <holder>, lead_holder or upgrade_holder, naming its kind. Fails while
# that holder names a live one, whose file stays (the entry's 3). A dead holder's file is removed under
# <pid-file>.reclaim, and only while it still holds what was read before its holder was found dead.
# Any other code is the entry's die (cannot write, or a .reclaim that stays), which it has already
# said: the run exits with it, so an error never reads as a held lock, which upgrade's callers take as
# exit 0.
pid_lock() {
  local kind rc=0
  case "$3" in
    lead_holder) kind=lead ;;
    upgrade_holder) kind=upgrade ;;
    *) die "pid_lock: no holder kind for $3" ;;
  esac
  binary_run _pid-lock take "$1" "$2" "${kind}" || rc=$?
  case "${rc}" in
    0) return 0 ;;
    3) return 1 ;;
    *) exit "${rc}" ;;
  esac
}

# UPGRADE_WAIT_MS: the run's time limit, from its start: no round starts after it, and the end
# (upgrade_end) names the agents still on an old version.
UPGRADE_WAIT_MS="${SWARM_UPGRADE_WAIT_MS:-7200000}"
# UPGRADE_GRACE_MS: how much longer it waits for a conductor it gave up on to go idle, to withdraw
# the request by prompt; less than UPGRADE_STOP_MS, so the end has time left to send it.
UPGRADE_GRACE_MS="${SWARM_UPGRADE_GRACE_MS:-60000}"
# UPGRADE_STOP_MS: how long past the limit the work under way may still take before the run is
# stopped there, whatever a herdr call or a round takes (UPGRADE_HALT, upgrade_stopped): a restart
# begun before the limit, whose herdr agent start may take UPGRADE_START_MS, and the end's prompts and
# conductor restarts. SWARM_UPGRADE_STOP_MS sets it when it is a whole number of milliseconds.
UPGRADE_STOP_MS=120000
[[ ! "${SWARM_UPGRADE_STOP_MS:-}" =~ ^[1-9][0-9]*$ ]] || UPGRADE_STOP_MS="${SWARM_UPGRADE_STOP_MS}"
# UPGRADE_READ_MS: how long each of upgrade's reads of herdr's agent list and of Claude Code's list of
# its sessions may take before within cuts it off (upgrade_read_herdr, upgrade_herdr, upgrade_skip_closed,
# upgrade_claude), so a machine too loaded to answer holds no round for long. SWARM_UPGRADE_READ_MS sets
# it when it is a whole number of milliseconds, UPGRADE_READ_MIN_MS or more: within gives a relative
# deadline at least a second, so a shorter one would not hold as its line says.
UPGRADE_READ_MS=20000
UPGRADE_READ_MIN_MS=1000
[[ ! "${SWARM_UPGRADE_READ_MS:-}" =~ ^[1-9][0-9]*$ ]] || ((SWARM_UPGRADE_READ_MS < UPGRADE_READ_MIN_MS)) || UPGRADE_READ_MS="${SWARM_UPGRADE_READ_MS}"
# UPGRADE_READ_CUT: within's exit code when the deadline cut a read off.
UPGRADE_READ_CUT=142
# UPGRADE_CLOSED_UNREAD: _upgrade-closed's exit code when Claude Code's list it was given is no list
# (upgradeClosedUnread in cmd/swarm/upgrade_closed.go).
UPGRADE_CLOSED_UNREAD=3
# UPGRADE_KILL_SECONDS: how long a stopped process group has to end on a TERM before it gets a KILL.
UPGRADE_KILL_SECONDS=1
# UPGRADE_UNWIND_SECONDS: how long a stop has, once the rounds are stopped, to tell the conductors it
# paused to carry on (upgrade_unwind), so a herdr that hangs then holds the run a few seconds at most.
UPGRADE_UNWIND_SECONDS=10
# UPGRADE_PID: the running upgrade's pid, scope (its epic, - for every agent) and log, one upgrade
# per project. UPGRADE_DIR: that run's own records, a file per agent name: epic- (upgrade_epic), hand-
# (its handover file), asked- (prompt or note), ready- (idle with its handover in, this round), done-
# (moved, or a conductor already on the version told to carry on), left- (left on its old version),
# kept- (already on the version, with a problem), busy- (busy when its restart came), rheld- (the
# review-agent hold that kept a builder back in its last round, upgrade_hold's), hint- (how to
# resume it, while a restart is under way), closed- (skipped as closed, upgrade_closed: the pane and
# session it saw), storygone- (skipped as its story or epic left the board, upgrade_skip_gone), closing- (its session gone by upgrade_one's idle check, for upgrade_restart to
# skip it), unanswered- (when its state first read unknown, upgrade_unanswered's), noanswer- (left
# when that went on too long); herdr.json and claude.json, the two lists the closed check read (upgrade_skip_closed);
# stories, the round's table of the board's stories (upgrade_stories);
# summary, the lines it prints at the end; closed, the names skipped as closed; checked,
# made once the closed check ran (upgrade_reread); why, a failed restart's; limit, made when the
# rounds reach UPGRADE_WAIT_MS; and ended, made when they ran to their end (upgrade_work). UPGRADE_SAID: how
# upgrade_say sent its last text, prompt or note. UPGRADE_HERDR: herdr's agent list, read once per
# round (upgrade_herdr); one in the environment stands, as the binary's tell sets it for the
# _upgrade-state arm to the list it read. An agent never gets it (AGENT_ENV).
# UPGRADE_REOPENED: the conductors the last reread reopened (upgrade_reopen), space-separated.
# UPGRADE_WANT and UPGRADE_NEW: the run's agents (upgrade_want) and version.
# UPGRADE_HALT: the run's end, in milliseconds since the epoch: its start plus UPGRADE_WAIT_MS and
# UPGRADE_STOP_MS. UPGRADE_WORK: the pid of the rounds (upgrade_work), which
# leads their process group. UPGRADE_ALARM: the pid of the alarm that stops them at UPGRADE_HALT.
# UPGRADE_GUARD: the pid of the guard of the group upgrade_group started last (upgrade_guard).
UPGRADE_PID="${PROJECT_DIR}/.swarm/upgrade.pid"
UPGRADE_DIR=""
UPGRADE_SAID=""
UPGRADE_HERDR="${UPGRADE_HERDR:-}"
UPGRADE_REOPENED=""
UPGRADE_WANT=""
UPGRADE_NEW=""
UPGRADE_SHELL=""   # the pid of the shell the run's traps belong to (upgrade_mine)
UPGRADE_HALT=""
UPGRADE_WORK=""
UPGRADE_ALARM=""
UPGRADE_GUARD=""

# upgrade_agents [<epic>|backlog] [--foreground] — after `claude plugin update`, move <epic>'s Claude
# agents (its conductor, builders and review agents; backlog's, the stories with no epic; with
# neither, every one this project started) to this swarm.sh's version, each restarted in its own pane
# with --resume, so it keeps its context; a builder with no session to resume starts fresh from a
# handover brief (upgrade_fresh). Unless --foreground (or as the detached worker,
# SWARM_UPGRADE_WORKER=1), it runs itself again detached (upgrade_detach) and prints that run's pid,
# log and `will move:` line; while an upgrade runs here, it starts nothing
# and names that one, failing when that one's scope does not cover this one's. Its rounds run in a
# process group of their own (upgrade_work) while this shell waits, the first one's `will move:` line
# naming the agents it moves, closed ones left out (upgrade_will_move): until no agent waits, or until
# UPGRADE_WAIT_MS has passed (upgrade_end). It then prints
# one line per agent: `<name>: <old> -> <new>`, `<name>: left on <old>: <why>`, or already on this
# version (an agent whose story or epic left the board gets only a `skipped (story gone): <name>` line, at once, upgrade_skip_gone), then one `skipped (closed):` line naming the agents it skipped as closed (upgrade_closed),
# and last a tally (upgrade_tally), so a log that stops before it was cut off. At the run's end
# (UPGRADE_HALT, an alarm's USR1), on a TERM or an INT, or when the rounds fail, it stops that whole
# group at once, however long a herdr call or a round takes, names the agents it had not moved and
# tells each conductor it paused, but one skipped as closed, to carry on (upgrade_stopped). A run that never read herdr's list fails, saying no agent was moved. Worktrees are never touched. Fails when any agent was left on its old version.
upgrade_agents() {
  local epic="" fg="" a new log end rc=0
  [[ "${SWARM_UPGRADE_WORKER:-}" != 1 ]] || fg=1
  unset SWARM_UPGRADE_WORKER
  for a in "$@"; do
    case "${a}" in
      --foreground) fg=1 ;;
      *) [[ -z "${epic}" ]] || die "upgrade: one epic at a time: swarm.sh upgrade [<epic>|backlog] [--foreground]"; epic="${a}" ;;
    esac
  done
  [[ "${epic}" != --backlog ]] || epic=backlog
  [[ -z "${epic}" || "${epic}" == backlog || ( "${epic}" =~ ^[a-z0-9-]+$ && -f "${BOARD}/epics/${epic}.md" ) ]] \
    || die "upgrade: no epic ${BOARD}/epics/${epic}.md (backlog moves the stories with no epic)"
  require_herdr_version
  new="$(plugin_version < "${SWARM_HOME}/.claude-plugin/plugin.json")"
  log="${PROJECT_DIR}/.swarm/upgrade-${new}.log"
  upgrade_busy "${epic}" || rc=$?
  case "${rc}" in 0) return 0 ;; 2) return 1 ;; esac
  rc=0
  [[ -n "${fg}" ]] || { upgrade_detach "${log}" "${epic}"; return; }
  upgrade_lock "${log}" "${epic}" || { [[ $? -eq 1 ]] && return 0; return 1; }
  UPGRADE_DIR="$(mktemp -d "${TMPDIR:-/tmp}/swarm-upgrade-run.XXXXXX")" || { upgrade_unlock; die "upgrade: cannot make a folder in ${TMPDIR:-/tmp}"; }
  UPGRADE_NEW="${new}"; UPGRADE_WANT="$(upgrade_want "${epic}")"
  # The traps act only in this shell (upgrade_mine): a subshell bash has just forked, a pipeline's
  # included, can run a trap it inherited before it resets them, and must neither clean up nor report
  # the run. Each cuts the wait below short at once. No HUP: the worker runs under nohup, which ignores
  # HUP for good, and a --foreground run's swarm.sh turns a HUP, and an INT, into a TERM to this shell
  # (main_signal), which as a background job ignores INT itself.
  # Its own output on fds 7 and 8 too: a trap runs with the redirections of the command it cut into
  # (a 2>/dev/null, a > list), and upgrade_stopped writes the summary back here.
  exec 7>&1 8>&2
  UPGRADE_SHELL="$(exec sh -c 'echo "${PPID}"')"
  trap 'upgrade_mine || exit; upgrade_halt; rm -rf "${UPGRADE_DIR}"; upgrade_unlock' EXIT
  trap 'upgrade_mine || exit 143; upgrade_stopped "was stopped" stopped 143' TERM INT
  trap 'upgrade_mine || exit 143; upgrade_stopped "reached its time limit" "stopped (time limit)"' USR1
  echo "swarm.sh upgrade${epic:+ ${epic}} to ${new}: pid $$, started $(date '+%F %T')"
  end=$(($(now_ms) + UPGRADE_WAIT_MS))
  UPGRADE_HALT=$((end + UPGRADE_STOP_MS))
  upgrade_alarm "${UPGRADE_HALT}" USR1 "${UPGRADE_SHELL}" &
  UPGRADE_ALARM=$!
  upgrade_group upgrade_work "${new}" "${end}"
  UPGRADE_WORK="${UPGRADE_GROUP}"
  upgrade_wait_work || rc=$?
  if [[ ! -e "${UPGRADE_DIR}/ended" ]]; then
    # A signal to the rounds themselves is a stop too: main_signal's kill_tree reaches them before this shell.
    ((rc <= 128)) || upgrade_stopped "was stopped" stopped 143
    upgrade_stopped "failed (exit ${rc})" "stopped (failed)" "${rc}"
  fi
  trap '' TERM INT USR1   # the rounds ran to their end: what is left only prints
  UPGRADE_WORK=""   # and what they left running (a tell's wake check) is not the run's to stop
  upgrade_halt
  cat "${UPGRADE_DIR}/summary" 2>/dev/null || true
  rc="$(upgrade_rc)"
  if [[ -e "${UPGRADE_DIR}/limit" ]]; then upgrade_tally "stopped (time limit)" "${rc}"; else upgrade_tally "done" "${rc}"; fi
  return "${rc}"
}

# upgrade_work <version> <end-ms> — the run's rounds, in a process group of their own: upgrade_round
# until no agent waits or <end-ms> has passed, then the end (upgrade_end), its mark limit made first;
# then one line per agent of the run already on <version> that the run did not touch, and last the mark
# ended, so upgrade_agents tells rounds that ran to their end from rounds that were cut off.
upgrade_work() {
  local name pane role cur
  until upgrade_round "${UPGRADE_WANT}" "$1" "$2"; do
    if (($(now_ms) >= $2)); then : > "${UPGRADE_DIR}/limit"; upgrade_end "${UPGRADE_WANT}" "$1"; break; fi
    nap 5
  done
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${cur}" == new ]] || continue
    upgrade_pending "${name}" || continue
    echo "${name}: already on $1"
  done <<< "$(upgrade_list "${UPGRADE_WANT}" "$1")"
  : > "${UPGRADE_DIR}/ended"
}

# UPGRADE_TICK_SECONDS: how often upgrade_wait_work reads the clock while the rounds run.
UPGRADE_TICK_SECONDS=1

# upgrade_wait_work — wait for the rounds (UPGRADE_WORK) to end, and return their exit code. It waits on
# a sleep of its own, UPGRADE_TICK_SECONDS at a time, and once UPGRADE_HALT has passed it stops the run
# there itself (upgrade_stopped), as the alarm's USR1 would. Without that, the alarm's one signal is all
# that ends a run whose herdr call hangs: a run whose USR1 went unanswered waited on that call long past
# its end. A TERM, an INT or the USR1 still cuts each wait short. Stderr is off, so bash prints no
# "Terminated" line for a killed job.
upgrade_wait_work() {
  local t halt
  halt=$((SECONDS + (UPGRADE_HALT - $(now_ms) + 999) / 1000))   # SECONDS, so each tick reads the clock without a process
  while jobs -rp | grep -qx "${UPGRADE_WORK}"; do
    ((SECONDS < halt)) || upgrade_stopped "reached its time limit" "stopped (time limit)"
    sleep "${UPGRADE_TICK_SECONDS}" &
    t=$!
    { wait "${t}"; } 2>/dev/null || true
  done
  { wait "${UPGRADE_WORK}"; } 2>/dev/null
}

# upgrade_pending <name> — succeed while this run has neither moved, left, kept nor skipped <name>.
upgrade_pending() {
  [[ ! -e "${UPGRADE_DIR}/done-$1" && ! -e "${UPGRADE_DIR}/left-$1" && ! -e "${UPGRADE_DIR}/kept-$1" && ! -e "${UPGRADE_DIR}/closed-$1" && ! -e "${UPGRADE_DIR}/storygone-$1" ]]
}

# upgrade_mine — succeed in the shell that set the run's traps (UPGRADE_SHELL): bash 3.2 has no
# BASHPID, and BASH_SUBSHELL does not count a pipeline's subshells, so the shell's own pid is read as
# the parent of a process it execs.
upgrade_mine() { [[ "$(exec sh -c 'echo "${PPID}"')" == "${UPGRADE_SHELL}" ]]; }

# upgrade_group <function> [args] — run <function> in the background, in a process group of its own
# (set -m) and with stdin from /dev/null, so one kill reaches every process it starts, one a dead
# parent left behind too; UPGRADE_GROUP is its pid, which is the group's id, and UPGRADE_GUARD the pid
# of its guard (upgrade_guard). TERM and INT go back to their defaults in it: a stop ignores them
# (upgrade_stopped), and every process it starts would too.
upgrade_group() {
  set -m
  ( set +m; trap - TERM INT; "$@" ) </dev/null &
  UPGRADE_GROUP=$!
  set +m
  upgrade_guard "${UPGRADE_GROUP}" "${UPGRADE_SHELL}" &
  UPGRADE_GUARD=$!
}

# upgrade_guard <pgid> <pid> — run in the background, as a child of <pid>, this run's shell: join
# process group <pgid>, and KILL that whole group once <pid> is no longer its parent, read every
# second. A KILL to that shell, or to the process group it runs in, runs no trap, and would leave the
# group running on its own. A TERM ends the guard with exit 0, as does a group already gone.
upgrade_guard() {
  exec perl -e '$SIG{TERM} = sub { exit 0 };
    my ($g, $p) = @ARGV;
    setpgrp(0, $g) or exit 0;
    sleep 1 while getppid == $p;
    kill "KILL", -$g' -- "$@"
}

# upgrade_alarm <at-ms> <signal> <pid> [kill-seconds] — run in the background: send <pid> (a process
# group, as -<pgid>) <signal> once <at-ms>, in milliseconds since the epoch, has passed, and with
# [kill-seconds] a KILL that much later, for what did not end on <signal>. It reads the clock at least
# every 5 seconds, so a machine that slept fires it on waking; a TERM ends it with exit 0, so killing
# it prints no "Terminated" line.
upgrade_alarm() {
  exec perl -MTime::HiRes=time,sleep -e '$SIG{TERM} = sub { exit 0 };
    my ($at, $sig, $pid, $after) = @ARGV;
    while ((my $t = $at / 1000 - time) > 0) { sleep($t < 5 ? $t : 5) }
    kill $sig, $pid;
    if (defined $after) { sleep $after; kill "KILL", $pid }
    exit 0' -- "$@"
}

# upgrade_halt — stop the run's alarm (UPGRADE_ALARM) and the guard of its rounds (UPGRADE_GUARD),
# then every process of its rounds while they run (UPGRADE_WORK's group, upgrade_end_group).
upgrade_halt() {
  upgrade_quit "${UPGRADE_ALARM}"; UPGRADE_ALARM=""
  upgrade_quit "${UPGRADE_GUARD}"; UPGRADE_GUARD=""
  [[ -z "${UPGRADE_WORK}" ]] || { upgrade_end_group "${UPGRADE_WORK}"; UPGRADE_WORK=""; }
}

# upgrade_quit [pid] — TERM an alarm or guard of this shell's, which exits 0 on it, and reap it
# (upgrade_reap), giving it UPGRADE_KILL_SECONDS to end.
upgrade_quit() {
  [[ -n "${1:-}" ]] || return 0
  kill "$1" 2>/dev/null || true
  upgrade_reap "$1" $((UPGRADE_KILL_SECONDS * 10)) || true
}

# upgrade_reap <pid> <tenths> — reap <pid>, a job of this shell, once it has ended, with stderr off, so
# bash prints no "Terminated" line for it, and return its exit code. It waits only once bash's job table
# no longer lists the job as running, read every tenth of a second, and gives up with 1 after <tenths>
# reads, or at once when the job is listed as running but its process is gone. A plain wait can block
# for good: when a trap cuts a wait short just as a child ends (the alarm's USR1, sent as it exits),
# bash 5 reaps that child without recording it and lists it as running from then on, and a wait on its
# pid returns only once every other child of the shell has ended. A stop blocked there, with TERM, INT
# and USR1 ignored, left a run going past its end, deaf to a TERM.
upgrade_reap() {
  local i
  for ((i = 0; ; i++)); do
    jobs -rp | grep -qx "$1" || break
    if ! kill -0 "$1" 2>/dev/null; then
      jobs -rp | grep -qx "$1" || break   # it ended between the two reads, and bash recorded it
      return 1                            # gone, and still listed as running: bash lost its exit
    fi
    ((i < $2)) || return 1
    sleep 0.1
  done
  wait "$1"
} 2>/dev/null   # bash 3.2 can print the line when the jobs read finds the job ended

# upgrade_end_group <pgid> — TERM process group <pgid>; KILL what is still in it after
# UPGRADE_KILL_SECONDS (a call that does not end on a TERM), and return once it is empty, read every
# tenth of a second, or UPGRADE_KILL_SECONDS after that. Its leader, a job of this shell, is reaped
# (upgrade_reap), so bash prints no "Terminated" line for it.
upgrade_end_group() {
  local i n=$((UPGRADE_KILL_SECONDS * 10))
  kill -TERM -- "-$1" 2>/dev/null || true
  for ((i = 0; i < n; i++)); do kill -0 -- "-$1" 2>/dev/null || break; sleep 0.1; done
  kill -KILL -- "-$1" 2>/dev/null || true
  for ((i = 0; i < n; i++)); do kill -0 -- "-$1" 2>/dev/null || break; sleep 0.1; done
  upgrade_reap "$1" "${n}" || true
}

# upgrade_rc — the run's exit code: 1 when it left an agent on its old version, or never read herdr's
# list and so moved none; else 0.
upgrade_rc() {
  local f
  [[ -e "${UPGRADE_DIR}/list" ]] || { echo 1; return; }
  for f in "${UPGRADE_DIR}"/left-*; do [[ ! -e "${f}" ]] || { echo 1; return; }; done
  echo 0
}

# upgrade_tally <label> <exit> — the log's last line, `upgrade <label>: <n> moved, <m> left (exit
# <exit>)`: how many agents this run moved to a new version (their `<old> -> <new>` lines) and how many
# it left on an old one. A label but done (a stop) adds `; not moved: <names>`, those it left: none
# when it left none, not known when herdr's list was never read. The agents it skipped as closed
# (upgrade_closed) count as neither: they are named on one line just before it.
upgrade_tally() {
  local f moved left=0 unmoved=""
  [[ ! -s "${UPGRADE_DIR}/closed" ]] || echo "skipped (closed):$(cat "${UPGRADE_DIR}/closed")"
  moved="$(grep -c ' -> ' "${UPGRADE_DIR}/summary" 2>/dev/null)" || moved=0
  for f in "${UPGRADE_DIR}"/left-*; do [[ -e "${f}" ]] || continue; left=$((left + 1)); unmoved+=" ${f##*/left-}"; done
  if [[ "$1" == "done" ]]; then echo "upgrade done: ${moved} moved, ${left} left (exit $2)"; return; fi
  if [[ -z "${unmoved}" && -e "${UPGRADE_DIR}/list" ]]; then unmoved=" none"
  elif [[ -z "${unmoved}" ]]; then unmoved=" not known, as herdr's agent list was never read"; fi
  echo "upgrade $1: ${moved} moved, ${left} left (exit $2); not moved:${unmoved}"
}

# upgrade_stopped <phrase> <label> [exit] — end the run early, however long a herdr call or a round
# takes: on a TERM or an INT (`was stopped`, exit 143), at the run's end (UPGRADE_HALT, `reached its
# time limit`) or when the rounds failed. Every process of the rounds is stopped first (upgrade_halt).
# Then each agent in the last round's list still on its old version and not paused is left, for "the
# upgrade <phrase>", with its resume hint when its restart was cut off (a hint- file names it even when
# the list does not). The reads and prompts that follow run in a process group of their own, stopped
# after UPGRADE_UNWIND_SECONDS, or at once on another TERM or INT (upgrade_unwind): herdr's list read again, for an agent the last round's list
# missed, then each conductor this run asked for a handover that has neither moved nor been skipped as
# closed is told which of its builders were restarted and to carry on as before, and its pause marker
# removed, so none stays paused with nobody to wake it. One not told by then loses its marker too, and
# is named, to tell by hand. One skipped as closed (upgrade_closed) is told nothing, and stays skipped.
# Then the summary and the tally (upgrade_tally <label>), and it exits [exit], by default upgrade_rc's.
# A KILL or a reboot leaves them paused: the marker stops holding back tell's wake prompt once it is
# an hour old.
upgrade_stopped() {
  local f n name pane role cur u a g rc=0
  trap '' TERM INT USR1   # one stop at a time
  exec 1>&7 2>&8   # the run's own output, not that of the command the signal cut into
  set +e   # a signal can land where errexit holds; a stop must run to its end regardless
  upgrade_halt
  if [[ -f "${UPGRADE_DIR}/list" ]]; then
    while IFS=$'\t' read -r name pane role cur; do
      [[ -n "${name}" && "${cur}" == old && ! -e "${UPGRADE_DIR}/hand-${name}" ]] || continue
      upgrade_epic "${name}" "${role}" >/dev/null
      upgrade_left "${name}" "the upgrade $1$(upgrade_hint "${name}")"
    done <<< "$(upgrade_open < "${UPGRADE_DIR}/list")"
  fi
  for f in "${UPGRADE_DIR}"/hint-*; do
    n="${f##*/hint-}"
    [[ -e "${f}" && ! -e "${UPGRADE_DIR}/hand-${n}" ]] || continue
    upgrade_pending "${n}" || continue
    upgrade_left "${n}" "the upgrade $1$(upgrade_hint "${n}")"
  done
  upgrade_group upgrade_unwind "$1"
  u="${UPGRADE_GROUP}"; g="${UPGRADE_GUARD}"; UPGRADE_GUARD=""
  upgrade_alarm $(($(now_ms) + UPGRADE_UNWIND_SECONDS * 1000)) TERM "-${u}" "${UPGRADE_KILL_SECONDS}" &
  a=$!
  trap : TERM INT   # another stop cuts the wait short, and the wind-down with it
  wait "${u}" 2>/dev/null || rc=$?
  trap '' TERM INT
  upgrade_quit "${a}"; upgrade_quit "${g}"
  ((rc <= 128)) || upgrade_end_group "${u}"   # cut off: KILL what did not end on the TERM
  for f in "${UPGRADE_DIR}"/hand-*; do
    n="${f##*/hand-}"
    [[ -e "${f}" ]] || continue
    upgrade_pending "${n}" || continue
    rm -f "$(upgrade_paused "${n}")"
    upgrade_left "${n}" "the upgrade $1, and it could not be told to carry on in time: tell it by hand$(upgrade_hint "${n}")"
  done
  cat "${UPGRADE_DIR}/summary" 2>/dev/null || true
  rc="${3:-$(upgrade_rc)}"
  upgrade_tally "$2" "${rc}"
  exit "${rc}"
}

# upgrade_unwind <phrase> — a stop's reads and prompts, which upgrade_stopped bounds: each agent of the
# run in herdr's list now, still on its old version, not paused and not yet left, is left for "the
# upgrade <phrase>"; then each conductor this run asked for a handover that has neither moved nor been
# skipped as closed is told which of its builders were restarted and to carry on as before, and its
# pause marker removed.
upgrade_unwind() {
  local f n name pane role cur about
  UPGRADE_HERDR=""
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${cur}" == old && ! -e "${UPGRADE_DIR}/hand-${name}" ]] || continue
    upgrade_epic "${name}" "${role}" >/dev/null
    upgrade_left "${name}" "the upgrade $1$(upgrade_hint "${name}")"
  done <<< "$(upgrade_list "${UPGRADE_WANT}" "${UPGRADE_NEW}" | upgrade_open)"
  for f in "${UPGRADE_DIR}"/hand-*; do
    n="${f##*/hand-}"
    [[ -e "${f}" ]] || continue
    upgrade_pending "${n}" || continue
    pane="$(agent_field "${n}" pane_id)"
    about="$(upgrade_about "$(upgrade_epic "${n}" conduct)" "${UPGRADE_NEW}")"
    upgrade_say "${n}" "${pane}" "swarm.sh upgrade $1 before it moved you. ${about} Ignore its request, and carry on as before, on the version you run." \
      || echo "${n}: could not be told to carry on; tell it by hand" >> "${UPGRADE_DIR}/summary"
    rm -f "$(upgrade_paused "${n}")"
    upgrade_left "${n}" "the upgrade $1, told to carry on as before$(upgrade_hint "${n}")"
  done
}

# upgrade_hint <name> — `; <how to resume it>` while <name>'s restart is under way or failed once its
# claude had exited (upgrade_one's hint- file), else nothing.
upgrade_hint() { [[ ! -s "${UPGRADE_DIR}/hint-$1" ]] || printf '; %s' "$(cat "${UPGRADE_DIR}/hint-$1")"; }

# upgrade_detach <log> [epic] — run upgrade again as its worker (SWARM_UPGRADE_WORKER=1, which main
# logs as the run's one event), detached: nohup, in a session and so a process group of its own
# (setsid), its output appended to <log>, and INT back to its default: a background job ignores INT,
# and so would the worker, though an INT to its pid stops it. Once the worker holds this project's upgrade (upgrade_lock),
# print its pid and log, then the agents it will move (upgrade_detach_list); a worker that exits first, as one that finds another upgrade running does,
# has its lines printed here and its exit code returned, so what is printed is the working run's.
upgrade_detach() {
  local pid from=0 rc i
  mkdir -p "${1%/*}" || die "upgrade: cannot make ${1%/*}"
  [[ ! -f "$1" ]] || from=$(($(wc -c < "$1")))
  SWARM_UPGRADE_WORKER=1 nohup python3 -I -c 'import os, signal, sys; signal.signal(signal.SIGINT, signal.SIG_DFL); os.setsid(); os.execvp(sys.argv[1], sys.argv[1:])' \
    bash "${SWARM_HOME}/bin/swarm.sh" upgrade ${2:+"$2"} >> "$1" 2>&1 </dev/null &
  pid=$!
  for ((i = 0; i < 300; i++)); do
    if [[ "$(upgrade_holder)" == *" pid ${pid}, "* ]]; then
      echo "swarm.sh upgrade runs detached until every agent is moved: pid ${pid}, log $1"
      upgrade_detach_list "$1" "${from}" "${pid}"; return 0
    fi
    if ! kill -0 "${pid}" 2>/dev/null; then
      rc=0; wait "${pid}" || rc=$?
      tail -c "+$((from + 1))" "$1"
      return "${rc}"
    fi
    sleep 0.1
  done
  die "upgrade: its worker (pid ${pid}) has not started in 30s; see $1"
}

# UPGRADE_LIST_TENTHS: how long upgrade_detach waits for its worker's `will move:` line, in tenths of a
# second: the worker's first reads of herdr's and Claude Code's lists come before it.
UPGRADE_LIST_TENTHS=300

# upgrade_detach_list <log> <from> <pid> — print the `will move:` line the detached worker <pid> writes
# to <log> past byte <from>, once it is there, after the block of what changed the worker wrote before
# it (upgrade_detach_whats_new); when the worker ends or UPGRADE_LIST_TENTHS passes first, say that its
# log names them.
upgrade_detach_list() {
  local i line
  for ((i = 0; i < UPGRADE_LIST_TENTHS; i++)); do
    if line="$(tail -c "+$(($2 + 1))" "$1" 2>/dev/null | grep -m1 '^will move:')"; then
      upgrade_detach_whats_new "$1" "$2"
      printf '%s\n' "${line}"; return 0
    fi
    kill -0 "$3" 2>/dev/null || break
    sleep 0.1
  done
  echo "will move: not read yet; its log names the agents once it has read herdr's list"
}

# upgrade_detach_whats_new <log> <from> — print the blocks upgrade_whats_new wrote to <log> past byte
# <from>, which the worker writes before its `will move:` line: from its `What changed from ` line up
# to its `Release pages: ` line, then the lead-notes report from its `Lead notes on swarm-dev, ` line
# up to its `Lead notes: ` line. It prints nothing when there is none.
upgrade_detach_whats_new() {
  tail -c "+$(($2 + 1))" "$1" 2>/dev/null | awk '/^will move:/ { exit } /^What changed from |^Lead notes on swarm-dev, / { p = 1 } p { print } /^Release pages: |^Lead notes: / { p = 0 }'
}

# upgrade_holder — the scope (- for every agent), pid and log of the upgrade running in this project
# (UPGRADE_PID): `<scope> pid <pid>, log <log>`, through the binary's `_pid-lock holder upgrade`
# (cmd/swarm/pid_lock.go, internal/pidlock's UpgradeHolder). Fails when none runs: the file is gone, or
# its pid is not a swarm.sh upgrade now (it exited, and the pid may have gone to another process). A ps
# read that fails, or that the binary cuts off after 10 s, names none too, so upgrade_lock reclaims the
# file, as pid_lock does the lead's: bash's ps -p had no bound.
upgrade_holder() { local h; h="$(binary_run _pid-lock holder upgrade "${UPGRADE_PID}")" && [[ -n "${h}" ]] && echo "${h}"; }

# upgrade_busy [epic] — say which upgrade runs in this project (upgrade_holder): exits 0 when it moves
# [epic]'s agents too, 2 when it does not, so [epic] was not moved; fails with 1 when none runs.
upgrade_busy() {
  local h s
  h="$(upgrade_holder)" || return 1
  s="${h%% *}"; h="${h#* }"
  if [[ "${s}" == - || "${s}" == "${1:--}" ]]; then echo "swarm.sh upgrade already runs here (${h}); this one started nothing"; return 0; fi
  echo "swarm.sh upgrade already runs here for ${s} (${h}): ${1:-the whole project} was not moved; run it again once the running one ends"
  return 2
}

# upgrade_lock <log> [epic] — take this project's upgrade (pid_lock): UPGRADE_PID gets this run's pid,
# scope and <log>. While another runs it names that one (upgrade_busy) and fails: 1 when that one
# covers [epic], 2 when not.
upgrade_lock() {
  local rc=0
  pid_lock "${UPGRADE_PID}" "$$ ${2:--} $1" upgrade_holder && return 0
  upgrade_busy "${2:-}" || rc=$?
  return $((rc == 2 ? 2 : 1))
}

# upgrade_unlock — let this project's upgrade go, if this run still holds it.
upgrade_unlock() {
  local pid
  read -r pid _ 2>/dev/null < "${UPGRADE_PID}" || return 0
  [[ "${pid}" != "$$" ]] || rm -f "${UPGRADE_PID}"
}

# upgrade_status — status's lines on agents' versions. First, under the Agents rows, one line per
# running agent on an older plugin than this one: the binary's _old-version entry
# (cmd/swarm/old_version.go) over its caller's `agents` and `sessions` (the _next-reads arm's), herdr's agent list and
# Claude Code's as it read them, which this reads as its caller's locals. Then, while an upgrade runs
# here, its scope, pid and log, and the agents in its scope not yet on the version it moves them to.
upgrade_status() {
  local h s v old
  # In a subshell, so with no binary binary_run's die ends only it, and status goes on.
  ( binary_run _old-version "${STATE_DIR}" "${EVENTS_LOG}" "${agents:-}" "${AGENTS_LOG}" "${sessions:-}" ) || true
  h="$(upgrade_holder)" || return 0
  s="${h%% *}"; [[ "${s}" != - ]] || s=""
  v="${h##*/upgrade-}"; v="${v%.log}"   # the running upgrade's version, from its log's name
  old="$(upgrade_list "$(upgrade_want "${s}")" "${v}" | awk -F'\t' '$4 == "old" { printf " %s", $1 }')"
  printf '\nUpgrade%s running (%s)\n  still on an old version:%s\n' "${s:+ of ${s}}" "${h#* }" "${old:- none}"
}

# upgrade_round <want> <version> <end-ms> — one round of upgrade_agents, over the agents in <want>
# (upgrade_want) read afresh, herdr's list once (UPGRADE_HERDR): each conductor whose agents will move
# is asked for its handover (upgrade_ask); while one is idle with it written, the agents are read
# again, so a builder it started before it paused, or after a watch woke it, counts. Then each idle
# builder whose conductor is idle with its handover in, and whose Claude review agent is not busy
# (upgrade_hold, read after the builder's own state, so a gone one is left at once), is restarted
# (upgrade_restart, waiting one round at most, upgrade_round_end), one whose session is gone is
# skipped as closed (upgrade_closed), a busy or unknown one waits; last, each conductor whose builders
# are all moved or left is moved (upgrade_conductor).
# An idle review agent waits too while a swarm.sh merge of its story's PR still runs (upgrade_merging),
# since its restart would end that merge; its mheld- file names the PR for upgrade_end. So does an idle
# agent of any role, a conductor included, while a swarm.sh merge started from its own pane runs
# (upgrade_pane_merging), whether or not its story has a prs: line.
# The next round after the merge exits restarts it.
# Fails while any agent waits, and when herdr's list cannot be read, so that round counts as waiting
# rather than as one with nothing left to move. A conductor paused here that a good list no longer
# holds is left.
upgrade_round() {
  local list name pane role cur e h st rc f olds=" " held=" " waits="" fresh=""
  upgrade_reread "$1" "$2" || return 1
  list="$(upgrade_open < "${UPGRADE_DIR}/list")"
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" != conduct && "${cur}" == old ]] || continue
    olds+="$(upgrade_epic "${name}" "${role}") "
  done <<< "${list}"
  # Handovers first, so no conductor acts on a builder mid-restart; one already on this version is
  # paused too while its builders restart.
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" == conduct ]] || continue
    e="$(upgrade_epic "${name}" conduct)"
    [[ "${cur}" == old || "${olds}" == *" ${e} "* || -e "${UPGRADE_DIR}/hand-${name}" ]] || continue
    upgrade_ask "${name}" "${pane}" "${e}" "$2" </dev/null || waits=1
    [[ ! -e "${UPGRADE_DIR}/ready-${name}" ]] || fresh=1
  done <<< "${list}"
  if [[ -n "${fresh}" ]]; then
    upgrade_reread "$1" "$2" || return 1
    list="$(upgrade_open < "${UPGRADE_DIR}/list")"
    # A conductor this reread reopened missed the handovers above: the next round asks it.
    [[ -z "${UPGRADE_REOPENED}" ]] || waits=1
  fi
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" != conduct && "${cur}" == old ]] || continue
    e="$(upgrade_epic "${name}" "${role}")"
    rm -f "${UPGRADE_DIR}/rheld-${name}" "${UPGRADE_DIR}/mheld-${name}"
    case "$(upgrade_hold "${e}" "${list}")" in
      left) upgrade_left "${name}" "$(upgrade_held_why "${e}" left)"; continue ;;
      wait) held+="${e} "; continue ;;
    esac
    st="$(upgrade_state "${name}" "${pane}")"
    ! upgrade_unanswered "${name}" "${st}" || continue
    # Its review agent holds it only once its own session is known to be there: a gone one is skipped now.
    if [[ "${st}" != gone ]]; then
      h="$(upgrade_hold "${e}" "${list}" "$(upgrade_reviewer "${name}" "${role}")")"
      if [[ "${h}" == "review "* ]]; then echo "${h}" > "${UPGRADE_DIR}/rheld-${name}"; held+="${e} "; continue; fi
    fi
    if [[ "${st}" == idle ]]; then
      h="$(upgrade_merging "${name}" "${pane}")"
      if [[ -n "${h}" ]]; then echo "${h}" > "${UPGRADE_DIR}/mheld-${name}"; held+="${e} "; continue; fi
    fi
    case "${st}" in
      idle) rc=0; upgrade_restart "${name}" "${pane}" "${role}" "$2" "$(upgrade_round_end "$3")" || rc=$?
            [[ ${rc} -ne 2 ]] || held+="${e} " ;;
      gone) upgrade_closed "${name}" "${pane}" ;;
      *) held+="${e} " ;;   # busy, or unknown: a bad read of Claude Code's list, read again next round (upgrade_unanswered bounds it)
    esac
  done <<< "${list}"
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" == conduct && -e "${UPGRADE_DIR}/ready-${name}" && ! -e "${UPGRADE_DIR}/left-${name}" ]] || continue
    if [[ "${held}" == *" $(upgrade_epic "${name}" conduct) "* ]]; then waits=1; continue; fi   # loose-match: ok space-padded, so a whole word
    rm -f "${UPGRADE_DIR}/mheld-${name}"
    h="$(upgrade_pane_merging "${pane}")"
    if [[ -n "${h}" ]]; then echo "${h}" > "${UPGRADE_DIR}/mheld-${name}"; waits=1; continue; fi
    upgrade_conductor "${name}" "${pane}" "${cur}" "$2" "$(upgrade_round_end "$3")" || waits=1
  done <<< "${list}"
  UPGRADE_HERDR=""
  [[ -z "${waits}" && "${held}" == " " ]]
}

# upgrade_reread <want> <version> — read herdr's list (upgrade_read_herdr, for the round), then the
# board's stories (the binary's _upgrade-round stories, the table upgrade_stories reads), and save the
# run's agents (list); fails when herdr's list cannot be read, and dies when the stories cannot be.
# Not in $(...): the round keeps the read.
# The first time, before the first round acts on any agent, it prints the run's `will move:` line
# from that read (upgrade_will_move), then runs the closed check over it (upgrade_skip_closed), whose
# read of Claude Code's list may take UPGRADE_READ_MS; when that first read fails, it says so, the
# check never runs, and the line says the agents are not known. Each
# later time, an agent skipped as closed that a new agent under its name has replaced is moved after
# all (upgrade_reopen).
# An agent the last read held that still waited (on its old version, or paused for its handover) and
# this one does not is left, never forgotten; a paused conductor's pause marker goes, and its
# builders no longer wait on it (gone-).
upgrade_reread() {
  local prev name pane role cur d="${UPGRADE_DIR}"
  if ! upgrade_read_herdr; then
    if [[ ! -e "${d}/checked" ]]; then
      : > "${d}/checked"; echo "herdr's agent list could not be read before the first round, so the closed check did not run" >> "${d}/summary"
      echo "will move: not known, as herdr's agent list could not be read before the first round"
    fi
    return 1
  fi
  prev=""; [[ ! -f "${d}/list" ]] || prev="$(upgrade_open < "${d}/list")"
  # The table before the list, so no agent of the list is looked up in a table older than it.
  binary_run _upgrade-round stories > "${d}/stories" </dev/null \
    || die "upgrade: the binary could not read the board's stories, so which story each agent builds is not known"
  upgrade_list "$1" "$2" > "${d}/list"
  upgrade_skip_gone   # before the `will move:` line, so it names no agent whose story is gone
  if [[ -e "${d}/checked" ]]; then upgrade_whats_new_once "$2"; upgrade_reopen; else : > "${d}/checked"; upgrade_will_move "$2"; upgrade_skip_closed "$1"; fi
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && ( "${cur}" == old || -e "${d}/hand-${name}" ) ]] || continue
    ! grep -q "^${name}"$'\t' "${d}/list" || continue   # loose-match: ok agent names are [a-z0-9_-], anchored by ^ and a tab
    if [[ -e "${d}/hand-${name}" ]]; then
      rm -f "$(upgrade_paused "${name}")"; : > "${d}/gone-${name}"
      upgrade_left "${name}" "it left herdr's agent list while paused for its handover"
    else upgrade_left "${name}" "it left herdr's agent list before it was moved"; fi
  done <<< "${prev}"
}

# upgrade_skip_gone — skip each agent in the run's list (list) whose story (a builder's or review
# agent's) or epic (a conductor's) is no longer on the board: it has nothing to be moved for, and
# resuming it would start a session for a story that merged. The binary's _upgrade-round gone
# (internal/upgraderound's Board.Gone) names them, from the round's table of the stories (stories) and
# the board's epics. A conductor already paused for its handover is never skipped, so it is not left paused. Each is logged once, `skipped (story gone): <name>`, marked storygone- (upgrade_open
# leaves it out of every later read), and counted as neither moved nor left. A binary that cannot
# answer skips no agent, and says so, so those agents are moved as before.
upgrade_skip_gone() {
  local d="${UPGRADE_DIR}" out name
  out="$(binary_run _upgrade-round gone "${d}/list" "${d}/stories" "$(conductor_name backlog)" </dev/null)" || {
    echo "swarm: the binary could not tell which agents' stories have left the board, so none is skipped for that" >&2; return 0; }
  while IFS= read -r name; do
    # One already paused for its handover (hand-) is left to the round: it is told to carry on, or moved, as any is.
    [[ -n "${name}" && ! -e "${d}/storygone-${name}" && ! -e "${d}/done-${name}" && ! -e "${d}/left-${name}" && ! -e "${d}/hand-${name}" ]] || continue
    : > "${d}/storygone-${name}"
    echo "skipped (story gone): ${name}"
  done <<< "${out}"
}

# upgrade_will_move <version> — print the run's `will move:` line, once, before any agent is touched
# and before the closed check: the agents in the run's list (list) not on <version> (upgrade_open), or
# none, saying why. A closed one is named here too; the closed check then skips it, and the run's
# `skipped (closed):` line names it. upgrade_detach prints it for a detached run, as merge --release
# --upgrade does.
# Before it, upgrade_whats_new_once prints what changed since the oldest version among those agents.
upgrade_will_move() {
  local names
  upgrade_whats_new_once "$1"
  names="$(upgrade_open < "${UPGRADE_DIR}/list" | awk -F'\t' '$4 == "old" { printf " %s", $1 }')"
  echo "will move:${names:- none (no agent in its scope is on a version older than $1)}"
}

# upgrade_whats_new_once <version> — upgrade_whats_new for the agents in the run's list (list) not on
# <version>, less those already skipped as closed, once a run (its mark whatsnew): from the first round whose
# herdr read worked, before any agent of it is touched, so a run whose first read failed prints it too.
upgrade_whats_new_once() {
  [[ ! -e "${UPGRADE_DIR}/whatsnew" ]] || return 0
  : > "${UPGRADE_DIR}/whatsnew"
  upgrade_whats_new "$(upgrade_open < "${UPGRADE_DIR}/list" | awk -F'\t' '$4 == "old" { printf " %s", $1 }')" "$1"
}

# upgrade_whats_new <names> <version> — when the oldest version the agents in <names> run
# (agent_version, unknown ones left out) is older than <version>, print what each release since it
# changed: the binary's _whats-new block, read from this plugin's repo (plugin_repo). It prints
# nothing when no agent is on an older version or the repo is unknown, and never fails the upgrade.
# After the block, the binary's _scar-review reads the lead's memory notes and CLAUDE.md lines that
# name swarm-dev against it, on this machine only, and prints its report when there is any.
# The port-upgrade epic carries these calls into Go.
upgrade_whats_new() {
  local n old repo block
  # shellcheck disable=SC2086 # <names> is a space-separated list
  old="$({ for n in $1; do agent_version "${n}"; done; echo "$2"; } | grep -E '^[0-9]+[.][0-9]+[.][0-9]+$' | sort -t. -k1,1n -k2,2n -k3,3n | head -1)"
  [[ -n "${old}" && "${old}" != "$2" ]] || return 0
  repo="$(plugin_repo)" || return 0
  block="$(binary_run _whats-new "${repo}" "${old}" "$2" </dev/null)" || true
  [[ -n "${block}" ]] || return 0
  printf '%s\n' "${block}"
  ( printf '%s\n' "${block}" | binary_run _scar-review --notes - --upgrade ) || true
}

# upgrade_round_end <end-ms> — how long one restart may wait for its agent to go idle: a round
# (upgrade_round_ms), never past <end-ms>; one still busy then waits for the next round.
upgrade_round_end() {
  local r
  r=$(($(now_ms) + $(upgrade_round_ms)))
  echo $((r < $1 ? r : $1))
}

# upgrade_round_ms — a round, in milliseconds: 60 seconds, scaled as nap is.
upgrade_round_ms() { awk -v s="$(scaled 60)" 'BEGIN { printf "%d", s * 1000 }'; }

# UPGRADE_START_MS: how long a restart's herdr agent start may take to bring claude back.
UPGRADE_START_MS=60000

# upgrade_start_ms — the --timeout of a restart's herdr agent start: UPGRADE_START_MS, or the time left
# before the run's end (UPGRADE_HALT) when that is less, so a start in flight ends with the run.
upgrade_start_ms() {
  local left
  [[ -n "${UPGRADE_HALT}" ]] || { echo "${UPGRADE_START_MS}"; return; }
  left=$((UPGRADE_HALT - $(now_ms)))
  ((left < UPGRADE_START_MS)) || left="${UPGRADE_START_MS}"
  ((left > 0)) || left=1
  echo "${left}"
}

# upgrade_read_herdr — read herdr's agent list for the round (UPGRADE_HERDR), within UPGRADE_READ_MS;
# fails, keeping none, when herdr gives no list it can parse, and when the deadline cuts the read off,
# which it says on its own line. A herdr that is a function of the caller's keeps its own deadline,
# as upgrade_herdr's does.
upgrade_read_herdr() {
  local rc=0
  if declare -F herdr >/dev/null; then UPGRADE_HERDR="$(herdr agent list </dev/null 2>/dev/null)" || rc=$?
  else UPGRADE_HERDR="$(within "$(upgrade_read_s)" herdr agent list </dev/null 2>/dev/null)" || rc=$?; fi
  if [[ ${rc} -eq 0 ]] && json 'len(d["result"]["agents"])' <<< "${UPGRADE_HERDR}" >/dev/null 2>&1; then return 0; fi
  [[ ${rc} -ne ${UPGRADE_READ_CUT} ]] || echo "herdr agent list did not answer within $(upgrade_read_said), so this read of it failed"
  UPGRADE_HERDR=""
  return 1
}

# upgrade_read_s — UPGRADE_READ_MS in seconds, to the millisecond, as within takes it.
upgrade_read_s() { printf '%d.%03d\n' $((UPGRADE_READ_MS / 1000)) $((UPGRADE_READ_MS % 1000)); }

# upgrade_read_said — UPGRADE_READ_MS as a line says it: 20s, or 2.500s.
upgrade_read_said() { local s; s="$(upgrade_read_s)"; printf '%ss\n' "${s%.000}"; }

# upgrade_herdr — herdr's agent list: the round's copy (UPGRADE_HERDR) while a round runs, else read
# now, within UPGRADE_READ_MS; a read the deadline cuts off fails, and says so on stderr, which the
# run's log takes, so its stdout stays a list or nothing. A caller whose herdr is a function of its
# own (the _next-reads arm's, for a report's deadline) keeps it: within would run the program past it.
upgrade_herdr() {
  local rc=0
  [[ -z "${UPGRADE_HERDR}" ]] || { printf '%s\n' "${UPGRADE_HERDR}"; return 0; }
  if declare -F herdr >/dev/null; then herdr agent list </dev/null 2>/dev/null; return; fi
  within "$(upgrade_read_s)" herdr agent list </dev/null 2>/dev/null || rc=$?
  [[ ${rc} -ne ${UPGRADE_READ_CUT} ]] || echo "herdr agent list did not answer within $(upgrade_read_said), so this read of it failed" >&2
  return "${rc}"
}

# upgrade_held_why <epic> <hold> — why a builder of <epic> was held, from its upgrade_hold: `review
# <name>`, its review agent stayed busy; else its conductor's state read gave no answer (noanswer-),
# it wrote its handover but stayed busy, or it wrote none.
upgrade_held_why() {
  local f
  [[ "$2" != "review "* ]] || { echo "its review agent ${2#review } stayed busy"; return; }
  [[ ! -e "${UPGRADE_DIR}/noanswer-$(conductor_name "$1")" ]] || { echo "its conductor's state read gave no answer"; return; }
  f="$(cat "${UPGRADE_DIR}/hand-$(conductor_name "$1")" 2>/dev/null)" || f=""
  if [[ -n "${f}" && -s "${f}" ]]; then echo "its conductor wrote its handover but stayed busy"; else echo "its conductor wrote no handover"; fi
}

# upgrade_end <want> <version> — at the end of the wait: each conductor asked for its handover is read
# again: one marked ready may have gone busy since, and one whose session is gone is done with
# (upgrade_conductor_gone: skipped as closed once its handover is in, else left), so it holds no
# builder and is told nothing. Each builder still waiting is left, then each conductor idle with its
# handover in is moved (upgrade_conductor), but one that a swarm.sh merge started from its pane still
# runs in (upgrade_pane_merging) is told to carry on as before and left for that merge; one whose handover is not, or that
# stayed busy after it, is told to carry on as before, by prompt once it is idle (UPGRADE_GRACE_MS
# more), since one that ended its turn reads no inbox, else by a note, and left. When herdr's list
# cannot be read then, the last round's (list) stands in, so no agent still waiting is missed.
upgrade_end() {
  local list name pane role cur e h
  if upgrade_reread "$1" "$2"; then list="$(upgrade_open < "${UPGRADE_DIR}/list")"
  elif [[ -e "${UPGRADE_DIR}/list" ]]; then
    echo "herdr's agent list could not be read at the end; the last round's names the agents" >> "${UPGRADE_DIR}/summary"
    list="$(upgrade_open < "${UPGRADE_DIR}/list")"
  else echo "herdr's agent list could not be read during the run, so no agent was moved" >> "${UPGRADE_DIR}/summary"; list=""; fi
  UPGRADE_HERDR=""   # each state read from here on asks herdr afresh: the end may wait minutes
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" == conduct && -e "${UPGRADE_DIR}/hand-${name}" ]] || continue
    case "$(upgrade_state "${name}" "${pane}" </dev/null)" in
      idle) ;;
      gone) upgrade_conductor_gone "${name}" "${pane}" ;;
      *) rm -f "${UPGRADE_DIR}/ready-${name}" ;;
    esac
  done <<< "${list}"
  list="$(upgrade_open <<< "${list}")"   # less a conductor that went: it holds no builder, and is told nothing
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" != conduct && "${cur}" == old ]] || continue
    e="$(upgrade_epic "${name}" "${role}")"
    h="$(upgrade_hold "${e}" "${list}" "$(upgrade_reviewer "${name}" "${role}")")"
    [[ -n "${h}" ]] || h="$(cat "${UPGRADE_DIR}/rheld-${name}" 2>/dev/null)" || h=""   # held by it in the last round
    if [[ -z "${h}" && -s "${UPGRADE_DIR}/mheld-${name}" ]]; then
      upgrade_left "${name}" "$(upgrade_merge_why "$(cat "${UPGRADE_DIR}/mheld-${name}")")"
    elif [[ -z "${h}" ]]; then upgrade_left "${name}" "still busy at the end of the wait"
    else upgrade_left "${name}" "$(upgrade_held_why "${e}" "${h}")"; fi
  done <<< "${list}"
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && "${role}" == conduct ]] || continue
    if [[ ! -e "${UPGRADE_DIR}/hand-${name}" ]]; then   # never asked: first seen now, or no round read herdr
      [[ "${cur}" != old ]] || upgrade_left "${name}" "not reached before the end of the wait, never asked for a handover"
      continue
    fi
    h=""; [[ ! -e "${UPGRADE_DIR}/ready-${name}" ]] || h="$(upgrade_pane_merging "${pane}")"
    if [[ -n "${h}" ]]; then   # a restart would end the merge running in its pane: told to carry on, and left for it
      upgrade_say "${name}" "${pane}" "swarm.sh upgrade did not move you, as a swarm.sh merge you started still runs: ignore its request, and carry on as before, on the version you run." </dev/null \
        || echo "${name}: could not be told to carry on; tell it by hand" >> "${UPGRADE_DIR}/summary"
      rm -f "$(upgrade_paused "${name}")"
      upgrade_left "${name}" "$(upgrade_merge_why "${h}")"
      continue
    fi
    if [[ -e "${UPGRADE_DIR}/ready-${name}" ]]; then upgrade_conductor "${name}" "${pane}" "${cur}" "$2" 0 && continue; fi
    upgrade_idle "${name}" "${pane}" $(($(now_ms) + UPGRADE_GRACE_MS)) </dev/null || true
    upgrade_say "${name}" "${pane}" "swarm.sh upgrade gave up waiting for your handover: ignore its request, and carry on as before, on the version you run." </dev/null || true
    rm -f "$(upgrade_paused "${name}")"
    if [[ -s "$(cat "${UPGRADE_DIR}/hand-${name}")" ]]; then upgrade_left "${name}" "still busy after its handover at the end of the wait, told to carry on as before"
    else upgrade_left "${name}" "no handover by the end of the wait, told to carry on as before"; fi
  done <<< "${list}"
}

# upgrade_open — upgrade_list's lines on stdin, but those of the agents this run already moved, left
# or skipped as closed.
upgrade_open() {
  local l
  while IFS= read -r l; do
    [[ -n "${l}" && ! -e "${UPGRADE_DIR}/done-${l%%$'\t'*}" && ! -e "${UPGRADE_DIR}/left-${l%%$'\t'*}" && ! -e "${UPGRADE_DIR}/kept-${l%%$'\t'*}" && ! -e "${UPGRADE_DIR}/closed-${l%%$'\t'*}" && ! -e "${UPGRADE_DIR}/storygone-${l%%$'\t'*}" ]] || continue
    printf '%s\n' "${l}"
  done
}

# upgrade_skip_closed <want> — the closed check, run once, after the run's `will move:` line, over
# the first round's read of herdr's list (UPGRADE_HERDR, the run's list, kept in herdr.json) and one
# read of Claude Code's (claude_agents within UPGRADE_READ_MS, kept in claude.json). The binary's
# _upgrade-closed entry (cmd/swarm/upgrade_closed.go, internal/upgradeclosed) reads both once for every
# agent, in place of several processes for each, and names each agent in the list whose Claude session
# reads gone, and each Claude agent in <want> (empty: any) that a tab record in .swarm/state puts in a
# pane while herdr lists it in none of this project's: its pane was closed outside swarm.sh, which
# drops a pane's record when it closes one. Each is skipped as closed (upgrade_closed), its epic kept
# (upgrade_epic) so its conductor hears of it (upgrade_about). A Claude Code list that cannot be read,
# that is no list, or that the deadline cuts off skips no session as gone, and says so; a cut says so
# at once too. A check that cannot run skips no agent at all, and says so.
upgrade_skip_closed() {
  local name role pane sid out rc=0 why="" d="${UPGRADE_DIR}" claude="${UPGRADE_DIR}/claude.json"
  printf '%s\n' "${UPGRADE_HERDR}" > "${d}/herdr.json"
  if [[ -s "${d}/list" ]]; then
    claude_agents /dev/null "$(upgrade_read_s)" > "${claude}" </dev/null || rc=$?
    if [[ ${rc} -eq ${UPGRADE_READ_CUT} ]]; then
      why="did not answer within $(upgrade_read_said)"
      echo "claude agents --json ${why}, so the closed check skips no agent for a gone session"
    elif [[ ${rc} -ne 0 ]]; then why="could not be read"; fi
  else claude=-; fi   # no agent in the list, so no session to read
  [[ -z "${why}" ]] || claude=-
  rc=0
  out="$(binary_run _upgrade-closed "${AGENTS_LOG}" "${RESUME_DIR}" "${STATE_DIR}" "${d}/list" "${d}/herdr.json" "${claude}" \
    "$1" "${HERDR_PANE_ID:-}" "$(conductor_name backlog)" </dev/null)" || rc=$?
  case "${rc}" in
    0) ;;
    "${UPGRADE_CLOSED_UNREAD}") why="could not be read" ;;   # read, but no list
    *) echo "the closed check could not run (exit ${rc}), so it skipped no agent as closed" >> "${d}/summary" ;;
  esac
  [[ -z "${why}" ]] || echo "Claude Code's list of its sessions ${why} before the first round, so the closed check skipped no agent for a gone session" >> "${d}/summary"
  while IFS=$'\t' read -r name role pane sid; do
    [[ -n "${name}" ]] || continue
    upgrade_epic "${name}" "${role}" >/dev/null; upgrade_closed "${name}" "${pane}" "${sid}"
  done <<< "${out}"
}

# upgrade_closed <name> <pane> [session] — this run skips <name> as closed: its pane or its Claude
# session is gone, so it is never waited on, sent a key or restarted, and counts as neither moved nor
# left; upgrade_tally names it, once, on its `skipped (closed):` line. Its marker holds the agent it
# saw, <pane> and its session, [session] when the closed check found it, else upgrade_ident's, so a new
# agent under the name is not skipped with it (upgrade_reopen).
upgrade_closed() {
  [[ ! -e "${UPGRADE_DIR}/closed-$1" ]] || return 0
  if [[ $# -gt 2 ]]; then printf '%s %s\n' "$2" "$3"; else upgrade_ident "$1" "$2"; fi > "${UPGRADE_DIR}/closed-$1"
  printf ' %s' "$1" >> "${UPGRADE_DIR}/closed"
}

# upgrade_ident <name> <pane> — the agent <name> in <pane>: the pane and its session, the one herdr
# has there now (upgrade_sid) or else agents.tsv's (recorded_session), space-separated.
upgrade_ident() {
  local sid
  sid="$(upgrade_sid "$1" "$2" </dev/null)"
  printf '%s %s\n' "$2" "${sid:-$(recorded_session "$1")}"
}

# upgrade_reopen — for each agent in the run's list (list) skipped as closed whose pane or session is
# not the one its marker saw (upgrade_ident), as when its conductor started a new agent under its
# name: drop the marker, a conductor's handover records with it, and the name from the `skipped
# (closed):` line, so this run moves the new one (a conductor asked for its own handover first), and
# say so in the summary. The conductors it reopens go in UPGRADE_REOPENED.
upgrade_reopen() {
  local name pane role cur n names was
  UPGRADE_REOPENED=""
  while IFS=$'\t' read -r name pane role cur; do
    [[ -n "${name}" && -e "${UPGRADE_DIR}/closed-${name}" ]] || continue
    [[ "$(cat "${UPGRADE_DIR}/closed-${name}")" != "$(upgrade_ident "${name}" "${pane}")" ]] || continue
    # A conductor's handover state was the closed one's: the new one is asked for its own (upgrade_ask).
    rm -f "${UPGRADE_DIR}/closed-${name}" "${UPGRADE_DIR}/hand-${name}" "${UPGRADE_DIR}/asked-${name}" "${UPGRADE_DIR}/ready-${name}"
    was=(); read -r -a was < "${UPGRADE_DIR}/closed" || true
    names=""
    for n in "${was[@]}"; do [[ "${n}" == "${name}" ]] || names+=" ${n}"; done
    printf '%s' "${names}" > "${UPGRADE_DIR}/closed"
    echo "${name}: a new agent in pane ${pane} took its name after it was skipped as closed, so it is moved" >> "${UPGRADE_DIR}/summary"
    [[ "${role}" != conduct ]] || UPGRADE_REOPENED+=" ${name}"
  done < "${UPGRADE_DIR}/list"
}

# upgrade_moved <name> <line> / upgrade_left <name> <why> — this run is done with <name>: moved, or
# left on its old version for <why>; its line goes in the summary upgrade prints at the end. One
# already on this version (a conductor paused for its builders) is never left: it is kept, named
# with <why>, and fails nothing. One whose fresh start had not finished (its freshrun- file,
# upgrade_fresh's) is left, whatever version restart recorded, on its own line.
# upgrade_moved also logs `moved: <line>` at once, its -> written as to, so a log shows each agent as
# it moves and not only in the summary at the end.
upgrade_moved() { : > "${UPGRADE_DIR}/done-$1"; echo "$2" >> "${UPGRADE_DIR}/summary"; echo "moved: ${2/ -> / to }"; }
upgrade_left() {
  if [[ -e "${UPGRADE_DIR}/freshrun-$1" ]]; then
    rm -f "${UPGRADE_DIR}/freshrun-$1"; : > "${UPGRADE_DIR}/left-$1"
    echo "$1: not moved, its fresh start did not finish: $2" >> "${UPGRADE_DIR}/summary"; return 0
  fi
  if [[ "$(agent_version "$1")" == "${UPGRADE_NEW}" ]]; then
    : > "${UPGRADE_DIR}/kept-$1"; echo "$1: already on ${UPGRADE_NEW}: $2" >> "${UPGRADE_DIR}/summary"; return 0
  fi
  : > "${UPGRADE_DIR}/left-$1"; echo "$1: left on $(agent_version "$1"): $2" >> "${UPGRADE_DIR}/summary"
}

# upgrade_stories <name> builder|either — the rows of the round's table of the board's stories
# (stories, which upgrade_reread has the binary's _upgrade-round stories make) whose builder is <name>,
# or with either whose builder or review agent is: slug, builder, review agent and epic (backlog for
# none), tab-separated, in the board's order. One process per lookup: bash once ran agent_name on
# every story's slug for each agent, and on a board of 656 stories with 117 closed agents the run
# asked no agent for anything in 31 minutes.
upgrade_stories() {
  local either=""
  [[ "$2" != either ]] || either=1
  awk -F'\t' -v n="$1" -v either="${either}" '$2 == n || (either && $3 == n)' "${UPGRADE_DIR}/stories" 2>/dev/null || true
}

# upgrade_unanswered <name> <state> — the bound on an agent whose state read gives no answer. While
# <state> is unknown, the binary's _upgrade-round unanswered keeps when <name> first read so (its
# unanswered- file) and counts the reads, and once 5 unknown reads in a row have come over at least
# 5 rounds (internal/upgraderound's UnansweredRounds), <name> is left: logged `not moved: <name> (<why>)` at
# once, named in the summary, and marked noanswer-, so as a review agent it no longer holds its
# builder (upgrade_review_busy); this then succeeds. Any other state clears the mark. It fails while
# the agent is still waited on, and when the binary cannot answer, so the agent waits as before.
upgrade_unanswered() {
  local why
  [[ "$2" == unknown ]] || { rm -f "${UPGRADE_DIR}/unanswered-$1"; return 1; }
  why="$(binary_run _upgrade-round unanswered "${UPGRADE_DIR}" "$1" "$(upgrade_round_ms)" </dev/null)" || return 1
  [[ -n "${why}" ]] || return 1
  echo "not moved: $1 (${why})"
  : > "${UPGRADE_DIR}/noanswer-$1"
  upgrade_left "$1" "${why}"
}

# upgrade_epic <name> <role> — the epic whose conductor <name> answers to, kept for the run: a
# conductor's own (conduct_epic), a builder's or review agent's story's (upgrade_stories; backlog:
# none), - for one with no story.
upgrade_epic() {
  local f="${UPGRADE_DIR}/epic-$1" s="" e=-
  [[ ! -s "${f}" ]] || { cat "${f}"; return; }
  if [[ "$2" == conduct ]]; then e="$(conduct_epic "$1")"
  else
    IFS=$'\t' read -r s _ _ e <<< "$(upgrade_stories "$1" either)" || true
    [[ -n "${s}" ]] || e=-
  fi
  echo "${e}" > "${f}"
  echo "${e}"
}

# upgrade_hold <epic> <list> [reviewer] — whether a builder of <epic> waits: left when its conductor
# was left (or kept) with no handover, wait while the conductor is in <list> (upgrade_list, not yet
# moved) and not idle with its handover in this round (ready-); else, as when the conductor left
# herdr's list (gone-), so none is left to act on them, `review <reviewer>` while the builder's
# review agent (upgrade_reviewer), which reviews its PR, is busy (upgrade_review_busy), left or not;
# else nothing.
upgrade_hold() {
  local c
  if [[ "$1" != - ]]; then
    c="$(conductor_name "$1")"
    if [[ ! -e "${UPGRADE_DIR}/ready-${c}" && ! -e "${UPGRADE_DIR}/gone-${c}" ]]; then
      if [[ -e "${UPGRADE_DIR}/left-${c}" || -e "${UPGRADE_DIR}/kept-${c}" ]]; then echo left; return 0; fi
      if grep -q "^${c}"$'\t' <<< "$2"; then echo wait; return 0; fi   # loose-match: ok conductor names are [a-z0-9_-], anchored by ^ and a tab
    fi
  fi
  ! upgrade_review_busy "${3:-}" || echo "review $3"
}

# upgrade_reviewer <name> <role> — the agent name of the review agent of the story whose builder is
# <name> (agent_name of review-<slug>, exact, from upgrade_stories), kept for the run; nothing for an
# agent in no builder role, or with no story.
upgrade_reviewer() {
  local f="${UPGRADE_DIR}/reviewer-$1" r=""
  [[ " ${BUILDER_ROLES} " == *" $2 "* ]] || return 0
  [[ ! -e "${f}" ]] || { cat "${f}"; return; }
  IFS=$'\t' read -r _ _ r _ <<< "$(upgrade_stories "$1" builder)" || true
  echo "${r}" > "${f}"
  echo "${r}"
}

# upgrade_review_busy <reviewer> — succeed while <reviewer> is in the run's last read of its agents
# (list, a Claude agent) on its old version, not moved since, and neither idle nor gone (upgrade_state).
# One left on its old version still holds: it is still reviewing its builder's PR. A codex review agent
# is in no list, so it holds nothing; one skipped as closed (upgrade_closed) holds nothing either, and
# its state is not read. Nor does one left because its state read gave no answer (noanswer-,
# upgrade_unanswered): its unknown would hold the builder to the end of the wait.
# A known state it reads clears the reviewer's unanswered- mark, as its own read in the round does.
upgrade_review_busy() {
  local name pane role cur st
  [[ -n "$1" && -f "${UPGRADE_DIR}/list" && ! -e "${UPGRADE_DIR}/done-$1" && ! -e "${UPGRADE_DIR}/kept-$1" && ! -e "${UPGRADE_DIR}/closed-$1" && ! -e "${UPGRADE_DIR}/storygone-$1" && ! -e "${UPGRADE_DIR}/noanswer-$1" ]] || return 1
  while IFS=$'\t' read -r name pane role cur; do
    [[ "${name}" == "$1" && "${cur}" == old ]] || continue
    st="$(upgrade_state "${name}" "${pane}" </dev/null)"
    # A known state here is an answer too, so the bound counts only reads with none between (upgrade_unanswered).
    [[ "${st}" == unknown ]] || rm -f "${UPGRADE_DIR}/unanswered-$1"
    case "${st}" in idle|gone) return 1 ;; *) return 0 ;; esac
  done < "${UPGRADE_DIR}/list"
  return 1
}

# upgrade_merging <name> <pane> — the URL of the first PR of review agent <name>'s story (its prs:) that a
# swarm.sh merge still holds, else upgrade_pane_merging's for <pane>, or nothing. A merge claims its PR for its pid as it starts and lets go as
# it ends (the binary's _merge-waiter claim): the claim is .swarm/merge-waiters/<owner>/<repo>/<n>, the repo in lower case,
# "<pid> <start> <command>", as the binary's _merge-waiter writes it. A claim holds while its pid runs.
# A pid reused after its merge died can hold the agent too, but no longer than the run's time limit.
# This is a small bash fix: the port-upgrade epic carries it into Go, where merge.Waiter's Waiting reads
# the claim.
upgrade_merging() {
  local slug f u pid
  slug="$(awk -F'\t' -v n="$1" '$3 == n { print $1; exit }' "${UPGRADE_DIR}/stories" 2>/dev/null)" || slug=""
  f="${BOARD}/stories/${slug}.md"
  if [[ -n "${slug}" && -f "${f}" ]]; then
    for u in $(story_prs "${f}"); do
      [[ "${u}" =~ ^https://github[.]com/([^/]+)/([^/]+)/pull/([0-9]+)$ ]] || continue
      f="$(printf '%s/%s' "${BASH_REMATCH[1]}" "${BASH_REMATCH[2]}" | tr '[:upper:]' '[:lower:]')/${BASH_REMATCH[3]}"
      read -r pid _ 2>/dev/null < "${PROJECT_DIR}/.swarm/merge-waiters/${f}" || continue
      [[ "${pid}" =~ ^[1-9][0-9]*$ ]] || continue
      kill -0 "${pid}" 2>/dev/null || continue
      echo "${u}"
      return 0
    done
  fi
  upgrade_pane_merging "$2"
}

# UPGRADE_WALK_MAX: how many parents upgrade_pane_merging walks up from a claim's pid before it stops,
# so a parent cycle in one ps read (pids reused while ps ran) cannot loop.
UPGRADE_WALK_MAX=64

# upgrade_pane_merging <pane> — the URL of the PR a live swarm.sh merge claim (upgrade_merging's)
# names when that merge runs in <pane>, whatever the agent's role or its story's prs: line, so a
# restart would end it: the claim's pid, or a parent of it up ps's chain, is the pane's shell, the
# shell_pid herdr pane process-info gives for <pane> (the read internal/testrun's Running makes). Pids only, never an
# agent's name. herdr and ps are read only while a claim's pid runs, so a round with no merge running
# reads nothing more. When the pane's info or ps cannot be read, the info names no shell or the walk fails, while a
# claim's pid runs, it prints that claim's URL then ` unread` (fail closed: the merge may be this
# pane's). Nothing when no live claim is the pane's. upgrade_merge_why says either for upgrade_end.
upgrade_pane_merging() {
  local f pid urls="" pids="" info shell="" ps rc=0 hit re='"shell_pid"[[:space:]]*:[[:space:]]*([1-9][0-9]*)'
  for f in "${PROJECT_DIR}"/.swarm/merge-waiters/*/*/*; do
    [[ -f "${f}" ]] || continue
    read -r pid _ 2>/dev/null < "${f}" || continue
    [[ "${pid}" =~ ^[1-9][0-9]*$ ]] || continue
    kill -0 "${pid}" 2>/dev/null || continue
    f="${f#"${PROJECT_DIR}/.swarm/merge-waiters/"}"
    [[ "${f}" =~ ^([^/]+)/([^/]+)/([0-9]+)$ ]] || continue
    urls+="https://github.com/${BASH_REMATCH[1]}/${BASH_REMATCH[2]}/pull/${BASH_REMATCH[3]} "; pids+="${pid} "
  done
  [[ -n "${pids}" ]] || return 0
  if declare -F herdr >/dev/null; then info="$(herdr pane process-info --pane "$1" </dev/null 2>/dev/null)" || rc=$?
  else info="$(within "$(upgrade_read_s)" herdr pane process-info --pane "$1" </dev/null 2>/dev/null)" || rc=$?; fi
  [[ ${rc} -ne 0 || ! "${info}" =~ ${re} ]] || shell="${BASH_REMATCH[1]}"   # loose-match: ok re is a fixed pattern, set on the local line
  if [[ -z "${shell}" ]] || ! ps="$(ps -A -o pid=,ppid= 2>/dev/null)" || [[ -z "${ps}" ]]; then
    echo "${urls%% *} unread"; return 0
  fi
  hit="$(awk -v s="${shell}" -v c="${pids}" -v max="${UPGRADE_WALK_MAX}" '
    { up[$1 + 0] = $2 + 0 }
    END {
      n = split(c, a, " ")
      for (i = 1; i <= n; i++) {
        x = a[i] + 0
        for (k = 0; k <= max && x > 0; k++) { if (x == s + 0) { print i; exit }; x = (x in up) ? up[x] : 0 }
      }
    }' <<< "${ps}")" || { echo "${urls%% *} unread"; return 0; }
  [[ -n "${hit}" ]] || return 0
  awk -v i="${hit}" '{ print $i }' <<< "${urls}"
}

# upgrade_merge_why <hold> — why an agent upgrade_merging held is left at the end of the wait, from its
# hold: `<URL>`, or `<URL> unread` when its pane's processes could not be read.
upgrade_merge_why() {
  if [[ "$1" == *" unread" ]]; then
    echo "a swarm.sh merge of ${1% unread} still ran at the end of the wait, and its pane's processes could not be read to tell whether that merge ran there"
  else echo "its swarm.sh merge of $1 still ran at the end of the wait"; fi
}

# upgrade_ask <conductor> <pane> <epic> <version> — where the conductor is with its handover. The
# first time, its env: names are checked (refused: it is left, asked for nothing), then it is asked
# (upgrade_request). One asked by note, in its inbox, that is idle with no handover is asked again by
# prompt. Ready while the file is written and it is idle, read again each round, since an ended turn
# reads idle while a background watch can still wake it. One whose session is gone is skipped as
# closed (upgrade_closed) once its handover is written, and left at once before that. One whose state
# read gives no answer for 5 rounds is left (upgrade_unanswered), unpaused and told to carry on as
# before; its builders are left with it. Fails while it waits.
upgrade_ask() {
  local d="${UPGRADE_DIR}" names day file n=1 st
  if [[ ! -e "${d}/hand-$1" ]]; then
    names="$(upgrade_env "$1" conduct "$3")" || { upgrade_left "$1" "asked for no handover: ${names}"; return 0; }
    day="$(date +%F)"; file="${PROJECT_DIR}/.swarm/handover-$3-${day}.md"
    while [[ -e "${file}" ]]; do n=$((n + 1)); file="${PROJECT_DIR}/.swarm/handover-$3-${day}-${n}.md"; done
    echo "${file}" > "${d}/hand-$1"
    upgrade_request "$1" "$2" "$4" || { rm -f "$(upgrade_paused "$1")"; upgrade_left "$1" "could not be asked for a handover"; return 0; }
  fi
  : > "$(upgrade_paused "$1")" || true
  st="$(upgrade_state "$1" "$2")"
  if upgrade_unanswered "$1" "${st}"; then   # left: unpaused, and told to carry on, as at the end of the wait
    rm -f "$(upgrade_paused "$1")" "${d}/ready-$1"
    upgrade_say "$1" "$2" "swarm.sh upgrade could not read your state, so it does not move you: ignore its request, and carry on as before, on the version you run." \
      || echo "$1: could not be told to carry on; tell it by hand" >> "${d}/summary"
    return 0
  fi
  case "${st}" in
    gone) upgrade_conductor_gone "$1" "$2"; return 0 ;;
    idle) if [[ -s "$(cat "${d}/hand-$1")" ]]; then : > "${d}/ready-$1"; return 0; fi
          [[ "$(cat "${d}/asked-$1")" != note ]] || upgrade_request "$1" "$2" "$4" || true ;;
  esac
  rm -f "${d}/ready-$1"
  return 1
}

# upgrade_conductor_gone <conductor> <pane> — the asked conductor's Claude session is gone: its pause
# and ready markers go, and it is skipped as closed (upgrade_closed, for the agent in <pane>) once its
# handover is written, else left, as one that wrote none.
upgrade_conductor_gone() {
  rm -f "$(upgrade_paused "$1")" "${UPGRADE_DIR}/ready-$1"
  if [[ -s "$(cat "${UPGRADE_DIR}/hand-$1")" ]]; then upgrade_closed "$1" "$2"; else upgrade_left "$1" "its Claude session is gone, so it wrote no handover"; fi
}

# upgrade_request <conductor> <pane> <version> — mark it paused (upgrade_paused), then ask it
# (upgrade_say) to write its handover to its file and end its turn; asked- keeps whether that went as
# a prompt or a note.
upgrade_request() {
  local rc=0
  { mkdir -p "${PROJECT_DIR}/.swarm/inbox" && : > "$(upgrade_paused "$1")"; } || return 1
  upgrade_say "$1" "$2" "swarm.sh upgrade is moving this epic's agents to swarm-dev $3, restarting each with --resume, so it keeps its context. Write a handover to $(cat "${UPGRADE_DIR}/hand-$1"): each open PR with its review round, what its builder still owes, and any findings you have not sent. Then end your turn: start nothing and run no wait or watch until upgrade tells you to carry on." || rc=$?
  echo "${UPGRADE_SAID}" > "${UPGRADE_DIR}/asked-$1"
  return "${rc}"
}

# upgrade_restart <name> <pane> <role> <version> <end-ms> [then] — restart <name> (upgrade_one) and
# tell it (upgrade_told) in a subshell, so a die stops that agent alone; a builder upgrade_one started
# fresh (its fresh- file) is told nothing, as its new brief names this version; its env: names first, before
# anything is sent. A die's message is why it is left, with upgrade_one's resume hint once its claude
# has exited (upgrade_hint). Exits 2, leaving nothing, when the agent was busy by <end-ms>. One whose
# session is gone by upgrade_one's own idle check (its closing- file) is skipped as closed
# (upgrade_closed), not left, and it exits 0.
upgrade_restart() {
  local why="${UPGRADE_DIR}/why" w
  rm -f "${why}" "${UPGRADE_DIR}/hint-$1" "${UPGRADE_DIR}/busy-$1" "${UPGRADE_DIR}/closing-$1" "${UPGRADE_DIR}/fresh-$1" "${UPGRADE_DIR}/freshrun-$1"
  # shellcheck disable=SC2034 # DIE_FILE and DIE_LEVEL are die's, this subshell's own
  if ( DIE_FILE="${why}"; DIE_LEVEL="${BASH_SUBSHELL}"
       names="$(upgrade_env "$1" "$3" "$(upgrade_epic "$1" "$3")")" || die "$1: ${names}, left on $(agent_version "$1")"
       upgrade_one "$1" "$2" "${names}" "$4" "$5"
       [[ -e "${UPGRADE_DIR}/fresh-$1" ]] || upgrade_told "$1" "$2" "$4" "${6:-}" ) </dev/null; then return 0; fi
  if [[ -e "${UPGRADE_DIR}/busy-$1" ]]; then rm -f "${UPGRADE_DIR}/busy-$1"; return 2; fi
  if [[ -e "${UPGRADE_DIR}/closing-$1" ]]; then rm -f "${UPGRADE_DIR}/closing-$1"; upgrade_closed "$1" "$2"; return 0; fi
  w="$(cat "${why}" 2>/dev/null)" || w=""
  w="${w#"$1: "}"
  upgrade_left "$1" "$(sed -E 's/[,;] (left )?on [^ ]+$//' <<< "${w:-its restart failed}")$(upgrade_hint "$1")"
  return 1
}

# upgrade_conductor <conductor> <pane> <old|new> <version> <end-ms> — move a conductor whose handover
# is in, told its handover and which of its builders were restarted, left or skipped as closed
# (upgrade_about): restarted
# (upgrade_restart), or, already on <version>, only told to carry on. One whose restart failed while
# its claude still runs (it ended its turn for upgrade) is told to carry on where it is; one whose
# claude exited got its resume hint from upgrade_one. Exits 2, still paused, when it was busy by
# <end-ms>.
upgrade_conductor() {
  local hand about rc=0
  hand="$(cat "${UPGRADE_DIR}/hand-$1")"
  about="$(upgrade_about "$(upgrade_epic "$1" conduct)" "$4")"
  if [[ "$3" == new ]]; then
    if upgrade_say "$1" "$2" "swarm.sh upgrade is done with your builders. ${about} Your handover is ${hand}. Carry on where you stopped." </dev/null; then
      upgrade_moved "$1" "$1: already on $4, told to carry on"
    else upgrade_left "$1" "could not be told to carry on; tell it by hand"; fi
  else
    rc=0; upgrade_restart "$1" "$2" conduct "$4" "$5" "Your handover is ${hand}. ${about} Carry on where you stopped." || rc=$?
    [[ ${rc} -ne 2 ]] || return 2
  fi
  if [[ ${rc} -eq 1 ]] && upgrade_flags "$2" >/dev/null </dev/null; then
    upgrade_say "$1" "$2" "swarm.sh upgrade could not restart you, so you stay on the version you run. ${about} Your handover is ${hand}. Carry on where you stopped." </dev/null \
      || echo "$1: could not be told to carry on; tell it by hand" >> "${UPGRADE_DIR}/summary"
  fi
  rm -f "$(upgrade_paused "$1")"   # once it has been told to carry on, whichever way
}

# upgrade_about <epic> <version> — the line that tells <epic>'s conductor which of its builders this
# run restarted, which it left and, when it skipped any as closed (upgrade_closed), which.
upgrade_about() {
  local f n c moved="" left="" closed=""
  c="$(conductor_name "$1")"
  for f in "${UPGRADE_DIR}"/epic-*; do
    n="${f##*/epic-}"
    [[ -e "${f}" && "${n}" != "${c}" && "$(cat "${f}")" == "$1" ]] || continue
    [[ ! -e "${UPGRADE_DIR}/done-${n}" ]] || moved+=" ${n}"
    [[ ! -e "${UPGRADE_DIR}/left-${n}" ]] || left+=" ${n}"
    [[ ! -e "${UPGRADE_DIR}/closed-${n}" ]] || closed+=" ${n}"
  done
  echo "Builders restarted on swarm-dev $2:${moved:- none}. Left on their old version:${left:- none}.${closed:+ Skipped as closed:${closed}.}"
}

# upgrade_want <epic>|backlog — the agent names upgrade moves, space-separated with a space each side:
# the conductor and, for each story of <epic> (backlog: with no epic), its builder and review agent.
# Empty with no argument: every agent.
upgrade_want() {
  local f e="$1" want
  [[ -n "$1" ]] || return 0
  [[ "${e}" != backlog ]] || e=""
  want=" $(conductor_name "$1") "
  while IFS= read -r f; do
    [[ "$(fm "${f}" epic)" == "${e}" ]] || continue
    f="$(basename "${f}" .md)"; want+="$(agent_name "${f}") $(agent_name "review-${f}") "
  done < <(board stories)
  echo "${want}"
}

# upgrade_list <want> <version> — each agent named in <want> (upgrade_want; empty: any) whose newest
# agents.tsv line is a Claude one, that herdr holds in a pane recorded here (one read, upgrade_herdr),
# and not this one, in start order: name, pane, role and old or new (already on <version>),
# tab-separated.
upgrade_list() {
  local name role kind pane panes n p
  panes="$(upgrade_herdr | SWARM_PANES="$(own_panes)" json '"\n".join("%s %s" % (a.get("name"), a.get("pane_id")) for a in d["result"]["agents"] if a.get("name") and a.get("pane_id") in e["SWARM_PANES"].split())' 2>/dev/null)" || panes=""
  while read -r name role kind; do
    [[ "${kind}" == claude && ( -z "$1" || "$1" == *" ${name} "* ) ]] || continue
    pane=""
    while read -r n p; do [[ "${n}" != "${name}" ]] || { pane="${p}"; break; }; done <<< "${panes}"
    [[ -n "${pane}" && "${pane}" != "${HERDR_PANE_ID:-}" ]] || continue
    printf '%s\t%s\t%s\t%s\n' "${name}" "${pane}" "${role}" "$(if [[ "$(agent_version "${name}")" == "$2" ]]; then echo new; else echo old; fi)"
  done < <(awk -F'\t' 'NF == 7 { r[$3] = $2; k[$3] = $4; if (!($3 in o)) o[$3] = n++ }
    END { for (x in r) print o[x], x, r[x], k[x] }' "${AGENTS_LOG}" 2>/dev/null | sort -n | cut -d' ' -f2-)
}

# upgrade_say <conductor> <pane> <text> — send a conductor <text>: a prompt when it is idle
# (upgrade_state), else a note in its inbox, which it reads after its wait; UPGRADE_SAID says which.
upgrade_say() {
  local f rc=0
  f="$(mktemp "${TMPDIR:-/tmp}/swarm-upgrade.XXXXXX")" || return 1
  printf '%s\n' "$3" > "${f}"
  if [[ "$(upgrade_state "$1" "$2")" == idle ]]; then UPGRADE_SAID=prompt; (deliver_prompt "$1" "${f}" "$2") >&2 || rc=$?
  else UPGRADE_SAID=note; (tell_agent "$1" note "${f}") >/dev/null || rc=$?; fi
  rm -f "${f}"
  return "${rc}"
}

# agent_version <name> — the version the agent holding <name> started on (a start's record, upgrade_told),
# or unknown when none is recorded.
agent_version() {
  local v
  v="$(cat "${VERSIONS_DIR}/$1" 2>/dev/null)" || v=""
  echo "${v:-unknown}"
}

# upgrade_told <name> <pane> <version> [then] — tell a restarted agent this version's swarm.sh path,
# which its brief names under the old root, that the restart stopped its background commands, then
# [then] (a conductor's handover and its builders), else that it goes on as before. Only then is it
# on <version>: its old and new version go in the summary (upgrade_moved) and the new is recorded.
upgrade_told() {
  local f then="If you were waiting on the conductor, end your turn; otherwise carry on where you stopped." rc=0
  [[ -z "${4:-}" ]] || then="$4"
  f="$(mktemp "${TMPDIR:-/tmp}/swarm-upgrade.XXXXXX")" || die "$1: restarted on $3, but could not tell it the new swarm.sh path"
  printf '%s\n' "swarm.sh upgrade restarted you on swarm-dev $3. Its swarm.sh is ${SWARM_HOME}/bin/swarm.sh: use that path wherever your brief names another. The restart stopped any background command, subagent or monitor you had running (a wait-pr, a codex-review, a watch): start again any you still need. ${then}" > "${f}"
  (deliver_prompt "$1" "${f}" "$2") || rc=$?
  rm -f "${f}"
  [[ ${rc} -eq 0 ]] || die "$1: restarted on $3, but was not told the new swarm.sh path"
  upgrade_moved "$1" "$1: $(agent_version "$1") -> $3"
  { mkdir -p "${VERSIONS_DIR}" && echo "$3" > "${VERSIONS_DIR}/$1"; } || true
}

# upgrade_env <name> <role> [epic] — the env: names clean_env gives <name> again: a conductor's epic's
# (epic_env, empty for the backlog's), a builder's story's (story_env, its story from upgrade_stories),
# none for any other agent.
upgrade_env() {
  local f
  if [[ "$2" == conduct ]]; then
    if [[ "$3" == backlog ]]; then epic_env ""; else epic_env "$3"; fi
    return
  fi
  [[ " ${BUILDER_ROLES} " == *" $2 "* ]] || return 0
  f=""; IFS=$'\t' read -r f _ <<< "$(upgrade_stories "$1" builder)" || true
  [[ -z "${f}" ]] || story_env "${BOARD}/stories/${f}.md"
}

# upgrade_paused <conductor> — the file that says upgrade asked <conductor> for a handover and has not
# yet told it to carry on. While it is under an hour old it holds back tell's wake prompt (internal/notes' Now),
# so a note does not send the paused conductor back to its waits; upgrade_ask keeps it fresh.
upgrade_paused() { echo "$(conductor_inbox "$1").upgrade"; }

# UPGRADE_HINT: what upgrade_one's EXIT trap prints once the agent's claude has exited, set then.
UPGRADE_HINT=""

# upgrade_one <name> <pane> <env-names> <version> <end-ms> — once <name> is idle (upgrade_idle, by
# <end-ms>), write this version's resume command (resume_file), send ctrl+c twice at once (claude
# exits only on a second within a moment) until claude has left its pane, then start it there again,
# through clean_env with this version's bin first on PATH and <env-names> and agent_env's names
# (agent_env_names): --resume of herdr's session for the pane, or when herdr lists the pane with none
# the one agents.tsv recorded, followed through its resume command to where a /clear moved it
# (recorded_current; it says so; a list herdr cannot answer resumes nothing), with the flags its
# claude ran with (herdr pane process-info). With no session from either, a builder of a story on the
# board (upgrade_story) is started fresh once its claude exits (upgrade_fresh); any other agent is
# left. The resume files stay named for agents.tsv's id, which
# a later /clear and swarm.sh restart read. With less than a round left before the run's end
# (UPGRADE_HALT) it sends no key and leaves the agent, and the start's --timeout is never past that
# end (upgrade_start_ms). Any failure once claude
# has exited keeps the pane and says how to resume the session by hand, in its folder. Run in a subshell: a die
# stops only this agent.
upgrade_one() {
  local name="$1" pane="$2" old session key a out cwd why rc flags=() resume=() try names fresh=""
  old="$(agent_version "${name}")"
  names="$(agent_env_names)"; names="${names}${names:+ }$3"   # as start_agent gives every agent
  upgrade_idle "${name}" "${pane}" "$5" && rc=0 || rc=$?
  if [[ ${rc} -eq 2 ]]; then
    [[ -z "${UPGRADE_DIR}" ]] || : > "${UPGRADE_DIR}/closing-${name}"
    die "${name}: its Claude session is gone, so it is not restarted; left on ${old}"
  fi
  if [[ ${rc} -ne 0 ]]; then
    [[ -z "${UPGRADE_DIR}" ]] || : > "${UPGRADE_DIR}/busy-${name}"
    die "${name}: still busy at the end of the wait, left on ${old}"
  fi
  session="$(session_for_pane "${pane}")"; key="${session}"   # key: the name of the session's resume files
  if [[ -z "${session}" ]]; then
    # Only when herdr answers and lists the pane with no session: a list that cannot be read says nothing.
    out="$(herdr agent list 2>/dev/null </dev/null | json "sum(1 for a in d['result']['agents'] if a.get('pane_id')=='${pane}')" 2>/dev/null)" || out=""
    [[ "${out}" == 1 ]] || die "${name}: herdr gives no session for it, so it cannot be resumed; left on ${old}"
    key="$(recorded_session "${name}")"
    if [[ -z "${key}" ]]; then
      # With no session to resume, a builder of a story on the board starts fresh from a handover brief
      # (swarm.sh restart); any other agent has no brief to start from, and stays where it is.
      fresh="$(upgrade_story "${name}")" \
        || die "${name}: neither herdr nor agents.tsv gives a session for it, so it cannot be resumed, and it builds no one story on the board, so it cannot be started fresh; left on ${old}"
      # restart's refusals first, before a key is sent: one it refuses keeps its pane and its claude.
      if ! why="$( (restart_build "${fresh}" check) 2>&1 >/dev/null </dev/null)"; then
        why="${why##*$'\n'}"
        die "${name}: no session to resume, and swarm.sh restart ${fresh} refuses a fresh start (${why#swarm: }), so it is not stopped; left on ${old}"
      fi
    else
      # agents.tsv holds the agent's first session. A /clear moves it in <key>.argv (hooks/agent-state.sh), so
      # resume the session the agent is in now, as swarm.sh restart does (the raw id when that file is not
      # resume_file's); the files stay keyed by agents.tsv's id, which the next /clear and restart read.
      session="$(recorded_current "${name}")"
      if [[ "${session}" == "${key}" ]]; then echo "swarm: ${name}: herdr lists no session for it; resuming ${session}, the one agents.tsv recorded" >&2
      else echo "swarm: ${name}: herdr lists no session for it; resuming ${session}, which a /clear moved agents.tsv's ${key} to" >&2; fi
    fi
  fi
  out="$(upgrade_flags "${pane}")" && rc=0 || rc=$?
  [[ ${rc} -ne 3 ]] || die "${name}: a flag of its claude holds a control character, which herdr refuses in a resume command; left on ${old}"
  [[ ${rc} -ne 4 ]] || die "${name}: herdr pane process-info could not be read, so it is left as it is, on ${old}"
  [[ ${rc} -eq 0 ]] || die "${name}: no claude in pane ${pane} (herdr pane process-info), left on ${old}"
  cwd="${out%%$'\n'*}"; out="${out#"${cwd}"}"; out="${out#$'\n'}"
  if [[ -n "${out}" ]]; then while IFS= read -r a; do flags+=("${a}"); done <<< "${out}"; fi
  if [[ -z "${fresh}" ]]; then
    resume=(python3 -I "${RESUME_DIR}/${key}.py" claude --resume "${session}" ${flags[@]+"${flags[@]}"})
    why="$(resume_refusal "${resume[@]}")" && die "${name}: herdr would refuse its resume command (${why}), left on ${old}"
  fi
  # The ctrl+c below cannot be taken back, so a restart with less than a round left before the run's
  # end (UPGRADE_HALT) is not begun: its start, cut off there, would leave the pane without its claude.
  [[ -z "${UPGRADE_HALT}" ]] || (( UPGRADE_HALT - $(now_ms) >= $(upgrade_round_ms) )) \
    || die "${name}: too near the end of the run to restart it, left on ${old}"
  [[ -n "${fresh}" ]] || resume_file "${name}" "${key}" "${names}" "${resume[@]}"
  a="$(upgrade_path)"
  # Before the first ctrl+c, so a claude that exits late, or a read that fails, still says how to resume it.
  if [[ -n "${fresh}" ]]; then UPGRADE_HINT="${name}: not started again; swarm.sh restart ${fresh} starts a fresh builder for it once pane ${pane} is closed"
  else UPGRADE_HINT="${name}: not started again; if pane ${pane} shows a shell, claude --resume ${session}, run in ${cwd}, brings the session back"; fi
  # In a file too, there until the restart succeeds: a TERM to upgrade runs no EXIT trap here.
  [[ -z "${UPGRADE_DIR}" ]] || echo "${UPGRADE_HINT#*: }" > "${UPGRADE_DIR}/hint-${name}"
  trap 'echo "swarm: ${UPGRADE_HINT}" >&2' EXIT
  for try in 1 2 3; do
    herdr pane send-keys "${pane}" ctrl+c ctrl+c >/dev/null 2>&1 || true
    nap 1
    upgrade_flags "${pane}" >/dev/null && rc=0 || rc=$?
    [[ ${rc} -ne 1 ]] || break   # no claude there now: it exited
    [[ ${rc} -ne 4 ]] || die "${name}: herdr pane process-info could not be read after the ctrl+c, so whether claude exited is not known"
    [[ ${try} -lt 3 ]] || die "${name}: claude did not exit on ctrl+c, left on ${old}"
  done
  [[ -z "${fresh}" ]] || { upgrade_fresh "${name}" "${pane}" "${fresh}" "${a}" "$4"; return; }
  local -x SWARM_RESUME="${RESUME_DIR}/${key}.argv"
  PATH="${a}" clean_env "${pane}" "${name}" "${names}" keep   # the agent's PATH; herdr below still runs from the lead's
  # The start, then its report as start_agent's, so a herdr restart before the agent's first hook report
  # resumes it with its flags; the hooks report the same command on every prompt, so a refused report
  # only warns (internal/resumestart's Upgrade).
  binary_run _resume-start upgrade "${name}" "${pane}" "${session}" "$(upgrade_start_ms)" "${RESUME_DIR}/${key}.argv" || exit 1
  trap - EXIT
  [[ -z "${UPGRADE_DIR}" ]] || rm -f "${UPGRADE_DIR}/hint-${name}"
}

# upgrade_fresh <name> <pane> <slug> <path> <version> — upgrade_one's end for a builder with no
# session to resume, once its claude has exited: close <pane>, then start a fresh builder for <slug>
# with this version's swarm.sh restart, with <path> as its PATH (upgrade_path), which builds its
# handover brief; upgrade_one ran restart's checks (restart_build's check) before the first ctrl+c.
# Its fresh- file tells upgrade_restart it needs no new path, its line says it started fresh, and a
# failed restart leaves it, naming restart's last line. Still bash, as restart is: the port-upgrade epic moves it to Go.
upgrade_fresh() {
  local out rc=0 old
  old="$(agent_version "$1")"
  herdr pane close "$2" >/dev/null 2>&1 </dev/null \
    || die "$1: its claude exited, but pane $2 could not be closed for a fresh start: close it, then run swarm.sh restart $3"
  # restart records the new version as soon as its builder starts (start_agent's record of it), before
  # its brief is in: freshrun- keeps upgrade_left from reading that record until restart has succeeded,
  # whether restart fails or the run is stopped meanwhile (upgrade_stopped).
  [[ -z "${UPGRADE_DIR}" ]] || : > "${UPGRADE_DIR}/freshrun-$1"
  out="$(PATH="$4" SWARM_PROJECT="${PROJECT_DIR}" "${BASH}" "${SWARM_HOME}/bin/swarm.sh" restart "$3" </dev/null 2>&1)" || rc=$?
  [[ -z "${out}" ]] || printf '%s\n' "${out}" >&2
  [[ ${rc} -eq 0 ]] || die "$1: swarm.sh restart $3 did not start it fresh (${out##*$'\n'}), left on ${old}"
  trap - EXIT
  [[ -z "${UPGRADE_DIR}" ]] || { rm -f "${UPGRADE_DIR}/hint-$1" "${UPGRADE_DIR}/freshrun-$1"; : > "${UPGRADE_DIR}/fresh-$1"; }
  upgrade_moved "$1" "$1: ${old} -> $5, started fresh from a handover brief: no session to resume"
  { mkdir -p "${VERSIONS_DIR}" && echo "$5" > "${VERSIONS_DIR}/$1"; } || true
}

# upgrade_story <name> — the slug of the one story on the board whose builder <name> is, by its newest
# agents.tsv line's role (one of BUILDER_ROLES); fails for any other agent, and when two stories'
# slugs cut to the same agent name (agent_name keeps 32 characters), as which one it builds is not known.
# The stories are the round's table (upgrade_stories).
upgrade_story() {
  local rows role
  role="$(awk -F'\t' -v n="$1" 'NF == 7 && $3 == n { r = $2 } END { print r }' "${AGENTS_LOG}" 2>/dev/null)" || role=""
  [[ -n "${role}" && " ${BUILDER_ROLES} " == *" ${role} "* ]] || return 1
  rows="$(upgrade_stories "$1" builder)"
  [[ -n "${rows}" && "${rows}" != *$'\n'* ]] || return 1
  printf '%s\n' "${rows%%$'\t'*}"
}

# upgrade_flags <pane> — claude_flags over herdr pane process-info for <pane>; exits 4 when herdr's
# answer cannot be read, as claude_flags does for one it cannot parse.
upgrade_flags() {
  local info
  info="$(herdr pane process-info --pane "$1" 2>/dev/null </dev/null)" || return 4
  claude_flags <<< "${info}"
}

# upgrade_state <name> <pane> — idle, busy, or gone or unknown for a session that will not come back
# on its own: Claude Code's own state for the session herdr has in <pane> now (upgrade_herdr; the one
# upgrade_one resumes; a /clear moves it from the one agents.tsv recorded), else, with herdr listing
# none (herdr 0.9.5) and a /clear having moved agents.tsv's session, the one it moved to
# (recorded_current), as upgrade_one resumes it, else internal/agentnames' ReadState's, over agents.tsv's session; a turn stopped on
# an API error is idle, as tell reads it (api_stopped), as is one whose last assistant entry ended its
# turn though background shells keep Claude Code saying busy (turn_over, on that same session's log);
# one waiting on a prompt, or on a tool call's result, is busy.
# upgrade_sid finds that session and upgrade_session reads its state, by the rules the closed check's
# Go (internal/upgradeclosed) keeps: for agents.tsv's session it is session_state's word, the one ReadState gives,
# over upgrade_claude's list; when no session is recorded it is herdr's status for <pane>
# (upgrade_herdr_status), as ReadState gives it, read afresh with a deadline.
# Every read it makes has a deadline (UPGRADE_READ_MS) or is the round's copy of herdr's list, so no hung
# claude or herdr holds the round: api_stopped reads herdr with none, and ReadState with 30 s on each read.
upgrade_state() {
  local s sid
  sid="$(upgrade_sid "$1" "$2")"
  s="$(upgrade_session "$1" "${sid}" </dev/null)"
  [[ "${s}" != herdr ]] || s="herdr:$(upgrade_herdr_status "$2")"   # no session anywhere: herdr's status
  case "${s}" in
    idle|herdr:idle|herdr:done) echo idle ;;
    gone|unknown|herdr:unknown) echo "${s#herdr:}" ;;
    busy|herdr:working) if upgrade_api_stopped "$2" || turn_over "${sid:-$(recorded_session "$1")}"; then echo idle; else echo busy; fi ;;
    *) echo busy ;;
  esac
}

# upgrade_herdr_status <pane> — herdr's agent_status for <pane> in its agent list, read now within
# UPGRADE_READ_MS, never the round's copy (UPGRADE_HERDR): upgrade_one's last idle check before its
# ctrl+c must see a builder that went busy since the round began. Unknown when the list cannot be read
# or has no status for the pane. A herdr that is a function of the caller's keeps its own deadline.
upgrade_herdr_status() {
  local st list rc=0
  if declare -F herdr >/dev/null; then list="$(herdr agent list </dev/null 2>/dev/null)" || rc=$?
  else list="$(within "$(upgrade_read_s)" herdr agent list </dev/null 2>/dev/null)" || rc=$?; fi
  [[ ${rc} -eq 0 ]] || { echo unknown; return; }
  st="$(json "next((a.get('agent_status') or '' for a in d['result']['agents'] if a.get('pane_id')=='$1'),'')" <<< "${list}" 2>/dev/null)" || st=""
  echo "${st:-unknown}"
}

# upgrade_api_stopped <pane> — api_stopped (stop_kind) with its reads bounded: succeed when <pane>'s
# text, read within UPGRADE_READ_MS, ends its turn on an api-error or model-error stop (pane_stop) and
# herdr says the agent is done or idle (upgrade_herdr_status). A read the deadline cuts off is no stop.
# A herdr that is a function of the caller's keeps its own deadline, as upgrade_herdr's does.
upgrade_api_stopped() {
  local text k
  if declare -F herdr >/dev/null; then text="$(herdr agent read "$1" --source recent-unwrapped </dev/null 2>/dev/null)" || text=""
  else text="$(within "$(upgrade_read_s)" herdr agent read "$1" --source recent-unwrapped </dev/null 2>/dev/null)" || text=""; fi
  k="$(printf '%s\n' "${text}" | pane_stop | cut -f2)"
  [[ "${k}" =~ ^(api|model)-error$ && "$(upgrade_herdr_status "$1")" =~ ^(done|idle)$ ]]
}

# upgrade_sid <name> <pane> — the session herdr has in <pane> now (upgrade_herdr); with none listed
# (herdr 0.9.5), the one a /clear moved agents.tsv's session to (recorded_current), as upgrade_one
# resumes it; nothing when neither, so agents.tsv's session stands (session_state).
upgrade_sid() {
  local sid cur
  sid="$(upgrade_herdr </dev/null | json "next(((a.get('agent_session') or {}).get('value','') for a in d['result']['agents'] if a.get('pane_id')=='$2'),'')" 2>/dev/null)" || sid=""
  if [[ -z "${sid}" ]]; then   # herdr lists none (0.9.5): agents.tsv's, followed to where a /clear moved it, as upgrade_one resumes
    cur="$(recorded_current "$1")"
    [[ "${cur}" == "$(recorded_session "$1")" ]] || sid="${cur}"
  fi
  printf '%s\n' "${sid}"
}

# upgrade_claude — Claude Code's list of its sessions, read now (claude_agents) within UPGRADE_READ_MS;
# a read the deadline cuts off fails, and says so on stderr, which the run's log takes, so its stdout
# stays a list or nothing.
upgrade_claude() {
  local rc=0
  claude_agents /dev/null "$(upgrade_read_s)" </dev/null || rc=$?
  [[ ${rc} -ne ${UPGRADE_READ_CUT} ]] || echo "claude agents --json did not answer within $(upgrade_read_said), so this read of an agent's state is unknown" >&2
  return "${rc}"
}

# upgrade_session <name> <sid> — Claude Code's own state for session <sid> (upgrade_claude), unknown
# when its list cannot be read (the read fails, or gives no list) and gone when the list has no such
# session; with no <sid>, the state session_state gives for agents.tsv's session over that same list,
# herdr when none is recorded.
upgrade_session() {
  local s
  if [[ -z "$2" ]]; then
    s="$(upgrade_claude)" || s=""   # a failed read is no list, whatever it printed: unknown, never gone
    session_state "$1" "${s}"; return
  fi
  s="$(upgrade_claude | python3 -I -c '
import json, sys
try:
    d = json.load(sys.stdin)
except ValueError:
    print("unknown"); sys.exit()
e = next((x for x in d if isinstance(x, dict) and x.get("sessionId") == sys.argv[1]), None) if isinstance(d, list) else None
print("unknown" if not isinstance(d, list) else "gone" if e is None else e.get("status") or "unknown")' "$2")" || s=unknown
  echo "${s}"
}

# turn_over <session> — succeed when <session>'s log ends on an assistant message that ended its turn
# (the binary's _turn-over entry, cmd/swarm/turn_over.go, over internal/sessiontail's Ended); fails
# with no session or log. In a subshell, so a die in binary_run (no binary) ends only it, and fails:
# busy.
turn_over() { [[ -n "$1" ]] && ( binary_run _turn-over "${CLAUDE_PROJECTS}" "$1" ); }

# upgrade_idle <name> <pane> <end-ms> — succeed once <name> is idle (upgrade_state; herdr's wait is
# only the wake-up, as for settle); a busy one is waited on at least once, and fails when it is
# still busy at <end-ms>; exits 2 at once when its session is gone or unknown.
upgrade_idle() {
  local left st
  while :; do
    st="$(upgrade_state "$1" "$2")"
    case "${st}" in idle) return 0 ;; gone) return 2 ;; esac   # busy or unknown: wait on
    left=$(($3 - $(now_ms))); ((left > 0)) || left=1
    herdr agent wait "$2" --until idle --until "done" --timeout "${left}" </dev/null >/dev/null 2>&1 || true
    nap 10   # herdr may say idle at once while Claude Code still says busy
    [[ "$(upgrade_state "$1" "$2")" != idle ]] || return 0
    (($(now_ms) < $3)) || return 1
  done
}

# claude_flags — from herdr pane process-info on stdin, the folder of the pane's claude (argv[0]
# claude, or an npm install's node running its claude link or @anthropic-ai/claude-code/cli.js as
# argv[1]) on the first line, then its arguments but its --session-id or --resume and their value,
# one a line; fails when no claude runs there, exits 3 when an argument or the folder holds a
# control character, which a line cannot carry and herdr refuses anyway, and 4 on input it cannot read.
claude_flags() {
  python3 -I -c '
import json, os, sys
try:
    procs = json.load(sys.stdin)["result"]["process_info"].get("foreground_processes") or []
except (ValueError, KeyError, TypeError, AttributeError):
    sys.exit(4)
for p in procs:
    a = p.get("argv") or []
    if a and os.path.basename(a[0]) == "claude": rest = a[1:]
    elif len(a) > 1 and (os.path.basename(a[1]) == "claude" or a[1].endswith("/@anthropic-ai/claude-code/cli.js")): rest = a[2:]
    else: continue
    out, skip = [p.get("cwd") or "its folder"], False
    for x in rest:
        if skip: skip = False
        elif x in ("--session-id", "--resume"): skip = True
        else: out.append(x)
    if any(c < " " or c == "\x7f" for x in out for c in x): sys.exit(3)
    print("\n".join(out)); sys.exit(0)
sys.exit(1)'
}

# upgrade_path — PATH with this version's bin first and every other plugin root's bin (a folder with
# swarm.sh beside a .claude-plugin/plugin.json: an older version's) gone.
upgrade_path() {
  local d dirs out="${SWARM_HOME}/bin"
  IFS=: read -r -a dirs <<< "${PATH}"
  for d in ${dirs[@]+"${dirs[@]}"}; do [[ -z "${d}" || ( -x "${d}/swarm.sh" && -f "${d}/../.claude-plugin/plugin.json" ) ]] || out+=":${d}"; done
  echo "${out}"
}
