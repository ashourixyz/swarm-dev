---
kind: lead
status: blocked
epic: hold-reasons
depends_on: [grants-state-file-prs, grants-held-lines]
needs: grants-state-file-prs: the trace's result. grants-held-lines: the held: line the comment quotes.
touches: [board/stories/hold-reasons-issue-2041.md]
---

# Lead: tell issue 2041 what the trace found

Once grants-state-file-prs merges or is closed impossible, and grants-held-lines merges, comment on https://github.com/ashourixyz/swarm-dev/issues/2041. The comment is public. Lead: fill in the placeholders, check each claim against main, run the humanizer skill over the text, and show it to the user. **You:** read the comment and say go, or change it, before the lead posts it. It corrects two earlier comments on the thread. The one of 2026-12-13 13:45 UTC promised a `story/<slug>` fallback for v0.48. The one of 13:49 promised a test for 'a PR that touches .github/ or AGENTS.md' and gave the example `held: touches .github/workflows/charts.yml (protected)`. AGENTS.md is no protected path (docs/reference-merging.md:134-136), and grants uses merge's words, not that example. The text, when the trace passed:

Here is what we found, with two corrections to my earlier comments.

- The two PRs printed `none` because both change files under `.github/`, which only the user merges. `AGENTS.md` is not one of those paths, so I was wrong to name it: only `.github/` held them.
- The third PR listed `merge` because `swarm.sh review` keeps a story's `prs:` in the board's state folder, `.swarm/board-state/`, not in the story file. `grants` reads it from there, which is why none of the three story files had a `prs:` line. A test now checks this on a board outside a git repo: <test case name>, in <grants-state-file-prs PR URL>.
- So we did not add the `story/<slug>` branch fallback I said was planned. It isn't needed, and it would let any PR from a branch with that name take the story's grant.
- `grants <PR URL>` now prints a `held:` line saying why, in place of `none` (<grants-held-lines PR URL>). For PR 1 it prints `<the exact held: line for a PR whose first protected file is .github/actions/setup-helm/action.yml>`. That is the wording `swarm.sh merge` uses, not the `(protected)` form I gave before. It ships in <the release that carries it>.

When the trace failed, the second and third points become:

- The third PR listed `merge` some other way, which we have not found yet. A test of a board outside a git repo, with `prs:` only in the state folder, did not pass: <what grants printed>.
- So the `story/<slug>` branch fallback is planned as its own change, and it needs a go first, since it would let any PR from a branch with that name take the story's grant: <its board PR URL>.

**Done when:**
- Issue 2041 has the comment the user agreed to. It names the trace's test and its PR URL, the fallback decision and the grants-held-lines PR URL, and makes both corrections: AGENTS.md is not protected, and the held: line uses merge's wording, not `(protected)`.
