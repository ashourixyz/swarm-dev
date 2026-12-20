# shellcheck shell=bash
# record.sh — rewrites expected.tsv from bin/lib/merge.sh's ready_tell, at_rev and live_at, the bash ready.go
# ports. Run it from anywhere, with no argument:
# `/bin/bash internal/conductornote/testdata/ready/record.sh`. It needs go, to build the binary swarm.sh runs.
#
# It copies bin/, and what it reads beside it, to a temp folder and puts a hook in place of swarm.sh's last
# line, `main "$@"; exit`. So the whole bash runs as it is, in a project fixture.sh made for the case, the
# way merge_pr runs it, but for a herdr of its own on PATH and for stubs of the functions ReadyTellDeps
# takes as funcs. Each of those that acts prints what it was given, so the rows hold their order too.
#
# A cases.tsv row is, tab-separated, the case's name and any <key>=<value> that is not the default:
#   prev:<file>= pr:<file>= later:<file>=   fixture.sh's board files
#   rel=docs/            the board's folder in the repo, "" for a board at its root
#   pulled=yes           no: reconcile pulled nothing
#   before=              board_ready --review's lines before the merge, separated by ;
#   now=                 board_ready's lines after reconcile, the same way
#   upstream=yes         no: has_upstream fails
#   reconcile=0          reconcile's exit code
#   die=                 the lines reconcile's die file gets, separated by ;
#   agents=              the conductors in herdr's list, separated by spaces
#   list=ok              herdr's list: ok, fail (exit 1), bad ({"result":{}}), object (agents is an object)
#   has= built= plannable=   the epics epic_has_stories and epic_built hold for, and plannable_epics'
#   tmp=tmp              the temp folder in the case's root; another name is a folder that is not there
#
# An expected.tsv row is <case> TAB <status> TAB <stdout>, Go-quoted without its quotes, with the case's
# root written ROOT and the merge commit's first seven characters OID. ready_test.go reads the rows, so it
# needs none of the bash recorded here. stderr is not recorded.
#
# The recorded rows came from this script under bash 3.2 (macOS). Run it again only to add a case, and
# read the diff.
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "${here}/../../../.." && pwd)"
tmp="$(cd "$(mktemp -d)" && pwd -P)"
trap 'rm -rf "${tmp:?}"' EXIT
out="${here}/expected.tsv"

mkdir -p "${tmp}/home/internal" "${tmp}/bin"
cp -R "${repo}/bin" "${repo}/.claude-plugin" "${tmp}/home/"; cp -R "${repo}/internal/agentenv" "${tmp}/home/internal/"
(cd "${repo}" && go build -o "${tmp}/swarm" ./cmd/swarm)
swarm="${tmp}/home/bin/swarm.sh"
# shellcheck disable=SC2016 # swarm.sh's own text
[[ "$(tail -1 "${swarm}")" == 'main "$@"; exit' ]] || { echo "record.sh: swarm.sh no longer ends in its main line" >&2; exit 1; }
sed '$d' "${swarm}" > "${tmp}/swarm.sh"
cat >> "${tmp}/swarm.sh" <<'SH'
has_upstream() { [[ "${C_upstream}" == yes ]]; }
reconcile() {
  echo "RECONCILE"
  [[ -z "${C_die}" ]] || printf '%s\n' "${C_die//;/$'\n'}" > "${DIE_FILE}"
  return "${C_reconcile}"
}
record_event() { echo "EVENT $1 $2 $3"; }
conductor_note() { printf 'NOTE %s|%s|' "$1" "${3:-}"; cat "$2"; }
running_conductors() { herdr agent list | tr '{' '\n' | sed -n 's/^"name":"\([^"]*\)".*/\1/p'; }
conduct_epic() { echo "${1#conduct-}"; }
board_ready() { [[ -z "${C_now}" ]] || printf '%s\n' "${C_now//;/$'\n'}"; }
epic_has_stories() { [[ " ${C_has} " == *" $1 "* ]]; }
epic_built() { [[ " ${C_built} " == *" $1 "* ]]; }
plannable_epics() { [[ -z "${C_plannable}" ]] || printf '%s\n' "${C_plannable// /$'\n'}"; }
conduct_ready() { echo "CONDUCT $1 ${2//$'\n'/ }"; return 1; }
( set -e; ready_tell "${C_url}" "${C_oid}" "${C_files}" "${C_before//;/$'\n'}" "${C_oid}^1" ) &
wait $!
SH
cat "${tmp}/swarm.sh" > "${swarm}"
cat > "${tmp}/bin/herdr" <<'SH'
#!/bin/bash
[[ "$*" == "agent list" ]] || { echo "unexpected herdr $*" >&2; exit 99; }
case "${C_list}" in
  fail) exit 1 ;;
  bad) echo '{"result":{}}' ;;
  object) echo '{"result":{"agents":{}}}' ;;
  *) sep=""; printf '{"result":{"agents":['
     for a in ${C_agents}; do printf '%s{"name":"%s"}' "${sep}" "${a}"; sep=,; done
     echo ']}}' ;;
