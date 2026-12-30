#!/usr/bin/env bash
# workflow_triggers_test.sh — no workflow under .github/workflows/ runs on ready_for_review, and each one
# that runs on pull_request cancels its run of a PR's older head, and no other event's run.
# A story PR opens as a draft, and every job already runs on its head; its review's pass marks it ready.
# A workflow that runs on ready_for_review starts again on that passed head: it doubles CI, a timing
# flake there turns a passed head red, and swarm.sh merge refuses a pending head. If someone puts
# ready_for_review back into a workflow's types, this fails and names the file.
# A push to a PR starts every workflow again, and nothing reads the older head's runs, so they only hold
# runners. The concurrency block is matched whole: keyed by the PR number, or by the run's own id on any
# other event, so a merge_group or push run is never cancelled and never waits on another. macos.yml alone
# has main's runs share one group, so one waits for the few macOS runners, not one for each merge.
# A job with if: always() starts on a cancelled run too: it waits for a runner, and the new head's run
# waits for it. So no job of these workflows has one; a step may, as its job already has a runner.
# go test ends a package at 10 minutes unless -timeout says otherwise, and cmd/swarm passed that on macOS and
# turned main red. So each workflow's go test over ./... names a -timeout.
# macos.yml's merge queue run skips every test that starts with TestMoved, so a test in a moved_*_test.go file
# starts so and no other test does: another test of that name would skip its macOS run in the queue unseen.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
trap 'rm -rf "${tmp}"' EXIT
export CLAUDE_CONFIG_DIR="${tmp}/claude-config"   # under its own root, so parallel runs share no ~/.claude
fails=0

# uncommented <file>: its text with every comment cut.
uncommented() { sed -E 's/(^|[[:space:]])#.*$//' "$1"; }
# block <file> <key>: the top-level <key> of the file, its own line and the lines under it, blank ones dropped.
block() {
  uncommented "$1" | awk -v key="$2" '/^[^[:space:]]/ { k = $0; sub(/:.*/, "", k); gsub(/["\047]/, "", k); in_key = (k == key) } in_key && NF'
}
# runs_on_pr <file>: true when pull_request is one of its triggers.
runs_on_pr() { grep -qw 'pull_request' <<<"$(block "$1" on)"; }
# shellcheck disable=SC2016 # the ${{ }} are the workflow's
WANT_CONCURRENCY='concurrency:
  group: ${{ github.workflow }}-${{ github.event.pull_request.number || github.run_id }}
  cancel-in-progress: ${{ github.event_name == '"'pull_request'"' }}'
main_group="(github.event_name == 'push' && 'main') || github.run_id"
WANT_MACOS="${WANT_CONCURRENCY%%github.run_id*}${main_group}${WANT_CONCURRENCY#*github.run_id}"
# cancels_old_head <file>: true when its concurrency block is WANT_CONCURRENCY, or WANT_MACOS for macos.yml.
cancels_old_head() {
  local want="${WANT_CONCURRENCY}"
  [ "${1##*/}" != macos.yml ] || want="${WANT_MACOS}"
  [ "$(block "$1" concurrency)" = "${want}" ]
}

# always_job <file>: true when a job's own if: (indented four spaces, where a step's is deeper) calls always().
always_job() { grep -qE '^    if:.*always\(\)' <<<"$(uncommented "$1")"; }

# lists_ready <file>: true when the file names ready_for_review outside a comment, in a [flow] list or
# a block list. A comment that says why the type is left out does not count.
lists_ready() {
  grep -qw 'ready_for_review' <<<"$(uncommented "$1")"
}

# Self-check: the reader must find the type in both YAML list forms and pass a comment that names it,
# or the real check below passes, or fails, whatever the workflows say.
printf 'on:\n  pull_request:\n    types: [opened, synchronize, ready_for_review]\n' >"${tmp}/flow.yml"
printf 'on:\n  pull_request:\n    types:\n      - opened\n      - ready_for_review # marked ready\n' >"${tmp}/block.yml"
printf 'on:\n  pull_request:\n    # Not ready_for_review: it would run again.\n    types: [opened, synchronize]  # no ready_for_review\n' >"${tmp}/comment.yml"
for f in flow block; do
  if lists_ready "${tmp}/${f}.yml"; then echo "ok   the reader finds ready_for_review in a ${f} list"
  else echo "FAIL the reader misses ready_for_review in a ${f} list"; fails=$((fails + 1)); fi
done
if lists_ready "${tmp}/comment.yml"; then echo "FAIL the reader counts ready_for_review in a comment"; fails=$((fails + 1))
else echo "ok   the reader passes ready_for_review in a comment"; fi

# The same for the concurrency reader: no block, a block that cancels every event's run and one keyed by
# the branch must each fail, and a workflow that only names pull_request outside on: is not one to check.
printf 'on: [push, pull_request]\njobs: {}\n' >"${tmp}/none.yml"
printf 'on:\n  pull_request:\n%s\njobs: {}\n' "${WANT_CONCURRENCY}" >"${tmp}/good.yml"
sed 's/cancel-in-progress: .*/cancel-in-progress: true/' "${tmp}/good.yml" >"${tmp}/always.yml"
sed 's/github.run_id/github.ref/' "${tmp}/good.yml" >"${tmp}/ref.yml"
printf 'on:\n  pull_request:\n%s\njobs: {}\n' "${WANT_MACOS}" >"${tmp}/shared.yml"
printf 'on:\n  push: # not pull_request\njobs:\n  a:\n    if: github.event_name != '"'pull_request'"'\n' >"${tmp}/push.yml"
for f in none good always ref; do
  if runs_on_pr "${tmp}/${f}.yml"; then echo "ok   the reader finds pull_request in ${f}.yml"
  else echo "FAIL the reader misses pull_request in ${f}.yml"; fails=$((fails + 1)); fi
