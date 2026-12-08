#!/usr/bin/env bash
# ci_gate_cases_test.sh — each mode of ci_gate over recorded gh answers, on the binary's `_ci-gate`
# entry ($SWARMDEV_BIN, which make test builds). A case passes when its stdout, stderr, exit code and gh
# calls, in order, are its wants. tests/diff_fixtures_ci_gate.sh's ci_gate_cases_<i>_body fixtures run
# this file on a tree's binary, so the differential run and tests/nopy_test.sh run every case too.
#
# With --share <i>/<N>, it runs only the case files at positions i, i+N, i+2N, ... of the sorted list,
# so N runs of i = 1..N run each file once: tests/diff_fixtures_ci_gate.sh's six ci_gate_cases_<i>_body
# fixtures run it so, each inside the differential run's time limit. The self-check runs every time.
#
# One file per mode, tests/ci_gate_cases/<mode>.cases, and one for each mode in MODES: a mode with no
# case file, and a case file for no mode in MODES, fail. queue-main, which internal/merge's own tests
# cover, has none. Blank lines and # lines are skipped. Then each case:
#   case <name>
#   args <argv>             ci_gate's arguments (`args` alone: none)
#   env <NAME>=<value>      one variable; a run gets only PATH, HOME, TMPDIR and these
#   file {dir}/<path> <text>
#                           a line of <text> in that file under the run's {dir}, written before its
#                           first run, such as another wait's record in main's records folder
#   again                   the case runs a second time, right after the first
#   gh <argv>               an answer to the gh call with exactly this argv; under it, indented:
#     exit <n>              its exit code (0 when left out)
#     out <text>            a line it prints on stdout (`out` alone: an empty line)
#     err <text>            a line it prints on stderr
#   want exit <n>           the run's exit code (required); with again, one line for each run, in order
#   want out <text>         a line the run prints on stdout, and `want err <text>` one on stderr
#   want call <argv>        the next gh call, as its argv
# An <argv> is its words split at each space, with `\ ` for a space inside a word. In a gh or want call
# line, `\n` is a newline inside a word, as in a GraphQL query. The answers for one argv are used in
# order, and the last again once all are used. gh is a stub that fails any argv with no answer.
# {now-<n>} or {now+<n>} in an answer is that many seconds from the run's clock, as %Y-%m-%dT%H:%M:%SZ
# in UTC.
# {dir} in an args, env or file line is a directory of the case's own, made empty for each case, such as
# a memo file's or the poll cache's. With again, the second run gets the same {dir}, and the answers go
# on from where the first left them. The wants then hold both runs' stdout, stderr and gh calls, the
# first's before the second's.
#
# First a self-check runs two sample cases on a sample program, which use each part of the format (a
# stderr line, a time, an argv with a space, one with a newline, an answer used twice, again and
# {dir}). Then it runs the first case again with its stdout, stderr, exit code or gh calls wanted
# wrong, and each must fail on that part alone, so a comparison that stops counting a part goes red.
# The second sample case writes a file line too.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# The modes a case file must cover, one file each: every mode the Python ci_gate had, which the binary
# runs now.
MODES="admin age base behind files files-status fixed head main merged poll pushed queue queued required stop"
SHARE_RE='^([1-9][0-9]*)/([1-9][0-9]*)$'
share=1 shares=1
if [[ "${1:-}" == --share ]]; then
  if ! [[ "${2:-}" =~ ${SHARE_RE} ]] || (( BASH_REMATCH[1] > BASH_REMATCH[2] )); then
    echo "FAIL --share takes <i>/<N>, with 1 <= i <= N, not '${2:-}'"; exit 1
  fi
  share="${BASH_REMATCH[1]}" shares="${BASH_REMATCH[2]}"
