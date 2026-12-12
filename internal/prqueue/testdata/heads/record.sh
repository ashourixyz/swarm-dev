# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/lifecycle.sh's pr_head, heads_green and held_heads, the
# bash the Go in heads.go replaces. Run it from anywhere, with no argument:
# `bash internal/prqueue/testdata/heads/record.sh`.
#
# The bash it sources is gone: the binary runs these rules now (cmd/swarm/lead_heads.go). To record again,
# run it on a checkout whose bin/lib/lifecycle.sh still defines them.
#
# It sources those three functions and within (bin/lib/merge.sh), with a gate_bin that names a swarm
# binary built from this tree, so heads_green's ci_gate head is the real one. gh is a stand-in on PATH
# that answers from gh.tsv and logs each call. A gh.tsv row is <key> TAB <exit> TAB <mode> TAB <stdout>:
# the key is pr/<owner/repo>/<n> for `gh pr view <n> --repo <owner/repo> ...` and the last argument (an
# API path) for `gh api ...`; gh prints <stdout> and a newline when it is not empty, then exits <exit>,
# writing `gh: boom` to stderr for a non-zero exit. Mode hang sleeps first, past LEAD_PRS_WAIT. A call
# with no row fails as a 404, as GitHub does for a merge ref or a folder that is not there.
# protected_holds urls prints the case's hold URLs, and date prints the pinned times below.
#
# A cases.tsv row is <name> TAB <function> TAB <args> TAB <fresh> TAB <green> TAB <held>, where <args>,
# <green> and <held> are |-separated lists and - is none. <args> are the function's arguments (for
# pr_head its one URL, for held_heads the hold URLs), <fresh> sets LEAD_FRESH, <green> is LEAD_GREEN's
# lines and <held> the hold URLs of a held_heads pass run first, whose LEAD_KNOWN heads_green takes.
#
# It prints one row per case: <name> TAB <out> TAB <rc> TAB <cached> TAB <red> TAB <green.new> TAB
# <merges> TAB <held> TAB <known> TAB <calls>, each Go-quoted without its quotes (\\ \" \t \n \r), as
# strconv.Unquote reads them. <out> is what the function printed, <rc> its status, <cached> and <red>
# LEAD_CACHED and LEAD_RED, then the files' contents, LEAD_KNOWN after the call, and the gh calls, one
# a line with their arguments tab-joined. heads_test.go reads the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
# LEAD_* are read by the sourced functions.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
(cd "${root}" && go build -o "${tmp}/swarm" ./cmd/swarm)
# No setting of the shell's reaches the run: a poll cache it names would answer ci_gate's reads.
while IFS= read -r v; do unset "${v}"; done < <(compgen -v SWARM_)

# The pinned times: date -u's G line time, and date +%s's epoch, the same instant.
PIN_UTC="2026-12-12T09:00:00Z"
PIN_EPOCH=1797066000

mkdir -p "${tmp}/bin"
cat > "${tmp}/bin/gh" <<'GHEOF'
#!/bin/bash
(IFS=$'\t'; printf '%s\n' "$*") >> "${GH_LOG}"
if [[ "$1" == pr ]]; then key="pr/$5/$3"; else key="${*: -1}"; fi
while IFS=$'\t' read -r k code mode out; do
  [[ "${k}" == "${key}" ]] || continue
  [[ "${mode}" != hang ]] || sleep 5
  [[ -z "${out}" ]] || printf '%s\n' "${out}"
  [[ "${code}" == 0 ]] || echo "gh: boom" >&2
  exit "${code}"
done < "${GH_TABLE}"
echo "gh: Not Found (HTTP 404)" >&2
exit 1
GHEOF
chmod +x "${tmp}/bin/gh"
export PATH="${tmp}/bin:${PATH}" GH_TABLE="${here}/gh.tsv" GH_LOG="${tmp}/calls"

eval "$(sed -n '/^within() {/,/^}/p' "${root}/bin/lib/merge.sh")"
eval "$(sed -n '/^heads_green() {/,/^}/p' "${root}/bin/lib/lifecycle.sh")"
eval "$(sed -n '/^pr_head() {/,/^}/p' "${root}/bin/lib/lifecycle.sh")"
eval "$(sed -n '/^held_heads() {/,/^}/p' "${root}/bin/lib/lifecycle.sh")"
gate_bin() { printf '%s\n' "${tmp}/swarm"; }
protected_holds() { [[ "$1" == urls ]] && printf '%s' "${HOLDS}"; }
date() {
  case "$*" in
    "-u +%Y-%m-%dT%H:%M:%SZ") echo "${PIN_UTC}" ;;
    +%s) echo "${PIN_EPOCH}" ;;
    *) command date "$@" ;;
  esac
}
LEAD_PRS_WAIT=1
LEAD_DIR="${tmp}/lead"
LEAD_GREEN="${LEAD_DIR}/green"
LEAD_MERGES="${LEAD_DIR}/merges"
LEAD_HELD="${LEAD_DIR}/held"

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# file <path> — the file's bytes, a trailing newline kept, or nothing when it is not there.
file() { if [[ -f "$1" ]]; then cat "$1"; fi; }

# fq <path> — the file's bytes Go-quoted, a trailing newline kept: the x stops $( ) dropping it.
fq() { local v; v="$(file "$1"; echo x)"; q "${v%x}"; }

# list <field> — a |-separated field's items, one a line; nothing for -.
list() { [[ "$1" == - ]] || printf '%s\n' "${1//|/$'\n'}"; }

while IFS=$'\t' read -r -u 3 name fn args fresh green held; do
  rm -rf "${LEAD_DIR}"; mkdir -p "${LEAD_DIR}"; : > "${GH_LOG}"
  [[ "${green}" == - ]] || list "${green}" > "${LEAD_GREEN}"
  LEAD_KNOWN=""; LEAD_CACHED=""; LEAD_RED=""; LEAD_FRESH=""
  if [[ "${held}" != - ]]; then HOLDS="$(list "${held}")"$'\n'; held_heads; fi
  HOLDS=""; [[ "${args}" == - ]] || HOLDS="$(list "${args}")"$'\n'
  urls=(); while IFS= read -r u; do urls+=("${u}"); done < <(list "${args}")
  [[ "${fresh}" == 0 ]] || LEAD_FRESH=1
  rc=0
  # pr_head prints its line, so it runs in $( ), with an x after it to keep the last newline; the
  # other two set variables, so they run in this shell and print nothing.
  out="x"
  case "${fn}" in
    pr_head) out="$(pr_head "${urls[0]}" && echo x)" || rc=$? ;;
    heads_green) heads_green ${urls[@]+"${urls[@]}"} || rc=$? ;;
    held_heads) held_heads || rc=$? ;;
  esac
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "${name}" "$(q "${out%x}")" "${rc}" "$(q "${LEAD_CACHED}")" \
    "$(q "${LEAD_RED}")" "$(fq "${LEAD_GREEN}.new")" "$(fq "${LEAD_MERGES}")" "$(fq "${LEAD_HELD}")" \
    "$(q "${LEAD_KNOWN}")" "$(fq "${GH_LOG}")"
done 3< "${here}/cases.tsv" > "${here}/expected.tsv"
