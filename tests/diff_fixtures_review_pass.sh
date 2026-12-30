# shellcheck shell=bash
# diff_fixtures_review_pass.sh — tests/speed_run.sh's fixtures for review_pass and review_on_head
# (bin/lib/build.sh), which the binary's _review-pass and _review-on-head entries now give
# (cmd/swarm/review_pass.go, internal/review's Pass and OnHead). The public fixtures are the parity
# proof: `swarm.sh _review-on-head s <head>` on a project whose story s has a findings file, a .head
# file, events.tsv's base lines and review-s's pane in each case's shape, and one `swarm.sh _review-pass`
# that follows a base merge. The body fixtures review_pass_body and review_pass_follow_body are for
# tests/nopy_test.sh and the speed job: each runs both entries straight, as the tree's binary with the
# frame they read, and exits 1, saying which on stderr, unless each answered as bash did; a tree with no
# marker for them runs nothing.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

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
  if tree_runs "${TREE}" _review-pass; then
    FX_CMD=(bash -c "${RP_BODY}" _ "$(ll_bin)" "${ROOT}/proj" "${RP_SHA}")
  else
    FX_CMD=(true)
  fi
}

# A pass on the head, which reads no base head.
fx_review_pass_body() { rp_project; rp_pass "${RP_SHA}"; rp_body; }