elif [[ $# -gt 0 ]]; then
  echo "FAIL ci_gate_cases_test.sh takes no argument but --share <i>/<N>, not '$1'"; exit 1
fi
# Under TMPDIR by a tmp. template, which macOS's bare mktemp -d ignores, and each case's folder numbered,
# so a path a case prints is the same on every run and platform once diff_run.sh masks the tmp. suffix.
ROOT="$(mktemp -d "${TMPDIR:-/tmp}/tmp.XXXXXX")" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root, as every test file
fails=0 cases=0 made=0
TIME_RE='\{now([+-][0-9]+)\}'
DIR_MARK='{dir}'

fail() { echo "FAIL $*"; fails=$((fails + 1)); }

# The recorded gh: it logs each call's argv to ${CI_GATE_RUN}/calls, one line a call, and answers from
# the first unused answer for that argv, or the last once all are used.
mkdir -p "${ROOT}/bin"
cat > "${ROOT}/bin/gh" <<'STUB'
#!/usr/bin/env bash
set -u
line="" first=1 pick="" want="" rc=0
for a in "$@"; do
  a="${a//$'\n'/\\n}"
  if (( first )); then line="${a// /\\ }"; first=0; else line="${line} ${a// /\\ }"; fi
done
printf '%s\n' "${line}" >> "${CI_GATE_RUN}/calls"
for f in "${CI_GATE_RUN}"/answers/*.argv; do
  [[ -f "${f}" ]] || continue
  IFS= read -r want < "${f}" || true
  [[ "${want}" == "${line}" ]] || continue
  pick="${f%.argv}"
  [[ -e "${pick}.used" ]] || break
done
[[ -n "${pick}" ]] || { echo "gh stub: no answer recorded for: ${line}" >&2; exit 1; }
: > "${pick}.used"
cat "${pick}.out"; cat "${pick}.err" >&2
read -r rc < "${pick}.rc"; exit "${rc}"
STUB
chmod +x "${ROOT}/bin/gh"

# words <argv> — the argv's words, one a line.
words() {
  local s="${1//\\ /$'\x1f'}" w
  while :; do
    w="${s%% *}"; printf '%s\n' "${w//$'\x1f'/ }"
    [[ "${s}" == *" "* ]] || break
    s="${s#* }"
  done
}

# timed <text> <now> — the text with each {now±<n>} as that time in UTC.
timed() {
  local s="$1" out="" t d
  while [[ "${s}" =~ ${TIME_RE} ]]; do
    d="${BASH_REMATCH[1]}"; t=$(($2 + d))
    out="${out}${s%%"${BASH_REMATCH[0]}"*}$(date -u -r "${t}" +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d "@${t}" +%Y-%m-%dT%H:%M:%SZ)"
    s="${s#*"${BASH_REMATCH[0]}"}"
  done
  printf '%s\n' "${out}${s}"
}

# placed <text> <dir> — sets PLACED to the text with each {dir} as <dir>.
placed() {
  local s="$1"
  PLACED=""
  while [[ "${s}" == *"${DIR_MARK}"* ]]; do
    PLACED="${PLACED}${s%%"${DIR_MARK}"*}$2"; s="${s#*"${DIR_MARK}"}"
  done
  PLACED="${PLACED}${s}"
}

# side_run <side> <case dir> <run dir> — run the case on the side (binary, or the self-check's sample),
# twice with again, leaving out, err, rc (one line a run) and calls.
side_run() {
  local side="$1" c="$2" r="$3" now f b l line rc runs=1 n e=() a=()
  mkdir -p "${r}/answers" "${r}/dir"; : > "${r}/calls"; : > "${r}/out"; : > "${r}/err"; : > "${r}/rc"; now="$(date +%s)"
  while IFS= read -r l; do
    placed "${l%% *}" "${r}/dir"; mkdir -p "${PLACED%/*}"; printf '%s\n' "${l#* }" >> "${PLACED}"
  done < "${c}/files"
  for f in "${c}"/answers/*.argv; do
    [[ -f "${f}" ]] || continue
    b="${f%.argv}"; cp "${f}" "${b}.rc" "${r}/answers/"
    for l in out err; do
      while IFS= read -r line; do timed "${line}" "${now}"; done < "${b}.${l}" > "${r}/answers/${b##*/}.${l}"
    done
  done
  while IFS= read -r l; do placed "${l}" "${r}/dir"; e+=("${PLACED}"); done < "${c}/env"
  while IFS= read -r l; do placed "${l}" "${r}/dir"; a+=("${PLACED}"); done < "${c}/args"
  [[ ! -e "${c}/again" ]] || runs=2
  case "${side}" in
    binary) set -- "${SWARMDEV_BIN}" _ci-gate ;;
    sample) set -- bash "${ROOT}/sample.sh" ;;
  esac
  for (( n = 0; n < runs; n++ )); do
    rc=0
    env -i PATH="${ROOT}/bin:${PATH}" HOME="${HOME}" TMPDIR="${ROOT}" CI_GATE_RUN="${r}" ${e[@]+"${e[@]}"} \
      "$@" ${a[@]+"${a[@]}"} < /dev/null >> "${r}/out" 2>> "${r}/err" || rc=$?
    printf '%s\n' "${rc}" >> "${r}/rc"
  done
}

