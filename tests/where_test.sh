#!/usr/bin/env bash
# where_test.sh — swarm.sh where <agent> prints this project's agent's pane, its workspace's label and
# its tab's label. Two projects under one herdr (a stub on PATH, its lists in ${ROOT}/herdr.json) each
# have an agent called s1; herdr lists b's first, so a where that read any project's agent would give
# a's s1 b's labels. An agent herdr lists only in the other project's panes, or not at all, exits 1,
# having read no list but the agent list. A workspace label herdr gives none of, or a workspace list it
# cannot give, prints -; a tab with no label, or no tab list, prints the name swarm-dev gave the tab (its
# record's) with the tab's id, `t1 (w1:t2)`, as status does, so it never reads as herdr's label;
# with no tab id from herdr, the record's name alone; all still with the pane.
# A herdr that never answers one list is cut after SWARM_WHERE_HERDR_WAIT seconds: a hung agent list
# fails as a failed one does, and a hung tab list reads as a failed one does, both within 3 s. A cut
# agent list's wrapper child, which holds the list open, is killed with it.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

mkdir -p "${ROOT}/bin"
# A file ${ROOT}/hang-<list> (hang-agent, hang-tab) makes that list a herdr that never answers: the
# stub writes the time in ms to hang-<list>.at and execs a 37 s sleep, which only where's bound on the
# read can cut short. A file ${ROOT}/child-<list> makes it a wrapper that starts the sleep as its child,
# writes the child's pid to child-<list>.pid and waits for it, so the child holds the list's output.
cat > "${ROOT}/bin/herdr" <<EOF
#!/bin/sh
if [ -e "${ROOT}/child-\$1" ]; then
  sleep 37 &
  echo "\$!" > "${ROOT}/child-\$1.pid"
  wait
fi
if [ -e "${ROOT}/hang-\$1" ]; then
  perl -MTime::HiRes -e 'printf "%d\\n", Time::HiRes::time() * 1000' > "${ROOT}/hang-\$1.at"
  exec sleep 37
fi
exec python3 "${ROOT}/bin/herdr.py" "\$@"
EOF
cat > "${ROOT}/bin/herdr.py" <<'EOF'
import json, os, sys
H = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
s = json.load(open(os.path.join(H, "herdr.json")))
cmd = " ".join(sys.argv[1:3])
with open(os.path.join(H, "herdr.log"), "a") as log: log.write(cmd + "\n")
# A file ${ROOT}/fail-<list> (fail-workspace, fail-tab) makes that list fail.
if os.path.exists(os.path.join(H, "fail-" + sys.argv[1])): sys.exit(1)
if cmd == "agent list": print(json.dumps({"result": {"agents": s["agents"]}}))
elif cmd == "workspace list": print(json.dumps({"result": {"workspaces": s["workspaces"]}}))
elif cmd == "tab list": print(json.dumps({"result": {"tabs": s["tabs"]}}))
else: sys.exit(1)
EOF
chmod +x "${ROOT}/bin/herdr"
export PATH="${ROOT}/bin:${PATH}"

cat > "${ROOT}/herdr.json" <<'EOF'
{"workspaces": [{"workspace_id": "w1", "label": "a · e1"}, {"workspace_id": "w2", "label": "b · e2"}],
 "tabs": [{"tab_id": "w1:t1", "workspace_id": "w1", "label": "e1"}, {"tab_id": "w1:t2", "workspace_id": "w1", "label": ""}, {"tab_id": "w2:t1", "workspace_id": "w2", "label": "e2-2"}],
 "agents": [{"name": "s1", "pane_id": "w2:p1", "tab_id": "w2:t1", "workspace_id": "w2"},
            {"name": "s2", "pane_id": "w2:p2", "tab_id": "w2:t1", "workspace_id": "w2"},
            {"name": "s1", "pane_id": "w1:p1", "tab_id": "w1:t1", "workspace_id": "w1"},
            {"name": "conduct-e1", "pane_id": "w1:p2", "tab_id": "w1:t1", "workspace_id": "w1"},
            {"name": "s3", "pane_id": "w1:p3", "tab_id": "w1:t2", "workspace_id": "w1"},
            {"name": "s4", "pane_id": "w1:p4", "workspace_id": "w1"}]}
EOF

# project <dir> <tab-record lines> — a swarm project whose tab record names the panes it opened.
project() {
  mkdir -p "$1/.claude/swarm" "$1/docs/stories" "$1/docs/epics" "$1/.swarm/state"
  : > "$1/.claude/swarm/config"
  printf '%s\n' "$2" > "$1/.swarm/state/t1"
}
A="${ROOT}/a"; B="${ROOT}/b"
project "${A}" $'w1:p1 s1\nw1:p2 conduct-e1\nw1:p3 s3\nw1:p4 s4'
project "${B}" $'w2:p1 s1\nw2:p2 s2'