esac
SH
chmod +x "${tmp}/bin/herdr"

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"
  printf '%s' "${v}"
}

: > "${out}"
while IFS= read -r row; do
  [[ "${row}" != '#'* ]] || continue
  IFS=$'\t' read -r -a fields <<< "${row}"
  name="${fields[0]}"; root="${tmp}/case-${name}"; mkdir "${root}"
  C_url=https://github.com/o/r/pull/7 C_rel=docs/ C_pulled=yes C_before="" C_now="" C_upstream=yes C_reconcile=0 C_die=""
  C_agents="" C_list=ok C_has="" C_built="" C_plannable="" C_tmp=tmp
  files=()
  for kv in ${fields[@]+"${fields[@]:1}"}; do
    case "${kv}" in
      prev:*|pr:*|later:*) files+=("${kv}") ;;
      *) printf -v "C_${kv%%=*}" '%s' "${kv#*=}" ;;
    esac
  done
  made="$(/bin/bash "${here}/fixture.sh" "${root}" "${C_rel}" "${C_pulled}" ${files[@]+"${files[@]}"})"
  C_oid="${made%%$'\n'*}"; C_files=""; [[ "${made}" == "${C_oid}" ]] || C_files="${made#*$'\n'}"
  if [[ -z "${C_rel}" ]]; then mkdir -p "${root}/project/.claude/swarm"; echo "board_dir = ." > "${root}/project/.claude/swarm/config"; fi
  rc=0
  # env -i: a builder's shell names the real project and herdr.
  (cd "${root}/project" && env -i PATH="${tmp}/bin:${PATH}" HOME="${root}" TMPDIR="${root}/${C_tmp}" LC_ALL=C \
    GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 SWARMDEV_BIN="${tmp}/swarm" \
    C_url="${C_url}" C_oid="${C_oid}" C_files="${C_files}" C_before="${C_before}" C_now="${C_now}" C_upstream="${C_upstream}" \
    C_reconcile="${C_reconcile}" C_die="${C_die}" C_agents="${C_agents}" C_list="${C_list}" C_has="${C_has}" \
    C_built="${C_built}" C_plannable="${C_plannable}" /bin/bash "${swarm}") > "${root}/out" 2> "${root}/err" < /dev/null || rc=$?
  got="$(cat "${root}/out"; printf x)"; got="${got%x}"; got="${got//${root}/ROOT}"; got="${got//${C_oid:0:7}/OID}"
  printf '%s\t%s\t%s\n' "${name}" "${rc}" "$(q "${got}")" >> "${out}"
  [[ ! -s "${root}/err" ]] || sed "s|^|${name}: |" "${root}/err" >&2
done < "${here}/cases.tsv"
