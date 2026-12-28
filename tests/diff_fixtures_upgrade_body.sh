# shellcheck shell=bash
# diff_fixtures_upgrade_body.sh — tests/diff_run.sh's body fixtures for the Go upgrade entry
# (cmd/swarm/upgrade.go): each runs the tree's binary `upgrade e` straight, with the SWARMDEV_ frame set
# here, never through swarm.sh, whose own start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check), so
# tests/nopy_list.txt can bar python3, awk, sed, perl and curl for it.
# The project is tests/upgrade_fixture.sh's: epic e, its conductor conduct-e and builders b1 and b2 in
# panes w:c, w:b1 and w:b2, all idle on 0.21.0, and the gh answers for what changed from 0.21.0.
# Its claude and gh stubs start no barred program. Its herdr stub starts awk for agent list and python3
# for process-info, so it is replaced with one of sh alone that prints those answers, made in the build.
# The stubs go first on the command's own PATH, past diff_run.sh's shims, so no call goes through them.
# SWARMDEV_HOME is a stub plugin root: its plugin.json is the tree's, and its bin/swarm.sh runs the binary
# for the two forms the entry starts through swarm.sh, the guard of each process group (_upgrade-guard)
# and the detached worker (upgrade). For the worker it execs the binary under the name swarm.sh, as the
# tree's own swarm.sh does, so the pid the starter waits for is a process whose command line holds
# swarm.sh upgrade. On a tree whose swarm.sh still has EXEC_PORTED it runs the binary as a child, as that
# tree's upgrade writes its parent's pid in the lock.
# The project lives in a folder of its own outside the fixture root, so no stream holds it.
# upb_script's body.sh runs the entry, checks its exit, its lines, herdr's log and the version files with
# bash's own tests, removes that folder, and prints the fixture's FX_EXPECT line only when every check held.
# A tree with no cmd/swarm/upgrade.go, such as one from before the entry, prints the FX_EXPECT line alone.
# So both trees match, and the run shows only whether the head's entry starts a program it must not.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says what
# a fixture sets.
# shellcheck disable=SC2034,SC2154 # diff_run.sh reads the FX_ settings; upgrade_fixture.sh sets P, NEW and the rest

UPB_FIXTURE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/upgrade_fixture.sh"