# where_in <project> <agent> — where's stdout, then its exit code on the last line.
where_in() { (cd "$1" || exit 1; rc=0; bash "${SWARM}" where "$2" 2>&1 || rc=$?; echo "${rc}"); }

check "a's s1: a's pane, workspace and tab" $'s1: pane w1:p1, workspace a · e1, tab e1\n0' "$(where_in "${A}" s1)"
check "b's s1: b's pane, workspace and tab" $'s1: pane w2:p1, workspace b · e2, tab e2-2\n0' "$(where_in "${B}" s1)"
check "a conductor, by conduct-<epic>" $'conduct-e1: pane w1:p2, workspace a · e1, tab e1\n0' "$(where_in "${A}" conduct-e1)"
check "an agent only in the other project's panes exits 1" \
  $'swarm: where: herdr lists no agent called s2 in this project\'s panes\n1' "$(where_in "${A}" s2)"
check "an agent herdr does not list exits 1" \
  $'swarm: where: herdr lists no agent called s9 in this project\'s panes\n1' "$(where_in "${B}" s9)"
: > "${ROOT}/herdr.log"; where_in "${B}" s9 > /dev/null
check "an unknown agent reads only herdr's agent list" "agent list" "$(cat "${ROOT}/herdr.log")"
check "a tab with no label prints the name swarm-dev gave it (its record's) with its id, with the pane" $'s3: pane w1:p3, workspace a · e1, tab t1 (w1:t2)\n0' "$(where_in "${A}" s3)"
check "a tab herdr gives no id for prints its record's name alone, with the pane" $'s4: pane w1:p4, workspace a · e1, tab t1\n0' "$(where_in "${A}" s4)"
touch "${ROOT}/fail-workspace"
check "a workspace list herdr cannot give prints -, with the pane" $'s1: pane w1:p1, workspace -, tab e1\n0' "$(where_in "${A}" s1)"
rm "${ROOT}/fail-workspace"; touch "${ROOT}/fail-tab"
check "a tab list herdr cannot give prints the tab's record name with its id, with the pane" $'s1: pane w1:p1, workspace a · e1, tab t1 (w1:t1)\n0' "$(where_in "${A}" s1)"
rm "${ROOT}/fail-tab"

# hung_where <project> <agent> <list> — where_in under SWARM_WHERE_HERDR_WAIT=1 with herdr's <list>
# hung, then `in time` on the last line when where returned under 3 s after the hung read started, or
# how long it took. The clock starts at the read, not at swarm.sh's start, which a loaded machine slows.
hung_where() {
  local out ms
  touch "${ROOT}/hang-$3"; rm -f "${ROOT}/hang-$3.at"
  out="$(SWARM_WHERE_HERDR_WAIT=1 where_in "$1" "$2")"
  ms="$(perl -MTime::HiRes -e 'printf "%d\n", Time::HiRes::time() * 1000')"
  rm "${ROOT}/hang-$3"
  if [[ ! -s "${ROOT}/hang-$3.at" ]]; then printf '%s\nthe %s list was never read\n' "${out}" "$3"
  elif ((ms - $(cat "${ROOT}/hang-$3.at") < 3000)); then printf '%s\nin time\n' "${out}"
  else printf '%s\ntook %s ms after the read\n' "${out}" "$((ms - $(cat "${ROOT}/hang-$3.at")))"; fi
}
check "a hung agent list fails as a failed one does, within 3 s" \
  $'swarm: where: herdr gave no agent list\n1\nin time' "$(hung_where "${A}" s1 agent)"
check "a hung tab list prints the tab's record name with its id, as a failed one does, within 3 s" \
  $'s1: pane w1:p1, workspace a · e1, tab t1 (w1:t1)\n0\nin time' "$(hung_where "${A}" s1 tab)"
# A cut agent list kills what herdr started too, as bash's within did: a wrapper's child that holds the
# list open is gone once where returns, so it neither holds where nor runs on after it.
touch "${ROOT}/child-agent"; rm -f "${ROOT}/child-agent.pid"
out="$(SWARM_WHERE_HERDR_WAIT=1 where_in "${A}" s1)"
rm "${ROOT}/child-agent"
child="$(cat "${ROOT}/child-agent.pid" 2>/dev/null || true)"
if [[ -z "${child}" ]]; then left="the agent list was never read"
elif ps -p "${child}" > /dev/null 2>&1; then left="its child ${child} still runs"; kill "${child}" 2>/dev/null || true
else left="its child is gone"; fi
check "a cut agent list's wrapper child is killed with it" $'swarm: where: herdr gave no agent list\n1\nits child is gone' \
  "$(printf '%s\n%s' "${out}" "${left}")"
check "where logs nothing (read-only)" "no log" "$([[ -s "${A}/.swarm/events.tsv" ]] && echo logged || echo "no log")"

if [[ ${fails} -eq 0 ]]; then echo "all passed"; else echo "${fails} failed"; exit 1; fi
