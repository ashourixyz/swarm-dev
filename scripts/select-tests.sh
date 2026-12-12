#!/usr/bin/env bash
# select-tests.sh [--run] — the tests/*_test.sh files to run for this branch's changes, one per line,
# from scripts/test-map.tsv; every test when it is unsure (scripts/select_tests.py has the rules).
# select-tests.sh --known — the tests for the paths it is sure of and the row floor of the rest, and on
# stderr a line naming each path it is unsure of, which CI's full run covers.
# --run runs --known's list through make test, 4 at a time, or says there is none to run
# (select_tests.py says why on stderr), as on a branch whose only commits since origin last had it are
# clean merges of origin/main. It never runs the full suite; make test with no TESTS does.
# --run runs nothing when --known's list is over SELECT_TESTS_LOCAL_LIMIT_PCT percent of tests/*_test.sh
# (50 by default; a test sets it): it prints `local run skipped: <n> of <m> test files selected, over <limit>`
# and the changed files that pulled in the most, and exits 0, as CI's full run covers the selection.
# --run --docker runs the same list through make test-docker, in a Linux container, in place of make test.
# Before its tests, --run on a story/<slug> branch that changes a .go file runs the Go siblings check
# (go_siblings_check below), and fails when HEAD does not build merged with a ref it names.
# Then, on any branch that changes a .go file, --run runs errcheck over ./... at the version
# .github/workflows/go.yml pins (errcheck_check below), as that workflow's errcheck step does, and
# fails when it exits non-zero; with errcheck missing, or at another version, it prints the
# `go install` line to run and fails.
# select-tests.sh --check-map < <paths> — names each path under bin/, scripts/, commands/, hooks/ or
# docs/, and each Go file, go.mod or go.sum wherever it sits, that the map leaves out, and fails when
# there is one.
# select-tests.sh --functions — the bin/ functions this branch's changes reach, one per line
# (<file>:<function>, or bin/swarm.sh:arm <cmd> for an arm of its dispatch case), or `full`; --run
# takes none of these options.
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
if [[ "${1:-}" != --run ]]; then
  exec python3 "${here}/select_tests.py" "$@"
