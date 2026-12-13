---
kind: code
status: ready
epic: lead-loop
fix: true
touches: [bin/lib/build.sh:review_tests_rule, bin/lib/build.sh:stop_run_rule, bin/lib/build.sh:codex_rule skip sentences, tests/epic_briefs_test.sh:the test-run and stop-run checks, tests/epic_briefs_test.sh:the push order checks, tests/review_agent_test.sh:pushsoon, internal/leadagents/unpushed_test.go:queue_minutes edge cases, scripts/allow/stage-3/brief-push-after-codex.md, AGENTS.md:Before you open a PR - the select-tests.sh line, AGENTS.md:Working on this repository - the paragraph on running select-tests.sh before a push, docs/reference-building.md:§ Building - the builder's brief sentence]
estimate_lines: 140
easy: false
---

# The builder's brief and AGENTS.md give one order: tests in the background, a clean codex round, commit, push

HLD:71-72, :329. The brief's sentences disagree on when to push. review_tests_rule (bin/lib/build.sh:466-478) ties the first push to the mapped tests passing or stall_minutes. stop_run_rule (:484-490) stops every run before a push. codex_rule (:208-225) runs codex before committing (as AGENTS.md:86 says). AGENTS.md:281 and :294 say run select-tests.sh --run before a push. unpushed: fires queue_minutes after a clean codex round (internal/leadagents/unpushed.go:101). With stall_minutes 105 and queue_minutes 10 it fired twice on 2026-12-13. New rule, landing in place (HLD:233, :245), one order across the whole rendered brief: start the mapped tests in the background; run the codex loop on the uncommitted change until a clean round; commit; push and open the draft. Leave the test run going, and fix and push if a file fails later. stop_run_rule then covers only other runs. Each codex skip has its stand-in for the clean round, so no builder is stranded: when codex-review ends on `codex skipped: usage limit`, `rate limit`, `timed out` or `unreachable`, or on `codex did not review: <why>` (:218-219), the recorded skip stands in, and the builder commits and pushes. A fallback's review (`reviewed by fallback <model>: ...`, :220) is codex's, so its clean round counts. With codex = off, or builder_codex = off (builder_codex_off, :184, sets CODEX_OFF), the stand-in is the change's own test files passing, or stall_minutes, as today. unpushed: stays as it is. Every sentence of the rendered brief that says when to test, commit or push states that order: the codex rule, the test-run rule, the stop-run rule, and any other the builder finds; the PR lists them. brief-go and builder-rules-go (port-story) port these functions byte for byte: the plan's board PR adds this story to brief-go's depends_on and a re-read line to builder-rules-go. Run the humanizer pass over the changed AGENTS.md and docs prose.

**Done when:**
- tests/epic_briefs_test.sh renders the whole builder brief for three modes: codex on, codex off, and builder_codex = off. For each it pins the exact sentences that say when to test, commit or push, and checks they give one order: tests started, the clean round or the mode's stand-in, commit, push. The off modes name the stand-in with the config's stall_minutes. Each check goes red on a worktree copy with the old sentence back; the PR quotes the FAIL lines.
- The codex-on brief says, for each skip ending (usage limit, rate limit, timed out, unreachable, did not review) and for a fallback's review, what stands in for the clean round and that the builder then commits and pushes. The same test pins that text.
- tests/review_agent_test.sh's pushsoon check matches the new text.
- The PR quotes the brief's push sentences for the three modes. None asks for a test run to end before the first push while codex is on, and none puts the commit before the clean round.
- internal/leadagents' unpushed test: a clean round queue_minutes less a minute old gives no line, and one queue_minutes old gives the line (add the cases if missing).
- AGENTS.md's two push lines (:281, :294) and docs/reference-building.md's builder-brief sentence state the same order. tests/doc_check_test.sh passes, and the PR says the humanizer pass ran.
- tests/diff_run.sh --base <base> HEAD passes, with scripts/allow/stage-3/brief-push-after-codex.md if a brief fixture changed. shellcheck bin/lib/build.sh, make check and scripts/select-tests.sh --run pass.
