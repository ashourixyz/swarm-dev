# shellcheck shell=bash
# diff_fixtures_flow_reviewers.sh — tests/diff_run.sh's fixtures for flow's reviewers section:
# fx_flow_reviewers runs it through swarm.sh flow, fx_flow_reviewers_body runs it alone through
# flow_body with --epic, over the same inputs, and fx_flow_reviewers_fails runs it through flow's
# section runner over a row the section cannot read. diff_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# An Arabic-Indic three as UTF-8 bytes, since bash 3.2's $'...' reads no \u: str.isdigit takes it and
# int() reads it as 3, so a finding logged in that round counts in round 3.
FLOW_REVIEWERS_THREE=$'\xd9\xa3'

# flow_reviewers_scene — flow_rows_scene's project, with what reviewers reads added to it, and
# TZ=America/New_York, so a merge's local day is not its UTC day.
# findings.tsv gains rows of several reviewers and kinds: a 7-field row (a reason, no round), rows
# logged in rounds 1, 2, 3 (as an Arabic-Indic digit), 0 and none, each decline reason, a decline whose
# reason is the word fixed, a kind named all, a row with no reviewer (unknown) and one whose reviewer
# is not in the list. The split critic's rows name six splits: #20 has an e1 split-pr record and an
# escaped split-gap from before the window; #23, the parent p0's, has a record and no row; #25 has
# an e2 record; #26's record is before the window; #21, #22 and #24 have none, so gh names their epic
# with --epic: board/scope-e1, a branch that is no split's, and a failure.
# The board has e1's epic file, whose parent is p0. events.tsv gains codex-review runs: alpha's every
# run skipped, beta's one fallback, omega's reviewed, and psi's from before codex=, known by the reap
# line before it on its pane.
flow_reviewers_scene() {
  local P="${ROOT}/proj" t=$'\t' v='version=0.30.0'
  mkdir -p "${ROOT}/bin"
  # shellcheck disable=SC2016 # the stub's own shell expands $1 to $3
  printf '%s\n' '#!/bin/sh' 'case "$1 $2 $3" in' \
    "  'pr view 21') echo board/scope-e1; exit 0 ;;" \
    "  'pr view 22') echo story/not-a-split; exit 0 ;;" \
    'esac' "echo 'error connecting to api.github.com' >&2" 'exit 1' > "${ROOT}/bin/gh-splits"
  chmod +x "${ROOT}/bin/gh-splits"
  flow_rows_scene "${ROOT}/bin/gh-splits"
  mkdir -p "${P}/.swarm/e1" "${P}/.swarm/p0" "${P}/.swarm/e2" "${P}/.swarm/e3" "${P}/docs/epics"
  echo "2026-11-03 ${OUTCOMES_PR}/20" > "${P}/.swarm/e1/split-pr"
  echo "2026-11-02 ${OUTCOMES_PR}/23" > "${P}/.swarm/p0/split-pr"
  echo "2026-11-07 ${OUTCOMES_PR}/25" > "${P}/.swarm/e2/split-pr"
  echo "2026-10-01 ${OUTCOMES_PR}/26" > "${P}/.swarm/e3/split-pr"
  printf -- '---\nstatus: active\nparent: p0\n---\n\n# e1\n' > "${P}/docs/epics/e1.md"
  printf '%s\n' \
    "2026-11-03${t}test-gap${t}o/r#1${t}t${t}declined${t}codex${t}deferred" \
    "2026-11-03${t}test-gap${t}${OUTCOMES_PR}/2${t}t${t}declined${t}code-review${t}deferred${t}2" \
    "2026-11-04${t}nit${t}o/r#2${t}t${t}declined${t}code-review${t}out-of-scope${t}2" \
    "2026-11-04${t}missing-case${t}o/r#2${t}t${t}fixed${t}code-review${t}${t}1" \
    "2026-11-04${t}missing-case${t}o/r#2${t}t${t}declined${t}code-review${t}wrong${t}${FLOW_REVIEWERS_THREE}" \
    "2026-11-04${t}style${t}o/r#1${t}t${t}declined" \
    "2026-11-04${t}test-gap${t}o/r#1${t}t${t}fixed${t}unlisted-bot" \
    "2026-11-05${t}regression${t}o/r#3${t}t${t}fixed${t}skeptic${t}${t}0" \
    "2026-11-05${t}regression${t}o/r#4${t}t${t}declined${t}lead${t}fixed${t}x" \
    "2026-11-06${t}all${t}o/r#11${t}t${t}fixed${t}codex${t}${t}1" \
    "2026-11-06${t}nit${t}o/r#12${t}t${t}declined${t}codex${t}nit${t}1" \
    "2026-11-03${t}split${t}o/r#20${t}t${t}fixed${t}split-critic" \
    "2026-11-03${t}split${t}o/r#20${t}t${t}declined${t}split-critic${t}nit" \
    "2026-10-20${t}split-gap${t}o/r#20${t}t${t}escaped${t}escaped" \
    "2026-11-04${t}split${t}o/r#21${t}t${t}fixed${t}split-critic" \
    "2026-11-05${t}split${t}o/r#22${t}t${t}declined${t}split-critic${t}wrong" \
    "2026-11-06${t}split${t}o/r#24${t}t${t}fixed${t}split-critic" >> "${P}/.swarm/findings.tsv"
  printf '%s\n' \
    "2026-11-02T12:00:00Z${t}codex-review${t}main${t}w:9${t}codex skipped: usage limit ~~ slug=alpha role=code codex=skipped ${v}" \
    "2026-11-04T11:30:00Z${t}codex-review${t}main${t}w:9${t}ok ~~ slug=beta role=review codex=fallback ${v}" \
    "2026-11-12T10:50:00Z${t}codex-review${t}main${t}w:9${t}ok ~~ slug=omega role=review codex=reviewed ${v}" \
    "2026-11-13T09:40:00Z${t}reap${t}codex-psi${t}w:8${t}timed out after 10 min ~~ slug=psi role=review ${v}" \
    "2026-11-13T09:41:00Z${t}codex-review${t}main${t}w:8${t}codex skipped: timed out after 10 min ~~ ${v}" \
    >> "${P}/.swarm/events.tsv"
  FX_ENV+=(TZ=America/New_York)
}

