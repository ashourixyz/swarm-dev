#!/usr/bin/env bash
# guard_binary_there_test.sh — after any swarm.sh call, swarm.sh update, swarm.sh upgrade or an agent
# start, a session's first Bash call finds the guard and its binary. Each route runs on an installed copy
# with no binary: bin/, hooks/, .claude-plugin/, go.mod, cmd/, scripts/build.sh and
# internal/agentenv/lists.txt, with no .git, under <config>/plugins/cache/swarm-dev/swarm-dev/, so only
# the cache path keeps it from counting as a source tree. SWARMDEV_BIN is unset, go is a stub that logs
# and fails, and the gh first on PATH sends the fetch's forms (--version, release download, api
# --hostname, attestation) to tests/binary_fetch_stubs.sh's gh stub, whose release asset is make test's
# binary, and every other call to upgrade_fixture.sh's gh, which serves upgrade's tag read an empty list;
# a call it refuses is logged in gh-refused. After each route the test feeds a raw
# `gh pr merge 7` from the fixture's project to the copy's hooks/merge-guard.sh, run as hooks.json runs
# it, with CLAUDE_PLUGIN_ROOT that copy. It wants exit 2, a first stderr line starting
# `merge-guard: blocked (gh pr merge).`, one new `merge-blocked: gh pr merge` line in events.tsv (the
# guard's own record, which a refusal by word never writes), and binary_find <copy> naming <copy>/swarm.
#   (a) `swarm.sh status` in the fixture's project, and the hook from that copy.
#   (b) `swarm.sh update`, with a claude stub whose plugin update records a second copy with no binary
#       as the user install in installed_plugins.json, and the hook from that second copy.
#   (c) the copy's `swarm.sh upgrade e` over upgrade_fixture.sh's scene, and the hook from the copy whose
#       bin starts the moved builder's PATH.
#   (d) `swarm.sh agent` under a herdr stub that starts panes and tests/claude_stub.sh, with
#       installed_plugins.json naming the copy, and the hook from the installPath it names, the copy a
#       started session loads.
# Then every line of the fetch stub's gh log is a form it serves, one download for each of the five
# copies, and the fixture's gh refused no call, so every gh call was served and nothing reached the network.
# shellcheck disable=SC2034,SC2153,SC2154 # upgrade_fixture.sh runs SWARM, and sets rc, P and the rest
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
# shellcheck source=tests/binary_fetch_stubs.sh
source "$(dirname "${BASH_SOURCE[0]}")/binary_fetch_stubs.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "${SWARMDEV_BIN:-}" || ! -x "${SWARMDEV_BIN}" ]]; then
  echo "FAIL SWARMDEV_BIN names no executable binary ('${SWARMDEV_BIN:-}'): run this test through make test, which builds it"
  exit 1
fi
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
H="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${H}"' EXIT
export CLAUDE_CONFIG_DIR="${H}/claude-config" CLAUDE_PROJECTS_DIR="${H}/claude-config/projects"
SWARM="${REPO}/bin/swarm.sh"   # route (c) points it at its copy
# shellcheck source=upgrade_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
. "$(dirname "${BASH_SOURCE[0]}")/upgrade_fixture.sh"
# shellcheck source=bin/lib/binary.sh
source "${REPO}/bin/lib/binary.sh"

case "$(uname -s)" in Darwin) OS=darwin ;; Linux) OS=linux ;; *) OS="" ;; esac
case "$(uname -m)" in x86_64) ARCH=amd64 ;; arm64|aarch64) ARCH=arm64 ;; *) ARCH="" ;; esac
[[ -n "${OS}" && -n "${ARCH}" ]] || { echo "FAIL this test runs on darwin or linux, amd64 or arm64"; exit 1; }
F="${H}/fetch"; fetch_stubs "${F}" "${NEW}" || exit 1
fetch_release "${F}" "swarm-${OS}-${ARCH}" SHA256SUMS || exit 1
unset SWARMDEV_BIN

