#!/usr/bin/env bash
# gh_conditional_test.sh — conditional reads (bin/gh-shim/gh with SWARM_GH_ETAG, which wait-pr and watch
# set on their polling reads), against a stub gh that answers as the real one does (gh 2.101.0 against
# api.github.com, checked 2026-12-05): with -i, a status line, header lines ending in CR, a CR line, then
# what a plain call prints; a request whose If-None-Match holds the answer's ETag gets 304 Not Modified
# with no body, `gh: HTTP 304` on stderr (jq's "unexpected end of JSON input" under -q) and exit 1, and a
# 304 carries no Link. With STUB_PLAIN set the stub ignores -i and If-None-Match, as a gh with no ETags
# would: the shim passes its output through, which gives the plain result each case compares with.
# Cases: two wait-pr runs on an unchanged green PR send the ETag on the second run's reads and print what
# two plain runs print; watch's open-PR list does the same over two polls, and finds a PR reopened past a
# full first page; a kept file deleted, of garbage, cut short or with a digit of its output changed means
# a read with no ETag and the same result; gh-calls.tsv logs each 304 as
# budget 304 with many -, and flow's gh_calls gives those rows no share; a list of two pages prints what
# a plain read prints and its next read is plain; a -q filter that reads the clock is never conditional;
# the prune deletes a kept file a day old and keeps a fresh one. A TERM during a conditional read keeps
# gh's exit code, stdout and stderr: during a 200 with an ETag it keeps no file and writes no rate line,
# during a 304 to a kept answer it serves nothing, and during a many-page answer gh runs once.
# The stub fails every GraphQL call, so wait-pr and watch take the REST reads this test is about and say
# so once on stderr; a run's output here leaves that line out (no_rest_note).
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"
unset SWARM_GH_VIA SWARM_GH_CALLER SWARM_GH_LOG SWARM_AGENT SWARM_GH_ETAG SWARM_GH_TRIM_EVERY

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SWARM="${REPO}/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; SRV="${ROOT}/srv"; CALLS="${ROOT}/calls"; ETAGS="${P}/.swarm/gh-etag"; LOG="${P}/.swarm/gh-calls.tsv"
URL=https://github.com/o/svc/pull/3
H=1111111111111111111111111111111111111111
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${ROOT}/bin" "${SRV}"; : > "${P}/.claude/swarm/config"
git -C "${P}" init -q && git -C "${P}" remote add origin https://github.com/o/svc
printf -- '---\nstatus: ready\nkind: code\n---\n' > "${P}/docs/stories/s1.md"

