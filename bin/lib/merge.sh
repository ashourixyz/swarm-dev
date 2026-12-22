# shellcheck shell=bash

# CFG_watch_poll is set from bin/settings/ by load_settings; a caller that sources this file without it (a test) polls at the default, the watch_poll file's.
WATCH_POLL="${CFG_watch_poll:-60}"  # seconds between watch's polls, scaled (nap); the watch_poll setting; its poll-cache max age, which next's queued: lines share, is one under it
# What GitHub concludes a check run, commit status or workflow run with: what follows a check's name
# in ci_gate's lines, " (<conclusion>)". A name may hold parentheses of its own ("test (linux)").
CI_CONCLUSIONS='failure|cancelled|timed_out|action_required|startup_failure|stale|error|skipped|neutral|success'
BASE_HEAD_WAIT=30       # how long a read of a base's head commit may take (lead_bases, red_base); cmd/swarm/fix_main.go keeps reconcile's green mains' copy
# shellcheck disable=SC2034 # read in bin/lib/lifecycle.sh
HERDR_LIST_WAIT=30      # how long a read of herdr's agent list may take, by default: a restart's and the lead's; cmd/swarm/conductor_note.go keeps a note's copy
# REPORT_SECONDS: how long a report (status, next) may spend on reads that can block (report_read):
# SWARM_REPORT_SECONDS when it is a whole number above 0, else 30. A 0, a negative or a word would put
# the deadline at the start, so every read would be skipped unrun.
REPORT_SECONDS="${SWARM_REPORT_SECONDS:-30}"
[[ "${REPORT_SECONDS}" =~ ^[1-9][0-9]*$ ]] || REPORT_SECONDS=30
BASE_CI_WAIT=60         # how long one read of CI there, or on a merge commit, may take (lead_bases, red_base); cmd/swarm/fix_main.go keeps clear_red_main's copy
CI_GATE_ERROR=3         # ci_gate's exit on a gh error or an answer it cannot read (internal/merge's ciError), and with no binary
# shellcheck disable=SC2034 # binary_frame_exec (bin/lib/binary.sh) reads it
MERGE_CI_SECONDS=1800   # how long merge waits for CI on the merge commit, and on a head it merged the base into, which the review brief quotes (binary_frame_exec hands it on; cmd/swarm/merge.go reads SWARM_MERGE_CI_SECONDS in its place, for tests)
# shellcheck disable=SC2034 # binary_frame_exec (bin/lib/binary.sh) reads it
MERGE_BASE_ROUNDS=3     # rounds of merging a moved base in and waiting for the new head's CI before merge refuses (internal/merge's Rounds; at most 3), which the review brief quotes

# ci_gate head <owner/repo> <sha> — succeed when <sha> is green: at least one check run, every
# run completed as success, skipped or neutral, and every commit status success, printing each check.
# Else print which checks and fail (1 red, 2 pending; "no check runs" when there are none). It is the
# block-red-pr-merge hook's rule, which never sees a gh call made inside swarm.sh, and it fails
# closed: every page is read, and a gh error, unreadable JSON or fewer items than total_count is 3.
# ci_gate head <owner/repo> <sha> <base> <pr> <changed> [<memo file>] — the same, and, when no check is
# red, each workflow whose on: pull_request covers <base> and the files PR <pr> changes at <sha> (ci_gate
# files) is pending while it has no pull_request run on <sha> ("<path> (no run on <short sha>)") or its
# newest one has not finished, and red when that run finished other than success, skipped or neutral.
# The workflows are read at the PR's merge commit (refs/pull/<pr>/merge), which GitHub runs them from,
# once it merges <sha>, else at <sha> (a base push since <sha> that adds or widens a pull_request
# workflow is waited on, though it never ran); Actions' disabled workflows are left out. A workflow whose
# triggers it cannot read is not waited on, and a second line names it: "not waited on: <path>
# (triggers not read: <why>)". <memo file> keeps the workflows read, so later reads of <sha> skip them.
# ci_gate fixed <owner/repo> <sha> <base> <red sha> <board paths> <check>... — succeed when <sha>
# shows the red main at <red sha> of <base> fixed, judged at the newest commit from <sha> back (first
# parents) that changes a file outside <board paths> (a board-only commit's CI may skip its tests),
# and holds <red sha> in its history (a green merge that landed before the red one fixes nothing):
# every check run, status and workflow run on it is green (no check run needed, as main; once each
# check <base> requires has a run there, as ci_gate main judges, only those), and each
# named <check> (one that went red) has one of its own that passed, or <base> requires checks and
# each of those passed (the fix renamed or dropped the job). A check a path filter skipped and
# <base> does not require has no run that passed, so it does not count.
# ci_gate base <owner/repo> <sha> — head's rule for a base's head (lead_bases), with no check run needed: a
# commit status alone counts, as on main. With neither a check run nor a status it is pending (2). When
# red it prints the red checks alone, not those still running.
# ci_gate required <owner/repo> <base> — the checks <base> requires (its rulesets and branch protection), one name a
# line, none when it requires none (red_base, and _fix-main in process). An error (3) when any part cannot be read.
# ci_gate age <owner/repo> <sha> — head's rule; when green, print the whole minutes since its last check
# run or commit status finished (queued_line). Exits as head does.
# ci_gate main <owner/repo> <sha> <base> <pr> <changed> <seconds> <poll> <grace> [<poll cap> [<waits dir>]] — wait,
# reading every <poll> seconds at first, twice as long after each read that finds no run started or
# ended, up to <poll cap> (<poll> when empty), until the merge commit <sha> is green as above (with no check run needed of its own,
# though with no workflow expected not before <grace> seconds),
# every workflow whose `on: push` covers <base> and the files PR <pr> changes (read from
# .github/workflows at <sha>) has a run on <sha>, and every workflow run on <sha> is green. A failed
# read is a missed poll; three in a row end it. When <base> requires checks (its rulesets and branch
# protection, read once, each bound to its app; when any part cannot be read, every check counts, said
# on stderr), only those are red: another red waits until each required check has a run on <sha> (a
# timeout names those with none, and once every expected workflow has finished, every check counts),
# and once each has finished green nothing else is waited on. A required check that passed in one
# Actions run (the merge queue's) has not finished while a newer run of the same workflow on <sha> (the
# push run, whose test job waits on its shards) is still going. A transient gh error on a rerun is a
# missed poll. A red whose every check is an Actions job
# has those runs' failed jobs rerun, once a run (gh run rerun --failed), once the runs have finished
# (a red whose run, or rerun, outlasts the wait is red), and the wait starts again. Prints ok (0), then
# a "warning: <check> is red on <base>, which does not require it" line for each such check and a
# "flaky <run id> <attempt that failed> <its checks>" line for each run whose rerun went green;
# red <checks> (1), with a second line "note: <why>" when a rerun failed too, was refused
# or is under way; timeout (<what it waited on>) (2) or error <why> (3); YAML it does not read is an
# error, never a skipped workflow. With <waits dir>, the wait keeps a record there, with the workflows
# it expects, while it runs; and once another live wait's record there, on the same repo and base,
# names a commit that holds <sha> (a compare read once per commit) and expects every workflow this
# one does, it ends: covered <that sha> <its PR> (4), as that wait covers this one.
# ci_gate admin <owner/repo> <base> <sha> <method> — for merge_admin, since --admin skips every rule on
# <base>, not just the approving review: succeed when <sha> has every status check <base>'s rulesets
# and branch protection require, is up to date with <base> when they say strict, and <base> has no
# rule --admin would skip besides the review (merge queue, required workflows, signatures, the
# review's thread resolution, a merge method other than <method>, any classic field not known to be
# safe, ...). Else print why and fail (1); a read that fails is a failure too, and a 404 from branch
# protection is unprotected only when GitHub says "Branch not protected".
# ci_gate files <owner/repo> <pr> <changed> — every path the PR changes, a renamed file's old path
# too; fails (3) unless there are <changed> of them. ci_gate files-status: the same, each line
# "<status> <path>", the status as GitHub gives it (added, removed, modified, renamed, copied, changed
# or unchanged), empty when it gives none. Either with <base> <head> after them: the files of
# <base>...<head> instead, the PR's at that head (300 at most, else it fails as above). With <wait>
# after those, merge's read of the files at its pinned head: a transient gh error is read again up to READ_TRIES times, <wait>
# seconds apart, and a list the compare cannot give fails saying why (over 300 files, no file, a cut list).
# ci_gate behind <owner/repo> <sha> <base> <board paths> <wait> — the number of commits <base> has that
# <sha> lacks (compare <sha>...<base>), then each path they change outside <board paths> (internal/merge's
# OnBoard rule, but a README.md there counts as outside; a renamed file's old path too), one a line. A transient
# gh error is read again, three reads in all, <wait> apart. A read that fails otherwise fails (3); a
# compare listing 300 files or more (GitHub lists no more), or no file for its commits, fails
# 4 (internal/merge's unlistedExit), which merging the base in clears.
# ci_gate merged <owner/repo> <head> <new> <second> — succeed when every file <new>, a merge of <second>
# into <head>, changes is <second>'s version of a file the PR left alone: compare <head>...<new> lists
# the files compare <head>...<second> does, each with the same status, old path and blob, and none that
# compare <second>...<head> (the PR's own changes) lists. Else print those paths (five, then how many
# more) and fail (1); a read that fails, or a list of 300 files or more, fails (3).
# ci_gate methods <owner/repo> — the method merge uses: squash when the repo allows it, else merge, else
# rebase, else an empty line. A read that fails on the network (internal/merge's NetError) is made again as
# net_read makes one, 3 reads 2 s and then 5 s apart, scaled; when the last fails there too it prints net_read's
# "the read failed on the network after <n> tries: <line>" and exits 5. Any other failure is 3.
# ci_gate queue<owner/repo> <base> <wait> — yes when <base> has a merge queue (a ruleset's or classic
# protection's, GraphQL's mergeQueue), else no; 3 when the read fails three times, <wait> apart.
# ci_gate queued <owner/repo> <pr> <head> <base> <since> <seconds> <poll> — wait for the PR enqueued at
# <head> (<since>, epoch seconds before the enqueue), for six times <seconds> while it waits its turn, and
# for WaitLimit (internal/merge/waiter_ends.go) from when its own merge group starts, since GitHub drops a
# group whose checks take too long itself: merged <commit> (0), dequeued (<reason>): <checks red on the merge group's commit>, closed,
# or a conflict with no queue entry, which ends in the merge-in the builder makes (1), timeout (2), error
# (3), never read as queued (4), an open PR at a head that is not <head> (5), a merge at such a head (6),
# or a TERM, HUP or INT (7). On 2, 3, 4, 5 and 7 it has turned auto-merge off and taken the PR out of
# the queue first, and its second line says so. Error (3) includes auto-merge that GitHub has not
# enqueued while nothing held the PR back, read after read, for 5 minutes.
# ci_gate pushed <owner/repo> <base> <commit> <wait> — the base's head once it holds <commit> (a merge
# queue pushes a batch at its last commit), else <commit>.
# ci_gate stop <owner/repo> <pr> — turn the PR's auto-merge off and take it out of the queue, saying
# what it did: for a signal that lands before ci_gate queued can do it.
# The binary's _ci-gate entry (cmd/swarm/cigate.go, the modes in internal/merge) runs every form. With
# no binary (gate_bin), ci_gate prints `error <why>` and exits CI_GATE_ERROR, as a read that fails does:
# binary_run's die would exit 1, which head and main read as red.
ci_gate() {
  local bin
  bin="$(gate_bin 2>&1)" || { echo "error ${bin%%$'\n'*}"; return "${CI_GATE_ERROR}"; }
  "${bin}" _ci-gate "$@"
}