done
if runs_on_pr "${tmp}/push.yml"; then echo "FAIL the reader takes a push workflow for a pull_request one"; fails=$((fails + 1))
else echo "ok   the reader passes over a push workflow"; fi
if cancels_old_head "${tmp}/good.yml"; then echo "ok   the concurrency block wanted passes"
else echo "FAIL the concurrency block wanted does not pass"; fails=$((fails + 1)); fi
for f in none always ref shared; do
  if cancels_old_head "${tmp}/${f}.yml"; then echo "FAIL the concurrency check passes ${f}.yml"; fails=$((fails + 1))
  else echo "ok   the concurrency check fails ${f}.yml"; fi
done

# shellcheck disable=SC2016 # the ${{ }} is the workflow's
printf 'jobs:\n  a:\n    needs: b\n    if: ${{ always() }}\n' >"${tmp}/job.yml"
printf 'jobs:\n  a:\n    # Not if: always()\n    steps:\n      - run: x\n        if: always()\n' >"${tmp}/step.yml"
if always_job "${tmp}/job.yml"; then echo "ok   the reader finds a job's always()"
else echo "FAIL the reader misses a job's always()"; fails=$((fails + 1)); fi
if always_job "${tmp}/step.yml"; then echo "FAIL the reader takes a step's always() for a job's"; fails=$((fails + 1))
else echo "ok   the reader passes a step's always()"; fi

# The real workflows. A glob that matched nothing would pass vacuously, so ci.yml must be among them.
seen=0 ci=no ci_on_pr=no uncancelled=0
for f in "${ROOT}"/.github/workflows/*.yml "${ROOT}"/.github/workflows/*.yaml; do
  [ -f "${f}" ] || continue
  seen=$((seen + 1))
  rel="${f#"${ROOT}/"}"
  [ "${rel}" != .github/workflows/ci.yml ] || ci=yes
  if lists_ready "${f}"; then
    echo "FAIL ${rel} lists ready_for_review: marking a reviewed draft ready would run it again on a head CI already passed"
    fails=$((fails + 1))
  fi
  runs_on_pr "${f}" || continue
  [ "${rel}" != .github/workflows/ci.yml ] || ci_on_pr=yes
  if ! cancels_old_head "${f}"; then
    echo "FAIL ${rel} runs on pull_request without the concurrency block that cancels only a PR's older head (want ci.yml's)"
    fails=$((fails + 1)) uncancelled=$((uncancelled + 1))
  fi
  if always_job "${f}"; then
    echo "FAIL ${rel} has a job with if: always(): on a cancelled run it waits for a runner, and the PR's new head waits for it"
    fails=$((fails + 1)) uncancelled=$((uncancelled + 1))
  fi
done
if [ "${ci_on_pr}" != yes ]; then echo "FAIL the reader finds no pull_request trigger in .github/workflows/ci.yml"; fails=$((fails + 1))
elif [ "${uncancelled}" -eq 0 ]; then echo "ok   each workflow that runs on pull_request cancels only a PR's older head"; fi
if [ "${ci}" = yes ]; then echo "ok   ${seen} workflows read, ci.yml among them"
else echo "FAIL the workflow glob did not reach .github/workflows/ci.yml (${seen} files read)"; fails=$((fails + 1)); fi

# go_untimed <file>: each go test over ./... in it with no -timeout.
go_untimed() { uncommented "$1" | grep -E 'go test .*\./\.\.\.' | grep -v -e ' -timeout ' || true; }
printf '  run: go test ./...\n  run: go test -timeout 30m ./...\n' >"${tmp}/go.yml"
untimed="$(go_untimed "${tmp}/go.yml")"
if [ "${untimed}" = '  run: go test ./...' ]; then echo "ok   the reader finds a go test with no -timeout"
else echo "FAIL the reader finds '${untimed}', want the go test with no -timeout"; fails=$((fails + 1)); fi
for f in "${ROOT}"/.github/workflows/*.yml; do
  untimed="$(go_untimed "${f}")"
  [ -z "${untimed}" ] || { echo "FAIL ${f#"${ROOT}/"} runs go test with no -timeout: ${untimed}"; fails=$((fails + 1)); }
done

# misnamed <root>: each test under cmd/ and internal/ whose TestMoved prefix and moved_*_test.go file do not go together.
misnamed() {
  (cd "$1" && grep -rE '^func Test' cmd internal --include='*_test.go') |
    awk -F: '{ moved = ($1 ~ /\/moved_[^\/]+_test\.go$/); named = ($2 ~ /^func TestMoved/) } moved != named { sub(/\(.*/, "", $2); print $1 ": " $2 }'
}
mkdir -p "${tmp}/go/cmd" "${tmp}/go/internal"
printf 'func TestMovedA(t *testing.T) {\nfunc TestB(t *testing.T) {\n' | tee "${tmp}/go/cmd/moved_x_test.go" >"${tmp}/go/internal/moved_test.go"
got="$(misnamed "${tmp}/go" | sort)"
if [ "${got}" = 'cmd/moved_x_test.go: func TestB
internal/moved_test.go: func TestMovedA' ]; then echo "ok   the reader finds a moved test with another name and another test named TestMoved"
else echo "FAIL the reader of misnamed tests finds: ${got}"; fails=$((fails + 1)); fi
got="$(misnamed "${ROOT}")"
if [ -z "${got}" ]; then echo "ok   the tests that start with TestMoved are those in the moved_*_test.go files"
else echo "FAIL macos.yml's queue run skips by the TestMoved prefix, which these break: ${got}"; fails=$((fails + 1)); fi
[ "${fails}" -gt 0 ] || echo "ok   no workflow lists ready_for_review"

exit $((fails > 0))