# The stub: logs each call's arguments, a line each, to CALLS; answers pr view (GraphQL, never
# conditional) and repo view itself, and each REST path from a file under SRV, its ETag the file's
# checksum. With -i (and no STUB_PLAIN) it prints the headers first, and with an If-None-Match that
# holds the file's ETag it answers 304. things?per_page=1 is a list of two pages (things.1, things.2).
# Each read of check-runs counts in SRV/checks.n; past STUB_PENDING reads the checks are green. The open
# PRs are SRV/pulls.json, from the STUB_REOPEN_AT-th list read on SRV/pulls2.json, served as GitHub
# does: newest created first, or with sort=updated&direction=desc newest updated first, in pages of 100.
printf '#!/usr/bin/env bash\nSRV="%s"; CALLS="%s"; H="%s"\n' "${SRV}" "${CALLS}" "${H}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
echo "$*" >> "${CALLS}"
inc="" inm="" q="" path="" prev="" paged=""
for a in "$@"; do
  case "${prev}" in -q|--jq) q="${a}" ;; -H|--header) [[ "${a}" != If-None-Match:* ]] || inm="${a#If-None-Match: }" ;; esac
  case "${a}" in -i|--include) inc=1 ;; --paginate) paged=1 ;; repos/*) path="${a}" ;; esac
  prev="${a}"
done
[[ -z "${STUB_PLAIN:-}" ]] || inc=""
case "$1 $2" in
  "pr view") echo "${H} MERGEABLE main OPEN - story/s1"; exit 0 ;;
  "repo view") echo o/svc; exit 0 ;;
esac
link=""
case "${path}" in
  */check-runs\?*) n=$(($(cat "${SRV}/checks.n" 2>/dev/null || echo 0) + 1)); echo "${n}" > "${SRV}/checks.n"
    if (( n > ${STUB_PENDING:-0} )); then b="${SRV}/checks.json"; else b="${SRV}/pending.json"; fi ;;
  */status\?*) b="${SRV}/status.json" ;;
  */pulls\?state=open*) n=$(($(cat "${SRV}/pulls.n" 2>/dev/null || echo 0) + 1)); echo "${n}" > "${SRV}/pulls.n"
    f="${SRV}/pulls.json"; (( n < ${STUB_REOPEN_AT:-0} || ${STUB_REOPEN_AT:-0} == 0 )) || f="${SRV}/pulls2.json"
    by=created_at; [[ "${path}" != *sort=updated*direction=desc* ]] || by=updated_at
    jq -c "sort_by(.${by}) | reverse | .[0:100]" "${f}" | tr -d '\n' > "${SRV}/page.1"
    jq -c "sort_by(.${by}) | reverse | .[100:]" "${f}" | tr -d '\n' > "${SRV}/page.2"
    b="${SRV}/page.1"
    [[ "$(cat "${SRV}/page.2")" == "[]" ]] || link='<https://api.github.com/repos/o/svc/pulls?page=2>; rel="next"' ;;
  */pulls/[0-9]*) b="${SRV}/pr.json" ;;
  */things\?per_page=1) b="${SRV}/things.1"; link='<https://api.github.com/repos/o/svc/things?per_page=1&page=2>; rel="next"' ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
out() { if [[ -n "${q}" ]]; then jq -r "${q}" "$1"; else cat "$1"; fi; }
etag="W/\"$(cksum < "${b}" | cut -d' ' -f1)\""
if [[ -n "${inc}" && -n "${inm}" && "W/${inm#W/}" == "${etag}" ]]; then
  printf 'HTTP/2.0 304 Not Modified\nEtag: %s\r\n\r\n' "${etag#W/}"
  if [[ -n "${q}" ]]; then echo "unexpected end of JSON input" >&2; else echo "gh: HTTP 304" >&2; fi
  exit 1
fi
if [[ -n "${inc}" ]]; then
  printf 'HTTP/2.0 200 OK\nContent-Type: application/json; charset=utf-8\r\nEtag: %s\r\n' "${etag}"
  [[ -z "${link}" ]] || printf 'Link: %s\r\n' "${link}"
  printf '\r\n'
fi
out "${b}"
if [[ -n "${link}" && -n "${paged}" ]]; then
  [[ -z "${inc}" ]] || printf '\nHTTP/2.0 200 OK\nEtag: W/"2"\r\n\r\n'
  if [[ "${b}" == "${SRV}/page.1" ]]; then out "${SRV}/page.2"; else out "${SRV}/things.2"; fi
fi
STUB
chmod +x "${ROOT}/bin/gh"
printf '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","completed_at":"2026-12-05T00:00:00Z"}]}' > "${SRV}/checks.json"
printf '{"total_count":1,"check_runs":[{"name":"test","status":"in_progress","conclusion":null}]}' > "${SRV}/pending.json"
printf '{"total_count":0,"statuses":[]}' > "${SRV}/status.json"
NOW="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
printf '[{"number":3,"head":{"ref":"story/s1","sha":"%s"},"created_at":"%s","updated_at":"%s"}]' "${H}" "${NOW}" "${NOW}" > "${SRV}/pulls.json"
printf '{"number":3,"mergeable":true}' > "${SRV}/pr.json"
printf '[{"n":1}]' > "${SRV}/things.1"; printf '[{"n":2}]' > "${SRV}/things.2"

fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi; }
# fresh — no kept files, calls, log, watch state, or check-runs and list counts.
fresh() { rm -rf "${ETAGS}" "${P}/.swarm/state" "${SRV}/checks.n" "${SRV}/pulls.n"; : > "${CALLS}"; rm -f "${LOG}"; }
# waitpr [VAR=value]... — swarm.sh wait-pr on URL, polling once a second (the poll cache off); prints
# its output and exit code.
waitpr() {
  local rc=0 out
  out="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=1 SWARM_WAIT_PR_RETRY=1 \
    SWARM_MERGE_CI_SECONDS=60 "$@" bash "${SWARM}" wait-pr "${URL}" 2>&1)" || rc=$?
  printf '%s\nexit %s\n' "$(no_rest_note <<< "${out}")" "${rc}"
}
# watchrun [VAR=value]... — swarm.sh watch, polling about once a second (the poll cache off), until it
# says something or WATCH_LIMIT seconds (60) pass; its output and exit code (124 past the limit).
watchrun() {
  local rc=0 out
  out="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" SWARM_SLEEP_SCALE=0.02 "$@" \
    timeout "${WATCH_LIMIT:-60}" bash "${SWARM}" watch 2>&1)" || rc=$?
  printf '%s\nexit %s\n' "$(no_rest_note <<< "${out}")" "${rc}"
}
# reads <ERE> — the calls whose arguments match <ERE>, one line each, as conditional (-i, and inm when
# they sent an ETag) or plain.
reads() {
  local l
  while IFS= read -r l; do
    [[ "${l}" =~ $1 ]] || continue
    if [[ "${l}" == *"If-None-Match: W/\""* ]]; then echo inm; elif [[ "${l}" == *" -i"* ]]; then printf '%s\n' -i; else echo plain; fi
  done < "${CALLS}"
}
shimgh() { PATH="${REPO}/bin/gh-shim:${ROOT}/bin:${PATH}" SWARM_GH_ETAG="${ETAGS}" "$@"; }

# --- wait-pr: two plain runs, then two conditional ones; the second sends the ETags and is answered 304.
fresh; p1="$(waitpr STUB_PLAIN=1)"; p2="$(waitpr STUB_PLAIN=1)"
green="$(printf 'head %s\ngreen:\n  test (success)\nexit 0' "${H}")"
is "wait-pr, plain: green, twice" "${green}|${green}" "${p1}|${p2}"
fresh; c1="$(waitpr)"
is "wait-pr's first run reads with -i and no ETag" "-i -i" "$(reads 'check-runs|/status' | paste -sd' ' -)"
: > "${CALLS}"; rm -f "${LOG}"; c2="$(waitpr)"
is "wait-pr's second run sends each read's ETag" "inm inm" "$(reads 'check-runs|/status' | paste -sd' ' -)"
is "wait-pr prints what two plain runs print" "${p1}|${p2}" "${c1}|${c2}"
is "gh-calls.tsv: the second run's two reads are 304s, one request each, exit 0" "$(printf '304\t-\t0\n304\t-\t0')" \
  "$(awk -F'\t' '$4 ~ /check-runs|status/ { print $5 "\t" $6 "\t" $7 }' "${LOG}")"
is "gh-calls.tsv: the head read stays GraphQL" "graphql" "$(awk -F'\t' '$4 == "pr view" { print $5 }' "${LOG}" | sort -u)"
flow="$(cd "${P}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" SWARM_FLOW_SECTIONS=gh_calls \
  bash "${SWARM}" flow --since "$(date +%Y-%m-%d)" 2>&1 | awk -F'\t' '$2 == "304" && $3 == "(all)" { print $2, $4, $5, $6 }' | sort -u)"
is "flow's gh_calls: the 304s' rows have no share of the budget" "304 2 0 -" "${flow}"