# run_case <file's name> <case dir> <side> — run a parsed case on the side and compare.
run_case() {
  local name="$1" c="$2" side="$3" r what part want l
  [[ -s "${c}/want.exit" ]] || { fail "${name}: $(cat "${c}/name"): has no want exit"; return 0; }
  cases=$((cases + 1))
  r="${c}/run"; side_run "${side}" "${c}" "${r}"; what=""
  for part in out:stdout err:stderr rc:exit\ code calls:gh\ calls; do
    case "${part%%:*}" in
      out|err) want="${c}/want.${part%%:*}" ;;
      rc) want="${c}/want.exit" ;;
      *) want="${c}/want.calls" ;;
    esac
    cmp -s "${want}" "${r}/${part%%:*}" && continue
    what="${what:+${what}, }${part#*:}"
    diff "${want}" "${r}/${part%%:*}" | while IFS= read -r l; do echo "     ${l}"; done || true
  done
  if [[ -z "${what}" ]]; then echo "ok   ${side} ${name}: $(cat "${c}/name")"
  else fail "${side} ${name}: $(cat "${c}/name"): ${what} not as wanted (< want, > got)"; fi
}

# run_file <path> <name> <side> — parse the case file and run each case on the side.
run_file() {
  local path="$1" name="$2" side="$3" line ln=0 c="" ans="" k=0 s rest m
  while IFS= read -r line || [[ -n "${line}" ]]; do
    ln=$((ln + 1))
    [[ -z "${line}" || "${line}" == "#"* ]] && continue
    if [[ "${line}" == "case "* ]]; then
      [[ -z "${c}" ]] || run_case "${name}" "${c}" "${side}"
      # A number the self-check's $( ) runs took again is cleared first: their count does not come back.
      made=$((made + 1)); c="${ROOT}/case.${made}"; rm -rf "${c}"; mkdir "${c}"; ans=""; k=0
      mkdir -p "${c}/answers"; printf '%s\n' "${line#case }" > "${c}/name"; : > "${c}/env"; : > "${c}/args"; : > "${c}/files"
      : > "${c}/want.exit"; : > "${c}/want.calls"; : > "${c}/want.out"; : > "${c}/want.err"
      continue
    fi
    [[ -n "${c}" ]] || { fail "${name}:${ln}: a line before the first case: ${line}"; continue; }
    case "${line}" in
      args) ;;
      "args "*) words "${line#args }" > "${c}/args" ;;
      again) : > "${c}/again" ;;
      "env "*=*) printf '%s\n' "${line#env }" >> "${c}/env" ;;
      "file {dir}/"?*" "*) printf '%s\n' "${line#file }" >> "${c}/files" ;;
      "file "*) fail "${name}:${ln}: a file line is 'file {dir}/<path> <text>', under the side's own {dir}: ${line}" ;;
      gh|"gh "*)
        k=$((k + 1)); ans="${c}/answers/$(printf %03d "${k}")"; rest=""; [[ "${line}" == gh ]] || rest="${line#gh }"
        printf '%s\n' "${rest}" > "${ans}.argv"; echo 0 > "${ans}.rc"; : > "${ans}.out"; : > "${ans}.err" ;;
      "  exit "*|"  out"|"  out "*|"  err"|"  err "*)
        [[ -n "${ans}" ]] || { fail "${name}:${ln}: an answer's line with no gh line above it: ${line}"; continue; }
        rest="${line#  }"
        case "${rest}" in
          "exit "*) printf '%s\n' "${rest#exit }" > "${ans}.rc" ;;
          *) s="${rest%% *}"; m="${rest#"${s}"}"; printf '%s\n' "${m# }" >> "${ans}.${s}" ;;
        esac ;;
      "want exit "*) printf '%s\n' "${line#want exit }" >> "${c}/want.exit" ;;
      "want call "*) printf '%s\n' "${line#want call }" >> "${c}/want.calls" ;;
      "want out"|"want out "*|"want err"|"want err "*)
        rest="${line#want }"; s="${rest%% *}"; m="${rest#"${s}"}"
        printf '%s\n' "${m# }" >> "${c}/want.${s}" ;;
      *) fail "${name}:${ln}: a line this test does not read: ${line}" ;;
    esac
  done < "${path}"
  [[ -n "${c}" ]] || { fail "${name}: has no case"; return 0; }
  run_case "${name}" "${c}" "${side}"
}

# The self-check: a sample program and its two cases, every want of which must count.
cat > "${ROOT}/sample.sh" <<'SAMPLE'
if [[ -n "${SAMPLE_DIR-}" ]]; then
  [[ "$1" == "${SAMPLE_DIR}/seen" && -d "${SAMPLE_DIR}" ]] || { echo "{dir} is not one directory in args and env"; exit 1; }
  cat "${SAMPLE_DIR}/given/note"
  gh api repos/o/r/again
  if [[ -e "$1" ]]; then echo "second run"; exit 6; fi
  : > "$1"; echo "first run"; exit 4
