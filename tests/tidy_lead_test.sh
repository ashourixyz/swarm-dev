#!/usr/bin/env bash
# tidy_lead_test.sh — plain swarm.sh tidy lists what runs under a superseded lead's process, over real
# processes and the real ps: a stand-in root with argv[0] claude, a real swarm.sh wait --lead under it (in
# wait_lead_fixture.sh's project, in the shape swarm.sh gives it), and a decoy whose command line reads
# swarm.sh merge <url>, with a child. The wait --lead and everything under it are targets, and the decoy and
# its child are kept as a running merge. With the current lead's row naming the root's parent, the root is
# shared and nothing is listed. Plain tidy stops none of them. swarm.sh tidy --stop-old-lead stops none under
# the shared root either, and then, with the root not shared, ends the wait --lead and nothing else.
# gh, herdr and the wait's ps are stubs on PATH (wait_lead_fixture.sh); tidy gets the real ps.
# shellcheck disable=SC2034,SC2153,SC2154 # wait_lead_fixture.sh runs SWARM, uses lpid and tpid, and sets fails and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
lpid=""; tpid=""
trap 'stop_groups "${ROOT}/groups"; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=wait_lead_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/wait_lead_fixture.sh"

# tidy's own PATH: a herdr with no agent and no pane, and the machine's ps, since the fixture's drops
# every swarm.sh merge line.
mkdir -p "${ROOT}/tidy-bin" "${P}/.swarm/lead"
cat > "${ROOT}/tidy-bin/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
  *) echo "stub: unexpected herdr $*" >&2; exit 1 ;;
esac
STUB
chmod +x "${ROOT}/tidy-bin/herdr"
# tidy [args] — swarm.sh tidy in the project, its output in tidy.out.
tidy() {
  (cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_PANE_ID=w:me PATH="${ROOT}/tidy-bin:${PATH}" bash "${SWARM}" tidy "$@" > "${ROOT}/tidy.out" 2>&1)
}
# listed — tidy's last section, or all that --stop-old-lead prints, from its heading on.
listed() { sed -n '/^superseded leads/,$p' "${ROOT}/tidy.out"; }

# all_run <pid>... — every one of them runs. One kill -0 of them all is true when any one does.
all_run() { local p; for p in "$@"; do kill -0 "${p}" 2>/dev/null || return 1; done; }

