# shellcheck shell=bash
# diff_fixtures_base_reads.sh — tests/speed_run.sh's fixtures for merge's base reads of events.tsv
# (bin/lib/merge.sh's base_merged_from, base_resolved and base_accepted_from), which the binary's
# _base-merged-from, _base-resolved and _base-accepted-from now give (cmd/swarm/base_reads.go).
# The public-command fixtures are the parity proof: `swarm.sh dropped-lines` on PR 7, whose one merge
# events.tsv records as a base merge (skipped) or also as merge's own base-resolved one (scanned), on
# tests/diff_fixtures_dropped.sh's project; and `swarm.sh next` on story s, whose findings pass a head
# that events.tsv names as the one PR 7's head was base-merged or base-accepted from, so no queued: line,
# on a project of its own. Each comes with a tail on the rows, with two matching
# lines and with no events.tsv. The body fixture base_reads_body is for tests/nopy_test.sh: it runs the
# three entries straight, as the tree's binary with the frame they read, and drops their output, so the
# trees compare the same; a tree with no marker for them runs nothing.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and H1

# BR_H0: the head story s's findings pass, which PR 7's head ${H1} was made from. BR_TAIL: a key=value tail.
BR_H0=0000000000000000000000000000000000000000
BR_TAIL=" ~~ version=0.48.1"

# <events file> <command> <target> <outcome> — one events.tsv line.



# --- base_reads_body: the three entries, run straight.

# BR_BODY: the body's command, as bash -c's program. Its words: <binary> <project> <events file>. It runs
# each entry over the events file with the frame it reads, and exits 1, saying which on stderr, unless
# each gave what the file records, then prints nothing.
# shellcheck disable=SC2016 # the program's own $1 to $3 and names
BR_BODY='bin="$1" p="$2" ev="$3"
run() { env -i PATH="${PATH}" SWARMDEV_PROJECT="${p}" SWARMDEV_EVENTS_LOG="${ev}" "${bin}" "$@"; }
mf="$(run _base-merged-from s 1111111)" || exit 1
af="$(run _base-accepted-from s 2222222)" || exit 1
rc=0; run _base-resolved 3333333 || rc=$?
[[ "${mf}" == aaaaaaa && "${af}" == bbbbbbb && ${rc} -eq 0 ]] || { echo "base reads: ${mf}, ${af}, ${rc}" >&2; exit 1; }'
