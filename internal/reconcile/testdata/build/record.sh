# shellcheck shell=bash disable=SC2034,SC2329 # the globals and stubs the eval'd bash reads and calls
# record.sh — rewrites expected.tsv from bin/lib/board.sh's branch_merged, kept_build, has_upstream,
# behind_upstream, merged_build, merged_review and handed_review, the bash build.go ports. Run it from
# anywhere, with no argument: `/bin/bash internal/reconcile/testdata/build/record.sh`.
#
# It cuts those functions out of board.sh, with the reconcile_gh they run gh through and its
# RECONCILE_READ_WAIT, and what they run in the shell out of merge.sh and swarm.sh
# (review_pane, pane_review_name, bound_herdr, note_agents, within, agent_name, worktree_for, json), and
# runs each row of cases.tsv in a fresh project. A row is, tab-separated, the rule, the case's name and
# any <key>=<value> that is not the default below:
#   rule       b branch_merged, k kept_build, u has_upstream, h behind_upstream, m merged_build,
#              r merged_review, n handed_review
#   slug=s, repo= (the story's repo:), wt=at, upstream=current (fixture.sh's two arguments)
#   batch=unasked  what pr_batch read of story/s: unasked, asked (no answer), dash (- -), merged
#   gh_open=0 and gh_row=merged (or none): what the two gh pr list reads print; gh_fail=open or merged:
#              the one that fails
#   in_repo=1 (BOARD_IN_REPO), env=1 (HERDR_ENV), pane=w:p9 (HERDR_PANE_ID)
#   roles=review   the roles of review-<slug>'s agents.tsv lines, oldest first, separated by commas
#   records=w:p1 review-s;w:p2 s   the tab record's lines, separated by ; and tmp= those of a .tmp file
#   agents=review-s w:p1 idle      herdr's agents, "<name> <pane> <status>" separated by ;
#   list=ok        herdr's list: ok, fail (exit 1), bad ({"result":{}}), object (agents is an object)
#   state=idle     read_state of the review agent: a session's word, or herdr for herdr's status
#   close=closed (or kept, die), clear=ok (or die), shut=closed (or kept, refused, die), retire=ok (or
#              fail), idle=0: how close_agent, clear_build, shut_agent, retire_agent and close_when_idle end
# Those five, archive_session, builder_state, read_state, agent_field and repo_dir are stubs: the bash
# runs the binary or other packages' rules for them. git is real, and gh and herdr are programs on PATH.
#
# Each expected.tsv row is <rule> TAB <case> TAB <status> TAB <stdout> TAB <stderr>, the last two
# Go-quoted without their quotes, with the case's root written ROOT. The status of an m row ends in
# " kept" when CLOSE_PANE_KEPT is set. git's own stderr lines (fatal: and what follows) are left out, as
# they change with git's version. build_test.go reads the rows.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add a
# case, and read the diff.
set -euo pipefail
export LC_ALL=C GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

# cut_fn <file> <function> — the function's definition from <file>, one line or to the first `}` alone.
cut_fn() { awk -v f="$2() {" 'index($0, f) == 1 { on = 1 } on { print } on && (/^}$/ || (index($0, f) == 1 && /}$/)) { exit }' "${repo}/$1"; }
for fn in reconcile_gh branch_merged kept_build has_upstream behind_upstream merged_build merged_review handed_review; do
  eval "$(cut_fn bin/lib/board.sh "${fn}")"
done
for fn in pane_review_name review_pane bound_herdr note_agents within; do eval "$(cut_fn bin/lib/merge.sh "${fn}")"; done
for fn in agent_name worktree_for json; do eval "$(cut_fn bin/swarm.sh "${fn}")"; done
eval "$(grep -E '^AGENT_NAME_MAX=' "${repo}/bin/swarm.sh")"
eval "$(grep -E '^HERDR_LIST_WAIT=' "${repo}/bin/lib/merge.sh")"
eval "$(grep -E '^RECONCILE_READ_WAIT=' "${repo}/bin/lib/board.sh")"

