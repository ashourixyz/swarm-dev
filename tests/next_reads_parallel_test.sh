#!/usr/bin/env bash
# next_reads_parallel_test.sh — `swarm.sh next` on a board whose stories span many repos. A working
# conductor's epic has a story in each of ten repos, plus the project itself, and gh's list of each
# repo's open PRs (queued_prs' read) takes PR_SLEEP seconds. next reads every repo's list at once, so
# under the default 30 s deadline it cuts none of them, where one after another would take over 50 s.
# It keeps each repo's answer in .swarm/report-cache for 90 s: a second next at once makes no list
# call, and one after the answers are made 91 s old reads every repo again. A list cut at the deadline
# makes its section say so on a `not checked:` line naming the read: unlisted_prs' list, and one repo's
# queued list. A stalled list of the user's own PRs holds none of the queued: lines: r1's green,
# mergeable PR is still queued. The cache is on here (test_helpers turns it
# off for every other test).
# Timing holds on a loaded machine: a first run with every list fast measures what next takes besides
# the lists (BASE), and each deadline below adds BASE to its own, so 30 s is the 30 s the lists get. One
# after another they would need over 50 s of it.
# gh, herdr and claude are stubs on PATH. gh logs each call to gh.log. A file slow-<repo> in ROOT
# makes that repo's PR list sleep SLEEP, past any deadline here; slow-unlisted does that to the list of
# the user's own PRs; fast makes every list answer at once; pr-r1 gives r1 one open, mergeable PR, #1
# on story/s1 at SHA, whose one check run passed 40 and a half minutes before gh is asked.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home" TMPDIR="${ROOT}/tmp" CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root
mkdir -p "${HOME}" "${TMPDIR}" "${ROOT}/bin" "${ROOT}/repos"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/bin/claude"
fails=0
REPOS=10         # the story repos, r1 to r10
PR_SLEEP=5       # how long each repo's PR list takes: ten of them one after another pass 30 s
CACHE_AGE=91     # how old the second run's answers are made: past the 90 s they are kept
LIMIT=30         # the default deadline the ten slow lists must fit in, read at once
CUT_LIMIT=10     # the cut run's deadline, past what the fast lists take
SLEEP=120        # a slow read: past every deadline here
SHA=1111111111111111111111111111111111111111

printf '#!/bin/sh\nF="%s"\nPR_SLEEP=%s\nSLEEP=%s\nSHA=%s\n' "${ROOT}" "${PR_SLEEP}" "${SLEEP}" "${SHA}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'EOF'
echo "$*" >> "$F/gh.log"
path=""; for a in "$@"; do case "$a" in repos/*) path="${a%%\?*}" ;; esac; done
case "${path}" in
  repos/o/r1/commits/*/check-runs)
    DONE="$(perl -MPOSIX=strftime -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(time - 40 * 60 - 30))')"
    echo '{"total_count":1,"check_runs":[{"status":"completed","conclusion":"success","completed_at":"'"$DONE"'"}]}'; exit 0 ;;
  repos/o/r1/commits/*/status) echo '{"statuses":[],"total_count":0}'; exit 0 ;;
esac
case "$1 $2" in
  "repo view") echo "o/${3##*/}"; exit 0 ;;
  "pr list")
    case " $* " in
      *" --author @me "*) [ ! -f "$F/slow-unlisted" ] || sleep "$SLEEP"; echo '[]'; exit 0 ;;
    esac
    r="$4"; r="${r#o/}"
    if [ -f "$F/slow-$r" ]; then sleep "$SLEEP"; elif [ ! -f "$F/fast" ]; then sleep "$PR_SLEEP"; fi
    [ ! -f "$F/pr-$r" ] || echo "1 $SHA story/s1"
    exit 0 ;;
esac
echo "stub gh: unexpected $*" >&2; exit 1
EOF
printf '#!/bin/sh\nF="%s"\n' "${ROOT}" > "${ROOT}/bin/herdr"
cat >> "${ROOT}/bin/herdr" <<'EOF'
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
  "agent read") ;;
  "agent list") echo '{"result":{"agents":[{"name":"conduct-e1","agent_status":"working","pane_id":"w:7"}]}}' ;;
esac
EOF
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr" "${ROOT}/bin/claude"

# The project, its repos beside it in ROOT/repos, each with a GitHub origin, and the active epic e1,
# with a story in review in each repo and the conductor conduct-e1 working, in a pane this project
# recorded. No story is ready, so next waits on the conductor.
p="${ROOT}/repos/proj"
mkdir -p "${p}/.claude/swarm" "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/briefs" "${p}/.swarm/state"
: > "${p}/.claude/swarm/config"
git -C "${p}" init -q && git -C "${p}" remote add origin https://github.com/o/proj
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/e1.md"
for i in $(seq 1 "${REPOS}"); do
  git init -q "${ROOT}/repos/r${i}" && git -C "${ROOT}/repos/r${i}" remote add origin "https://github.com/o/r${i}"
  printf -- '---\nstatus: review\nkind: code\nepic: e1\nrepo: r%s\nprs: https://github.com/o/r%s/pull/%s\n---\n' "${i}" "${i}" "${i}" \
    > "${p}/docs/stories/s${i}.md"
