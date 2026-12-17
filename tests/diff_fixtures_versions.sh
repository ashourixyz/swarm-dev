# shellcheck shell=bash
# diff_fixtures_versions.sh — tests/diff_run.sh's body fixture for require_claude and
# require_herdr_version (bin/lib/agents.sh), which the binary's _require-claude and
# _require-herdr-version entries (cmd/swarm/startcheck.go, internal/startcheck) run. It is for
# tests/nopy_test.sh, which bars python3, awk, sed and perl for it. A tree with
# bin/ported/_require-claude runs its binary straight, never through swarm.sh, whose own start runs
# awk. An older tree runs its own bash functions, their lines taken from bin/lib/agents.sh into a file
# the command sources, with binary_run running its own binary's _session-for-pane. diff_run.sh sources
# this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# VB_DONE: the line the body prints once every check has run.
VB_DONE="versions body: done"

# VB_CHECK: the body's program, after the tree's chk_claude and chk_herdr. Each case runs one check in
# a subshell with the claude stub's version (CLAUDE_V), its list (CLAUDE_LIST) and herdr's version
# (HV), and prints what it printed and its exit status. The caller runs in pane w:0, whose session herdr
# lists as s1. no-claude runs with no claude on PATH. 2.1.99 is below 2.1.145 and 2.1.1000 above it,
# so a compare of the parts as strings gets both wrong.
# shellcheck disable=SC2016 # the program expands its own names
VB_CHECK='done_line="$1"
no_claude=""; IFS=: read -r -a dirs <<< "${PATH}"
for d in "${dirs[@]}"; do [[ -x "${d}/claude" ]] || no_claude+="${no_claude:+:}${d}"; done
look() {
  local name="$1" what="$2" rc=0
  ( export CLAUDE_V="$3" CLAUDE_LIST="$4" HV="$5" HERDR_PANE_ID=w:0
    [[ "${what}" != no-claude ]] || { PATH="${no_claude}"; what=claude; }
    "chk_${what}" ) 2>&1 || rc=$?
  printf "%s exit=%s\n" "${name}" "${rc}"
}
ok_list="[{\"sessionId\": \"s1\"}]"
look old claude "2.1.99 (Claude Code)" "${ok_list}" ""
look missing no-claude "" "" ""
look warning claude "(node:42) DeprecationWarning: x 9.9.9 is deprecated
2.1.200 (Claude Code)" "${ok_list}" ""
look unlisted claude "2.1.1000 (Claude Code)" "[{\"sessionId\": \"s2\"}, 3]" ""
look not-json claude "2.1.145 (Claude Code)" "claude: not json" ""
look listed claude "2.1.1000 (Claude Code)" "${ok_list}" ""
look herdr-old herdr "" "" "herdr 0.9.1"
look herdr-ok herdr "" "" "herdr 0.10.0"
printf "%s\n" "${done_line}"'

# The body: a claude stub first on PATH, and a herdr stub that gives HV for --version and pane w:0's
# session s1 for agent list.
fx_versions_body() {
  mkdir -p "${ROOT}/bin"
  # shellcheck disable=SC2016 # the stubs expand their own names
  printf '%s\n' '#!/bin/sh' 'case "$*" in' '  --version) printf "%s\n" "${CLAUDE_V}" ;;' \
    '  "agents --json") printf "%s\n" "${CLAUDE_LIST}" ;;' '  *) exit 9 ;;' 'esac' > "${ROOT}/bin/claude"
  # shellcheck disable=SC2016 # the stubs expand their own names
  printf '%s\n' '#!/bin/sh' 'case "$*" in' '  --version) printf "%s\n" "${HV}" ;;' \
    "  \"agent list\") echo '{\"result\":{\"agents\":[{\"pane_id\":\"w:0\",\"agent_session\":{\"value\":\"s1\"}}]}}' ;;" \
    '  *) exit 9 ;;' 'esac' > "${ROOT}/herdr"
  chmod +x "${ROOT}/bin/claude" "${ROOT}/herdr"
  FX_HERDR="${ROOT}/herdr"; FX_EXPECT="${VB_DONE}"
  FX_CALLS=("herdr --version" "herdr agent list")
  FX_ENV=("PATH=${ROOT}/bin:/usr/bin:/bin" "VB_BIN=$(moved_bin)")
  if [[ -f "${TREE}/bin/ported/_require-claude" ]]; then
    # shellcheck disable=SC2016 # the program expands VB_BIN
    FX_CMD=(bash -c 'chk_claude() { "${VB_BIN}" _require-claude; }
chk_herdr() { "${VB_BIN}" _require-herdr-version; }
'"${VB_CHECK}" _ "${VB_DONE}")
  else
    local fns="${ROOT}/versions.sh"
    sed -n -e '/^MIN_CLAUDE=/p' -e '/^MIN_HERDR=/p' -e '/^require_claude() {/,/^}/p' -e '/^version_at_least() {/,/^}/p' \
      -e '/^require_herdr_version() {/,/^}/p' -e '/^require_listed() {/,/^}/p' -e '/^session_for_pane() {/,/^}/p' \
      -e '/^claude_agents() {/,/^}/p' "${TREE}/bin/lib/agents.sh" > "${fns}"
    # shellcheck disable=SC2016 # the program expands its own names
    FX_CMD=(bash -c 'source "$1"; shift
die() { echo "swarm: $*" >&2; exit 1; }
binary_run() { "${VB_BIN}" "$@"; }
chk_claude() { require_claude; }
chk_herdr() { require_herdr_version; }
'"${VB_CHECK}" _ "${fns}" "${VB_DONE}")
  fi
}
