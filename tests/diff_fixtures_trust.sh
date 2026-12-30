# shellcheck shell=bash
# diff_fixtures_trust.sh — tests/speed_run.sh's fixtures for swarm.sh _trusted <cwd>: whether Claude
# Code trusts a folder, as bin/lib/require_trusted.py reads ${ROOT}/claude-config/.claude.json (the
# CLAUDE_CONFIG_DIR speed_run.sh sets). Each runs on diff_fixtures_cmds.sh's empty project and makes no
# gh or herdr call, so FX_CALLS names none. speed_run.sh sources this file, and every other
# tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# trust_project <cwd> — the empty project, an empty claude-config/, and the command the tree's
# swarm.sh _trusted <cwd>. TRUST_REAL is ROOT with its symlinks resolved, as require_trusted keys on.
trust_project() {
  diff_empty_project
  mkdir -p "${ROOT}/claude-config" "${ROOT}/plain/sub"
  TRUST_REAL="$(cd "${ROOT}" && pwd -P)"
  FX_CMD=(bash "${TREE}/bin/swarm.sh" _trusted "$1")
}

# trust_file <text> — write <text> as .claude.json, raw.
trust_file() { printf '%s' "$1" > "${ROOT}/claude-config/.claude.json"; }

# A worktree is trusted through its main checkout.
fx_trusted_git() {
  local g=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main -c commit.gpgsign=false)
  trust_project "${ROOT}/repo-wt"
  "${g[@]}" init -q "${ROOT}/repo"
  "${g[@]}" -C "${ROOT}/repo" commit -q --allow-empty -m init
  "${g[@]}" -C "${ROOT}/repo" worktree add -q "${ROOT}/repo-wt" -b story
  trust_file "{\"projects\": {\"${TRUST_REAL}/repo\": {\"hasTrustDialogAccepted\": true}}}"
}
