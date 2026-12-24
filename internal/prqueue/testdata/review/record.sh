# shellcheck shell=bash
# record.sh — rewrites units.expected.tsv and passes.expected.tsv from bin/lib/lifecycle.sh's
# lead_review_items, lead_merge_shown, lead_unreported, lead_head_wakes, lead_heads and lead_queue, the
# bash the Go in review.go replaces. Run it from anywhere, with no argument:
# `bash internal/prqueue/testdata/review/record.sh`.
#
# The bash it sources is gone: the binary runs these rules now (cmd/swarm/lead_heads.go). To record again,
# run it on a checkout whose bin/lib/lifecycle.sh still defines them.
# passes.expected.tsv's queue-verdicts and heads-held-unread-unseen rows are written by hand: the unread:
# line for s3, and an unread held PR counted as reported under the story's row so its epic's row reads it
# no more, are the Go's, which the bash never did, so a new recording would undo them.
#
# It sources those functions, the heads pass's heads_green, pr_head and held_heads, within
# (bin/lib/merge.sh), and board.sh's protected_holds, dropped_lines_what and merge_rows, with a gate_bin
# that names a swarm binary built from this tree, so ci_gate head is the real one. gh is a stand-in on
# PATH that answers from gh.tsv, in the form testdata/heads/record.sh gives, and logs each call.
#
# In every field, @<n> stands for https://github.com/o/r/pull/<n>, and | splits a list; - is none.
#
# A units.tsv row is <name> TAB <fn> TAB <a1> TAB <a2> TAB <a3>:
#   items: lead_review_items, CFG_merge <a1>, waiting_on_user printing the rows <a2>;
#   shown: lead_merge_shown <a1> <a2> <holds>, <a3> the holds' lines;
#   unreported: lead_unreported <a1> <a2's URLs>;
#   wakes: lead_head_wakes <a1> <a2>, <a3> LEAD_SEEN's lines, or no file for -.
# It prints <name> TAB <out> TAB <rc> per row.
#
# A passes.tsv row is <name> TAB <fn> TAB <merge> TAB <items> TAB <protected> TAB <held> TAB <green>
# TAB <seen> TAB <verdicts>. <fn> is heads (lead_heads) or queue (lead_queue, every line kind but the
# review items' a stub that prints nothing). <merge> is CFG_merge. <items> are the board's review
# items: `k,<slug>,<PRs>,0` a kept story, `r,<name>,<PRs>,<c>` one in review, <name> `epic <slug>`
# for an epic, <PRs> space-separated and <c> 1 for costs: money. waiting_on_user prints a kept row for
# each k and merge_rows' rows for each r, with the holds it was given. <protected> is the board's one
# protected: state line's entries, `<PR URL> <head> <epoch> <what>`, which protected_holds reads, and
# <held>, <green>, <seen> and <verdicts> are LEAD_HELD's, LEAD_GREEN's, LEAD_SEEN's and LEAD_HEADS'
# lines before the call, each file missing for -.
# It prints <name> TAB <out> TAB <rc> TAB <verdicts> TAB <green> TAB <held> TAB <leftover> TAB <calls>:
# what the function printed and its status, the three files after it (a missing one as <none>), the
# lead folder's other file names, and the gh calls, one a line with their arguments tab-joined.
#
# Each output field is Go-quoted without its quotes (\\ \" \t \n \r), as strconv.Unquote reads them.
# review_test.go reads the rows, so it needs no bash. The recorded rows came from this script under
# bash 3.2 (macOS), LC_ALL=C. Run it again only to add a case, and read the diff.
# LEAD_* and CFG_merge are read by the sourced functions.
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
URL="https://github.com/o/r/pull/"
NONE="<none>"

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

# body <file> <function> — the function's definition in bin/lib/<file>: its one line, or its lines up to
# the first `}` line.
body() {
  local one
  one="$(grep -E "^$2\(\) [{].*[}]\$" "${root}/bin/lib/$1" || true)"
  if [[ -n "${one}" ]]; then printf '%s\n' "${one}"; else sed -n "/^$2() [{]/,/^[}]/p" "${root}/bin/lib/$1"; fi
}
eval "$(body merge.sh within)"
for f in heads_green pr_head held_heads lead_review_items lead_merge_shown lead_unreported lead_heads \
  lead_head_wakes lead_queue; do
  eval "$(body lifecycle.sh "${f}")"
done
for f in protected_holds merge_rows dropped_lines_what; do eval "$(body board.sh "${f}")"; done
for f in within heads_green pr_head held_heads lead_review_items lead_merge_shown lead_unreported lead_heads \
  lead_head_wakes lead_queue protected_holds merge_rows dropped_lines_what; do
  declare -F "${f}" > /dev/null || { echo "record.sh: no ${f} in bin/lib" >&2; exit 1; }
done
gate_bin() { printf '%s\n' "${tmp}/swarm"; }
date() {
  case "$*" in
    "-u +%Y-%m-%dT%H:%M:%SZ") echo "${PIN_UTC}" ;;
    +%s) echo "${PIN_EPOCH}" ;;
    *) command date "$@" ;;
  esac
}
# The board: one story file, whose state file holds the case's protected: line.
board() { [[ "$1" != stories ]] || echo "${tmp}/board/s.md"; }
state_path() { STATE_PATH="${tmp}/board/state"; }
fm() { sed -n "s/^$2: *//p" "$1"; }
# lead_queue's other lines, and its board reads: no story is held or escalated.
get_fm() { :; }
is_escalated() { return 1; }
idle_warned() { :; }
for f in no_agent_lines stop_lines review_idle_lines plan_lines stuck_lines pr_lines queue_dropped_lines \
  restack_lines main_red_lines reported_lines sign_blocked_lines unpushed_lines; do eval "${f}() { :; }"; done