# The stubs, over the case's fields (C_*).
mkdir "${tmp}/bin"
cat > "${tmp}/bin/gh" <<'SH'
#!/bin/bash
case "$*" in
  "pr list -R o/r --head story/s --state open --json url --jq length") what=open; say="${C_gh_open}" ;;
  "pr list -R o/r --head story/s --state merged --json url,headRefOid --jq .[0] // empty | \"\\(.url) \\(.headRefOid)\"")
    what=merged; say=""; [[ "${C_gh_row}" == none ]] || say="https://github.com/o/r/pull/7 ${C_head}" ;;
  *) echo "unexpected gh $*" >&2; exit 99 ;;
esac
[[ "${C_gh_fail}" != "${what}" ]] || { echo "HTTP 502" >&2; exit 1; }
[[ -z "${say}" ]] || echo "${say}"
SH
cat > "${tmp}/bin/herdr" <<'SH'
#!/bin/bash
[[ "$*" == "agent list" ]] || { echo "unexpected herdr $*" >&2; exit 99; }
case "${C_list}" in
  fail) exit 1 ;;
  bad) echo '{"result":{}}' ;;
  object) echo '{"result":{"agents":{}}}' ;;
  *) awk -v a="${C_agents}" 'BEGIN { printf "{\"result\":{\"agents\":["; n = split(a, l, ";")
       for (i = 1; i <= n; i++) { split(l[i], w, " "); printf "%s{\"name\":\"%s\",\"pane_id\":\"%s\",\"agent_status\":\"%s\"}", (i > 1 ? "," : ""), w[1], w[2], w[3] }
       print "]}}" }' ;;
esac
SH
chmod +x "${tmp}/bin/gh" "${tmp}/bin/herdr"
PATH="${tmp}/bin:${PATH}"

fm() { [[ "$2" != repo ]] || echo "${C_repo}"; }
repo_dir() { if [[ -z "$1" ]]; then echo "${PROJECT_DIR}"; else echo "no repo at $1"; return 1; fi; }
# agent_row <name> <column> — that column of the agent called <name> in a pane the records hold.
agent_row() {
  [[ "${C_list}" == ok ]] || return 0
  awk -v a="${C_agents}" -v r="${C_records}" -v n="$1" -v c="$2" 'BEGIN { k = split(r, l, ";")
    for (i = 1; i <= k; i++) { split(l[i], w, " "); own[w[1]] = 1 }
    k = split(a, l, ";")
    for (i = 1; i <= k; i++) { split(l[i], w, " "); if (w[1] == n && w[2] in own) { print w[c]; exit } } }'
}
agent_field() { if [[ "$2" == pane_id ]]; then agent_row "$1" 2; else agent_row "$1" 3; fi; }
agent_status() { agent_field "$1" agent_status; }
read_state() { if [[ "${C_state}" == herdr ]]; then echo "herdr:$(agent_status "$1")"; else echo "${C_state}"; fi; }
builder_state() {
  if [[ "${HERDR_ENV}" != 1 ]]; then echo none
  elif [[ "${C_list}" != ok ]]; then echo unknown
  elif [[ -n "$(agent_field "$(agent_name "$1")" pane_id)" ]]; then echo open
  else echo none; fi
}
die() { echo "swarm: $*" >&2; exit 1; }
close_agent() {
  echo "close_agent $1"
  case "${C_close}" in die) die "close died" ;; kept) CLOSE_PANE_KEPT=1 ;; esac
}
clear_build() { echo "clear_build $1|$2|$3"; [[ "${C_clear}" != die ]] || die "clear died"; }
shut_agent() {
  echo "shut_agent $1"; CLOSE_PANE_KEPT=""
  case "${C_shut}" in die) die "shut died" ;; kept|refused) CLOSE_PANE_KEPT=1 ;; esac
}
retire_agent() {
  local name next
  name="$(agent_name "$1")"; next="${name:0:27}-done"
  [[ "${C_retire}" != fail ]] || die "$1: herdr could not rename it to ${next}, so its name is not free; close its pane (herdr agent list)"
  echo "retired $1 as ${next}"
}
archive_session() { echo "archive_session $1"; }
close_when_idle() { echo "close_when_idle $1 $2"; return "${C_idle}"; }

