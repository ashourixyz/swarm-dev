#!/usr/bin/env bash
# review_fail_lines_test.sh — swarm.sh review-agent <slug> <PR URL>'s start brief lists each test the PR
# adds whose FAIL line its body lacks, before the green step: the line faillines.Unchecked gives, as
# swarm.sh findings prints it. A body with the FAIL line, and a PR that adds no test, get no list; a diff
# that gh will not give gets a line saying the check could not run. herdr and claude are stubs on PATH
# whose agents start and stay working. gh's PR head is ${ROOT}/head, PR <n>'s body is ${ROOT}/body-<n>
# and its diff ${ROOT}/diff-<n>, which gh fails to give when it is missing.
set -euo pipefail
# shellcheck source=tests/test_helpers.sh
source "$(dirname "${BASH_SOURCE[0]}")/test_helpers.sh"

SWARM="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/bin/swarm.sh"
tmp="$(mktemp -d)" || { echo "mktemp -d failed" >&2; exit 1; }
ROOT="$(cd "${tmp}" && pwd -P)"
trap 'stop_test_group; rm -rf "${ROOT}"' EXIT
# No .claude.json here, so require_trusted lets the agents start.
export CLAUDE_CONFIG_DIR="${ROOT}/claude-config" CLAUDE_PROJECTS_DIR="${ROOT}/projects"
export CLAUDE_STUB_AGENTS="${ROOT}/claude.json"
STUB_BIN="${ROOT}/stub-bin"; mkdir -p "${STUB_BIN}"; cp "$(dirname "${BASH_SOURCE[0]}")/claude_stub.sh" "${STUB_BIN}/claude"
GIT=(git -c user.name=t -c user.email=t@t -c init.defaultBranch=main)
fails=0

check() { # <name> <want> <got>
  if [[ "$3" == "$2" ]]; then echo "ok   $1"; else echo "FAIL $1: want '$2', got '$3'"; fails=$((fails + 1)); fi
}

# herdr: logs every call; panes are w:<n>. agent start records "<name> <pane> <session>" in agents,
# each listed working, and every prompt is taken.
cat > "${STUB_BIN}/herdr" <<EOF
#!/bin/sh
H="${ROOT}"
EOF
cat >> "${STUB_BIN}/herdr" <<'EOF'
echo "$*" >> "$H/herdr.log"
next() { n=$(($(cat "$H/n" 2>/dev/null || echo 0) + 1)); echo "$n" > "$H/n"; }
case "$1 $2" in
  "--version ") echo "herdr 0.9.5" ;;
  "tab create")   next; echo "{\"result\":{\"root_pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "pane split")   next; echo "{\"result\":{\"pane\":{\"pane_id\":\"w:$n\"}}}" ;;
  "agent start")  echo "$3 $(echo "$*" | sed 's/.*--pane \([^ ]*\).*/\1/') $(echo "$*" | sed -n 's/.*--session-id \([^ ]*\).*/\1/p')" >> "$H/agents"
                  "$H/sessions" ;;
  "agent prompt") echo '{"result":{"agent":{"agent_status":"working"}}}' ;;
  "agent list")   awk 'BEGIN { printf "{\"result\":{\"agents\":[" }
                    { printf "%s{\"name\":\"%s\",\"agent_status\":\"working\",\"pane_id\":\"%s\"}", (NR > 1 ? "," : ""), $1, $2 }
                    END { print "]}}" }' "$H/agents" 2>/dev/null || echo '{"result":{"agents":[]}}' ;;
esac
EOF
# sessions: Claude Code's list, one busy entry per agent started.
cat > "${ROOT}/sessions" <<EOF
#!/bin/sh
awk 'BEGIN { printf "[" } { printf "%s{\"sessionId\":\"%s\",\"status\":\"busy\"}", (k++ ? "," : ""), \$3 } END { print "]" }' \
  "${ROOT}/agents" > "${ROOT}/claude.json.new" && mv "${ROOT}/claude.json.new" "${ROOT}/claude.json"
EOF
# gh: logs every call; the PR's body and diff by its number, the repo's full name, no check runs; every other read is the head.
cat > "${STUB_BIN}/gh" <<EOF
#!/bin/sh
R="${ROOT}"
EOF
cat >> "${STUB_BIN}/gh" <<'EOF'
echo "$*" >> "$R/gh.log"
case "$*" in
  "pr view "*" --json body") cat "$R/body-${3##*/}"; exit 0 ;;
  "pr diff "*) [ -e "$R/diff-${3##*/}" ] || { echo "gh: HTTP 406: diff exceeded the maximum number of lines" >&2; exit 1; }
               cat "$R/diff-${3##*/}"; exit 0 ;;
  "api repos/"*" --jq .full_name --hostname github.com") r="$2"; echo "${r#repos/}"; exit 0 ;;
  *check-runs*) echo '{"total_count":0,"check_runs":[]}'; exit 0 ;;
