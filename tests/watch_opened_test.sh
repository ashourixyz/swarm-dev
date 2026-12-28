#!/usr/bin/env bash
# watch_opened_test.sh — a conductor's watch (--epic or --backlog) returns once when a story PR of its
# own opens, `<repo> #<n> <branch> opened`, except a lead story's, a fix-main story's or one whose head
# a review agent has reviewed or started on; the lead's bare watch never says it. gh is a stub on PATH
# answering from prlist.json; every check run is still running, so a watch with nothing to say polls on.
# It also drives the bridge arms the Go runs for rules other epics own (_ladder-step, _review-on-head), and
# _story-env, which the Go's review scan runs through swarm.sh and the binary now answers.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
# shellcheck source=tests/stall_age_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/stall_age_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# A watch a check left running is stopped, its whole group, and every process that names the root (a gh
# call of its own group, which the group's stop misses), before the root goes (test_helpers.sh).
trap 'stop_groups "${ROOT}/groups"; stop_named "${ROOT}"; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

mkdir -p "${ROOT}/bin"
printf '#!/bin/sh\nF="%s"\n' "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'EOF'
echo "$*" >> "$F/calls"
q=""; for a in "$@"; do [ "$p" = -q ] && q="$a"; p="$a"; done
case "$1 $2" in
  "repo view") echo "${3#https://github.com/}"; exit 0 ;;
esac
case "$2 $3" in
  # on-list, when there, runs once after svc's list is read: a change to the board or the PRs made
  # while a watch runs, past its start.
  "--paginate repos/o/svc/pulls?"*) out="$(jq -r "$q" "$F/prlist.json")" || exit 1
    [ ! -f "$F/on-list" ] || { sh "$F/on-list"; rm -f "$F/on-list"; }; printf '%s\n' "${out}"; exit 0 ;;
  "--paginate repos/o/svc2/pulls?"*) out="$(jq -r "$q" "$F/prlist2.json")" || exit 1; printf '%s\n' "${out}"; exit 0 ;;
esac
case "$2" in
  # The graphql read, which swarm.sh runs through within, in a process group of its own, fails here as
  # any unstubbed call does (the watch then reads by REST); with slow, it first takes its time.
  graphql) [ ! -f "$F/slow" ] || sleep 5; echo "stub gh: unexpected $*" >&2; exit 1 ;;
  repos/o/svc/pulls/*) echo MERGEABLE ;;
  repos/o/svc/commits/*/check-runs*) echo '1 1' ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
EOF
chmod +x "${ROOT}/bin/gh"

# Epic e has story a, the epic other has b, and c has no epic; all three are built in svc. b's PR comes
# first, so a watch of e that does not skip it says it first. d (a lead story of e), r (of e) and the
# fix-main story's PRs are added to the list later, each for its own check.
p="${ROOT}/proj"
mkdir -p "${p}/.claude/swarm" "${p}/docs/epics" "${p}/docs/stories" "${ROOT}/repos"
echo "repos_dir = ${ROOT}/repos" > "${p}/.claude/swarm/config"
git init -q "${ROOT}/repos/svc" && git -C "${ROOT}/repos/svc" remote add origin https://github.com/o/svc
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/e.md"
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/other.md"
printf -- '---\nstatus: ready\nkind: code\nepic: e\nrepo: svc\n---\n' > "${p}/docs/stories/a.md"
printf -- '---\nstatus: ready\nkind: code\nepic: other\nrepo: svc\n---\n' > "${p}/docs/stories/b.md"
printf -- '---\nstatus: ready\nkind: code\nrepo: svc\n---\n' > "${p}/docs/stories/c.md"
printf -- '---\nstatus: ready\nkind: lead\nepic: e\nrepo: svc\n---\n' > "${p}/docs/stories/d.md"
printf -- '---\nstatus: ready\nkind: code\nepic: e\nrepo: svc\n---\n' > "${p}/docs/stories/r.md"
printf -- '---\nstatus: review\nkind: code\nrepo: svc\n---\n' > "${p}/docs/stories/fix-main-abcdef1.md"
now="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
# prs <branch>... — the open PRs: story/b, story/a and story/c, then one per <branch>, numbered on from 4.
# Each is a draft, as a story PR opens as one until its review passes: if watch leaves a draft out, no
# opened line comes and the checks below go red.
prs() {
  local n=1 br rows=""
  for br in story/b story/a story/c "$@"; do
    rows+="${rows:+, }{\"number\": ${n}, \"draft\": true, \"head\": {\"ref\": \"${br}\", \"sha\": \"head${n}\"}, \"updated_at\": \"${now}\"}" # vacuous-test: ok, one row of the list
    n=$((n + 1))
  done
  echo "[${rows}]" > "${ROOT}/prlist.json"
}
prs
seen="${p}/.swarm/state/watch-seen"; EV="${p}/.swarm/events.tsv"
# ev_rows <command> <key> — each events.tsv line for <command>: its target, its outcome (column 5 up
# to its first " ~~ ") and the field <key> of the k=v words after it, |-separated.
ev_rows() {
  python3 -I -c '
import sys
for l in open(sys.argv[1], encoding="utf-8"):
    r = l.rstrip("\n").split("\t")
    if len(r) == 5 and r[1] == sys.argv[2]:
        outcome, _, tail = r[4].partition(" ~~ ")
        print("|".join([r[2], outcome, dict(w.partition("=")[::2] for w in tail.split()).get(sys.argv[3], "")]))' \
    "${EV}" "$1" "$2" 2>/dev/null || true
}
opened_events() { ev_rows pr-opened url; }
# unsee <n> — drop watch-seen's opened line for PR #<n>, which only a wrong earlier watch wrote, so the
# check after it stands alone.
unsee() { { grep -vx "opened o/svc#$1" "${seen}" || true; } > "${ROOT}/seen"; cp "${ROOT}/seen" "${seen}"; }

