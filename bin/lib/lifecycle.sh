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

# restart_build <slug> check — the check bash's upgrade_one ran before it stopped a builder with no session to
# resume, which the upgrade entry now makes in process (internal/upgradefresh), so no bash calls this:
# restart's refusals (but herdr's list, as that builder is still in its pane) and its fresh start's,
# starting nothing, through the binary's _restart-check (cmd/swarm/restart.go, internal/restart's Check),
# which dies with the refusal. `swarm.sh restart` itself runs in the binary (bin/ported/restart).
restart_build() { binary_run _restart-check "$1"; }

# restart_session <session> — the session <session>'s resume command (resume_file's .argv) resumes: its
# --resume argument, which hooks/agent-state.sh moves to the new session after a /clear. Fails when the
# file is not the shape resume_file writes. The binary's _restart-session entry
# (cmd/swarm/restart_session.go, internal/restart's Session) reads it.
restart_session() { binary_run _restart-session "$1"; }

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
# scope of an upgrade running here (internal/pidlock's UpgradeHolder), which stops and restarts agents; no pane this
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

# upgrade_status — status's lines on agents' versions. First, under the Agents rows, one line per
# running agent on an older plugin than this one: the binary's _old-version entry
# (cmd/swarm/old_version.go) over its caller's `agents` and `sessions` (the _next-reads arm's), herdr's agent list and
# Claude Code's as it read them, which this reads as its caller's locals. Then, while an upgrade runs
# here, its scope, pid and log, and the agents in its scope not yet on the version it moves them to:
# the binary's _upgrade-status entry (cmd/swarm/upgrade_status.go), over the herdr list the arm holds.
upgrade_status() {
  # In a subshell, so with no binary binary_run's die ends only it, and status goes on.
  ( binary_run _old-version "${STATE_DIR}" "${EVENTS_LOG}" "${agents:-}" "${AGENTS_LOG}" "${sessions:-}" ) || true
  herdr agent list 2>/dev/null | ( binary_run _upgrade-status - ) || true
}

# upgrade_path [<root>] — PATH with <root>'s bin first (this copy's, SWARM_HOME, by default) and every
# other plugin root's bin (a folder with swarm.sh beside a .claude-plugin/plugin.json: an older
# version's) gone: the binary's _upgrade-path entry (cmd/swarm/upgrade_path.go), found from the copy
# that runs, never from a cache copy `claude plugin update` just wrote. merge_frame runs it.
upgrade_path() { binary_run _upgrade-path "${1:-${SWARM_HOME}}"; }
