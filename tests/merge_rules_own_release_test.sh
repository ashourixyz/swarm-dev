#!/usr/bin/env bash
# merge_rules_own_release_test.sh — merge_rules_test.sh's cases on --release in the plugin's own repo:
# the marketplace and plugin update, the upgrade it starts in each project herdr runs an agent in, the
# release's files it waits for, and the merge commit on the base the release check read; and the
# merge method when the repo turns squash off. On merge_fixture.sh, as merge_test.sh is.
# shellcheck disable=SC2153,SC2154 # merge_fixture.sh sets URL, rc and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'chmod -R u+rwx "${ROOT}" 2>/dev/null; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
# shellcheck source=merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/merge_fixture.sh"

# origin's default branch is main, tagged v1.2.0, with the retro file a 1.2.0 to 1.3.0 release needs,
# as merge_rules_test.sh's cases have it from --release on (release_origin).
release_origin

# A release of the plugin's own repo (plugin.json's repository), once its tag and published release
# are on the merge commit or after it: the marketplace and the plugin are updated, then the new
# version's upgrade starts once in each swarm project herdr runs an agent in, found by the agent's
# restore wrapper's SWARM_PROJECT (an external board's builder runs in a story repo with no config)
# or else its cwd, and the user is asked to restart the lead in each.
HOME_DIR="$(cd "${REPO}" && pwd)"   # the plugin under test, the old version here
NEW="${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev/swarm-dev/1.3.0/bin/swarm.sh"
mkdir -p "${NEW%/*}" "${ROOT}/proj2/.claude/swarm" "${ROOT}/proj3/.claude/swarm" "${ROOT}/story" "${CLAUDE_CONFIG_DIR}/swarm-dev/resume"
git -C "${ROOT}/proj2" init -q; : > "${ROOT}/proj2/.claude/swarm/config"; : > "${ROOT}/proj3/.claude/swarm/config"; git -C "${ROOT}/story" init -q
printf "env.update(SWARM_PROJECT='%s', SWARM_RESUME='x')\n" "${ROOT}/proj3" > "${CLAUDE_CONFIG_DIR}/swarm-dev/resume/sess-3.py"
# The new version's swarm.sh: logs each call, and "old PATH" when the old version's bin/ or gh-shim is
# on its PATH, with or without a trailing slash; fails in a project holding upgrade.fail; hangs in one
# holding upgrade.hang; starts nothing in one holding upgrade.busy.
# shellcheck disable=SC2016 # expanded when the stubs run
printf '#!/bin/sh\necho "${SWARM_PROJECT} $*" >> "%s"\ncase ":${PATH}:" in *":%s/bin:"*|*":%s/bin/:"*|*":%s/bin/gh-shim:"*|*":%s/bin/gh-shim/:"*) echo "old PATH" >> "%s" ;; esac
[ ! -e "${SWARM_PROJECT}/upgrade.fail" ] || exit 1
[ ! -e "${SWARM_PROJECT}/upgrade.hang" ] || sleep 5
[ ! -e "${SWARM_PROJECT}/upgrade.busy" ] || { echo "swarm.sh upgrade already runs here (pid 9, log x); this one started nothing"; exit 0; }
echo "log ${SWARM_PROJECT}/.swarm/upgrade-1.3.0.log"\n' "${ROOT}/upgrade.log" "${HOME_DIR}" "${HOME_DIR}" "${HOME_DIR}" "${HOME_DIR}" "${ROOT}/upgrade.log" > "${NEW}"
# The release's files, as the release copy's v0.31.8 lists them (gh api
# repos/redscaresu/swarm-dev-release-spike/releases/tags/v0.31.8, read 2026-11-22).
FIVE="SHA256SUMS swarm-darwin-amd64 swarm-darwin-arm64 swarm-linux-amd64 swarm-linux-arm64"
# released [<name>:<state>...] — ${FX}/release a published release in the shape that read gave,
# {"assets":[{"name","state"}...],"draft":false}: these assets, else the five, each uploaded.
released() {
  local a l=""
  [[ $# -gt 0 ]] || for a in ${FIVE}; do set -- "$@" "${a}:uploaded"; done
  for a in "$@"; do l+="${l:+,}{\"name\":\"${a%%:*}\",\"state\":\"${a#*:}\"}"; done
  echo "{\"assets\":[${l}],\"draft\":false}" > "${FX}/release"
}
# released_but <file> [<name>:<state>...] — released with the five but <file>, each uploaded, then these.
released_but() {
  local a l=()
  for a in ${FIVE}; do [[ "${a}" == "$1" ]] || l+=("${a}:uploaded"); done
  shift; released "${l[@]}" "$@"
}
# preref <sha> — prerelease's ref at <sha>, in the shape the copy's read gave (gh api
# repos/redscaresu/swarm-dev-release-spike/git/ref/heads/prerelease, read 2026-11-22).
preref() {
  printf '{"ref":"refs/heads/prerelease","node_id":"REF_x","url":"https://api.github.com/repos/o/r/git/refs/heads/prerelease","object":{"sha":"%s","type":"commit","url":"https://api.github.com/repos/o/r/git/commits/%s"}}' "$1" "$1" > "${FX}/preref"
}
own_release() {
  release_pr; rm -f "${ROOT}/claude.log" "${ROOT}/upgrade.log"; echo "{\"nameWithOwner\":\"${OWN_REPO}\"}" > "${FX}/origin"
  printf '{"object":{"sha":"%s"}}' "${M}" > "${FX}/tagref"; released; preref "${M}"; echo '{"status":"behind"}' > "${FX}/compare.main"
}
upgraded() { paste -sd'|' - < "${ROOT}/upgrade.log" 2>/dev/null; }
cp "${ROOT}/agents" "${ROOT}/agents.keep"
printf 'conduct-e w:c %s\nt w:b %s/docs\nu w:u %s\nv w:v %s\nw w:w %s sess-3\n' "${P}" "${P}" "${ROOT}/proj2" "${ROOT}" "${ROOT}/story" > "${ROOT}/agents"
own_release; merge --release --upgrade "${OWN}"
is "--release of the plugin's repo: exits 0" 0 "${rc}"
is "--release of the plugin's repo: updates the marketplace, then the plugin" "plugin marketplace update swarm-dev|plugin update swarm-dev@swarm-dev" "$(paste -sd'|' - < "${ROOT}/claude.log")"
is "--release of the plugin's repo: the new version's upgrade, once in each project with agents, an external board's too" "${P} upgrade|${ROOT}/proj2 upgrade|${ROOT}/proj3 upgrade" "$(upgraded)"
check "--release of the plugin's repo: prints the upgrade's log" said "log ${P}/.swarm/upgrade-1.3.0.log"
check "--release of the plugin's repo: asks for the lead's restart in each project" said "Restart the lead session in ${P}, ${ROOT}/proj2, ${ROOT}/proj3 (/exit, then claude --continue)"
check "--release of the plugin's repo: the upgrade runs without the old version's bin/ or gh-shim on PATH" bash -c "! grep -q 'old PATH' '${ROOT}/upgrade.log'"
own_release; touch "${ROOT}/proj2/upgrade.busy"; merge --release --upgrade "${OWN}"; rm "${ROOT}/proj2/upgrade.busy"
check "--release where another upgrade runs: warns, naming the new version's upgrade" said "warning: another swarm.sh upgrade runs in ${ROOT}/proj2, so 1.3.0's started nothing: once it ends, run SWARM_PROJECT=${ROOT}/proj2 ${NEW} upgrade"
check "--release where another upgrade runs: its lead is still asked to restart" said "Restart the lead session in ${P}, ${ROOT}/proj2, ${ROOT}/proj3 ("
own_release; touch "${ROOT}/proj2/upgrade.hang"; merge SWARM_UPGRADE_START_WAIT=1 --release --upgrade "${OWN}"; rm "${ROOT}/proj2/upgrade.hang"
check "--release where an upgrade hangs: warns, naming the new version's upgrade" said "warning: swarm.sh upgrade in ${ROOT}/proj2 did not start within 1s: run SWARM_PROJECT=${ROOT}/proj2 ${NEW} upgrade"
is "--release where an upgrade hangs: moves on to the next" "${P} upgrade|${ROOT}/proj2 upgrade|${ROOT}/proj3 upgrade" "$(upgraded)"
check "--release where an upgrade hangs: still asks for the restart" said "Restart the lead session in ${P}, ${ROOT}/proj2, ${ROOT}/proj3 ("
own_release; merge PATH="${HOME_DIR}/bin/:${HOME_DIR}/bin:${HOME_DIR}/bin/gh-shim/:${ROOT}/bin:${PATH}" --release --upgrade "${OWN}"
check "--release with the old bin/ and gh-shim on PATH twice, with a trailing slash: the upgrade's PATH has neither" bash -c "grep -q upgrade '${ROOT}/upgrade.log' && ! grep -q 'old PATH' '${ROOT}/upgrade.log'"
# The merge runs as the old version, with SWARMDEV_BIN naming the old version's binary (make test's) and
# an old frame's SWARMDEV_HOME. The new version's swarm.sh finds its binary as the real one does
# (binary_ensure on its own copy), logs the SWARMDEV_HOME it was given, then runs that binary, which
# logs its call. Each upgrade must run the new copy's binary, with no old frame: on v0.41.0 the old
# binary ran and failed every round with "the binary has no command '_session-state'".
check "--release from an old session: the merge's own SWARMDEV_BIN names a binary" test -x "${SWARMDEV_BIN:-}"
NEW_ROOT="${NEW%/bin/swarm.sh}"
cp "${NEW}" "${ROOT}/new-stub.keep"
cat > "${NEW}" <<STUB
. '${HOME_DIR}/bin/lib/binary.sh'
echo "frame \${SWARMDEV_HOME-none}" >> '${ROOT}/upgrade.log'
binary_ensure '${NEW_ROOT}' || exit 1
"\${SWARMDEV_BIN}" "\$@"
STUB
# shellcheck disable=SC2016 # expanded when the binary runs
printf '#!/bin/sh\necho "new binary ${SWARM_PROJECT} $*" >> "%s"\n' "${ROOT}/upgrade.log" > "${NEW_ROOT}/swarm"; chmod +x "${NEW_ROOT}/swarm"
own_release; merge SWARMDEV_HOME="${HOME_DIR}" --release --upgrade "${OWN}"
cp "${ROOT}/new-stub.keep" "${NEW}"; rm -f "${NEW_ROOT}/swarm"
is "--release from a session whose SWARMDEV_BIN names the old binary: each upgrade runs the new version's binary, with no old frame" \
  "frame none|new binary ${P} upgrade|frame none|new binary ${ROOT}/proj2 upgrade|frame none|new binary ${ROOT}/proj3 upgrade" "$(upgraded)"
own_release; touch "${P}/upgrade.fail"; merge --release --upgrade "${OWN}"; rm "${P}/upgrade.fail"
is "--release with a failed upgrade in one project: exits 0" 0 "${rc}"
check "--release with a failed upgrade in one project: warns, naming the new version's upgrade" said "warning: swarm.sh upgrade in ${P} failed (exit 1): run SWARM_PROJECT=${P} ${NEW} upgrade"
is "--release with a failed upgrade in one project: moves on to the next" "${P} upgrade|${ROOT}/proj2 upgrade|${ROOT}/proj3 upgrade" "$(upgraded)"
check "--release with a failed upgrade in one project: still asks for the restart" said "Restart the lead session in ${P}, ${ROOT}/proj2, ${ROOT}/proj3 ("
# The post-merge failure case: after the merge, the binary's _release-upgrade fails, or binary_run
# dies before it runs. SWARMDEV_BIN names a wrapper that runs the real binary for every other entry.
# Either way merge --release still logs its merge ok, exits 0 and warns, with no claude call and no
# agent moved. The die needs release_upgrade's subshell: without it, it would end the merge with 1.
# For the die, the wrapper makes itself unrunnable once release_parent's read of the merge commit's
# parent returns, so the next binary_run (release_upgrade's) dies in binary_exe, and refuses
# _merge-waiter claim, so the merge holds no claim and its end runs no binary to let one go.
UPGRADE_HINT="run swarm.sh update, then ${CLAUDE_CONFIG_DIR}/plugins/cache/<marketplace>/swarm-dev/1.3.0/bin/swarm.sh upgrade in each project with agents"
# shellcheck disable=SC2016 # expanded when the wrapper runs
printf '#!/bin/sh\n[ "$1" != _release-upgrade ] || exit 2\nexec %q "$@"\n' "${SWARMDEV_BIN}" > "${ROOT}/upgrade-exits"
# shellcheck disable=SC2016 # expanded when the wrapper runs
printf '#!/bin/sh\n[ "$1 $2" != "_merge-waiter claim" ] || exit 1\n%q "$@"; rc=$?\n[ "$1 $2" != "_reader release-parent" ] || chmod a-x "$0"\nexit $rc\n' "${SWARMDEV_BIN}" > "${ROOT}/upgrade-dies"
for how in exits dies; do
  chmod +x "${ROOT}/upgrade-${how}"
  own_release; merge SWARMDEV_BIN="${ROOT}/upgrade-${how}" --release --upgrade "${OWN}"
  code=2; [[ "${how}" == exits ]] || code=1
  is "--release whose _release-upgrade ${how}: exits 0, merge and main-ci ok" "0|merge ${OWN} ok|main-ci ${OWN} ok" "${rc}|$(events | paste -sd'|' -)"
  check "--release whose _release-upgrade ${how}: warns that the update may be part done" \
    said "warning: the plugin update after the merge stopped (the swarm binary exited ${code}), so it may be part done: ${UPGRADE_HINT}"
  check "--release whose _release-upgrade ${how}: no claude call, no upgrade" bash -c "[ ! -e '${ROOT}/claude.log' ] && [ ! -e '${ROOT}/upgrade.log' ]"
done
check "--release whose binary_run dies: says why on stderr" said "binary: SWARMDEV_BIN names '${ROOT}/upgrade-dies', which is not executable"
# Without --upgrade, merge --release asks before it moves the agents: with no terminal it moves none,
# saying what to run, and still updates the plugin and asks for the restarts.
own_release; merge --release "${OWN}" < /dev/null
is "--release without --upgrade, no terminal: exits 0" 0 "${rc}"
check "--release without --upgrade, no terminal: runs no upgrade" test ! -e "${ROOT}/upgrade.log"
check "--release without --upgrade, no terminal: says so, naming --upgrade and each project's upgrade" said "upgrade not run: no terminal to confirm it: pass --upgrade to swarm.sh merge --release next time, or run SWARM_PROJECT=${P} ${NEW} upgrade, SWARM_PROJECT=${ROOT}/proj2 ${NEW} upgrade, SWARM_PROJECT=${ROOT}/proj3 ${NEW} upgrade"
is "--release without --upgrade, no terminal: still updates the marketplace, then the plugin" "plugin marketplace update swarm-dev|plugin update swarm-dev@swarm-dev" "$(paste -sd'|' - < "${ROOT}/claude.log" 2>/dev/null)"
check "--release without --upgrade, no terminal: still asks for the lead's restart in each project" said "Restart the lead session in ${P}, ${ROOT}/proj2, ${ROOT}/proj3 (/exit, then claude --continue)"
# The same release run from a no-.git copy installed as swarm-dev@swarm-dev-pre (plugin_id reads the ID
# from its path): the update names that marketplace and ID, and the upgrade started is the one under
# plugins/cache/swarm-dev-pre/swarm-dev/1.3.0, whose stub logs "pre" before each call, not the stable one.
PRE="${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev-pre/swarm-dev"
mkdir -p "${PRE}/1.2.0" "${PRE}/1.3.0/bin"; cp -R "${REPO}/bin" "${REPO}/hooks" "${REPO}/.claude-plugin" "${REPO}/scripts" "${PRE}/1.2.0/"; copy_lists "${REPO}" "${PRE}/1.2.0"
# shellcheck disable=SC2016 # expanded when the stub runs
printf '#!/bin/sh\necho "pre ${SWARM_PROJECT} $*" >> "%s"\necho "log ${SWARM_PROJECT}/.swarm/upgrade-1.3.0.log"\n' "${ROOT}/upgrade.log" > "${PRE}/1.3.0/bin/swarm.sh"
own_release; SWARM="${PRE}/1.2.0/bin/swarm.sh" merge --release --upgrade "${OWN}"
is "--release from the swarm-dev-pre copy: exits 0" 0 "${rc}"
is "--release from the swarm-dev-pre copy: updates marketplace swarm-dev-pre, then swarm-dev@swarm-dev-pre" "plugin marketplace update swarm-dev-pre|plugin update swarm-dev@swarm-dev-pre" "$(paste -sd'|' - < "${ROOT}/claude.log" 2>/dev/null)"
is "--release from the swarm-dev-pre copy: the swarm-dev-pre 1.3.0 upgrade, once in each project with agents" "pre ${P} upgrade|pre ${ROOT}/proj2 upgrade|pre ${ROOT}/proj3 upgrade" "$(upgraded)"
check "--release from the swarm-dev-pre copy: asks for the lead's restart in each project" said "Restart the lead session in ${P}, ${ROOT}/proj2, ${ROOT}/proj3 (/exit, then claude --continue)"
# The release run from this checkout, which names no install in its path: it takes the one install
# Claude Code records (internal/plugin's Installed). Only swarm-dev@swarm-dev-pre recorded: that marketplace and ID,
# and the swarm-dev-pre 1.3.0 upgrade. Two recorded, or none: a warning naming them and what to run, no
# claude call and no upgrade. Then the fixture's one swarm-dev@swarm-dev install again.
INSTALLED="${CLAUDE_CONFIG_DIR}/plugins/installed_plugins.json"; cp "${INSTALLED}" "${ROOT}/installed.keep"
# installs <plugin ID>... — installed_plugins.json with one user entry for each <plugin ID>.
installs() {
  python3 -I -c 'import json, sys
json.dump({"version": 2, "plugins": {i: [{"scope": "user", "installPath": "x", "version": "1.2.0"}] for i in sys.argv[2:]}}, open(sys.argv[1], "w"))' "${INSTALLED}" "$@"
}
installs swarm-dev@swarm-dev-pre; own_release; merge --release --upgrade "${OWN}"
is "--release from the checkout, swarm-dev-pre recorded: exits 0" 0 "${rc}"
is "--release from the checkout, swarm-dev-pre recorded: updates marketplace swarm-dev-pre, then swarm-dev@swarm-dev-pre" "plugin marketplace update swarm-dev-pre|plugin update swarm-dev@swarm-dev-pre" "$(paste -sd'|' - < "${ROOT}/claude.log" 2>/dev/null)"
is "--release from the checkout, swarm-dev-pre recorded: the swarm-dev-pre 1.3.0 upgrade" "pre ${P} upgrade|pre ${ROOT}/proj2 upgrade|pre ${ROOT}/proj3 upgrade" "$(upgraded)"
installs swarm-dev@swarm-dev swarm-dev@swarm-dev-pre; own_release; merge --release --upgrade "${OWN}"
is "--release from the checkout, two installs recorded: exits 0" 0 "${rc}"
check "--release from the checkout, two installs recorded: no claude call, no upgrade" bash -c "[ ! -e '${ROOT}/claude.log' ] && [ ! -e '${ROOT}/upgrade.log' ]"
check "--release from the checkout, two installs recorded: warns, naming both and the update for each" said "warning: the plugin was not updated and no agent was moved: ${INSTALLED} records 2 user installs of swarm-dev (swarm-dev@swarm-dev, swarm-dev@swarm-dev-pre): run claude plugin update swarm-dev@swarm-dev or claude plugin update swarm-dev@swarm-dev-pre, then ${CLAUDE_CONFIG_DIR}/plugins/cache/<marketplace>/swarm-dev/1.3.0/bin/swarm.sh upgrade in each project with agents"
rm "${INSTALLED}"; own_release; merge --release --upgrade "${OWN}"
is "--release from the checkout, no install recorded: exits 0" 0 "${rc}"
check "--release from the checkout, no install recorded: no claude call, no upgrade" bash -c "[ ! -e '${ROOT}/claude.log' ] && [ ! -e '${ROOT}/upgrade.log' ]"
check "--release from the checkout, no install recorded: warns, naming the update to run" said "warning: the plugin was not updated and no agent was moved: ${INSTALLED} records no user install of swarm-dev: run claude plugin update swarm-dev@<marketplace> for the install you mean, then "
cp "${ROOT}/installed.keep" "${INSTALLED}"
# on_tty <answer> <merge args>... — merge with stdin a terminal (a pty), typing <answer> once its question shows.
cat > "${ROOT}/on_tty.py" <<'TTY_PY'
import os, pty, select, sys, time
answer, out, cmd = sys.argv[1], sys.argv[2], sys.argv[3:]
master, slave = pty.openpty()
pid = os.fork()
if pid == 0:
    os.close(master); os.dup2(slave, 0); os.close(slave); os.execvp(cmd[0], cmd)
os.close(slave)
asked, end = False, time.time() + 120
while True:
    done, status = os.waitpid(pid, os.WNOHANG)
    if done or time.time() > end:
        break
    if not asked and b"[y/N]" in open(out, "rb").read():
        os.write(master, answer.encode() + b"\n"); asked = True
    if select.select([master], [], [], 0.1)[0]:
        try:
            os.read(master, 4096)
        except OSError:
            pass
if not done:
    os.kill(pid, 9); os.waitpid(pid, 0); sys.exit(124)
sys.exit(os.waitstatus_to_exitcode(status))
TTY_PY
# shellcheck disable=SC2034 # merge_fixture.sh's merge reads MERGE_RUN
on_tty() { local MERGE_RUN=(python3 -I "${ROOT}/on_tty.py" "$1" "${ROOT}/out"); shift; merge "$@"; }
own_release; on_tty n --release "${OWN}"
is "--release without --upgrade on a terminal, answered n: exits 0" 0 "${rc}"
check "--release without --upgrade on a terminal: asks" said "Move the running agents onto v1.3.0 now? [y/N]"
check "--release without --upgrade on a terminal, answered n: runs no upgrade" test ! -e "${ROOT}/upgrade.log"
check "--release without --upgrade on a terminal, answered n: says so" said "upgrade not run: the answer was 'n', not y: pass --upgrade"
check "--release without --upgrade on a terminal, answered n: still asks for the restart" said "Restart the lead session in ${P}, ${ROOT}/proj2, ${ROOT}/proj3 ("
own_release; on_tty y --release "${OWN}"
is "--release without --upgrade on a terminal, answered y: exits 0" 0 "${rc}"
is "--release without --upgrade on a terminal, answered y: the upgrade, once in each project" "${P} upgrade|${ROOT}/proj2 upgrade|${ROOT}/proj3 upgrade" "$(upgraded)"
check "--release without --upgrade on a terminal, answered y: no upgrade not run line" bash -c "! grep -q 'upgrade not run' '${ROOT}/out'"
# A project whose path has a space: the command it prints for that project runs as printed.
mkdir -p "${ROOT}/proj 4/.claude/swarm"; : > "${ROOT}/proj 4/.claude/swarm/config"
printf "env.update(SWARM_PROJECT='%s', SWARM_RESUME='x')\n" "${ROOT}/proj 4" > "${CLAUDE_CONFIG_DIR}/swarm-dev/resume/sess-4.py"
cp "${ROOT}/agents" "${ROOT}/agents.three"; echo "x w:x ${ROOT}/story sess-4" >> "${ROOT}/agents"
own_release; merge --release "${OWN}" < /dev/null; mv "${ROOT}/agents.three" "${ROOT}/agents"
printed="$(grep '^upgrade not run: ' "${ROOT}/out" || true)"; printed="${printed##*, }"
chmod +x "${NEW}"   # the installed swarm.sh is executable, and the printed command runs it directly
(eval "${printed}") > /dev/null 2>&1 || true
is "--release without --upgrade, a project path with a space: its printed upgrade command runs there" "${ROOT}/proj 4 upgrade" "$(upgraded)"
own_release; merge --upgrade "${OWN}"; refused "--upgrade without --release" "usage: swarm.sh merge [--board|--lead|--release [--upgrade]] [--head <sha>] <pr-url>"
own_release; merge --board --upgrade "${OWN}"; refused "--upgrade with --board" "usage: swarm.sh merge [--board|--lead|--release [--upgrade]] [--head <sha>] <pr-url>"
cp "${ROOT}/agents.keep" "${ROOT}/agents"
own_release; merge --release --upgrade "${OWN}"
is "--release of the plugin's repo, no agent's cwd known: upgrades this project" "${P} upgrade" "$(upgraded)"
check "--release of the plugin's repo, no agent's cwd known: asks for this lead's restart" said "Restart the lead session in ${P} (/exit, then claude --continue)"
check "--release of the plugin's repo, no agent's cwd known: says why only this project" said "warning: herdr lists no agent in a swarm project, so only ${P} counts as running agents"
own_release; touch "${ROOT}/agents.fail"; merge --release --upgrade "${OWN}"; rm "${ROOT}/agents.fail"
check "--release when herdr's list fails: says so, and upgrades this project" bash -c "grep -qF 'warning: herdr agent list failed or took over 30s, so only ${P} counts as running agents' '${ROOT}/out' && [ \"\$(cat '${ROOT}/upgrade.log')\" = '${P} upgrade' ]"
own_release; touch "${ROOT}/agents.garbage"; merge --release --upgrade "${OWN}"; rm "${ROOT}/agents.garbage"
check "--release when herdr's list is not JSON: says so" said "warning: herdr's agent list could not be read, so only ${P} counts as running agents"
own_release; touch "${FX}/update.fail"; merge --release "${OWN}"
is "--release with a failed plugin update: exits 0" 0 "${rc}"
check "--release with a failed plugin update: warns, naming the new version's upgrade" said "warning: updating the plugin to 1.3.0 failed, so no agent was moved: run swarm.sh update, then ${NEW} upgrade"
check "--release with a failed plugin update: no upgrade, no restart line" bash -c "[ ! -e '${ROOT}/upgrade.log' ] && ! grep -q Restart '${ROOT}/out'"
own_release; mv "${NEW}" "${NEW}.away"; merge --release "${OWN}"; mv "${NEW}.away" "${NEW}"
is "--release whose update left no new swarm.sh: exits 0" 0 "${rc}"
check "--release whose update left no new swarm.sh: warns" said "warning: the plugin update left no ${NEW}, so no agent was moved"
check "--release whose update left no new swarm.sh: no restart line" bash -c "! grep -q Restart '${ROOT}/out'"
own_release; printf '{"object":{"sha":"%s"}}' "${H2}" > "${FX}/tagref"; preref "${H2}"; merge --release "${OWN}"
check "--release whose tag is on a later commit: updates the plugin" grep -q "plugin update" "${ROOT}/claude.log"
own_release; printf '{"object":{"sha":"%s"}}' "${H2}" > "${FX}/tagref"; echo '{"status":"ahead"}' > "${FX}/compare.main"; merge --release "${OWN}"
check "--release whose tag is on a branch cut after the merge: warns, and no plugin update" bash -c "grep -q 'no tag v1.3.0 on the base at or after aaaaaaa' '${ROOT}/out' && [ ! -e '${ROOT}/claude.log' ]"
# A release counts done only once its GitHub release lists every file scripts/build.sh --list names,
# by exact name and uploaded, and prerelease is at the tag's commit. Else merge exits 0 with a warning
# naming what is unmet and the hint, and updates nothing.
HINT="run swarm.sh update, then ${NEW} upgrade in each project with agents"
not_updated() { [ ! -e "${ROOT}/claude.log" ] && [ ! -e "${ROOT}/upgrade.log" ]; }
for f in ${FIVE}; do
  own_release; released_but "${f}"; merge --release "${OWN}"
  is "--release whose release lacks ${f}: exits 0" 0 "${rc}"
  check "--release whose release lacks ${f}: no plugin update, no upgrade" not_updated
  check "--release whose release lacks ${f}: warns, naming it and the hint" said "warning: v1.3.0's GitHub release has no uploaded ${f}, so the plugin was not updated: once each is uploaded, ${HINT}"
  own_release; released_but "${f}" "${f}:open"; merge --release "${OWN}"
  is "--release whose ${f} is open, not uploaded: exits 0" 0 "${rc}"
  check "--release whose ${f} is open, not uploaded: no plugin update, no upgrade" not_updated
  check "--release whose ${f} is open, not uploaded: warns, naming it and the hint" said "warning: v1.3.0's GitHub release has no uploaded ${f}, so the plugin was not updated: once each is uploaded, ${HINT}"
done
own_release; released_but swarm-linux-amd64 swarm-linux-amd64.bak:uploaded; merge --release "${OWN}"
check "--release with swarm-linux-amd64.bak and no swarm-linux-amd64: no plugin update, no upgrade" not_updated
check "--release with swarm-linux-amd64.bak and no swarm-linux-amd64: warns that swarm-linux-amd64 is missing" said "warning: v1.3.0's GitHub release has no uploaded swarm-linux-amd64, so the plugin was not updated"
# On the real scripts/build.sh, a release with no assets lacks all five, in --list's order: the parse
# takes each name from the field the real --list puts it in.
own_release; echo '{"assets":[],"draft":false}' > "${FX}/release"; merge --release "${OWN}"
check "--release whose release has no assets: warns, naming the five from the real --list" said "warning: v1.3.0's GitHub release has no uploaded swarm-darwin-arm64, swarm-darwin-amd64, swarm-linux-arm64, swarm-linux-amd64, SHA256SUMS, so the plugin was not updated: once each is uploaded, ${HINT}"
# The copy's real v0.31.8 state: the five uploaded, prerelease at v0.31.7's tag commit.
own_release; preref 097c6ca7ed0f8b4e5f091046fd916fc19fc33bb6; merge --release "${OWN}"
is "--release with prerelease at another commit (the copy's v0.31.8): exits 0" 0 "${rc}"
check "--release with prerelease at another commit (the copy's v0.31.8): no plugin update, no upgrade" not_updated
check "--release with prerelease at another commit (the copy's v0.31.8): warns, naming prerelease, both commits and the hint" said "warning: prerelease is at 097c6ca, not at v1.3.0's tag commit aaaaaaa, so the plugin was not updated: once release.yml has moved it there, ${HINT}"
# Tag on a later commit H2, prerelease at the merge commit: the stub's compare default said yes to H2.
own_release; printf '{"object":{"sha":"%s"}}' "${H2}" > "${FX}/tagref"; merge --release "${OWN}"
check "--release with the tag on ${H2:0:7} and prerelease at ${M:0:7}: no plugin update, no upgrade" not_updated
check "--release with the tag on ${H2:0:7} and prerelease at ${M:0:7}: warns, naming prerelease" said "warning: prerelease is at aaaaaaa, not at v1.3.0's tag commit 2222222, so the plugin was not updated"
# A prerelease read that fails, even with a partial answer naming the tag's commit; a 404; and a sha
# that is not 40 hex, here the tag commit's first 7: each counts as not at the tag.
for how in fail 404 short; do
  own_release
  case "${how}" in
    fail) mv "${FX}/preref" "${FX}/preref.fail" ;;
    404) rm "${FX}/preref" ;;
    short) echo '{"ref":"refs/heads/prerelease","object":{"sha":"aaaaaaa","type":"commit"}}' > "${FX}/preref" ;;
  esac
  merge --release "${OWN}"
  is "--release whose prerelease read is ${how}: exits 0" 0 "${rc}"
  check "--release whose prerelease read is ${how}: no plugin update, no upgrade" not_updated
  check "--release whose prerelease read is ${how}: warns, naming prerelease and the hint" said "warning: prerelease is at a commit gh cannot read, not at v1.3.0's tag commit aaaaaaa, so the plugin was not updated: once release.yml has moved it there, ${HINT}"
