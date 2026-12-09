# shellcheck shell=bash
# diff_fixtures_flow_holds.sh — tests/diff_run.sh's fixtures for flow's holds section: fx_flow_holds
# runs it through swarm.sh flow, and fx_flow_holds_body runs it alone through flow_body, over the same
# inputs. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header
# says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# The non-ASCII letters and digit the reasons put beside slugs, as UTF-8 bytes, since bash 3.2's $'...'
# reads no \u: a dotless i, which Python's re.I folds to an i; an e with an acute, a word character;
# an ellipsis, which is none; and an Arabic-Indic three, which Python's \d matches.
FLOW_HOLDS_DOTLESS=$'\xc4\xb1'
FLOW_HOLDS_ACUTE=$'\xc3\xa9'
FLOW_HOLDS_ELLIPSIS=$'\xe2\x80\xa6'
FLOW_HOLDS_THREE=$'\xd9\xa3'

# flow_holds_scene — flow_rows_scene's project, with what holds reads added to it, and TZ=Asia/Tokyo,
# so a hold's local day is not its UTC day. Its board's history holds outcomes_scene's merge, which
# deleted alpha and check-test-gap on 11-10, and a merge that deletes kappa-gone, whose file names
# epic e3, on 11-14. h-file is a story file on the board with epic e4 and no row. events.tsv holds four
# stories started on 11-12, then holds whose reasons put those slugs beside /, . and -, an underscore,
# an e with an acute and an ellipsis, a reason Python's re.I reads as the give-up rule only through
# its dotless i, a PR named by an Arabic-Indic digit, a story naming itself, a hold held twice then
# dropped, holds left open, a hold ended by each merge (one merged before it), a story held again
# after its build, and holds on either side of the window's local days. Two builds end on a half
# minute, 12.5 and 13.5, which round to 12 and 14.
flow_holds_scene() {
  local P="${ROOT}/proj" kept side merge t=$'\t'
  flow_rows_scene
  outcomes_story kappa-gone ready "kind: code" "epic: e3"
  outcomes_git 2026-11-12T07:00:00Z add -A
  outcomes_git 2026-11-12T07:00:00Z commit -qm "Ready kappa-gone"
  outcomes_git 2026-11-14T12:00:00Z rm -q docs/stories/kappa-gone.md
  kept="$(outcomes_git 2026-11-14T12:00:00Z write-tree)"
  side="$(outcomes_git 2026-11-14T11:00:00Z commit-tree "${kept}" -p HEAD -m "Finish kappa-gone")"
  merge="$(outcomes_git 2026-11-14T12:00:00Z commit-tree "${kept}" -p HEAD -p "${side}" -m "Merge pull request #14 from o/story/kappa-gone")"
  outcomes_git 2026-11-14T12:00:00Z update-ref HEAD "${merge}"
  outcomes_story h-file ready "kind: code" "epic: e4"
  local d=2026-11-13T
  {
    printf '%s\n' "2026-10-31T14:00:00Z${t}hold${t}h-before${t}-${t}ok (the lead asked)" \
      "2026-10-31T14:30:00Z${t}story${t}h-before${t}-${t}ok" \
      "2026-10-31T16:00:00Z${t}hold${t}h-early${t}-${t}ok (waits on mu-one)" \
      "2026-10-31T17:00:00Z${t}story${t}h-early${t}-${t}ok" \
      "2026-11-09T09:00:00Z${t}hold${t}check-test-gap${t}-${t}ok (the lead asked)" \
      "2026-11-12T08:00:00Z${t}story${t}mu-one${t}-${t}ok" \
      "2026-11-12T08:00:00Z${t}story${t}nu-two${t}-${t}ok" \
      "2026-11-12T08:00:00Z${t}story${t}pi-three${t}-${t}ok" \
      "2026-11-12T08:00:00Z${t}story${t}tau-five${t}-${t}ok" \
      "2026-11-12T10:00:00Z${t}hold${t}alpha${t}-${t}ok (waits on #7)" \
      "${d}09:00:00Z${t}hold${t}h-dot${t}-${t}ok (waits on mu-one.)" \
      "${d}09:00:00Z${t}hold${t}h-slash${t}-${t}ok (see docs/mu-one and nu-two/x)" \
      "${d}09:00:00Z${t}hold${t}h-dash${t}-${t}ok (waits on -nu-two or nu-two-)" \
      "${d}09:00:00Z${t}hold${t}h-dotted${t}-${t}ok (after .pi-three and x_pi-three)" \
      "${d}09:00:00Z${t}hold${t}h-accent${t}-${t}ok (${FLOW_HOLDS_ACUTE}pi-three, pi-three${FLOW_HOLDS_ACUTE})" \
      "${d}09:00:00Z${t}hold${t}h-ellipsis${t}-${t}ok (waits on pi-three${FLOW_HOLDS_ELLIPSIS})" \
      "${d}09:00:00Z${t}hold${t}h-paren${t}-${t}ok (shares a file with (tau-five))" \
      "${d}09:00:00Z${t}hold${t}h-fold${t}-${t}ok (the g${FLOW_HOLDS_DOTLESS}ve up rule on mu-one)" \
      "${d}09:00:00Z${t}hold${t}h-digit${t}-${t}ok (waits on #${FLOW_HOLDS_THREE})" \
      "${d}09:00:00Z${t}hold${t}h-self${t}-${t}ok (h-self waits)" \
      "${d}09:00:00Z${t}hold${t}h-drop${t}-${t}ok (waits on nu-two)" \
      "${d}09:00:00Z${t}hold${t}h-file${t}-${t}ok (the lead asked)" \
      "${d}09:00:00Z${t}hold${t}kappa-gone${t}-${t}ok (the lead asked)" \
      "${d}09:12:30Z${t}story${t}h-dot${t}-${t}ok" \
      "${d}09:13:30Z${t}story${t}h-slash${t}-${t}ok" \
      "${d}09:20:00Z${t}story${t}h-dash${t}-${t}ok" \
      "${d}09:30:00Z${t}hold${t}h-drop${t}-${t}ok (again)" \
      "${d}09:30:00Z${t}story${t}h-dotted${t}-${t}ok" \
      "${d}09:40:00Z${t}story${t}h-accent${t}-${t}ok" \
      "${d}09:50:00Z${t}story${t}h-ellipsis${t}-${t}ok" \
      "${d}10:00:00Z${t}story${t}h-paren${t}-${t}ok" \
      "${d}10:00:00Z${t}drop${t}h-drop${t}-${t}ok (no longer needed)" \
      "${d}10:10:00Z${t}story${t}h-fold${t}-${t}ok" \
      "${d}10:20:00Z${t}story${t}h-digit${t}-${t}ok" \
      "${d}10:30:00Z${t}story${t}h-self${t}-${t}ok" \
      "2026-11-14T09:00:00Z${t}hold${t}h-dot${t}-${t}ok (a second hold)" \
      "2026-11-14T09:05:00Z${t}story${t}h-dot${t}-${t}ok" \
      "2026-11-19T16:00:00Z${t}hold${t}h-late${t}-${t}ok (the lead asked)"
  } >> "${P}/.swarm/events.tsv"
  FX_ENV+=(TZ=Asia/Tokyo)
}

# flow's holds section through swarm.sh flow, over the window FLOW_ROWS_SINCE to FLOW_ROWS_UNTIL, a
# past day, with outcomes' rows for alpha's epic.
fx_flow_holds() {
  flow_holds_scene
  FX_ENV+=(SWARM_FLOW_SECTIONS=holds)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" flow --since "${FLOW_ROWS_SINCE}" --until "${FLOW_ROWS_UNTIL}")
}

# The holds section alone, through flow_body, over flow_holds_scene with rows that give alpha its
# epic. It makes no gh call, so it names none.
fx_flow_holds_body() {
  local t=$'\t'
  flow_holds_scene
  FX_CALLS=()
  FX_ENV+=("SWARM_ROWS=date${t}slug${t}epic
2026-11-02${t}alpha${t}e1
2026-11-12${t}omega${t}all")
  flow_body holds "${FLOW_ROWS_SINCE}" "${FLOW_ROWS_UNTIL}"
}
