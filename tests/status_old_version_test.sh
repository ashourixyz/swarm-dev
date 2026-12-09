#!/usr/bin/env bash
# status_old_version_test.sh — swarm.sh status names each running agent still on an older plugin.
# An agent's version is the version= of the last events.tsv line written from its herdr pane. Three
# agents run in panes this project opened: a-cur, b-old and c-none. a-cur's last line says the
# installed version, b-old's an older one, and c-none has no line from its pane, only one the lead
# wrote naming it. So status prints one `old version:` line, for b-old, and none for c-none, whose
# version is not guessed. d-gone's last line is on the older version too, but its Claude session has
# ended (agents.tsv records one the Claude list no longer holds), so status shows it gone and upgrade
# skips it: it gets no line either. With b-old's last line on the installed version too, it prints none.
# herdr, gh and claude are stubs on PATH.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SWARM="${HERE}/../bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0
check() { # <name> <test...>
  local name="$1"; shift
  if "$@"; then echo "ok   ${name}"; else echo "FAIL ${name}"; fails=$((fails + 1)); fi
}

# The version swarm.sh version reports: this checkout's plugin.json.
INSTALLED="$(sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' "${HERE}/../.claude-plugin/plugin.json" | head -1)"
[[ -n "${INSTALLED}" ]] || { echo "FAIL could not read the installed version"; exit 1; }
OLDER=0.0.1

# herdr lists the three agents, each in a pane of its own; gh fails; claude lists no session.
mkdir -p "${ROOT}/bin" "${ROOT}/tmp"
cp "${HERE}/claude_stub.sh" "${ROOT}/bin/claude"
cat > "${ROOT}/bin/herdr" <<'STUB'
#!/bin/sh
case "$1 $2" in
  "agent list") echo '{"result":{"agents":[{"name":"b-old","agent_status":"idle","pane_id":"w2:p2"},{"name":"a-cur","agent_status":"working","pane_id":"w2:p1"},{"name":"c-none","agent_status":"working","pane_id":"w2:p3"},{"name":"d-gone","agent_status":"idle","pane_id":"w2:p4"}]}}' ;;
  "pane list") echo '{"result":{"panes":[{"pane_id":"w2:p1"},{"pane_id":"w2:p2"},{"pane_id":"w2:p3"},{"pane_id":"w2:p4"}]}}' ;;
  "agent read") exit 0 ;;
  *) exit 1 ;;
esac
STUB
printf '#!/bin/sh\nexit 1\n' > "${ROOT}/bin/gh"
chmod +x "${ROOT}/bin/herdr" "${ROOT}/bin/gh"
export PATH="${ROOT}/bin:${PATH}" CLAUDE_PROJECTS_DIR="${ROOT}/projects" TMPDIR="${ROOT}/tmp"

S="${ROOT}/s"; mkdir -p "${S}/.swarm/state" "${S}/docs/stories"; git -C "${S}" init -q; touch "${S}/docs/stories/README.md"
printf 'w2:p1 a-cur\nw2:p2 b-old\nw2:p3 c-none\nw2:p4 d-gone\n' > "${S}/.swarm/state/t"
printf '2026-12-08\tcode\td-gone\tclaude\topus\thigh\tdgone\n' > "${S}/.swarm/agents.tsv"

# events <b-old's last version> — events.tsv with each agent's lines. b-old's first line is on the
# installed version, so only its last one makes it old. The lead's line from w9:p1 names c-none, on
# the older version, and is not c-none's.
events() {
  local sep=$'\t'
  {
    printf '2026-12-08T10:00:00Z%scodex-review%smain%sw2:p2%sok ~~ slug=b-old version=%s\n' "${sep}" "${sep}" "${sep}" "${sep}" "${INSTALLED}"
    printf '2026-12-08T10:01:00Z%scodex-review%smain%sw2:p1%sok ~~ slug=a-cur version=%s\n' "${sep}" "${sep}" "${sep}" "${sep}" "${INSTALLED}"
    printf '2026-12-08T10:02:00Z%sstory%sc-none%sw9:p1%sok ~~ version=%s\n' "${sep}" "${sep}" "${sep}" "${sep}" "${OLDER}"
    printf '2026-12-08T10:02:30Z%scodex-review%smain%sw2:p4%sok ~~ slug=d-gone version=%s\n' "${sep}" "${sep}" "${sep}" "${sep}" "${OLDER}"
    printf '2026-12-08T10:03:00Z%sreap%stests/x_test.sh%sw2:p2%sok ~~ slug=b-old role=builder version=%s\n' "${sep}" "${sep}" "${sep}" "${sep}" "$1"
  } > "${S}/.swarm/events.tsv"
}
status() { (cd "${S}" || exit 1; HERDR_ENV=1 bash "${SWARM}" status 2>&1 || true); }

events "${OLDER}"
st="$(status)"
want="  old version: b-old on ${OLDER} (installed ${INSTALLED}), exit: swarm.sh upgrade"
check "status prints one old version line, for the agent whose last line is on an older version" \
  test "$(grep 'old version:' <<< "${st}" || true)" == "${want}"
check "status prints no old version line for an agent with no events line from its pane" \
  test -z "$(grep 'old version: c-none' <<< "${st}" || true)"
check "status prints no old version line for an agent whose session has ended" \
  test -z "$(grep 'old version: d-gone' <<< "${st}" || true)"

events "${INSTALLED}"
st="$(status)"
check "status prints no old version line when every agent is on the installed version" \
  test -z "$(grep 'old version:' <<< "${st}" || true)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; echo "${st}"; exit 1; }
echo "all passed"
