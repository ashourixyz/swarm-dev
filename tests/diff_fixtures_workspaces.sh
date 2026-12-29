# shellcheck shell=bash
# diff_fixtures_workspaces.sh — tests/diff_run.sh's body fixture for the binary's _herdr-workspaces,
# _project-label and _epic-workspace entries (cmd/swarm/workspaces.go), which bash's herdr_workspaces,
# project_label and epic_workspace (bin/lib/build.sh) run. It is for tests/nopy_test.sh, which bars
# python3, awk, sed and perl for it. A tree with the entries' markers runs its binary straight, never
# through swarm.sh, whose own start runs awk; the entries need no frame. An older tree runs its own three
# functions, their lines out of that tree's bin/lib/build.sh, with swarm.sh's json and a cksum path_hash.
# Each case is a herdr state under ${ROOT}/cases/<case>, which the herdr stub answers from, by the
# WB_CASE the command sets for it; each project dir is a fixed path, never under the fixture root, so
# both trees hash the same bytes. The command prints each call's exit code and stdout, then WB_DONE,
# which its FX_EXPECT names. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by
# a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# WB_DONE: the line the body prints once every case has run.
WB_DONE="workspaces body: done"

# WB_CHECK: the body's program, after wb_list <dir>, wb_label <dir> and wb_epic <dir> <label>. Its words
# are WB_DONE, then one <case>|<dir>|<label> word a case. wb_epic's stderr goes to /dev/null: on a create
# herdr answers with no JSON, the bash's json printed a Python traceback there, whose paths differ from
# machine to machine, and the binary prints nothing.
# shellcheck disable=SC2016 # the program's own $1 and names
WB_CHECK='done_line="$1"; shift
for c in "$@"; do
  IFS="|" read -r name dir label <<< "${c}"
  export WB_CASE="${name}"
  rc=0; out="$(wb_list "${dir}")" || rc=$?; printf "%s list %s %q\n" "${name}" "${rc}" "${out}"
  rc=0; out="$(wb_label "${dir}")" || rc=$?; printf "%s label %s %q\n" "${name}" "${rc}" "${out}"
  rc=0; out="$(wb_epic "${dir}" "${label}" 2> /dev/null)" || rc=$?; printf "%s epic %s %q\n" "${name}" "${rc}" "${out}"
done
printf "%s\n" "${done_line}"'

# wb_case <case> <workspace list> <pane list> [<create's stdout>] — a herdr state; a list given as
# @fail, or a create not given, is a herdr that prints nothing and exits 1.
wb_case() {
  local d="${ROOT}/cases/$1"
  mkdir -p "${d}"
  [[ "$2" == @fail ]] || printf '%s\n' "$2" > "${d}/ws"
  [[ "$3" == @fail ]] || printf '%s\n' "$3" > "${d}/panes"
  [[ -z "${4-}" ]] || printf '%s\n' "$4" > "${d}/create"
}

# wb_bin — the path of the tree's binary, as binary_path finds or builds it. A tree that is a git
# checkout builds its own, as diff_run.sh passes it no SWARMDEV_BIN; one with no .git takes make test's.
# shellcheck disable=SC2016 # the inner bash expands $1
wb_bin() {
  ( [[ ! -e "${TREE}/.git" ]] || unset SWARMDEV_BIN; bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")" )
}