# The gh every route finds first: the fetch's forms to the fetch stub, the rest to the fixture's gh,
# logging each call that one refuses.
mv "${H}/bin/gh" "${H}/fixture-gh"
echo '[]' > "${H}/gh/tags"
cat > "${H}/bin/gh" <<STUB
#!/bin/sh
case "\$1" in --version|release|attestation) exec "${F}/bin/gh" "\$@" ;; esac
[ "\$1 \${2-}" != "api --hostname" ] || exec "${F}/bin/gh" "\$@"
"${H}/fixture-gh" "\$@" && exit 0
r=\$?; echo "\$*" >> "${H}/gh-refused"; exit "\$r"
STUB
printf '#!/bin/sh\necho "$*" >> "%s/go.log"\nexit 1\n' "${H}" > "${H}/bin/go"   # an install never builds here
chmod +x "${H}/bin/gh" "${H}/bin/go"
RUN_PATH="${H}/bin:${PATH}"
NOWHERE="file://${H}/missing.json"   # SWARM_LATEST_URL: a new copy's swarm.sh version looks nowhere else
CC="${CLAUDE_CONFIG_DIR}/plugins/cache/swarm-dev/swarm-dev"
INSTALLED="${CLAUDE_CONFIG_DIR}/plugins/installed_plugins.json"

# copy <dir> — an installed copy of this tree, with no .git and no binary.
copy() {
  mkdir -p "$1/scripts"
  cp -R "${REPO}/bin" "${REPO}/hooks" "${REPO}/.claude-plugin" "${REPO}/go.mod" "${REPO}/cmd" "$1/"
  cp "${REPO}/scripts/build.sh" "$1/scripts/"; copy_lists "${REPO}" "$1"
}
# installs <installPath> — installed_plugins.json with one user entry for swarm-dev@swarm-dev, as
# Claude Code writes it.
installs() {
  mkdir -p "${CLAUDE_CONFIG_DIR}/plugins"
  printf '{"version": 2, "plugins": {"swarm-dev@swarm-dev": [{"scope": "user", "installPath": "%s", "version": "%s", "installedAt": "2026-12-24T00:00:00.000Z", "lastUpdated": "2026-12-24T00:00:00.000Z", "gitCommitSha": "%s"}]}}\n' \
    "$1" "${NEW}" "${FETCH_COMMIT}" > "${INSTALLED}"
}
# first_call <case> <plugin root> — the session's first Bash call, a raw merge from the project, to
# <root>'s guard as hooks.json runs it, and the checks above.
first_call() {
  local before after hrc=0 found
  before="$(grep -c 'merge-blocked: gh pr merge' "${P}/.swarm/events.tsv" 2>/dev/null || true)"
  printf '{"session_id":"s","tool_name":"Bash","tool_input":{"command":"gh pr merge 7"},"cwd":"%s"}\n' "${P}" > "${H}/call.json"
  # shellcheck disable=SC2016 # CLAUDE_PLUGIN_ROOT is the hook shell's own, as hooks.json's command writes it
  (cd "${P}" && env -u SWARMDEV_BIN -u SWARM_AGENT CLAUDE_PLUGIN_ROOT="$2" sh -c '"${CLAUDE_PLUGIN_ROOT}/hooks/merge-guard.sh"') \
    < "${H}/call.json" > /dev/null 2> "${H}/hook.err" || hrc=$?
  after="$(grep -c 'merge-blocked: gh pr merge' "${P}/.swarm/events.tsv" 2>/dev/null || true)"
  check "$1: the hook refuses the raw merge with exit 2" 2 "${hrc}"
  check "$1: its first stderr line names the form" yes \
    "$(grep -q '^merge-guard: blocked (gh pr merge)\.' <<< "$(head -n 1 "${H}/hook.err")" && echo yes || echo "no, got: $(cat "${H}/hook.err")")"
  check "$1: the guard records one merge-blocked line" 1 "$((${after:-0} - ${before:-0}))"
  found="$(binary_find "$2" 2>&1)" || true
  check "$1: binary_find finds the copy's binary" "$2/swarm" "${found}"
}

