---
kind: code
status: blocked
epic: port-review-agent
fix: true
depends_on: [review-agent-go, findings-port, readers-exit, port-story]
needs: review-agent-go: the Go start and its brief file. findings-port: internal/faillines Unchecked.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/reviewagent/faillines.go, internal/reviewagent/faillines_test.go, cmd/swarm/review_agent.go:start brief, tests/review_fail_lines_test.sh, scripts/allow/stage-3/fail-line-check.md, docs/reference-building.md:review brief contents, scripts/test-map.tsv:tests/review_fail_lines_test.sh row]
estimate_lines: 200
easy: false
---

# At review-agent start, the brief lists the PR's new tests with no FAIL line in its body

Needs review-agent-go (the Go start that writes the brief) and findings-port's internal/faillines Unchecked (internal/faillines/unchecked.go:44), the one matcher, which `swarm.sh fail-lines` (cmd/swarm/fail_lines.go) runs too; never another. A folded item, fix: true, after its command's port (P7). The plan's board PR rewrites board/stories/fail-line-check.md (epic: port-review-agent, fix: true, Go touches, no 'Python rewrite' text, its own Done when kept); the builder does not touch it. At the start only, the Go reads the PR's diff and body through iface.CodeHost, each read bounded, runs Unchecked, and adds one paragraph to the brief file before the green step, listing each new test with no FAIL line, or nothing when every new test has one. A read that fails adds a line saying the FAIL-line check could not run and why, never an empty list (rules.md: an empty value says what it means). --next adds nothing: the green step's `swarm.sh findings` already prints the rules-unchecked lines each round (bin/lib/build.sh:1343). `_review-brief`, the test hook, reads no PR and stays byte-identical. scripts/allow/stage-3/fail-line-check.md names the lines this adds to the start fixtures' brief files (P14). docs/reference-building.md's line on what the review brief holds says so.

**Done when:**
- (1) A new test drives swarm.sh review-agent <slug> <PR URL> with a gh stub: a PR adding a tests/*_test.sh check with no FAIL line in its body gets that test's line in .swarm/briefs/review-<slug>.md; one whose body has the FAIL line, and one adding no test, get none; one whose diff read fails gets the could-not-run line. Each case fails on the tree before this story; the PR quotes the FAIL lines from a worktree copy without .git. (2) tests/diff_run.sh --base <base> <head> differs only by the lines scripts/allow/stage-3/fail-line-check.md names, and rule-fixtures' and review-brief-fixtures' `_review-brief` fixtures are clean. (3) docs/reference-building.md says the start brief carries the list; go test ./..., tests/review_agent_test.sh, tests/fail_lines_test.sh and scripts/select-tests.sh --run pass.
