---
kind: code
status: blocked
epic: hold-reasons
depends_on: [grants-held-lines]
needs: grants-held-lines: the held: line the sentence tells the agent to pass on.
touches: [bin/lib/build.sh:review_handoff, tests/review_agent_test.sh:the handoff on a pass - grants checks, docs/reference-review-before-closing.md:handoff paragraph - grants]
estimate_lines: 25
easy: true
---

# The review brief tells the agent to pass on grants' held: reason

Under merge = human, review_handoff's grants step (bin/lib/build.sh:1738) gains one sentence: when grants prints a `held:` line, the reply gives the operator that line, the reason the PR waits on their merge. Under merge = agent the brief runs no grants (:1735-1736) and merge's own held: line is the reason, so that brief is unchanged. A brief sentence lands in place (HLD:232). review-handoff-go (port-review-agent) ports this text into internal/brief/review_handoff.go byte for byte, and review-brief-switch then deletes the bash. A lead step adds this story to review-handoff-go's depends_on in a separate board PR, so the port records the text with the sentence in it. The PR names review-handoff-go. No diff fixture prints this brief. Docs: one sentence in docs/reference-review-before-closing.md's handoff paragraph (:127-130).

**Done when:**
- (1) tests/review_agent_test.sh, beside the grants checks (:1085-1089): the merge = human brief holds the sentence, and the merge = agent brief does not.
- (2) On a worktree copy without .git, removing the sentence from build.sh turns (1) red; the PR quotes the FAIL line.