done
# A copy (no .git) whose scripts/build.sh is missing, whose --list prints no asset line, or whose --list
# exits 1: refused at once, with no wait and no tag or release read, the warning naming --list.
COPY="${ROOT}/copy"; mkdir -p "${COPY}"; cp -R "${REPO}/bin" "${REPO}/hooks" "${REPO}/.claude-plugin" "${REPO}/scripts" "${COPY}/"; copy_lists "${REPO}" "${COPY}"
for how in missing no-asset exit-1; do
  case "${how}" in
    missing) rm -f "${COPY}/scripts/build.sh"; why="${COPY}/scripts/build.sh is missing" ;;
    no-asset) printf '#!/usr/bin/env bash\nprintf "checksums\\tSHA256SUMS\\tsha256\\nsigner\\t.github/workflows/release.yml\\n"\n' > "${COPY}/scripts/build.sh"
              why="${COPY}/scripts/build.sh --list has no asset line" ;;
    exit-1) printf '#!/usr/bin/env bash\nexit 1\n' > "${COPY}/scripts/build.sh"; why="${COPY}/scripts/build.sh --list failed" ;;
  esac
  own_release; SWARM="${COPY}/bin/swarm.sh" merge SWARM_RELEASE_WAIT=2 --release "${OWN}"
  is "--release from a copy whose build.sh is ${how}: exits 0" 0 "${rc}"
  check "--release from a copy whose build.sh is ${how}: no plugin update, no upgrade" not_updated
  check "--release from a copy whose build.sh is ${how}: warns, naming --list, why and the hint" said "warning: scripts/build.sh --list cannot name the files v1.3.0's release must hold (${why}), so the plugin was not updated: once you have checked that each is uploaded, ${HINT}"
  is "--release from a copy whose build.sh is ${how}: no tag or release read" "0|0" "$(grep -c 'git/ref/tags/v1.3.0' "${ROOT}/gh.log")|$(grep -c 'releases/tags/v1.3.0' "${ROOT}/gh.log")"
