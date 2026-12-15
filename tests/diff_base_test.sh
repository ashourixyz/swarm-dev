#!/usr/bin/env bash
# diff_base_test.sh — tests/diff_run.sh --base, which the diff-run workflow runs on each PR, and
# scripts/diff-run-branches.sh, which names the head's branches for it. The head is a git checkout
# holding the harness, its fixtures and scripts/allow/, as CI's is. (1) With the head on story/a: a
# difference a's entry covers passes; one only b's entry covers is red, with b's entry on the base
# (committed before the head's commit) and with b's entry added by the head; b's entry added by the
# head with no difference behind it is not red. (2) With no story branch, every difference is red,
# and the run says no entry applies. A malformed entry of a story --base leaves out still stops the
# run, and --base with --stage, or --branch without --base, is a bad argument. (3) A merge group:
# diff-run-branches.sh names the head branch of each queue entry up to the group's head commit and
# no later one, so the group's two story PRs, each with an entry for its own change, pass; with one
# entry removed the run is red, naming that PR's change. A story whose PR the base has merged is left
# out, with one line naming its entry and why: one whose entry the base holds with the same bytes, so a
# group whose base merged a PR the queue still lists passes, and one that has left the board. A story
# whose entry the head changed from the base's, one still on the board and one the board never held
# are kept. A pull_request run names its own head branch, and a push none. A group whose head the whole
# queue holds in no entry has left it and names none; one past a read's entries, a queue read that fails
# three times (two are tried again), no BASE_SHA and a base git cannot read are errors.
# (4) In .github/workflows/diff-run.yml the gate step runs the base's copy of scripts/board-only.sh, and every step after it runs only when the gate
# says the PR is not board-only, so a board-only PR skips them. (5) A background step's calls are a
# stream of their own under --base, as without it: a call changed within a step is red by the step's
# label, passes once the head story's entry names that stream's lines, and a step only one tree has
# is red. Under --times, a repeat that differs from its own tree's first run is red under --base too.
# (6) pr: is optional: an entry with none applies to its story's branch, and the run names its PR by
# that branch, and two entries with none do not clash. A pr: that is not a number is refused, and so
# are two entries that give the same one.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
# A diff_run.sh still running gets a TERM and is waited on first: its own EXIT trap kills the fixture
# commands' groups, which stop_test_group, holding only this test's group, never reaches.
DR_PID=""
trap '[[ -z "${DR_PID}" ]] || { kill -TERM "${DR_PID}" 2>/dev/null; wait "${DR_PID}" 2>/dev/null; }; stop_test_group; rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
export HOME="${ROOT}/home"; mkdir -p "${HOME}"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
fails=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1: $2"; sed 's/^/  | /' "${ROOT}/out"; fails=$((fails + 1)); }

# The base tree and the head checkout, as the workflow has them. The head runs the harness, so its
# fixtures and its scripts/allow/ are the ones read.
BASE="${ROOT}/base" HEAD="${ROOT}/head"
for t in "${BASE}" "${HEAD}"; do
  mkdir -p "${t}/tests"
  (cd "${REPO}" && tar -cf - tests/diff_run.sh tests/swarm_commands.sh tests/diff_allow.py tests/diff_fixtures_*.sh scripts/diff-run-branches.sh) | tar -C "${t}" -xf -
done
cat > "${HEAD}/tests/diff_fixtures_probe.sh" <<'FX'
# shellcheck shell=bash disable=SC2034
fx_probe() { FX_CMD=(bash "${TREE}/probe.sh"); }
FX
git -C "${HEAD}" init -q -b story/a
git -C "${HEAD}" -c user.name=t -c user.email=t@t add -A
git -C "${HEAD}" -c user.name=t -c user.email=t@t commit -q -m base
FIRST="$(git -C "${HEAD}" rev-parse HEAD)"   # a base with no allow entry
# commit <msg> — commit everything in the head checkout.
commit() { git -C "${HEAD}" add -A && git -C "${HEAD}" -c user.name=t -c user.email=t@t commit -q -m "$1"; }
# probe <base's output> <head's output> — what fx_probe prints on each tree, a line a word.
probe() {
  printf 'printf "%%s\\n" %s\n' "$1" > "${BASE}/probe.sh"
  printf 'printf "%%s\\n" %s\n' "$2" > "${HEAD}/probe.sh"
}

