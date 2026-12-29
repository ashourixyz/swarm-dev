# shellcheck shell=bash
# diff_fixtures_retire.sh — tests/diff_run.sh's body fixture for the binary's _retire-agent entry
# (cmd/swarm/free_name.go, internal/agentnames' Retire), which bash's retire_agent (bin/lib/agents.sh)
# runs. It is for tests/nopy_test.sh, which bars python3, awk, sed and perl for it. A tree with the
# entry's marker (bin/ported/_retire-agent) runs its binary straight, as `<binary> _retire-agent s`,
# never through swarm.sh, whose own start runs awk; the frame's paths it reads (STATE_DIR, PANE_DIR,
# RETIRED_LOG, AGENTS_LOG, AGENT_NAME_MAX) are set as binary_run sets them. An older tree runs its own
# retire_agent, sourced from that tree's bin/lib/agents.sh with the frame bash gives it, and swarm.sh's json
# helper, which list_field ran before it moved to the binary (the tag run's tree, v0.47.2).
# The project: tab t's record names lead (w:1), s (w:9) and the retired s-done (w:3); a codex brief
# beside it names w:9 and s in its prose; s's pane record; and herdr's list also holds s-done2 in a pane
# no record names (another project's). So s retires as s-done3, the first suffix free in any project:
# herdr renames it by pane, the tab record's w:9 line alone takes the name, the brief is kept,
# retired.tsv logs it and the pane record moves. stdout is the retired line, which FX_EXPECT names.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets. start_herdr_stub is tests/diff_fixtures_start.sh's.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# RETIRE_LINE: what the retirement prints.
RETIRE_LINE="retired s as s-done3"

# retire_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
retire_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# s's retirement, through the tree's binary, or its bash retire_agent on an older tree.
fx_retire_body() {
  local p="${ROOT}/proj" h="${ROOT}/h" bin
  mkdir -p "${p}/.swarm/state" "${p}/.swarm/panes" "${h}"
  printf 'w:1 lead\nw:9 s\nw:3 s-done\n' > "${p}/.swarm/state/t"
  printf '%s\n' "Review story s, which runs in pane w:9." "w:9 s is the pane to read." > "${p}/.swarm/state/codex-brief-s.md"
  echo seen > "${p}/.swarm/panes/s"
  printf 'lead w:1 idle\ns w:9 idle\ns-done w:3 done\ns-done2 x:2 idle\n' > "${h}/agents"
  start_herdr_stub "${ROOT}/herdr-stub" "${h}"
  FX_HERDR="${ROOT}/herdr-stub"; FX_CWD="${p}"; FX_EXPECT="${RETIRE_LINE}"
  FX_CALLS=("herdr agent list" "herdr agent rename w:9 s-done3")
  FX_ENV=("SWARMDEV_STATE_DIR=${p}/.swarm/state" "SWARMDEV_PANE_DIR=${p}/.swarm/panes"
    "SWARMDEV_RETIRED_LOG=${p}/.swarm/retired.tsv" "SWARMDEV_AGENTS_LOG=${p}/.swarm/agents.tsv" SWARMDEV_AGENT_NAME_MAX=32)
  if tree_runs "${TREE}" _retire-agent; then
    bin="$(retire_bin)"
    FX_CMD=("${bin}" _retire-agent s)
    return 0
  fi
  # shellcheck disable=SC2016 # the inner bash expands its own names
  FX_CMD=(env "PROJECT_DIR=${p}" "BOARD=${p}/docs" "SWARM_HOME=${TREE}" "STATE_DIR=${p}/.swarm/state" bash -c '
    die() { echo "swarm: $*" >&2; exit 1; }; agent_name() { printf "%s" "$1"; }
    json() { python3 -c "import json,os,sys; d=json.load(sys.stdin); e=os.environ; print($1)"; }
    source "$1/bin/lib/agents.sh"; source "$2"
    DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; board_rel() { :; }; BOARD_IN_REPO=0
    retire_agent s' _ "${TREE}" "$(tree_binary_sh "${TREE}")")
}