done
# The files arrive on a later poll: the first read lacks SHA256SUMS, the next has all five. The wait is
# long enough for a slow machine's first poll: merge returns on the second, so a pass takes no longer.
own_release; released_but SHA256SUMS; mv "${FX}/release" "${FX}/release.1"; released; merge SWARM_RELEASE_WAIT=30 --release "${OWN}"
is "--release whose files arrive on a later poll: updates the marketplace, then the plugin" "plugin marketplace update swarm-dev|plugin update swarm-dev@swarm-dev" "$(paste -sd'|' - < "${ROOT}/claude.log" 2>/dev/null)"
check "--release whose files arrive on a later poll: read the release more than once" bash -c "[ \$(grep -c 'releases/tags/v1.3.0' '${ROOT}/gh.log') -gt 1 ]"
own_release; checks "${FX}/${M}.checks" "$(run test in_progress)"; wfruns "${FX}/${M}.runs" "$(run ci in_progress "" "${M}")"; merge SWARM_MERGE_CI_SECONDS=0.5 --release "${OWN}"
check "--release whose base CI is not green: warns that the plugin was not updated, naming the new version's upgrade" said "warning: CI on the base is not green, so the plugin was not updated: once v1.3.0 is published, run swarm.sh update, then ${NEW} upgrade"
check "--release whose base CI is not green: no plugin update" test ! -e "${ROOT}/claude.log"
own_release; printf '{"object":{"sha":"%s"}}' "${H2}" > "${FX}/tagref"; echo '{"status":"diverged"}' > "${FX}/compare.${M}"; merge --release "${OWN}"
is "--release whose tag is on another branch's commit: exits 0" 0 "${rc}"
check "--release whose tag is on another branch's commit: warns, and no plugin update" bash -c "grep -q 'no tag v1.3.0 on the base at or after aaaaaaa' '${ROOT}/out' && [ ! -e '${ROOT}/claude.log' ]"
own_release; echo '{"draft":true}' > "${FX}/release"; merge --release "${OWN}"
check "--release whose GitHub release is a draft: no plugin update" test ! -e "${ROOT}/claude.log"
own_release; printf '{"object":{"sha":"%s"}}' "${H2}" > "${FX}/tagref"; echo '{"draft":true}' > "${FX}/release"; merge SWARM_RELEASE_WAIT=2 --release "${OWN}"
is "--release waiting on a draft: the tag's commit is compared once, however many polls" "1|1" "$(grep -c "compare/${M}\.\.\.${H2}" "${ROOT}/gh.log")|$(grep -c "compare/main\.\.\.${H2}" "${ROOT}/gh.log")"
check "--release waiting on a draft: polled more than once" bash -c "[ \$(grep -c 'git/ref/tags/v1.3.0' '${ROOT}/gh.log') -gt 1 ]"
# The merge commit sits on the base the release check read, else the release shipped commits no check
# read: refused, naming them, and the plugin is not updated.
was="$(gt rev-parse HEAD)"; late="$(held commit bin/late.sh README.md)"
own_release; moved "${late}"; parent "${late}"; merge --release "${OWN}"
is "--release with main moved after the check, checked again: exits 0" 0 "${rc}"
check "--release with main moved after the check, checked again: says so" said "origin/main moved from ${was:0:7} to ${late:0:7} since the release check, so it runs again"
check "--release with main moved after the check, checked again: merges onto it and updates the plugin" bash -c "grep -q '^pr merge' '${ROOT}/gh.log' && grep -q 'plugin update' '${ROOT}/claude.log'"
was="${late}"; late="$(held eval 'commit bin/late2.sh; commit bin/late3.sh')"; shipped="$(gt log --format=%h "${was}..${late}" | paste -sd' ' -)"
# unchecked <name> <why> — the last merge --release --upgrade (release_parent's case) exited 0, as a
# release whose upgrade was refused does, logged <why> as unchecked, printed it as a warning and then
# the refused: line, and ran no claude and no upgrade, so it moved no agent.
unchecked() {
  is "$1: exits 0" 0 "${rc}"
  check "$1: logs it as unchecked" logged "merge ${OWN} unchecked: $2"
  check "$1: warns, naming why" said "warning: $2"
  check "$1: says why the plugin was not updated" said "refused: the release ships commits no release check read, so the plugin was not updated and no agent was moved: once they are checked, run swarm.sh update, then ${NEW} upgrade"
  check "$1: no plugin update, no upgrade" bash -c "[ ! -e '${ROOT}/claude.log' ] && [ ! -e '${ROOT}/upgrade.log' ]"
}
own_release; echo "git -C '${ROOT}/origin.git' update-ref refs/heads/main ${late}" > "${FX}/on-merge"; parent "${late}"; merge --release --upgrade "${OWN}"
unchecked "--release whose merge commit's parent is not the base it checked" "aaaaaaa's first parent is ${late:0:7}, not ${was:0:7}, the base the release check read, so it ships ${shipped} unchecked"
# reported <target> — the warning that the merge commit's parent is H2, its events.tsv line, and no plugin advice.
reported() { said "warning: aaaaaaa's first parent is 2222222, not " && logged "merge $1 unchecked: aaaaaaa's first parent is 2222222, not " && ! said "refused:"; }
own_release; parent "${H2}"; checks "${FX}/${M}.checks" "$(run test in_progress)"; wfruns "${FX}/${M}.runs" "$(run ci in_progress "" "${M}")"; merge SWARM_MERGE_CI_SECONDS=0.5 --release "${OWN}"
check "--release with base CI not green and another parent: reports and logs the unchecked commits, with no plugin advice" reported "${OWN}"
own_release; rm "${FX}/commit.${M}"; merge --release --upgrade "${OWN}"
unchecked "--release whose merge commit's parent gh cannot read" "gh cannot read the first parent of aaaaaaa, so whether it ships commits the release check never read is unknown"
# A binary that dies at the parent read prints no failed: line: the why says it exited, and the release
# is reported unchecked, never passed.
# shellcheck disable=SC2016 # expanded when the stub runs
{ echo '#!/bin/sh'; echo '[ "$1 $2" != "_reader release-parent" ] || exit 3'; printf 'exec %q "$@"\n' "${SWARMDEV_BIN:-}"; } > "${ROOT}/dying-bin"
chmod +x "${ROOT}/dying-bin"
own_release; merge SWARMDEV_BIN="${ROOT}/dying-bin" --release --upgrade "${OWN}"
unchecked "--release whose binary dies at the parent read" "the swarm binary exited 3, so whether it ships commits the release check never read is unknown"
own_release; echo '{"nameWithOwner":"o/r"}' > "${FX}/origin"; parent "${H2}"; merge --release "${URL}"
is "--release of another repo: exits 0" 0 "${rc}"
check "--release of another repo whose merge commit has another parent: reports and logs the unchecked commits, with no plugin advice" reported "${URL}"
check "--release of another repo: no plugin update, no upgrade" bash -c "[ ! -e '${ROOT}/claude.log' ] && [ ! -e '${ROOT}/upgrade.log' ]"
check "--release of another repo: says why" said "o/r is not this plugin's repo (${OWN_REPO}), so the plugin is not updated"
fresh; echo '{"squashMergeAllowed":false,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}' > "${FX}/repo"; merge "${URL}"
check "squash off, merge commits on: --merge" grep -qxF "pr merge 7 --repo o/r --merge --match-head-commit ${H1}" "${ROOT}/gh.log"