# watch_for <watch args...> — what watch printed (stdout and stderr), a |, then how it ended: its exit
# code, "reading" once WATCH_UNTIL, when set, is in calls, "polling" once it has listed the PRs three times (so two whole polls said nothing; WATCH_LISTS
# times when set, for a poll that lists more than one repo), or "timeout"
# when neither comes within WATCH_SECS, swarm.sh's start included. It polls every 0.12 s; calls then holds
# only this run's gh calls. The watch runs as a process group of its own, and watch_for returns only once
# that group is gone (stop_group): a watch still running is stopped with every process it started, and
# one that exited leaves none behind, so no gh call of it writes to calls or the root after. What it
# printed is read before the stop, as a pipe the stop cuts can print an error (head: Broken pipe) after
# it. A gh call of the watch leads a group of its own (merge.sh's within), so stop_named also stops each
# process that names the root. A watch that never led a group of its own, or a group or process that
# outlives the stop, is said after the end, so the check fails.
WATCH_SECS=60
watch_for() {
  local pid i end=timeout out note=""
  : > "${ROOT}/calls"; rm -f "${ROOT}/watch.out"
  (cd "${p}" && in_new_group env -u HERDR_ENV -u SWARM_PROJECT SWARM_SLEEP_SCALE=0.002 PATH="${ROOT}/bin:${PATH}" \
    bash "${SWARM}" watch "$@" > "${ROOT}/watch.out" 2>&1) &
  pid=$!; group_record "${pid}" "${ROOT}/groups" || note=" (no group ${pid})"
  for ((i = 0; i < WATCH_SECS * 5; i++)); do
    if ! kill -0 "${pid}" 2>/dev/null; then { wait "${pid}"; } 2>/dev/null && end=0 || end=$?; break; fi
    if [[ -n "${WATCH_UNTIL:-}" ]] && grep -q "${WATCH_UNTIL}" "${ROOT}/calls"; then end=reading; break; fi
    if [[ $(grep -c 'pulls?state=open' "${ROOT}/calls" || true) -ge "${WATCH_LISTS:-3}" ]]; then end=polling; break; fi
    sleep 0.2
  done
  out="$(no_rest_note < "${ROOT}/watch.out")"
  stop_group "${pid}" "${ROOT}/groups" || note+=" (group ${pid} not stopped)"
  stop_named "${ROOT}" || note+=" (a process of ${ROOT} not stopped)"
  printf '%s|%s' "${out}" "${end}${note}"
}

