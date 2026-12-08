# shellcheck shell=bash
# diff_fixtures_watch_merged.sh — tests/diff_run.sh's fixture for watch's merged line: a conductor's
# watch --epic over a gh stub where no PR merged. The epic's PR #2 is open, its checks finished, and
# already recorded open in watch-seen; its PR #3 is recorded merged. A tree with the binary's
# _watch-merged entry judges the poll in Go, which adds no record and reads no PR here; an older tree
# has no merged line. Both must print the same checks-finished line, write the same files and make the
# same gh calls. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its
# header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# watch_merged_project — the project at ${ROOT}/proj: epic fin with story y in review, built in repo
# svc (${ROOT}/repos/svc, origin o/svc), and the gh stub ${ROOT}/gh-watch, which answers from
# ${ROOT}/prlist.json and fails the GraphQL poll, so the watch reads by REST.
watch_merged_project() {
  local p="${ROOT}/proj"
  mkdir -p "${p}/.claude/swarm" "${p}/.swarm/state" "${p}/docs/epics" "${p}/docs/stories" "${ROOT}/repos"
  echo "repos_dir = ${ROOT}/repos" > "${p}/.claude/swarm/config"
  git init -q "${ROOT}/repos/svc"
  git -C "${ROOT}/repos/svc" remote add origin https://github.com/o/svc
  printf -- '---\nstatus: active\n---\n' > "${p}/docs/epics/fin.md"
  printf -- '---\nstatus: review\nkind: code\nepic: fin\nrepo: svc\n---\n' > "${p}/docs/stories/y.md"
  printf 'opened o/svc#2\nopen o/svc#2 y fin\nopen o/svc#3 z fin\nmerged o/svc#3\n' > "${p}/.swarm/state/watch-seen"
  echo '[{"number": 2, "head": {"ref": "story/y", "sha": "head2"}, "updated_at": "2026-01-01T00:00:00Z"}]' > "${ROOT}/prlist.json"
  printf '#!/bin/sh\nF="%s"\n' "${ROOT}" > "${ROOT}/gh-watch"
  cat >> "${ROOT}/gh-watch" <<'STUB'
q=""; for a in "$@"; do [ "$p" = -q ] && q="$a"; p="$a"; done
case "$1 $2" in
  "repo view") echo "${3#https://github.com/}"; exit 0 ;;
esac
case "$2 $3" in
  "--paginate repos/o/svc/pulls?"*) jq -r "$q" "$F/prlist.json"; exit ;;
esac
case "$2" in
  repos/o/svc/pulls/*) echo MERGEABLE ;;
  repos/o/svc/commits/*/check-runs*) echo '1 0' ;;
  *) echo "stub gh: unexpected $*" >&2; exit 1 ;;
esac
STUB
  chmod +x "${ROOT}/gh-watch"
  FX_CWD="${p}"; FX_GH="${ROOT}/gh-watch"
  # A scaled poll under 2 s leaves the poll cache off, so no kept read's time stamp differs.
  FX_ENV=(SWARM_SLEEP_SCALE=0.002)
  # The list read, its whole argument: a call matches only in full or up to a space. Each backslash is
  # doubled because diff_run.sh hands each FX_CALLS value to awk -v.
  FX_CALLS=('gh api --paginate repos/o/svc/pulls\\?state=open\\&per_page=100\\&sort=updated\\&direction=desc')
}

# watch --epic fin with nothing merged: one poll, PR #2's checks finished on head2, exit 0.
fx_watch_merged_none() {
  watch_merged_project
  FX_CMD=(bash "${TREE}/bin/swarm.sh" watch --epic fin)
}
