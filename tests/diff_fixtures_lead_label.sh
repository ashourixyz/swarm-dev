# shellcheck shell=bash
# diff_fixtures_lead_label.sh — tests/diff_run.sh's fixtures for the lead's first command in a herdr
# workspace, which labels that workspace and its tab and records it: the binary does it before the command's
# entry (cmd/swarm/lead_rename.go, internal/leadlabel). Each runs
# `swarm.sh config board_dir` in project ROOT/proj from the lead's pane in workspace w1, tab w1:t1, with a
# herdr stub that logs nothing of its own: diff_run.sh compares the calls, the stderr and the record,
# .swarm/lead/workspace. fx_lead_label_body is tests/nopy_test.sh's: it runs the binary's config straight,
# with the frame set here, never through swarm.sh, whose own start runs awk. diff_run.sh sources this file, and every
# other tests/diff_fixtures_*.sh, by a glob; its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LEADLABEL_DONE: the line the body prints once every case has run.
LEADLABEL_DONE="lead label body: done"

# LEADLABEL_WS, LEADLABEL_TAB: the two renames of a fresh label, as diff_run.sh's shim quotes them, each
# backslash doubled, as diff_run.sh's awk -v reads one.
LEADLABEL_WS='herdr workspace rename w1 swarm-lead\\ ·\\ proj'
LEADLABEL_TAB='herdr tab rename w1:t1 swarm-lead\\ ·\\ proj'

# leadlabel_case <case> <w1's label> [<w2's label> <w2's folder>] — the project ${ROOT}/<case>/proj, a git repo with
# an empty config, and its herdr state ${ROOT}/<case>/h: w1, with its pane in the project, and w2 when given.
leadlabel_case() {
  local p="${ROOT}/$1/proj" h="${ROOT}/$1/h" ws panes
  mkdir -p "${p}/.claude/swarm" "${p}/docs/epics" "${p}/docs/stories" "${h}"
  git -C "${p}" init -q
  : > "${p}/.claude/swarm/config"
  p="$(cd "${p}" && pwd -P)"
  ws="{\"workspace_id\":\"w1\",\"label\":\"$2\"}"; panes="{\"pane_id\":\"w1:p1\",\"workspace_id\":\"w1\",\"cwd\":\"${LEADLABEL_CWD:-${p}}\"}"
  if [[ -n "${3-}" ]]; then
    ws+=",{\"workspace_id\":\"w2\",\"label\":\"$3\"}"; panes+=",{\"pane_id\":\"w2:p1\",\"workspace_id\":\"w2\",\"cwd\":\"$4\"}"
  fi
  printf '{"result":{"workspaces":[%s]}}\n' "${ws}" > "${h}/ws"
  printf '{"result":{"panes":[%s]}}\n' "${panes}" > "${h}/panes"
}

# leadlabel_env — the stub herdr, which answers from ${ROOT}/${LEADLABEL_CASE}/h and refuses the rename a file refuse-workspace
# or refuse-tab there names, herdr's socket (bound by a relative name, as its absolute path may pass the
# 104 bytes a socket's path may have) and the lead's pane.
leadlabel_env() {
  ( cd "${ROOT}" && python3 -c 'import socket; socket.socket(socket.AF_UNIX).bind("sock")' )
  cat > "${ROOT}/herdr-stub" <<'STUB'
#!/bin/sh
h="${LEADLABEL_ROOT}/${LEADLABEL_CASE}/h"
case "$1 $2" in
  "workspace list") cat "${h}/ws" ;;
  "pane list") cat "${h}/panes" ;;
  "workspace rename"|"tab rename")
    if [ -f "${h}/refuse-$1" ]; then echo "error: no $1 $3" >&2; echo "try again" >&2; exit 1; fi
    echo '{"result":{}}' ;;
  *) exit 1 ;;
esac
STUB
  chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"
  FX_ENV=("LEADLABEL_ROOT=${ROOT}" "HERDR_SOCKET_PATH=${ROOT}/sock" HERDR_ENV=1 HERDR_WORKSPACE_ID=w1 HERDR_TAB_ID=w1:t1
    "GIT_CEILING_DIRECTORIES=${ROOT}" SWARM_LEAD_HERDR_WAIT=60)
}

# leadlabel_run — `swarm.sh config board_dir` in case one, twice: the second finds the workspace recorded, and sends herdr nothing.
leadlabel_run() {
  leadlabel_env
  FX_ENV+=(LEADLABEL_CASE=one); FX_CWD="${ROOT}/one/proj"
  # shellcheck disable=SC2016 # the program's own $1
  FX_CMD=(bash -c 'bash "$1" config board_dir && bash "$1" config board_dir' _ "${TREE}/bin/swarm.sh")
}

