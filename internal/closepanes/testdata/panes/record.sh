# shellcheck shell=bash disable=SC2034 # the globals the eval'd bash reads
# record.sh — rewrites each case's want file from bin/lib/lifecycle.sh and bin/swarm.sh, the bash the
# Go in panes.go replaced. Run it from anywhere, with no argument, in a checkout whose lifecycle.sh still
# has close_panes' bash body, from before swarm.sh close ran in the binary (such as e1bdad44):
# `bash internal/closepanes/testdata/panes/record.sh`.
#
# Each folder here is a case. It copies the folder's state/, briefs/ and zdotdir/ to a project's
# .swarm/ and stories/ to its board/stories/, then runs the case's run line: `shut <name> [all]`,
# `close_panes <name> [all]` or `close_pane <pane> <name> [record] [alone]`, under CLOSE_ALL=1 for all.
# It takes shut_agent, close_panes, has_records, label_record, close_epic, cut_live, own_pane,
# close_pane, record_has and record_drop from lifecycle.sh, and agent_name, cut_record and cut_names
# from swarm.sh, as they are. own_panes runs `_own-panes` in a swarm binary built from this tree.
#
# What panes.go takes as PanesDeps' funcs are stand-ins here, as panes_test.go's are:
#   close_lists     agents: herdr's agent list as "<pane> <status> <name>" lines, no list without the
#                   file; panes: herdr's pane list as "<pane> <tab>" lines
#   tab_ids         tabs: "<label> <id>..." lines, or "<label> fail" for a list that fails
#   _pane-gone      herdr: "<pane> closed|gone|open" lines, closed for a pane not listed
#   close_tabs      logged
#   close_tab       logged, and the record removed, as close_tab removes it
#   pane_closed     logged
#   archive_session logged
#   conductor_name  backlog's is conduct-backlog-myproject-abc123
#
# It writes the case's want: its exit in panes.go's terms (5 die, 4 refused, 3 kept, 1 no record, 0),
# stdout, stderr, the stand-ins' calls in order, and the files and folders left under .swarm/state and
# .swarm/zdotdir with each file's lines. panes_test.go reads the cases, so it needs no bash.
#
# The recorded wants came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
set -uo pipefail
export LC_ALL=C
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm) || exit 1

# fns <file> <name>... — the definitions of those functions in file, as they are.
fns() {
  local f="$1" n; shift
  for n in "$@"; do sed -n "/^${n}() {/,/^}/p" "${f}"; done
}
# eval, not source <(...), which bash 3.2 reads as empty.
eval "$(fns "${root}/bin/lib/lifecycle.sh" shut_agent close_panes has_records label_record close_epic \
  cut_live own_pane close_pane record_has record_drop)"
eval "$(fns "${root}/bin/swarm.sh" agent_name cut_record cut_names)"
AGENT_NAME_MAX=32

log() { echo "$*" >> "${W}/calls"; }
die() { echo "swarm: $*" >&2; echo 5 > "${W}/exit"; exit 1; }
conductor_name() { [[ "$1" == backlog ]] && printf conduct-backlog-myproject-abc123; }
own_panes() { "${tmp}/swarm" _own-panes "${STATE_DIR}" 2>/dev/null || true; }
close_lists() {
  log lists
  CLOSE_PANES="$(cat "${C}/panes" 2>/dev/null || true)"
  if [[ -f "${C}/agents" ]]; then CLOSE_AGENTS="$(cat "${C}/agents")"; CLOSE_AGENTS_OK=1
  else CLOSE_AGENTS=""; CLOSE_AGENTS_OK=""; fi
}
tab_ids() {
  local l="${1##*/}" ids
  log "tab_ids ${l}"
  ids="$(awk -v l="${l}" '$1 == l { $1 = ""; sub(/^ /, ""); print; exit }' "${C}/tabs" 2>/dev/null)"
  [[ "${ids}" != fail ]] && printf '%s' "${ids}"
}
binary_run() {
  local s
  [[ "$1" == _pane-gone ]] || { echo "unexpected binary_run $*" >&2; return 2; }
  log "pane_close $2"
  s="$(awk -v p="$2" '$1 == p { print $2; exit }' "${C}/herdr" 2>/dev/null)"
  echo "${s:-closed}"
  [[ "${s}" != open ]]
}
close_tabs() { log "close_tabs $1 ${2:--} all=${CLOSE_ALL:-}"; }
close_tab() { log "close_tab ${1##*/} $2 ${3:--} all=${CLOSE_ALL:-}"; rm -f "$1"; echo "closed ${1##*/}"; }
pane_closed() { log "pane_closed $1 $2 ${3:--}"; }
archive_session() { log "archive $1"; }

# tree — each folder and file under .swarm/state and .swarm/zdotdir, a file's lines indented.
tree() {
  local p
  (cd "${W}/.swarm" && find state zdotdir 2>/dev/null | sort) | while read -r p; do
    echo "${p}"
    [[ ! -f "${W}/.swarm/${p}" ]] || sed 's/^/  /' "${W}/.swarm/${p}"
  done
}

for C in "${here}"/*/; do
  C="${C%/}"
  W="${tmp}/w"; rm -rf "${W}"; mkdir -p "${W}/.swarm/state" "${W}/board/stories"
  for d in state briefs zdotdir; do [[ ! -d "${C}/${d}" ]] || cp -R "${C}/${d}" "${W}/.swarm/"; done
  [[ ! -d "${C}/stories" ]] || cp -R "${C}/stories" "${W}/board/"
  : > "${W}/calls"
  read -r fn a b c d < "${C}/run"
  (
    PROJECT_DIR="${W}"; STATE_DIR="${W}/.swarm/state"; BOARD="${W}/board"
    CLOSE_KEEP_READ=""; CLOSE_READ=""; CLOSE_PANE_KEPT=""; CLOSE_REFUSED=""; CLOSE_ALL=""
    rc=0
    case "${fn}" in
      shut) [[ "${b:-}" != all ]] || CLOSE_ALL=1; shut_agent "${a}" || rc=$? ;;
      close_panes) [[ "${b:-}" != all ]] || CLOSE_ALL=1; close_panes "${a}" || rc=$? ;;
      close_pane) [[ "${c:-}" != - ]] || c=""; close_pane "${a}" "${b}" "${c:+${W}/.swarm/state/${c}}" "${d:-}" || rc=$? ;;
    esac
    if [[ -n "${CLOSE_REFUSED}" ]]; then rc=4; elif [[ -n "${CLOSE_PANE_KEPT}" ]]; then rc=3; fi
    echo "${rc}" > "${W}/exit"
  ) > "${W}/out" 2> "${W}/err"
  {
    echo "exit $(cat "${W}/exit")"
    echo "--- out"; cat "${W}/out"
    echo "--- err"; sed "s#${W}#<project>#g" "${W}/err"
    echo "--- calls"; cat "${W}/calls"
    echo "--- tree"; tree
  } > "${C}/want"
done