fi
shift
target="test"
if [[ "${1:-}" == --docker ]]; then target=test-docker; shift; fi
if [[ $# -gt 0 ]]; then
  echo "select-tests: --run takes no other option but --docker, so it cannot run --functions' or --check-map's output" >&2
  exit 2
fi

# GS_TAG starts each line the Go siblings check prints.
GS_TAG="select-tests: go siblings check"
# gs_scratch: the folder holding the check's scratch worktree while one exists, else empty.
gs_scratch=""

# gs_clean — remove the scratch worktree and its folder, if there is one. Every path out of
# go_siblings_check runs it, the EXIT, HUP, INT and TERM traps too.
gs_clean() {
  [[ -n "${gs_scratch}" ]] || return 0
  git worktree remove --force "${gs_scratch}/tree" > /dev/null 2>&1 || true
  rm -rf "${gs_scratch}"
  git worktree prune
  gs_scratch=""
}

# gs_first <output> — the first line of git's or go's output that says what went wrong: a CONFLICT,
# error or fatal line, else the first line that is not go's `# <package>` header.
gs_first() {
  local line first=""
  while IFS= read -r line; do
    [[ -n "${line}" && "${line}" != "# "* ]] || continue
    if [[ "${line}" == CONFLICT* || "${line}" == error:* || "${line}" == fatal:* ]]; then printf '%s\n' "${line}"; return 0; fi
    [[ -n "${first}" ]] || first="${line}"
  done <<< "$1"
  printf '%s\n' "${first}"
}

# gs_union <tree> <branch> <ref> <git's output> — after git's merge of <ref> in <tree> stopped, keep
# both sides (ours, then theirs) of each conflicted file, as swarm.sh merge does, when every one is a
# list file that `swarm.sh _union-file` names (a .tsv file right under docs/port/, tests/nopy_list.txt,
# tests/speed_list.txt or scripts/test-map.tsv) and every version of it is a plain file (mode 100644)
# on both sides, as merge's base_union asks, so no write follows a symlink. Print a line naming the
# files and return 0. Else print one line naming <ref> and the first file it cannot resolve, or git's
# first error when no file conflicts, and return 1. Unlike merge, it keeps both sides of a hunk where a
# side changed a line too: go build and vet read no list file, so the Go files' merge is all it checks.
gs_union() {
  local tree="$1" branch="$2" ref="$3" files p rc why modes
  files="$(git -C "${tree}" diff --name-only --diff-filter=U)"
  if [[ -z "${files}" ]]; then
    echo "${GS_TAG}: ${branch} does not merge with ${ref}: $(gs_first "$4")" >&2; return 1
  fi
  while IFS= read -r p; do
    rc=0; "${here}/../bin/swarm.sh" _union-file "${p}" || rc=$?
    if [[ ${rc} -ne 0 ]]; then
      why="it is not one of the list files whose conflicts swarm.sh merge keeps both sides of"
      [[ ${rc} -eq 1 ]] || why="swarm.sh _union-file failed (exit ${rc}), so it cannot tell whether it is a list file"
      echo "${GS_TAG}: ${branch} does not merge with ${ref}: ${p} conflicts, and ${why}" >&2; return 1
    fi
  done <<< "${files}"
  while IFS= read -r p; do
    # Each version's `<mode>:<stage>`: the base's (stage 1, none when both sides added the file), ours, theirs.
    modes="$(git -C "${tree}" ls-files -u -- ":(literal)${p}" | awk '{ printf "%s%s:%s", (NR > 1 ? " " : ""), $1, $3 }')"
    if [[ "${modes}" != "100644:1 100644:2 100644:3" && "${modes}" != "100644:2 100644:3" ]]; then
      echo "${GS_TAG}: ${branch} does not merge with ${ref}: ${p} conflicts, and a side deleted it or made it no plain file (${modes})" >&2; return 1
    fi
    if ! git -C "${tree}" show ":2:${p}" > "${gs_scratch}/ours" 2> /dev/null \
      || ! git -C "${tree}" show ":3:${p}" > "${gs_scratch}/theirs" 2> /dev/null; then
      echo "${GS_TAG}: ${branch} does not merge with ${ref}: git cannot read both sides of ${p}" >&2; return 1
    fi
    # No base version when both sides added the file: then each side's lines are all its own.
    git -C "${tree}" show ":1:${p}" > "${gs_scratch}/base" 2> /dev/null || : > "${gs_scratch}/base"
    if ! git merge-file -p --union "${gs_scratch}/ours" "${gs_scratch}/base" "${gs_scratch}/theirs" > "${tree}/${p}"; then
      echo "${GS_TAG}: ${branch} does not merge with ${ref}: git cannot keep both sides of ${p}" >&2; return 1
    fi
  done <<< "${files}"
  echo "${GS_TAG}: ${branch} merged with ${ref} conflicts only in list files, so it kept both sides of $(paste -sd' ' - <<< "${files}")" >&2
}

# gs_build <branch> <ref> — merge <ref> into a scratch worktree of HEAD made outside the checkout,
# keeping both sides of a conflict only in list files (gs_union), then run go build ./... and
# go vet ./... there (vet type-checks the _test.go files, which build leaves out). Return 0 when both
# pass; else print one line naming <ref> and the first error, and return 1. The scratch worktree is
# removed either way.
gs_build() {
  local branch="$1" ref="$2" tree out
  gs_scratch="$(mktemp -d "${TMPDIR:-/tmp}/go-siblings-check.XXXXXX")"
  tree="${gs_scratch}/tree"
  if ! out="$(git worktree add -q --detach "${tree}" HEAD 2>&1)"; then
    echo "${GS_TAG}: cannot make a scratch worktree of ${branch}: $(gs_first "${out}")" >&2; gs_clean; return 1
  fi
  if ! out="$(git -C "${tree}" merge -q --no-commit --no-ff "${ref}" 2>&1)" && ! gs_union "${tree}" "${branch}" "${ref}" "${out}"; then
    gs_clean; return 1
  fi
  if ! out="$(cd "${tree}" && go build ./... 2>&1 && go vet ./... 2>&1)"; then
    echo "${GS_TAG}: ${branch} merged with ${ref} does not build: $(gs_first "${out}")" >&2; gs_clean; return 1
  fi
  gs_clean
}

# changes_go_file — from the repository root: does the branch change a .go file (committed,
# uncommitted or untracked, against its merge base with origin/main)? Yes with no merge base (no
# origin/main), as a doubt does.
changes_go_file() {
  local base
  base="$(git merge-base HEAD origin/main 2>/dev/null)" || return 0
  [[ -n "$(git diff --name-only --no-renames "${base}" -- '*.go')$(git ls-files -o --exclude-standard -- '*.go')" ]]
}

# go_siblings_check — on a story/<slug> branch that changes a .go file (committed, uncommitted or
# untracked, against its merge base with origin/main), build HEAD merged with each ref
# `bin/swarm.sh _go-siblings <slug> --refs` prints as the check runs: each open sibling's branch on
# origin, then origin/main. Two stories adding different files to one Go package do not clash, so a
# name both declare shows only once both merge; this shows it before the push. It fetches each ref
# from origin first, then runs gs_build for it. Which refs is the binary's call. A failed
# _go-siblings, fetch, merge or build fails it with one line naming the ref and the first error, but a
# merge whose conflicts are all in list files goes on to the build (gs_union keeps both sides). The
# checkout and the sibling's worktree are never changed: only origin's remote-tracking refs move.
# The build is of HEAD, so it says so when uncommitted .go changes are left out.
go_siblings_check() {
  local branch slug refs ref out errs
  branch="$(git symbolic-ref -q --short HEAD)" || return 0
  [[ "${branch}" == story/?* ]] || return 0
  slug="${branch#story/}"
  # From the root, so the pathspecs below cover the whole tree; --run goes there for make in any case.
  cd "$(git rev-parse --show-toplevel)" || return 1
  changes_go_file || return 0
  # Its stderr apart from the refs: a warning it prints on success (a removed config key) is no ref.
  errs="$(mktemp "${TMPDIR:-/tmp}/go-siblings-check-err.XXXXXX")"
  if ! refs="$("${here}/../bin/swarm.sh" _go-siblings "${slug}" --refs 2> "${errs}")"; then
    echo "${GS_TAG}: swarm.sh _go-siblings ${slug} --refs failed: $(gs_first "$(cat "${errs}")")" >&2; rm -f "${errs}"; return 1
  fi
  cat "${errs}" >&2; rm -f "${errs}"
  [[ -z "$(git status --porcelain -- '*.go')" ]] \
    || echo "${GS_TAG}: it builds HEAD, so your uncommitted .go changes are not in it: commit them and run again to check them" >&2
  trap 'gs_clean' EXIT
  trap 'gs_clean; exit 130' INT
  trap 'gs_clean; exit 129' HUP
  trap 'gs_clean; exit 143' TERM
  while IFS= read -r ref; do
    [[ -n "${ref}" ]] || continue
    if [[ "${ref}" != origin/?* ]]; then
      echo "${GS_TAG}: swarm.sh _go-siblings ${slug} --refs printed '${ref}', which is no ref on origin" >&2; return 1
    fi
    if ! out="$(git fetch -q origin "+refs/heads/${ref#origin/}:refs/remotes/${ref}" 2>&1)"; then
      echo "${GS_TAG}: cannot fetch ${ref}: $(gs_first "${out}")" >&2; return 1
    fi
    gs_build "${branch}" "${ref}" || return 1
    echo "${GS_TAG}: ${branch} builds merged with ${ref}" >&2
  done <<< "${refs}"
  trap - EXIT HUP INT TERM
}

# EC_TAG starts each line the errcheck check prints.
EC_TAG="select-tests: errcheck"

# ec_pin <key> — the value of <key> (ERRCHECK_MODULE or ERRCHECK_VERSION) in .github/workflows/go.yml,
# where the go-checks job pins it, so this check and CI never name two versions. Empty when the file
# lacks it or names it twice.
ec_pin() {
  local found
  found="$(sed -n "s/^ *$1: *\\([^ #]*\\) *\$/\\1/p" .github/workflows/go.yml 2>/dev/null)" || return 0
  [[ "${found}" != *$'\n'* ]] || return 0
  printf '%s' "${found}"
}

# errcheck_check — on a branch that changes a .go file, run errcheck over ./... from the repository
# root, the working tree as it is, at the version go.yml pins, and fail on its exit status, as the
# workflow's errcheck step does. It looks for errcheck on PATH, then in `go env GOBIN`, where
# `go install` leaves it (go 1.27 defaults it to the first GOPATH folder's bin). With none there, or one
# of another version, it prints the `go install` line to run and fails; it installs nothing itself.
errcheck_check() {
  local root module version bin gobin got out rc=0 install
  root="$(git rev-parse --show-toplevel)" || return 1
  cd "${root}" || return 1
  changes_go_file || return 0
  module="$(ec_pin ERRCHECK_MODULE)"; version="$(ec_pin ERRCHECK_VERSION)"
  if [[ ! "${module}" =~ ^[a-z0-9./-]+$ || ! "${version}" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "${EC_TAG}: .github/workflows/go.yml has no single ERRCHECK_MODULE and ERRCHECK_VERSION line to read the pin from" >&2; return 1
  fi
  install="go install ${module}@${version}"
  if ! bin="$(command -v errcheck)"; then
    gobin="$(go env GOBIN 2>/dev/null || true)"
    bin="${gobin}/errcheck"
    if [[ -z "${gobin}" || ! -x "${bin}" ]]; then
      echo "${EC_TAG}: errcheck is not installed, and go-checks runs it on a .go change: run \`${install}\`, with its folder on PATH, then run this again" >&2; return 1
    fi
  fi
  got="$("${bin}" -version 2>/dev/null)" || got=""
  if [[ "${got}" != "errcheck ${version}" ]]; then
    echo "${EC_TAG}: ${bin} is '${got:-of no version}', not the ${version} that .github/workflows/go.yml pins: run \`${install}\`, with its folder first on PATH, then run this again" >&2; return 1
  fi
  out="$("${bin}" ./... 2>&1)" || rc=$?
  if [[ ${rc} -ne 0 ]]; then
    [[ -z "${out}" ]] || printf '%s\n' "${out}" >&2
    echo "${EC_TAG}: errcheck ${version} exited ${rc} over ./..., as go-checks would fail it: fix each line above" >&2; return 1
  fi
  echo "${EC_TAG}: errcheck ${version} found nothing over ./..." >&2
}

go_siblings_check || exit 1
errcheck_check || exit 1
tests="$(python3 "${here}/select_tests.py" --known)"
if [[ -z "${tests}" ]]; then
  echo "select-tests: nothing to run"
  exit 0
fi
cd "$(git rev-parse --show-toplevel)" || exit 1
limit_pct="${SELECT_TESTS_LOCAL_LIMIT_PCT:-50}"
if [[ ! "${limit_pct}" =~ ^[0-9]+$ ]]; then
  echo "select-tests: SELECT_TESTS_LOCAL_LIMIT_PCT must be a whole number of percent, not '${limit_pct}'" >&2
  exit 2
fi
selected="$(printf '%s\n' "${tests}" | wc -l | tr -d ' ')"
total="$(printf '%s\n' tests/*_test.sh | wc -l | tr -d ' ')"
if (( selected * 100 > limit_pct * total )); then
  echo "local run skipped: ${selected} of ${total} test files selected, over ${limit_pct}%; CI's full run covers them"
  echo "the changed files that pulled in the most tests:"
  # Captured whole first: head closing a pipe the python still writes to would fail this under pipefail.
  pulls="$(python3 "${here}/select_tests.py" --pulls || true)"
  head -3 <<< "${pulls}" | while IFS=$'\t' read -r count path; do
    echo "  ${path}: ${count} test files"
  done
  exit 0
fi
unset SHARD   # a SHARD from the caller would run only part of the selection
exec make "${target}" TESTS="${tests//$'\n'/ }" JOBS=4
