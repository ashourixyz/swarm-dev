#!/usr/bin/env bash
# fail_lines_test.sh — swarm.sh findings names each test a PR creates whose FAIL line the PR
# body lacks, as rules-unchecked, and the brief swarm.sh _brief prints tells builders to paste that line. gh is a stub
# on PATH: the PR's body (with its URL) comes from ${FX}/pr.json and its diff from ${FX}/diff.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
[ -d "${tmp}" ] || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'rm -rf "${ROOT}"' EXIT
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config"
P="${ROOT}/proj"; FX="${ROOT}/fx"; URL=https://github.com/o/r/pull/7
mkdir -p "${P}/.claude/swarm" "${FX}" "${ROOT}/bin"
: > "${P}/.claude/swarm/config"
git -C "${P}" init -q
git -C "${P}" remote add origin https://github.com/o/r.git

printf '#!/bin/sh\nFX="%s"\n' "${FX}" > "${ROOT}/bin/gh"
cat >> "${ROOT}/bin/gh" <<'STUB'
case "$1 $2" in
  "repo view") echo '{"nameWithOwner":"o/r"}' ;;
  "pr view") case "$3" in
               # A stacked parent's base branch and head, by its PR URL.
               https://*) [ -e "${FX}/parent-${3##*/}.view" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
                          cat "${FX}/parent-${3##*/}.view" ;;
               *) cat "${FX}/pr.json" ;;
             esac ;;
  "pr diff") [ ! -e "${FX}/diff.fail" ] || { echo "gh: HTTP 406: diff exceeded the maximum number of lines" >&2; exit 1; }
             cat "${FX}/diff" ;;
  api*)
    for a in "$@"; do path="${a}"; done
    case "${path}" in
      */pulls/7) echo '{"head":{"sha":"1111111111111111111111111111111111111111"}}' ;;
      */check-runs*) echo '{"check_runs":[]}' ;;
      # The merge base of a parent's head and this PR's head, as --jq gives it: ${FX}/mb-<parent head>.
      repos/o/r/compare/*...1111111111111111111111111111111111111111)
        h="${path#repos/o/r/compare/}"; h="${h%%...*}"
        [ -e "${FX}/mb-${h}" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
        cat "${FX}/mb-${h}" ;;
      # A parent's diff from its base to a commit: ${FX}/rev-<sha>.diff.
      repos/o/r/compare/main...*) [ -e "${FX}/rev-${path##*...}.diff" ] || { echo "gh: Not Found (HTTP 404)" >&2; exit 1; }
                                  cat "${FX}/rev-${path##*...}.diff" ;;
      *) echo "gh: Not Found (HTTP 404)" >&2; exit 1 ;;
    esac ;;
  *) echo "stub: unexpected gh $*" >&2; exit 1 ;;
esac
STUB
chmod +x "${ROOT}/bin/gh"

fails=0
check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}
# body <text> — the PR's body.
body() { python3 -c 'import json, sys; print(json.dumps({"body": sys.argv[1], "url": sys.argv[2]}))' "$1" "${URL}" > "${FX}/pr.json"; }
# unchecked — the rules-unchecked lines findings prints, or all it printed when it failed.
unchecked() {
  local out
  out="$(cd "${P}" && PATH="${ROOT}/bin:${PATH}" env -u SWARM_PROJECT bash "${SWARM}" findings proj 7 2>&1)" \
    || { echo "findings failed: ${out}"; return; }
  grep rules-unchecked <<< "${out}" || true
}

cat > "${FX}/diff" <<'EOF'
diff --git a/foo_test.go b/foo_test.go
--- a/foo_test.go
+++ b/foo_test.go
@@ -1,2 +1,5 @@
 package foo
+func TestFoo(t *testing.T) {
+}
EOF
body "Mutation: broke the fix, the test failed."
check "a new Go test with no FAIL line in the body is rules-unchecked, with the command that logs it" \
  "  rules-unchecked: TestFoo has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"
body $'Mutation:\n    --- FAIL: TestFoo (0.00s)'
check "with its FAIL line in the body, it is not" "" "$(unchecked)"
printf '+func TestFooBar(t *testing.T) {\n+}\n' >> "${FX}/diff"
body "--- FAIL: TestFooBar (0.00s)"
check "TestFooBar's FAIL line does not count for TestFoo" \
  "  rules-unchecked: TestFoo has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

cat > "${FX}/diff" <<'EOF'
diff --git a/tests/x_test.sh b/tests/x_test.sh
--- a/tests/x_test.sh
+++ b/tests/x_test.sh
@@ -1,2 +1,3 @@
 check "an old check" "yes" "$(old)"
+check "a new check" "yes" "$(new)"
+cat > fixture <<'END'
+check "a fixture line" "yes" "$(no)"
 END
+check "a check after the heredoc" "yes" "$(x)"
EOF
body "FAIL an old check: want 'yes', got 'no'"
check "a new check line in tests/*_test.sh is matched the same way, one in a heredoc is not, and an unchanged line ends the heredoc" \
  "  rules-unchecked: a new check has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)
  rules-unchecked: a check after the heredoc has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"
body $'FAIL a new check: want \'yes\', got \'no\'\nFAIL a check after the heredoc: want'
check "with its FAIL line, the check line is not rules-unchecked" "" "$(unchecked)"
# shellcheck disable=SC2016 # the check line's $1 and ${2}, as the diff holds them
printf '+check "$1: says ${2}" "yes" "$(x)"\n+check "costs \\$5 and \\"more\\"" "yes" "$(x)"\n' >> "${FX}/diff"
body $'FAIL a new check: want\nFAIL a check after the heredoc: want\nFAIL merged: says done: want \'yes\'\nFAIL costs $5 and "more": want'
check "a check name's expansions match what they expand to, and its escapes what bash prints" "" "$(unchecked)"
body $'FAIL a new check: want\nFAIL a check after the heredoc: want\nFAIL merged: says done: want \'yes\'\nFAIL costs $6 and "more": want'
check "an escaped dollar is the dollar itself, not an expansion" \
  "  rules-unchecked: costs \\\$5 and \\\"more\\\" has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

# A heredoc whose end word the diff does not show ends with its hunk.
cat > "${FX}/diff" <<'EOF'
diff --git a/tests/x_test.sh b/tests/x_test.sh
--- a/tests/x_test.sh
+++ b/tests/x_test.sh
@@ -1,3 +1,4 @@
+cat > fixture <<'END'
 a
 b
 c
@@ -20,1 +21,2 @@
+check "a check in the next hunk" "yes" "$(x)"
EOF
body "Nothing."
check "a heredoc left open at the end of a hunk does not hide the next hunk's checks" \
  "  rules-unchecked: a check in the next hunk has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

cat > "${FX}/diff" <<'EOF'
diff --git a/tests/x_test.sh b/tests/x_test.sh
--- a/tests/x_test.sh
+++ b/tests/x_test.sh
@@ -1,1 +1,3 @@
+check "empty ${2}x" "yes" "$(x)"
EOF
body "FAIL empty x: want 'yes'"
check "an expansion that prints nothing still matches its FAIL line" "" "$(unchecked)"

cat > "${FX}/diff" <<'EOF'
diff --git a/tests/x_test.sh b/tests/x_test.sh
--- a/tests/x_test.sh
+++ b/tests/x_test.sh
@@ -1,1 +1,3 @@
+n=$((1<<3))
+check "after a shift" "yes" "$(x)"
EOF
body "Nothing."
check "an arithmetic shift is no heredoc" \
  "  rules-unchecked: after a shift has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

cat > "${FX}/diff" <<'EOF'
diff --git a/main_test.go b/main_test.go
--- a/main_test.go
+++ b/main_test.go
@@ -1,1 +1,3 @@
+func TestMain(m *testing.M) { os.Exit(m.Run()) }
+func TestMainPath(t *testing.T) {}
EOF
body "Nothing."
check "TestMain is not a test, though TestMainPath is" \
  "  rules-unchecked: TestMainPath has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

# A test whose name is on a removed test line is not new, however its lines changed.
cat > "${FX}/diff" <<'EOF'
diff --git a/foo_test.go b/foo_test.go
--- a/foo_test.go
+++ b/foo_test.go
@@ -1,5 +1,8 @@
 package foo
-func TestOld(t *testing.T) {
-	if f() != 1 {
+func TestOld(tt *testing.T) {
+	if f() != 2 {
 	}
 }
+func TestNew(t *testing.T) {
+}
EOF
body "Nothing."
check "a PR that adds TestNew and changes lines inside TestOld, its func line too, asks for TestNew's FAIL line only" \
  "  rules-unchecked: TestNew has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

cat > "${FX}/diff" <<'EOF'
diff --git a/tests/x_test.sh b/tests/x_test.sh
--- a/tests/x_test.sh
+++ b/tests/x_test.sh
@@ -1,3 +1,3 @@
 x=1
-check "an old check" "yes" "$(old)"
+check "an old check" "no" "$(old)"
 y=1
diff --git a/foo_test.go b/foo_test.go
--- a/foo_test.go
+++ b/foo_test.go
@@ -1,3 +1,3 @@
 package foo
-func TestOld(t *testing.T) {
+func TestOld(t *testing.T) { // it said so
 }
EOF
check "a PR that only changes existing tests asks for no FAIL line" "" "$(unchecked)"

# A new tests/*_test.sh file is one test, named by its path, whatever its checks.
cat > "${FX}/diff" <<'EOF'
diff --git a/tests/new_test.sh b/tests/new_test.sh
new file mode 100755
--- /dev/null
+++ b/tests/new_test.sh
@@ -0,0 +1,3 @@
+#!/usr/bin/env bash
+check "first in the new file" "yes" "$(x)"
+check "second in the new file" "yes" "$(x)"
EOF
check "a new test file with no FAIL line naming it asks for one, by its path" \
  "  rules-unchecked: tests/new_test.sh has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"
body "FAIL tests/new_test.sh 3s"
check "a FAIL line naming the new test file covers it" "" "$(unchecked)"
body "FAIL second in the new file: want 'yes', got 'no'"
check "so does a FAIL line naming one of its checks" "" "$(unchecked)"
body "FAIL tests/renew_test.sh 3s"
check "a FAIL line naming another file does not" \
  "  rules-unchecked: tests/new_test.sh has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"
body "FAIL tests/new_test.sh.bak 3s"
check "nor does a FAIL line naming a longer file name" \
  "  rules-unchecked: tests/new_test.sh has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"
body "Mutation: it ended FAIL in tests/new_test.sh."
check "a full stop after the name still names it" "" "$(unchecked)"
body "FAIL ./tests/new_test.sh 3s"
check "a FAIL line naming it as ./tests/new_test.sh covers it too" "" "$(unchecked)"
body "FAIL new_test.sh 3s"
check "a FAIL line naming it by its bare file name, new_test.sh, covers it too" "" "$(unchecked)"
cat > "${FX}/diff" <<'EOF'
diff --git a/server/tests/common_test.sh b/server/tests/common_test.sh
new file mode 100755
--- /dev/null
+++ b/server/tests/common_test.sh
@@ -0,0 +1,1 @@
+#!/usr/bin/env bash
diff --git a/client/tests/common_test.sh b/client/tests/common_test.sh
new file mode 100755
--- /dev/null
+++ b/client/tests/common_test.sh
@@ -0,0 +1,1 @@
+#!/usr/bin/env bash
EOF
body "FAIL server/tests/common_test.sh 3s"
check "a FAIL line naming one new file does not cover another new file of the same name" \
  "  rules-unchecked: client/tests/common_test.sh has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

# A check the diff moves is not new; the file it moves to comes first, and its indent changes.
cat > "${FX}/diff" <<'EOF'
diff --git a/tests/a_test.sh b/tests/a_test.sh
--- a/tests/a_test.sh
+++ b/tests/a_test.sh
@@ -1,1 +1,2 @@
 x=1
+  check "a moved check" "yes" "$(x)"
diff --git a/tests/b_test.sh b/tests/b_test.sh
--- a/tests/b_test.sh
+++ b/tests/b_test.sh
@@ -1,2 +1,1 @@
 y=1
-check "a moved check" "yes" "$(x)"
EOF
body "Nothing."
check "a check moved from one test file to another is not rules-unchecked" "" "$(unchecked)"

cat > "${FX}/diff" <<'EOF'
diff --git a/tests/a_test.sh b/tests/a_test.sh
--- a/tests/a_test.sh
+++ b/tests/a_test.sh
@@ -1,3 +1,3 @@
-check "moved down" "yes" "$(x)"
 x=1
+check "moved down" "yes" "$(x)"
+check "new beside it" "yes" "$(x)"
EOF
check "a new check beside one moved in the same file is rules-unchecked, the moved one is not" \
  "  rules-unchecked: new beside it has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"
# shellcheck disable=SC2016 # the check line's $(x), as the diff holds it
printf '+check "moved down" "yes" "$(x)"\n' >> "${FX}/diff"
check "a check whose name a removed test line has is skipped, even added twice" \
  "  rules-unchecked: new beside it has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

# Only a removed test line is a twin: not one from a doc, nor one from a heredoc fixture.
cat > "${FX}/diff" <<'EOF'
diff --git a/docs/x.md b/docs/x.md
--- a/docs/x.md
+++ b/docs/x.md
@@ -1,2 +1,1 @@
 intro
-check "brand new" "yes" "$(x)"
diff --git a/tests/a_test.sh b/tests/a_test.sh
--- a/tests/a_test.sh
+++ b/tests/a_test.sh
@@ -1,1 +1,2 @@
 x=1
+check "brand new" "yes" "$(x)"
EOF
check "a new check whose twin the diff removes from a doc is rules-unchecked" \
  "  rules-unchecked: brand new has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

cat > "${FX}/diff" <<'EOF'
diff --git a/tests/a_test.sh b/tests/a_test.sh
--- a/tests/a_test.sh
+++ b/tests/a_test.sh
@@ -1,1 +1,2 @@
 x=1
+check "was a fixture" "yes" "$(x)"
diff --git a/tests/b_test.sh b/tests/b_test.sh
--- a/tests/b_test.sh
+++ b/tests/b_test.sh
@@ -1,3 +1,2 @@
 cat > fixture <<'END'
-check "was a fixture" "yes" "$(x)"
 END
EOF
check "a new check whose twin the diff removes from a heredoc fixture is rules-unchecked" \
  "  rules-unchecked: was a fixture has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

: > "${FX}/diff.fail"
out="$(cd "${P}" && PATH="${ROOT}/bin:${PATH}" env -u SWARM_PROJECT bash "${SWARM}" findings proj 7 2>&1)" && st=0 || st=$?
check "a diff gh refuses leaves a note that the FAIL lines were not checked, and exits 0" "0|yes" \
  "${st}|$(grep -qF "FAIL lines: not checked, gh pr diff failed on o/r#7" <<< "${out}" && echo yes || echo "no, got: ${out}")"
rm -f "${FX}/diff.fail"

cat > "${FX}/diff" <<'EOF'
diff --git a/foo.go b/foo.go
--- a/foo.go
+++ b/foo.go
@@ -1,1 +1,2 @@
 package foo
+func TestLooksLikeATest() {}
EOF
body "No tests here."
check "a PR that changes no test file prints no rules-unchecked line" "" "$(unchecked)"

cat > "${FX}/diff" <<'EOF'
diff --git a/web/a.test.js b/web/a.test.js
--- a/web/a.test.js
+++ b/web/a.test.js
@@ -1,1 +1,3 @@
+  it("handles \"quoted\" input", () => {});
+  test('another', () => {});
EOF
body $'FAIL handles "quoted" input'
check "a JS it or test call is matched, its escaped quotes as the test prints them" \
  "  rules-unchecked: another has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

# A stacked PR's diff holds its parents' commits until it merges the base in: a test a parent's diff
# adds, in the same file under the same name, is the parent's, and only the PR's own need FAIL lines.
P5=https://github.com/o/r/pull/5; P6=https://github.com/o/r/pull/6; P8=https://github.com/o/r/pull/8; P9=https://github.com/o/r/pull/9
# Parent 5 pushed p5556 after this PR's branch took it in at p5555, so only its diff up to p5555 is
# this PR's. Parent 8, which story left out of the branch, meets it at m0000, a commit main already
# has. Parent 9's diff cannot be read, and parent 6 cannot be read at all.
echo "main p5556" > "${FX}/parent-5.view"; echo p5555 > "${FX}/mb-p5556"
echo "main p8888" > "${FX}/parent-8.view"; echo m0000 > "${FX}/mb-p8888"; : > "${FX}/rev-m0000.diff"
echo "main p9999" > "${FX}/parent-9.view"; echo p9999 > "${FX}/mb-p9999"
cat > "${FX}/rev-p5555.diff" <<'EOF'
diff --git a/foo_test.go b/foo_test.go
--- a/foo_test.go
+++ b/foo_test.go
@@ -1,1 +1,3 @@
 package foo
+func TestParent(t *testing.T) {
+}
diff --git a/bar/bar_test.go b/bar/bar_test.go
--- a/bar/bar_test.go
+++ b/bar/bar_test.go
@@ -1,1 +1,3 @@
 package bar
+func TestShared(t *testing.T) {
+}
diff --git a/tests/p_test.sh b/tests/p_test.sh
new file mode 100755
--- /dev/null
+++ b/tests/p_test.sh
@@ -0,0 +1,2 @@
+#!/usr/bin/env bash
+check "a parent check" "yes" "$(x)"
EOF
cat > "${FX}/diff" <<'EOF'
diff --git a/foo_test.go b/foo_test.go
--- a/foo_test.go
+++ b/foo_test.go
@@ -1,1 +1,5 @@
 package foo
+func TestParent(t *testing.T) {
+}
+func TestChild(t *testing.T) {
+}
diff --git a/bar/bar_test.go b/bar/bar_test.go
--- a/bar/bar_test.go
+++ b/bar/bar_test.go
@@ -1,1 +1,3 @@
 package bar
+func TestShared(t *testing.T) {
+}
diff --git a/baz/baz_test.go b/baz/baz_test.go
--- a/baz/baz_test.go
+++ b/baz/baz_test.go
@@ -1,1 +1,3 @@
 package baz
+func TestShared(t *testing.T) {
+}
diff --git a/tests/p_test.sh b/tests/p_test.sh
new file mode 100755
--- /dev/null
+++ b/tests/p_test.sh
@@ -0,0 +1,3 @@
+#!/usr/bin/env bash
+check "a parent check" "yes" "$(x)"
+check "a child check" "yes" "$(x)"
EOF
body "Stacked. Merge after \`${P5}\`."
check "a stacked PR lists only its own new tests: not its parent's, nor its parent's new file, but a check it adds there and a parent's test name in another file" \
  "  rules-unchecked: TestChild has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)
  rules-unchecked: TestShared has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)
  rules-unchecked: a child check has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"
body "Stacked. Merge after ${P5}, ${P6}."
out="$(cd "${P}" && PATH="${ROOT}/bin:${PATH}" env -u SWARM_PROJECT bash "${SWARM}" findings proj 7 2>&1)" && st=0 || st=$?
check "a parent gh cannot read gets a line saying its tests count as the PR's, and the others still count" \
  "0|yes|3" \
  "${st}|$(grep -qF "FAIL lines: stacked parent ${P6} not read (gh pr view failed), so its new tests count as this PR's" <<< "${out}" && echo yes || echo "no, got: ${out}")|$(grep -c rules-unchecked <<< "${out}" || true)"
body "Stacked. Merge after ${P9}."
out="$(cd "${P}" && PATH="${ROOT}/bin:${PATH}" env -u SWARM_PROJECT bash "${SWARM}" findings proj 7 2>&1)" && st=0 || st=$?
check "a parent whose diff gh cannot read gets a line, and its tests count as the PR's" \
  "0|yes|4" \
  "${st}|$(grep -qF "FAIL lines: stacked parent ${P9} not read (gh api compare failed), so its new tests count as this PR's" <<< "${out}" && echo yes || echo "no, got: ${out}")|$(grep -c rules-unchecked <<< "${out}" || true)"
body "Stacked. Merge after ${P8}."
check "a parent story left out of the branch skips nothing: every new test is the PR's own" \
  "  rules-unchecked: TestParent has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)
  rules-unchecked: TestChild has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)
  rules-unchecked: TestShared has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)
  rules-unchecked: tests/p_test.sh has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"
rm -f "${FX}/rev-p5555.diff"
body "Stacked. Merge after ${P5}."
check "with no parent read, every new test is the PR's own" \
  "  rules-unchecked: TestParent has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)
  rules-unchecked: TestChild has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)
  rules-unchecked: TestShared has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)
  rules-unchecked: tests/p_test.sh has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(unchecked)"

# The mutation rule as a builder reads it, in the brief swarm.sh _brief prints for a story, whitespace
# squeezed, and AGENTS.md's mutation paragraph on one line. The brief names swarm.sh under the
# plugin's root, this checkout.
mkdir -p "${P}/docs/stories"
printf '%s\n' --- "status: ready" "kind: code" --- "" "# mr" "" "**Done when:**" "- it holds" > "${P}/docs/stories/mr.md"
rule="$(cd "${P}" && PATH="${ROOT}/bin:${PATH}" env -u SWARM_PROJECT -u HERDR_ENV bash "${SWARM}" _brief mr 2>&1 | tr -s '[:space:]' ' ')"
agents_para="$(sed -n '/^- Prove a mutation/,/^$/p' "$(dirname "${SWARM}")/../AGENTS.md" | tr '\n' ' ' | tr -s ' ')"
has_text() { grep -qF "$1" <<< "$2" && echo yes || echo no; }
check "mutation_rule tells builders to paste each test's FAIL line into the PR body" "yes|yes" \
  "$(has_text "paste each test's FAIL line" "${rule}")|$(has_text "into the PR body" "${rule}")"
# #695: a proof in place after the PR opens left the worktree dirty and review-agent refused it.
check "mutation_rule: in place with cp before the PR opens, on a copy without .git after it" "yes|yes|yes" \
  "$(has_text "Before the PR opens, do it in place: back up the file you fixed with cp" "${rule}")|$(has_text "After the PR opens, prove it on a copy of the worktree without .git, never in place" "${rule}")|$(has_text "Make the copy in a new directory outside the worktree" "${rule}")"
# If the brief stops naming fail-lines, a missing FAIL line is found only in the PR's review round.
check "mutation_rule says to run fail-lines on the body file before gh pr create and each push that adds a test" "yes" \
  "$(has_text "Before \`gh pr create\`, and before each push that adds a test, write the PR body to a file, run \`${SWARM} fail-lines <body-file>\` in the worktree and fix every line it prints" "${rule}")"
check "mutation_rule says to push what is ready and put further points in the PR body" "yes" \
  "$(has_text "Push what is ready, and put further points in the PR body" "${rule}")"
check "AGENTS.md's mutation paragraph has the same before/after split and the push line" "yes|yes|yes|yes" \
  "$(has_text "Before the PR opens, copy the file aside" "${agents_para}")|$(has_text "After the PR opens, prove it on a copy of the worktree without \`.git\`, never in place" "${agents_para}")|$(has_text "Make the copy in a new directory outside the worktree" "${agents_para}")|$(has_text "Push what is ready, and put further points in the PR body" "${agents_para}")"

[[ ${fails} -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