esac
cat "$R/head"
EOF
chmod +x "${STUB_BIN}/herdr" "${STUB_BIN}/gh" "${ROOT}/sessions"; echo '[]' > "${ROOT}/claude.json"

# A repo svc, stories s1..s4 of epic e, each with a worktree at the PR's head, and a project whose
# board names it.
"${GIT[@]}" init -q --bare "${ROOT}/svc.git"
"${GIT[@]}" clone -q "${ROOT}/svc.git" "${ROOT}/svc" 2>/dev/null
"${GIT[@]}" -C "${ROOT}/svc" commit -q --allow-empty -m init && "${GIT[@]}" -C "${ROOT}/svc" push -q origin main
git -C "${ROOT}/svc" rev-parse HEAD > "${ROOT}/head"
p="${ROOT}/proj"; b="${p}/docs"
mkdir -p "${p}/.claude/swarm" "${b}/stories"; : > "${p}/.claude/swarm/config"
for s in s1 s2 s3 s4; do
  printf '%s\n' --- "status: review" "kind: code" "epic: e" "repo: svc" "touches: [bin/${s}.sh]" --- "" "# ${s}" "" \
    "**Done when:**" "- ${s} holds" > "${b}/stories/${s}.md"
  "${GIT[@]}" -C "${ROOT}/svc" worktree add -q -b "story/${s}" "${ROOT}/svc-wt/${s}" origin/main
done
run() { (cd "${p}" && env -u SWARM_PROJECT HERDR_ENV=1 HERDR_WORKSPACE_ID=w PATH="${STUB_BIN}:${PATH}" bash "${SWARM}" "$@" 2>&1); }
# body <n> <text> — PR <n>'s body, as gh pr view --json body gives it.
body() { python3 -c 'import json, sys; print(json.dumps({"body": sys.argv[1]}))' "$2" > "${ROOT}/body-$1"; }
# new_test <n> — PR <n>'s diff: a new tests/x_test.sh with one check.
new_test() {
  # shellcheck disable=SC2016 # the check line's $(x), as the diff holds it
  printf '%s\n' "diff --git a/tests/x_test.sh b/tests/x_test.sh" "new file mode 100755" "--- /dev/null" "+++ b/tests/x_test.sh" \
    "@@ -0,0 +1,2 @@" "+#!/usr/bin/env bash" '+check "x works" "yes" "$(x)"' > "${ROOT}/diff-$1"
}
# fail_lines <slug> <n> — review-agent <slug> on PR <n>, then its brief's FAIL lines: every line from the
# paragraph's head to the blank line after it, then whether the paragraph comes before the green step.
# A start that never asked gh for the PR's diff says so, as no list then proves nothing.
fail_lines() {
  local out brief
  out="$(run review-agent "$1" "https://github.com/o/svc/pull/$2")" || { echo "review-agent failed: ${out}"; return; }
  brief="${p}/.swarm/briefs/review-$1.md"
  awk '/^FAIL lines:/ { on = 1 } on && /^$/ { exit } on' "${brief}"
  awk '/^FAIL lines:/ { f = NR } /^Before you review, wait for the PR.s checks/ { g = NR } END { if (f && g < f) print "after the green step" }' "${brief}"
  grep -qxF "pr diff https://github.com/o/svc/pull/$2" "${ROOT}/gh.log" || echo "the diff was never read"
}

URL=https://github.com/o/svc/pull/1
new_test 1; body 1 "Mutation: broke the fix, the test failed."
check "a PR adding a test with no FAIL line in its body gets that test's line in the start brief, before the green step" \
  "FAIL lines: at this start, each test below is new in the PR and its body has no FAIL line for it, as \`swarm.sh findings\` will print it in the green step:
  rules-unchecked: tests/x_test.sh has no FAIL line in the PR body (log-finding --reviewer ci rules-unchecked ${URL} …)" \
  "$(fail_lines s1 1)"
new_test 2; body 2 "FAIL x works: want 'yes', got 'no'"
check "a PR whose body has the test's FAIL line gets no list" "" "$(fail_lines s2 2)"
printf '%s\n' "diff --git a/doc.md b/doc.md" "--- a/doc.md" "+++ b/doc.md" "@@ -1 +1 @@" "-a" "+b" > "${ROOT}/diff-3"; body 3 ""
check "a PR adding no test gets no list" "" "$(fail_lines s3 3)"
body 4 ""
check "a PR whose diff read fails gets the could-not-run line" \
  "FAIL lines: the check for new tests with no FAIL line in the PR body could not run at this start: gh pr diff failed (exit 1: gh: HTTP 406: diff exceeded the maximum number of lines); the green step's \`swarm.sh findings\` checks them again." \
  "$(fail_lines s4 4)"

[[ "${fails}" -eq 0 ]] || { echo "${fails} failed"; exit 1; }
echo "all passed"