# svc_lists — the last watch's open-PR list reads of svc and of every other repo, as "3+|0": the watch
# lists every 0.12 s and watch_for checks every 0.2 s for its third list, so a fourth read of svc can land
# first. So svc counts as "3+" from three reads up, and any other repo's read shows as its number.
svc_lists() {
  local n others
  n=$(grep -c 'repos/o/svc/pulls?state=open' "${ROOT}/calls" || true)
  others=$(grep 'pulls?state=open' "${ROOT}/calls" | grep -vc 'repos/o/svc/pulls?state=open' || true)
  if [[ ${n} -ge 3 ]]; then echo "3+|${others}"; else echo "${n}|${others}"; fi
}

# in_new_group may change nothing of a watch but its process group. A launcher that left SIGPIPE ignored,
# as an exec from python3 does, would have a watch's writer into `| head` print "Broken pipe" and end 1,
# where a real watch's ends 141 and prints nothing. So that writer ends the same with it and without.
# shellcheck disable=SC2016 # the inner bash's variable
pipe_end() { "$@" bash -c 'yes | head -1 > /dev/null; echo "${PIPESTATUS[0]}"' 2>&1; }
# A watch stopped while its graphql read runs, a gh call in a group of its own (within): once watch_for
# returns, no process that names the root is left, as one would write into it as the root is removed.
touch "${ROOT}/slow"
check "a watch stopped mid-read leaves no process of the root running" "reading|" \
  "$(WATCH_UNTIL='api graphql' watch_for --epic e | sed 's/^|//')|$(pgrep -f -- "${ROOT}" || true)"
rm -f "${ROOT}/slow"
check "a command started through in_new_group has SIGPIPE as it was: a writer into a closed pipe ends the same" "$(pipe_end exec)" "$(pipe_end in_new_group)"

check "watch --epic says its own story's PR opened, skipping another epic's, and exits 0" "o/svc #2 story/a opened|0" "$(watch_for --epic e)"
check "watch --epic reads nothing of the PR it says opened past the list" "0" "$(grep -cE 'pulls/2|commits/head2' "${ROOT}/calls" || true)"
check "watch --epic records the PR as opened in watch-seen" "opened o/svc#2" "$(grep '^opened ' "${seen}")"
check "watch --epic logs one pr-opened line: the slug, outcome ok, the PR's URL in url=" "a|ok|https://github.com/o/svc/pull/2" "$(opened_events)"
check "the stall rule skips the pr-opened line: wait --stall's age is the wait's, not the line's" "${STALL_WAIT_AGO}" \
  "$(stall_age_after "${ROOT}/stall-opened" "$(tail -1 "${EV}")")"
check "a second watch --epic polls on, saying nothing: not its own PR again, nor another epic's" "|polling" "$(watch_for --epic e)"
check "a second watch --epic logs no second pr-opened line" "a|ok|https://github.com/o/svc/pull/2" "$(opened_events)"
check "watch --backlog says a no-epic story's PR opened, and exits 0" "o/svc #3 story/c opened|0" "$(watch_for --backlog)"
check "a second watch --backlog polls on, not saying it again" "|polling" "$(watch_for --backlog)"

# A lead story's PR is the lead's: its epic's watch never says it opened.
prs story/d
check "watch --epic never says a lead story's PR opened" "|polling" "$(watch_for --epic e)"
# A fix-main story is in every conductor's scope, and the backlog's: no watch says its PR opened.
prs story/d story/fix-main-abcdef1
check "watch --epic never says a fix-main story's PR opened" "|polling" "$(watch_for --epic e)"
# A watch --epic that wrongly said it opened recorded it: drop that line, so this check stands alone.
unsee 5
check "watch --backlog never says a fix-main story's PR opened" "|polling" "$(watch_for --backlog)"
# A PR whose head (head6) a review agent reviewed (its findings file's head: line) or started on (the
# head on record) was reviewed before this watch looked: it is not said opened.
prs story/d story/fix-main-abcdef1 story/r
mkdir -p "${p}/.swarm/reviews"; printf 'head: head6\n## Findings\nNone.\n' > "${p}/.swarm/reviews/r.md"
check "watch --epic does not say a PR opened whose head has a findings file" "|polling" "$(watch_for --epic e)"
rm -f "${p}/.swarm/reviews/r.md"; echo head6 > "${p}/.swarm/reviews/r.head"; unsee 6
check "watch --epic does not say a PR opened whose head a review agent started on" "|polling" "$(watch_for --epic e)"
# A rebuilt story: its old PR's review (head5old, file and head on record, never removed) stays, and its
# new PR, at head6, is said opened.
printf 'head: head5old\n## Findings\nNone.\n' > "${p}/.swarm/reviews/r.md"; echo head5old > "${p}/.swarm/reviews/r.head"; unsee 6
check "watch --epic says a rebuilt story's new PR opened, its old PR's review left in place" "o/svc #6 story/r opened|0" "$(watch_for --epic e)"

