# shellcheck shell=bash
# diff_fixtures_close_pane.sh — tests/diff_run.sh's fixtures for close_pane (bin/lib/lifecycle.sh): what
# `swarm.sh close <name>` does when herdr's close of the name's recorded pane fails. Herdr answering
# pane_not_found means the pane is gone, so the close goes on as for a closed pane: its tab record goes
# and the pane-closed line is logged ok. Any other failure is the refusal it always was, the pane and its
# record kept. Each fixture runs close in diff_fixtures_cmds.sh's empty project, with a tab record cpg
# whose one pane is w:p40, a herdr stub with no tab of that label, a gh stub that lists no PR and a
# claude stub that fails.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# close_pane_project <pane-list> <close-reply> — the empty project, its tab record cpg naming pane w:p40
# for builder cpg, and the stubs: herdr's pane list gives <pane-list>, and its pane close fails with
# <close-reply> on stderr. The command is `swarm.sh close cpg`.
close_pane_project() {
  diff_empty_project
  local p="${ROOT}/proj"
  mkdir -p "${p}/.swarm/state" "${p}/docs/stories" "${ROOT}/stub-bin"
  echo "w:p40 cpg" > "${p}/.swarm/state/cpg"
  printf '%s\n' "$2" > "${ROOT}/close-reply"
  { printf '#!/bin/sh\nH=%q\nPANES=%q\n' "${ROOT}" "$1"
    cat <<'STUB'
case "$1 $2" in
  "tab list") echo '{"result":{"tabs":[{"tab_id":"w:t9","label":"other"}]}}' ;;
  "pane list") echo "{\"result\":{\"panes\":[${PANES}]}}" ;;
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "pane close") cat "$H/close-reply" >&2; exit 1 ;;
esac
STUB
  } > "${ROOT}/herdr-stub"
  printf '#!/bin/sh\necho "[]"\n' > "${ROOT}/stub-bin/gh"
  printf '#!/bin/sh\necho "claude stub: no listing" >&2\nexit 1\n' > "${ROOT}/stub-bin/claude"
  chmod +x "${ROOT}/herdr-stub" "${ROOT}/stub-bin/gh" "${ROOT}/stub-bin/claude"
  FX_HERDR="${ROOT}/herdr-stub"; FX_GH="${ROOT}/stub-bin/gh"
  FX_ENV=("PATH=${ROOT}/stub-bin:${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:lead)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" close cpg)
  FX_CALLS=("herdr pane close w:p40")
}

# herdr no longer has w:p40 and says so with pane_not_found: on the head the record cpg goes and the
# close is logged ok; the base refused it as still open.
fx_close_pane_gone() {
  close_pane_project "" '{"error":{"code":"pane_not_found","message":"pane w:p40 not found"},"id":"cli:pane:close"}'
}

# herdr still lists w:p40 and its close fails with another error: the same refusal on both trees.
fx_close_pane_open() {
  close_pane_project '{"pane_id":"w:p40","tab_id":"w:t9"}' '{"error":{"code":"server_error","message":"pane close failed"},"id":"cli:pane:close"}'
}
