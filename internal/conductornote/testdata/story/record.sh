# shellcheck shell=bash
# record.sh — rewrites expected.tsv from story_note (bin/lib/merge.sh) and review_note (bin/lib/board.sh),
# the bash story.go ports. Run it from anywhere, with no argument, in a checkout whose merge.sh still has
# story_note's bash body, from before the binary's _story-note ran it (such as 932d2aaf):
# `/bin/bash internal/conductornote/testdata/story/record.sh`. It needs go, to build the binary the bash reads
# the board through.
#
# It copies bin/, and what it reads beside it, to a temp folder and puts a hook in place of swarm.sh's last line, `main "$@"; exit`, so
# the whole bash runs as it is, in a project of the case's own, but for these stubs: conductor_note, which
# records what it was given; note_group, one_off_started and group_conductor, which StoryNoteDeps takes as
# funcs; and story_deps and epic_list, which fail when the case says so.
#
# A cases.tsv row is, tab-separated, the rule (s story_note, r review_note), the case's name and any
# <key>=<value> that is not the default:
#   story:<slug>=, epic:<slug>=   that board item's front matter, its lines separated by ;
#   state:<slug>=                 that story's board-state file, the same way
#   wt=                           the slugs whose worktree is there, separated by spaces
#   started=                      the slugs one_off_started holds for
#   owner=                        what note_group gives for a fix-main-* slug
#   slug=s group=e url=https://github.com/o/r/pull/7   the first three arguments; group is review_note's epic
#   why=                          story_note's fourth
#   agent=                        SWARM_AGENT
#   unreadable=                   the board file, such as stories/s2.md, that nobody may read
#   deps=fail                     the read of the blocked stories' depends_on fails
#   epicdeps=fail                 the read of an epic's depends_on fails
#   tmp=gone                      the temp folder is not there
#
# An expected.tsv row is <rule> TAB <case> TAB <status> TAB <stdout> TAB <notes>, the last two Go-quoted
# without their quotes. Each note is a line <group>|<ready>|<finish>|<what>| and then the note's text.
# story_test.go reads the rows, so it needs no bash. stderr is not recorded.
#
# The recorded rows came from this script under bash 3.2 (macOS). Run it again only to add a case, and
# read the diff.
set -euo pipefail
export LC_ALL=C GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1

here="$(cd "$(dirname "$0")" && pwd)"
repo="$(cd "${here}/../../../.." && pwd)"
tmp="$(cd "$(mktemp -d)" && pwd -P)"
trap 'chmod -R u+rwx "${tmp}"; rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

mkdir -p "${tmp}/home/internal"
cp -R "${repo}/bin" "${repo}/.claude-plugin" "${tmp}/home/"; cp -R "${repo}/internal/agentenv" "${tmp}/home/internal/"
(cd "${repo}" && go build -o "${tmp}/swarm" ./cmd/swarm)
swarm="${tmp}/home/bin/swarm.sh"
# shellcheck disable=SC2016 # swarm.sh's own text
[[ "$(tail -1 "${swarm}")" == 'main "$@"; exit' ]] || { echo "record.sh: swarm.sh no longer ends in its main line" >&2; exit 1; }
sed '$d' "${swarm}" > "${tmp}/swarm.sh"
cat >> "${tmp}/swarm.sh" <<'SH'
conductor_note() {
  { printf '%s|%s|%s|%s|' "$1" "${3:-}" "${NOTE_FINISH:-}" "${NOTE_WHAT:-}"; cat "$2"; } >> "${C_notes}"
}
note_group() { if [[ "$1" == fix-main-* && -n "${C_owner}" ]]; then echo "${C_owner}"; else echo "${2:--}"; fi; }
one_off_started() { [[ " ${C_started} " == *" $1 "* ]]; }
group_conductor() { if [[ "$1" == - ]]; then echo conduct-backlog; else echo "conduct-$1"; fi; }
if [[ "${C_deps}" == fail ]]; then story_deps() { return 1; }; fi
if [[ "${C_epicdeps}" == fail ]]; then epic_list() { return 1; }; fi
[[ "${C_tmp}" != gone ]] || TMPDIR="${C_notes}.gone"
if [[ "$1" == s ]]; then story_note "${C_url}" "${C_slug}" "${C_group}" "${C_why}"
else review_note "${C_slug}" "${C_group}" "${C_url}"; fi
SH
cat "${tmp}/swarm.sh" > "${swarm}"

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
  rule="${fields[0]}"; name="${fields[1]}"
  root="${tmp}/${rule}-${name}"; project="${root}/project"; board="${project}/docs"
  mkdir -p "${board}/stories" "${board}/epics" "${project}/.swarm/board-state/stories"
  git init -q "${project}"
  export C_notes="${root}/notes" C_slug=s C_group=e C_url=https://github.com/o/r/pull/7 C_why="" C_owner="" C_started=""
  export C_deps="" C_epicdeps="" C_tmp=""
  agent=""; unreadable=""; : > "${C_notes}"
  for kv in ${fields[@]+"${fields[@]:2}"}; do
    k="${kv%%=*}"; v="${kv#*=}"
    case "${k}" in
      story:*) printf -- '---\n%s\n---\n' "${v//;/$'\n'}" > "${board}/stories/${k#*:}.md" ;;
      epic:*) printf -- '---\n%s\n---\n' "${v//;/$'\n'}" > "${board}/epics/${k#*:}.md" ;;
      state:*) printf '%s\n' "${v//;/$'\n'}" > "${project}/.swarm/board-state/stories/${k#*:}" ;;
      wt) for s in ${v}; do mkdir -p "${root}/project-wt/${s}"; done ;;
      agent) agent="${v}" ;;
      unreadable) unreadable="${v}" ;;
      *) printf -v "C_${k}" '%s' "${v}" ;;
    esac
  done
  [[ -z "${unreadable}" ]] || chmod 000 "${board}/${unreadable}"
  rc=0
  (cd "${project}" && env -u HERDR_ENV SWARM_PROJECT="${project}" SWARMDEV_BIN="${tmp}/swarm" \
    SWARM_AGENT="${agent}" bash "${swarm}" "${rule}") > "${root}/out" 2> "${root}/err" < /dev/null || rc=$?
  got="$(cat "${root}/out"; printf x)"; notes="$(cat "${C_notes}"; printf x)"
  printf '%s\t%s\t%s\t%s\t%s\n' "${rule}" "${name}" "${rc}" "$(q "${got%x}")" "$(q "${notes%x}")" >> "${out}"
  [[ ! -s "${root}/err" ]] || sed "s|^|${rule} ${name}: |" "${root}/err" >&2
done < "${here}/cases.tsv"