# Two projects named app (the second's label hashed, and its workspace made), an older bare label with
# another project's pane, panes with no cwd, another repo's story worktree skipped, a placeholder-only
# workspace, no workspace, no workspace list and a create herdr refuses.
fx_workspaces_body() {
  local made='{"result":{"workspace":{"workspace_id":"w9"},"tab":{"tab_id":"w9:t0"}}}' fns
  local B=/w/b/app
  wb_case two_apps '{"result":{"workspaces":[{"workspace_id":"w1","label":"app · e1"}]}}' \
    '{"result":{"panes":[{"pane_id":"w1:p1","workspace_id":"w1","cwd":"/w/a/app"}]}}' "${made}"
  wb_case bare_other '{"result":{"workspaces":[{"workspace_id":"w1","label":"e1"}]}}' \
    '{"result":{"panes":[{"pane_id":"w1:p1","workspace_id":"w1","cwd":"/w/b/app"},{"pane_id":"w1:p2","workspace_id":"w1","cwd":"/w/a/app"}]}}' "${made}"
  wb_case no_cwd '{"result":{"workspaces":[{"workspace_id":"w1","label":"app · e1"}]}}' \
    '{"result":{"panes":[{"pane_id":"w1:p1","workspace_id":"w1"},{"pane_id":"w1:p2","workspace_id":"w1","cwd":null},{"pane_id":"w1:p3","cwd":"/w/b/app/"}]}}'
  wb_case other_wt '{"result":{"workspaces":[{"workspace_id":"w1","label":"app · e1"}]}}' \
    '{"result":{"panes":[{"pane_id":"w1:p1","workspace_id":"w1","cwd":"/w/c/web-wt/s2"},{"pane_id":"w1:p2","workspace_id":"w1","cwd":"/w/b/app-wt/s1"}]}}'
  wb_case placeholder '{"result":{"workspaces":[{"workspace_id":"w1","label":"app · backlog"}]}}' \
    '{"result":{"panes":[{"pane_id":"w1:p1","workspace_id":"w1","cwd":"/w/b/app"}]}}'
  wb_case empty '{"result":{"workspaces":[]}}' @fail "${made}"
  wb_case no_list @fail @fail
  wb_case refused '{"result":{"workspaces":[]}}' '{"result":{"panes":[]}}'
  local cases=("two_apps|${B}|e1" "bare_other|${B}|e1" "no_cwd|${B}|e1" "other_wt|${B}|e1"
    "placeholder|${B}|backlog" "empty|/w/zoë/app|e1" "no_list|${B}|e1" "refused|/w/x y/app|e1")
  cat > "${ROOT}/herdr-stub" <<'STUB'
#!/bin/sh
d="${WB_CASES}/${WB_CASE}"
case "$1 $2" in
  "workspace list") f=ws ;;
  "pane list") f=panes ;;
  "workspace create") f=create ;;
  *) exit 1 ;;
esac
[ -f "${d}/${f}" ] || exit 1
cat "${d}/${f}"
STUB
  chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"; FX_EXPECT="${WB_DONE}"
  FX_CALLS=("herdr workspace list" "herdr pane list" "herdr workspace create")
  if tree_runs "${TREE}" _epic-workspace; then
    FX_ENV=("WB_BIN=$(wb_bin)" "WB_CASES=${ROOT}/cases")
    # shellcheck disable=SC2016 # the program expands WB_BIN
    FX_CMD=(bash -c 'wb_list() { "${WB_BIN}" _herdr-workspaces "$1" 30; }
wb_label() { "${WB_BIN}" _project-label "$1" " · " 30; }
wb_epic() { "${WB_BIN}" _epic-workspace "$1" " · " 30 "$2"; }
'"${WB_CHECK}" _ "${WB_DONE}" "${cases[@]}")
  else
    fns="$(sed -n '/^WORKSPACE_SEP=/p; /^herdr_workspaces() {/,/^}/p; /^project_label() {/,/^}/p; /^epic_workspace() {/,/^}/p' "${TREE}/bin/lib/build.sh")"
    [[ -n "${fns}" ]] || { echo "workspaces body: no herdr_workspaces() in ${TREE}/bin/lib/build.sh" >&2; return 1; }
    FX_ENV=("WB_CASES=${ROOT}/cases")
    # shellcheck disable=SC2016 # the program sets PROJECT_DIR for the functions
    FX_CMD=(bash -c "${fns}"'
json() { python3 -c "import json,os,sys; d=json.load(sys.stdin); e=os.environ; print($1)"; }
path_hash() { local c; c="$(printf "%s" "${PROJECT_DIR}" | cksum)"; printf "%06x" $((${c%% *} % 16777216)); }
wb_list() { PROJECT_DIR="$1" herdr_workspaces; }
wb_label() { PROJECT_DIR="$1" project_label; }
wb_epic() { PROJECT_DIR="$1" epic_workspace "$2"; }
'"${WB_CHECK}" _ "${WB_DONE}" "${cases[@]}")
  fi
}
