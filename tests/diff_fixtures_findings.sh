# shellcheck shell=bash
# diff_fixtures_findings.sh — tests/diff_run.sh's fixtures for swarm.sh findings (bin/lib/reports.sh's
# findings and fail_lines): the notes on a PR head's check runs, its open code-scanning alerts, and a
# rules-unchecked line for each new test the PR body has no FAIL line for. Each runs over one project,
# repo proj with origin o/r, against one gh stub. The stub answers repo view, api pulls/<n>, the head's
# check-runs, each run's annotations, code-scanning alerts, pr view and pr diff from files under
# ROOT/fx, and a knob file there makes one of them fail. tests/fail_lines_test.sh checks the rules one
# at a time; these fixtures put them all in one run, so a port that prints anything else is red.
# diff_run.sh sources this file, and every other tests/diff_fixtures_*.sh, by a glob; its header says
# what a fixture sets.
# shellcheck disable=SC2034 # diff_run.sh reads the FX_ settings

# FINDINGS_SHA: the PR head the stub serves; findings prints its first 7 characters.
FINDINGS_SHA=abcdef0123456789abcdef0123456789abcdef01
# FINDINGS_URL: the PR's URL, as pr view gives it and each rules-unchecked line names it.
FINDINGS_URL=https://github.com/o/r/pull/7

# findings_project — the empty project, its repo's origin https://github.com/o/r.git, a sibling repo
# noorigin with no remote, and the gh stub with its files under ROOT/fx:
#   - check-runs: run 101 with two notes (one with a null start line and a message of two lines), run
#     102 with one (an empty message), and run 103 with none, whose notes findings must not read;
#   - code-scanning alerts: two open ones, one with a security severity and one with only a severity;
#   - pr view: a body with FAIL lines, some naming a test, some only holding a name inside a longer word;
#   - pr diff: findings_diff's tests.
# The knobs: fx/scan.fail makes the alerts read fail, fx/diff.fail makes pr diff fail. Any other call
# fails as a 404, so pulls/<n> for a PR other than 7 fails.
findings_project() {
  diff_empty_project
  git -C "${ROOT}/proj" remote add origin https://github.com/o/r.git
  git -C "${ROOT}" init -q noorigin
  mkdir -p "${ROOT}/fx"
  local fx="${ROOT}/fx"
  printf '{"head":{"sha":"%s"}}\n' "${FINDINGS_SHA}" > "${fx}/pulls-7.json"
  cat > "${fx}/check-runs.json" <<'JSON'
{"check_runs":[
 {"id":101,"name":"lint","conclusion":"success","output":{"annotations_count":2}},
 {"id":102,"name":"test","conclusion":"failure","output":{"annotations_count":1}},
 {"id":103,"name":"build","conclusion":null,"output":{"annotations_count":0}}]}
JSON
  cat > "${fx}/annotations-101.json" <<'JSON'
[{"annotation_level":"warning","path":"a.sh","start_line":null,"message":"unused variable\nsecond line of the note"},
 {"annotation_level":"notice","path":"b.go","start_line":12,"message":"shadowed name"}]
JSON
  cat > "${fx}/annotations-102.json" <<'JSON'
[{"annotation_level":"failure","path":"c_test.go","start_line":3,"message":""}]
JSON
  cat > "${fx}/alerts.json" <<'JSON'
[{"number":4,"rule":{"id":"go/sql-injection","security_severity_level":"high","severity":"error"},
  "most_recent_instance":{"location":{"path":"db.go","start_line":9},"message":{"text":"tainted query\nfrom user input"}}},
 {"number":5,"rule":{"id":"sh/unquoted","severity":"warning"},
  "most_recent_instance":{"location":{"path":"x.sh","start_line":2},"message":{"text":"unquoted variable"}}}]
JSON
  # The body's FAIL lines cover TestAdd, tests/new_test.sh by its bare file name, the JS test by its
  # unescaped name and the check with ${n} by what it expands to. TestSubé and arrows hold TestSub and
  # rows only inside a longer word (é is a word letter to Python), so neither covers them. The last
  # line names test_fetch with no FAIL in it, so it covers nothing.
  printf '{"url":"%s","body":"%s"}\n' "${FINDINGS_URL}" \
    'Mutation proofs:\n    --- FAIL: TestAdd (0.00s)\n    --- FAIL: TestSubé (0.00s)\nFAIL new_test.sh: broke the parser\nFAIL keeps ` ticks\nFAIL counts 3 items\nFAIL: arrows dropped\ntest_fetch was run by hand' \
    > "${fx}/pr.json"
  findings_diff > "${fx}/diff"
  printf '#!/bin/sh\nFX=%q\n' "${fx}" > "${ROOT}/gh-stub"
  cat >> "${ROOT}/gh-stub" <<'STUB'
nf() { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
case "$1 $2" in
  "repo view") [ "$3" = https://github.com/o/r.git ] || { echo "none of the git remotes configured for this repository point to a known GitHub host" >&2; exit 1; }
               echo '{"nameWithOwner":"o/r"}' ;;
  "pr view") [ "$3 $4 $5" = "7 --repo o/r" ] || nf; cat "${FX}/pr.json" ;;
  "pr diff") [ "$3 $4 $5" = "7 --repo o/r" ] || nf
             [ ! -e "${FX}/diff.fail" ] || { echo "gh: HTTP 406: diff exceeded the maximum number of lines" >&2; exit 1; }
             cat "${FX}/diff" ;;
  "api repos/o/r/pulls/7") cat "${FX}/pulls-7.json" ;;
  "api repos/o/r/commits/abcdef0123456789abcdef0123456789abcdef01/check-runs?per_page=100") cat "${FX}/check-runs.json" ;;
  "api repos/o/r/check-runs/101/annotations?per_page=100") cat "${FX}/annotations-101.json" ;;
  "api repos/o/r/check-runs/102/annotations?per_page=100") cat "${FX}/annotations-102.json" ;;
  "api repos/o/r/code-scanning/alerts?ref=refs/pull/7/merge&state=open&per_page=100")
    [ ! -e "${FX}/scan.fail" ] || { echo "gh: Advanced Security must be enabled for this repository to use code scanning. (HTTP 403)" >&2; exit 1; }
    cat "${FX}/alerts.json" ;;
  *) nf ;;
