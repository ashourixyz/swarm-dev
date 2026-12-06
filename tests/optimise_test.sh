#!/usr/bin/env bash
# optimise_test.sh — swarm.sh optimise on a stand-in project with recorded CI runs, holds and test runs.
# It prints each kind of finding with its numbers, worst first: CI (the slowest jobs and test files of
# the newest green runs, a check red then green on a rerun of the same head, a required check whose
# workflow the merge queue never runs, and one that never fails), clashes (a list file merge unions,
# and the rest), false merge holds by kind, local test times against CI's, and settings that do not
# fit the repo's numbers. A kind with no evidence prints nothing: no codex line with no review bot,
# and only the "no finding" line for a project with no records. It writes nothing without --file.
# With --file it opens one board PR, through swarm.sh board-pr, whose stories are all later.
# gh is a stub that answers from ${FX} and logs each call to gh.log.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
P="${ROOT}/proj"; FX="${ROOT}/fx"; URL=https://github.com/o/r/pull/9
fails=0
is() { if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1"; diff <(echo "$2") <(echo "$3") || true; fails=$((fails + 1)); fi; }

# want — W is stdin, less its last newline: a case's expected lines, from a heredoc outside $(...), which
# bash 3.2 misparses when the text holds a quote.
want() { IFS= read -r -d '' W || true; W="${W%$'\n'}"; }

# ago <minutes> — the UTC time that many minutes ago, as events.tsv and test-runs.tsv write it.
# All from one start, so two spans of equal minutes stay equal.
NOW="$(perl -e 'print time')"
ago() { perl -MPOSIX -e 'print strftime("%Y-%m-%dT%H:%M:%SZ", gmtime($ARGV[0] - $ARGV[1] * 60))' "${NOW}" "$1"; }

# The project: a git repo whose origin reads as github.com/o/r and is a local bare repo, with the board
# in docs/ and two workflows: CI, which the merge queue never runs, and lint, which it does.
mkdir -p "${P}/.claude/swarm" "${P}/docs/stories" "${P}/.github/workflows" "${P}/.swarm" "${FX}" "${ROOT}/bin"
git init -q --bare "${ROOT}/origin.git"; git -C "${ROOT}/origin.git" symbolic-ref HEAD refs/heads/main
git -C "${P}" init -q; git -C "${P}" symbolic-ref HEAD refs/heads/main
git -C "${P}" remote add origin https://github.com/o/r.git
git -C "${P}" config url."${ROOT}/origin.git".insteadOf https://github.com/o/r.git
printf 'board_dir = docs\nqueue_minutes = 10\n' > "${P}/.claude/swarm/config"
printf '.swarm/\n' > "${P}/.gitignore"
# ci.yml's test job has no name: of its own, only a step's with: name:, so its check is test.
printf 'name: CI\non:\n  pull_request:\n  push:\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/upload-artifact@v4\n        with:\n          name: logs\n' > "${P}/.github/workflows/ci.yml"
printf 'name: lint\non: [pull_request, merge_group]\njobs:\n  sc:\n    name: shellcheck\n    runs-on: ubuntu-latest\n' > "${P}/.github/workflows/lint.yml"
git -C "${P}" add -A && git -C "${P}" commit -qm init && git -C "${P}" push -q -u origin main

# gh: each read optimise makes, from ${FX}; board-pr's pr list and pr create; anything else fails.
cat > "${ROOT}/bin/gh" <<STUB
#!/usr/bin/env bash
FX="${FX}"; URL="${URL}"
echo "\$*" >> "${ROOT}/gh.log"
STUB
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$*" in
  "repo view o/r --json defaultBranchRef") echo '{"defaultBranchRef":{"name":"main"}}' ;;
  "run list -R o/r "*) cat "${FX}/runs.json" ;;
  "api repos/o/r/rules/branches/main") cat "${FX}/rules.json" ;;
  # The repo moved from old/r to o/r, unless old-repo says old/r is a repo of its own.
  "api repos/o/r") echo '{"full_name":"o/r"}' ;;
  "api repos/old/r") if [ -e "${FX}/old-repo" ]; then echo '{"full_name":"old/r"}'; else echo '{"full_name":"o/r"}'; fi ;;
  "api repos/o/r/branches/main/protection")
    [ ! -e "${FX}/protection.403" ] || { echo "gh: Resource not accessible by integration (HTTP 403)" >&2; exit 1; }
    cat "${FX}/protection.json" 2>/dev/null || { echo "gh: Branch not protected (HTTP 404)" >&2; exit 1; } ;;
  "api repos/o/r/pulls/"*"/commits?per_page=100") n="${2#repos/o/r/pulls/}"; cat "${FX}/commits-${n%%/*}.json" ;;
  "api repos/o/r/actions/runs/101/jobs?per_page=100&page=1") cat "${FX}/jobs.json" ;;
  "api repos/o/r/actions/runs/101/jobs?per_page=100&page=2") cat "${FX}/jobs-2.json" 2>/dev/null || echo '{"jobs":[]}' ;;
  "api repos/o/r/actions/runs/102/attempts/1/jobs?per_page=100&page=1") cat "${FX}/attempt.json" ;;
  "api repos/o/r/actions/runs/102/attempts/2/jobs?per_page=100&page=1") cat "${FX}/attempt2.json" ;;
  # An older gh (old-gh) does not know --allow-escape-sequences.
  "api repos/o/r/actions/jobs/"*"/logs --allow-escape-sequences")
    [ ! -e "${FX}/old-gh" ] || { echo "unknown flag: --allow-escape-sequences" >&2; exit 1; }
    j="${2#repos/o/r/actions/jobs/}"; cat "${FX}/log-${j%/logs}.txt" 2>/dev/null || true ;;
  "api repos/o/r/actions/jobs/"*"/logs")
    [ -e "${FX}/old-gh" ] || { echo "the response contains terminal escape sequences" >&2; exit 1; }
    j="${2#repos/o/r/actions/jobs/}"; cat "${FX}/log-${j%/logs}.txt" 2>/dev/null || true ;;
  "api graphql "*mergeQueue*) cat "${FX}/queue.json" ;;
  "api graphql "*) cat "${FX}/reviews.json" ;;
  "pr list "*) echo '[]' ;;
  "pr create "*) echo "${URL}" ;;
  *) echo "gh stub: no answer for: $*" >&2; exit 1 ;;