done
touch "${p}/.swarm/briefs/conduct-e1.md"; echo "w:7 conduct-e1" > "${p}/.swarm/state/tab"

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
# nextrun [<deadline>] — run next with the stubs, under SWARM_REPORT_SECONDS=<deadline> when given;
# OUT holds its stdout, TOOK its seconds, and gh.log only this run's calls.
nextrun() {
  : > "${ROOT}/gh.log"
  local start; start="$(date +%s)"
  OUT="$(cd "${p}" && env -u SWARM_PROJECT -u SWARM_REPORT_SECONDS -u SWARM_REPORT_CACHE_SECONDS HERDR_ENV=1 ${1:+SWARM_REPORT_SECONDS="$1"} \
    PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" next 2> "${ROOT}/next.err")" || true
  TOOK=$(( $(date +%s) - start ))
}
# lists — the repos whose open PR list (queued_prs' read) gh was asked for this run, each with how
# many times, sorted: "o/r1 1,o/r2 1,...".
lists() {
  awk '$1 == "pr" && $2 == "list" && $3 == "-R" && $0 !~ /--author/ { n[$4]++ } END { for (r in n) print r, n[r] }' \
    "${ROOT}/gh.log" | sort | paste -sd, -
}
# every <n> — lists' answer when gh was asked for each repo's list <n> times.
every() {
  local i out="o/proj $1"
  for i in $(seq 1 "${REPOS}"); do out+=$'\n'"o/r${i} $1"; done
  sort <<< "${out}" | paste -sd, -
}
line() { grep -- "$1" <<< "${OUT}" || echo "(none)"; }

# --- Every list fast, with nothing kept: BASE is what next takes besides its lists.
touch "${ROOT}/fast"; nextrun 600; rm -f "${ROOT}/fast" "${p}/.swarm/report-cache/"*.json
BASE="${TOOK}"
check "fast lists: next cuts no read" "(none)" "$(line '^skipped ')"

# --- Ten slow repos and the project, with 30 s for the lists: every list read, none cut, in one go.
nextrun "$(( LIMIT + BASE ))"
check "ten slow repos: next's step comes first" "wait conduct-e1" "${OUT%%$'\n'*}"
check "ten slow repos: next cuts no read in its 30 s" "(none)" "$(line '^skipped ')"
check "ten slow repos: no section says it was not checked" "(none)" "$(line 'not checked')"
check "ten slow repos: next asks gh for each repo's PR list once" "$(every 1)" "$(lists)"
check "ten slow repos: next ends inside its 30 s" "in time" "$( (( TOOK < LIMIT + BASE )) && echo "in time" || echo "${TOOK} s, past ${LIMIT} + ${BASE} s")"

# --- A second next at once takes every repo's list from the cache: gh is asked for none.
nextrun
check "a second next within 90 s asks gh for no repo's PR list" "" "$(lists)"
check "a second next within 90 s cuts no read" "(none)" "$(line '^skipped ')"

# --- With every kept answer made 91 s old, the next run reads every repo again.
for f in "${p}/.swarm/report-cache/"*.json; do
  python3 -I -c 'import json, sys
d = json.load(open(sys.argv[1])); d["at"] -= float(sys.argv[2]); json.dump(d, open(sys.argv[1], "w"))' "${f}" "${CACHE_AGE}"
done
nextrun
check "a next after 90 s asks gh for each repo's PR list again" "$(every 1)" "$(lists)"

# --- The user's own PR list and r3's list sleep past a short deadline; the rest answer at once, r1's
# with a green, mergeable PR. With nothing kept, each cut list's section says it was not checked and
# names the read; the lists that came back are taken from the cache past the deadline, so only r3's
# says so; and r1, whose lines come before r3's, is queued, as r3's stalled list holds no line before it.
rm -rf "${p}/.swarm/report-cache"; touch "${ROOT}/fast" "${ROOT}/slow-unlisted" "${ROOT}/slow-r3" "${ROOT}/pr-r1"
CUT="$(( CUT_LIMIT + BASE ))"
nextrun "${CUT}"
rm "${ROOT}/fast" "${ROOT}/slow-unlisted" "${ROOT}/slow-r3" "${ROOT}/pr-r1"
check "a cut unlisted read: the unlisted section says it was not checked and names the read" \
  "unlisted: not checked: open PRs of yours that no story or epic lists (gh pr list cut at ${CUT} s)" "$(line '^unlisted: ')"
check "a cut queued read: r3's section says it was not checked and names the read" \
  "not checked: o/r3's open PRs waiting for a review (gh pr list cut at ${CUT} s) (conduct-e1)" "$(line 'o/r3')"
check "a cut queued read: the repos whose list came back are not said to be unchecked" "1" "$(grep -c 'not checked: o/r' <<< "${OUT}" || true)"
check "a cut queued read: r1's green PR, ahead of r3, is still queued" \
  "queued: o/r1 #1 story/s1 green 40m with no review on 1111111 (conduct-e1)" "$(line '^queued: ')"

# --- The user's own PR list stalls past the deadline; r1 has a green, mergeable PR. Its queued: line
# is still worked out, as the stalled read holds no repo's lines.
rm -rf "${p}/.swarm/report-cache"; touch "${ROOT}/fast" "${ROOT}/slow-unlisted" "${ROOT}/pr-r1"
nextrun "${CUT}"
rm "${ROOT}/fast" "${ROOT}/slow-unlisted" "${ROOT}/pr-r1"
check "a stalled unlisted read: r1's green PR is still queued" \
  "queued: o/r1 #1 story/s1 green 40m with no review on 1111111 (conduct-e1)" "$(line '^queued: ')"
check "a stalled unlisted read: no repo's queued lines are said to be unchecked" "(none)" "$(line '^not checked')"
check "a stalled unlisted read: the unlisted section says it was not checked" \
  "unlisted: not checked: open PRs of yours that no story or epic lists (gh pr list cut at ${CUT} s)" "$(line '^unlisted: ')"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failure(s)"; exit 1; fi
echo "all passed"
