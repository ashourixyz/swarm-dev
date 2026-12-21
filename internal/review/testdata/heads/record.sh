# shellcheck shell=bash
# record.sh — rewrites expected.txt from bin/lib/board.sh's review_heads (with repo_now, moved_twin and
# swap_current), the bash heads.go ports. Run it from anywhere, with no argument:
# `/bin/bash internal/review/testdata/heads/record.sh`. It needs go, to build the binary pr_words runs.
#
# It copies bin/, and what it reads beside it, to a temp folder and puts a hook in place of swarm.sh's last
# line, `main "$@"; exit`. So the whole bash runs as it is, in an empty project, but for a gh of its own on
# PATH and stubs of what HeadsDeps takes as funcs: fm (the item's prs:), base_merges_only and gate_bin's
# _ci-gate. Each logs its call, so the recorded calls hold their order too.
#
# A cases.tsv row is, tab-separated, the case's name and any <key>=<value> that is not the default. A value
# takes printf %b's \n, \t and \xHH. A key@<suffix> answers only the call for that repo (<owner/repo>) or
# PR (<owner/repo>/<n>), and the key alone answers the rest.
#   slug=s  story=yes  prs=  want=<40 a's>  urls=       the item, the reviewed head and the named URLs
#   list=[]                    gh pr list's answer (a repo's)
#   head={"headRefOid":<want>} gh pr view --json headRefOid's (a PR's)
#   info={"baseRefName":"main","changedFiles":3}   gh pr view --json baseRefName,changedFiles's (a PR's)
#   view=<the repo asked>      gh repo view --jq .nameWithOwner's (a repo's)
#   mo=merges:<40 c's> <40 d's>   base_merges_only's (a PR's): merges:<shas>, carried, why:<line> or err:<line>
#   ci=0:                      _ci-gate head's (a PR's): <exit>:<output>
# A gh answer of fail exits 1; slow, for gh and ci, fires within's alarm, as a read past
# REVIEW_HEAD_SECONDS does, which kills it and exits 142. slow:<output> is slow too: heads_test.go's gh
# gives <output> as what a gh cut short had written, which must count for nothing.
#
# An expected.txt block is `== <case>`, then `rc <exit>`, then named, accepted, stderr and call lines, in
# that order. heads_test.go reads the rows, so it needs none of the bash recorded here.
#
# The recorded blocks came from this script under bash 3.2 (macOS). Run it again only to add a case, and
# read the diff.
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "${here}/../../../.." && pwd)"
tmp="$(cd "$(mktemp -d)" && pwd -P)"
trap 'rm -rf "${tmp:?}"' EXIT
out="${here}/expected.txt"

mkdir -p "${tmp}/home/internal" "${tmp}/bin" "${tmp}/project/.claude/swarm"
cp -R "${repo}/bin" "${repo}/.claude-plugin" "${tmp}/home/"; cp -R "${repo}/internal/agentenv" "${tmp}/home/internal/"
(cd "${repo}" && go build -o "${tmp}/swarm" ./cmd/swarm)
git init -q -b main "${tmp}/project"
swarm="${tmp}/home/bin/swarm.sh"
# shellcheck disable=SC2016 # swarm.sh's own text
[[ "$(tail -1 "${swarm}")" == 'main "$@"; exit' ]] || { echo "record.sh: swarm.sh no longer ends in its main line" >&2; exit 1; }
sed '$d' "${swarm}" > "${tmp}/swarm.sh"
cat >> "${tmp}/swarm.sh" <<'SH'
# shellcheck source=/dev/null
. "${STUBS}/pick.sh"
fm() { cat "${C}/prs"; }
gate_bin() { echo "${STUBS}/cigate"; }
base_merges_only() {
  local v
  echo "mo $*" >> "${C}/calls"
  v="$(pick mo "$1/$2")"
  case "${v}" in
    merges:*) echo "${v#merges:}" ;;
    carried) echo carried ;;
    why:*) echo "${v#why:}"; return 1 ;;
    err:*) echo "swarm: ${v#err:}" >&2; return 1 ;;
  esac
}
# shellcheck disable=SC2046 # the named URLs, one word each
set -- $(cat "${C}/urls")
f="${BOARD}/epics/$(cat "${C}/slug").md"
[[ "$(cat "${C}/story")" != yes ]] || f="${BOARD}/stories/$(cat "${C}/slug").md"
( set -e; review_heads "${f}" "$(cat "${C}/want")" "$@"
  echo "named ${REVIEW_NAMED}"
  while IFS= read -r l; do [[ -z "${l}" ]] || echo "accepted ${l}"; done <<< "${REVIEW_ACCEPTED}" )