# run <rc> [diff_run args...] — run the head's diff_run.sh, base against head, on fx_probe; its output
# in ${ROOT}/out.
run() {
  local want="$1" rc=0; shift
  bash "${HEAD}/tests/diff_run.sh" "$@" "${BASE}" "${HEAD}" probe > "${ROOT}/out" 2>&1 &
  DR_PID=$!; wait "${DR_PID}" || rc=$?; DR_PID=""
  [[ ${rc} == "${want}" ]] || { echo "exit ${rc}, not ${want}"; return 1; }
}
# expect <name> <rc> <line> [diff_run args...] — the run exits <rc> and prints a line holding <line>.
expect() {
  local name="$1" want="$2" line="$3"; shift 3
  if ! run "${want}" "$@" > "${ROOT}/why"; then bad "${name}" "$(cat "${ROOT}/why")"
  elif ! grep -qF -- "${line}" "${ROOT}/out"; then bad "${name}" "no line '${line}'"
  else ok "${name}"; fi
}
# lacks <name> <line> — the last run printed no line holding <line>.
lacks() { if grep -qF -- "$2" "${ROOT}/out"; then bad "$1" "a line '$2'"; else ok "$1"; fi; }

FENCE='```'
# entry <slug> <pr> <old> <new> — the head's scripts/allow/stage-1/<slug>.md: one probe stdout hunk
# that turns the line <old> into <new>. An empty <pr> leaves the pr: line out.
entry() {
  local pr_line=""
  [[ -z "$2" ]] || pr_line="pr: $2"$'\n'
  mkdir -p "${HEAD}/scripts/allow/stage-1"
  printf -- '---\nstory: %s\n%skind: stage\n---\n\n# %s\n\n## probe stdout\n\n%s\n-%s\n+%s\n%s\n' \
    "$1" "${pr_line}" "$1" "${FENCE}diff" "$3" "$4" "${FENCE}" > "${HEAD}/scripts/allow/stage-1/$1.md"
}
drop() { rm -f "${HEAD}/scripts/allow/stage-1/$1.md"; }

# (1) The head, on story/a, changes two to TWO.
probe "one two" "one TWO"
entry a 11 two TWO
commit "a's entry"
expect "a difference the head story's own entry covers passes" 0 "same probe" --base --branch story/a
expect "--base says whose entries apply" 0 "allow: --base applies the entries of a alone" --base --branch story/a
drop a; entry b 12 two TWO
commit "b's entry, on the base"
expect "a difference only b's entry covers, with b's entry on the base, is red" 1 "DIFF probe stdout" --base --branch story/a
expect "a story with no entry is named as having none" 1 "the entries of a (no entry) alone" --base --branch story/a
git -C "${HEAD}" reset -q --soft HEAD~1
expect "a difference only b's entry covers, with b's entry added by the head, is red" 1 "+TWO" --base --branch story/a
drop b; entry a 11 two TWO; entry b 12 one ONE
expect "b's entry added by the head with no difference behind it is not red" 0 "same probe" --base --branch story/a
lacks "b's entry is never applied, so it cannot fail to apply" "ALLOW-FAIL"

# (2) No story branch, a bad entry left out, and bad arguments.
expect "a branch that is no story branch names no entry" 1 "--base: board/x is no story/<slug> branch" --base --branch board/x
expect "with no story, the run says no entry applies" 1 "allow: --base names no story" --base
printf -- '---\nstory: b\npr: 12\nkind: stage\n---\n\n# b\n' > "${HEAD}/scripts/allow/stage-1/b.md"
expect "a malformed entry of a story --base leaves out stops the run" 2 "the entry has no hunks" --base --branch story/a
drop b
expect "--base with --stage is a bad argument" 2 "--base takes neither --stage nor --only" --base --stage 1 --branch story/a
expect "--branch without --base is a bad argument" 2 "--branch goes with --base" --branch story/a

# (3) A merge group of two story PRs, a (#11) and b (#12), with #13 queued behind them.
BIN="${ROOT}/bin"; mkdir -p "${BIN}"
G1="$(printf '1%.0s' {1..40})" G2="$(printf '2%.0s' {1..40})" G3="$(printf '3%.0s' {1..40})"
cat > "${BIN}/gh" <<GH
#!/usr/bin/env bash
[[ "\$1 \$2" == "api graphql" ]] || { echo "gh stub: \$*" >&2; exit 1; }
# GH_FAILS names a file holding how many reads fail before one answers; GH_NEXT_PAGE sets hasNextPage.
if [[ -n "\${GH_FAILS:-}" ]]; then
  n="\$(cat "\${GH_FAILS}")"; echo \$((n - 1)) > "\${GH_FAILS}"
  (( n <= 0 )) || { echo "unexpected end of JSON input" >&2; exit 1; }