# upb_world — upgrade_fixture.sh's project under H, a new folder outside ROOT, with upgrade_test.sh's gh
# answers (a release of the tree's version, and one 0.21.0 already had), the sh herdr stub, and the stub
# plugin root at ${H}/home.
upb_world() {
  local f p worker REPO="${TREE}" SWARM="${TREE}/bin/swarm.sh"
  H="$(mktemp -d)" && H="$(cd "${H}" && pwd -P)"
  export CLAUDE_CONFIG_DIR="${H}/claude-config" CLAUDE_PROJECTS_DIR="${H}/claude-config/projects"
  # shellcheck source=tests/upgrade_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
  . "${UPB_FIXTURE}" > /dev/null
  printf '[{"name":"v%s","commit":{"sha":"tnew"}},{"name":"v0.21.0","commit":{"sha":"told"}}]\n' "${NEW}" > "${H}/gh/tags"
  printf '%s\n' '[{"html_url": "https://github.com/o/r/pull/9", "merge_commit_sha": "tnew", "body": "Release.\n\n## What every project gets on upgrade\n\n- upgrade prints what changed\n\n## Docs\n\nnone\n"}]' > "${H}/gh/pulls-tnew"
  # herdr's answers, as upgrade_fixture.sh's stub prints them.
  awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
       { printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"idle\"%s}", (NR > 1 ? "," : ""), $1, $2, ($3 == "-" ? "" : ",\"agent_session\":{\"value\":\"" $3 "\"}") }
       END { print "]}}" }' "${H}/agents" > "${H}/list.json"
  for f in "${H}"/argv-*; do
    p="${f##*/argv-}"
    python3 -c 'import json, sys; print(json.dumps({"result": {"process_info": {"foreground_processes": [{"argv": open(sys.argv[1]).read().splitlines(), "cwd": sys.argv[2]}]}}}))' "${f}" "${H}/wt ${p}" > "${H}/pi-${p}.json"
  done
  { printf '#!/bin/sh\nH="%s"\n' "${H}"
    cat <<'STUB'
[ "$1" = --version ] && { echo "herdr 0.9.5"; exit 0; }
ln=""; for a in "$@"; do ln="$ln$a "; done; printf '%s\n' "$ln" >> "$H/herdr.log"
case "$1 $2" in
  "agent list") while IFS= read -r l || [ -n "$l" ]; do printf '%s\n' "$l"; done < "$H/list.json" ;;
  "agent wait") echo '{"result":{"agent":{"agent_status":"idle"}}}' ;;
  "pane process-info") p="$4"
                       if [ -e "$H/exited-$p" ]; then echo '{"result":{"process_info":{"foreground_processes":[{"argv":["zsh"]}]}}}'
                       else while IFS= read -r l || [ -n "$l" ]; do printf '%s\n' "$l"; done < "$H/pi-$p.json"; fi ;;
  "pane send-keys") p="$3"; n=0; shift 3; for k in "$@"; do [ "$k" = ctrl+c ] && n=$((n + 1)); done
                    [ "$n" -lt 2 ] || : > "$H/exited-$p" ;;
  "agent start") read -r -t 1 _ 2>/dev/null || true
                 shift 2; while [ "$1" != --pane ]; do shift; done; [ ! -e "$H/exited-$2" ] || rm "$H/exited-$2" ;;
  "agent prompt") case "$4" in *"Write a handover to "*) f="${4#*Write a handover to }"; echo "PRs and rounds" > "${f%%: each open PR*}" ;; esac
                  echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
esac
exit 0
STUB
  } > "${H}/bin/herdr"
  mkdir -p "${H}/home/bin" "${H}/home/.claude-plugin" "${H}/home-dir"
  cp "${TREE}/.claude-plugin/plugin.json" "${H}/home/.claude-plugin/plugin.json"
  # shellcheck disable=SC2016 # the stub's own bash expands these
  worker='exec -a swarm.sh "${UPB_BIN}" "$@"'
  # shellcheck disable=SC2016
  ! grep -q '^EXEC_PORTED=' "${SWARM}" || worker='"${UPB_BIN}" "$@"; exit'
  # shellcheck disable=SC2016
  printf '%s\n' '#!/bin/bash' 'case "$1" in' '  _upgrade-guard) exec "${UPB_BIN}" "$@" ;;' "  upgrade) ${worker} ;;" 'esac' \
    'printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1' > "${H}/home/bin/swarm.sh"
  chmod +x "${H}/home/bin/swarm.sh"
}

# upb_frame — FX_ENV: the frame the tree's swarm.sh hands the binary in the project, read in the build
# through a stand-in binary that passes every other call to the real one and for _upgrade-status, upgrade's
# own entry, writes its environment and exits; then SWARMDEV_HOME the stub plugin root, the variables
# upgrade_fixture.sh's runs set but PATH (body.sh puts the stubs first), the bounds its upgrade() sets,
# and HOME, CLAUDE_CONFIG_DIR and TMPDIR under H.
upb_frame() {
  local line v
  # shellcheck disable=SC2016 # the stand-in expands $1 and $@
  printf '#!/bin/sh\n[ "$1" = _upgrade-status ] || exec %q "$@"\nenv > %q\n' "$1" "${ROOT}/frame.env" > "${ROOT}/frame-dump"
  chmod +x "${ROOT}/frame-dump"
  (cd "${P}" && env -u SWARM_GH_CACHE "${ENVV[@]}" SWARMDEV_BIN="${ROOT}/frame-dump" bash "${TREE}/bin/swarm.sh" _upgrade-status > /dev/null)
  FX_ENV=("SWARMDEV_HOME=${H}/home" "HOME=${H}/home-dir" "CLAUDE_CONFIG_DIR=${CLAUDE_CONFIG_DIR}"
    SWARM_UPGRADE_GRACE_MS=200 SWARM_UPGRADE_WAIT_MS=60000 SWARM_UPGRADE_STOP_MS=600000)
  for v in "${ENVV[@]}"; do case "${v}" in PATH=*) ;; *) FX_ENV+=("${v}") ;; esac; done
  while IFS= read -r line; do
    case "${line}" in SWARMDEV_BIN=*|SWARMDEV_HOME=*) ;; SWARMDEV_*) FX_ENV+=("${line}") ;; esac
  done < "${ROOT}/frame.env"
}

