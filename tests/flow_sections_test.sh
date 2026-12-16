#!/usr/bin/env bash
# flow_sections_test.sh — flow runs its Go sections by their markers, bin/sections/flow/<name>, in
# name order. A marker dropped into a copy of bin/ makes the fixture section run, printing its context
# under its own `## <name>` line among the shipped sections, with no other file changed; a section
# that passes shows no error line, and the next heading follows. The fail fixture, given its marker
# too, fails through Input.Fail: flow prints its message under its heading and no exit line, and the
# sections after it still run. The fixture's exit 3 is its error, and so is its exit 2; flow exits 1
# when a section failed. Each section sees SWARM_GH_STATE name an empty file under TMPDIR, which hands
# gh's spent hourly limit from one section to the next, and which flow removes when it ends. The
# fixture sections run through the binary (SWARMDEV_BIN, which make test sets).
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
[[ -n "${SWARMDEV_BIN:-}" && -x "${SWARMDEV_BIN}" ]] || { echo "FAIL SWARMDEV_BIN names no binary: run this under make test"; exit 1; }
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${dir}"' EXIT
export CLAUDE_CONFIG_DIR="${dir}/claude-config"   # under its own root, so parallel runs share no ~/.claude
mkdir -p "${dir}/plugin" "${dir}/repo/.swarm"
cp -R "${REPO}/bin" "${REPO}/docs" "${dir}/plugin/"; copy_lists "${REPO}" "${dir}/plugin"
git -C "${dir}/repo" init -q
markers="${dir}/plugin/bin/sections/flow"
: > "${markers}/fixture"

fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}
flow() { (cd "${dir}/repo" && env -u HERDR_ENV -u SWARM_PROJECT "$@" bash "${dir}/plugin/bin/swarm.sh" flow --since 2026-10-01 --epic "${epic}" 2>/dev/null); }
block() { sed -n "/^## $1\$/,/^\$/p" <<< "$2" | sed '1d;/^$/d'; }   # <name> <output>: the section's lines
marker_names() { local m; for m in "${markers}"/*; do echo "${m##*/}"; done; }   # the copy's markers, a line each
# marked <output>: its headings of sections with a marker in the copy, in the order flow printed them.
# A heading with no marker in the copy is left out.
marked() { grep '^## ' <<< "$1" | sed 's/^## //' | grep -Fx -f <(marker_names) | tr '\n' ' ' || true; }
# sorted_markers: the copy's markers in name order, as marked prints them.
sorted_markers() { marker_names | LC_ALL=C sort | tr '\n' ' '; }

epic=e1
out="$(flow)" && code=0 || code=$?
check "with the shipped markers and the fixture's, every section passing, flow exits 0" "${code}" 0
check "the dropped-in marker's section prints its context, with the window, under its name" \
  "$(block fixture "${out}" | sed -n 1,3p)" "$(printf '%s\n' "since = 2026-10-01" "until = 9999-12-30" "epic = e1")"
check "each marker's section runs in name order, the dropped-in one among them" "$(marked "${out}")" "$(sorted_markers)"
check "the copy differs from bin/ by that marker alone" "$(diff -rq -x __pycache__ "${REPO}/bin" "${dir}/plugin/bin" || true)" \
  "Only in ${markers}: fixture"
# With no rows, deps or stories, the fixture's last line is its row count.
check "a section that passes shows no error line, and the next heading follows" \
  "$(sed -n '/^## fixture$/,/^## /p' <<< "${out}" | tail -3 | sed '$s/^## .*/## <next>/')" "$(printf '%s\n' "rows = 0" "" "## <next>")"

: > "${markers}/fail_fixture"
epic=exit-3
out="$(flow)" && code=0 || code=$?
check "the fail fixture prints its message under its heading, and no exit line" "$(block fail_fixture "${out}")" "error: fail_fixture: boom"
check "the sections after it still run, every marker's heading in name order" "$(marked "${out}")" "$(sorted_markers)"
check "the fixture's exit 3 is its error, under its heading" "$(block fixture "${out}" | tail -1)" "error: fixture: exit 3"
check "flow exits 1 when a section failed" "${code}" 1

epic=exit-2
out="$(flow SWARM_FLOW_SECTIONS=fixture)" && code=0 || code=$?
check "the fixture's exit 2 is its error, under its heading" "$(block fixture "${out}" | tail -1)" "error: fixture: exit 2"
check "flow exits 1 when the fixture exited 2" "${code}" 1

epic=e1
out="$(flow SWARM_FLOW_SECTIONS="fail_fixture fixture")" && code=0 || code=$?
check "a section that fails through Fail prints its message under its heading, then the next section runs" \
  "$(sed -n 1,6p <<< "${out}")" "$(printf '%s\n' "## fail_fixture" "error: fail_fixture: boom" "" "## fixture" "since = 2026-10-01" "until = 9999-12-30")"
check "flow exits 1 when a section failed through Fail" "${code}" 1

# The gh state file: flow_sections makes it empty under TMPDIR for the run and removes it after, here
# after a run a section failed. With epic gh the fixture calls gh api rate_limit once; the stub logs
# where the file SWARM_GH_STATE names is, whether it is a file and its size, then answers with the
# hourly limit spent. The second fixture then takes the spent limit from the file and makes no call.
LIMIT='gh: API rate limit exceeded for user ID 1. (HTTP 403)'
mkdir -p "${dir}/tmp" "${dir}/ghbin"
{ echo '#!/bin/sh'; echo "LOG='${dir}/gh.log' LIMIT='${LIMIT}'"; cat <<'STUB'; } > "${dir}/ghbin/gh"
case "$*" in
"api rate_limit")
  if [ -f "${SWARM_GH_STATE:-}" ]; then f=file; s="$(wc -c < "${SWARM_GH_STATE}" | tr -d ' ')"; else f=none; s=-; fi
  echo "$(dirname "${SWARM_GH_STATE:-unset}") ${f} ${s}" >> "${LOG}"
  echo "${LIMIT}" >&2; exit 1 ;;
*) exit 1 ;;
esac
STUB
chmod +x "${dir}/ghbin/gh"
epic=gh
out="$(flow TMPDIR="${dir}/tmp" PATH="${dir}/ghbin:${PATH}" SWARM_GH_CACHE= SWARM_FLOW_SECTIONS="fail_fixture fixture fixture")" && code=0 || code=$?
check "a section sees SWARM_GH_STATE name an empty file under TMPDIR" "$(cat "${dir}/gh.log")" "${dir}/tmp file 0"
check "the next section takes the limit the first spent from that file, and makes no call" \
  "$(grep '^gh error = ' <<< "${out}" | tr '\n' '|')" \
  "gh error = gh api rate_limit: ${LIMIT}|gh error = gh api rate_limit: not tried: ${LIMIT}|"
check "flow removes the gh state file when the run ends, failed or not" "$(ls -A "${dir}/tmp")" ""
check "flow still exits 1 after removing it" "${code}" 1

[[ ${fails} -eq 0 ]] || { echo "${out}"; echo "${fails} failed"; exit 1; }
echo "all passed"