esac
STUB
chmod +x "${ROOT}/bin/gh"

# CI: three green CI runs on pull_request (10, 20 and 12 min; 102 a rerun whose first attempt had shard 2
# red), one still running, and 20 green lint runs in the merge queue. 101 is the newest green CI run and
# the longest newest green run, so its jobs and logs are read.
# run <id> <head> <workflow> <event> <status> <conclusion> <attempt> <minutes> [<workflow id>] — one run;
# the workflow id is 1 for CI and 2 for lint unless given.
run() {
  local wf="${9:-}"; [[ -n "${wf}" ]] || { wf=1; [[ "$3" != lint ]] || wf=2; }
  printf '{"databaseId":%s,"headSha":"%s","workflowName":"%s","workflowDatabaseId":%s,"event":"%s","status":"%s","conclusion":"%s","attempt":%s,"startedAt":"2026-12-01T10:00:00Z","updatedAt":"2026-12-01T10:%02d:00Z"}' \
    "$1" "$2" "$3" "${wf}" "$4" "$5" "$6" "$7" "$8"
}
{
  # 99, the newest, is a green run of another workflow file named CI too (id 3), in the merge queue.
  printf '['; run 99 q0 CI merge_group completed success 1 1 3; printf ','
  run 100 h0 CI pull_request in_progress '' 1 5; printf ','
  run 101 h1 CI pull_request completed success 1 10; printf ','
  run 102 h2 CI pull_request completed success 2 20; printf ','
  run 103 h3 CI pull_request completed success 1 12
  for i in $(seq 1 20); do printf ','; run $((200 + i)) "l${i}" lint merge_group completed success 1 1; done
  printf ']\n'
} > "${FX}/runs.json"
# The required checks: shellcheck and an app's check from a ruleset, test from classic branch protection.
echo '[{"type":"merge_queue"},{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"shellcheck"},{"context":"external-app"}]}}]' > "${FX}/rules.json"
echo '{"required_status_checks":{"contexts":["test"],"checks":[]}}' > "${FX}/protection.json"
echo '{"data":{"repository":{"mergeQueue":null}}}' > "${FX}/queue.json"
job() { printf '{"id":%s,"name":"%s","conclusion":"%s","started_at":"2026-12-01T10:00:00Z","completed_at":"2026-12-01T10:%02d:%02dZ"}' "$1" "$2" "$3" $(($4 / 60)) $(($4 % 60)); }
# A skipped job (deploy) took no time: it is no slow job, and its log is not read. A second job named
# shard 1 took 30 s: the longer of the two is shard 1's time.
echo "{\"jobs\":[$(job 11 'shard 1' success 300),$(job 12 'shard 2' success 200),$(job 13 lint success 30),$(job 14 deploy skipped 0),$(job 15 'shard 1' success 30)]}" > "${FX}/jobs.json"
# Run 102's first attempt had shard 2 and shard 3 red; its rerun had shard 2 green and shard 3 skipped,
# so only shard 2 was red, then green.
echo "{\"jobs\":[$(job 21 'shard 1' success 300),$(job 22 'shard 2' failure 200),$(job 23 'shard 3' failure 10)]}" > "${FX}/attempt.json"
echo "{\"jobs\":[$(job 31 'shard 1' success 300),$(job 32 'shard 2' success 200),$(job 33 'shard 3' skipped 0)]}" > "${FX}/attempt2.json"
printf '2026-12-01T10:01:00.1Z ok   tests/a_test.sh 280s\n2026-12-01T10:01:01.1Z ok   tests/b_test.sh 15s\n' > "${FX}/log-11.txt"
printf '2026-12-01T10:01:00.1Z ok   tests/c_test.sh 190s\n' > "${FX}/log-12.txt"
# reviews <bot PRs> <PRs> — the graphql answer: that many merged PRs, the first <bot PRs> reviewed by a bot.
reviews() {
  local i out=""
  for i in $(seq 1 "$2"); do
    if (( i <= $1 )); then out+='{"reviews":{"nodes":[{"author":{"__typename":"User"}},{"author":{"__typename":"Bot"}}]}},'
    else out+='{"reviews":{"nodes":[{"author":{"__typename":"User"}}]}},'; fi
  done
  echo "{\"data\":{\"repository\":{\"pullRequests\":{\"nodes\":[${out%,}]}}}}" > "${FX}/reviews.json"
}
reviews 0 6

