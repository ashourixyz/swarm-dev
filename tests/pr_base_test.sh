#!/usr/bin/env bash
# pr_base_test.sh — the base tree of .github/workflows/diff-run.yml and speed.yml: a dry run of each
# workflow's "Check the base out beside the checkout" step, its env and run script read from the
# workflow file, on a fixture checkout laid out as actions/checkout leaves a PR's: origin/* fetched,
# HEAD GitHub's merge of the PR's head onto main's tip at the push. main moved after the PR opened,
# so the event's base.sha is main as it was then. (1) On a pull_request, the base worktree is where
# the checkout meets origin/main (the merge's first parent), not the event's base.sha, and diff-run
# gives that commit to its later steps as the step's sha output. (2) It stays there once main moves
# again past the merge, as origin/main's own tip holds changes the checkout lacks. (3) A base branch
# with no origin/<branch> fails the step with a line naming it, and checks nothing out. (4) speed's
# run by hand still times the ref it names. (5) diff-run's stage run by hand: a from input that is no
# tag name fails the step with a line naming it, and checks nothing out; a tag name checks that tag
# out as tree a, and diff_run.sh gets --stage <n> --moved. Both inputs left empty read
# scripts/stage-from.txt.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ROOT="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${ROOT}" ] || { echo "mktemp -d failed" >&2; exit 1; }
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
export HOME="${ROOT}/home"; mkdir -p "${HOME}"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
STEP="Check the base out beside the checkout"
fails=0
ok() { echo "ok   $1"; }
bad() { echo "FAIL $1: $2"; sed 's/^/  | /' "${ROOT}/out"; fails=$((fails + 1)); }

# The fixture: main at A when the PR opens, the PR's head P on A, then main at B. The checkout is
# GitHub's merge commit M, B merged with P, B its first parent.
git init -q --bare -b main "${ROOT}/origin.git"
git clone -q "${ROOT}/origin.git" "${ROOT}/dev" 2> /dev/null
DEV="${ROOT}/dev"
# commit <file> — a commit in the dev clone that adds <file>.
commit() { echo "$1" > "${DEV}/$1" && git -C "${DEV}" add "$1" && git -C "${DEV}" commit -q -m "$1"; }
commit a.txt; A="$(git -C "${DEV}" rev-parse HEAD)"
git -C "${DEV}" tag v1
git -C "${DEV}" checkout -q -b story/x; commit pr.txt
git -C "${DEV}" checkout -q main; commit main.txt; B="$(git -C "${DEV}" rev-parse HEAD)"
git -C "${DEV}" push -q origin main story/x v1 2> /dev/null
CO="${ROOT}/checkout"
git clone -q "${ROOT}/origin.git" "${CO}" 2> /dev/null
git -C "${CO}" checkout -q --detach origin/main
git -C "${CO}" merge -q --no-ff -m "Merge story/x into main" origin/story/x
[[ "$(git -C "${CO}" rev-parse HEAD^1)" == "${B}" ]] || { echo "FAIL the fixture's merge is not on B" >&2; exit 1; }