# gate_bin — print the swarm binary's path, for a run of its _ci-gate or _poll-cache entry that within
# execs: binary_path's answer,
# ./<name> for a bare name, as binary_run runs it. Neither entry reads the frame binary_run hands over.
# With no binary it prints nothing and fails, with binary_path's line on stderr, so a site that runs
# "$(gate_bin)" starts no program: within's exec fails with 127.
gate_bin() {
  local bin
  bin="$(binary_path "${SWARM_HOME}")" || return 1
  [[ "${bin}" == */* ]] || bin="./${bin}"
  printf '%s\n' "${bin}"
}

# net_read <seconds> <code> gh <args>...|ci_gate <args>... — run gh, or ci_gate in the binary, print its
# stdout and then its stderr on stderr, and exit as it did. Every try runs within <seconds> of the first
# (at least 1 second, as within's own floor), or with no bound when <seconds> is -, and a try the
# deadline cuts off exits 142 with no try after it. A try that exits <code> (with -, any code but 0 and
# 142) on a network error (internal/merge's NetError over its last line of stderr, or of stdout when it wrote none) runs
# again after a scaled nap of 2 s, then 5 s, 3 tries in all. When the last of them fails on the
# network too, it prints one line on stdout in place of that try's output, "the read failed on the
# network after <n> tries: <that line>", and exits 5. merge_gh and red_base read through it. The binary's _net-read entry (cmd/swarm/net_read.go, internal/merge's NetRead) runs it.
net_read() { binary_run _net-read "$@"; }

# merge_gh <seconds> <gh args>... — gh <args> as net_read runs it, every try within <seconds> of the
# first: merge's read of the base's head (red_base), whose caller names a failure by its last line, so
# one on the network after 3 tries says so. The dropped-lines command and _dropped-hold read a PR's commits
# in Go (internal/merge's NetRead).
merge_gh() { local s="$1"; shift; net_read "${s}" - gh "$@"; }

# gh_answer <command>... — run <command> (a gh call, or merge_gh's) and print what it wrote on stdout alone
# when it succeeds, so a hint line gh writes on stderr beside a good answer never reaches the caller that
# parses it. When it fails it prints stdout and then stderr, as 2>&1 does, so the caller's last line is
# gh's own error. Exits as <command> did. With no temp file to hold stderr it keeps stderr mixed in, the
# way every caller read before.
gh_answer() {
  local err out rc=0
  err="$(mktemp "${TMPDIR:-/tmp}/swarm-gh-err.XXXXXX")" || { "$@" 2>&1; return; }
  out="$("$@" 2> "${err}")" || rc=$?
  [[ -z "${out}" ]] || printf '%s\n' "${out}"
  [[ ${rc} -eq 0 ]] || cat "${err}"
  rm -f "${err}"
  return "${rc}"
}

# pr_contents <owner/repo> <ref> <path> [wait] — <path> at <ref> (a branch or a SHA), its bytes on stdout,
# through gh's contents API, both URL-quoted, read by the binary's _reader contents
# (cmd/swarm/reader_contents.go, the rules in internal/merge's Contents). The form exits 3 for a file
# absent there (HTTP 404), and pr_contents fails 1. Every other non-zero exit fails 2, binary_run's own
# die (exit 1, no binary to run) included, so a reader that cannot run never reads as an absent file.
# On a failure gh's error is on stderr and nothing is on stdout (gh prints the error's JSON body there).
# With <wait>, the read stops after that many seconds (at least 1, as within) and fails 2, saying so on
# stderr: without it a hung gh hangs the caller. The shell's reader of a file at a PR's ref; the
# release check, the epic guard's merge reader, ci_gate's expected reads and the grant read in the binary have their own.
pr_contents() {
  local rc=0 absent=3   # _reader contents' exit for an absent file (readerContentsExitAbsent)
  ( binary_run _reader contents "$@" ) || rc=$?; [[ ${rc} -eq 0 ]] || { [[ ${rc} -eq ${absent} ]] && return 1; return 2; }
}

# repo_name get|put <origin URL> [<owner/name>] — the GitHub names repo_slug and the binary's _origin-repo
# have read (_origin-repo through its copy, cmd/swarm/red_scan.go's redScanKept and redScanKeep),
# kept in .swarm/repo-names as "<origin URL> <owner/name>" lines, the name as gh gave it. get prints the
# name of that URL's last line and fails when it has none. So a repo's name is read from gh once, and
# again only once its origin URL changes, as internal/release's OriginNWO keeps the project's. put appends one
# line in one short write, so two runs that add a repo each at once keep both lines, where a rewrite of
# the file would keep only the later one. A line still being written has no newline yet, and get never
# reads a last line with none. put writes nothing for a name that is not owner/name, a URL with a space
# in it, or a project with no .swarm folder. Nor does it for an empty URL, a repo with no origin, and
# it never fails. Callers put only an answer gh gave in full: a cut or failed
# read is never kept, so the next call asks gh again.
repo_name() {
  local f="${PROJECT_DIR}/.swarm/repo-names" url own got=""
  if [[ "$1" == get ]]; then
    [[ -n "$2" && "$2" != *[[:space:]]* && -r "${f}" ]] || return 1
    while read -r url own; do
      if [[ "${url}" == "$2" && "${own}" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ ]]; then got="${own}"; fi
    done < "${f}"
    [[ -n "${got}" ]] || return 1
    echo "${got}"; return 0
  fi
  [[ -n "$2" && "$2" != *[[:space:]]* && "${3:-}" =~ ^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$ && -d "${f%/*}" ]] || return 0
  { printf '%s %s\n' "$2" "$3" >> "${f}"; } 2>/dev/null || true
}

# base_merged <slug> <sha> — succeed when events.tsv records <sha> as a head merge made by merging the
# base into <slug>'s PR, or any story's PR when <slug> is empty (as the dropped-lines command reads it in Go) (internal/merge's BaseUpdate's
# `merge <slug> base-merged <sha> from <head>`; `base-merged <sha>` alone before it named the head):
# merge waits for its CI and merges it itself, and its only new content is the base's, so it is no new
# work for a review. The binary's _base-merged (cmd/swarm/red_scan.go, internal/eventreads' BaseMerged).
base_merged() { binary_run _base-merged "$1" "$2"; }

# base_merged_from <slug> <sha> — the head events.tsv records <sha> as made from by merging the base
# into <slug>'s PR (`base-merged <sha> from <head>`, read without its key=value tail), or nothing. The
# binary's _base-merged-from (cmd/swarm/base_reads.go, internal/eventreads' BaseMergedFrom).
base_merged_from() { binary_run _base-merged-from "$1" "$2"; }

# base_accepted_from <slug> <sha> — the reviewed head review --head took <sha> in place of, as adding
# to it only git's own clean merges of the base (review's `base-accepted <slug> <sha> from <head>`,
# read without its key=value tail), or nothing. The binary's _base-accepted-from (cmd/swarm/base_reads.go,
# internal/eventreads' BaseAcceptedFrom).
base_accepted_from() { binary_run _base-accepted-from "$1" "$2"; }

# group_conductor <epic> — the conductor of _next-form board-ready's epic column: - is the backlog's.
group_conductor() { binary_run _next-form group-conductor "$1"; }
# group_of <epic> — how a note names _next-form board-ready's epic column: "of epic <epic>", or for - "with no epic".
group_of() { if [[ "$1" == - ]]; then echo "with no epic"; else echo "of epic $1"; fi; }

# conduct_ready [--say <groups>] — start a conductor, by running swarm.sh conduct, for each group of
# buildable stories (_next-form board-ready --started: an active epic's, or with no epic the backlog's), and for
# each active epic or the backlog with a story in review a review agent has still to act on
# (internal/next's ReviewStories), whose
# conductor (group_conductor) is not in herdr, and print a line for each start and each group it skips;
# return 1 when a start failed. The binary's _next-form conduct-ready (internal/next's ConductReady)
# decides, and says when it starts none (internal/next/conduct.go). With --say <groups>
# (_ready-tell's, which runs the form in its own process), it also says why it starts none where it would otherwise be silent: when no
# story is ready to build (or only fix-main ones, which next names) and none in review waits on a
# review agent, and for each of <groups>
# (_next-form board-ready's epic column, one a line) whose conductor runs already.
conduct_ready() { binary_run _next-form conduct-ready "$@"; }

# report_collected <conductor> <report> [tried] — the lead collected <report>: events.tsv has, at or
# after the report's time, an ok close of <conductor> (swarm.sh close, collect's last step; ok without
# its key=value tail), or a close-when-idle line saying close_when_idle's waiter closed it, which it does only
# once that close was tried. With tried, any close of <conductor> counts, a refused one too: collect ran
# its close, whatever the close said. The binary's _next-form report-collected (internal/next's
# ReportCollected) reads events.tsv.
report_collected() { binary_run _next-form report-collected "$@"; }

# merge_rule_stop — prints why no conductor may start and returns 0 under merge = agent when Claude
# Code's settings have no allow rule for swarm.sh merge: Claude Code would refuse the conductor every
# merge. The line names the files read and the rule to add, so a rule the check misreads still says why
# rather than stopping conductors silently. Returns 1 with
# merge = human or with the rule there. The binary's _merge-rule stop (cmd/swarm/merge_rule.go,
# internal/allowrule) decides and prints the line. Only its exit MERGE_RULE_MAY_START lets a conductor
# start: a binary that cannot run (binary_run's die ends the subshell) or fails stops it, with a line
# that says so.
merge_rule_stop() {
  local rc=0
  ( binary_run _merge-rule stop "${CLAUDE_CONFIG_DIR:-${HOME}/.claude}" ) || rc=$?
  [[ ${rc} != "${MERGE_RULE_MAY_START}" ]] || return 1
  [[ ${rc} == 0 ]] || echo "no conductor started: the binary's _merge-rule stop failed (exit ${rc}), so swarm.sh cannot tell whether Claude Code's settings allow swarm.sh merge"
}
# MERGE_RULE_MAY_START: _merge-rule stop's exit when a conductor may start (mergeRuleMayStart).
MERGE_RULE_MAY_START=3

# red_names_only <red checks> — ci_gate main's "<name> (<conclusion>) <url>; ..." with each URL, or
# whatever follows the conclusion, taken off: the binary's _red-names-only (cmd/swarm/fix_reads.go,
# internal/fixmain's RedNamesOnly).
red_names_only() { binary_run _red-names-only "$1"; }

# ci_data — CI output (log lines, check names) on stdin, made fit to quote in a story: the binary's
# _ci-data (cmd/swarm/fix_reads.go, internal/fixmain's CIData). The code under test writes it.
ci_data() { binary_run _ci-data; }

# main_key <owner/repo> <base> — what a red main is logged and cleared under: the binary's _main-key
# (cmd/swarm/fix_reads.go, internal/fixmain's MainKey).
main_key() { binary_run _main-key "$1" "$2"; }

# key_reds <key> [live] — the shas of <key>'s main-red lines, each once; with live, only those no
# main-green has cleared: the binary's _key-reds (cmd/swarm/fix_reads.go, internal/fixmain's KeyReds). It
# fails, saying why, on an events.tsv that is there and cannot be read, which red_base refuses on.
key_reds() { binary_run _key-reds "$@"; }

# red_mains — "<sha> <owner/repo> <base> <checks>" for each base events.tsv says is red, oldest first: the
# binary's _red-mains (cmd/swarm/fix_reads.go, internal/fixmain's RedMains). It fails, saying why, on an
# events.tsv that is there and cannot be read.
red_mains() { binary_run _red-mains; }

# board_paths — the board's own files in the project's repo, one entry a line, as the board-only CI
# gate that swarm.sh init writes has them: a folder (ending in /), a file, or retros/*.md, a glob, so a
# retro file is the board's and a script beside it is not; nothing for a board outside the repo. Each
# reader matches the glob as a glob: internal/merge's OnBoard, ci_gate's on board rule, and git's pathspecs.
board_paths() {
  local rel
  [[ ${BOARD_IN_REPO} == 1 ]] || return 0
  rel="$(board_rel)"
  printf '%s\n' "${rel}stories/" "${rel}epics/" "${rel}hld/" "${rel}Board.base" "${rel}.obsidian/" "${rel}retros/*.md"
}

# clear_red_main <key> <sha> <why> — CI is green at <sha> for <key>: the binary's _clear-red-main
# (cmd/swarm/fix_main.go, internal/fixmain's ClearRed) logs main-green and retires <key>'s unstarted fixes,
# under the fix-main lock _fix-main-story takes, when <sha> shows the key's red fixed. A CI read that fails clears nothing.
clear_red_main() { SWARM_CALL_LINE="${CALL_LINE:-}" binary_run _clear-red-main "$@"; }

# main_red — "<sha> <owner/repo> <base> <checks>" for the newest red main whose fix-main story is on the
# board and buildable, with no build, or nothing: the binary's _main-red (cmd/swarm/fix_reads.go,
# internal/fixmain's MainRed). It reads the board and events.tsv alone, never gh: next's step runs it on every status
# and next, and reconcile's clear of its green mains and wait --lead's heads pass (lead_bases) are what clear a base gone green.
main_red() { binary_run _main-red; }

# red_required <red checks> <required names> — those of the red checks (red_names_only's line, joined by
# "; ") that the base requires: the ones whose name is a line of ci_gate required's answer, or all of
# them when it requires none. One whose conclusion is not in CI_CONCLUSIONS has no name to compare, so
# it counts. Prints an empty line when none does.
red_required() {
  local c hard=""
  if [[ -z "$2" ]]; then printf '%s\n' "$1"; return; fi
  while IFS= read -r c; do
    if [[ "${c}" =~ ^(.*)\ \((${CI_CONCLUSIONS})\)$ ]] \
      && ! grep -qxF -- "${BASH_REMATCH[1]}" <<< "$2"; then continue; fi   # loose-match: ok CI_CONCLUSIONS is a regex on purpose
    hard+="${hard:+; }${c}"
  done <<< "${1//; /$'\n'}"
  printf '%s\n' "${hard}"
}

# red_refuse <why> — red_base's refusal: <why> on stdout, exit 1.
red_refuse() { printf '%s\n' "$1"; exit 1; }

# red_base <owner/repo> <base> <target> <item file> — merge's freeze on a red base, for a story PR: <target>
# is the PR's slug and <item file> its item in review. The binary's merge (cmd/swarm/merge.go) runs it
# through the _red-base arm (bin/swarm.sh). A fix-main story's PR is the fix, and goes on: its
# slug is fix-main-<short sha>, and events.tsv has a main-red under this repo and base (main_key) for a
# sha that starts with it. Any other PR refuses, printing why and exiting 1, when:
# - a fix-main story is on the board for a red of this repo and base that no main-green has cleared
#   (key_reds live): the line names the story (reconcile takes a fix-main story off once its PR merges);
# - else a check <base> requires is red at its head, the red _fix-main (internal/fixmain's Run) writes a story for:
#   ci_gate base lists the head's red checks (every check run and commit status on it, so a scheduled
#   workflow's run counts as a push run's does), and ci_gate required, read only when one is red, says
#   which of them count (red_required). The line names the head and those checks, URLs taken off. A head
#   red only on checks <base> does not require goes on, as no story would ever turn it green.
# An events.tsv that is there but cannot be read refuses, as does a head, its CI or a red head's
# required checks that cannot be read, each saying so: each gh read is made again on the network as
# net_read makes one, within BASE_HEAD_WAIT and BASE_CI_WAIT. merge runs it under its lock, right
# before its merge or enqueue, so it reads the base after every wait. A head that is pending, or has no
# check run or status yet, goes on, as a green one does. It records nothing: merge's refusal path
# records the line. A fix to bash not yet ported: merge-refuse-red-base (port-merge) carries it into Go.
red_base() {
  local key fix="" s open="" reds="" live="" sha out rc=0 bin checks req target="$3" item="$4"
  key="$(main_key "$1" "$2")"
  # No events.tsv is no red; one that cannot be read is not known to hold none.
  if [[ -e "${EVENTS_LOG}" ]]; then
    { reds="$(key_reds "${key}")" && live="$(key_reds "${key}" live)"; } \
      || red_refuse "cannot tell whether a fix-main story is open for $2: ${EVENTS_LOG} cannot be read; run swarm.sh merge again once it can"
  fi
  [[ "${item}" != "${BOARD}/stories/"* || ! "${target}" =~ ^fix-main-([0-9a-f]{7})$ ]] || fix="${BASH_REMATCH[1]}"
  if [[ -n "${fix}" ]]; then
    while read -r s; do [[ "${s:0:7}" != "${fix}" ]] || return 0; done <<< "${reds}"
  fi
  while read -r s; do
    [[ "${s}" =~ ^[0-9a-f]{40}$ && -f "${BOARD}/stories/fix-main-${s:0:7}.md" ]] || continue
    open+="${open:+ and }fix-main-${s:0:7}"
  done <<< "${live}"
  [[ -z "${open}" ]] || red_refuse "${open} is open, as $2 of $1 went red: nothing but a fix-main story's PR merges into $2 until that fix lands and CI there is green; run swarm.sh merge again then"
  # A base's / quoted, as internal/merge's BaseUpdate's branch read has it: release/x is one ref, not a path.
  out="$(gh_answer merge_gh "${BASE_HEAD_WAIT}" api --jq .sha "repos/$1/commits/${2//\//%2F}")" || rc=$?
  sha="${out##*$'\n'}"
  if [[ ${rc} -ne 0 || ! "${sha}" =~ ^[0-9a-f]{40}$ ]]; then
    out="$(ci_data <<< "${out##*$'\n'}")"
    [[ ${rc} -ne 142 ]] || out="no answer within ${BASE_HEAD_WAIT} s"
    red_refuse "cannot tell whether $2 is green: its head cannot be read: ${out:-gh exited ${rc} with no line}; run swarm.sh merge again"
  fi
  bin="$(gate_bin 2>&1)" || red_refuse "cannot tell whether $2 is green at ${sha:0:7}: ${bin%%$'\n'*}; run swarm.sh merge again"
  rc=0; out="$(net_read "${BASE_CI_WAIT}" "${CI_GATE_ERROR}" ci_gate base "$1" "${sha}")" || rc=$?
  case ${rc} in
    0|2) return 0 ;;
    1) checks="$(red_names_only "${out%%$'\n'*}")"
       rc=0; req="$(net_read "${BASE_CI_WAIT}" "${CI_GATE_ERROR}" ci_gate required "$1" "$2")" || rc=$?
       if (( rc != 0 )); then
         out="$(ci_data <<< "${req%%$'\n'*}")"; out="${out#error }"
         [[ ${rc} -ne 142 ]] || out="no answer within ${BASE_CI_WAIT} s"
         red_refuse "cannot tell whether $2 is green at ${sha:0:7}: $(ci_data <<< "${checks}") is red there, and the checks $2 requires cannot be read: ${out:-ci_gate required exited ${rc}}; run swarm.sh merge again"
       fi
       checks="$(red_required "${checks}" "${req}" | ci_data)"
       [[ -n "${checks}" ]] || return 0
       red_refuse "$2 is red at ${sha:0:7}: ${checks}; nothing but a fix-main story's PR merges into $2 until CI there is green; run swarm.sh merge again then" ;;
    142) out="no answer within ${BASE_CI_WAIT} s" ;;
    *) out="$(ci_data <<< "${out%%$'\n'*}")"; out="${out#error }"; out="${out:-ci_gate base exited ${rc}}" ;;
  esac
  red_refuse "cannot tell whether $2 is green at ${sha:0:7}: ${out}; run swarm.sh merge again"
}

# within <seconds> <command>... — the command in its own process group, the group KILLed after
# <seconds> (at least 1) with exit 142: gh, a Go program, ignores SIGALRM, and ci_gate's gh calls are
# its children. Else the command's own status (128+N for a signal). <seconds> is often a deadline's time
# left, below 0 once a read ran past it: -- keeps perl from taking -1 for a switch of its own (exit 25).
# @<epoch> in place of <seconds> is a deadline to the millisecond (report_read's), with no floor: under
# a millisecond before it the command never runs, and within exits 142 at once. A HUP, INT or TERM to
# within KILLs the command too, exiting 128+N: in a group of its own, it would run on with no alarm.
within() {
  perl -MTime::HiRes -e 'my $t = shift;
    if ($t =~ s/^@//) { $t -= Time::HiRes::time(); exit 142 if $t < 0.001 } else { $t = 1 if $t < 1 }
    defined(my $p = fork) or exit 127;
    if (!$p) { setpgrp; exec @ARGV or exit 127 }
    # The parent sets the group too, before the alarm: one that fires first would KILL no group.
    # It fails harmlessly once the child has run exec, by then in its group. The KILL names the
    # pid as well, for a signal that lands before either setpgrp.
    setpgrp $p, $p;
    my %n = (HUP => 1, INT => 2, TERM => 15);
    for my $s (keys %n) { $SIG{$s} = sub { kill "KILL", -$p, $p; exit 128 + $n{$s} } }
    $SIG{ALRM} = sub { kill "KILL", -$p, $p; exit 142 };
    Time::HiRes::alarm($t); waitpid $p, 0;
    exit($? & 127 ? 128 + ($? & 127) : $? >> 8)' -- "$@"
}

# report_read <name> <command>... — a read that can block (a herdr list or read, a gh call, a git
# fetch), run within the time the report has left, with its output and status. One cut off there
# (142, keeping what it printed), or that would start at or past the deadline (142 at once, not run),
# is named <name> in the skip file (REPORT_SKIP_FILE), which the binary's report reads for its skipped
# line. Reads only: no write and no agent start goes through it.
# With no deadline (REPORT_END unset) it ends the shell it runs in (bash's ${:?}), which a caller's ||
# cannot catch.
# <command> must be a program: within runs it with perl's exec, so a shell function (a gh or herdr
# wrapper of swarm.sh's), a builtin or a pipeline is not found, exits 127 and is never named as
# skipped. Pass the program itself (gh, herdr, git), or `bash -c '<script>' bash <args>` with what the
# script needs inside it: a function it calls is defined or sourced there.
# A cut read is named only while the shell that runs it ($$, which a $( ) subshell shares) is still
# running. A TERM, HUP or INT can end that shell while a $( ) waits on a read: bash 5 exits at once,
# and the subshell would make the skip file afresh at the deadline, after the report removed it.
# macOS's bash 3.2 waits for the $( ) first.
report_read() {
  local name="$1" rc=0; shift
  within "@${REPORT_END:?report_read: no report deadline}" "$@" || rc=$?
  (( rc != 142 )) || [[ -z "${REPORT_SKIP_FILE:-}" ]] || ! kill -0 "$$" 2>/dev/null || echo "${name}" >> "${REPORT_SKIP_FILE}"
  return "${rc}"
}

# REPORT_CACHE_SECONDS: how long next keeps a repo's answer to the reads it makes once per repo (its
# origin's gh repo view, its open PRs' gh pr list, next's unlisted read), in REPORT_CACHE_DIR under the
# project, so the next report within it asks GitHub nothing for that repo: SWARM_REPORT_CACHE_SECONDS
# when it is a whole number, else 90. 0 turns the cache off, and next makes those reads one after
# another, as the tests whose gh stub changes between runs need (tests/test_helpers.sh sets it).
# REPORT_CACHE_RUN is the command form that reads through it (the binary's _report-read), set by
# report_cache_on, and empty outside next, with the cache off or with no binary: cached_read then runs
# gh as it is.
REPORT_CACHE_SECONDS="${SWARM_REPORT_CACHE_SECONDS:-90}"
[[ "${REPORT_CACHE_SECONDS}" =~ ^[0-9]+$ ]] || REPORT_CACHE_SECONDS=90
REPORT_CACHE_DIR=".swarm/report-cache"
REPORT_CACHE_RUN=()

# report_cache_on — set REPORT_CACHE_RUN for the rest of this report, unless the cache is off
# (REPORT_CACHE_SECONDS 0). next_bridge_reads calls it under next's deadline.
report_cache_on() {
  local bin
  (( REPORT_CACHE_SECONDS > 0 )) || return 0
  bin="$(gate_bin 2>/dev/null)" || return 0
  REPORT_CACHE_RUN=("${bin}" _report-read "${PROJECT_DIR}/${REPORT_CACHE_DIR}" "${REPORT_CACHE_SECONDS}" --)
}

# cached_read gh <args>... — gh <args>, its answer from the report cache when one under
# REPORT_CACHE_SECONDS old is there (kept_read), even at or past the deadline, as it costs no read;
# else read and kept, through report_read, named as report_wrappers names it, so a read cut at the
# deadline exits 142 and is named. The binary's _report-read makes that read in a detached copy of
# itself, which the deadline's kill does not reach: a cut read runs on until it ends or
# REPORT_CACHE_SECONDS pass (REPORT_SECONDS, when that is longer), and its answer is kept as one that
# finished in time is, so the next report finds it. With REPORT_CACHE_RUN empty (watch's repo_slug) it
# runs gh, the caller's function or the program, as it is.
cached_read() {
  if [[ ${#REPORT_CACHE_RUN[@]} -eq 0 ]]; then "$@"; return; fi
  kept_read "$@" || report_read "gh ${*:2:2}" "${REPORT_CACHE_RUN[@]}" "$@" </dev/null
}

# kept_read gh <args>... — print the report cache's answer to gh <args> and succeed, when it keeps one
# under REPORT_CACHE_SECONDS old: the binary's _report-reads kept form, which never starts gh. Fails
# with nothing otherwise, and with REPORT_CACHE_RUN empty. It never waits on another reader's lock of
# the same read: that is a miss too. KEPT_SECONDS bounds it all the same, as a process start on a
# loaded machine.
KEPT_SECONDS=2
kept_read() {
  [[ ${#REPORT_CACHE_RUN[@]} -gt 0 ]] || return 1
  within "${KEPT_SECONDS}" "${REPORT_CACHE_RUN[0]}" _report-reads "${PROJECT_DIR}/${REPORT_CACHE_DIR}" \
    "${REPORT_CACHE_SECONDS}" -- "$@" </dev/null 2>/dev/null
}

# report_prefetch — run the gh reads on stdin (one a line, its words split by tabs, as read_args
# prints them, a line's reads of one chain joined by --then) all at once, through the binary's
# _report-reads, into the report cache: so a board of many repos waits about its slowest read, not their
# sum. Within the report's deadline; a read cut there runs on in a detached copy of the binary and is
# kept when it ends, as one that finished is, and a failed one is not kept: the caller's own
# cached_read of it then reads again, or is cut and named.
# Prints nothing and returns 0. With REPORT_CACHE_RUN empty it reads nothing.
report_prefetch() {
  [[ ${#REPORT_CACHE_RUN[@]} -gt 0 ]] || { cat > /dev/null; return 0; }
  within "@${REPORT_END:?report_prefetch: no report deadline}" "${REPORT_CACHE_RUN[0]}" _report-reads \
    "${PROJECT_DIR}/${REPORT_CACHE_DIR}" "${REPORT_CACHE_SECONDS}" >/dev/null 2>&1 || true
}

# read_args <word>... — the words joined by tabs on one line: a read as report_prefetch takes it, and
# as cached_read's caller splits it back (IFS=$'\t' read -r -a), so both make the same read.
read_args() { local IFS=$'\t'; printf '%s\n' "$*"; }

# report_due <name> — succeed while the report's deadline (REPORT_END) is ahead. At or past it, add
# <name> to the skip file, after the reads already cut there, and fail, so the caller makes none of
# that read. Only between_turns calls it, under the _next-reads arm's deadline.
report_due() {
  perl -MTime::HiRes=time -e 'exit(time < shift ? 0 : 1)' -- "${REPORT_END:?report_due: no report deadline}" && return 0
  [[ -z "${REPORT_SKIP_FILE:-}" ]] || echo "$1" >> "${REPORT_SKIP_FILE}"
  return 1
}

# report_wrappers — define herdr, gh and claude as functions, one set the _next-reads arm (next_bridge_reads)
# sets under a report's deadline, next's or status's, so every report names a cut read the same way. Each runs
# its program through report_read with stdin from /dev/null, since within runs it in a process group of
# its own, where a read of the terminal would stop it until the deadline (and a read inside a while-read
# loop must not eat the loop's input). A read is named for the program and its first two words
# (`herdr agent list`, `gh pr list`), claude for one (`claude agents`), and any gh api read `gh api`
# alone: its path differs per call, and each would be named. Safe under set -u with fewer words. The arm
# adds its answer to herdr agent list on top, whose other reads go on to report_herdr. unset -f herdr gh
# claude removes them.
# shellcheck disable=SC2329 # the readers status and next run call these functions by name
report_wrappers() {
  herdr() { report_herdr "$@"; }
  claude() { report_read "claude ${1:-}" claude "$@" </dev/null; }
  gh() { if [[ "${1:-}" == api ]]; then report_read "gh api" gh "$@" </dev/null; else report_read "gh ${*:1:2}" gh "$@" </dev/null; fi; }
}

# report_herdr <args>... — herdr <args> through report_read, as report_wrappers' herdr runs it.
report_herdr() { report_read "herdr ${*:1:2}" herdr "$@" </dev/null; }

# next_bridge_reads <kind> [arg...] — the _next-reads arm: reads next makes that other epics port,
# answered for the binary in one bash start, one `<key><TAB><value>` record a line. Kinds:
#   step              main_red's line as `red <sha> <owner/repo> <base> <checks>` (tab-separated, its
#                     checks as ci_data makes them), when it has one; then `no-agent <line>` for each line
#                     no_agent_lines prints, and `no-agent-exit <its exit>` (2: it could not check); then
#                     `exclude <line>` for each of board_excludes' lines, which the release arm reads.
#   red               the step kind's records with no read of no_agent_lines (its exit 2, as when it could
#                     not check): next reads it for its front lines, before herdr's list.
#   report <name>...  `own <pane>` for each of own_panes' panes, once; then for each agent name
#                     `name <name>`, `pane <agent_field pane_id>`, `status <agent_field agent_status any>`,
#                     `stop <stop_kind on that pane, none with no pane>`, `epic <conduct_epic>` (an empty value for none),
#                     and `queued <line>` for each line queued_lines prints, in next_bridge_queued's poll-cache
#                     context (WATCH_SHARE set, and ci_gate cut at the deadline).
#   holds <slug>...   `hold <slug> <yes|no> <yes|no>` for each: no_agent_granted, then has_records.
#   rows [--holds <holds>] <file>...  for each item file in review, `item <file>`, then `row <line>` for
#                     each of merge_rows' lines, with protected_holds (or the <holds> the caller read) and
#                     costs_tags read once for them all, as waiting_on_user reads them. A story's rows name
#                     its slug, an epic's `epic <slug>`.
#   fields <name>...  the report kind's `own` lines, then each name's `name`, `pane`, `status` and `epic`
#                     records: what it reads from herdr's one list and the board, with no pane read and
#                     no gh call.
#   stop <name> <pane>  `stop <stop_kind <name> <pane>>`, an empty value for none: one pane read, as
#                     conductor_stop makes it, even for an empty pane; then, as conductor_stop's
#                     session_state reads it next, `claude <line>` for each line of claude_agents' listing
#                     and `claude-exit <its exit>`.
#   between <name>    `between yes` when between_turns says the agent is between turns, else `between no`.
#   queued <name>...  for each conductor `name <name>`, then `queued <line>` for each line queued_lines
#                     prints, in next_bridge_queued's context, with queued_prefetch's reads first when
#                     the report cache is on.
#   records <label>... `records <label> <yes|no>` for each: has_records.
#   costs <file>...   `costs <file> <tag>` for each item: costs_tags' tag, an empty value for none.
#   builder-state <slug>...  `builder <slug> <open|none|unknown>` for each: builder_state.
#   status-agents <name> <pane>...  status's Agents reads, in one bash start and in status_report's
#                     order: `claude <line>` for each line of claude_agents' listing (none when it
#                     failed) and `claude-exit <its exit>`; then pane_check for each name and pane
#                     pair, its output dropped as status drops it, and `checked <name>`: it keeps
#                     PANE_DIR/<name> and logs a stop it finds, as status's pane reads do; then
#                     `upgrade <line>` for each line upgrade_status prints, blank ones too, over herdr's
#                     one list and that listing (a failed claude read gives it none).
# herdr's agent list is the file SWARM_REPORT_AGENTS_FILE names: the one list the caller read, so every
# reader here sees the same agents and none asks herdr for it again. With no file, or one that cannot
# be read, the list failed, and every reader fails alike, as an empty LEAD_AGENTS_OK says. With
# SWARM_REPORT_END set (the report's deadline, epoch seconds to the millisecond, as REPORT_END), herdr's
# other reads, gh and claude are report_wrappers', so each read is cut at that deadline and named in
# SWARM_REPORT_SKIP_FILE, and queued_lines' gh reads go through the report cache (report_cache_on). It
# writes nothing but those caches and the skip file, as next writes them, and status-agents' pane files and
# incident lines, as status writes them. Dies on an unknown kind, a status-agents with an odd number
# of arguments, or a deadline that is not epoch seconds.
# next_bridge_queued <conductor> — queued_lines' lines for the conductor, in next's queued lines'
# poll-cache context: WATCH_SHARE set as watch sets it, and under a report's deadline ci_gate run through
# report_read, as its gh calls are the binary's, which report_wrappers' gh never sees. The arm runs it
# in a process substitution, so both end with it.
# shellcheck disable=SC2329 # queued_line calls ci_gate
next_bridge_queued() {
  # shellcheck disable=SC2034 # queued_line reads it
  local WATCH_SHARE; WATCH_SHARE="$(watch_share)"
  [[ -z "${REPORT_END:-}" ]] || ci_gate() { report_read "ci_gate $1" "$(gate_bin)" _ci-gate "$@" </dev/null; }
  queued_lines "$1"
}

# shellcheck disable=SC2329 # herdr and ci_gate are called by the readers it runs
next_bridge_reads() {
  local kind="${1:-}" file="${SWARM_REPORT_AGENTS_FILE:-}" line rc sha repo base checks n pane k f slug granted=" "
  shift || true
  # next ran these readers inside its command substitutions, where errexit is off: so they run here, and
  # a reader's own failed test (queued_prefetch's last && chain, under pipefail) ends no reader early.
  set +e
  # shellcheck disable=SC2034 # the readers below (no_agent_lines, herdr) read them
  local LEAD_AGENTS="" LEAD_AGENTS_OK="" LEAD_AGENTS_READ=1
  if [[ -n "${file}" ]] && LEAD_AGENTS="$(cat "${file}" 2>/dev/null)"; then LEAD_AGENTS_OK=1; else LEAD_AGENTS=""; fi
  if [[ -n "${SWARM_REPORT_END:-}" ]]; then
    [[ "${SWARM_REPORT_END}" =~ ^[0-9]+(\.[0-9]+)?$ ]] \
      || die "_next-reads: SWARM_REPORT_END is '${SWARM_REPORT_END}', not epoch seconds"
    REPORT_END="${SWARM_REPORT_END}"; REPORT_SKIP_FILE="${SWARM_REPORT_SKIP_FILE:-}"
    report_wrappers; report_cache_on
  fi
  herdr() {
    if [[ "$*" == "agent list" ]]; then
      [[ -n "${LEAD_AGENTS_OK}" ]] || return 1
      printf '%s\n' "${LEAD_AGENTS}"; return 0
    fi
    if [[ -n "${REPORT_END:-}" ]]; then report_herdr "$@"; else command herdr "$@"; fi
  }
  case "${kind}" in
    step|red)
      read -r sha repo base checks <<< "$(main_red)" || true
      [[ -z "${sha}" ]] || printf 'red\t%s\t%s\t%s\t%s\n' "${sha}" "${repo}" "${base}" "$(ci_data <<< "${checks}")"
      rc=2; line=""
      if [[ "${kind}" == step ]]; then rc=0; line="$(no_agent_lines)" || rc=$?; fi
      while IFS= read -r n; do [[ -z "${n}" ]] || printf 'no-agent\t%s\n' "${n}"; done <<< "${line}"
      printf 'no-agent-exit\t%s\n' "${rc}"
      while IFS= read -r line; do printf 'exclude\t%s\n' "${line}"; done < <(board_excludes) ;;
    report|fields)
      while IFS= read -r pane; do [[ -z "${pane}" ]] || printf 'own\t%s\n' "${pane}"; done < <(own_panes)
      for n in "$@"; do
        pane="$(agent_field "${n}" pane_id)"
        printf 'name\t%s\npane\t%s\nstatus\t%s\n' "${n}" "${pane}" "$(agent_field "${n}" agent_status any)"
        if [[ "${kind}" == report ]]; then
          # With no pane of this project, no pane text is read: stop_kind would find no stop in none.
          k=""; [[ -z "${pane}" ]] || k="$(stop_kind "${n}" "${pane}")" || k=""
          printf 'stop\t%s\n' "${k}"
        fi
        printf 'epic\t%s\n' "$(conduct_epic "${n}")"
        [[ "${kind}" == report ]] || continue
        while IFS= read -r line; do [[ -z "${line}" ]] || printf 'queued\t%s\n' "${line}"; done < <(next_bridge_queued "${n}")
      done ;;
    stop)
      k="$(stop_kind "${1:-}" "${2:-}")" || k=""
      printf 'stop\t%s\n' "${k}"
      rc=0; line="$(claude_agents)" || rc=$?
      while IFS= read -r n; do printf 'claude\t%s\n' "${n}"; done <<< "${line}"
      printf 'claude-exit\t%s\n' "${rc}" ;;
    between)
      if between_turns "${1:-}"; then printf 'between\tyes\n'; else printf 'between\tno\n'; fi ;;
    queued)
      # The prefetch reads every repo the conductors' watches cover at once in the
      # background while the lines are worked out, and is waited for before the arm returns.
      local pre="" cs=""
      for n in "$@"; do cs+="${n}"$'\n'; done
      if [[ -n "${cs}" && ${#REPORT_CACHE_RUN[@]} -gt 0 ]]; then
        queued_prefetch "${cs}" </dev/null >/dev/null 2>&1 & pre=$!
      fi
      for n in "$@"; do
        printf 'name\t%s\n' "${n}"
        while IFS= read -r line; do [[ -z "${line}" ]] || printf 'queued\t%s\n' "${line}"; done < <(next_bridge_queued "${n}")
      done
      [[ -z "${pre}" ]] || wait "${pre}" 2>/dev/null || true ;;
    records)
      for slug in "$@"; do
        k="no"; if has_records "${slug}"; then k="yes"; fi
        printf 'records\t%s\t%s\n' "${slug}" "${k}"
      done ;;
    costs)
      [[ $# -gt 0 ]] || return 0
      local i=0 tags=()
      while IFS= read -r line; do tags+=("${line}"); done < <(costs_tags "$@")
      for f in "$@"; do printf 'costs\t%s\t%s\n' "${f}" "${tags[i]-}"; i=$((i + 1)); done ;;
    holds)
      if [[ $# -gt 0 ]]; then granted+="$(granted_merge "$@" | tr '\n' ' ')"; fi
      for slug in "$@"; do
        line="no"; [[ "${granted}" != *" ${slug} "* ]] || line="yes"
        k="no"; if has_records "${slug}"; then k="yes"; fi
        printf 'hold\t%s\t%s\t%s\n' "${slug}" "${line}" "${k}"
      done ;;
    rows)
      local holds="" hread="" tags=() i=0
      if [[ "${1:-}" == --holds ]]; then holds="${2-}"; hread=1; shift 2 || shift $#; fi
      [[ $# -gt 0 ]] || return 0
      [[ -n "${hread}" ]] || holds="$(protected_holds)"
      while IFS= read -r line; do tags+=("${line}"); done < <(costs_tags "$@")
      for f in "$@"; do
        slug="${f##*/}"; slug="${slug%.md}"
        [[ "${f}" != "${BOARD}/epics/"* ]] || slug="epic ${slug}"
        printf 'item\t%s\n' "${f}"
        while IFS= read -r line; do printf 'row\t%s\n' "${line}"; done < <(merge_rows "${f}" "${slug}" "${holds}" "${tags[i]-}")
        i=$((i + 1))
      done ;;
    builder-state)
      for slug in "$@"; do printf 'builder\t%s\t%s\n' "${slug}" "$(builder_state "${slug}" </dev/null)"; done ;;
    status-agents)
      (( $# % 2 == 0 )) || die "_next-reads: status-agents takes <name> <pane> pairs, and was given $# argument(s)"
      # pane_check sets pane_kind, pane_at and pane_line for its caller, kept local here; upgrade_status
      # reads agents and sessions as its caller's locals.
      # shellcheck disable=SC2034 # pane_check and upgrade_status read and set them
      local pane_kind pane_at pane_line agents="${LEAD_AGENTS}" sessions=""
      rc=0; sessions="$(claude_agents)" || rc=$?
      (( rc == 0 )) || sessions=""
      [[ -z "${sessions}" ]] || while IFS= read -r line; do printf 'claude\t%s\n' "${line}"; done <<< "${sessions}"
      printf 'claude-exit\t%s\n' "${rc}"
      while [[ $# -gt 0 ]]; do
        pane_check "$1" "$2" > /dev/null
        printf 'checked\t%s\n' "$1"; shift 2
      done
      while IFS= read -r line; do printf 'upgrade\t%s\n' "${line}"; done < <(upgrade_status) ;;
    *) die "_next-reads: takes step, red, report <name>..., fields <name>..., stop <name> <pane>, between <name>, queued <name>..., records <label>..., costs <file>..., holds <slug>..., rows [--holds <holds>] <file>..., builder-state <slug>... or status-agents <name> <pane>..., not '${kind}'" ;;
  esac
}

# RATE_SAID: the reset rate_backoff last said a wait for, so a loop says each wait once.
RATE_SAID=""

# rate_backoff <loop> [graphql|rest|both] — a poll loop's read of .swarm/gh-rate before its pause (wait --lead's,
# named by <loop>; the watch and wait-pr entries run internal/ghrate's Backoff in process): sets
# RATE_TIMES to how many of its intervals the pause lasts, and RATE_WAIT to 0,
# or to the seconds until a few seconds past a reset. The binary's _rate-backoff entry
# (cmd/swarm/rate_backoff.go, internal/ghrate's Backoff) judges it and prints `<times> <wait> <said reset>`.
# It judges the budget the loop's next poll spends: REST's for wait --lead, which passes no second word,
# and for a loop whose last poll fell back to REST (rest); GraphQL's for one whose last poll read by
# GraphQL (graphql), unless that is nearly spent; the longer pause of the two for one that read by both.
# Under 2% of the limit left it waits for the reset, said on stderr once a reset: RATE_SAID
# hands the entry the reset last said, and takes back the one it says, so each loop says a wait once.
# A reading that is missing, cannot be read or does not parse, or whose reset has passed, is one
# interval, and so is a run of the entry that fails. Merges and one-off reads never call it: only the
# loops that repeat. wait --lead's own reads are plain, so it goes by the readings watch's and wait-pr's
# conditional reads leave.
rate_backoff() {
  local out times wait said
  RATE_TIMES=1 RATE_WAIT=0
  out="$(binary_run _rate-backoff "$1" "${2:-}" "${RATE_SAID}")" || return 0
  read -r times wait said <<< "${out}"
  [[ "${times}" =~ ^[0-9]+$ && "${wait}" =~ ^[0-9]+$ && "${said}" =~ ^[0-9]+$ ]] || return 0
  # shellcheck disable=SC2034 # wait --lead (bin/lib/lifecycle.sh) reads RATE_TIMES and RATE_WAIT
  RATE_TIMES=${times} RATE_WAIT=${wait} RATE_SAID=${said}
}

# merge_frame — export what merge's release upgrade (cmd/swarm/merge.go, the binary's _release-upgrade
# in process) takes from bash, for the binary that dispatch execs: the install plugin_id read (PLUGIN,
# MARKETPLACE and PLUGIN_CACHED), upgrade_path's PATH, and 1 or empty for [[ -t 0 ]] and [[ -t 2 ]],
# which no Go file may ask.
merge_frame() {
  export SWARMDEV_PLUGIN="${PLUGIN}" SWARMDEV_MARKETPLACE="${MARKETPLACE}" SWARMDEV_PLUGIN_CACHED="${PLUGIN_CACHED}" \
    SWARMDEV_STDIN_TTY="" SWARMDEV_STDERR_TTY="" SWARMDEV_UPGRADE_PATH
  SWARMDEV_UPGRADE_PATH="$(upgrade_path)"
  [[ ! -t 0 ]] || SWARMDEV_STDIN_TTY=1
  [[ ! -t 2 ]] || SWARMDEV_STDERR_TTY=1
}

# plugin_repo — this plugin's GitHub repo, owner/name in lower case, from plugin.json's repository: a
# string or an object with a url, as https, git+https, ssh or git@ URL, with or without .git. The
# binary's _reader plugin-repo reads it (cmd/swarm/reader_plugin.go, the rules in internal/plugin's
# Repo). It fails, printing nothing on stdout, when plugin.json cannot be read or names no GitHub repo.
plugin_repo() { binary_run _reader plugin-repo; }

# plugin_own <owner/repo> — true when <owner/repo>, lower-cased, is this plugin's own repo (plugin_repo,
# as internal/release's Docs compares them): the binary's _reader plugin-own (cmd/swarm/reader_plugin_own.go,
# internal/release's Own) prints own. It prints foreign for any other repo and when plugin_repo cannot
# answer, and a binary that is missing or fails prints no own line, so a rule for the own repo alone
# fails closed to the rule every repo has.
plugin_own() { [[ "$(release_reader plugin-own "$1")" == own ]]; }

# watch_scope [--epic <slug>|--backlog] [repo...] — set WATCH_HEADS and WATCH_NAMES for next's queued: lines
# (queued_lines), as the watch entry (cmd/swarm/watch.go) scopes a watch. With
# --epic, only that epic's stories' story/<slug> heads count, and the fix-main stories' (no epic, but
# every conductor builds and merges one), and with --backlog only those of stories with no epic
# (WATCH_HEADS empty: every story/* head); the default repos are then those stories' repos: a
# conductor must not wake for another epic's PR on the same board. WATCH_NAMES holds each
# repo as the board names it (repo_slug resolves one). The binary's _watch-names builds the default
# list: a scoped watch leaves out the repo of a story no agent builds (a lead story's, which can name
# a board kept outside any repo). Dies with no repo to watch.
watch_scope() {
  local epic="" stories=("${BOARD}"/stories/*.md) f opts=() names
  WATCH_HEADS=""
  if [[ "${1:-}" == --epic || "${1:-}" == --backlog ]]; then
    # The backlog's stories are those whose epic: is empty; heads stays non-empty, so no other PR counts.
    if [[ "$1" == --epic ]]; then
      epic="${2:?watch --epic needs an epic slug}"; shift 2
      [[ -f "${BOARD}/epics/${epic}.md" ]] || die "watch: no epic ${BOARD}/epics/${epic}.md"
    else shift; fi
    stories=(); WATCH_HEADS="-"; opts+=(--agent)
    for f in "${BOARD}"/stories/*.md; do
      [[ -f "${f}" && "$(basename "${f}")" != README.md ]] || continue
      [[ "$(fm "${f}" epic)" == "${epic}" || ( -n "${epic}" && "$(basename "${f}")" == fix-main-*.md ) ]] || continue
      stories+=("${f}"); WATCH_HEADS="${WATCH_HEADS} story/$(basename "${f}" .md)"
    done
  fi
  WATCH_NAMES=("$@")
  # Default: the project (when it is a repo) plus every repo a story names, so a new repo needs no edit here.
  if [[ ${#WATCH_NAMES[@]} -eq 0 ]]; then
    names="$(binary_run _watch-names ${opts[@]+"${opts[@]}"} ${stories[@]+"${stories[@]}"})" \
      || die "watch: cannot read the repos the board's stories name"
    read -r -a WATCH_NAMES <<< "${names}"
  fi
  # With nothing to poll, there are no queued: lines to read.
  [[ ${#WATCH_NAMES[@]} -gt 0 ]] || die "watch: no repo to watch${epic:+ for epic ${epic}}"
}

# repo_slug <name> — the repo's owner/name, from its own origin: repos on one board need not share an
# owner. Under next the read of a repo with an origin goes through the report cache (cached_read). Prints why and fails when
# there is no such repo or it has no GitHub origin; when the read was cut at a report's deadline
# (report_read's 142, under next's deadline), which says nothing of the origin, it says so and
# returns 142.
# The name gh gives is kept (repo_name) while that origin URL is unchanged, and a kept name is printed
# with no read at all, so each next does not ask gh again (the watch entry reads and keeps the same
# names, cmd/swarm/red_scan.go's redScanRepoSlug). A read that failed or was cut keeps
# no name, and nor does a repo with no origin URL to keep it under.
repo_slug() {
  local src rc=0 argv origin own
  src="$(repo_dir "$1")" || { echo "watch $1: ${src}"; return 1; }
  origin="$(git -C "${src}" remote get-url origin 2>/dev/null)" || origin=""
  if own="$(repo_name get "${origin}")"; then echo "${own}"; return 0; fi
  own="$(repo_slug_read)" || rc=$?
  (( rc != 142 )) || { echo "the read of ${src}'s GitHub origin was cut at the report's deadline"; return 142; }
  (( rc == 0 )) || { echo "no GitHub origin for ${src}"; return 1; }
  repo_name put "${origin}" "${own}"
  echo "${own}"
}

# repo_slug_read — repo_slug's read of gh, for its caller's origin (repo_slug's locals origin, argv and
# rc): what gh printed, with the read's status. repo_slug runs it in a command substitution, to keep
# the name it prints.
repo_slug_read() {
  if [[ -z "${origin}" ]]; then
    # An empty origin would drop out of origin_read's split, leaving gh repo view to read the working
    # folder's repo: gh is asked of "" itself, uncached, as before the cache.
    gh repo view "" --json nameWithOwner -q .nameWithOwner || rc=$?
  else
    IFS=$'\t' read -r -a argv <<< "$(origin_read "${origin}")"
    cached_read "${argv[@]}" || rc=$?
  fi
  return "${rc}"
}

# origin_read <origin URL> — repo_slug's read of the origin, as read_args prints it.
origin_read() { read_args gh repo view "$1" --json nameWithOwner -q .nameWithOwner; }

# watch_repos — set WATCH_REPOS to WATCH_NAMES resolved (repo_slug), each owner/name once, for next's
# queued: lines: a story's repo: can name the project's own repo. One that cannot be resolved is left
# out: warned of on stderr, or, when its read was cut at the deadline, named on a `not checked:` line on
# stdout, in place of its queued: lines.
watch_repos() {
  local name r rc
  WATCH_REPOS=()
  for name in "${WATCH_NAMES[@]}"; do
    rc=0
    r="$(repo_slug "${name}" 2>/dev/null)" || rc=$?
    if (( rc == 142 )); then
      echo "not checked: ${name}'s open PRs waiting for a review (gh repo view cut at ${REPORT_SECONDS} s)"; continue
    elif (( rc != 0 )); then echo "warning: ${r}, so its PRs waiting for a review are unknown" >&2; continue; fi
    [[ " ${WATCH_REPOS[*]-} " == *" ${r} "* ]] || WATCH_REPOS+=("${r}")
  done
}

# queued_line <owner/repo> <n> <sha> <branch> — "queued: <repo> #<n> <branch> green <m>m with no review
# on <sha7>" for an open, mergeable PR (the caller's to check; an open PR has not merged) whose story an
# agent builds (agent_kind: a lead story's PR is the lead's), with no review agent's review on <sha>
# (review_on_head, which counts a head merge made from a reviewed head), and
# green by ci_gate's rule for queue_minutes or more (ci_gate age). The file
# checks come first, so a reviewed head costs no gh call. Nothing otherwise, or when gh cannot tell,
# but a `not checked:` line naming the PR when next's ci_gate age was cut at the deadline (142).
# With WATCH_SHARE set (next_bridge_queued, for next's queued: lines), ci_gate age's check-runs and
# status reads go through the poll cache, so next shares them with concurrent watches, whose queued line
# the watch entry (cmd/swarm/watch.go) reads in process by the same rule and cache.
queued_line() {
  local slug="${4#story/}" m share_dir=""
  if [[ -f "${BOARD}/stories/${slug}.md" ]] && ! agent_kind "$(fm "${BOARD}/stories/${slug}.md" kind)"; then return 0; fi
  if review_on_head "${slug}" "$3"; then return 0; fi
  if (( ${WATCH_SHARE:-0} > 0 )); then share_dir="${PROJECT_DIR}/.swarm/poll-cache"; fi
  m="$(SWARM_POLL_CACHE="${share_dir}" SWARM_POLL_CACHE_SECONDS="${WATCH_SHARE:-0}" SWARM_GH_ETAG="" \
    ci_gate age "$1" "$3" 2>/dev/null)" || {
    [[ $? != 142 ]] || echo "not checked: whether $1 #$2 $4 waits for a review (ci_gate age cut at ${REPORT_SECONDS} s)"
    return 0; }
  # shellcheck disable=SC2154 # assigned in another file
  if [[ "${m}" =~ ^[0-9]+$ ]] && (( m >= CFG_queue_minutes )); then echo "queued: $1 #$2 $4 green ${m}m with no review on ${3:0:7}"; fi
}

# queued_prs <owner/repo> <heads> — queued_line for each open, mergeable story/* PR in <heads> (empty:
# every one), leaving out heads already sent to their conductor (watch-seen's queued <sha7>, from
# watch or a tell's note: internal/notes' QueuedSent). next's lines. Its list (queued_read) goes
# through the report cache, so it can be up to REPORT_CACHE_SECONDS old. It warns on stderr when gh cannot list the PRs, and prints a
# `not checked:` line in place of the repo's lines when the list was cut at the deadline.
queued_prs() {
  local rows n sha br argv rc=0
  IFS=$'\t' read -r -a argv <<< "$(queued_read "$1")"
  rows="$(cached_read "${argv[@]}")" || rc=$?
  if (( rc == 142 )); then echo "not checked: $1's open PRs waiting for a review (gh pr list cut at ${REPORT_SECONDS} s)"; return 0
  elif (( rc != 0 )); then echo "warning: gh cannot list $1's open PRs, so which of them wait for a review is unknown" >&2; return 0; fi
  while read -r n sha br; do
    [[ -n "${n}" && ( -z "$2" || " $2 " == *" ${br} "* ) ]] || continue
    if grep -qx "queued ${sha:0:7}" "${STATE_DIR}/watch-seen" 2>/dev/null; then continue; fi
    queued_line "$1" "${n}" "${sha}" "${br}"
  done <<< "${rows}"
}

# queued_read <owner/repo> — queued_prs' list of the repo's open, mergeable story/* PRs, as read_args
# prints it.
queued_read() {
  read_args gh pr list -R "$1" --state open --json number,headRefOid,headRefName,mergeable \
    -q '.[] | select((.headRefName | startswith("story/")) and .mergeable == "MERGEABLE") | "\(.number) \(.headRefOid) \(.headRefName)"'
}

# watch_share — the poll cache's max age, in whole seconds, for next's queued: lines (WATCH_SHARE), as the
# watch entry's reads take it: one under a poll (WATCH_POLL, scaled as nap: 59 s), 0 (off) for a scaled
# poll under 2 s.
watch_share() { awk -v s="$(scaled "${WATCH_POLL}")" 'BEGIN { n = int(s) - 1; print (n > 0 ? n : 0) }'; }

# ref_in <repo-dir> <ref> <branch> — 0 when <ref>'s head is in <branch>, 1 when it is not, 2 when
# git cannot tell (a missing ref, or a merge-base cut at its bound), and 128 plus the signal when a TERM,
# HUP or INT stopped it. The binary's _ref-in answers (internal/base's RefIn), with merge-base bound at
# RefReadWait (60 s) under a report too.
ref_in() { binary_run _ref-in "$1" "$2" "$3" </dev/null; }

# fetch_branch <repo-dir> <branch> — fetch origin's <branch> into origin/<branch>; returns 2 when
# origin answered and has no such branch, 128 plus the signal when a TERM, HUP or INT stopped it, and 1
# for any other failure; its callers tell only 0 and 2 apart. The binary's _fetch-branch fetches
# (internal/base's FetchBranch). With no report running (REPORT_END unset), the fetch and then ls-remote
# each run within RefReadWait (60 s). A fetch cut there still asks ls-remote, as any failed fetch does, so
# a hung origin holds it at most twice the bound. Under a report, each runs within the time left before
# REPORT_END, handed down as SWARM_REPORT_END, and a read cut there, or due at or past it, is named in
# REPORT_SKIP_FILE (SWARM_REPORT_SKIP_FILE), as report_read names a cut read. git runs in a
# process group of its own, which a cut, or a signal that stops the binary, kills whole, ssh and all. A
# fetch KILLed mid-update can leave a <ref>.lock behind. Its callers then
# fail closed (merge --release refuses), and git's error on the next fetch by hand names the lock file,
# which the lead removes once no git runs in that clone.
fetch_branch() { SWARM_REPORT_END="${REPORT_END:-}" SWARM_REPORT_SKIP_FILE="${REPORT_SKIP_FILE:-}" binary_run _fetch-branch "$1" "$2" </dev/null; }

# stacked_parents <child> [on|left] — the parents the child's current build stacked on, on one line: the
# binary's _stacked-parents (internal/stacked's Parents) over EVENTS_LOG, the one copy of the rule. With
# no mode, every parent, merged in then left out (a handover's Merge after names them all); with on,
# those merged in, whose branches the child holds; with left, those left out, whose code reaches the
# child only through the base. A log that is not there gives no parents. A failed run, one over a log
# that is there and cannot be read too, prints nothing and returns its code, with the binary's line on
# stderr.
stacked_parents() { binary_run _stacked-parents "$@" </dev/null; }

