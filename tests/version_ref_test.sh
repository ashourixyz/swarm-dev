#!/usr/bin/env bash
# version_ref_test.sh — `swarm.sh version` warns when the published version is newer, from each kind of
# copy: a no-.git copy installed from swarm-dev-pre, one from swarm-dev, and the checkout.
# Each case runs swarm.sh version from a folder that is no project, with SWARM_PROJECT unset and
# SWARMDEV_BIN set (make test builds it) so no copy fetches, and SWARM_LATEST_URL a file:// URL of a
# served plugin.json, so no case needs the network.
#   A served 99.0.0 gives the WARNING and the `  swarm.sh update` line; the installed version, neither.
#   A failed lookup (no file at the URL): the version line alone, exit 0.
# Which ref each copy reads, and that SWARM_LATEST_URL overrides it, is plugin.LatestURL's: its cases in
# internal/plugin/testdata/install.json (TestLatestURLAsLatestURLLine). The lookup's 5 s bound is
# cmd/swarm's TestVersionLookupBound.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
if [[ -z "${SWARMDEV_BIN:-}" || ! -x "${SWARMDEV_BIN}" ]]; then
  echo "FAIL SWARMDEV_BIN names no executable binary ('${SWARMDEV_BIN:-}'): run this test through make test, which builds it"
  exit 1
fi
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[[ -d "${tmp}" ]] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test file

fails=0
check() { # <name> <want> <got>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

W="${ROOT}/work"; mkdir -p "${W}"   # where each call runs: no project
CACHE="${CLAUDE_CONFIG_DIR}/plugins/cache"
have="$(sed -n 's/^ *"version": *"\([^"]*\)".*/\1/p' "${REPO}/.claude-plugin/plugin.json")"
[[ -n "${have}" ]] || { echo "FAIL cannot read the version from ${REPO}/.claude-plugin/plugin.json"; exit 1; }

# copy <dir> — a copy of the plugin as an install leaves it: bin/, scripts/build.sh, .claude-plugin/,
# go.mod, cmd/ and internal/, with no .git.
copy() {
  mkdir -p "$1/scripts"
  cp -R "${REPO}/bin" "${REPO}/.claude-plugin" "${REPO}/go.mod" "${REPO}/cmd" "${REPO}/internal" "$1/"
  cp "${REPO}/scripts/build.sh" "$1/scripts/"
}
# served <plugin root> <served version, or - for no file> — <root>'s swarm.sh version, with
# SWARM_LATEST_URL a file:// URL of a plugin.json serving <served version> (or of a file that does not
# exist); sets rc and out (its output).
served() {
  local url="${ROOT}/served.json"
  rm -f "${url}"
  [[ "$2" == - ]] || printf '{"name": "swarm-dev", "version": "%s"}\n' "$2" > "${url}"
  rc=0
  (cd "${W}" || exit 1
   env -u HERDR_ENV -u SWARM_PROJECT SWARM_LATEST_URL="file://${url}" \
     bash "$1/bin/swarm.sh" version) < /dev/null > "${ROOT}/out" 2>&1 || rc=$?
  out="$(cat "${ROOT}/out")"
}
# warned — yes when out has the WARNING for 99.0.0 and the update command's line, else no.
warned() {
  if grep -q "^WARNING: swarm-dev 99.0.0 is out; this is ${have}\." <<< "${out}" \
    && grep -qx '  swarm.sh update' <<< "${out}"; then echo yes; else echo no; fi
}

PRE="${CACHE}/swarm-dev-pre/swarm-dev/1.0.0"; copy "${PRE}"
STABLE="${CACHE}/swarm-dev/swarm-dev/1.0.0"; copy "${STABLE}"

# --- What the served version does, from a file:// URL.
for c in "swarm-dev-pre copy:${PRE}" "swarm-dev copy:${STABLE}" "checkout:${REPO}"; do
  name="${c%%:*}"; root="${c#*:}"
  served "${root}" 99.0.0
  check "${name}, 99.0.0 served: exits 0" 0 "${rc}"
  check "${name}, 99.0.0 served: the WARNING and the update command" yes "$(warned)"
  served "${root}" "${have}"
  check "${name}, its own version served: no WARNING" "swarm-dev ${have}" "${out}"
done
served "${REPO}" -
check "failed lookup (no file at the URL): exits 0" 0 "${rc}"
check "failed lookup (no file at the URL): the version line alone" "swarm-dev ${have}" "${out}"

echo
if [[ ${fails} -eq 0 ]]; then echo "all version ref tests passed"; else echo "${fails} version ref test(s) failed"; exit 1; fi