# dryrun <workflow> <job> <event> <ctx json> — run <workflow>'s step in <job> as the runner would,
# with each ${{ }} in its env read from <ctx json>, from the checkout. Its output is in ${ROOT}/out,
# RUNNER_TEMP in ${ROOT}/rt, and its exit code is dryrun's.
dryrun() {
  rm -rf "${ROOT}/rt"; mkdir -p "${ROOT}/rt"; git -C "${CO}" worktree prune
  CTX="$4" python3 - "${REPO}/.github/workflows/$1" "$2" "${STEP}" > "${ROOT}/step.sh" <<'PY' || { echo "no step: $(cat "${ROOT}/step.sh")" > "${ROOT}/out"; return 2; }
import json, os, re, shlex, sys
path, job, name = sys.argv[1:4]
ctx = json.loads(os.environ["CTX"])
lines = open(path).read().split("\n")
# The job's lines, from "  <job>:" to the next line indented two spaces or less.
start = lines.index("  %s:" % job)
end = next((i for i in range(start + 1, len(lines)) if lines[i].strip() and not lines[i].startswith("   ")), len(lines))
body = lines[start + 1:end]
# The step's lines, from "      - name: <name>" to the next line indented six spaces or less.
at = [i for i, l in enumerate(body) if l == "      - name: " + name]
if len(at) != 1:
    sys.exit("%d steps named %r in job %s" % (len(at), name, job))
step = []
for l in body[at[0] + 1:]:
    if l.strip() and not l.startswith("        "):
        break
    step.append(l)
def value(v):
    m = re.fullmatch(r"\$\{\{(.*)\}\}", v.strip())
    if not m:
        return v.strip()
    for e in (p.strip() for p in m.group(1).split("||")):
        if e not in ctx:
            sys.exit("the step reads %r, which the test gives no value" % e)
        if ctx[e]:
            return ctx[e]
    return ""
out, key = [], None
for l in step:
    if re.fullmatch(r"        [a-z-]+:.*", l):
        key = l.strip().split(":", 1)[0]
        if key == "run" and l.strip() != "run: |":
            out.append(l.strip()[len("run:"):].strip())
    elif key == "env" and l.startswith("          ") and not l.startswith("           ") and ":" in l:
        k, v = l.strip().split(":", 1)
        print("export %s=%s" % (k, shlex.quote(value(v))))
    elif key == "run":
        out.append(l[10:])
if not out:
    sys.exit("step %r in job %s has no run script" % (name, job))
print("\n".join(out))
PY
  local rc=0
  (cd "${CO}" && GITHUB_EVENT_NAME="$3" RUNNER_TEMP="${ROOT}/rt" GITHUB_OUTPUT="${ROOT}/rt/output" \
    bash --noprofile --norc -eo pipefail "${ROOT}/step.sh") > "${ROOT}/out" 2>&1 || rc=$?
  return "${rc}"
}
# base_at — the commit the step checked out as the base, or nothing.
base_at() { git -C "${ROOT}/rt/base" rev-parse HEAD 2> /dev/null || true; }

# The context of a PR whose event base is A, the base branch $1.
pr_ctx() {
  printf '{"github.event.pull_request.base.sha": "%s", "github.event.merge_group.base_sha": "", "github.base_ref": "%s", "inputs.base": ""}' "${A}" "$1"
}

# (1) and (2), in each workflow.
for wf in diff-run.yml:diff-run-shard speed.yml:speed-shard; do
  file="${wf%%:*}" job="${wf#*:}"
  if ! dryrun "${file}" "${job}" pull_request "$(pr_ctx main)"; then bad "${file}: the base is where the checkout meets main" "the step failed"
  elif [[ "$(base_at)" != "${B}" ]]; then bad "${file}: the base is where the checkout meets main" "base $(base_at), want ${B} (the event's base is ${A})"
  else ok "${file}: on a PR whose main moved since it opened, the base is where the checkout meets main, not the event's base.sha"; fi
  if [[ "${file}" == diff-run.yml ]]; then
    if grep -qxF "sha=${B}" "${ROOT}/rt/output" 2> /dev/null; then ok "${file}: the step's sha output is that base"
    else bad "${file}: the step's sha output is that base" "output: $(cat "${ROOT}/rt/output" 2> /dev/null)"; fi
  fi
done
commit later.txt; C="$(git -C "${DEV}" rev-parse HEAD)"
git -C "${DEV}" push -q origin main 2> /dev/null
git -C "${CO}" fetch -q origin
for wf in diff-run.yml:diff-run-shard speed.yml:speed-shard; do
  file="${wf%%:*}" job="${wf#*:}"
  if ! dryrun "${file}" "${job}" pull_request "$(pr_ctx main)"; then bad "${file}: a main that moved past the merge" "the step failed"
  elif [[ "$(base_at)" != "${B}" ]]; then bad "${file}: a main that moved past the merge" "base $(base_at), want ${B} (main's tip is ${C})"
  else ok "${file}: once main moves past the merge, the base is still the merge's own main, not main's tip"; fi
done

# (3) No origin/<branch>.
for wf in diff-run.yml:diff-run-shard speed.yml:speed-shard; do
  file="${wf%%:*}" job="${wf#*:}"
  if dryrun "${file}" "${job}" pull_request "$(pr_ctx nope)"; then bad "${file}: a base branch origin lacks fails" "the step passed"
  elif ! grep -qF "the checkout has no merge-base with origin/nope" "${ROOT}/out"; then bad "${file}: a base branch origin lacks fails" "no line naming origin/nope"
  elif [[ -e "${ROOT}/rt/base" ]]; then bad "${file}: a base branch origin lacks fails" "a base was checked out"
  else ok "${file}: a base branch origin lacks fails the step, naming it, and checks nothing out"; fi