# The root is bash run as claude; the decoy is bash run as swarm.sh, its script a file named merge.
fresh "merge = human"
mkdir -p "${P}/.swarm/lead" # fresh removed it
mkdir "${ROOT}/decoy"
printf 'echo $$ > "%s/decoy.pid"\nsleep 600 &\necho $! > "%s/decoy-child.pid"\nwait\n' "${ROOT}" "${ROOT}" > "${ROOT}/decoy/merge"
cat > "${ROOT}/root.sh" <<ROOTSH
(cd "${ROOT}/decoy" && exec -a swarm.sh bash merge https://github.com/o/r/pull/7) &
cd "${P}" || exit 1
env -u SWARM_PROJECT PATH="${ROOT}/bin:\${PATH}" HERDR_ENV=1 HERDR_PANE_ID=w:me SWARM_LEAD_POLL=1 \\
  bash "${SWARM}" wait --lead 600000 > "${ROOT}/out" 2>&1 &
echo \$! > "${ROOT}/wait.pid"
wait
ROOTSH
before="$(seen_id)"
(in_new_group bash -c "exec -a claude bash '${ROOT}/root.sh'") &
root=$!; group_record "${root}" "${ROOT}/groups"
must "the wait --lead read the board once" first_read "${before}"
for ((i = 0; i < 100; i++)); do [[ ! -s "${ROOT}/decoy-child.pid" ]] || break; sleep 0.1; done
wait_pid="$(cat "${ROOT}/wait.pid")"; decoy="$(cat "${ROOT}/decoy.pid")"; decoy_child="$(cat "${ROOT}/decoy-child.pid")"

# The current lead's row names a live process beside the root, not over it: a sleep of this test's.
sleep 600 &
lead_pid=$!
start_of() { ps -o lstart= -p "$1" | sed 's/^ *//; s/ *$//'; }
# leads <pid> — the lead file: session old-lead ran as the root, and session new-lead, as <pid>, took over.
leads() {
  { printf 'claim\told-lead\t%s\t%s\t2026-12-26T10:00:00Z\n' "${root}" "$(start_of "${root}")"
    printf 'claim\tnew-lead\t%s\t%s\t2026-12-26T11:00:00Z\n' "$1" "$(start_of "$1")"; } > "${P}/.swarm/lead/leads.tsv"
}

leads "${lead_pid}"
check "the root's command line is a claude's" grep -q '^claude ' <<< "$(ps -o command= -p "${root}")"
check "the wait --lead runs as swarm.sh wait --lead under the root" \
  test "$(ps -o ppid= -p "${wait_pid}" | tr -d ' ') $(ps -ww -o command= -p "${wait_pid}")" = "${root} swarm.sh wait --lead 600000"
check "plain tidy exits 0" tidy
check "it names the superseded session and its root" grep -qxF "  session old-lead, pid ${root}:" <<< "$(listed)"
check "it lists the wait --lead as a target" grep -qxF "    target  ${wait_pid}  wait --lead" <<< "$(listed)"
check "it keeps the decoy as a running merge" grep -qxF "    keep    ${decoy}  merge  a running merge" <<< "$(listed)"
check "it keeps the decoy's child as part of the merge" grep -qxF "    keep    ${decoy_child}  merge  a running merge" <<< "$(listed)"
check "every target is the wait --lead's or under it" test -z "$(awk '$1 == "target" && $3 " " $4 != "wait --lead"' <<< "$(listed)")"
check "it never lists the root itself" test -z "$(awk -v r="${root}" '$2 == r && ($1 == "target" || $1 == "keep")' <<< "$(listed)")"
check "no line holds a command line" test -z "$(grep -E 'swarm\.sh|600000|github\.com' <<< "$(listed)")"

leads "$$"
check "plain tidy exits 0 with the current lead over the root" tidy
check "a root under the current lead's process is shared, and nothing under it is listed" test "$(listed | sed 1d)" = \
  "  session old-lead, pid ${root}: shared, so nothing under it is listed (the current lead runs under it or over it)"
check "tidy stopped none of them" all_run "${root}" "${wait_pid}" "${decoy}" "${decoy_child}"

# ended <pid> — wait until no process has the pid; false when 10 s pass first. A run reads the board or gh
# to the end of its step before it takes the TERM, so it may outlive tidy's own 2 s.
ended() {
  local i
  for ((i = 0; i < 100; i++)); do kill -0 "$1" 2>/dev/null || return 0; sleep 0.1; done
  return 1
}
check "tidy --stop-old-lead exits 0 with the current lead over the root" tidy --stop-old-lead
check "it says the root is shared, and names nothing under it" test "$(listed | sed 1d)" = \
  "  session old-lead, pid ${root}: shared, so nothing under it is listed (the current lead runs under it or over it)"
check "it stops nothing under a shared root" all_run "${root}" "${wait_pid}" "${decoy}" "${decoy_child}"
leads "${lead_pid}"
check "tidy --stop-old-lead exits 0" tidy --stop-old-lead
check "it says it sent the wait --lead TERM" grep -qE "^    target  ${wait_pid}  wait --lead  sent TERM(, still running)?$" <<< "$(listed)"
check "the wait --lead ended" ended "${wait_pid}"
check "it ended by TERM" grep -qxF "wait-failed: exit 143, exit: swarm.sh wait --lead" "${ROOT}/out"
check "it names the decoy as kept" grep -qxF "    keep    ${decoy}  merge  a running merge" <<< "$(listed)"
check "the root, the merge decoy, its child and the current lead still run" all_run "${root}" "${decoy}" "${decoy_child}" "${lead_pid}"
check "no line of it holds a command line" test -z "$(grep -E 'swarm\.sh|600000|github\.com' <<< "$(listed)")"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; cat "${ROOT}/tidy.out"; exit 1; }
echo "all passed"
