# shellcheck shell=bash
# record.sh — rewrites events.want and merged.want from bin/lib/lifecycle.sh's lead_events and
# lead_merged, the bash the Go in events.go replaces. Run it from anywhere, with no argument:
# `bash internal/prqueue/testdata/events/record.sh`.
#
# The bash it sources is gone: the binary runs these rules now (cmd/swarm/lead_heads.go). To record again,
# run it on a checkout whose bin/lib/lifecycle.sh still defines them.
#
# It sources the two functions, pr_words (lifecycle.sh) and agent_name (bin/swarm.sh). story_prs is a
# stand-in that reads a story's first prs: line as fm does for a story with no state file, then splits
# it with the real pr_words; events_test.go reads the same stories through the real frontmatter.Reader.
#
# An events.tsv row is <name> TAB <steps>, the steps |-separated and run in order against a fresh lead
# folder and no log. A step is one of: w:<text> writes the log in place (its inode kept), a:<text>
# adds to it, r:<text> renames a new file over it (a new inode), t:<text> writes the offset file,
# x removes the log, d removes the lead folder, and e runs lead_events. <text> is Go-quoted without its
# quotes (\\ \" \t \n \r), as strconv.Unquote reads it, and holds no |. events.want has one row per e
# step: <name> TAB <step index from 0> TAB <rc> TAB <offset file> TAB <merges file>. <offset file> is
# its text with the inode put as INODE when it is the inode the log had after the last step that wrote
# it, and both files are Go-quoted, or - when the file is not there.
#
# A merged.tsv row is <name> TAB <merges file> TAB <stories> TAB <slugs>: the merges file Go-quoted,
# <stories> ;-separated <slug>=<prs: value> stories, where a value of ~ gives the story no prs: line,
# and <slugs> the |-separated lines lead_merged reads on stdin (an empty item is an empty line). -
# is none, for <stories> and <slugs>, and for the merges file it means no file. merged.want has
# <name> TAB <what lead_merged printed, its lines sorted and |-joined>, since awk prints in its own
# hash order.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add
# a case, and read the diff.
# The LEAD_*, EVENTS_LOG, EVENT_SEP and BOARD names are read by the sourced functions.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

eval "$(sed -n '/^lead_events() {/,/^}/p' "${root}/bin/lib/lifecycle.sh")"
eval "$(sed -n '/^lead_merged() {/,/^}/p' "${root}/bin/lib/lifecycle.sh")"
eval "$(sed -n '/^pr_words() {/,/^}/p' "${root}/bin/lib/lifecycle.sh")"
eval "$(sed -n '/^AGENT_NAME_MAX=/p' "${root}/bin/swarm.sh")"
eval "$(sed -n '/^agent_name() {/,/^}/p' "${root}/bin/swarm.sh")"
story_prs() { pr_words "$(sed -n 's/^ *prs://p' "$1" | sed -n 1p)"; printf '%s' "${PR_WORDS}"; }
EVENT_SEP="$(sed -n 's/^EVENT_SEP="\(.*\)"$/\1/p' "${root}/bin/lib/agents.sh")"

LEAD_DIR="${tmp}/lead"
LEAD_EVENTS_AT="${LEAD_DIR}/events-at"
LEAD_MERGES="${LEAD_DIR}/merges"
EVENTS_LOG="${tmp}/events.tsv"
BOARD="${tmp}/board"

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# uq <text> — a Go-quoted <text> without its quotes, as it reads back.
uq() { printf '%b' "${1//\\\"/\"}"; }

# fq <path> — the file's bytes Go-quoted, a trailing newline kept: the x stops $( ) dropping it; - for
# no file.
fq() { local v; [[ -f "$1" ]] || { printf -- -; return 0; }; v="$(cat "$1"; echo x)"; q "${v%x}"; }

# ino <path> — the file's inode.
ino() { perl -e 'print((stat $ARGV[0])[1])' "$1"; }

while IFS=$'\t' read -r -u 3 name steps; do
  rm -rf "${LEAD_DIR}" "${EVENTS_LOG}"; mkdir -p "${LEAD_DIR}"
  i=0; last=""
  while IFS= read -r step; do
    text="$(uq "${step#*:}"; echo x)"; text="${text%x}"
    case "${step}" in
      w:*) printf '%s' "${text}" > "${EVENTS_LOG}.w"; cat "${EVENTS_LOG}.w" > "${EVENTS_LOG}"; rm -f "${EVENTS_LOG}.w" ;;
      a:*) printf '%s' "${text}" >> "${EVENTS_LOG}" ;;
      r:*) printf '%s' "${text}" > "${EVENTS_LOG}.new"; mv "${EVENTS_LOG}.new" "${EVENTS_LOG}" ;;
      t:*) printf '%s' "${text}" > "${LEAD_EVENTS_AT}" ;;
      x) rm -f "${EVENTS_LOG}" ;;
      d) rm -rf "${LEAD_DIR}" ;;
      e)
        rc=0; lead_events || rc=$?
        at="$(fq "${LEAD_EVENTS_AT}")"
        [[ -z "${last}" ]] || at="${at/ ${last}\\n/ INODE\\n}"
        printf '%s\t%s\t%s\t%s\t%s\n' "${name}" "${i}" "${rc}" "${at}" "$(fq "${LEAD_MERGES}")" ;;
      *) echo "record.sh: unknown step ${step} in ${name}" >&2; exit 1 ;;
    esac
    [[ ! -f "${EVENTS_LOG}" ]] || last="$(ino "${EVENTS_LOG}")"
    i=$((i + 1))
  done < <(printf '%s\n' "${steps//|/$'\n'}")
done 3< "${here}/events.tsv" > "${here}/events.want"

while IFS=$'\t' read -r -u 3 name merges stories slugs; do
  rm -rf "${LEAD_DIR}" "${BOARD}"; mkdir -p "${LEAD_DIR}" "${BOARD}/stories"
  if [[ "${merges}" != - ]]; then text="$(uq "${merges}"; echo x)"; printf '%s' "${text%x}" > "${LEAD_MERGES}"; fi
  if [[ "${stories}" != - ]]; then
    while IFS= read -r st; do
      s="${st%%=*}"; v="${st#*=}"; mkdir -p "$(dirname "${BOARD}/stories/${s}.md")"
      if [[ "${v}" == "~" ]]; then printf -- '---\nstatus: ready\n---\n' > "${BOARD}/stories/${s}.md"
      else printf -- '---\nprs: %s\n---\n' "${v}" > "${BOARD}/stories/${s}.md"; fi
    done < <(printf '%s\n' "${stories//;/$'\n'}")
  fi
  input=""; [[ "${slugs}" == - ]] || input="$(printf '%s\n' "${slugs//|/$'\n'}")"$'\n'
  out="$(printf '%s' "${input}" | lead_merged | sort | paste -sd '|' -)"
  printf '%s\t%s\n' "${name}" "${out}"
done 3< "${here}/merged.tsv" > "${here}/merged.want"
