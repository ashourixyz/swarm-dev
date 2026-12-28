#!/usr/bin/env bash
# herdr_big_lists_test.sh — a herdr pane list past the limit execve puts on one argument or variable
# still reaches every reader: tidy, status, swarms and the lead's workspace label (which the binary
# checks before every command) all finish. Linux refuses one argument or variable past 131,072 bytes (MAX_ARG_STRLEN),
# so the list is 300,000 bytes there; macOS refuses them all together past ARG_MAX, so the list is past
# ARG_MAX elsewhere. A site that passes a list as an argument or a variable again fails with "Argument
# list too long", and its check goes red. herdr, gh and claude are stubs on PATH.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SWARM="${HERE}/../bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
# A Unix socket path has a short limit (104 bytes on macOS), so herdr's stand-in socket gets a short dir.
sock_dir="$(mktemp -d /tmp/swarm-bl.XXXXXX)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${ROOT}" "${sock_dir}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
fails=0
check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

want=300000
[[ "$(uname -s)" == Linux ]] || want=$(($(getconf ARG_MAX) + 1))

# The project: the lead's pane w1:p1, sa's pane w1:p2 (an idle agent) and sb's w1:p3 (no agent), all
# in workspace w1. Workspace w2 is labelled swarm-lead · proj, with a pane in the project, so swarms
# lists it; w1's label is the lead's to give. Workspace w9 holds the filler panes, in no project.
P="${ROOT}/proj"
mkdir -p "${P}/.claude/swarm" "${P}/.swarm/state" "${P}/docs/stories" "${ROOT}/bin" "${ROOT}/projects" "${ROOT}/tmp"
: > "${P}/.claude/swarm/config"; : > "${P}/docs/stories/README.md"
git -C "${P}" init -q
printf 'w1:p1 lead\nw1:p2 sa\nw1:p3 sb\n' > "${P}/.swarm/state/t"
P="${P}" WANT="${want}" python3 -I - "${ROOT}" <<'PYEOF'
import json, os, sys
r, p, want = sys.argv[1], os.environ["P"], int(os.environ["WANT"])
def pane(i, ws, cwd): return {"pane_id": i, "workspace_id": ws, "tab_id": ws + ":t1", "cwd": cwd}
panes = [pane("w1:p1", "w1", p), pane("w1:p2", "w1", p), pane("w1:p3", "w1", p), pane("w2:p1", "w2", p)]
n = 0
while len(json.dumps({"result": {"panes": panes}})) < want:
    panes.append(pane("w9:p%d" % n, "w9", "/nowhere/filler/%d" % n)); n += 1
json.dump({"result": {"panes": panes}}, open(os.path.join(r, "panes.json"), "w"))
json.dump({"result": {"agents": [{"pane_id": "w1:p2", "name": "sa", "agent_status": "idle", "cwd": p}]}},
          open(os.path.join(r, "agents.json"), "w"))
json.dump({"result": {"workspaces": [{"workspace_id": "w1", "label": "scratch"},
                                     {"workspace_id": "w2", "label": "swarm-lead · proj"},
                                     {"workspace_id": "w9", "label": "filler"}]}},
          open(os.path.join(r, "workspaces.json"), "w"), ensure_ascii=False)
PYEOF
printf '#!/bin/sh\nI="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'STUB'
case "$1 $2" in
  "agent list") cat "$I/agents.json" ;;
  "pane list") cat "$I/panes.json" ;;
  "workspace list") cat "$I/workspaces.json" ;;
  "tab list") echo '{"result":{"tabs":[]}}' ;;
  "agent read") echo 'Working on it.' ;;
  "workspace rename"|"tab rename") echo "$*" >> "$I/renames" ;;
  *) exit 1 ;;
esac
STUB
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/gh"
cp "${HERE}/claude_stub.sh" "${ROOT}/bin/claude"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh" "${ROOT}/bin/claude"
export PATH="${ROOT}/bin:${PATH}" TMPDIR="${ROOT}/tmp"
size="$(wc -c < "${ROOT}/panes.json" | tr -d ' ')"
check "herdr's pane list is ${size} bytes, at least ${want}" test "${size}" -ge "${want}"

# run <command>... — swarm.sh in the project from the lead's pane, stderr with stdout, never failing.
# Its output is also kept in ${ROOT}/out-<command>, printed when a check fails.
run() { (cd "${P}" || exit 1; HERDR_ENV=1 HERDR_PANE_ID=w1:p1 bash "${SWARM}" "$@" 2>&1 || echo "exit $?") | tee "${ROOT}/out-$1"; }

out="$(run tidy)"
check "tidy reads the big lists and lists sb's empty pane" grep -qF '  sb  empty: no agent started  [t w1:p3]' <<< "${out}"

out="$(run status --all)"   # --all: sa is idle, a row plain status leaves out
check "status reads the big lists and draws sa's Agents row" grep -qE '^  sa +' <<< "${out}"

out="$(run swarms)"
check "swarms reads the big lists and lists proj's lead" grep -qxF "proj  ${P}" <<< "${out}"

# The binary labels the lead's workspace before every command that is not a _ one, from the lead's workspace with herdr's
# socket (a socket file nothing listens on: the stub herdr answers).
SOCK="${sock_dir}/h.sock"
python3 -c 'import socket, sys; socket.socket(socket.AF_UNIX).bind(sys.argv[1])' "${SOCK}"
(cd "${P}" || exit 1; HERDR_ENV=1 HERDR_WORKSPACE_ID=w1 HERDR_TAB_ID=w1:t1 HERDR_SOCKET_PATH="${SOCK}" bash "${SWARM}" policy builder 2>&1 || echo "exit $?") > "${ROOT}/out-lead"
touch "${ROOT}/renames"
check "a lead's command reads the big lists and labels its workspace" grep -qF 'workspace rename w1 swarm-lead' "${ROOT}/renames"

if (( fails > 0 )); then
  for f in "${ROOT}"/out-*; do echo "--- ${f##*/}"; cat "${f}"; done
  echo "${fails} failed"; exit 1
fi
echo "all passed"