# The lead's bare watch leaves the review starts to the conductors: no opened line, none recorded,
# none logged.
rm -f "${seen}"; logged="$(opened_events)"
check "the bare watch polls on, saying no PR opened and recording none" "|polling|0" \
  "$(watch_for)|$(grep -c '^opened ' "${seen}" || true)"
check "the bare watch logs no pr-opened line" "${logged}" "$(opened_events)"

# An events.tsv watch cannot write (a directory in its place): it says the PR opened and exits 0 as before.
mv "${EV}" "${ROOT}/events.keep"; mkdir "${EV}"
check "watch --epic with events.tsv unwritable says the PR opened and exits 0" "o/svc #2 story/a opened|0" "$(watch_for --epic e)"
rmdir "${EV}"; mv "${ROOT}/events.keep" "${EV}"

# An epic with no agent work left: its code story y is done, and only a lead story, x, is left, with no
# PR of the epic open. Its watch says so on its first poll and exits 0, so its conductor reports (two
# conductors sat busy for hours on 2026-11-16 because their watch never returned after the last merge).
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/fin.md"
printf -- '---\nstatus: done\nkind: code\nepic: fin\nrepo: svc\n---\n' > "${p}/docs/stories/y.md"
printf -- '---\nstatus: ready\nkind: lead\nepic: fin\nrepo: svc\n---\n' > "${p}/docs/stories/x.md"
prs
check "watch --epic of an epic with only a lead story left says epic-done and exits 0" \
  "epic-done: fin has no agent work left|0" "$(watch_for --epic fin)"
# One cached list for the poll, then one past the cache before the line: two lists, one poll.
check "watch --epic says epic-done on its first poll, after listing again" "2" "$(grep -c 'pulls?state=open' "${ROOT}/calls" || true)"
# A watch given repos sees only those, so it cannot tell the epic has no PR open elsewhere.
check "watch --epic given a repo never says epic-done" "|polling" "$(watch_for --epic fin svc)"
# A code story of the epic still ready, blocked on an agent's story, or in review with its PR open is
# agent work: the watch polls on. z's PR (#4) is recorded opened, so the watch has nothing to say of it.
for st in ready blocked; do
  printf -- '---\nstatus: %s\nkind: code\nepic: fin\nrepo: svc\ndepends_on: [a]\n---\n' "${st}" > "${p}/docs/stories/z.md"
  check "watch --epic polls on while a code story of the epic is ${st}" "|polling" "$(watch_for --epic fin)"
done
printf -- '---\nstatus: review\nkind: code\nepic: fin\nrepo: svc\n---\n' > "${p}/docs/stories/z.md"
prs story/z; echo "opened o/svc#4" >> "${seen}"
check "watch --epic polls on while a code story of the epic is in review with its PR open" "|polling" "$(watch_for --epic fin)"
# The open PR alone holds it: z left in review with no PR open is the user's, and the epic is done.
prs
check "watch --epic says epic-done once the review story's PR is no longer open" \
  "epic-done: fin has no agent work left|0" "$(watch_for --epic fin)"
# A list that fails cannot tell whether a PR of the epic is open: the watch polls on, saying the failure.
mv "${ROOT}/prlist.json" "${ROOT}/prlist.keep"
got="$(watch_for --epic fin)"
check "watch --epic polls on when the PR list fails" "polling" "${got##*|}"
mv "${ROOT}/prlist.keep" "${ROOT}/prlist.json"
# A story added to the epic after its watch started, in another repo (svc2) whose list shows its PR
# open, holds the watch: the second list takes in the repos the epic's stories name now. z's PR, open
# at the start, holds the first poll; during it (on-list) the lead story w is added in svc2, z's PR
# closes and the epic file goes, as an epic's last story PR deletes it: the repos come from the story
# files alone. Each later poll lists svc, then svc and svc2 past the cache, so 8 lists make three polls.
git init -q "${ROOT}/repos/svc2" && git -C "${ROOT}/repos/svc2" remote add origin https://github.com/o/svc2
echo "[{\"number\": 1, \"head\": {\"ref\": \"story/w\", \"sha\": \"w1\"}, \"updated_at\": \"${now}\"}]" > "${ROOT}/prlist2.json"
printf -- '---\nstatus: ready\nkind: lead\nepic: fin\nrepo: svc2\n---\n' > "${ROOT}/w.pending"
prs; cp "${ROOT}/prlist.json" "${ROOT}/prlist-noz.json"; prs story/z
printf 'cp "%s" "%s"\ncp "%s" "%s"\nmv "%s" "%s"\n' "${ROOT}/prlist-noz.json" "${ROOT}/prlist.json" "${ROOT}/w.pending" \
  "${p}/docs/stories/w.md" "${p}/docs/epics/fin.md" "${ROOT}/fin.keep" > "${ROOT}/on-list"