esac
STUB
  chmod +x "${ROOT}/gh-stub"
  FX_GH="${ROOT}/gh-stub"
}

# findings_diff — the PR's diff, one file per rule of fail_lines:
#   - a new Go test file: TestAdd (covered), TestSub (its FAIL line says TestSubé), TestÄpfel (Python's
#     \w takes the Ä) and a TestMain, which runs the tests and is none;
#   - a Python file whose new async def test_fetch no FAIL line names;
#   - an existing tests/*_test.sh: a check whose name a removed line also names (not new), a new check,
#     a check named rows (its FAIL line says arrows), a check with ${n} in its name (covered by what it
#     expands to), a heredoc holding a check line (a fixture, not a test) and a check after a no-break
#     space (Python's \s takes it);
#   - a new tests/*_test.sh, covered by a FAIL line naming its bare file name;
#   - a JS it() whose backquoted name holds an escaped backquote, covered by its unescaped name.
findings_diff() {
  # shellcheck disable=SC2016 # the diff's ${n} and backquotes are its text
  printf '%s\n' \
    'diff --git a/foo_test.go b/foo_test.go' \
    'new file mode 100644' \
    '--- /dev/null' \
    '+++ b/foo_test.go' \
    '@@ -0,0 +1,5 @@' \
    '+package foo' \
    '+func TestMain(m *testing.M) { os.Exit(m.Run()) }' \
    '+func TestAdd(t *testing.T) {}' \
    '+func TestSub(t *testing.T) {}' \
    '+func TestÄpfel(t *testing.T) {}' \
    'diff --git a/pkg/test_mod.py b/pkg/test_mod.py' \
    '--- a/pkg/test_mod.py' \
    '+++ b/pkg/test_mod.py' \
    '@@ -1,1 +1,3 @@' \
    ' import asyncio' \
    '+async def test_fetch():' \
    '+    pass' \
    'diff --git a/tests/old_test.sh b/tests/old_test.sh' \
    '--- a/tests/old_test.sh' \
    '+++ b/tests/old_test.sh' \
    '@@ -10,2 +10,9 @@' \
    ' n=3' \
    '-check "renamed thing" a b' \
    '+check "renamed thing" a c' \
    '+check "old adds a line" a b' \
    '+check "rows" 1 1' \
    '+check "counts ${n} items" 3 3' \
    "+cat > fixture.sh <<'EOF'" \
    '+check "inside heredoc" x x' \
    '+EOF' \
    $'+\xc2\xa0check "nbsp row" 1 1' \
    'diff --git a/tests/new_test.sh b/tests/new_test.sh' \
    'new file mode 100755' \
    '--- /dev/null' \
    '+++ b/tests/new_test.sh' \
    '@@ -0,0 +1,2 @@' \
    '+#!/usr/bin/env bash' \
    '+check "new file check" 1 1' \
    'diff --git a/web/app.test.js b/web/app.test.js' \
    '--- a/web/app.test.js' \
    '+++ b/web/app.test.js' \
    '@@ -1,1 +1,2 @@' \
    " const app = require('./app')" \
    '+it(`keeps \` ticks`, () => {})'
}

