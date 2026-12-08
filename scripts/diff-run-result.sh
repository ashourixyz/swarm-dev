#!/usr/bin/env bash
# diff-run-result.sh — the diff-run job's check: exit 0 only when every job it needs succeeded.
# It reads the needs context (GitHub's toJSON(needs)) from the NEEDS variable, and names each job
# that did not succeed. An empty or unreadable context fails: a check that sees nothing proves nothing.
set -euo pipefail
: "${NEEDS:?diff-run-result: NEEDS holds no needs context}"
jq -e 'length > 0' <<< "${NEEDS}" > /dev/null || { echo "diff-run-result: the needs context names no job" >&2; exit 1; }
bad="$(jq -r 'to_entries[] | select(.value.result != "success") | "\(.key): \(.value.result)"' <<< "${NEEDS}")"
if [[ -n "${bad}" ]]; then
  echo "diff-run-result: these jobs did not succeed:" >&2
  echo "${bad}" >&2
  exit 1
fi
echo "every diff-run job succeeded"