# The records: two clash holds that ended in a build (100 min on a list file, 60 on bin/swarm.sh), and
# three dropped-lines holds: c merged by hand after its answer with no commit after the hold (110 min),
# d which swarm.sh merge passed later, and e merged by hand after a commit that answered the hold.
{
  printf '%s\thold\ta\tw:p\tok (clashes with x (building) on docs/port/env.tsv:rows; starts once that PR merges) ~~ version=1\n' "$(ago 600)"
  printf '%s\tstory\ta\tw:p\tok ~~ version=1\n' "$(ago 500)"
  printf '%s\thold\tb\tw:p\tok (clashes with y (building) on bin/swarm.sh:dispatch; starts once that PR merges) ~~ version=1\n' "$(ago 400)"
  printf '%s\tstory\tb\tw:p\tok ~~ version=1\n' "$(ago 340)"
  held="(dropped base lines: 1, first f: x); the builder restores them in a commit of its own, or the user reads the PR's answer and merges by hand ~~ hold=dropped-lines version=1"
  printf '%s\treview\tc\tw:p\tok (https://github.com/o/r/pull/3 https://github.com/old/r/pull/3) ~~ round=1\n' "$(ago 310)"
  printf '%s\tmerge\tc\tw:p\theld: c %s\n' "$(ago 300)" "${held}"
  printf '%s\treconcile\tc\tw:p\tok (finished by its PR) ~~ version=1\n' "$(ago 190)"
  printf '%s\tmerge\td\tw:p\theld: d %s\n' "$(ago 150)" "${held}"
  printf '%s\tmerge\td\tw:p\tok ~~ version=1\n' "$(ago 140)"
  printf '%s\treview\te\tw:p\tok (https://github.com/o/r/pull/5) ~~ round=1\n' "$(ago 135)"
  printf '%s\tmerge\te\tw:p\theld: e %s\n' "$(ago 130)" "${held}"
  printf '%s\treconcile\te\tw:p\tok (finished by its PR) ~~ version=1\n' "$(ago 100)"
} > "${P}/.swarm/events.tsv"
echo "[{\"commit\":{\"committer\":{\"date\":\"$(ago 320)\"}}}]" > "${FX}/commits-3.json"
# PR 5's commit after the hold comes first in the list: its dates are out of order, as a rebase can leave them.
echo "[{\"commit\":{\"committer\":{\"date\":\"$(ago 120)\"}}},{\"commit\":{\"committer\":{\"date\":\"$(ago 320)\"}}}]" > "${FX}/commits-5.json"
# Test runs: tests/a_test.sh alone on main twice (900 and 1100 s, against 280 s in CI), tests/c_test.sh
# once (200 s, against 190), and five builder runs of 40 to 50 min.
tr_line() { printf '%s\t%s\t%s\t1\t%s\t%s\t1.0\t4\t0\t0\t42\n' "$(ago 90)" "$(ago 80)" "$1" "$2" "$3"; }
{
  tr_line 900 tests/a_test.sh main; tr_line 1100 tests/a_test.sh main; tr_line 200 tests/c_test.sh main
  for s in 2400 2500 2600 2700 3000; do tr_line "${s}" 3 story/x; done
} > "${P}/.swarm/test-runs.tsv"