# run_rule <rule> — the rule over the case, with CLOSE_PANE_KEPT left in ${tmp}/kept.
run_rule() {
  local rc=0
  case "$1" in
    b) branch_merged "${BOARD}/stories/${C_slug}.md" ;;
    k) kept_build "${BOARD}/stories/${C_slug}.md" ;;
    u) has_upstream ;;
    h) behind_upstream ;;
    m) merged_build "${C_slug}"; rc=$?; echo "${CLOSE_PANE_KEPT}" > "${tmp}/kept"; return "${rc}" ;;
    r) merged_review "${C_slug}" ;;
    n) handed_review "${C_slug}" ;;
  esac
}

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"
  printf '%s' "${v}"
}

: > "${out}"
export C_gh_open C_gh_row C_gh_fail C_head C_list C_agents HERDR_ENV HERDR_PANE_ID
while IFS= read -r row; do
  IFS=$'\t' read -r -a fields <<< "${row}"
  rule="${fields[0]}"; name="${fields[1]}"
  C_slug=s C_repo="" C_wt=at C_upstream=current C_batch=unasked C_gh_open=0 C_gh_row=merged C_gh_fail=""
  C_in_repo=1 C_env=1 C_pane=w:p9 C_roles=review C_records="w:p1 review-s;w:p2 s" C_tmp=""
  C_agents="review-s w:p1 idle" C_list=ok C_state=idle C_close=closed C_clear=ok C_shut=closed C_retire=ok C_idle=0
  for kv in ${fields[@]+"${fields[@]:2}"}; do printf -v "C_${kv%%=*}" '%s' "${kv#*=}"; done
  case_root="${tmp}/${rule}-${name}"; mkdir -p "${case_root}"
  PROJECT_DIR="${case_root}/project"; BOARD="${PROJECT_DIR}/board"; BOARD_IN_REPO="${C_in_repo}"
  STATE_DIR="${case_root}/state"; AGENTS_LOG="${case_root}/agents.tsv"
  HERDR_ENV="${C_env}"; HERDR_PANE_ID="${C_pane}"; CLOSE_PANE_KEPT=""
  C_head=""; case "${rule}" in b|k|u|h) C_head="$(/bin/bash "${here}/fixture.sh" "${case_root}" "${C_wt}" "${C_upstream}")" ;; esac
  mkdir -p "${STATE_DIR}"; tr ';' '\n' <<< "${C_records}" > "${STATE_DIR}/tab"
  [[ -z "${C_tmp}" ]] || echo "${C_tmp}" > "${STATE_DIR}/tab.tmp"
  : > "${AGENTS_LOG}"
  for role in ${C_roles//,/ }; do
    printf 't\t%s\t%s\tclaude\tm\te\tsid\n' "${role}" "$(agent_name "review-${C_slug}")" >> "${AGENTS_LOG}"
  done
  PR_STATES=""; BRANCH_ASKED="o/r s"
  case "${C_batch}" in
    unasked) BRANCH_ASKED="" ;;
    dash) PR_STATES="o/r@story/s - -" ;;
    merged) PR_STATES="o/r@story/s https://github.com/o/r/pull/7 ${C_head}" ;;
  esac
  rc=0; : > "${tmp}/kept"
  set +e; ( set +e; run_rule "${rule}" ) > "${tmp}/out" 2> "${tmp}/err" < /dev/null; rc=$?; set -e
  [[ -z "$(cat "${tmp}/kept")" ]] || rc+=" kept"
  got="$(cat "${tmp}/out"; printf x)"; got="${got%x}"; got="${got//${case_root}/ROOT}"
  err="$(awk '/^fatal: / { skip = 1 } /^(reconcile: |review-|swarm: )/ { skip = 0 } !skip' "${tmp}/err"; printf x)"
  err="${err%x}"; err="${err//${case_root}/ROOT}"
  printf '%s\t%s\t%s\t%s\t%s\n' "${rule}" "${name}" "${rc}" "$(q "${got}")" "$(q "${err}")" >> "${out}"
done < "${here}/cases.tsv"