# upb_script — ${ROOT}/body.sh <binary> <mode> <H> <version> <expect>: run the entry on H's project in
# <mode> (fg, closed or detached), check it, remove H, and print <expect> when every check held.
upb_script() {
  cat > "${ROOT}/body.sh" <<'BODY'
bin="$1" mode="$2" H="$3" new="$4" expect="$5"
P="${H}/my proj" out="${H}/out" err="${H}/err" log="${H}/herdr.log" rc=0 why=""
PATH="${H}/bin:${PATH}"; export UPB_BIN="${bin}"
# count <file> <pattern> — how many of <file>'s lines match the glob <pattern>.
count() { local n=0 l; while IFS= read -r l || [[ -n "${l}" ]]; do [[ "${l}" != $2 ]] || n=$((n + 1)); done < "$1"; echo "${n}"; }
# last <file> — its last line.
last() { local l x=""; while IFS= read -r l || [[ -n "${l}" ]]; do x="${l}"; done < "$1"; printf '%s\n' "${x}"; }
# first <file> <pattern>... — the first of the patterns that a line of <file> matches, by line.
first() { local l p f="$1"; shift; while IFS= read -r l; do for p in "$@"; do [[ "${l}" != ${p} ]] || { echo "${p}"; return; }; done; done < "${f}"; }
no() { why+="${why:+; }$*"; }
# moved <name> <pane> — one ctrl+c pair to <pane>, one start of <name>, and <name> on the new version.
moved() {
  [[ "$(count "${log}" "pane send-keys $2 ctrl+c ctrl+c *")" == 1 ]] || no "$1: not one ctrl+c pair to $2"
  [[ "$(count "${log}" "agent start $1 *")" == 1 ]] || no "$1: not one start"
  [[ "$(< "${P}/.swarm/versions/$1")" == "${new}" ]] || no "$1: not on ${new}"
}
# block <file> — the what-changed block comes before the will move: line, which names all three.
block() {
  [[ "$(first "$1" "What changed from 0.21.0 to ${new}:" "will move: *")" == "What changed from 0.21.0 to ${new}:" ]] || no "no what-changed block before will move:"
  [[ "$(count "$1" "will move: conduct-e b1 b2")" == 1 ]] || no "not one will move: conduct-e b1 b2"
}
cd "${P}" || exit 1
case "${mode}" in
  fg)
    "${bin}" upgrade e --foreground > "${out}" 2> "${err}" || rc=$?
    [[ ${rc} -eq 0 ]] || no "exit ${rc}"
    block "${out}"
    [[ "$(count "${log}" "agent prompt w:c *Write a handover to *")" == 1 ]] || no "not one handover ask"
    moved conduct-e w:c; moved b1 w:b1; moved b2 w:b2
    [[ "$(last "${out}")" == "upgrade done: 3 moved, 0 left (exit 0)" ]] || no "no tally of 3 moved" ;;
  closed)
    "${bin}" upgrade e --foreground > "${out}" 2> "${err}" || rc=$?
    [[ ${rc} -eq 0 ]] || no "exit ${rc}"
    [[ "$(count "${out}" "skipped (closed): b1")" == 1 ]] || no "b1 not skipped as closed once"
    [[ "$(count "${log}" "pane send-keys w:b1 *")$(count "${log}" "agent start b1 *")" == 00 ]] || no "b1 was sent a key or started"
    [[ "$(< "${P}/.swarm/versions/b1")" == 0.21.0 ]] || no "b1 not left on 0.21.0"
    moved conduct-e w:c; moved b2 w:b2
    [[ "$(last "${out}")" == "upgrade done: 2 moved, 0 left (exit 0)" ]] || no "no tally of 2 moved" ;;
  detached)
    "${bin}" upgrade e > "${out}" 2> "${err}" || rc=$?
    [[ ${rc} -eq 0 ]] || no "the starter's exit ${rc}"
    ulog="${P}/.swarm/upgrade-${new}.log" pid=""
    while IFS= read -r l; do
      [[ "${l}" != "swarm.sh upgrade runs detached until every agent is moved: pid "*", log ${ulog}" ]] || { pid="${l#*: pid }"; pid="${pid%%,*}"; }
    done < "${out}"
    [[ -n "${pid}" ]] || no "no detached line naming the worker's pid and ${ulog}"
    block "${out}"
    for _ in {1..600}; do [[ -n "${pid}" ]] && kill -0 "${pid}" 2> /dev/null || break; sleep 0.1; done
    [[ -z "${pid}" ]] || ! kill -0 "${pid}" 2> /dev/null || no "the worker ${pid} still runs a minute on"
    [[ -f "${ulog}" && "$(last "${ulog}")" == "upgrade done: 3 moved, 0 left (exit 0)" ]] || no "the worker's log has no tally of 3 moved"
    [[ "$(count "${log}" "agent prompt w:c *Write a handover to *")" == 1 ]] || no "not one handover ask"
    moved conduct-e w:c; moved b1 w:b1; moved b2 w:b2 ;;