# --- A kept file deleted, of garbage, cut short, or with a digit of its output changed: a read with no
# ETag, the same result.
: > "${CALLS}"; rm -f "${ETAGS}"/*.etag; d="$(waitpr)"
is "kept files deleted: plain reads with -i, the same result" "-i -i|${p1}" "$(reads 'check-runs|/status' | paste -sd' ' -)|${d}"
# The same read through the shim alone, stderr too (ci_gate keeps gh's stderr from wait-pr's output): no
# kept file prints what a plain call prints and nothing else.
rm -f "${ETAGS}"/*.etag
is "kept files deleted: the shim prints what a plain call prints, on stdout and stderr" \
  "$(STUB_PLAIN=1 "${ROOT}/bin/gh" api --paginate "repos/o/svc/commits/${H}/status?per_page=100" 2>&1)" \
  "$(shimgh gh api --paginate "repos/o/svc/commits/${H}/status?per_page=100" 2>&1)"
for f in "${ETAGS}"/*.etag; do printf 'garbage\n' > "${f}"; done
: > "${CALLS}"; g="$(waitpr)"
is "kept files of garbage: plain reads with -i, the same result" "-i -i|${p1}" "$(reads 'check-runs|/status' | paste -sd' ' -)|${g}"
# Now whole again (the garbage was replaced): cut each one short inside its output, its key and ETag intact.
for f in "${ETAGS}"/*.etag; do head -c "$(($(wc -c < "${f}") - 5))" "${f}" > "${f}.cut" && mv "${f}.cut" "${f}"; done
: > "${CALLS}"; s="$(waitpr)"
is "kept files cut short: plain reads with -i, the same result" "-i -i|${p1}" "$(reads 'check-runs|/status' | paste -sd' ' -)|${s}"
# Whole again: one digit of each one's output changed (its total_count), so the file keeps its length and
# only the output's checksum tells.
for f in "${ETAGS}"/*.etag; do perl -0pi -e 's/("total_count":)(\d)/$1 . (($2 + 1) % 10)/e' "${f}"; done
: > "${CALLS}"; m="$(waitpr)"
is "kept files with a digit of their output changed: plain reads with -i, the same result" "-i -i|${p1}" \
  "$(reads 'check-runs|/status' | paste -sd' ' -)|${m}"

# --- watch: the open-PR list read twice, on two polls (the checks pending on the first, green on the
# second), plainly and then conditionally: the second poll's list read sends its ETag, and both say the same.
fresh; wp="$(watchrun STUB_PLAIN=1 STUB_PENDING=1)"
is "watch, plain: the checks finished on the second poll" "$(printf 'o/svc #3 story/s1 checks finished on %s\nexit 0' "${H:0:7}")" "${wp}"
fresh; wc="$(watchrun STUB_PENDING=1)"
is "watch's second list read sends the ETag of its first" "-i inm" "$(reads 'pulls\?state=open' | paste -sd' ' -)"
is "watch's second mergeable read sends the ETag of its first" "-i inm" "$(reads 'pulls/3' | paste -sd' ' -)"
is "watch says what a plain watch says" "${wp}" "${wc}"

# --- 100 open PRs, none a story's, kept as one full page; then an old story PR (#500, created first)
# reopens, which updates it. watch asks for the newest updated first, so #500 heads the first page, which
# changes, and watch finds it: newest created first, #500 would land on a second page, the first page
# would stay the same, and its 304 (no Link) would hide #500 for good.
jq -n --arg now "${NOW}" '[range(1; 101) | {number: ., head: {ref: "feature/\(.)", sha: "2222222222222222222222222222222222222222"},
  created_at: (1793000000 + . * 60 | todate), updated_at: (1793000000 + . * 60 | todate)}]' > "${SRV}/pulls.json.full"
H5=5555555555555555555555555555555555555555
jq --arg now "${NOW}" --arg h "${H5}" '. + [{number: 500, head: {ref: "story/s5", sha: $h}, created_at: "2026-10-01T00:00:00Z", updated_at: $now}]' \
  "${SRV}/pulls.json.full" > "${SRV}/pulls2.json"
cp "${SRV}/pulls.json" "${SRV}/pulls.json.one"; cp "${SRV}/pulls.json.full" "${SRV}/pulls.json"
fresh; wr="$(WATCH_LIMIT=20 watchrun STUB_REOPEN_AT=2)"
is "a PR reopened past a full first page: watch finds it on the next poll" \
  "$(printf 'o/svc #500 story/s5 checks finished on %s\nexit 0' "${H5:0:7}")" "${wr}"
cp "${SRV}/pulls.json.one" "${SRV}/pulls.json"

# --- A list of two pages: what a plain read prints, then the file is marked and the next read is plain.
fresh; plain="$("${ROOT}/bin/gh" api --paginate 'repos/o/svc/things?per_page=1' -q '.[].n')"
first="$(shimgh gh api --paginate 'repos/o/svc/things?per_page=1' -q '.[].n')"
second="$(shimgh gh api --paginate 'repos/o/svc/things?per_page=1' -q '.[].n')"
is "two pages: each read prints what a plain read prints" "$(printf '1\n2')|$(printf '1\n2')|$(printf '1\n2')" "${plain}|${first}|${second}"
is "two pages: read with -i, again plainly, then plainly at once" "plain -i plain plain" "$(reads 'things' | paste -sd' ' -)"

# --- A -q that reads the clock (jq's now) is never conditional: a kept output would hold an old time.
fresh; shimgh gh api 'repos/o/svc/pulls/3' -q '[.number, now] | length' > /dev/null
is "a -q naming now: a plain read" "plain" "$(reads 'pulls/3')"

# --- The prune: with SWARM_GH_TRIM_EVERY=1, a write deletes a kept file older than a day, and keeps a fresh one.
fresh; mkdir -p "${ETAGS}"; : > "${ETAGS}/1-1.etag"; : > "${ETAGS}/2-2.etag"; touch -t 202001010000 "${ETAGS}/1-1.etag"
SWARM_GH_TRIM_EVERY=1 shimgh gh api 'repos/o/svc/pulls/3' -q .number > /dev/null
is "the prune deletes a file a day old and keeps a fresh one" "gone kept" \
  "$([[ -e "${ETAGS}/1-1.etag" ]] && echo kept || echo gone) $([[ -e "${ETAGS}/2-2.etag" ]] && echo kept || echo gone)"

# --- Signal cases on a conditional read. A stub of its own, in SIGBIN, logs each call to SIGCALLS and
# answers repos/o/svc/sig: with -i, a 200 with an ETag and the core budget's X-RateLimit headers (with
# --paginate, a Link to a next page too), or a 304 to an If-None-Match, with what gh prints on stderr;
# without -i, its whole answer at once. With SIG_WAIT and -i it then touches SIG_READY and waits: on a
# TERM it exits SIG_TERM_RC, or with none set it dies of the TERM. sigcall sends the shim a TERM once
# the stub is ready; each case reads gh's exit code, stdout and stderr through the shim.
SIGBIN="${ROOT}/sigbin" SIGTAGS="${ROOT}/sig-etag" SIGRATE="${ROOT}/sig-rate" SIGCALLS="${ROOT}/sig-calls" SIGOUT="${ROOT}/sig"
mkdir -p "${SIGBIN}"
cat > "${SIGBIN}/gh" <<'STUB'
#!/usr/bin/env bash
echo "$*" >> "${SIG_CALLS}"
inc="" inm="" paged=""
for a in "$@"; do case "${a}" in -i) inc=1 ;; If-None-Match:*) inm=1 ;; --paginate) paged=1 ;; esac; done
if [[ -z "${inc}" ]]; then printf '[1,2]'; exit 0; fi
if [[ -n "${inm}" ]]; then
  printf 'HTTP/2.0 304 Not Modified\nEtag: "s1"\r\nX-Ratelimit-Remaining: 4999\r\nX-Ratelimit-Limit: 5000\r\nX-Ratelimit-Reset: 1790000000\r\n\r\n'
  echo "gh: HTTP 304" >&2
else
  printf 'HTTP/2.0 200 OK\nEtag: W/"s1"\r\nX-Ratelimit-Remaining: 4999\r\nX-Ratelimit-Limit: 5000\r\nX-Ratelimit-Reset: 1790000000\r\n'
  [[ -z "${paged}" ]] || printf 'Link: <https://api.github.com/repos/o/svc/sig?page=2>; rel="next"\r\n'
  printf '\r\n[1]'
  echo "stub: a warning" >&2
fi
[[ -n "${SIG_WAIT:-}" ]] || exit 0
if [[ -z "${SIG_TERM_RC:-}" ]]; then touch "${SIG_READY}"; exec sleep 10; fi
sleep 10 & s=$!
trap 'kill "${s}"; exit "${SIG_TERM_RC}"' TERM
touch "${SIG_READY}"   # only once the trap is set, so a TERM never finds the default action
wait "${s}"
STUB
chmod +x "${SIGBIN}/gh"
# sigcall <TERM or -> <VAR=value>... — gh api repos/o/svc/sig (and the further arguments in SIG_ARGS)
# through the shim, SWARM_GH_ETAG and SWARM_GH_RATE set, in the background; with TERM, sent once the
# stub is ready. Prints the exit code, stdout and stderr, each on a line of its own.
sigcall() {
  local s="$1" n=0 pid rc=0
  shift
  rm -f "${SIGOUT}.ready"
  # shellcheck disable=SC2086 # SIG_ARGS is words, or none
  env PATH="${REPO}/bin/gh-shim:${SIGBIN}:${PATH}" SWARM_GH_ETAG="${SIGTAGS}" SWARM_GH_RATE="${SIGRATE}" SIG_CALLS="${SIGCALLS}" \
    SIG_READY="${SIGOUT}.ready" "$@" gh api ${SIG_ARGS:-} repos/o/svc/sig < /dev/null > "${SIGOUT}.out" 2> "${SIGOUT}.err" &
  pid=$!
  if [[ "${s}" == TERM ]]; then
    until [[ -e "${SIGOUT}.ready" ]] || (( n++ > 100 )); do sleep 0.1; done
    kill -TERM "${pid}" 2>/dev/null || true
  fi
  wait "${pid}" || rc=$?
  printf '%s\n%s\n%s\n' "${rc}" "$(cat "${SIGOUT}.out")" "$(cat "${SIGOUT}.err")"
}
# sigfresh — no kept files, rate file or calls.
sigfresh() { rm -rf "${SIGTAGS}" "${SIGRATE}"; : > "${SIGCALLS}"; }
# kept — the kept files under SIGTAGS (temp files aside), as a count.
kept() { find "${SIGTAGS}" -name '*.etag' 2>/dev/null | wc -l | tr -d ' '; }
sigfresh; got="$(sigcall TERM SIG_WAIT=1 SIG_TERM_RC=0)"
is "a TERM during a 200 with an ETag: gh's exit code, stdout and stderr, no kept file and no rate line" \
  "$(printf '0\n[1]\nstub: a warning')|0|none" "${got}|$(kept)|$(cat "${SIGRATE}" 2>/dev/null || echo none)"
# The same read with no signal keeps its answer and its rate line, so the case above holds because of the TERM.
sigfresh; got="$(sigcall -)"
is "the same 200 with no signal keeps its answer and writes the rate line" "$(printf '0\n[1]\nstub: a warning')|1|4999 5000 1790000000" \
  "${got}|$(kept)|$(cat "${SIGRATE}" 2>/dev/null || echo none)"
rm -f "${SIGRATE}"; : > "${SIGCALLS}"; got="$(sigcall TERM SIG_WAIT=1)"
is "a TERM during a 304 to a kept answer: nothing served, gh's exit code and stderr, no rate line" \
  "$(printf '143\n\ngh: HTTP 304')|1|none" "${got}|$(grep -c If-None-Match "${SIGCALLS}")|$(cat "${SIGRATE}" 2>/dev/null || echo none)"
sigfresh; got="$(SIG_ARGS=--paginate sigcall TERM SIG_WAIT=1 SIG_TERM_RC=0)"
is "a TERM during a many-page answer: gh runs once, with -i and no plain second call, its output kept as it came, no file" \
  "$(printf '0\n[1]\nstub: a warning')|api --paginate repos/o/svc/sig -i|0" "${got}|$(paste -sd'|' - < "${SIGCALLS}")|$(kept)"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