fi
printf 'arg [%s]\n' "$@"
echo "SAMPLE=${SAMPLE-unset} SWARM_SLEEP_SCALE=${SWARM_SLEEP_SCALE-unset}"
t="$(gh api -H 'Accept: x' repos/o/r/time)"
e="$(date -u -j -f %Y-%m-%dT%H:%M:%SZ "${t}" +%s 2>/dev/null || date -u -d "${t}" +%s)"
echo "$((($(date +%s) - e) / 60)) minutes ago"
for i in 1 2 3; do gh api repos/o/r/flaky || echo "flaky failed ${i}"; done
gh api -f "q=one two
three" repos/o/r/query || echo "query failed"
gh api repos/o/r/none || echo "none failed"
echo "sample err" >&2
exit 5
SAMPLE
cat > "${ROOT}/sample.cases" <<'CASES'
case each part of a want counts
args one two\ words
env SAMPLE=set
gh api -H Accept:\ x repos/o/r/time
  out {now-630}
gh api repos/o/r/flaky
  exit 1
  err HTTP 502
gh api repos/o/r/flaky
  out flaky ok
gh api -f q=one\ two\nthree repos/o/r/query
  out query ok
want out arg [one]
want out arg [two words]
want out SAMPLE=set SWARM_SLEEP_SCALE=unset
want out 10 minutes ago
want out flaky failed 1
want out flaky ok
want out flaky ok
want out query ok
want out none failed
want err HTTP 502
want err gh stub: no answer recorded for: api repos/o/r/none
want err sample err
want exit 5
want call api -H Accept:\ x repos/o/r/time
want call api repos/o/r/flaky
want call api repos/o/r/flaky
want call api repos/o/r/flaky
want call api -f q=one\ two\nthree repos/o/r/query
want call api repos/o/r/none

case again runs the side a second time, in the same {dir}
args {dir}/seen
env SAMPLE_DIR={dir}
file {dir}/given/note a line the case wrote
again
gh api repos/o/r/again
  out first answer
gh api repos/o/r/again
  out second answer
want out a line the case wrote
want out first answer
want out first run
want out a line the case wrote
want out second answer
want out second run
want exit 4
want exit 6
want call api repos/o/r/again
want call api repos/o/r/again
CASES
run_file "${ROOT}/sample.cases" "the self-check's sample" sample
for wrong in "want out flaky ok|stdout|" "want err HTTP 502|stderr|" "want exit 5|exit code|want exit 0" \
  "want call api repos/o/r/none|gh calls|"; do
  IFS='|' read -r drop what put <<< "${wrong}"
  while IFS= read -r line; do
    if [[ "${line}" != "${drop}" ]]; then printf '%s\n' "${line}"; elif [[ -n "${put}" ]]; then printf '%s\n' "${put}"; fi
  done < "${ROOT}/sample.cases" > "${ROOT}/wrong.cases"
  got="$(run_file "${ROOT}/wrong.cases" "the self-check's sample" sample)" || true
  [[ "${got}" == *"FAIL sample the self-check's sample: each part of a want counts: ${what} not as wanted"* ]] \
    || fail "the self-check: the sample without \"${drop}\"${put:+, with \"${put}\",} did not fail on its ${what} alone: ${got}"
done
(( fails == 0 )) || { echo "the self-check failed, so no case file ran"; exit 1; }
cases=0

[[ -x "${SWARMDEV_BIN:-}" ]] \
  || { echo "FAIL SWARMDEV_BIN names no binary: run this through make test, which builds one"; exit 1; }
for mode in ${MODES}; do
  [[ -f "${REPO}/tests/ci_gate_cases/${mode}.cases" ]] || fail "the ${mode} mode has no case file, tests/ci_gate_cases/${mode}.cases"
done
at=0
for f in "${REPO}"/tests/ci_gate_cases/*.cases; do
  [[ -f "${f}" ]] || continue
  at=$((at + 1))
  (( (at - 1) % shares == share - 1 )) || continue
  mode="${f##*/}"; mode="${mode%.cases}"
  [[ " ${MODES} " == *" ${mode} "* ]] || { fail "${f#"${REPO}/"} is for no mode in MODES"; continue; }
  run_file "${f}" "${f#"${REPO}/"}" binary
done
(( cases > 0 )) || fail "tests/ci_gate_cases/ has no case"
echo "${cases} case(s) on the binary, ${fails} failure(s)"
(( fails == 0 )) || exit 1
echo "every case passed on the binary"
