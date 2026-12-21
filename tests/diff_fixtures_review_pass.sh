# shellcheck shell=bash
# diff_fixtures_review_pass.sh — tests/diff_run.sh's fixtures for review_pass and review_on_head
# (bin/lib/build.sh), which the binary's _review-pass and _review-on-head entries now give
# (cmd/swarm/review_pass.go, internal/review's Pass and OnHead). The public fixtures are the parity
# proof: `swarm.sh _review-on-head s <head>` on a project whose story s has a findings file, a .head
# file, events.tsv's base lines and review-s's pane in each case's shape, and one `swarm.sh _review-pass`
# that follows a base merge. The body fixtures review_pass_body and review_pass_follow_body are for
# tests/nopy_test.sh and the speed job: each runs both entries straight, as the tree's binary with the
# frame they read, and exits 1, saying which on stderr, unless each answered as bash did; a tree with no
# marker for them runs nothing.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RP_SHA: story s's PR head. RP_FROM: the head a pass names, which a base line records RP_SHA as made
# from. RP_OTHER: a head with no review. RP_TAIL: a key=value tail.
RP_SHA=1111111111111111111111111111111111111111
RP_FROM=2222222222222222222222222222222222222222
RP_OTHER=3333333333333333333333333333333333333333
RP_TAIL=" ~~ version=0.48.5"

# RP_OPEN and RP_SHUT: what the herdr stub prints for herdr agent list, review-s in this project's
# pane w:1, and no agent.
RP_OPEN='{"result":{"agents":[{"name":"review-s","pane_id":"w:1","agent_status":"idle"}]}}'
RP_SHUT='{"result":{"agents":[]}}'

# rp_project — diff_empty_project with story s's reviews folder, tab t's record of review-s in w:1, and
# the command `swarm.sh _review-on-head s RP_SHA`. A fixture then writes its files.
rp_project() {
  diff_empty_project
  RP_DIR="${ROOT}/proj/.swarm"
  mkdir -p "${RP_DIR}/reviews" "${RP_DIR}/state"
  echo "w:1 review-s" > "${RP_DIR}/state/t"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _review-on-head s "${RP_SHA}")
}
# rp_pass <head> — s's findings file, a pass on <head>.
rp_pass() { printf 'head: %s\n\n## Findings\n\nnone\n' "$1" > "${RP_DIR}/reviews/s.md"; }
# rp_ev <command> <outcome> — one events.tsv line for story s.
rp_ev() { printf '2026-12-01T00:00:00Z\t%s\ts\tw:me\t%s\n' "$1" "$2" >> "${RP_DIR}/events.tsv"; }
# rp_chain — RP_SHA made from h1, h1 from h2, and so on to h11: eleven base merges.
rp_chain() {
  local i
  rp_ev merge "base-merged ${RP_SHA} from h1"
  for i in 1 2 3 4 5 6 7 8 9 10; do rp_ev merge "base-merged h${i} from h$((i + 1))"; done
}
# rp_herdr <list> — a review agent started on RP_SHA (s.head), and the herdr stub printing <list>.
rp_herdr() {
  echo "${RP_SHA}" > "${RP_DIR}/reviews/s.head"
  printf '%s\n' '#!/bin/sh' "printf '%s\\n' '$1'" > "${ROOT}/herdr"
  chmod +x "${ROOT}/herdr"
  FX_HERDR="${ROOT}/herdr"
}