# FINDINGS_CALLS: the calls each full findings run makes before pr diff, as calls:fg logs them, whole
# (printf %q's backslashes doubled, as diff_run.sh hands each to awk -v, which reads escapes). The
# check-runs read is in a step of its own, as findings reads it through a process substitution.
FINDINGS_CALLS=(
  'gh repo view https://github.com/o/r.git --json nameWithOwner'
  'gh api repos/o/r/pulls/7'
  "gh api repos/o/r/commits/${FINDINGS_SHA}/check-runs\\\\?per_page=100"
  'gh api repos/o/r/check-runs/101/annotations\\?per_page=100'
  'gh api repos/o/r/check-runs/102/annotations\\?per_page=100'
  'gh api repos/o/r/code-scanning/alerts\\?ref=refs/pull/7/merge\\&state=open\\&per_page=100'
  'gh pr view 7 --repo o/r --json body\\,url'
)

# Every rule at once: the notes on two of three runs, a None start line, both alerts, and a
# rules-unchecked line for TestSub, TestÄpfel, test_fetch, "old adds a line", rows and "nbsp row", and
# for nothing else. Exit 0.
fx_findings() {
  findings_project
  FX_EXPECT="  rules-unchecked: TestSub has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${FINDINGS_URL} …)"
  FX_CALLS=("${FINDINGS_CALLS[@]}" 'gh pr diff 7 --repo o/r')
  FX_CMD=(bash "${TREE}/bin/swarm.sh" findings proj 7)
}

# Code scanning cannot be read, so the not-available line stands in for the alerts. Exit 0.
fx_findings_no_scan() {
  findings_project
  : > "${ROOT}/fx/scan.fail"
  FX_EXPECT="  code scanning: not available on o/r"
  FX_CALLS=("${FINDINGS_CALLS[@]}" 'gh pr diff 7 --repo o/r')
  FX_CMD=(bash "${TREE}/bin/swarm.sh" findings proj 7)
}

# pr diff fails, so the FAIL lines are not checked, and findings says so and exits 0.
fx_findings_diff_refused() {
  findings_project
  : > "${ROOT}/fx/diff.fail"
  FX_EXPECT="  FAIL lines: not checked, gh pr diff failed on o/r#7 (a diff over 20,000 lines or 300 files is refused)"
  FX_CALLS=("${FINDINGS_CALLS[@]}" 'gh pr diff 7 --repo o/r')
  FX_CMD=(bash "${TREE}/bin/swarm.sh" findings proj 7)
}

