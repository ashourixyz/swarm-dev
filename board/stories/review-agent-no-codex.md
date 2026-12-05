---
kind: code
status: ready
risk: high
fix: true
touches: [bin/lib/build.sh:review_brief, bin/lib/build.sh:review_round_line, bin/lib/build.sh:review_pass, docs/reference-building.md:review, docs/method.md:review, README.md:review, AGENTS.md:review-agent, commands/swarm.md:review, skills/swarm-dev/SKILL.md:review, tests/review_agent_test.sh]
estimate_lines: 300
easy: false
---

# Run codex once per story, in the builder, not again on the PR

The user asked for this on 2026-12-04. Every story is reviewed by codex twice today. The builder runs `swarm.sh codex-review` before it commits (`build_brief` in bin/lib/build.sh). Then the review agent runs it again on every PR round (`review_brief`). That doubles codex's cost and time for the same diff.

Keep the builder's local pass as it is. Take codex out of the review agent. The review agent keeps its gates and becomes the PR's gatekeeper only:

- wait for green with `swarm.sh wait-pr`, and triage red checks, conflicts and check-run notes as today;
- run the dropped-lines check on the round's head, as today;
- check the PR body records the builder's codex loop: a clean pass, or a `codex skipped: ...` or `reviewed by fallback ...` line. If none is there, send it to the builder as a wording nudge.

A round with every gate passed is a pass. The review agent then merges or hands over as it does today. Red checks and dropped lines still count as findings rounds, so `step_up_findings` and the round cap still apply to them. The review agent no longer reads the diff itself, not even when codex was skipped. Its own reads were 66% declined (278 of 424 findings, 2026-10-25 to 2026-11-25).

Docs move with the behaviour, in this PR: every line in README.md, AGENTS.md, docs/, commands/ and skills/swarm-dev/ that says the review agent runs codex.

**Done when:**
- A review agent's brief (`review_brief`) names no `swarm.sh codex-review` call, and tests/review_agent_test.sh asserts that. The test goes red when the codex line is put back.
- The builder's brief still runs `codex-review` before it commits, pinned by a test.
- The review agent's brief tells it to check the PR body for the codex loop line and nudge the builder when it is missing. A test pins that sentence.
- The review agent never reads the diff itself, including when the builder's codex was skipped (today `review_brief` says "you read the diff yourself in codex's place"). Its only findings are gates: red checks, conflicts and dropped lines. The dropped-lines finding is still logged with `--reviewer conductor`. A test pins that the brief has no own-read sentence.
- No doc line says the review agent runs codex (check with a grep in the PR body, not in a test).