# A workspace with a label of the user's: both renames, and the record.
fx_lead_label_fresh() { leadlabel_case one mine; leadlabel_run; FX_CALLS=("${LEADLABEL_WS}" "${LEADLABEL_TAB}"); }

# A conductor's workspace: its label is kept, said once and recorded, and no rename is sent.
fx_lead_label_conductor() { leadlabel_case one "proj · e1"; leadlabel_run; FX_CALLS=("herdr workspace list"); }

# A workspace another project's lead labelled, its pane in that project: its label is kept.
fx_lead_label_other_lead() { LEADLABEL_CWD=/w/web leadlabel_case one "swarm-lead · web"; leadlabel_run; FX_CALLS=("herdr workspace list"); }

# herdr refuses the workspace's rename: said once, recorded as refused, and no tab rename.
fx_lead_label_refused() { leadlabel_case one mine; : > "${ROOT}/one/h/refuse-workspace"; leadlabel_run; FX_CALLS=("${LEADLABEL_WS}"); }

# herdr refuses the tab's rename alone: the record keeps the label, with a note.
fx_lead_label_refused_tab() { leadlabel_case one mine; : > "${ROOT}/one/h/refuse-tab"; leadlabel_run; FX_CALLS=("${LEADLABEL_TAB}"); }

# A record that holds the workspace: no herdr call at all, so FX_CALLS names none.
fx_lead_label_recorded() {
  leadlabel_case one mine; leadlabel_run
  mkdir -p "${ROOT}/one/proj/.swarm/lead"; printf 'w1\tkept\n' > "${ROOT}/one/proj/.swarm/lead/workspace"
}

# The body, a case at a time, each case's exit code and record printed, then LEADLABEL_DONE, which FX_EXPECT
# names: a fresh label beside a record with a workspace herdr dropped and one it lists, a conductor's
# label, another lead's, a refused rename and a refused tab. The command is
# `config board_dir`, its stdout dropped. An older tree, with bin/ported/_lead-rename, labels in that entry of
# its binary alone (v0.49.0 to v0.49.1), so it runs that one.
fx_lead_label_body() {
  local entry="config board_dir" cases=(fresh conductor other refused tab)
  leadlabel_case fresh mine "swarm-lead · proj" "${ROOT}/fresh/proj/docs"
  mkdir -p "${ROOT}/fresh/proj/.swarm/lead"
  printf 'w9\tswarm-lead · proj\nw2\tswarm-lead · proj\n' > "${ROOT}/fresh/proj/.swarm/lead/workspace"
  leadlabel_case conductor "proj · e1"
  LEADLABEL_CWD=/w/web leadlabel_case other "swarm-lead · web"
  leadlabel_case refused mine; : > "${ROOT}/refused/h/refuse-workspace"
  leadlabel_case tab mine; : > "${ROOT}/tab/h/refuse-tab"
  leadlabel_env
  FX_EXPECT="${LEADLABEL_DONE}"
  FX_CALLS=("${LEADLABEL_WS}" "${LEADLABEL_TAB}")
  if tree_runs "${TREE}" _lead-rename; then
    FX_ENV+=("LEADLABEL_BIN=$(moved_bin)" "SWARMDEV_HOME=${TREE}")
    # shellcheck disable=SC2016 # the program expands its own names
    c='leadlabel_label() { SWARMDEV_PROJECT="$1" SWARMDEV_BOARD="$1/docs" SWARMDEV_LEAD_DIR="$1/.swarm/lead" "${LEADLABEL_BIN}" _lead-rename; }'
  else
    FX_ENV+=("LEADLABEL_TREE=${TREE}")
    # shellcheck disable=SC2016 # the program expands its own names
    c='leadlabel_label() { bash "${LEADLABEL_TREE}/bin/swarm.sh" config board_dir > /dev/null; }'
  fi
  # shellcheck disable=SC2016 # the program expands its own names
  FX_CMD=(bash -c 'leadlabel_label() {
  # shellcheck disable=SC2086 # split on purpose: an entry and its argument
  SWARMDEV_PROJECT="$1" SWARMDEV_BOARD="$1/docs" SWARMDEV_LEAD_DIR="$1/.swarm/lead" "${LEADLABEL_BIN}" ${LEADLABEL_ENTRY} > /dev/null
}
done_line="$1"; shift
for c in "$@"; do
  cd "${LEADLABEL_ROOT}/${c}/proj" || exit 1
  rc=0; LEADLABEL_CASE="${c}" leadlabel_label "$(pwd -P)" || rc=$?
  printf "%s %s\n" "${c}" "${rc}"
  while IFS= read -r line; do printf "  %s\n" "${line}"; done < .swarm/lead/workspace
done
printf "%s\n" "${done_line}"' _ "${LEADLABEL_DONE}" "${cases[@]}")
}