# Each refusal in turn, its output and its exit: an unknown repo, a PR that is not a number, a repo
# with no GitHub origin, a PR whose pulls/<n> read fails, and no <pr> at all. Two parts of today's
# output would differ on a PR that changes nothing they show, so the command rewrites them: a Python
# traceback (a failed gh leaves swarm.sh's json helper nothing to read) becomes one line with its last
# line, as its file paths are the machine's and its form the Python version's, and the line number in
# bash's "line <n>: 2: pr" becomes <n>, as any edit above that line in bin/swarm.sh moves it.
fx_findings_bad() {
  findings_project
  FX_CALLS=("gh repo view '' --json nameWithOwner" 'gh repo view https://github.com/o/r.git --json nameWithOwner' 'gh api repos/o/r/pulls/8')
  # shellcheck disable=SC2016 # the inner bash expands its own variables
  FX_CMD=(bash -c 'tidy() {
    local l tb=""
    while IFS= read -r l; do
      if [[ -n "${tb}" ]]; then
        [[ ! "${l}" =~ ^[A-Za-z_.]+Error: ]] || { echo "<python traceback> ${l}"; tb=""; }
        continue
      fi
      [[ "${l}" != "Traceback (most recent call last):" ]] || { tb=1; continue; }
      [[ ! "${l}" =~ ^(.*/bin/swarm\.sh: line )[0-9]+(: .*)$ ]] || l="${BASH_REMATCH[1]}<n>${BASH_REMATCH[2]}"
      printf "%s\n" "${l}"
    done
  }
  for a in "nosuch 7" "proj 7x" "noorigin 7" "proj 8" "proj"; do
    echo "findings ${a}:"
    rc=0; out="$(bash "$1/bin/swarm.sh" findings ${a} 2>&1)" || rc=$?
    tidy <<< "${out}"
    echo "exit ${rc}"
  done' _ "${TREE}")
}

# The body: fx_findings' run, both trees the same command. A tree with bin/ported/findings runs its
# binary directly as `findings proj 7`, with the frame swarm.sh's binary_run hands it (the SWARMDEV_
# names) and PATH and the gh shim's variables as swarm.sh sets them, never through swarm.sh, whose own
# start runs awk, so tests/nopy_list.txt can bar awk, sed and perl for it. A tree with no marker runs
# `swarm.sh findings proj 7`, the bash. So every stream is compared, and nopy_test.sh reads the first
# line in the kept stdout. reader_plugin_bin (diff_fixtures_plugin.sh) finds the tree's binary.
fx_findings_body() {
  local p r
  findings_project
  FX_EXPECT="o/r#7 at ${FINDINGS_SHA:0:7}"
  FX_CALLS=("${FINDINGS_CALLS[@]}" 'gh pr diff 7 --repo o/r')
  if [[ ! -f "${TREE}/bin/ported/findings" ]]; then FX_CMD=(bash "${TREE}/bin/swarm.sh" findings proj 7); return 0; fi
  p="$(cd "${ROOT}/proj" && pwd -P)"; r="$(cd "${ROOT}" && pwd -P)"
  FX_ENV=("SWARMDEV_HOME=${TREE}" "SWARMDEV_PROJECT=${p}" "SWARMDEV_BOARD=${p}/docs" "SWARMDEV_BOARD_REL=docs/"
    "SWARMDEV_BOARD_IN_REPO=1" "SWARMDEV_CFG_repos_dir=${r}" "SWARM_GH_VIA=swarm.sh findings")
  # shellcheck disable=SC2016 # the inner bash expands $1, $2, $3 and PATH
  FX_CMD=(bash -c 'PATH="$1:${PATH}" SWARM_GH_LOG="$2" exec "$3" findings proj 7' findings_body
    "${TREE}/bin/gh-shim" "${p}/.swarm/gh-calls.tsv" "$(reader_plugin_bin)")
}
