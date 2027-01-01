---
kind: code
status: blocked
epic: gh-api-switch
depends_on: [gh-api-setting, gh-rest-forms]
needs: gh-api-setting (the form rule), gh-rest-forms (the list-row field map)
touches: [internal/ghrest/openprs.go, internal/ghrest/openprs_test.go, "internal/prqueue/repos.go:OpenStoryPRs", "cmd/swarm/stalls.go:openPRs and spent", "cmd/swarm/next_queued.go:prs and nextQueuedList", "internal/next/report.go:Unlisted", "internal/stalls/read.go:Spent", "docs/reference-lead.md:the PR reads' stop on a spent budget", "cmd/swarm/lead_bases.go:leadBasesRepoReads", "cmd/swarm/next.go:the Unlisted deps"]
estimate_lines: 300
easy: false
---

# next, status and wait --lead list open PRs by REST, with checks and mergeable

Needs from gh-api-setting: ghrate's rule for which form to use. Needs from gh-rest-forms: its field map for a list row.

Four lists need more than one REST call, so the shim cannot do them: internal/prqueue/repos.go:145 (wait --lead's heads pass), cmd/swarm/stalls.go:366 (with --ready), cmd/swarm/next_queued.go:272 and internal/next/report.go:282.

- One helper in internal/ghrest gives the JSON `gh pr list` gives. It reads the open list, then for each PR whose branch starts with the prefix asked for: `pulls/<n>` for mergeable, and the head's check-runs and status for `statusCheckRollup`. It reads only what the caller asked for. Every call is conditional on .swarm/gh-etag, as watch's are (cmd/swarm/gh_env.go:33), so an unchanged PR costs nothing.
- Read every page of the open list, 100 rows each, before the branch and author filters, up to the caller's limit (1,000). A page that fails fails the list. Never give a part of it as the whole.
- Read a PR's checks and statuses by the head SHA the list row gave. When `pulls/<n>` names another head, the PR moved between the calls: read it again once, then fail the list. A row's head, checks and mergeable are always one commit's, cached replies too.
- A check run becomes a `CheckRun` with upper-case status and conclusion, a status a `StatusContext` with upper-case state. Over 100 of either on a head, by `total_count` or a next page, or any read that fails, fails the whole list. Never give a PR fewer checks than it has: green comes from this list.
- prqueue and stalls use the helper when the rule says REST, or when a rate limit refuses gh's list, and parse its answer with the code they have.
- next_queued: by REST, list first through the report cache, then read mergeable only for the PRs it is about to name.
- next/report: `--author @me` is `gh api user` for the login, then the open list kept by author.
- stalls.Spent (internal/stalls/read.go:183) stops stalls and the lead's drive from reading PRs when either budget is spent. Stop only when both are.
- Docs: docs/reference-lead.md:1719.

**Done when:**

- A test for each of the four reads: the same rows from a GraphQL stub and a REST stub, over an open green PR, one with a red status and no red run, one with a run in progress, a conflicting one, one whose mergeable is null, and a fork's story/ PR. Read check runs but not statuses and it goes red.
- A head with 101 check runs fails the list, and wait --lead prints no `merge:` or `unmerged:` line from it. Drop the page check and it goes red.
- A test: gh-rate says GraphQL is spent, and next's `queued:` and `unlisted:` lines, stalls --ready and one heads pass come out as with a full budget, with no `not checked`, no `gh cannot list` and no GraphQL list call from the four sites. Put any one site back on `gh pr list` and it goes red.
- stalls.Spent: either budget spent alone gives no reason, and both give one with the sooner reset. Restore the old rule and it goes red.
- A test with 101 open PRs and the story's PR on page two finds it, and a page two that fails fails the list. Read one page and it goes red.
- A test where a push lands between the list and the detail read, from red to green and from green to red: no row carries one head with the other's checks. Read checks by branch and it goes red.
