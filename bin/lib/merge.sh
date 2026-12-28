# shellcheck shell=bash

# What GitHub concludes a check run, commit status or workflow run with: what follows a check's name
# in ci_gate's lines, " (<conclusion>)". A name may hold parentheses of its own ("test (linux)").
# shellcheck disable=SC2034 # internal/fixmain's and internal/prqueue's recorders read it from here
CI_CONCLUSIONS='failure|cancelled|timed_out|action_required|startup_failure|stale|error|skipped|neutral|success'
# shellcheck disable=SC2034 # read in bin/lib/lifecycle.sh
BASE_HEAD_WAIT=30       # how long a read of a base's head commit may take (lead_bases); cmd/swarm/fix_main.go keeps reconcile's green mains' copy, internal/merge/redbase.go merge's red base step's
# shellcheck disable=SC2034 # read in bin/lib/lifecycle.sh
HERDR_LIST_WAIT=30      # how long a read of herdr's agent list may take, by default: a restart's and the lead's; cmd/swarm/conductor_note.go keeps a note's copy
# REPORT_SECONDS: how long a report (status, next) may spend on reads that can block:
# SWARM_REPORT_SECONDS when it is a whole number above 0, else 30. A 0, a negative or a word would put
# the deadline at the start, so every read would be skipped unrun.
REPORT_SECONDS="${SWARM_REPORT_SECONDS:-30}"
[[ "${REPORT_SECONDS}" =~ ^[1-9][0-9]*$ ]] || REPORT_SECONDS=30
# shellcheck disable=SC2034 # read in bin/lib/lifecycle.sh
BASE_CI_WAIT=60         # how long one read of CI there, or on a merge commit, may take (lead_bases); cmd/swarm/fix_main.go keeps clear_red_main's copy, internal/merge/redbase.go merge's red base step's
# shellcheck disable=SC2034 # binary_frame_exec (bin/lib/binary.sh) reads it
MERGE_CI_SECONDS=1800   # how long merge waits for CI on the merge commit, and on a head it merged the base into, which the review brief quotes (binary_frame_exec hands it on; cmd/swarm/merge.go reads SWARM_MERGE_CI_SECONDS in its place, for tests)
# shellcheck disable=SC2034 # binary_frame_exec (bin/lib/binary.sh) reads it
MERGE_BASE_ROUNDS=3     # rounds of merging a moved base in and waiting for the new head's CI before merge refuses (internal/merge's Rounds; at most 3), which the review brief quotes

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
# its key=value tail), or a close-when-idle line saying the waiter (_close-when-idle) closed it, which it does only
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
# fails, saying why, on an events.tsv that is there and cannot be read.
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

# within <seconds> <command>... — the command in its own process group, the group KILLed after
# <seconds> (at least 1) with exit 142: gh, a Go program, ignores SIGALRM, and ci_gate's gh calls are
# its children. Else the command's own status (128+N for a signal). <seconds> is often a deadline's time
# left, below 0 once a read ran past it: -- keeps perl from taking -1 for a switch of its own (exit 25).
# @<epoch> in place of <seconds> is a deadline to the millisecond, with no floor: under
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
# REPORT_SKIP_FILE (SWARM_REPORT_SKIP_FILE), which the report's skipped line lists. git runs in a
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