# A pass on the head: exit 0.
fx_review_pass_pass() { rp_project; rp_pass "${RP_SHA}"; }
# A stopped: file names the head and has no ## Findings: exit 1.
fx_review_pass_stopped() { rp_project; printf 'head: %s\n\nstopped: the builder went away\n' "${RP_SHA}" > "${RP_DIR}/reviews/s.md"; }
# A file that says the head moved: exit 1.
fx_review_pass_moved() {
  rp_project; printf 'head: %s\n\n## Findings\n\nhead moved: %s to %s\n' "${RP_SHA}" "${RP_SHA}" "${RP_FROM}" > "${RP_DIR}/reviews/s.md"
}
# The head is a base merge from a passed head: exit 0.
fx_review_pass_merged() { rp_project; rp_pass "${RP_FROM}"; rp_ev merge "base-merged ${RP_SHA} from ${RP_FROM}"; }
# review --head took the head in place of a passed one: exit 0.
fx_review_pass_accepted() { rp_project; rp_pass "${RP_FROM}"; rp_ev base-accepted "${RP_SHA} from ${RP_FROM}"; }
# A pass ten heads back carries: exit 0.
fx_review_pass_links() { rp_project; rp_chain; rp_pass h10; }
# A pass eleven heads back, past BASE_MERGED_LINKS, does not: exit 1.
fx_review_pass_past_links() { rp_project; rp_chain; rp_pass h11; }
# The head recorded as made from itself: exit 1.
fx_review_pass_self() { rp_project; rp_pass "${RP_FROM}"; rp_ev merge "base-merged ${RP_SHA} from ${RP_SHA}"; }
# A key=value tail on the base merge line: exit 0.
fx_review_pass_tail() { rp_project; rp_pass "${RP_FROM}"; rp_ev merge "base-merged ${RP_SHA} from ${RP_FROM}${RP_TAIL}"; }
# Two base merge lines for the head: the last, from a head with no review, wins: exit 1.
fx_review_pass_two_lines() {
  rp_project; rp_pass "${RP_FROM}"; rp_ev merge "base-merged ${RP_SHA} from ${RP_FROM}"; rp_ev merge "base-merged ${RP_SHA} from ${RP_OTHER}"
}
# A from-head that is not alphanumeric is dropped: exit 1.
fx_review_pass_not_alnum() { rp_project; rp_pass "${RP_FROM}"; rp_ev merge "base-merged ${RP_SHA} from ${RP_FROM};x"; }
# A review agent started on the head is open: exit 0, after one read of herdr's list.
fx_review_pass_head_open() { rp_project; rp_herdr "${RP_OPEN}"; FX_CALLS=("herdr agent list"); }
# The review agent started on the head is gone: exit 1, after one read of herdr's list.
fx_review_pass_head_shut() { rp_project; rp_herdr "${RP_SHUT}"; FX_CALLS=("herdr agent list"); }
# A file naming the head that is no pass, with its review agent open: exit 1, and herdr's list unread.
fx_review_pass_file_open() {
  rp_project; rp_herdr "${RP_OPEN}"
  printf 'head: %s\n\nstopped: the builder went away\n' "${RP_SHA}" > "${RP_DIR}/reviews/s.md"
}
# swarm.sh _review-pass follows a base merge to a passed head: exit 0.
fx_review_pass_entry_merged() {
  fx_review_pass_merged
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _review-pass s "${RP_SHA}")
}

# --- the body fixtures: both entries, run straight.

# RP_BODY: the bodies' command, as bash -c's program. Its words: <binary> <project> <head>. It runs
# _review-pass and _review-on-head on story s's <head> with the frame they read, and exits 1, saying
# which on stderr, unless each exits 0, then prints nothing.
# shellcheck disable=SC2016 # the program's own $1 to $3 and names
RP_BODY='bin="$1" p="$2" h="$3"
run() { env -i PATH="${PATH}" SWARMDEV_PROJECT="${p}" SWARMDEV_EVENTS_LOG="${p}/.swarm/events.tsv" SWARMDEV_AGENT_NAME_MAX=32 "${bin}" "$@"; }
pass=0; run _review-pass s "${h}" || pass=$?
on=0; run _review-on-head s "${h}" || on=$?
[[ ${pass} -eq 0 && ${on} -eq 0 ]] || { echo "review pass body: _review-pass ${pass}, _review-on-head ${on}" >&2; exit 1; }'

# rp_body — the body's command on RP_SHA, for a tree with the entries' markers, else true.
rp_body() {
  FX_CWD="${ROOT}/proj"
  if [[ -f "${TREE}/bin/ported/_review-pass" ]]; then
    FX_CMD=(bash -c "${RP_BODY}" _ "$(ll_bin)" "${ROOT}/proj" "${RP_SHA}")
  else
    FX_CMD=(true)
  fi
}

# A pass on the head, which reads no base head.
fx_review_pass_body() { rp_project; rp_pass "${RP_SHA}"; rp_body; }
# The head is a base merge from a passed head, read from events.tsv.
fx_review_pass_follow_body() { rp_project; rp_pass "${RP_FROM}"; rp_ev merge "base-merged ${RP_SHA} from ${RP_FROM}${RP_TAIL}"; rp_body; }
