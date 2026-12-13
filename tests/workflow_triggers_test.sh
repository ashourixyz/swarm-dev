#!/usr/bin/env bash
# workflow_triggers_test.sh — no workflow under .github/workflows/ runs on ready_for_review.
# A story PR opens as a draft, and every job already runs on its head; its review's pass marks it ready.
# A workflow that runs on ready_for_review starts again on that passed head: it doubles CI, a timing
# flake there turns a passed head red, and swarm.sh merge refuses a pending head. If someone puts
# ready_for_review back into a workflow's types, this fails and names the file.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${tmp}"' EXIT
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0

# lists_ready <file>: true when the file names ready_for_review outside a comment, in a [flow] list or
# a block list. A comment that says why the type is left out does not count.
lists_ready() {
  grep -qw 'ready_for_review' <<<"$(sed -E 's/(^|[[:space:]])#.*$//' "$1")"
}

# Self-check: the reader must find the type in both YAML list forms and pass a comment that names it,
# or the real check below passes, or fails, whatever the workflows say.
printf 'on:\n  pull_request:\n    types: [opened, synchronize, ready_for_review]\n' >"${tmp}/flow.yml"
printf 'on:\n  pull_request:\n    types:\n      - opened\n      - ready_for_review # marked ready\n' >"${tmp}/block.yml"
printf 'on:\n  pull_request:\n    # Not ready_for_review: it would run again.\n    types: [opened, synchronize]  # no ready_for_review\n' >"${tmp}/comment.yml"
for f in flow block; do
  if lists_ready "${tmp}/${f}.yml"; then echo "ok   the reader finds ready_for_review in a ${f} list"
  else echo "FAIL the reader misses ready_for_review in a ${f} list"; fails=$((fails + 1)); fi
done
if lists_ready "${tmp}/comment.yml"; then echo "FAIL the reader counts ready_for_review in a comment"; fails=$((fails + 1))
else echo "ok   the reader passes ready_for_review in a comment"; fi

# The real workflows. A glob that matched nothing would pass vacuously, so ci.yml must be among them.
seen=0 ci=no
for f in "${ROOT}"/.github/workflows/*.yml "${ROOT}"/.github/workflows/*.yaml; do
  [ -f "${f}" ] || continue
  seen=$((seen + 1))
  rel="${f#"${ROOT}/"}"
  [ "${rel}" != .github/workflows/ci.yml ] || ci=yes
  if lists_ready "${f}"; then
    echo "FAIL ${rel} lists ready_for_review: marking a reviewed draft ready would run it again on a head CI already passed"
    fails=$((fails + 1))
  fi
done
if [ "${ci}" = yes ]; then echo "ok   ${seen} workflows read, ci.yml among them"
else echo "FAIL the workflow glob did not reach .github/workflows/ci.yml (${seen} files read)"; fails=$((fails + 1)); fi
[ "${fails}" -gt 0 ] || echo "ok   no workflow lists ready_for_review"

exit $((fails > 0))