done

# (4) speed's run by hand.
if ! dryrun speed.yml speed-shard workflow_dispatch '{"github.event.pull_request.base.sha": "", "github.base_ref": "", "inputs.base": "v1"}'; then bad "speed.yml: a run by hand times the ref it names" "the step failed"
elif [[ "$(base_at)" != "${A}" ]]; then bad "speed.yml: a run by hand times the ref it names" "base $(base_at), want v1 at ${A}"
else ok "speed.yml: a run by hand times the ref it names"; fi

# (5) diff-run's stage run, with a stand-in diff_run.sh that prints what it was given.
STEP="Run one stage's allow lists from the from tag"
mkdir -p "${CO}/tests" "${CO}/scripts"; printf 'echo "diff_run $*"\n' > "${CO}/tests/diff_run.sh"
cp "${REPO}/scripts/stage-from.sh" "${REPO}/scripts/stage-from.txt" "${CO}/scripts/"
git -C "${CO}" tag v1.2.3 "${A}"
stage_ctx() { printf '{"inputs.stage": "2", "inputs.from": "%s"}' "$1"; }
if dryrun diff-run.yml diff-run-repeat workflow_dispatch "$(stage_ctx 'v1.2.3; true')"; then bad "diff-run.yml: a from that is no tag name fails" "the step passed"
elif ! grep -qF "stage-from: from 'v1.2.3; true' is not a tag name" "${ROOT}/out"; then bad "diff-run.yml: a from that is no tag name fails" "no line naming the value"
elif [[ -e "${ROOT}/rt/tag" ]]; then bad "diff-run.yml: a from that is no tag name fails" "a tree was checked out"
else ok "diff-run.yml: a from that is no tag name fails the step, naming it, and checks nothing out"; fi
if ! dryrun diff-run.yml diff-run-repeat workflow_dispatch "$(stage_ctx v1.2.3)"; then bad "diff-run.yml: a stage run starts from the from tag" "the step failed"
elif [[ "$(git -C "${ROOT}/rt/tag" rev-parse HEAD 2> /dev/null)" != "${A}" ]]; then bad "diff-run.yml: a stage run starts from the from tag" "tree a is not v1.2.3 at ${A}"
elif ! grep -qF "diff_run --stage 2 --moved ${ROOT}/rt/tag" "${ROOT}/out"; then bad "diff-run.yml: a stage run starts from the from tag" "diff_run.sh was not given --stage 2 --moved and that tree"
else ok "diff-run.yml: a stage run checks the from tag out as tree a and passes --moved"; fi
# Both inputs left empty: scripts/stage-from.txt's stage and tag are used, and the log names them.
git -C "${CO}" tag v0.47.2 "${A}"
FILE_STAGE="$(cut -d' ' -f1 "${REPO}/scripts/stage-from.txt")"; FILE_FROM="$(cut -d' ' -f2 "${REPO}/scripts/stage-from.txt")"
git -C "${CO}" tag "${FILE_FROM}" "${A}" 2> /dev/null || true
empty_ctx='{"inputs.stage": "", "inputs.from": ""}'
if ! dryrun diff-run.yml diff-run-repeat workflow_dispatch "${empty_ctx}"; then bad "diff-run.yml: empty inputs read scripts/stage-from.txt" "the step failed"
elif ! grep -qF "diff-run: stage ${FILE_STAGE} from ${FILE_FROM}" "${ROOT}/out"; then bad "diff-run.yml: empty inputs read scripts/stage-from.txt" "the log does not name the file's stage and tag"
elif ! grep -qF "diff_run --stage ${FILE_STAGE} --moved ${ROOT}/rt/tag" "${ROOT}/out"; then bad "diff-run.yml: empty inputs read scripts/stage-from.txt" "diff_run.sh was not given the file's stage and --moved"
else ok "diff-run.yml: a stage run with empty inputs reads scripts/stage-from.txt"; fi

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
