# shellcheck shell=bash
# diff_fixtures_retired.sh — tests/diff_run.sh's fixtures for the commands no other fixture ran, so
# tests/nopy_list.txt can bar python3, awk, sed, perl and curl from each: doctor, fail-lines, lead,
# optimise, stable and stalls. Each runs swarm.sh as its usage line shows, on a stand-in project under
# ${ROOT}, and sets FX_EXPECT to a line only the command's body prints. The gh and herdr stubs print
# with cat and echo. fail-lines and stable exit 1 when they find something, which is what these two
# fixtures make them do: retired_finds passes only that exit on as 0, since nopy_test.sh wants a 0
# beside the line. diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob;
# its header says what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

RETIRED_PR=https://github.com/o/r/pull/7
RETIRED_TAG=v1.2.3   # the tag stable is given

# retired_gh — make stdin, the arms of a case on gh's arguments, the gh stub; any other call fails, by name.
retired_gh() {
  # shellcheck disable=SC2016 # the stub's own sh expands $*
  { printf '%s\n' '#!/bin/sh' 'case "$*" in'; cat
    printf '%s\n' '  *) echo "gh stub: no answer for: $*" >&2; exit 1 ;;' 'esac'; } > "${ROOT}/gh-stub"
  chmod +x "${ROOT}/gh-stub"
  FX_GH="${ROOT}/gh-stub"
}

# retired_finds <command> [args] — the fixture's command: swarm.sh <command>, whose exit is printed and
# must be 1, what fail-lines and stable give when they find something; any other exit fails the command.
retired_finds() {
  # shellcheck disable=SC2016 # the inner bash expands them
  FX_CMD=(bash -c 'rc=0; bash "$@" || rc=$?; echo "exit ${rc}"; [[ ${rc} -eq 1 ]]' _ "${TREE}/bin/swarm.sh" "$@")
}

# doctor on a machine with everything it checks: claude and codex as stubs, a herdr and a gh that is
# logged in, the machine's own git, bash and sha256 tool, a trusted project with a GitHub origin, and the
# merge rule in the user's settings. So every line is ok, and it exits 0.
fx_retired_doctor() {
  local p n
  diff_empty_project
  p="$(cd "${ROOT}/proj" && pwd -P)"
  git -C "${p}" remote add origin https://github.com/o/r.git
  printf 'codex = on\nmerge = agent\n' > "${p}/.claude/swarm/config"
  mkdir -p "${ROOT}/claude-config" "${ROOT}/stub-bin" "${ROOT}/codex"
  printf '{"projects": {"%s": {"hasTrustDialogAccepted": true}}}\n' "${p}" > "${ROOT}/claude-config/.claude.json"
  printf '{"permissions": {"allow": ["Bash(swarm.sh merge *)"]}}\n' > "${ROOT}/claude-config/settings.json"
  for n in claude codex; do printf '#!/bin/sh\nexit 0\n' > "${ROOT}/stub-bin/${n}"; chmod +x "${ROOT}/stub-bin/${n}"; done
  # An older doctor checks python3 too: a fixed version, so the line the stage's allow list names is one line everywhere.
  printf '#!/bin/sh\necho "Python 3.12.0"\n' > "${ROOT}/stub-bin/python3"; chmod +x "${ROOT}/stub-bin/python3"
  printf '#!/bin/sh\n[ "$*" = --version ] || exit 1\necho "herdr 0.9.5"\n' > "${ROOT}/herdr-stub"; chmod +x "${ROOT}/herdr-stub"
  FX_HERDR="${ROOT}/herdr-stub"
  retired_gh <<< '  "auth status") ;;'
  FX_ENV=("PATH=${ROOT}/stub-bin:${PATH}" HERDR_ENV=1 "CODEX_HOME=${ROOT}/codex" "GOCACHE=${ROOT}/gocache")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" doctor)
  FX_CALLS=("herdr --version" "gh auth status")
  FX_EXPECT="ok: origin: github.com/o/r"
}

# fail-lines in a clone whose working tree adds two Go tests, one with its FAIL line in the body file and
# one with none, which it names.
fx_retired_fail_lines() {
  base_world "base_branches = main"
  printf 'package p\n\nfunc TestShown(t *testing.T) {\n}\n\nfunc TestMissed(t *testing.T) {\n}\n' > "${ROOT}/proj/p_test.go"
  printf 'Mutation:\n--- FAIL: TestShown (0.00s)\n' > "${ROOT}/body.md"
  retired_finds fail-lines "${ROOT}/body.md"
  FX_EXPECT="  rules-unchecked: TestMissed has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked <PR URL> …)"
}

# lead from a session with an id and a pid, on a board no session leads: it takes the lead. ps is a stub
# that lists that pid with a fixed start, which the lead file holds.
fx_retired_lead() {
  diff_empty_project
  mkdir -p "${ROOT}/proj/docs/stories" "${ROOT}/stub-bin"
  : > "${ROOT}/proj/docs/stories/README.md"
  printf '#!/bin/sh\necho " 4242 Sat Dec 13 10:00:00 2026"\n' > "${ROOT}/stub-bin/ps"; chmod +x "${ROOT}/stub-bin/ps"
  FX_ENV=("PATH=${ROOT}/stub-bin:${PATH}" CLAUDE_CODE_SESSION_ID=sess-a CLAUDE_PID=4242)
  FX_CMD=(bash "${TREE}/bin/swarm.sh" lead)
  FX_EXPECT="lead: this session took the lead"
}

