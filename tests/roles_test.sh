#!/usr/bin/env bash
# roles_test.sh — every role swarm.sh policy knows is started by something: a `swarm.sh agent` line in
# commands/*.md that passes it literally, a role `x` in a command file whose agent line takes
# <role>, a start_agent call in bin/swarm.sh, bin/binary.sh or bin/lib/*.sh that passes it literally, a start.Request
# in the module's Go (cmd/swarm and internal/) that names it (Role: "<role>"), or
# `swarm.sh _role` for a fixture story. A role the policy knows that nothing starts is dead weight, or a missing caller.
# And every role one of those starts is one the policy knows, or its start dies.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${tmp}"' EXIT
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"   # under its own root, so parallel runs share no ~/.claude

# The test's own project, so `swarm.sh policy` runs from outside the repo.
mkdir -p "${tmp}/docs/stories" "${tmp}/.claude/swarm"
printf '%s\n' "sonnet_share = 4" "escalate_after = 2" > "${tmp}/.claude/swarm/config"
swarm() { (cd "${tmp}" && env -u HERDR_ENV -u SWARM_PROJECT bash "${SWARM}" "$@" 2>&1); }

# The roles come from the die text of an unknown role, which lists them all: "unknown role 'x' (a b c)".
roles="$({ swarm policy no-such-role || true; } | sed -n "s/^.*unknown role 'no-such-role' (\(.*\))\$/\1/p" | tr ' ' '\n')"
[[ -n "${roles}" ]] || { echo "FAIL swarm.sh policy no-such-role listed no roles"; exit 1; }

reached=""   # one role per line
# shellcheck disable=SC2016 # the backticks are Markdown's, matched literally
# The fourth word after `swarm.sh agent` (or start_agent) is the role; a literal one counts.
# A command file is read without its <!-- --> comments, and bash without its comments, whole-line or
# trailing (" # ..."), so a comment that names start_agent starts no role.
for f in "${REPO}"/commands/*.md; do
  md="$(perl -0pe 's/<!--.*?-->//gs' "${f}")"
  reached+=$'\n'"$(sed -n 's/.*swarm\.sh agent \([^ `]*\) \([^ `]*\) \([^ `]*\) \([a-z-]*\)\([ `].*\)\{0,1\}$/\4/p' <<< "${md}")"
  if grep -q 'swarm\.sh agent .*<role>' <<< "${md}"; then
    reached+=$'\n'"$(grep -o 'role `[a-z-]*`' <<< "${md}" | sed 's/role `\(.*\)`/\1/' || true)"
  fi
done
reached+=$'\n'"$(cat "${SWARM}" "${REPO}/bin/binary.sh" "${REPO}"/bin/lib/*.sh | grep -v '^[[:space:]]*#' | sed 's/[[:space:]]#.*$//' \
  | sed -n 's/.*start_agent \([^ ]*\) \([^ ]*\) \([^ ]*\) \([a-z-]*\)\( .*\)\{0,1\}$/\4/p')"
# The Go's start calls: a start.Request literal in cmd/swarm's or internal/'s Go (their tests left out) that
# names its role, as internal/reviewagent's start does.
reached+=$'\n'"$(find "${REPO}/cmd/swarm" "${REPO}/internal" -name '*.go' ! -name '*_test.go' -exec cat {} + \
  | grep -o 'start\.Request{[^}]*Role: "[a-z-]*"' | sed 's/.*Role: "\([a-z-]*\)"$/\1/' || true)"

# _role for one fixture story per arm of story_role. With sonnet_share = 4, slug e4-f marked easy: true
# lands in the code-sonnet sample and slug e4-a does not. escalate_after is set too, so its default can change.
story() { # <slug> <front-matter line>... — write the story, add its _role to reached
  local s="$1" out; shift
  { echo ---; echo "status: ready"; printf '%s\n' "$@"; echo ---; } > "${tmp}/docs/stories/${s}.md"
  if ! out="$(swarm _role "${s}")"; then
    echo "FAIL _role ${s} ($*) failed: ${out}"; exit 1
  fi
  reached+=$'\n'"${out}"
}
story e4-a "kind: code"
story e4-a "kind: code" "risk: high"
story e4-f "kind: code" "easy: true"
story a "kind: docs"
story a "kind: chore"
story a "kind: code" "attempts: 2"

fails=0
# Every role swarm.sh lists is one policy answers for, as "<cli> <model> <effort>". A listed role
# with no line of that shape fails here.
for r in ${roles}; do
  if out="$(swarm policy "${r}")" && [[ "${out}" =~ ^[a-z]+\ [a-z0-9.-]+\ [a-z]+$ ]]; then
    echo "ok   swarm.sh policy ${r} prints ${out}"
  else echo "FAIL ${r}: swarm.sh policy ${r} should print '<cli> <model> <effort>', got '${out}'"; fails=$((fails + 1)); fi
done
# /epic's reviewer is epic-review, /hld's roles are hld and hld-review, and /plan-hld's decomposer is
# hld-lead: each is listed, and `swarm.sh policy` answers for it.
for rp in "epic-review:claude fable xhigh" "hld:claude fable high" "hld-review:claude fable xhigh" \
  "hld-lead:claude fable xhigh"; do
  r="${rp%%:*}"; out=""
  if grep -qx -- "${r}" <<< "${roles}" && out="$(swarm policy "${r}")" && [[ "${out}" == "${rp#*:}" ]]; then
    echo "ok   ${r} is listed, and swarm.sh policy ${r} prints ${out}"
  else echo "FAIL ${r}: want it listed, and swarm.sh policy ${r} to print '${rp#*:}', got '${out}'"; fails=$((fails + 1)); fi
done
for r in ${roles}; do
  if grep -qx -- "${r}" <<< "${reached}"; then
    echo "ok   ${r} is reached"
  else
    echo "FAIL ${r}: no command, start_agent call or _role starts it"; fails=$((fails + 1))
  fi
done
# The other way: every role something starts is one swarm.sh policy lists, since a start of a role
# policy does not know dies at the start.
while IFS= read -r r; do
  [[ -n "${r}" ]] || continue
  if grep -qx -- "${r}" <<< "${roles}"; then
    echo "ok   ${r}, which something starts, is listed"
  else
    echo "FAIL ${r}: something starts it, but swarm.sh policy does not list it"; fails=$((fails + 1))
  fi
done < <(sort -u <<< "${reached}")
if [[ ${fails} -gt 0 ]]; then echo "${fails} failed"; exit 1; fi
echo "all passed"