# waiting_on_user [holds] — UNIT_ROWS for a units row, else a kept row or merge_rows' rows per item.
waiting_on_user() {
  local kind name prs c i=0 tag
  if [[ -n "${UNIT_ROWS:-}" ]]; then list "${UNIT_ROWS}"; return 0; fi
  while IFS=, read -r kind name prs c; do
    i=$((i + 1))
    if [[ "${kind}" == k ]]; then echo "  kept: ${name} ${prs} (not reviewed)"; continue; fi
    printf 'prs: %s\n' "${prs}" > "${tmp}/board/item${i}.md"
    tag=""; [[ "${c}" != 1 ]] || tag=" (costs money)"
    merge_rows "${tmp}/board/item${i}.md" "${name}" "${1:-}" "${tag}"
  done < <(list "${ITEMS}")
}

LEAD_PRS_WAIT=1
LEAD_DIR="${tmp}/lead"
LEAD_SEEN="${LEAD_DIR}/seen"
LEAD_GREEN="${LEAD_DIR}/green"
LEAD_HEADS="${LEAD_DIR}/heads"
LEAD_MERGES="${LEAD_DIR}/merges"
LEAD_HELD="${LEAD_DIR}/held"

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# fq <path> — the file's bytes Go-quoted, a trailing newline kept, or <none> when it is not there.
fq() { local v; if [[ -f "$1" ]]; then v="$(cat "$1"; echo x)"; q "${v%x}"; else printf '%s' "${NONE}"; fi; }

# list <field> — a |-separated field's items, one a line; nothing for -.
list() { [[ "$1" == - ]] || printf '%s\n' "${1//|/$'\n'}"; }

# lines <field> <file> — the field's lines to file, or no file for -.
lines() { rm -f "$2"; [[ "$1" == - ]] || list "$1" > "$2"; }

# expand <row> — the row with each @<n> as its PR's URL.
expand() { printf '%s\n' "$1" | sed -E "s#@([0-9]+)#${URL}\\1#g"; }

while IFS= read -r -u 3 row; do
  IFS=$'\t' read -r name fn a1 a2 a3 <<< "$(expand "${row}")"
  rm -rf "${LEAD_DIR}"; mkdir -p "${LEAD_DIR}"
  UNIT_ROWS=""; CFG_merge=human; rc=0
  case "${fn}" in
    items) CFG_merge="${a1}"; UNIT_ROWS="${a2}"; [[ "${a2}" != - ]] || UNIT_ROWS=" "
      out="$(lead_review_items && echo x)" || rc=$? ;;
    shown) holds=""; [[ "${a3}" == - ]] || holds="${a3//|/$'\n'}"
      out="$(lead_merge_shown "${a1}" "${a2}" "${holds}" && echo x)" || rc=$? ;;
    unreported) urls=(); while IFS= read -r u; do urls+=("${u}"); done < <(list "${a2}")
      out="$(lead_unreported "${a1}" "${urls[@]}" && echo x)" || rc=$? ;;
    wakes) lines "${a3}" "${LEAD_SEEN}"; out="x"; lead_head_wakes "${a1}" "${a2}" || rc=$? ;;
  esac
  printf '%s\t%s\t%s\n' "${name}" "$(q "${out%x}")" "${rc}"
done 3< "${here}/units.tsv" > "${here}/units.expected.tsv"

while IFS= read -r -u 3 row; do
  IFS=$'\t' read -r name fn merge items protected held green seen verdicts <<< "$(expand "${row}")"
  rm -rf "${LEAD_DIR}" "${tmp}/board"; mkdir -p "${LEAD_DIR}" "${tmp}/board"; : > "${GH_LOG}"
  : > "${tmp}/board/s.md"
  [[ "${protected}" == - ]] || printf 'protected: %s\n' "${protected//|/ | }" > "${tmp}/board/state"
  lines "${held}" "${LEAD_HELD}"; lines "${green}" "${LEAD_GREEN}"; lines "${seen}" "${LEAD_SEEN}"
  lines "${verdicts}" "${LEAD_HEADS}"
  CFG_merge="${merge}"; ITEMS="${items}"; LEAD_KNOWN=""; rc=0
  case "${fn}" in
    heads) out="$(lead_heads && echo x)" || rc=$? ;;
    queue) out="$(lead_queue && echo x)" || rc=$? ;;
  esac
  left=""
  for f in "${LEAD_DIR}"/* "${LEAD_DIR}"/.[!.]*; do
    [[ -e "${f}" ]] || continue
    case "${f##*/}" in seen | green | heads | held) ;; *) left+="${left:+$'\n'}${f##*/}" ;; esac
  done
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "${name}" "$(q "${out%x}")" "${rc}" "$(fq "${LEAD_HEADS}")" \
    "$(fq "${LEAD_GREEN}")" "$(fq "${LEAD_HELD}")" "$(q "${left}")" "$(fq "${GH_LOG}")"
done 3< "${here}/passes.tsv" > "${here}/passes.expected.tsv"