# sw <args> — swarm.sh optimise from the project, outside herdr; sets rc, stdout in out, stderr in err.
sw() {
  rc=0
  (cd "${P}" && env -u HERDR_ENV -u HERDR_PANE_ID -u SWARM_PROJECT PATH="${ROOT}/bin:${PATH}" bash "${SWARM}" "$@" \
    > "${ROOT}/out" 2> "${ROOT}/err") || rc=$?
}
# kind <kind> — the lines of that kind of finding, numbered as printed.
kind() { grep -E "^[0-9]+\. $1: " "${ROOT}/out" || true; }
# tree — every file of the project but .git, with its checksum, and the origin's branches. Not
# .swarm/gh-calls.tsv, where the gh shim logs each gh call of any swarm.sh command.
tree() {
  (cd "${P}" && find . -path ./.git -prune -o -path ./.swarm/gh-calls.tsv -prune -o -type f -print | LC_ALL=C sort | xargs cksum
   git -C "${ROOT}/origin.git" branch --list)
}

before="$(tree)"
sw optimise
is "optimise exits 0, with nothing on stderr" "0|" "${rc}|$(cat "${ROOT}/err")"
want <<'WANT'
1. ci: required check "test" comes from .github/workflows/ci.yml, which does not run on merge_group, so the merge queue waits for a check that never comes. Fix: add merge_group to .github/workflows/ci.yml's on:.
6. ci: job "shard 1" took 300 s in run 101 (CI), one of its 3 jobs, and the workflow ran 3 times of the last 24 runs. Fix: split the job, or cut what it waits on.
7. ci: tests/a_test.sh took 280 s in run 101 (CI), of the 3 test files its logs timed. Fix: split it into files by what it checks, or cut its fixed sleeps and slow polls.
8. ci: check "shard 2" was red, then green on a rerun of the same head, 1 time in the last 24 runs. Fix: find why it flakes from a red run's log and fix the test or the code under it.
9. ci: job "shard 2" took 200 s in run 101 (CI), one of its 3 jobs, and the workflow ran 3 times of the last 24 runs. Fix: split the job, or cut what it waits on.
10. ci: tests/c_test.sh took 190 s in run 101 (CI), of the 3 test files its logs timed. Fix: split it into files by what it checks, or cut its fixed sleeps and slow polls.
11. ci: job "lint" took 30 s in run 101 (CI), one of its 3 jobs, and the workflow ran 3 times of the last 24 runs. Fix: split the job, or cut what it waits on.
12. ci: tests/b_test.sh took 15 s in run 101 (CI), of the 3 test files its logs timed. Fix: split it into files by what it checks, or cut its fixed sleeps and slow polls.
13. ci: required check "shellcheck" (.github/workflows/lint.yml): its workflow passed 20 of the last runs and failed none. Fix: break what it guards and see it go red; if it cannot, stop requiring it.
WANT
is "ci: the slowest jobs and test files of run 101, the rerun's flaky check, a required check (from classic protection) the queue never runs and one (from a ruleset) that never fails" "${W}" "$(kind ci)"
want <<'WANT'
3. clashes: docs/port/env.tsv held 1 story 100 min in 1 clash hold in 30 days; it is a list file swarm.sh merge already unions, so the holds bought nothing. Fix: count no clash between two stories whose only shared touches are list files merge unions.
4. clashes: bin/swarm.sh:dispatch held 1 story 60 min in 1 clash hold in 30 days. Fix: split bin/swarm.sh along the part these stories share, so each names a part of its own.
WANT
is "clashes: the list file merge unions, apart from the rest" "${W}" "$(kind clashes)"
is "holds: the dropped-lines hold merged by hand with no commit after it is false; one merge passed later, or answered by a commit, is not" \
  "2. holds: 1 of 3 dropped-lines holds that ended in 30 days ended in a hand merge after the PR's answer, with no commit after the hold, so the user ruled them false; they waited 110 min. Fix: read those PRs' answers for what the dropped-lines check flags that it should pass, and fix the check." "$(kind holds)"