fi
sed "s/\"hasNextPage\":false/\"hasNextPage\":\${GH_NEXT_PAGE:-false}/" <<'JSON'
{"data":{"repository":{"mergeQueue":{"entries":{"pageInfo":{"hasNextPage":false},"nodes":[
 {"position":3,"headCommit":{"oid":"${G3}"},"pullRequest":{"number":13,"headRefName":"story/c"}},
 {"position":1,"headCommit":{"oid":"${G1}"},"pullRequest":{"number":11,"headRefName":"story/a"}},
 {"position":2,"headCommit":{"oid":"${G2}"},"pullRequest":{"number":12,"headRefName":"story/b"}}]}}}}}
JSON
GH
chmod +x "${BIN}/gh"
# branches <rc> <event> [NAME=value...] — run the head's diff-run-branches.sh for <event>, its stdout in
# ${ROOT}/out and its stderr in ${ROOT}/err, and check its exit. BASE_SHA is only what the call names.
branches() {
  local want="$1" event="$2" rc=0; shift 2
  env -u BASE_SHA PATH="${BIN}:${PATH}" GITHUB_EVENT_NAME="${event}" GITHUB_REPOSITORY=o/r DIFF_RUN_BRANCHES_QUEUE_WAIT=0 "$@" \
    bash "${HEAD}/scripts/diff-run-branches.sh" > "${ROOT}/out" 2> "${ROOT}/err" || rc=$?
  [[ ${rc} == "${want}" ]] || { echo "exit ${rc}, not ${want}: $(cat "${ROOT}/err")"; return 1; }
}
if ! branches 0 merge_group HEAD_SHA="${G2}" BASE_REF=refs/heads/main BASE_SHA="${FIRST}" > "${ROOT}/why"; then bad "a merge group's branches are read" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "story/a"$'\n'"story/b" ]]; then bad "a merge group names its PRs, up to its own head, in queue order" "not story/a then story/b"
else ok "a merge group names its PRs, up to its own head, in queue order"; fi
group=(); while IFS= read -r b; do group+=(--branch "${b}"); done < "${ROOT}/out"
probe "one two" "ONE TWO"
entry a 11 two TWO; entry b 12 one ONE
expect "the group's two story PRs, each with its own entry, pass" 0 "same probe" --base ${group[@]+"${group[@]}"}
drop b
expect "with b's entry removed, the group is red" 1 "DIFF probe stdout" --base ${group[@]+"${group[@]}"}
expect "and the red names b's change" 1 "+ONE" --base ${group[@]+"${group[@]}"}
# The base holds a's entry as the head has it: a merged ahead of this group, and the queue read still
# lists it. a is left out, so b's entry alone applies to a base whose output already has a's change.
# a's entry alone: b's from (1) is still staged after its soft reset, and is no part of this base.
# (1)'s last commit may already hold a's entry as it is now, so the commit may be empty.
git -C "${HEAD}" rm -q --cached --ignore-unmatch scripts/allow/stage-1/b.md
git -C "${HEAD}" add scripts/allow/stage-1/a.md
git -C "${HEAD}" -c user.name=t -c user.email=t@t commit -q --allow-empty -m "a merged"
[[ "$(git -C "${HEAD}" ls-tree -r --name-only HEAD -- scripts/allow/)" == scripts/allow/stage-1/a.md ]] \
  || { echo "FAIL the merged base holds a's entry alone: $(git -C "${HEAD}" ls-tree -r --name-only HEAD -- scripts/allow/)"; exit 1; }
MERGED="$(git -C "${HEAD}" rev-parse HEAD)"
entry b 12 one ONE
if ! branches 0 merge_group HEAD_SHA="${G2}" BASE_REF=refs/heads/main BASE_SHA="${MERGED}" > "${ROOT}/why"; then bad "a story whose entry the base holds is left out" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "story/b" ]]; then bad "a story whose entry the base holds is left out" "not story/b alone"
elif [[ "$(cat "${ROOT}/err")" != "diff-run-branches: skips scripts/allow/stage-1/a.md (story/a): the base ${MERGED} already holds it with the same bytes, so its PR has merged" ]]; then
  bad "a story whose entry the base holds is left out" "no line saying story/a was left out: $(cat "${ROOT}/err")"
