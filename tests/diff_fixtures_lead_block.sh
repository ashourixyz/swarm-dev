# shellcheck shell=bash
# diff_fixtures_lead_block.sh — tests/speed_run.sh's fixtures for the lead's blocks a close writes
# (internal/leadblock's Escalate, Impossible and Held, which the binary's close runs in process; each body
# fixture runs one alone by its entry name) and for a close the ladder steps up in place. A base and a head
# that port them must print the same lines, exit the same way, write the same files (events.tsv, the
# story's state file, its .swarm/escalated/<slug> block) and make the same herdr and gh calls. Each runs in
# cl_project's project (tests/diff_fixtures_close.sh), its builders opened by cl_agent;
# tests/diff_fixtures_close.sh covers the paused hold.
# The body fixtures run one arm alone: through the tree's binary on a tree with that arm's marker under
# bin/ported/, and through the tree's swarm.sh on a tree without it, so bash's arm and the Go entry that
# replaces it are compared. speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# LBK_PRS: the PR list each body fixture hands its arm, one closed PR on story/<slug>.
LBK_PRS="[{\"number\":1,\"state\":\"CLOSED\",\"url\":\"${CL_URL}/1\"}]"

# lbk_builder <slug> <pane> <tab> <role> [line...] — story <slug> on the board (ready, epic e, and each
# [line]), its builder open in <pane> of herdr tab <tab>, idle, with its agents.tsv line under <role>.
lbk_builder() {
  local slug="$1" pane="$2" tab="$3" role="$4"; shift 4
  bw_item "${P}/docs/stories" "${slug}" "status: ready" "epic: e" "$@"
  cl_agent "${slug}" "${pane}" "${tab}" "${slug}" idle "${role}"
}

# lbk_reset <slug> — an ok reset line for <slug>, so reset_at finds the story's one reset used.
lbk_reset() { bw_event reset "$1" "ok (re-scoped)"; }

# lbk_closes <args>... — the command: `swarm.sh close <args>` for each argument in turn, its words split
# at spaces, each followed by its exit line.
# shellcheck disable=SC2016 # the inner bash expands its own variables
lbk_closes() {
  FX_CMD=(bash -c 's="$1"; shift; for a in "$@"; do rc=0; bash "$s" close ${a} || rc=$?; echo "close ${a}: exit=${rc}"; done' _
    "${TREE}/bin/swarm.sh" "$@")
}

# A counted close of escalate builds, none with a PR: each story kind: lead with escalated_from: code,
# its block and its escalated line. ea has no reset, so its block offers a reset or a drop; eb was reset
# once, so its block offers only the drop.
fx_lead_block_escalated() {
  cl_project
  lbk_builder ea w:1 w:t1 escalate "kind: code"; lbk_builder eb w:2 w:t2 escalate "kind: code"; lbk_reset eb
  lbk_closes "ea met" "eb met"
  FX_CALLS+=("gh pr list" "herdr tab close w:t1" "herdr tab close w:t2")
}

# close <slug> impossible three ways: il's builder is open, so its PRs are listed; in has no builder
# open, so they are not, and --drop clears its build anyway with the block's none line; ir's are listed
# and it was reset once, so its block offers only the drop.
fx_lead_block_impossible() {
  cl_project
  lbk_builder il w:1 w:t1 code "kind: code"; lbk_builder ir w:2 w:t2 code "kind: code"; lbk_reset ir
  bw_item "${P}/docs/stories" in "status: ready" "kind: code" "epic: e"
  lbk_closes "il impossible" "in impossible --drop" "ir impossible"
  FX_CALLS+=("gh pr list" "herdr tab close w:t1" "herdr tab close w:t2")
}

# close <slug> cleared-on-error: the story held for the lead, held_for: cleared-on-error, its held line.
fx_lead_block_cleared() {
  cl_project; lbk_builder cl w:1 w:t1 code "kind: code"; lbk_closes "cl cleared-on-error"
  FX_CALLS+=("gh pr list" "herdr tab close w:t1")
}
