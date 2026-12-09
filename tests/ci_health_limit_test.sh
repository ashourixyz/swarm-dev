#!/usr/bin/env bash
# ci_health_limit_test.sh — `swarm.sh flow`'s ci_health, a Go section, hands gh's spent hourly limit
# to the .py sections after it, through the file SWARM_GH_STATE names. flow runs ci_health, then
# merge_ins (SWARM_FLOW_SECTIONS, which flow splits on spaces), over two merged PRs built on
# 2020-01-01: #1 (story a) with no merge-in, and #2 (story b) with one. The gh stub answers outcomes'
# pr list, and every REST call with the hourly limit spent, logging each REST call. ci_health's first
# call, its read of #1, spends the limit, so ci_health calls nothing more, and merge_ins, whose first
# call would read #2, makes no call and leaves #2 out as not tried.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
export SWARM_GH_CACHE=""   # every read goes to the stub
dir="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${dir}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${dir}"' EXIT
export CLAUDE_CONFIG_DIR="${dir}/claude-config"   # under its own root, so parallel runs share no ~/.claude
P="${dir}/repo"; U=https://github.com/o/r/pull
mkdir -p "${P}/.swarm" "${P}/docs/stories" "${dir}/bin"
git -C "${P}" init -q
for s in a b; do
  printf -- '---\nkind: code\nstatus: ready\n---\n' > "${P}/docs/stories/${s}.md"
  printf '2020-01-01\tcode\t%s\tclaude\topus\thigh\t-\n' "${s}" >> "${P}/.swarm/agents.tsv"
done
LIMIT='gh: API rate limit exceeded for user ID 1. (HTTP 403)'
{ echo '#!/bin/sh'; echo "LOG='${dir}/rest.log' U='${U}' LIMIT='${LIMIT}'"; cat <<'STUB'; } > "${dir}/bin/gh"
case "$*" in
"pr list --head story/a "*) printf '%s/1\tMERGED\t2020-01-01T11:00:00Z\t2020-01-01T10:00:00Z\t0\n' "$U" ;;
"pr list --head story/b "*) printf '%s/2\tMERGED\t2020-01-01T12:00:00Z\t2020-01-01T10:00:00Z\t1\n' "$U" ;;
"api "*|"run "*) echo "$*" >> "$LOG"; echo "$LIMIT" >&2; exit 1 ;;
*) exit 1 ;;
esac
STUB
chmod +x "${dir}/bin/gh"
: > "${dir}/rest.log"

out="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT SWARM_FLOW_SECTIONS="ci_health merge_ins" PATH="${dir}/bin:${PATH}" \
  bash "${SWARM}" flow --since 2020-01-01 --until 2020-01-01 2>&1)" || true
fails=0
check() { # <name> <output> <exact expected output>
  if [[ "$2" == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$3") <(echo "$2") || true; fails=$((fails + 1)); fi
}
check "ci_health makes its first REST call, the read of #1, and gh's answer spends the limit" \
  "$(head -1 "${dir}/rest.log")" "api repos/o/r/pulls/1"
check "after it, neither ci_health nor merge_ins makes a REST call" "$(cat "${dir}/rest.log")" "api repos/o/r/pulls/1"
check "merge_ins runs, and leaves #2 out as not tried, with the limit ci_health spent" \
  "$(grep '^merge ins: left out ' <<< "${out}")" "merge ins: left out ${U}/2: gh api repos/o/r/pulls/2: not tried: ${LIMIT}"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; echo "${out}"; exit 1; }
echo "all passed"