check "watch --epic polls on while a story added in another repo since its start has a PR open there, its epic file gone" \
  "|polling" "$(WATCH_LISTS=8 watch_for --epic fin)"
check "watch --epic lists the added story's repo, resolving it once" "1+|1" \
  "$([[ $(grep -c 'repos/o/svc2/pulls?' "${ROOT}/calls" || true) -ge 1 ]] && echo 1+)|$(grep -c '^repo view https://github.com/o/svc2' "${ROOT}/calls" || true)"
check "the on-list change ran: the epic file is gone" "gone" "$([[ -f "${p}/docs/epics/fin.md" ]] || echo gone)"
mv "${ROOT}/fin.keep" "${p}/docs/epics/fin.md"
rm -f "${p}/docs/stories/z.md" "${p}/docs/stories/w.md" "${ROOT}/on-list"
# Only an epic's watch says it. The backlog's only code story, c, is done and no PR is open, so an
# epic's rule would find nothing left there, yet the backlog's and the lead's watches poll on.
printf -- '---\nstatus: done\nkind: code\nrepo: svc\n---\n' > "${p}/docs/stories/c.md"
echo '[]' > "${ROOT}/prlist.json"
check "watch --backlog never says epic-done" "|polling" "$(watch_for --backlog)"
check "the bare watch never says epic-done" "|polling" "$(watch_for)"

# A board kept outside any repo (the project here has no .git): epic brd's lead story bl edits only the
# board, so its repo: names the board's folder, which has no clone under repos_dir; its code story bc is
# built in svc. The watch leaves bl's repo out and watches svc, where it once died at once with
# "no repo at" (issue 1692).
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/brd.md"
printf -- '---\nstatus: ready\nkind: lead\nepic: brd\nrepo: proj\n---\n' > "${p}/docs/stories/bl.md"
printf -- '---\nstatus: ready\nkind: code\nepic: brd\nrepo: svc\n---\n' > "${p}/docs/stories/bc.md"
check "watch --epic whose lead story names a repo with no clone polls on, saying nothing, and lists svc" "|polling|3+|0" \
  "$(watch_for --epic brd)|$(svc_lists)"
# With only that lead story left, the epic has no agent work: the repo with no clone does not hold epic-done.
printf -- '---\nstatus: done\nkind: code\nepic: brd\nrepo: svc\n---\n' > "${p}/docs/stories/bc.md"
check "watch --epic with only a lead story left, whose repo has no clone, says epic-done" \
  "epic-done: brd has no agent work left|0" "$(watch_for --epic brd)"
# The epic's stories leave the board while the watch runs (on-list, during its first poll): it says epic-done.
printf -- '---\nstatus: ready\nkind: code\nepic: brd\nrepo: svc\n---\n' > "${p}/docs/stories/bc.md"
printf 'rm -f "%s" "%s"\n' "${p}/docs/stories/bl.md" "${p}/docs/stories/bc.md" > "${ROOT}/on-list"
check "watch --epic says epic-done once the epic's stories leave the board" \
  "epic-done: brd has no agent work left|0" "$(watch_for --epic brd)"
check "the stories-leave change ran: both story files are gone" "gone" \
  "$([[ -f "${p}/docs/stories/bl.md" || -f "${p}/docs/stories/bc.md" ]] || echo gone)"
