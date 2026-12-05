---
kind: code
status: ready
fix: true
touches: [bin/lib/board.sh:story_prs, bin/lib/merge.sh:review, docs/reference-merging.md:review, tests/review_test.sh]
estimate_lines: 150
easy: false
---

# A PR recorded under a repo's old owner counts as the same PR as under its new one

The repo moved from redscaresu/swarm-dev to ashourixyz/swarm-dev on 2026-12-04. A story PR opened before the move is recorded in .swarm/events.tsv under the old owner, and builders and conductors now record it under the new one too. `swarm.sh review <slug>` then counts two PRs for the story and refuses: "go-gh-cache-files also has https://github.com/redscaresu/swarm-dev/pull/1242, which this review did not cover". It held https://github.com/ashourixyz/swarm-dev/pull/1242 twice on 2026-12-05, and a review agent's retry with both URLs was blocked by the permission check. The board's prs: lines were rewritten (https://github.com/ashourixyz/swarm-dev/pull/1269), but events.tsv is append-only and keeps the old address.

Where the swarm gathers a story's PRs, treat two URLs as one PR when they name the same repo name and PR number and one owner is the origin's current owner while the other is a former owner GitHub redirects to it (resolve once per run with `gh repo view <old-owner>/<repo> --json nameWithOwner`, cached). Keep the current owner's URL. Two different repos, or two PR numbers, stay two PRs.

**Done when:**
- A fixture story whose events record https://github.com/old/x/pull/7 and https://github.com/new/x/pull/7, with a gh stub that resolves old/x to new/x, has one PR: `swarm.sh review <slug> --head <sha> https://github.com/new/x/pull/7` succeeds.
- The same fixture with a stub that does not resolve old/x to new/x still counts two PRs and refuses, as today.
- Two different PR numbers under the same owner stay two PRs.
- Each case is in tests/review_test.sh and fails when its part of the fix is removed.