SH
cat "${tmp}/swarm.sh" > "${swarm}"
# The stubs' shared part: pick <key> <suffix> prints the case's answer for key@suffix, else key's.
cat > "${tmp}/bin/pick.sh" <<'SH'
pick() {
  local f="${C}/$1@${2//\//_}"
  [[ -e "${f}" ]] || f="${C}/$1"
  cat "${f}"
}
# answer <value> — a gh or ci answer: fail exits 1, slow fires the alarm of within, this stub's parent.
answer() {
  case "$1" in
    fail) echo "HTTP 502: Bad Gateway" >&2; exit 1 ;;
    slow|slow:*) kill -ALRM "${PPID}"; sleep 5; exit 1 ;;
  esac
}
SH
cat > "${tmp}/bin/gh" <<'SH'
#!/bin/bash
# shellcheck source=/dev/null
. "${STUBS}/pick.sh"
echo "gh $*" >> "${C}/calls"
case "$1 $2 $7" in
  "pr list "*) v="$(pick list "$4")" ;;
  "pr view headRefOid") v="$(pick head "$5/$3")" ;;
  "pr view baseRefName,changedFiles") v="$(pick info "$5/$3")" ;;
  "repo view "*) v="$(pick view "$3")"; [[ -n "${v}" ]] || v="$3" ;;
  *) echo "unexpected gh $*" >&2; exit 99 ;;
esac
answer "${v}"
printf '%s\n' "${v}"
SH
cat > "${tmp}/bin/cigate" <<'SH'
#!/bin/bash
# shellcheck source=/dev/null
. "${STUBS}/pick.sh"
echo "ci $*" >> "${C}/calls"
v="$(pick ci "$3/$6")"
answer "${v}"
printf '%s\n' "${v#*:}"
exit "${v%%:*}"
SH
chmod +x "${tmp}/bin/gh" "${tmp}/bin/cigate"

A="$(printf 'a%.0s' {1..40})"; Cs="$(printf 'c%.0s' {1..40})"; Ds="$(printf 'd%.0s' {1..40})"
: > "${out}"
while IFS= read -r row; do
  [[ -n "${row}" && "${row}" != '#'* ]] || continue
  IFS=$'\t' read -r -a fields <<< "${row}"
  name="${fields[0]}"; c="${tmp}/case-${name}"; mkdir "${c}"
  printf '%s' s > "${c}/slug"; printf '%s' yes > "${c}/story"; : > "${c}/prs"; printf '%s' "${A}" > "${c}/want"
  : > "${c}/urls"; printf '%s' '[]' > "${c}/list"; : > "${c}/view"
  printf '{"headRefOid":"%s"}' "${A}" > "${c}/head"; printf '%s' '{"baseRefName":"main","changedFiles":3}' > "${c}/info"
  printf '%s' "merges:${Cs} ${Ds}" > "${c}/mo"; printf '%s' 0: > "${c}/ci"
  for kv in ${fields[@]+"${fields[@]:1}"}; do
    k="${kv%%=*}"; printf '%b' "${kv#*=}" > "${c}/${k//\//_}"
  done
  : > "${c}/calls"; rc=0
  # env -i: a builder's shell names the real project and herdr.
  (cd "${tmp}/project" && env -i PATH="${tmp}/bin:${PATH}" HOME="${c}" TMPDIR="${c}" LC_ALL=C \
    GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 SWARMDEV_BIN="${tmp}/swarm" C="${c}" STUBS="${tmp}/bin" \
    /bin/bash "${swarm}") > "${c}/out" 2> "${c}/err" < /dev/null || rc=$?
  { echo "== ${name}"; echo "rc ${rc}"; cat "${c}/out"
    sed 's/^/stderr /' "${c}/err"; sed 's/^/call /' "${c}/calls"; } >> "${out}"
done < "${here}/cases.tsv"
