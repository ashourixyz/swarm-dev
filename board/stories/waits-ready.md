---
kind: code
status: blocked
epic: waits-list
depends_on: [waits-command]
needs: waits-command (the function that builds the rows, and its deadline)
touches: [cmd/swarm/waits_ready.go, cmd/swarm/waits_ready_test.go, "cmd/swarm/waits.go:the PR rows", "cmd/swarm/waits_test.go:the no-gh and same-rows tests", bin/readonly/waits, "docs/reference-building.md:the ready check in waits", "commands/swarm.md:More rules for the lead"]
estimate_lines: 300
easy: false
---

# swarm.sh waits calls a PR ready only when swarm.sh ready does

Needs from waits-command: the function that builds the rows, whose PR rows say `(ready: not checked)`.

- In `swarm.sh waits`, each PR on the list goes through readyReads and review.ReadyAnswer as they are (cmd/swarm/ready.go:67, internal/review/readyanswer.go:61). Copy none of the rules and change none of ready's output. status stays as it is.
- A ready PR's row ends `ready: <sha7>`. Any other starts `not ready:`, keeps its hold tag, and gives ready's reasons. A failed or cut read is `not checked: <what>`, never ready and never missing.
- A merged or closed PR is dropped, before reconcile has run. Take its state from the head read ReadyAnswer makes, not from its text.
- A row that has only a branch gets its PR by one `gh pr view <branch> --repo <owner/repo>`, the repo taken from the listed project's own origin and never from the folder the command runs in or GH_REPO. Check that the PR's head branch is that one. Then the same check. With no PR found it stays, as not checked.
- Read up to 5 PRs at once under the command's one deadline. The thread and repo reads start from context.Background() (internal/review/threads.go:239, cmd/swarm/lead_pr.go:79), so pass a host that ends each run at the deadline. Do not edit threads.go: lead-threads-unread has it.
- Give each PR its own output buffers, since ready sends a green head's note to stderr (ready.go:80), and print each distinct stderr line once.
- Reads: 3 GraphQL calls a PR (the PR, its checks, its first page of threads), so 30 a run with 10 PRs and 360 an hour at one run every 5 minutes, in the default gh_api form. In docs/reference-building.md state that number, what it assumes (one page of threads, a URL on the row), what each more page and each branch lookup adds, and the REST reads of a green head's workflow files (internal/merge/expected.go:361). Never cut the thread pages to meet it. Run it once on a real PR and put the calls it logged in the PR body, GraphQL and REST apart.
- Docs: the ready check in docs/reference-building.md, and one rule in commands/swarm.md: to tell the user what waits, run `swarm.sh waits`.
- ready's reads keep their caches (.swarm/gh-etag, the rate backoff, the workflow cache), so say that in bin/readonly/waits as bin/readonly/ready does. Where .swarm cannot be written, as for a codex reviewer, the command still prints its rows, as not checked, and makes no file.

**Done when:**

- A test through the command: a PR with an open review thread, and one whose builder was told findings with no review finished since, are each `not ready` with that reason, and a clean one is `ready`. Skip the check and all three go red.
- A test: a merged PR and a closed one whose stories are still in review have no row. Print ready's text for them and it goes red.
- TestWaitsReads: 10 PRs in review through the stub gh make exactly 30 GraphQL calls, and the REST calls the docs state, on a first and a second run. Times 12 it must equal the number in docs/reference-building.md. Add one read a PR, or change the number, and it goes red.
- A test with one thread read that sleeps past the deadline: the command ends in time, that PR is `not checked` and the others keep their answers. Drop the host's deadline and it goes red.
- A test under -race with 10 PRs gives the same rows in board order each time, and one line when GraphQL is nearly spent.
- The merge-gate fixture's check that status calls no gh still passes.
- A test with two repos that each have a PR on the same branch name, one merged and one open: run from the merged one's folder for the other project, the open PR keeps its row and its own answer. Drop `--repo` and it goes red.
- A test with a PR of three thread pages makes two more calls than one with a single page, and an open thread on the last page still makes it not ready.
- A test with .swarm read-only and a gh that fails prints each PR as not checked and leaves no new file in the project or HOME.
