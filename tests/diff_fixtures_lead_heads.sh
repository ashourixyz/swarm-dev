# shellcheck shell=bash
# diff_fixtures_lead_heads.sh — tests/diff_run.sh's body fixtures for the heads pass's entries
# (cmd/swarm/lead_heads.go): _lead-events, _lead-merged, _heads-green, _lead-heads and _review-lines.
# Each runs the tree's binary with the frame set here, never through swarm.sh, whose own
# start runs awk (bin/swarm.sh's SWARM_SLEEP_SCALE check), so tests/nopy_list.txt can bar python3, awk,
# sed, perl and curl for them. lhb_body's script runs the entry on a copy of a small project, checks its
# exit and what it printed or wrote with bash's own tests, removes the copy, and prints the fixture's
# FX_EXPECT line only when every check held and the entry said nothing on stderr.
# gh is the script's own stub, first on PATH: `pr view` gives PR 7's head, and every other call fails. So
# no call goes through diff_run.sh's shims, and a ci_gate read fails as an error, which reads as unread.
# SWARMDEV_HOME names a stub plugin root whose bin/swarm.sh answers what an older tree's binary asks (_lead-reads
# holds and dropped-what, _next-reads rows) with fixed lines; this tree's reads them in process, the hold off
# story s's board-state file. Neither stub starts a program.
# The real bridges keep their cover in tests/diff_fixtures_lead_prs.sh, which runs wait --lead.
# A tree with no marker for the entry, such as one from before these entries, prints the FX_EXPECT line
# alone. So both trees match, and the run shows only whether the head's entries start a program they must not.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# LHB_H: PR 7's head. LHB_URL: PR 7 of o/r. LHB_WHAT: the hold on it, dropped base lines.
LHB_H=1111111111111111111111111111111111111111
LHB_URL=https://github.com/o/r/pull/7
LHB_WHAT="dropped base lines: 2, first a.sh: x"
# LHB_SHOWN: story s's merge: line as the queue prints it, held for LHB_WHAT.
LHB_SHOWN="merge: s ${LHB_URL} (held: ${LHB_WHAT}; exit: the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand)"

# lhb_world — ${ROOT}/w, a git project whose story s is in review on LHB_URL, which its board-state file holds
# for LHB_WHAT; ${ROOT}/home, the stub plugin root, whose swarm.sh holds it too, says every what is a dropped-lines one, and gives each
# file the one row merge_rows gives s; ${ROOT}/stub/gh, the gh stub; and ${ROOT}/body.sh, lhb_body's script.
lhb_world() {
  local w="${ROOT}/w"
  mkdir -p "${w}/docs/stories" "${w}/.swarm/lead" "${w}/.swarm/board-state/stories" "${ROOT}/home/bin" "${ROOT}/stub"
  git -C "${w}" init -q
  printf -- '---\nkind: code\nstatus: review\nprs: %s\n---\n\n# s\n' "${LHB_URL}" > "${w}/docs/stories/s.md"
  echo "protected: ${LHB_URL} ${LHB_H} 1790000000 ${LHB_WHAT}" > "${w}/.swarm/board-state/stories/s"
  : > "${w}/.swarm/events.tsv"
  # The heads pass's read of the PR's review threads gets none open, at the head.
  # shellcheck disable=SC2016 # the stub's own sh expands $1 and $2
  printf '#!/bin/sh\ncase "$1 $2" in\n  "pr view") echo "%s OPEN main 1" ;;\n  "api graphql") echo '"'"'{"data":{"repository":{"pullRequest":{"headRefOid":"%s","reviewThreads":{"pageInfo":{"hasNextPage":false,"endCursor":""},"nodes":[]}}}}}'"'"' ;;\n  *) exit 1 ;;\nesac\n' "${LHB_H}" "${LHB_H}" > "${ROOT}/stub/gh"
  chmod +x "${ROOT}/stub/gh"
  {
    printf "H='hold\t%s %s'\nR='row\t  awaiting your merge (dropped base lines): s %s'\n" "${LHB_URL}" "${LHB_WHAT}" "${LHB_URL}"
    # shellcheck disable=SC2016 # the stub's own bash expands these
    printf '%s\n' 'case "$1 $2" in' \
      '  "_lead-reads holds") printf "%s\n" "${H}" ;;' \
      '  "_lead-reads dropped-what") shift 2; for a in "$@"; do printf "dropped-what\t0\n"; done ;;' \
      '  "_next-reads rows") shift 2; [ "$1" != --holds ] || shift 2; for f in "$@"; do printf "item\t%s\n%s\n" "${f}" "${R}"; done ;;' \
      '  *) printf "stub swarm.sh: no answer for %s\n" "$*" >&2; exit 1 ;;' \
      'esac'
  } > "${ROOT}/home/bin/swarm.sh"
  lhb_script
}

