# shellcheck shell=bash
# diff_fixtures_versions.sh — tests/speed_run.sh's body fixture for require_claude and
# require_herdr_version (bin/lib/agents.sh), which the binary's _require-claude and
# _require-herdr-version entries (cmd/swarm/startcheck.go, internal/startcheck) run. It is for
# tests/nopy_test.sh, which bars python3, awk, sed and perl for it. A tree with
# bin/ported/_require-claude runs its binary straight, never through swarm.sh, whose own start runs
# awk. An older tree runs its own bash functions, their lines taken from bin/lib/agents.sh into a file
# the command sources, with binary_run running its own binary's _session-for-pane. speed_run.sh sources
# this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # speed_run.sh reads the FX_ settings

# VB_DONE: the line the body prints once every check has run.
VB_DONE="versions body: done"

# VB_CHECK: the body's program, after the tree's claude and herdr checks. Each case runs one check in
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