# optimise on a repo whose merge queue waits for a required check, test, from a workflow the queue never
# runs: that is its one finding. gh lists no run and no merged PR. HOME is the root's own, so no test-cap
# of the machine's is read.
fx_retired_optimise() {
  diff_empty_project
  git -C "${ROOT}/proj" remote add origin https://github.com/o/r.git
  mkdir -p "${ROOT}/proj/.github/workflows" "${ROOT}/home"
  printf 'name: CI\non: [pull_request]\njobs:\n  test:\n    runs-on: ubuntu-latest\n' > "${ROOT}/proj/.github/workflows/ci.yml"
  retired_gh <<'STUB'
  "repo view o/r --json defaultBranchRef") echo '{"defaultBranchRef":{"name":"main"}}' ;;
  "run list -R o/r "*) echo '[]' ;;
  "api repos/o/r/rules/branches/main")
    echo '[{"type":"merge_queue"},{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"test"}]}}]' ;;
  "api repos/o/r/branches/main/protection") echo "gh: Branch not protected (HTTP 404)" >&2; exit 1 ;;
  "api graphql "*mergeQueue*) echo '{"data":{"repository":{"mergeQueue":null}}}' ;;
  "api graphql "*) echo '{"data":{"repository":{"pullRequests":{"nodes":[]}}}}' ;;
STUB
  FX_ENV=("HOME=${ROOT}/home")
  FX_CMD=(bash "${TREE}/bin/swarm.sh" optimise)
  FX_CALLS=("gh repo view o/r" "gh run list" "gh api repos/o/r/rules/branches/main")
  FX_EXPECT='1. ci: required check "test" comes from .github/workflows/ci.yml, which does not run on merge_group, so the merge queue waits for a check that never comes. Fix: add merge_group to .github/workflows/ci.yml'"'"'s on:.'
}

# stable on a tag whose release holds no file: it reads the contract (scripts/build.sh --list), the
# release, the refs from a local bare repo, the compare and the rulesets, and names each file the
# release lacks. It downloads nothing, as each download's folder is named for the process, which no mask
# of diff_run.sh's covers: cmd/swarm/stable_test.go checks the downloads and the three commands of a pass.
fx_retired_stable() {
  local own url
  diff_empty_project
  own="$(grants_own)"; url="https://github.com/${own}.git"
  dropped_git init -q -b stable "${ROOT}/seed"
  dropped_git -C "${ROOT}/seed" commit -q --allow-empty -m one
  dropped_git -C "${ROOT}/seed" checkout -q -b prerelease
  dropped_git -C "${ROOT}/seed" commit -q --allow-empty -m two
  dropped_git -C "${ROOT}/seed" tag "${RETIRED_TAG}"
  git -C "${ROOT}/proj" config "url.${ROOT}/seed.insteadOf" "${url}"
  retired_gh <<STUB
  *" repos/${own}/releases/tags/${RETIRED_TAG}") echo '{"draft":false,"assets":[]}' ;;
  *" repos/${own}/compare/"*) echo '{"status":"ahead"}' ;;
  *" repos/${own}/rulesets?per_page=100") echo '[{"id":7,"name":"locked","enforcement":"active","source_type":"Repository"}]' ;;
STUB
  retired_finds stable "${RETIRED_TAG}"
  FX_CALLS=("gh api --hostname github.com --method GET repos/${own}/releases/tags/${RETIRED_TAG}")
  FX_EXPECT="asset-missing: the release has no swarm-linux-amd64, the binary the contract names for linux/amd64"
}

# retired_story <slug> <front matter line>... — a story dated 2020-01-01 00:00 UTC on the project's board.
retired_story() {
  local f="${ROOT}/proj/docs/stories/$1.md"; shift
  { echo ---; printf '%s\n' "$@"; printf -- '---\n\n# story\n'; } > "${f}"
  TZ=UTC touch -t 202001010000 "${f}"
}

# stalls three hours after the board was written: a blocked story whose dependency merged 40 minutes ago,
# a ready story whose open PR's head passed review, which gh lists, and a ready story with no build.
fx_retired_stalls() {
  local p="${ROOT}/proj"
  diff_empty_project
  git -C "${p}" remote add origin https://github.com/o/r.git
  mkdir -p "${p}/docs/stories" "${p}/docs/epics" "${p}/.swarm/reviews" "${p}-wt/passed"
  echo 'queue_minutes = 30' > "${p}/.claude/swarm/config"
  retired_story free "status: blocked" "kind: code" "depends_on: [gone]"
  retired_story passed "status: ready" "kind: code"
  retired_story unbuilt "status: ready" "kind: code"
  printf '2020-01-01T02:20:00Z\tmerge\tgone\t-\tok\n' > "${p}/.swarm/events.tsv"
  printf 'head: abc\n\n## Findings\n\nnone\n' > "${p}/.swarm/reviews/passed.md"
  TZ=UTC touch -t 202001010000 "${p}/.swarm/reviews/passed.md"
  retired_gh <<STUB
  "pr list -R o/r "*) echo '[{"url":"${RETIRED_PR}","headRefName":"story/passed","headRefOid":"abc"}]' ;;
STUB
  FX_ENV=(SWARM_DASH_NOW=1577847600)   # 2020-01-01 03:00 UTC
  FX_CMD=(bash "${TREE}/bin/swarm.sh" stalls)
  FX_CALLS=("gh pr list")
  FX_EXPECT="idle: free is blocked but every story it depends on has merged, for 40m, exit: swarm.sh unblock"
}