else ok "a story whose entry the base holds is left out, with a line saying so"; fi
group=(); while IFS= read -r b; do group+=(--branch "${b}"); done < "${ROOT}/out"
probe "one TWO" "ONE TWO"
expect "a group whose base already merged a PR the queue lists passes" 0 "same probe" --base ${group[@]+"${group[@]}"}
expect "where applying that PR's entry again fails" 1 "ALLOW-FAIL probe stdout" --base --branch story/a --branch story/b
entry a 11 two TWO2
if ! branches 0 merge_group HEAD_SHA="${G2}" BASE_REF=refs/heads/main BASE_SHA="${MERGED}" > "${ROOT}/why"; then bad "an entry the head changed from the base's is kept" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "story/a"$'\n'"story/b" ]]; then bad "an entry the head changed from the base's is kept" "not story/a then story/b"
else ok "an entry the head changed from the base's is kept"; fi
entry a 11 two TWO
# c (#13) has left the board: the base once had board/stories/c.md, and c's merge removed it, while b's
# story is still there. The base does not hold c's entry, so only the board says c has merged.
mkdir -p "${HEAD}/board/stories"
printf 'b\n' > "${HEAD}/board/stories/b.md"; printf 'c\n' > "${HEAD}/board/stories/c.md"
git -C "${HEAD}" add board/stories
git -C "${HEAD}" -c user.name=t -c user.email=t@t commit -q -m "b and c on the board"
git -C "${HEAD}" rm -q board/stories/c.md
git -C "${HEAD}" -c user.name=t -c user.email=t@t commit -q -m "c merged"
LEFT="$(git -C "${HEAD}" rev-parse HEAD)"
entry c 13 one ONE
if ! branches 0 merge_group HEAD_SHA="${G3}" BASE_REF=refs/heads/main BASE_SHA="${LEFT}" > "${ROOT}/why"; then bad "a story that has left the board is left out" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "story/b" ]]; then bad "a story that has left the board is left out" "not story/b alone"
elif [[ "$(sed -n 2p "${ROOT}/err")" != "diff-run-branches: skips scripts/allow/stage-1/c.md (story/c): story c has left the board: the base ${LEFT} has no board/stories/c.md, which ${LEFT} removed, so its PR has merged" ]]; then
  bad "a story that has left the board is left out" "no line naming c's entry and why: $(cat "${ROOT}/err")"