# --- (a) any other call: swarm.sh status in the fixture's project.
A="${CC}/a"; copy "${A}"; rc=0
(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${RUN_PATH}" bash "${A}/bin/swarm.sh" status) > "${H}/out" 2>&1 || rc=$?
check "(a) swarm.sh status exits 0" 0 "${rc}"
first_call "(a) status" "${A}"

# --- (b) swarm.sh update: the plugin update records a second copy, whose swarm.sh version update runs.
B="${CC}/b"; B2="${CC}/b-new"; copy "${B}"; copy "${B2}"
mkdir -p "${H}/update-bin"
cat > "${H}/update-bin/claude" <<STUB
#!/bin/sh
echo "\$*" >> "${H}/claude-update.log"
[ "\$1 \$2" != "plugin update" ] || cp "${H}/next.json" "${INSTALLED}"
STUB
chmod +x "${H}/update-bin/claude"
installs "${B2}"; mv "${INSTALLED}" "${H}/next.json"; rc=0
(cd "${H}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${H}/update-bin:${RUN_PATH}" SWARM_LATEST_URL="${NOWHERE}" \
  bash "${B}/bin/swarm.sh" update) < /dev/null > "${H}/out" 2>&1 || rc=$?
check "(b) swarm.sh update exits 0, ending on the restart line" "0|Restart Claude Code to load the new version." \
  "${rc}|$(tail -n 1 "${H}/out")"
first_call "(b) update, from the new copy" "${B2}"

# --- (c) the copy's swarm.sh upgrade over upgrade_fixture.sh's scene.
C="${CC}/c"; copy "${C}"; SWARM="${C}/bin/swarm.sh"
upgrade e
check "(c) swarm.sh upgrade e exits 0" 0 "${rc}"
check "(c) the moved builder's PATH starts at the copy's bin" yes \
  "$(has "export PATH=$(printf %q "${C}/bin"):" "$(cat "${H}/launch-w:b1" 2>/dev/null)")"
first_call "(c) upgrade" "${C}"

# --- (d) an agent start, the session loading the copy installed_plugins.json names. herdr is a stub
# that opens pane w:d1, and lists the agent once its agent start has run.
D="${CC}/d"; copy "${D}"; installs "${D}"
SB="${H}/start-bin"; mkdir -p "${SB}" "${H}/home"; cp "${REPO}/tests/claude_stub.sh" "${SB}/claude"
printf '#!/bin/sh\nH="%s"\n' "${H}" > "${SB}/herdr"
cat >> "${SB}/herdr" <<'STUB'
case "$1 ${2-}" in
  "--version ") echo "herdr 0.9.5" ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "workspace create") echo '{"result":{"workspace":{"workspace_id":"w"},"tab":{"tab_id":"t0"}}}' ;;
  "tab create") echo '{"result":{"root_pane":{"pane_id":"w:d1"}}}' ;;
  "pane split") echo '{"result":{"pane":{"pane_id":"w:d1"}}}' ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent start") touch "$H/started" ;;
  "agent list") if [ -e "$H/started" ]; then a='{"name":"starter","agent_status":"working","pane_id":"w:d1"}'; else a=; fi
                echo "{\"result\":{\"agents\":[$a]}}" ;;
  "tab list") echo '{"result":{"tabs":[]}}' ;;
  "pane list") echo '{"result":{"panes":[]}}' ;;
esac
STUB
chmod +x "${SB}/herdr" "${SB}/claude"
echo brief > "${H}/brief.md"; rc=0
(cd "${P}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${SB}:${RUN_PATH}" HOME="${H}/home" \
  SWARM_SLEEP_SCALE=0.01 bash "${D}/bin/swarm.sh" agent tab-starter starter "${P}" conduct "${H}/brief.md") > "${H}/out" 2>&1 || rc=$?
check "(d) swarm.sh agent exits 0" 0 "${rc}"
first_call "(d) agent start, from installPath" "$(python3 -I -c 'import json, sys
print(json.load(open(sys.argv[1]))["plugins"]["swarm-dev@swarm-dev"][0]["installPath"])' "${INSTALLED}")"

# --- Nothing reached the network: every gh call the fetch made is a form the stub serves.
served="^GH_HOST=[^ ]* (--version\$|release download v${NEW} |api --hostname github\.com repos/${FETCH_REPO}/git/ref/tags/v${NEW} |attestation verify )"
check "every gh call in the fetch stub's log is one it serves" "" "$(grep -Ev "${served}" "${F}/log/gh" || true)"
check "one download served for each of the five copies" "5|5" \
  "$(cat "${F}/log/gh" 2>/dev/null | grep -c ' release download ' || true)|$(cat "${F}/stub/served" 2>/dev/null | grep -c '' || true)"
check "the fixture's gh refused no call" "" "$(cat "${H}/gh-refused" 2>/dev/null || true)"
check "no copy built from source" "" "$(cat "${H}/go.log" 2>/dev/null || true)"

echo
if [[ ${fails} -eq 0 ]]; then echo "all guard binary-there tests passed"; else echo "${fails} guard binary-there test(s) failed"; exit 1; fi