esac
if [[ -n "${why}" ]]; then
  echo "body: upgrade ${mode}: ${why}" >&2; cat "${out}" "${err}" ${ulog:+"${ulog}"} >&2; rm -rf "${H}"; exit 1
fi
rm -rf "${H}"
printf '%s\n' "${expect}"
BODY
}

# upb_body <mode> <expect> — the body's command: the world, then upgrade in <mode> through body.sh on the
# tree's binary, or with no upgrade entry in the tree the FX_EXPECT line alone.
upb_body() {
  FX_CALLS=(); FX_EXPECT="$2"
  if [[ ! -f "${TREE}/cmd/swarm/upgrade.go" ]]; then FX_CMD=(printf '%s\n' "${FX_EXPECT}"); return 0; fi
  local bin
  bin="$(reader_plugin_bin)"
  upb_world
  [[ "$1" != closed ]] || echo '[{"sessionId":"sc","status":"idle"},{"sessionId":"s2","status":"idle"}]' > "${H}/claude.json"
  upb_frame "${bin}"
  upb_script
  FX_CWD="${P}"
  FX_CMD=(bash "${ROOT}/body.sh" "${bin}" "$1" "${H}" "${NEW}" "${FX_EXPECT}")
}
# The conductor and both builders moved: one handover, one ctrl+c pair and one start each.
fx_upgrade_body() { upb_body fg "upgrade body: conduct-e b1 b2 moved"; }
# b1's Claude session is gone: it is skipped as closed, and the other two are moved.
fx_upgrade_closed_body() { upb_body closed "upgrade closed body: b1 skipped as closed, conduct-e b2 moved"; }
# No --foreground: the starter's detached line, what changed and its will move: line, then the worker,
# waited for by its pid, moves all three, and its log ends on the tally.
fx_upgrade_detached_body() { upb_body detached "upgrade detached body: conduct-e b1 b2 moved by the worker"; }