else ok "a story that has left the board is left out, and one still on it is kept, each with a line"; fi
# On a base from before c's story was on the board, the board never held it, as for a fix-main build.
if ! branches 0 merge_group HEAD_SHA="${G3}" BASE_REF=refs/heads/main BASE_SHA="${MERGED}" > "${ROOT}/why"; then bad "a story the board never held is kept" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "story/b"$'\n'"story/c" ]]; then bad "a story the board never held is kept" "not story/b then story/c"
else ok "a story the board never held is kept"; fi
drop c
if ! branches 1 pull_request HEAD_REF=story/a > "${ROOT}/why"; then bad "a run with no BASE_SHA is an error" "$(cat "${ROOT}/why")"
elif ! grep -qF "a run needs BASE_SHA" "${ROOT}/err"; then bad "a run with no BASE_SHA is an error" "no line naming BASE_SHA"
else ok "a run with no BASE_SHA is an error"; fi
if ! branches 1 pull_request HEAD_REF=story/a BASE_SHA="$(printf 'f%.0s' {1..40})" > "${ROOT}/why"; then bad "a base git cannot read is an error" "$(cat "${ROOT}/why")"
elif ! grep -qF "git cannot list scripts/allow/ on the base" "${ROOT}/err" || [[ -s "${ROOT}/out" ]]; then bad "a base git cannot read is an error" "no error line, or a branch printed"
else ok "a base git cannot read is an error, never an empty list"; fi
if ! branches 0 pull_request HEAD_REF=story/a BASE_SHA="${FIRST}" > "${ROOT}/why"; then bad "a pull_request names its head branch" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "story/a" ]]; then bad "a pull_request names its head branch" "not story/a"
else ok "a pull_request names its head branch"; fi
# A group whose head no entry of the whole queue holds has left the queue (merged, or dropped): a rerun
# could never find it, so it names no branch and says why. With more entries than one read gives, the
# head may be past them: an error.
G9="$(printf '9%.0s' {1..40})"
if ! branches 0 merge_group HEAD_SHA="${G9}" BASE_REF=refs/heads/main BASE_SHA="${FIRST}" > "${ROOT}/why"; then bad "a group that has left the queue names no branch" "$(cat "${ROOT}/why")"
elif [[ -s "${ROOT}/out" ]]; then bad "a group that has left the queue names no branch" "printed: $(tr '\n' ' ' < "${ROOT}/out")"
elif ! grep -qxF "diff-run-branches: no entry in main's merge queue has head commit ${G9}: the group has left the queue, so no branch is named" "${ROOT}/err"; then bad "a group that has left the queue names no branch" "no line saying so"
else ok "a group that has left the queue names no branch, and says so"; fi
if ! branches 1 merge_group HEAD_SHA="${G9}" BASE_REF=refs/heads/main BASE_SHA="${FIRST}" GH_NEXT_PAGE=true > "${ROOT}/why"; then bad "a head past one read's entries is an error" "$(cat "${ROOT}/why")"
elif ! grep -qF "has head commit ${G9}, and the queue has more entries than one read gives" "${ROOT}/err" || [[ -s "${ROOT}/out" ]]; then bad "a head past one read's entries is an error" "no line naming it, or a branch printed"
else ok "a head past one read's entries is an error"; fi
# The queue read gets three tries: two failed reads and an answer name the group's PRs; three failed are an error.
echo 2 > "${ROOT}/gh-fails"
if ! branches 0 merge_group HEAD_SHA="${G2}" BASE_REF=refs/heads/main BASE_SHA="${FIRST}" GH_FAILS="${ROOT}/gh-fails" > "${ROOT}/why"; then bad "a queue read that fails twice is tried again" "$(cat "${ROOT}/why")"
elif [[ "$(cat "${ROOT}/out")" != "story/a"$'\n'"story/b" ]] || ! grep -qxF "diff-run-branches: gh cannot read the merge queue (try 2 of 3); trying again in 0s" "${ROOT}/err"; then bad "a queue read that fails twice is tried again" "not story/a then story/b, or no try 2 line"
else ok "a queue read that fails twice is tried again, and names the group's PRs"; fi
echo 3 > "${ROOT}/gh-fails"
if ! branches 1 merge_group HEAD_SHA="${G2}" BASE_REF=refs/heads/main BASE_SHA="${FIRST}" GH_FAILS="${ROOT}/gh-fails" > "${ROOT}/why"; then bad "a queue read that fails three times is an error" "$(cat "${ROOT}/why")"
elif ! grep -qxF "diff-run-branches: gh cannot read o/r's merge queue on main (3 tries)" "${ROOT}/err" || [[ -s "${ROOT}/out" ]]; then bad "a queue read that fails three times is an error" "no line naming the tries, or a branch printed"
else ok "a queue read that fails three times is an error, never an empty list"; fi
# A push has no PR: it names no branch, and needs no base.
if ! branches 0 push > "${ROOT}/why"; then bad "a push names no branch" "$(cat "${ROOT}/why")"
elif [[ -s "${ROOT}/out" ]]; then bad "a push names no branch" "printed: $(tr '\n' ' ' < "${ROOT}/out")"
else ok "a push names no branch"; fi

# (4) diff-run.yml: the gate step runs the base's copy of scripts/board-only.sh, as ci.yml's do, and
# every step after it runs only when it says the PR is not board-only, so a board-only PR skips them.
if python3 - "${REPO}/.github/workflows/diff-run.yml" <<'PY'
import sys
jobs, cur = [], None
for raw in open(sys.argv[1]).read().split("\n"):
    if raw.startswith("  ") and not raw.startswith("   ") and raw.strip().endswith(":") and not raw.strip().startswith("#"):
        jobs.append([])
        cur = None
    elif raw.startswith("      - ") and jobs:
        cur = [raw[8:]]
        jobs[-1].append(cur)
    elif raw.startswith("        ") and cur is not None:
        cur.append(raw[8:])
    elif raw.strip() and not raw.startswith("        "):
        cur = None
def top(step, key):
    return next((line[len(key) + 1:].strip() for line in step if line.startswith(key + ":")), None)