is "local tests: tests/a_test.sh's local median against CI's time; tests/c_test.sh's small gap is no finding" \
  "5. local tests: tests/a_test.sh takes 1000 s locally (the median of 2 runs) against 280 s in CI run 101, 3.6 times as long. Fix: run the tests where CI runs them, such as a Linux container with CI's tools, or let CI be the gate." "$(kind 'local tests')"
want <<'WANT'
14. settings: queue_minutes is 10, but the median CI time of the last 3 PR heads is 12 min, longer than it. Fix: set queue_minutes = 15 in .claude/swarm/config.
15. settings: stall_minutes is 30, but the builders' test runs take 50 min at p90 (5 runs in 30 days), so a builder mid-run can be called stalled. Fix: set stall_minutes = 50 in .claude/swarm/config.
WANT
is "settings: each names its value, the value it suggests and the numbers; no codex line with no review bot" "${W}" "$(kind settings)"
is "every line is a finding, and none was skipped" 15 "$(wc -l < "${ROOT}/out" | tr -d ' ')"
is "optimise wrote nothing: the project's files, events.tsv and origin's branches are as they were" "${before}" "$(tree)"
is "optimise opened no PR" "" "$(grep '^pr create' "${ROOT}/gh.log" || true)"

# --- A review bot on most PRs: codex = on gets its suggestion.
reviews 4 6
sw optimise
is "settings: codex = off where a bot reviews most PRs, with the numbers" \
  "settings: codex is on, but a review bot reviewed 4 of 6 recent merged PRs, so codex reviews what the bot already does. Fix: set codex = off in .claude/swarm/config." \
  "$(kind settings | grep codex | sed -E 's/^[0-9]+\. //')"
reviews 0 6

# --- An older gh that does not know --allow-escape-sequences: the logs are read without it.
touch "${FX}/old-gh"
sw optimise
is "an older gh: the test files' times still come from the logs, and nothing is skipped" "3|0" \
  "$(grep -c '^[0-9]*\. ci: tests/' "${ROOT}/out" || true)|$(grep -c '^skipped:' "${ROOT}/out" || true)"
rm "${FX}/old-gh"

# --- A merge queue set through classic protection, with no ruleset rule: GitHub's mergeQueue says so.
cp "${FX}/rules.json" "${ROOT}/rules.json"
echo '[{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"shellcheck"}]}}]' > "${FX}/rules.json"
echo '{"data":{"repository":{"mergeQueue":{"id":"q"}}}}' > "${FX}/queue.json"
sw optimise
is "a queue from classic protection: the required check the queue never runs still prints" 1 \
  "$(grep -c '^[0-9]*\. ci: required check "test" comes from .github/workflows/ci.yml, which does not run on merge_group' "${ROOT}/out" || true)"
mv "${ROOT}/rules.json" "${FX}/rules.json"; echo '{"data":{"repository":{"mergeQueue":null}}}' > "${FX}/queue.json"

# --- A workflow file that cannot be read is skipped, and said.
chmod 000 "${P}/.github/workflows/lint.yml"
sw optimise
is "an unreadable workflow file: a skipped: line naming it, and no merge_group blocker, as it may give the check" "1|0" \
  "$(grep -c '^skipped: ci workflow files: .github/workflows/lint.yml: ' "${ROOT}/out" || true)|$(grep -c 'does not run on merge_group' "${ROOT}/out" || true)"
chmod 644 "${P}/.github/workflows/lint.yml"

# --- c's review named its PR under two owners: when GitHub says they are two repos, which was held is
# unknown, and the hold is not counted false.
touch "${FX}/old-repo"
sw optimise
is "two repos' PRs of one number: no false hold" "" "$(kind holds)"
rm "${FX}/old-repo"

# --- A run with more than a page of jobs: 100 quick ones on page 1, run 101's own jobs on page 2.
mv "${FX}/jobs.json" "${FX}/jobs-2.json"
{ printf '{"jobs":['; for i in $(seq 100 199); do printf '%s' "$(job "${i}" "quick ${i}" success 1)"; [ "${i}" = 199 ] || printf ','; done; printf ']}\n'; } > "${FX}/jobs.json"
sw optimise
is "the jobs on a second page: its slowest job still prints, as one of the 103 that ran" 1 \
  "$(grep -c '^[0-9]*\. ci: job "shard 1" took 300 s in run 101 (CI), one of its 103 jobs' "${ROOT}/out" || true)"
