---
kind: code
status: blocked
epic: gh-api-switch
depends_on: [gh-shim-rest, gh-rest-open-prs, lead-threads-unread, reconcile-single-reads, gh-switch-notice]
needs: gh-shim-rest and gh-rest-open-prs (the reads that follow gh_api), lead-threads-unread (the quiet heads pass), reconcile-single-reads (reconcile without its batch), gh-switch-notice (the line that says a budget is spent)
touches: [bin/settings/355-gh_api, "internal/config/testdata/golden/no-file:gh_api", cmd/swarm/graphql_spent_test.go, "docs/reference-models.md:The swarm's GitHub reads", "docs/reference-models.md:Settings gh_api", "docs/running.md:API rate limit exceeded", "README.md:Levers", "AGENTS.md:Levers", "AGENTS.md:When something goes wrong"]
estimate_lines: 240
easy: false
---

# gh_api is auto by default, and the docs say what is read how

Needs from gh-shim-rest and gh-rest-open-prs: the reads that follow `gh_api`. Needs from lead-threads-unread: a heads pass that stays quiet for threads it could not read. Needs from reconcile-single-reads: a reconcile that goes on without its batch. Until all four are in, `auto` would move the three loops alone.

- Turn the default in bin/settings/355-gh_api from `graphql` to `auto`, with its golden line and its word in the Settings item. The user agreed this on 2026-12-31.
- One end-to-end test, TestGraphQLSpent in cmd/swarm: a stub gh behind the real shim refuses every call that spends GraphQL, `pr merge` and `pr ready` among them, with gh's own rate-limit error until its reset a few seconds ahead. Its `api rate_limit` shows GraphQL with room, as GitHub's did on 2026-12-31. It answers REST from fixtures.
- Rewrite docs/reference-models.md § The swarm's GitHub reads: which reads follow `gh_api`, which wait, and which stay GraphQL and why. Drop the threshold and the `gh_api: dropped` line. Run the grep there again for the site list.
- Name each read that stays GraphQL, with its reason: `pr checks` (2 sites), a `pr view` by branch name, `pr list --head` with a state other than open, a list at 100 rows through the shim, the release gate's search for merged PRs (next's `release-held:` line can then say it was not checked), and the reads of outcomes, flow's report and optimise, which refuse to run while either budget is under half.
- One lever line each in README.md and AGENTS.md § Speed. Bring the "API rate limit exceeded" entries of AGENTS.md and docs/running.md in line.
- The PR body says `Fixes #3319`.

**Done when:**

- TestGraphQLSpent: next, status, one wait --lead heads pass, one drive tick with its reconcile (a ready story with a worktree and no `prs:` entry is on its board), and wait-pr finish before the reset. `_review-threads`, `_pr-ready` and a merge on a base with no queue end at once with the `rate limited:` line, and each succeeds when run again after `wait-github`. Apart from that line's commands, none prints `gh cannot read` or `gh cannot list`, and none exits as failed.
- Break each of these in turn and TestGraphQLSpent goes red: the shim's REST form, the open-PR helper, reconcile's single reads, the `rate limited:` line, the quiet heads pass.
- With no config line `swarm.sh config gh_api` prints `auto`, and TestDefaultsMatchGolden holds it.
- TestDocsTextNamesWhatExists and TestDocsTextLineCap pass, and no doc still says `gh_api` was dropped.
- The PR body says `Fixes #3319`.
