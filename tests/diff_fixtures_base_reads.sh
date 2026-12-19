# shellcheck shell=bash
# diff_fixtures_base_reads.sh — tests/diff_run.sh's fixtures for merge's base reads of events.tsv
# (bin/lib/merge.sh's base_merged_from, base_resolved and base_accepted_from), which the binary's
# _base-merged-from, _base-resolved and _base-accepted-from now give (cmd/swarm/base_reads.go).
# The public-command fixtures are the parity proof: `swarm.sh dropped-lines` on PR 7, whose one merge
# events.tsv records as a base merge (skipped) or also as merge's own base-resolved one (scanned), on
# tests/diff_fixtures_dropped.sh's project; and `swarm.sh next` on story s, whose findings pass a head
# that events.tsv names as the one PR 7's head was base-merged or base-accepted from, so no queued: line,
# on tests/diff_fixtures_next_report.sh's project. Each comes with a tail on the rows, with two matching
# lines and with no events.tsv. The body fixture base_reads_body is for tests/nopy_test.sh: it runs the
# three entries straight, as the tree's binary with the frame they read, and drops their output, so the
# trees compare the same; a tree with no marker for them runs nothing.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and H1

# BR_H0: the head story s's findings pass, which PR 7's head ${H1} was made from. BR_TAIL: a key=value tail.
BR_H0=0000000000000000000000000000000000000000
BR_TAIL=" ~~ version=0.48.1"

# br_row <events file> <command> <target> <outcome> — one events.tsv line.
br_row() { printf '2026-12-01T00:00:00Z\t%s\t%s\tw:me\t%s\n' "$2" "$3" "$4" >> "$1"; }

# --- dropped-lines: o/r PR 7's one merge, OWN, deletes the story file and drops main's `fix: true`.

# br_dropped — dropped_project's PR (DROPPED_LATE, so a scan prints the line), with no events.tsv, and the command
# `swarm.sh dropped-lines o/r 7 OWN main`. A fixture then adds its lines (br_ev).
br_dropped() {
  DROPPED_LATE=1 dropped_project
  BR_EVENTS="${ROOT}/proj/.swarm/events.tsv"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" dropped-lines o/r 7 "${OWN}" main)
}
# br_ev <command> <target> <outcome> — one more line in the fixture's events.tsv (BR_EVENTS).
br_ev() { br_row "${BR_EVENTS}" "$@"; }

# OWN is GitHub's merge of the base into s's PR: skipped, no merge left to scan.
fx_base_reads_dropped_merged() { br_dropped; br_ev merge s "base-merged ${OWN} from ${BR_H0}"; }
# The same with a tail on the row.
fx_base_reads_dropped_merged_tail() { br_dropped; br_ev merge s "base-merged ${OWN} from ${BR_H0}${BR_TAIL}"; }
# OWN is also merge's own base-resolved merge, logged under another story (base_resolved reads any): scanned.
fx_base_reads_dropped_resolved() {
  br_dropped; br_ev merge t "base-resolved ${OWN}"; br_ev merge s "base-merged ${OWN} from ${BR_H0}"
}
# The same with a tail on both rows.
fx_base_reads_dropped_resolved_tail() {
  br_dropped; br_ev merge t "base-resolved ${OWN}${BR_TAIL}"; br_ev merge s "base-merged ${OWN} from ${BR_H0}${BR_TAIL}"
}
# Two base-resolved lines for OWN: scanned once.
fx_base_reads_dropped_resolved_twice() {
  br_dropped; br_ev merge s "base-resolved ${OWN}"; br_ev merge s "base-merged ${OWN} from ${BR_H0}"
  br_ev merge s "base-resolved ${OWN}"
}
# No events.tsv: OWN is no base merge, so it is scanned.
fx_base_reads_dropped_none() { br_dropped; }

# --- next: story s's PR 7 is open, mergeable and green 45 minutes on ${H1}; its findings pass ${BR_H0}.

# br_next — nr_project's board, with s's findings a pass on BR_H0 and no events.tsv. A fixture then adds
# its lines (br_ev). With no line carrying the pass to ${H1}, next prints PR 7's queued: line, which reads
# its checks (br_queued).
br_next() {
  nr_project
  BR_EVENTS="${P}/.swarm/events.tsv"
  : > "${FX}/checks-age"
  printf '[{"number":7,"url":"%s","headRefOid":"%s","headRefName":"story/s","mergeable":"MERGEABLE"}]\n' "${URL}" "${H1}" > "${FX}/prlist"
  : > "${P}/.swarm/poll-cache"
  mkdir -p "${P}/.swarm/reviews"
  printf 'head: %s\n\n## Findings\n\nnone\n' "${BR_H0}" > "${P}/.swarm/reviews/s.md"
}
# br_queued — the calls next makes for PR 7's queued: line: its check runs, then herdr's agent list.
br_queued() { diff_ci_gate_calls "${H1}"; FX_CALLS+=("herdr agent list"); }

# ${H1} is the base merged into s's PR from ${BR_H0}: the pass carries, no queued: line.
fx_base_reads_next_merged() { br_next; br_ev merge s "base-merged ${H1} from ${BR_H0}"; }
# The same with a tail on the row.
fx_base_reads_next_merged_tail() { br_next; br_ev merge s "base-merged ${H1} from ${BR_H0}${BR_TAIL}"; }
# review --head took ${H1} in place of ${BR_H0}: the pass carries, no queued: line.
fx_base_reads_next_accepted() { br_next; br_ev base-accepted s "${H1} from ${BR_H0}"; }
# The same with a tail on the row.
fx_base_reads_next_accepted_tail() { br_next; br_ev base-accepted s "${H1} from ${BR_H0}${BR_TAIL}"; }
# Two base-merged lines for ${H1}: the newer, from ${H2}, which has no review, wins, so PR 7 is queued.
fx_base_reads_next_merged_twice() {
  br_next; br_ev merge s "base-merged ${H1} from ${BR_H0}"; br_ev merge s "base-merged ${H1} from ${H2}"; br_queued
}
# No events.tsv: nothing carries the pass, so PR 7 is queued.
fx_base_reads_next_none() { br_next; br_queued; }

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

# The three entries over an events.tsv with a line for each. A tree with no marker for them runs nothing.
fx_base_reads_body() {
  local ev="${ROOT}/proj/.swarm/events.tsv"
  mkdir -p "${ROOT}/proj/.swarm"
  br_row "${ev}" merge s "base-merged 1111111 from aaaaaaa"
  br_row "${ev}" base-accepted s "2222222 from bbbbbbb${BR_TAIL}"
  br_row "${ev}" merge s "base-resolved 3333333"
  FX_CWD="${ROOT}/proj"
  if [[ -f "${TREE}/bin/ported/_base-merged-from" ]]; then
    FX_CMD=(bash -c "${BR_BODY}" _ "$(ll_bin)" "${ROOT}/proj" "${ev}")
  else
    FX_CMD=(true)
  fi
}
