# shellcheck shell=bash
# record.sh — rewrites expected.tsv from main_red_fix in bin/lib/lifecycle.sh, the bash that fixrun.go
# replaces. Run it from anywhere, with no argument, on macOS (its date stub reads `date -r`):
# `/bin/bash internal/leadstart/testdata/fixrun/record.sh`. Once wait --lead runs the Go, main_red_fix
# is gone, so run it on a checkout from before that switch.
#
# It cuts main_red_fix out of lifecycle.sh, with the LEAD_* lines it reads, and runs it as it is. Each
# folder here is one case: lead/ is LEAD_DIR, and the file stub answers the reads the function makes,
# one `<key> <value>` a line:
#   now <n>              date +%s, and the UTC time date -u prints
#   polls <n>            how many times main_red_fix runs, 1 when there is none
#   ps <line>            a line `ps -A -ww -o pid=,command=` prints; ps-fail makes it fail
#   reds <nwo> <base> <sha>  a sha `key_reds "<nwo> <base>" live` prints; reds-fail makes each fail
#   repo <name> <nwo>    a LEAD_REPOS line
#   mtime <file> <n>     the mtime of lead/<file>; every other file under lead/ gets 1700000000
# kill logs its call, and the start (nohup) writes `started <short sha>` to its output, the log, and
# logs its argv past python3's program, SWARM_PROJECT and SWARM_FIX_MAIN_LOG_SECONDS. PROJECT_DIR is /p
# and SWARM_HOME /h.
#
# Each row is <case> TAB <fixes> TAB <logs> TAB <calls>, the last three Go-quoted without their quotes
# (\\ \" \t \n \r), as strconv.Unquote reads them. <fixes> is LEAD_FIXES after the last poll, - when it
# is not there; each pid a start gave is 9001, 9002 and on, in the order the starts came. <logs> is
# `== <name>` and then the file, for each fix-main-*.log, sorted. <calls> is each poll's key_reds, ps and
# kill calls in the order the bash made them, then its starts in LEAD_FIXES' order. fixrun_test.go reads
# the rows, so it needs no bash.
#
# The recorded rows came from this script under bash 3.2 (macOS), LC_ALL=C. Run it again only to add a
# case, and read the diff.
# The globals below are read by the function cut from the bash.
# shellcheck disable=SC2034
set -euo pipefail
export LC_ALL=C

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../../../.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT
out="${here}/expected.tsv"

eval "$(sed -n '/^main_red_fix() {/,/^}$/p' "${root}/bin/lib/lifecycle.sh")"
LEAD_DIR=""   # each case sets it, and the paths under it
eval "$(grep -E '^LEAD_(BASES|FIXES|FIX_TRIES|FIX_LOG_SECONDS|FIX_SECONDS)=' "${root}/bin/lib/lifecycle.sh")"
PROJECT_DIR=/p
SWARM_HOME=/h

log() { echo "$*" >> "${CALLS}"; }
# stub_arg <key> — the rest of stub's first `<key> ...` line.
stub_arg() { awk -v k="$1" '$1 == k { sub(/^[^ ]+ ?/, ""); print; exit }' "${CASE_ROOT}/stub"; }
stub_has() { grep -qx "$1" "${CASE_ROOT}/stub"; }
date() {
  case "$*" in
    +%s) stub_arg now ;;
    "-u +%Y-%m-%dT%H:%M:%SZ") command date -u -r "$(stub_arg now)" +%Y-%m-%dT%H:%M:%SZ ;;
    *) exit 2 ;;
  esac
}
key_reds() {
  log "key_reds $*"
  ! stub_has reds-fail || return 1
  awk -v k="$1" '$1 == "reds" && $2 " " $3 == k { print $4 }' "${CASE_ROOT}/stub"
}
ps() {
  log "ps $*"
  ! stub_has ps-fail || return 1
  sed -n 's/^ps //p' "${CASE_ROOT}/stub"
}
kill() { log "kill $*"; }
# nohup python3 -I -c <program> <argv>... — the detached start.
nohup() {
  shift 4
  local sha="${!#}"
  echo "started ${sha:0:7}"
  echo "start $* | SWARM_PROJECT=${SWARM_PROJECT} SWARM_FIX_MAIN_LOG_SECONDS=${SWARM_FIX_MAIN_LOG_SECONDS}" > "${CASE_ROOT}.start-${sha}"
  sh -c 'echo $PPID' > "${CASE_ROOT}.pid-${sha}"
}

# q <text> — <text> Go-quoted without its quotes.
q() {
  local v="$1"
  v="${v//\\/\\\\}"; v="${v//\"/\\\"}"; v="${v//$'\t'/\\t}"; v="${v//$'\n'/\\n}"; v="${v//$'\r'/\\r}"
  printf '%s' "${v}"
}

# poll — one main_red_fix, then its starts: each start's line goes on the calls, and its pid in
# LEAD_FIXES becomes the next 9001-on token.
poll() {
  local sha f real
  main_red_fix
  wait
  [[ -f "${LEAD_FIXES}" ]] || return 0
  command cp "${LEAD_FIXES}" "${tmp}/rows"
  while read -r _ _ sha _; do
    f="${CASE_ROOT}.start-${sha}"
    [[ -f "${f}" ]] || continue
    cat "${f}" >> "${CALLS}"
    real="$(cat "${CASE_ROOT}.pid-${sha}")"
    TOKEN=$((TOKEN + 1))
    awk -v s="${sha}" -v p="${real}" -v t="${TOKEN}" '$3 == s && $6 == p { $6 = t } { print }' "${LEAD_FIXES}" > "${tmp}/fixes"
    command cat "${tmp}/fixes" > "${LEAD_FIXES}"
    rm -f "${f}" "${CASE_ROOT}.pid-${sha}"
  done < "${tmp}/rows"
}

# run_case <case> — main_red_fix over a copy of the case, as one row.
run_case() {
  local name="$1" f n polls fixes logs
  export CASE_ROOT="${tmp}/${name}" CALLS="${tmp}/${name}.calls"
  cp -R "${here}/${name}" "${CASE_ROOT}"
  : > "${CALLS}"
  for f in "${CASE_ROOT}"/lead/*; do
    n="$(awk -v f="${f##*/}" '$1 == "mtime" && $2 == f { print $3; exit }' "${CASE_ROOT}/stub")"
    touch -t "$(command date -r "${n:-1700000000}" +%Y%m%d%H%M.%S)" "${f}"
  done
  LEAD_DIR="${CASE_ROOT}/lead"; LEAD_BASES="${LEAD_DIR}/bases"; LEAD_FIXES="${LEAD_DIR}/fixes"
  LEAD_REPOS="$(sed -n 's/^repo //p' "${CASE_ROOT}/stub")"
  TOKEN=9000
  polls="$(stub_arg polls)"
  for ((n = 0; n < ${polls:-1}; n++)); do poll; done
  fixes=-; [[ ! -f "${LEAD_FIXES}" ]] || fixes="$(cat "${LEAD_FIXES}"; printf x)"; fixes="${fixes%x}"
  logs=""
  for f in "${LEAD_DIR}"/fix-main-*.log; do
    [[ -f "${f}" ]] || continue
    logs+="== ${f##*/}"$'\n'"$(cat "${f}"; printf x)"; logs="${logs%x}"
  done
  printf '%s\t%s\t%s\t%s\n' "${name}" "$(q "${fixes}")" "$(q "${logs}")" "$(q "$(cat "${CALLS}")")"
}

{
  for d in "${here}"/*/; do
    run_case "$(basename "${d}")"
  done
} > "${out}"