want = "steps.gate.outputs.board_only != 'true'"
cond = lambda s: top(s, "if") or ""
# Every job that runs the gate (the shards and the repeat), and at least one of them.
gated = 0
for steps in jobs:
    gates = [i for i, s in enumerate(steps) if 'git show "${BASE_SHA}:scripts/board-only.sh"' in "\n".join(s)]
    if not gates:
        continue
    gated += 1
    if len(gates) != 1 or top(steps[gates[0]], "id") != "gate":
        sys.exit("FAIL diff-run.yml: no one gate step with id gate that runs the base's copy")
    rest = steps[gates[0] + 1:]
    bad = [top(s, "name") for s in rest if "||" in cond(s) or not (cond(s) == want or cond(s).startswith(want + " &&"))]
    if not rest or bad:
        sys.exit("FAIL diff-run.yml: a step after the gate runs on a board-only PR: %s" % (bad or "none after it"))
if gated < 2:
    sys.exit("FAIL diff-run.yml: %d jobs run the gate, not the shards and the repeat" % gated)
PY
then ok "diff-run.yml: every step after the gate skips a board-only PR"; else fails=$((fails + 1)); fi

# (5) A background step, and a repeat. Each tree's probe.sh makes one foreground gh call and starts a
# subshell that makes two more once the foreground's has started, so the subshell is a step.
# step_probe <tree> <first> <second> — <tree>'s probe.sh, its step's two calls.
step_probe() {
  printf '%s\n' "( sleep 0.3; gh api $2; gh api $3 ) > /dev/null 2>&1 &" 'gh api fg-1 > /dev/null 2>&1' 'sleep 1' > "$1/probe.sh"
}
STEP='calls:[bash <tree>/probe.sh] gh api step-1'
drop a; drop b
step_probe "${BASE}" step-1 step-2; step_probe "${HEAD}" step-1 STEP-2
expect "a call changed within a background step is red under --base, by the step's label" 1 "DIFF probe ${STEP}" --base --branch story/a
mkdir -p "${HEAD}/scripts/allow/stage-1"
printf -- '---\nstory: a\npr: 11\nkind: stage\n---\n\n# a\n\n## probe %s\n\n%s\n-gh api step-2\n+gh api STEP-2\n%s\n' \
  "${STEP}" "${FENCE}diff" "${FENCE}" > "${HEAD}/scripts/allow/stage-1/a.md"
expect "and passes once the head story's entry names that step's lines" 0 "same probe" --base --branch story/a
drop a
step_probe "${HEAD}" STEP-1 step-2
expect "a step only the head has is red under --base, by its label" 1 "DIFF probe calls:[bash <tree>/probe.sh] gh api STEP-1" --base --branch story/a
# Each tree's probe.sh prints its own run number, counted in a file beside it, so every repeat differs
# from its tree's first run while the two trees' first runs are the same.
for t in "${BASE}" "${HEAD}"; do
  # shellcheck disable=SC2016 # probe.sh's own variables, expanded when a run runs it
  printf '%s\n' 'f="$(dirname "$0")/runs"; n="$(cat "${f}" 2>/dev/null || echo 0)"; echo "$((n + 1))" > "${f}"; echo "run $((n + 1))"' > "${t}/probe.sh"
done
expect "a repeat that differs from its own tree's first run is red under --base" 1 "DIFF probe stdout (a run 2 against run 1)" --base --branch story/a --times 2
rm -f "${BASE}/runs" "${HEAD}/runs"
expect "and the same trees are clean under --base with one run" 0 "same probe" --base --branch story/a

# (6) An entry with no pr:, a pr: that is no number, and two entries that give one pr:.
probe "one two" "one TWO"
entry a "" two TWO
expect "an entry with no pr: applies to its story's branch" 0 "same probe" --base --branch story/a
expect "and the run names its PR by that branch" 0 "allow a (the PR of story/a, stage, stage-1): 1 of 1 hunks applied" --base --branch story/a
entry b "" one ONE
expect "two entries with no pr: do not clash" 0 "same probe" --base --branch story/a
entry a 1x two TWO
expect "a pr: that is no number is refused" 2 "pr: 1x is not a PR number" --base --branch story/a
entry a 11 two TWO; entry b 11 one ONE
expect "two entries that give the same pr: are refused" 2 "11 is also" --base --branch story/a
drop a; drop b

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
