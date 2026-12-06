---
kind: code
status: ready
fix: true
touches: [bin/lib/build.sh:codex review, tests/codex_test.sh:network prompt]
estimate_lines: 140
easy: false
---

# codex never stops on a prompt to fetch from the internet, and a review that did not run says so

A user of another swarm saw codex review agents stop on prompts to fetch from the internet, so their plans went ahead without codex's review. A user of another swarm reported this on 2026-12-06. The user asked to ship it in the next release.

Run codex's reviews read-only with network access off and no approval prompts, so it cannot stop to ask. Check the codex CLI's own flags; do not guess them. When a codex run ends without a review (a prompt, a timeout, a refusal), `swarm.sh codex-review` prints `codex did not review: <why>` and exits non-zero, never a clean pass. Plans and builders then treat it as a review not done, as they treat codex being unavailable today.

**Done when:**
- With a stand-in codex that asks for network approval, codex-review prints `codex did not review:` and exits non-zero. This is in tests/codex_test.sh.
- The codex call passes the flags that turn network off and skip approvals, in a stand-in test that records its arguments.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