# flow's reviewers section through swarm.sh flow, over the window FLOW_ROWS_SINCE to FLOW_ROWS_UNTIL,
# a past day. With no --epic it asks gh for no split's branch, so its calls are outcomes'.
fx_flow_reviewers() {
  flow_reviewers_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=reviewers)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# The reviewers section alone, through flow_body, with --epic e1, over flow_reviewers_scene and rows
# written here: alpha's PR reworked and merged, beta's built twice (its rounds summed) and merged with
# an empty rework, zeta's open PR from before the window, gamma's in another epic and a row with no PR.
# gh names the epic of #21, #22 and #24, the splits with no record, as head/<n> in the gh cache (#24's
# failure is not cached).
fx_flow_reviewers_body() {
  local t=$'\t' U="${OUTCOMES_PR}"
  flow_reviewers_scene
  FX_CALLS=("gh pr view 21 -R o/r" "gh pr view 22 -R o/r" "gh pr view 24 -R o/r")
  FX_ENV+=("SWARM_ROWS=date${t}slug${t}epic${t}pr${t}pr_state${t}merged_at${t}started${t}tells_findings${t}rework
2026-11-02${t}alpha${t}e1${t}${U}/1${t}MERGED${t}2026-11-02T15:00:00Z${t}2026-11-02T10:00:00Z${t}1${t}1
2026-11-04${t}beta${t}e1${t}${U}/2${t}OPEN${t}${t}2026-11-04T09:00:00Z${t}1${t}
2026-11-04${t}beta${t}e1${t}${U}/2${t}MERGED${t}2026-11-05T10:00:00Z${t}2026-11-04T11:00:00Z${t}2${t}
2026-10-20${t}zeta${t}e1${t}${U}/7${t}OPEN${t}${t}${t}3${t}
2026-11-06${t}gamma${t}e2${t}${U}/3${t}MERGED${t}2026-11-07T12:00:00Z${t}${t}x${t}0
2026-11-08${t}eta${t}e1${t}${t}OPEN${t}${t}${t}${t}")
  flow_body reviewers "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}" e1
}

# A failing section through flow's runner: the one row with a PR dated in the window has an empty
# tells_findings, which int() refuses. Both trees print `## reviewers`, the counts table and
# `error: reviewers: invalid literal for int() with base 10: ''` on stdout, and exit 1; the Python base
# also prints a traceback on stderr.
fx_flow_reviewers_fails() {
  diff_empty_project
  local t=$'\t'
  FX_ENV=(TZ=UTC "SWARM_ROWS=date${t}slug${t}epic${t}pr${t}tells_findings
2026-11-12${t}a${t}e1${t}https://github.com/o/r/pull/1${t}")
  flow_runner reviewers -- "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}
