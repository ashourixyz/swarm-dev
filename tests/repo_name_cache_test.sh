#!/usr/bin/env bash
# repo_name_cache_test.sh — swarm.sh watch keeps each repo's GitHub owner/name in .swarm/repo-names
# (repo_name, under repo_slug), one line per origin URL, so a repo costs one gh repo view while its origin
# URL is unchanged. Two watch --epic runs over the same repo make one gh repo view between them. A changed
# origin URL makes the next watch ask gh again. Under next with its report cache on, a repo whose name is
# kept costs no gh repo view, and its open PRs are still listed. Under next, a gh repo view cut at the
# report's deadline leaves no line for its URL, so the next watch asks gh again.
# If someone drops the cache read, the first case goes red; if they key it by anything that outlives a
# changed URL, the second does; if next's prefetch (queued_prefetch) reads the origin of a repo whose
# name is kept, the third does; if they keep a cut read's answer, the fourth does.
# gh, herdr and claude are stubs on PATH. gh logs "<caller> <args>" to gh.log, the caller being w for a
# watch and n for next (WATCHER). With ${ROOT}/slow, its repo view prints the name and then sleeps past
# next's deadline, so a cut read has a name to keep. herdr lists one working conductor, conduct-e1, in a
# pane this project recorded, so next reads its watch's repos.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
cleanup() { stop_test_group; rm -rf "${ROOT}"; }
trap cleanup EXIT
export HOME="${ROOT}/home" TMPDIR="${ROOT}/tmp" CLAUDE_CONFIG_DIR="${ROOT}/claude-config"   # under its own root
mkdir -p "${HOME}" "${TMPDIR}" "${ROOT}/bin"
cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${ROOT}/bin/claude"
fails=0
SCALE=0.02   # the sleep scale: a 1.2 s poll
GUARD=120    # the most a watch or next run may take before it is killed
A1=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa

# gh: the repo o/svc, whatever URL names it; PR #3 on story/s1 at A1, open, mergeable and green 40
# minutes, so one watch poll queues it and returns.
printf '#!/bin/sh\nF="%s"\n' "${ROOT}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'EOF'
echo "${WATCHER:--} $*" >> "$F/gh.log"
head="$(cat "$F/head")"
case "$*" in
  "repo view"*) echo o/svc; if [ -f "$F/slow" ]; then sleep 60; fi ;;
  "pr list"*) echo "3 ${head} story/s1" ;;
  "api --paginate repos/o/svc/pulls?"*) echo "3 ${head} story/s1 $(date +%s)" ;;
  "api repos/o/svc/pulls/3 "*) echo MERGEABLE ;;
  "api --paginate repos/o/svc/commits/${head}/check-runs"*)
    DONE="$(perl -MPOSIX=strftime -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime(time - 40 * 60))')"
    echo '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","completed_at":"'"$DONE"'"}]}' ;;
  "api --paginate repos/o/svc/commits/${head}/status"*) echo '{"statuses":[],"total_count":0}' ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
EOF
# herdr: conduct-e1, working, in pane w:7.
cat > "${ROOT}/bin/herdr" <<'EOF'
#!/bin/sh
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "agent list") echo '{"result":{"agents":[{"name":"conduct-e1","agent_status":"working","pane_id":"w:7"}]}}' ;;
  "workspace list") echo '{"result":{"workspaces":[]}}' ;;
esac
EOF
chmod +x "${ROOT}/bin/gh" "${ROOT}/bin/herdr" "${ROOT}/bin/claude"