rm -f "${ROOT}/on-list"
# A code story whose repo has no clone: the watch warns, naming it, and watches the rest.
printf -- '---\nstatus: ready\nkind: code\nepic: brd\nrepo: svc\n---\n' > "${p}/docs/stories/bc.md"
printf -- '---\nstatus: ready\nkind: code\nepic: brd\nrepo: nosvc\n---\n' > "${p}/docs/stories/bn.md"
check "watch --epic warns of a code story's repo with no clone, naming it, and watches svc" \
  "warning: watch: nosvc has no clone at ${ROOT}/repos/nosvc (story bn names it), so watch leaves it out|polling|3+|0" \
  "$(watch_for --epic brd)|$(svc_lists)"
rm -f "${p}/docs/stories/bc.md" "${p}/docs/stories/bn.md" "${p}/docs/epics/brd.md"

# The bridge arms the Go runs for rules other epics own (_ladder-step, _review-on-head), and _story-env,
# which the binary answers (cmd/swarm/story_env.go): each exits as its function or entry returns and prints
# what it prints, and none is logged. They run in a project of
# their own, q, outside herdr: story s1's build started on sonnet.
q="${ROOT}/arms"
mkdir -p "${q}/.claude/swarm" "${q}/docs/stories" "${q}/.swarm/reviews"
printf '2026-10-01\tcode-sonnet\ts1\tclaude\tsonnet\thigh\tsess-1\n' > "${q}/.swarm/agents.tsv"
printf '2026-10-01T00:00:00Z\tstory\ts1\t-\tok\n' > "${q}/.swarm/events.tsv"
# arm <args...> — swarm.sh <args> in q: what it printed (stdout and stderr), a |, then its exit code.
arm() {
  local out rc=0
  out="$(cd "${q}" && env -u HERDR_ENV -u SWARM_PROJECT ARMS_VAR=set PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" 2>&1)" || rc=$?
  printf '%s|%s' "${out}" "${rc}"
}
: > "${q}/.claude/swarm/config"
check "_ladder-step with the ladder off: nothing due, no output, exit 1" "|1" "$(arm _ladder-step s1 stalled)"
echo "escalate_ladder = sonnet,opus" > "${q}/.claude/swarm/config"
# Due, it runs _step-up, which refuses outside herdr: its refusal and exit are the arm's.
check "_ladder-step with a step-up due runs _step-up and exits as it does" \
  "swarm: not running inside a herdr pane (HERDR_ENV != 1)|1" "$(arm _ladder-step s1 stalled)"
# Another step-up holds the lock (a live pid, this test's): STEP_UP_BUSY, 5.
mkdir -p "${q}/.swarm/locks/step-up-s1"; echo "$$" > "${q}/.swarm/locks/step-up-s1/pid"
check "_ladder-step with the story's lock held exits STEP_UP_BUSY" "|5" "$(arm _ladder-step s1 stalled)"
rm -rf "${q}/.swarm/locks/step-up-s1"
printf -- '---\nstatus: ready\nkind: code\nenv: [ARMS_VAR]\n---\n' > "${q}/docs/stories/e1.md"
printf -- '---\nstatus: ready\nkind: code\n---\n' > "${q}/docs/stories/e2.md"
printf -- '---\nstatus: ready\nkind: code\nenv: [ARMS_UNSET]\n---\n' > "${q}/docs/stories/e3.md"
check "_story-env prints a story's env: names and exits 0" "ARMS_VAR|0" "$(arm _story-env "${q}/docs/stories/e1.md")"
check "_story-env of a story with no env: prints nothing and exits 0" "|0" "$(arm _story-env "${q}/docs/stories/e2.md")"
got="$(arm _story-env "${q}/docs/stories/e3.md")"
check "_story-env refuses a name not set here, saying why, and exits 1" "${q}/docs/stories/e3.md: env: ARMS_UNSET is not set here|1" \
  "${got%%, so its builder*}|${got##*|}"
printf 'head: h1\n## Findings\nNone.\n' > "${q}/.swarm/reviews/r1.md"
check "_review-on-head of a reviewed head exits 0" "|0" "$(arm _review-on-head r1 h1)"
check "_review-on-head of an unreviewed head exits 1" "|1" "$(arm _review-on-head r1 h2)"
check "no bridge arm logs a line" "1" "$(wc -l < "${q}/.swarm/events.tsv" | tr -d ' ')"

if [[ ${fails} -gt 0 ]]; then echo "${fails} check(s) failed"; exit 1; fi
echo "all passed"
