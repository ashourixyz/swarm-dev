# shellcheck shell=bash
# diff_fixtures_ci_gate.sh — tests/speed_run.sh's ci_gate fixtures: each runs a command of the tree under
# test that reads CI through the binary's _ci-gate entry, other than merge (tests/diff_fixtures_merge.sh):
# wait-pr, review-agent --recheck, review --head and next's queued: line. Each runs on the project
# tests/merge_fixture.sh builds (fresh, its gh, herdr and claude stubs), with every stub answer fixed,
# and names ci_gate's check-runs read on the head it judges in FX_CALLS, so a run that never reaches
# ci_gate is red. The body fixtures run the tree's binary itself, never through swarm.sh, so
# tests/nopy_list.txt can bar the programs swarm.sh's own start runs: every case of
# tests/ci_gate_cases/ on `_ci-gate`, in six parts, and `_poll-cache` on a miss and then a hit.
# speed_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034,SC2154 # speed_run.sh reads the FX_ settings; merge_fixture.sh sets P, FX, URL and the rest

DIFF_CI_GATE_FIXTURE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/merge_fixture.sh"

# diff_ci_gate_project — merge_fixture.sh's project under ${ROOT}, fresh: story s in review on ${URL},
# head ${H1} green. The command runs in the project, with the stubs as herdr and, through gh-jq, gh.
# gh-jq runs the gh stub, and for a pr view, pr list or repo view applies the call's -q or --jq filter
# with jq, as gh would: the stub applies only pr view's -q. Before a check-runs read, with
# ${FX}/checks-age, it writes that head's one green check run as finished 45 minutes before the read,
# so ci_gate age's whole minutes are the same however long the run takes to reach it.
# wait-pr polls once a second, which leaves its poll cache off and keeps a tree whose ci_gate never
# passes to one read a second. Every CI wait ends on a read the fixture fixes: the CI limit only bounds
# a slow machine, or such a tree.
diff_ci_gate_project() {
  export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
  # shellcheck source=tests/merge_fixture.sh disable=SC1091 # CI lints without -x; shellcheck -x lints it
  . "${DIFF_CI_GATE_FIXTURE}"
  fresh
  cat > "${ROOT}/gh-jq" <<STUB
#!/usr/bin/env bash
FX="${FX}"; GH="${ROOT}/bin/gh"
STUB
  cat >> "${ROOT}/gh-jq" <<'STUB'
case "$1 $2" in
  "pr view"|"pr list"|"repo view") ;;
  "api --paginate")
    case "$3" in */check-runs*)
      if [ -e "${FX}/checks-age" ]; then
        sha="${3#*/commits/}"; sha="${sha%%/*}"; t=$(($(date +%s) - 2700)); f=+%Y-%m-%dT%H:%M:%SZ
        at="$(date -u -d "@${t}" "${f}" 2>/dev/null || date -u -r "${t}" "${f}")"
        printf '{"total_count":1,"check_runs":[{"name":"test","status":"completed","conclusion":"success","html_url":"https://github.com/o/r/runs/test","completed_at":"%s"}]}\n' "${at}" > "${FX}/${sha}.checks"
      fi ;;
    esac
    exec "${GH}" "$@" ;;
  *) exec "${GH}" "$@" ;;
esac
q=""; args=()
while [ $# -gt 0 ]; do
  case "$1" in -q|--jq) q="$2"; shift 2 ;; *) args+=("$1"); shift ;; esac
done
[ -n "${q}" ] || exec "${GH}" "${args[@]}"
out="$("${GH}" "${args[@]}")" || exit
printf '%s\n' "${out}" | jq -r "${q}"
STUB
  chmod +x "${ROOT}/gh-jq"
  FX_CWD="${P}"; FX_GH="${ROOT}/gh-jq"; FX_HERDR="${ROOT}/bin/herdr"
  FX_ENV=("PATH=${ROOT}/bin:${PATH}" SWARM_MERGE_POLL=1 SWARM_MERGE_CI_SECONDS=120)
}

# diff_ci_gate_git <args>... — git with a fixed author, committer and date, and no signing or hooks,
# so each commit a fixture makes has the same SHA on every run and both trees.
diff_ci_gate_git() {
  GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t \
    GIT_AUTHOR_DATE=2026-01-01T00:00:00Z GIT_COMMITTER_DATE=2026-01-01T00:00:00Z \
    git -c commit.gpgsign=false -c core.hooksPath=/dev/null "$@"
}

# diff_ci_gate_head <sha> — the PR's head is <sha>, with one green check run, no status, and no
# workflow listed at it, so ci_gate head waits on no pull_request workflow.
diff_ci_gate_head() {
  echo "$1" > "${FX}/head"; echo '[]' > "${FX}/workflows.$1"
  checks "${FX}/$1.checks" "$(run test completed success)"; statuses "${FX}/$1.status"
}

# diff_ci_gate_calls <sha> — FX_CALLS: ci_gate's check-runs read on <sha>, as the calls stream logs it
# (the ? quoted). The backslash is doubled because speed_run.sh hands each FX_CALLS value to awk -v,
# which reads \? as ?.
diff_ci_gate_calls() { FX_CALLS=("gh api --paginate repos/o/r/commits/$1/check-runs\\\\?per_page=100"); }

# diff_ci_gate_bin — the tree's binary, as its swarm.sh finds it under speed_run.sh, which passes make
# test's SWARMDEV_BIN on only for a tree with no .git (PASS_BIN): that one, else the one binary_path
# builds from the tree. A tree with no binary.sh (v0.31.2, the stage run's) has no binary: it
# prints nothing. Run in the fixture's build, which keeps the real programs.
diff_ci_gate_bin() {
  local drop=()
  [[ -f "$(tree_binary_sh "${TREE}")" ]] || return 0
  [[ ! -e "${TREE}/.git" ]] || drop=(-u SWARMDEV_BIN)
  # shellcheck disable=SC2016 # the inner bash expands $1
  env ${drop[@]+"${drop[@]}"} bash -c 'source "$2" && binary_path "$1"' _ "${TREE}" "$(tree_binary_sh "${TREE}")"
}