# The epic e1 has the code story s1 in review, PR #3, and the working conductor conduct-e1.
p="${ROOT}/proj"; SEEN="${p}/.swarm/state/watch-seen"; NAMES="${p}/.swarm/repo-names"
mkdir -p "${p}/.claude/swarm" "${p}/docs/epics" "${p}/docs/stories" "${p}/.swarm/briefs" "${p}/.swarm/state"
: > "${p}/.claude/swarm/config"
git -C "${p}" init -q && git -C "${p}" remote add origin https://github.com/o/svc
printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/e1.md"
printf -- '---\nstatus: review\nkind: code\nepic: e1\nprs: https://github.com/o/svc/pull/3\n---\n' > "${p}/docs/stories/s1.md"
touch "${p}/.swarm/briefs/conduct-e1.md"; echo "w:7 conduct-e1" > "${p}/.swarm/state/tab"
echo "${A1}" > "${ROOT}/head"; : > "${ROOT}/gh.log"

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
# watch1 — one swarm.sh watch --epic e1, to its return, its output in WOUT. watch-seen is reset first,
# so the poll queues #3 again and returns.
watch1() {
  printf 'opened o/svc#3\ndone %s\n' "${A1}" > "${SEEN}"
  WOUT="$(cd "${p}" && env -u HERDR_ENV -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" WATCHER=w SWARM_SLEEP_SCALE="${SCALE}" \
    perl -e 'alarm shift; exec @ARGV' "${GUARD}" bash "${SWARM}" watch --epic e1 2>&1)" || true
  WOUT="$(no_rest_note <<< "${WOUT}")"
}
# views <caller> — how many gh repo view calls <caller> has made since the log was last emptied.
views() { grep -c "^$1 repo view" "${ROOT}/gh.log" || true; }
# kept <url> — the name .swarm/repo-names keeps for <url>, or (none).
kept() {
  if [[ -f "${NAMES}" ]]; then awk -v u="$1" '$1 == u { n = $2 } END { print (n == "" ? "(none)" : n) }' "${NAMES}"; else echo "(none)"; fi
}
QUEUED="queued: o/svc #3 story/s1 green 40m with no review on ${A1:0:7}"

# --- Two watches over the same repo: one gh repo view between them, and the name kept for the URL.
watch1; check "first watch queues #3" "${QUEUED}" "${WOUT}"
watch1; check "second watch queues #3" "${QUEUED}" "${WOUT}"
check "two watches make one gh repo view" 1 "$(views w)"
check "the name is kept for the origin URL" o/svc "$(kept https://github.com/o/svc)"

# --- A changed origin URL: the next watch asks gh again, and keeps the name for the new URL.
git -C "${p}" remote set-url origin git@github.com:o/svc.git; : > "${ROOT}/gh.log"
watch1; check "watch after a URL change queues #3" "${QUEUED}" "${WOUT}"
check "a changed origin URL asks gh again" 1 "$(views w)"
check "the name is kept for the new URL" o/svc "$(kept git@github.com:o/svc.git)"

# --- next with its report cache on (test_helpers.sh turns it off) and the name kept: neither its
# prefetch nor its own resolve asks gh for the name, and it goes on to list the repo's open PRs.
: > "${ROOT}/gh.log"
(cd "${p}" && env -u SWARM_PROJECT -u SWARM_REPORT_CACHE_SECONDS HERDR_ENV=1 PATH="${ROOT}/bin:${PATH}" WATCHER=n \
  SWARM_SLEEP_SCALE="${SCALE}" perl -e 'alarm shift; exec @ARGV' "${GUARD}" bash "${SWARM}" next > /dev/null 2>&1) || true
check "next with the name kept makes no gh repo view" 0 "$(views n)"
check "next with the name kept lists o/svc's open PRs" yes \
  "$(if grep -q '^n pr list -R o/svc ' "${ROOT}/gh.log"; then echo yes; else echo no; fi)"

# --- A read cut at next's deadline: next asks, the read is cut, and nothing is kept for that URL.
git -C "${p}" remote set-url origin https://github.com/o/svc.git; : > "${ROOT}/gh.log"; touch "${ROOT}/slow"
(cd "${p}" && env -u SWARM_PROJECT HERDR_ENV=1 PATH="${ROOT}/bin:${PATH}" WATCHER=n SWARM_SLEEP_SCALE="${SCALE}" \
  SWARM_REPORT_SECONDS=10 perl -e 'alarm shift; exec @ARGV' "${GUARD}" bash "${SWARM}" next > /dev/null 2>&1) || true
rm -f "${ROOT}/slow"
check "next asked gh for the new URL's name" 1 "$(views n)"
check "a cut read keeps no line" "(none)" "$(kept https://github.com/o/svc.git)"
watch1; check "the watch after the cut read asks gh" 1 "$(views w)"

if [[ ${fails} -gt 0 ]]; then echo "${fails} failure(s)"; exit 1; fi
echo "all passed"
