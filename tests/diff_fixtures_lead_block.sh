# shellcheck shell=bash
# diff_fixtures_lead_block.sh — tests/diff_run.sh's fixtures for the lead's blocks a close writes
# (escalate_story and impossible_story, which the binary's close runs as the `_escalate-story` and
# `_impossible-story` arms, and the hold it runs in process, internal/leadblock's Held, the `_held-story`
# entry) and for a close the ladder steps up in place. A base and a head that port them must print the
# same lines, exit the same way, write the same files (events.tsv, the story's state file, its
# .swarm/escalated/<slug> block) and make the same herdr and gh calls. Each runs in cl_project's project
# (tests/diff_fixtures_close.sh), its builders opened by cl_agent; tests/diff_fixtures_close.sh's
# fx_close_paused covers the paused hold.
# The body fixtures run one arm alone: through the tree's binary on a tree with that arm's marker under
# bin/ported/, and through the tree's swarm.sh on a tree without it, so bash's arm and the Go entry that
# replaces it are compared. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a
# glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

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

# fx_lead_block_escalated's first close, of a story with no kind: line: escalated_from: is NO_KIND_LINE,
# and its block says a reset takes the kind: line out again.
fx_lead_block_no_kind() {
  cl_project; lbk_builder nk w:1 w:t1 escalate; lbk_closes "nk met"
  FX_CALLS+=("gh pr list" "herdr tab close w:t1")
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

# A bare close of an idle builder on opus with no PR, escalate_ladder sonnet,opus,fable on: its
# idle-no-pr incident, then the ladder steps the build up to fable in place of the close (the escalate
# line, the rung's start), so no attempt is counted and no close line is logged.
fx_close_stepped_up() {
  cl_project
  echo "escalate_ladder = sonnet,opus,fable" > "${P}/.claude/swarm/config"
  lbk_builder su w:1 w:t1 code "kind: code"
  git -C "${P}" worktree add -q -b story/su "${ROOT}/proj-wt/su" origin/main 2>/dev/null
  # herdr's tab close also ends each agent on a pane of that tab, so the rung's start finds su gone.
  { printf '#!/bin/sh\nH=%q\nS=%q\n' "${H}" "${FX_HERDR}"
    cat <<'STUB'
if [ "$1 $2" = "tab close" ]; then
  awk -v t="$3" 'NR == FNR { if ($2 == t) p[$1] = 1; next } !($2 in p)' "$H/panes" "$H/agents" > "$H/agents.tmp"
  mv "$H/agents.tmp" "$H/agents"
fi
exec "$S" "$@"
STUB
  } > "${ROOT}/herdr-tabs"
  chmod +x "${ROOT}/herdr-tabs"
  FX_HERDR="${ROOT}/herdr-tabs"
  lbk_closes su
  FX_CALLS+=("gh pr list" "herdr agent start su")
}

# lbk_body <arm> <args>... — a body fixture's command, after its scene: on a tree with the arm's marker
# (bin/ported/<arm>), the tree's binary run straight as `<arm> <args>`, with the frame that tree's
# swarm.sh hands it (lbk_frame) and swarm.sh's gh shim first on its PATH; on a tree without the marker,
# `swarm.sh <arm> <args>`, bash's arm. The marker's path is a word of the first command, so a stage or tag
# run against a tree that lacks the marker skips the fixture (diff_run.sh's missing-command skip), as that
# tree may predate the bash arm too.
lbk_body() {
  local arm="$1" bin="" line
  FX_CALLS=()
  if [[ ! -f "${TREE}/bin/ported/${arm}" ]]; then
    FX_CMD=(bash "${TREE}/bin/swarm.sh" "$@")
    return 0
  fi
  bin="$(moved_bin)"
  lbk_frame "${ROOT}/arm-frame.env" "$@"
  while IFS= read -r line; do FX_ENV+=("${line}"); done < "${ROOT}/arm-frame.env"
  rm -f "${ROOT}/arm-frame.env"
  # shellcheck disable=SC2016 # the inner bash expands its own arguments
  FX_CMD=(bash -c '[ -e "$1" ] || exit 0; PATH="$2/bin/gh-shim:${PATH}"; shift 2
(exec -a swarm.sh "$@")' _ "${TREE}/bin/ported/${arm}" "${TREE}" "${bin}" "$@")
}

# lbk_frame <file> <arm> <args>... — oc_frame (tests/diff_fixtures_outcomes_cmd.sh) for an arm that takes
# arguments: `swarm.sh <arm> <args>` run from the project with a wrapper as its binary, which saves the
# SWARMDEV_ and SWARM_GH_ settings swarm.sh hands it to <file>, the die and fields files emptied.
lbk_frame() {
  local file="$1" wrap="${ROOT}/lbk-frame"; shift
  # shellcheck disable=SC2016 # the wrapper's own shell expands its variables
  printf '%s\n' '#!/bin/sh' '[ "$1" = "${LBK_CMD}" ] || exec "${LBK_REAL}" "$@"' 'env > "${LBK_OUT}"' > "${wrap}"
  chmod +x "${wrap}"
  (cd "${P}" && dataset_build_env SWARMDEV_BIN="${wrap}" LBK_REAL="$(moved_bin)" LBK_OUT="${ROOT}/lbk-env" LBK_CMD="$1" \
    bash "${TREE}/bin/swarm.sh" "$@") > /dev/null 2>&1 || true
  rm -f "${wrap}"
  { grep -E '^(SWARMDEV_|SWARM_GH_)' "${ROOT}/lbk-env" | grep -vE '^SWARMDEV_(BIN|DIE_FILE|FIELDS_FILE)='
    printf '%s\n' SWARMDEV_DIE_FILE= SWARMDEV_FIELDS_FILE=; } > "${file}"
  rm -f "${ROOT}/lbk-env"
}

# escalate_story eb 1, alone: eb's newest agents.tsv line is an escalate build, so the story is the
# lead's, with its block and escalated line.
fx_escalate_story_body() {
  cl_project; lbk_builder eb w:1 w:t1 escalate "kind: code"; lbk_body _escalate-story eb 1 "${LBK_PRS}"
  FX_EXPECT="escalated: eb is kind: lead now, for the lead to reset or drop"
}

# impossible_story ib, its PRs listed, alone: ib is the lead's, with its block.
fx_impossible_story_body() {
  cl_project; lbk_builder ib w:1 w:t1 code "kind: code"; lbk_body _impossible-story ib 1 "${LBK_PRS}"
  FX_EXPECT="impossible: ib is kind: lead now, for the lead to re-scope or drop"
}

# held_story hb paused, alone: hb is the lead's, held_for: paused, with its block and held line.
fx_held_story_body() {
  cl_project; lbk_builder hb w:1 w:t1 code "kind: code"; lbk_body _held-story hb paused "${LBK_PRS}"
  FX_EXPECT="held: hb is kind: lead now (paused), for the lead to lift the hold with reset, or drop"
}