mv "${FX}/jobs-2.json" "${FX}/jobs.json"

# --- A hold on a bare file name: it counts when the project's root holds that file.
cp "${P}/.swarm/events.tsv" "${ROOT}/events.bak"; : > "${P}/Makefile"
{ printf '%s\thold\tz\tw:p\tok (clashes with y (building) on Makefile; starts once that PR merges)\n' "$(ago 50)"
  printf '%s\tstory\tz\tw:p\tok\n' "$(ago 20)"; } >> "${P}/.swarm/events.tsv"
sw optimise
is "a bare file name in the project's root: its clash hold counts" 1 "$(grep -c '^[0-9]*\. clashes: Makefile held 1 story 30 min in 1 clash hold' "${ROOT}/out" || true)"
mv "${ROOT}/events.bak" "${P}/.swarm/events.tsv"; rm "${P}/Makefile"

# --- No evidence: no records, no runs, no rules, no workflows. Only the no-finding line.
mv "${P}/.swarm/events.tsv" "${P}/.swarm/test-runs.tsv" "${P}/.github/workflows/ci.yml" "${P}/.github/workflows/lint.yml" "${ROOT}"
mv "${FX}/runs.json" "${FX}/protection.json" "${ROOT}/"; echo '[]' > "${FX}/runs.json"; mv "${FX}/rules.json" "${ROOT}/rules.json"; echo '[]' > "${FX}/rules.json"
sw optimise
is "no evidence: only the no-finding line" "0|no finding: the records read show nothing that slows the swarm" "${rc}|$(cat "${ROOT}/out")"
mv "${ROOT}/events.tsv" "${ROOT}/test-runs.tsv" "${P}/.swarm/"; mv "${ROOT}/ci.yml" "${ROOT}/lint.yml" "${P}/.github/workflows/"
mv "${ROOT}/runs.json" "${ROOT}/rules.json" "${ROOT}/protection.json" "${FX}/"

# --- A read gh fails says so, and the rest still print: classic protection unreadable leaves the
# ruleset's checks.
touch "${FX}/protection.403"
sw optimise
is "a failed read: a skipped: line naming it; the ruleset's required check still prints" \
  "skipped: ci required checks: gh api repos/o/r/branches/main/protection: gh: Resource not accessible by integration (HTTP 403)|1" \
  "$(grep '^skipped:' "${ROOT}/out" || true)|$(grep -c '^[0-9]*\. ci: required check' "${ROOT}/out" || true)"
rm "${FX}/protection.403"

# --- --file: findings 3 and 4 (the two clashes) as later stories, in one board PR.
: > "${ROOT}/gh.log"
sw optimise --file 3,4
is "--file exits 0" 0 "${rc}"
is "--file opened one board PR" 1 "$(grep -c '^pr create' "${ROOT}/gh.log" || true)"
is "--file printed each story it filed and the PR" "filed: stories-that-only-add-rows-to-docs-port-env-tsv (later)|filed: stories-no-longer-clash-on-bin-swarm-sh-dispatch (later)|${URL}" \
  "$(grep -E '^(filed:|https:)' "${ROOT}/out" | paste -sd'|' -)"
branch="$(git -C "${ROOT}/origin.git" branch --list 'board/optimise-*' --format='%(refname:short)')"
files="$(git -C "${ROOT}/origin.git" diff --name-only main "${branch}" 2>/dev/null || true)"
is "the board PR's branch holds the two stories and nothing else" \
  "docs/stories/stories-no-longer-clash-on-bin-swarm-sh-dispatch.md|docs/stories/stories-that-only-add-rows-to-docs-port-env-tsv.md" "$(paste -sd'|' - <<< "${files}")"
st=""
for f in ${files}; do st+="$(git -C "${ROOT}/origin.git" show "${branch}:${f}" | sed -n 's/^status: //p')|"; done
is "every story it filed is later" "later|later|" "${st}"
sw optimise --file 99
is "--file refuses a number past the findings" "2|swarm: optimise: there is no finding 99: it printed 15" "${rc}|$(cat "${ROOT}/err")"

[[ ${fails} -eq 0 ]] || { echo "${fails} failure(s)"; exit 1; }
echo "all optimise tests passed"
