# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/lifecycle.sh's question_waits, the bash that
# questions.go replaces. Run it from anywhere, with no argument:
# `/bin/bash internal/questionwaits/testdata/record.sh`. It builds the checkout's binary first, as
# question_waits runs its _stuck-rows entry.
#
# It cuts question_waits out of lifecycle.sh and runs it as it is. Each folder here is one case: a
# project root with swarm/ (renamed .swarm/ in the copy each case runs in, since git ignores every
# .swarm folder) holding lead/stuck, lead/seen and agents.tsv; projects/, the session logs; agents,
# herdr's agent list as status hands it over; and a file stub with these lines:
#   now <epoch>      date +%s
#   minutes <n>      question_minutes
#   own <pane>...    own_panes' panes
# _stuck-rows is the real entry, run through bin/swarm.sh in the case's copy, so herdr's list,
# agents.tsv and the session logs reach it as they reach status.
#
# Each row is <case> TAB <stdout>, the stdout Go-quoted without its quotes (\\ \" \t \n \r), as
# strconv.Unquote reads it. questions_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff. A case whose run writes to stderr stops the recording.
# The globals below are read by the function cut from the bash.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

(cd "${root}" && go build -o ./swarm ./cmd/swarm)

# cut_fn <file> <function> — the function's definition from <file>, its first line to the first `}` alone
# on a line.
cut_fn() { sed -n "/^$2() {/,/^}\$/p" "${root}/$1"; }

eval "$(cut_fn bin/lib/lifecycle.sh question_waits)"
eval "$(grep -E '^CO_WRITER_ROLES=' "${root}/bin/lib/lifecycle.sh")"

# stub_rest <key> — the rest of stub's first `<key> ...` line.
stub_rest() { awk -v k="$1" '$1 == k { sub(/^[^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }

date() { stub_rest now; }
own_panes() { stub_rest own | tr ' ' '\n'; }
# binary_run — the real entry, from the case's copy, in an environment of PATH, HOME and TMPDIR alone:
# no project, binary or setting of the caller's reaches it, and so no other checkout's binary runs.
binary_run() { (cd "${CASE_ROOT}" && env -i PATH="${PATH}" HOME="${HOME}" TMPDIR="${TMPDIR:-/tmp}" "${root}/bin/swarm.sh" "$@"); }

# quote <text> — <text> Go-quoted, without its quotes.
quote() { python3 -c 'import json,sys; print(json.dumps(sys.stdin.read())[1:-1])'; }

: > "${out}.new"
for dir in "${here}"/*/; do
  name="$(basename "${dir}")"
  CASE_ROOT="${tmp}/${name}"
  cp -R "${dir}" "${CASE_ROOT}"
  mv "${CASE_ROOT}/swarm" "${CASE_ROOT}/.swarm"
  mkdir -p "${CASE_ROOT}/.claude/swarm"; : > "${CASE_ROOT}/.claude/swarm/config"
  git -C "${CASE_ROOT}" init -q
  LEAD_STUCK="${CASE_ROOT}/.swarm/lead/stuck"; LEAD_SEEN="${CASE_ROOT}/.swarm/lead/seen"
  AGENTS_LOG="${CASE_ROOT}/.swarm/agents.tsv"; CLAUDE_PROJECTS="${CASE_ROOT}/projects"
  CFG_question_minutes="$(stub_rest minutes)"
  got="$(question_waits "$(cat "${CASE_ROOT}/agents")" 2> "${tmp}/err")"
  if [[ -s "${tmp}/err" ]]; then echo "record.sh: ${name} wrote to stderr:" >&2; cat "${tmp}/err" >&2; exit 1; fi
  printf '%s\t%s\n' "${name}" "$(printf '%s' "${got}" | quote)" >> "${out}.new"
done
mv "${out}.new" "${out}"