# own_gate <owner/repo> [binary] — release_retro's pass line for a fix-only patch, v1.2.0 to v1.2.1, in
# <owner/repo>, with SWARMDEV_BIN naming [binary] (make test's when not given), over this checkout's
# plugin.json. The libs are sourced, as swarm.sh does, so the missing binary is plugin_own's alone: a
# whole merge with it would fail at its first binary read. The two reads before the line, origin's tag
# and the patch gate, are stubbed to a pass, so the line is plugin_own's answer.
own_gate() (
  PROJECT_DIR="${P}"; SWARM_HOME="${REPO}"; BOARD="${P}/docs"; AGENT_NAME_MAX=32; REPORT_SECONDS=0
  # shellcheck source=bin/lib/agents.sh
  source "${REPO}/bin/lib/agents.sh"
  # shellcheck source=bin/lib/board.sh
  source "${REPO}/bin/lib/board.sh"
  # Not followed: merge.sh's own fails would shadow this test's for shellcheck.
  # shellcheck source=/dev/null
  source "${REPO}/bin/lib/merge.sh"
  # shellcheck source=bin/lib/binary.sh
  source "${REPO}/bin/lib/binary.sh"
  # The sourced libs call these and read RELEASE_BASE, in place of swarm.sh's.
  # shellcheck disable=SC2329
  die() { echo "$*" >&2; exit 1; }
  # shellcheck disable=SC2329
  board_rel() { echo docs/; }
  # shellcheck disable=SC2329
  release_tag() { echo "${TIP}"; }
  # shellcheck disable=SC2329
  release_changes() { :; }
  # shellcheck disable=SC2034
  RELEASE_BASE=main
  DIE_FILE=""; DIE_LEVEL=-1; CONFIG_KEYS=""; BOARD_IN_REPO=1
  [[ -z "${2:-}" ]] || export SWARMDEV_BIN="$2"
  release_retro "$1" "$1" 1.2.0 1.2.1 2> /dev/null
)
OWN_LINE="retro gate: v1.2.1 is a patch; every change since v1.2.0 is from a fix: true or port: true story, a fix-main build, a dependency bot's version bump or a change only under tests/"
FOREIGN_LINE="retro gate: v1.2.1 is a patch; every change since v1.2.0 is from a fix: true story, a fix-main build or a dependency bot's version bump"
is "the retro gate's patch line in the plugin's own repo, its owner in upper case: the own-repo line" "${OWN_LINE}" "$(own_gate "$(tr '[:lower:]' '[:upper:]' <<< "${OWN_REPO%%/*}")/${OWN_REPO#*/}")"
# The binary answers foreign and exits 0, so a plugin_own that read its exit code would call it own.
is "the retro gate's patch line in another repo: the foreign line" "${FOREIGN_LINE}" "$(own_gate o/r)"
# No binary prints no own line: the own repo's patch fails closed to the line every repo gets.
is "the retro gate's patch line in the plugin's own repo, with SWARMDEV_BIN naming a missing file: the foreign line" \
  "${FOREIGN_LINE}" "$(own_gate "${OWN_REPO}" "${ROOT}/no-such-binary")"

finish "merge-rules own release"