# lhb_script — ${ROOT}/body.sh <binary> <entry> <root>: run <entry> on a copy of <root>/w, then check it.
lhb_script() {
  cat > "${ROOT}/body.sh" <<'BODY'
bin="$1"; entry="$2"; R="$3"; w="${R}/run"; L="${R}/run/.swarm/lead"; rc=0; out=""; ok=""
cp -Rp "${R}/w" "${w}"
export SWARMDEV_HOME="${R}/home" SWARMDEV_PROJECT="${w}" SWARMDEV_BOARD="${w}/docs" \
  SWARMDEV_EVENTS_LOG="${w}/.swarm/events.tsv" SWARMDEV_CFG_merge=human SWARMDEV_AGENT_KINDS="code docs chore"
PATH="${R}/stub:${PATH}"
case "${entry}" in
  _lead-events)
    printf '2026-12-01T00:00:00Z\tstory\ts\t-\tok\n2026-12-01T00:00:01Z\tmerge\ts\t-\tok\n' > "${w}/.swarm/events.tsv"
    "${bin}" _lead-events 2> "${R}/err" || rc=$?
    [[ ${rc} -eq 0 && "$(< "${L}/merges")" == $'S\t2026-12-01T00:00:00Z\ts\nM\t2026-12-01T00:00:01Z\ts' && "$(< "${L}/events-at")" == "68 "* ]] && ok=1 ;;
  _lead-merged)
    printf 'M\t2026-12-01T00:00:01Z\ts\n' > "${L}/merges"
    out="$(printf 's\nnone\n' | "${bin}" _lead-merged 2> "${R}/err")" || rc=$?
    [[ ${rc} -eq 0 && "${out}" == s ]] && ok=1 ;;
  _heads-green)
    printf '%s %s\n' "$4" "$5" > "${L}/green"
    "${bin}" _heads-green --wait 5 "$4" 2> "${R}/err" || rc=$?
    [[ ${rc} -eq 0 && "$(< "${L}/green.new")" == "$4 $5" ]] || rc=9
    # Read fresh, the head's CI read fails (the gh stub's): unread.
    "${bin}" _heads-green --fresh --wait 5 "$4" 2>> "${R}/err" || rc=$((rc + $?))
    [[ ${rc} -eq 2 ]] && ok=1 ;;
  _lead-heads)
    printf '%s %s\n' "$4" "$5" > "${L}/green"; printf '%s\n' "$6" > "${L}/seen"
    printf '%s\n' "$4" | "${bin}" _lead-heads --wait 5 2> "${R}/err" || rc=$?
    held="$(< "${L}/held")"
    [[ ${rc} -eq 0 && "$(< "${L}/heads")" == "green merge: s $4" && "${held% *}" == "$4 $5" && "$(< "${L}/green")" == "$4 $5" ]] && ok=1 ;;
  _review-lines)
    printf 'green merge: s %s\n' "$4" > "${L}/heads"; printf '%s\n' "$6" > "${L}/seen"
    out="$("${bin}" _review-lines <<< "$4 $7" 2> "${R}/err")" || rc=$?
    [[ ${rc} -eq 0 && "${out}" == "$6" ]] && ok=1 ;;
esac
rm -rf "${w}"
if [[ -z "${ok}" || -s "${R}/err" ]]; then echo "body: ${entry} failed (exit ${rc}, stdout ${out})" >&2; cat "${R}/err" >&2; rm -f "${R}/err"; exit 1; fi
rm -f "${R}/err"
echo "${entry} did its work"
BODY
}

# lhb_bin — the tree's binary, as its swarm.sh finds it under diff_run.sh, which passes make test's
# SWARMDEV_BIN on only for a tree with no .git: that one, else the one binary_path builds from the tree.
# Run in the fixture's build, which keeps the real programs.
lhb_bin() {
  local drop=()
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}

# lhb_body <entry> — the body's command: lhb_world, then <entry> through lhb_script's body.sh on the tree's
# binary, or with no marker for it the FX_EXPECT line alone.
lhb_body() {
  lhb_world
  FX_CALLS=()
  FX_EXPECT="$1 did its work"
  if ! tree_runs "${TREE}" "$1"; then FX_CMD=(printf '%s\n' "${FX_EXPECT}"); return 0; fi
  FX_CMD=(bash "${ROOT}/body.sh" "$(lhb_bin)" "$1" "${ROOT}" "${LHB_URL}" "${LHB_H}" "${LHB_SHOWN}" "${LHB_WHAT}")
}
fx_lead_events_body() { lhb_body _lead-events; }
fx_lead_merged_body() { lhb_body _lead-merged; }
fx_heads_green_body() { lhb_body _heads-green; }
fx_lead_heads_body() { lhb_body _lead-heads; }
fx_review_lines_body() { lhb_body _review-lines; }
