---
kind: docs
status: blocked
epic: after-ports-gh-api
depends_on: [stage3-exit]
needs: "stage3-exit: the last port patch is cut and stage 3 has exited, so nothing in this epic merges before it (HLD:483)"
touches: ["docs/reference-models.md:the swarm's GitHub reads"]
estimate_lines: 150
easy: false
---

# Weigh gh_api against conditional REST reads, and list each read's REST form

Needs stage3-exit: this story readies only after the last port patch is cut and stage 3 has exited (HLD:483). That is why it depends on it.

Settles HLD open question 5 (HLD:576, with the alternative at HLD:406) before anything else in this epic builds. Add `### The swarm's GitHub reads` at the end of docs/reference-models.md § Settings. It is a ###, so docs/reference.md:10's list of sections does not grow. It holds five parts.

(1) One item per Go read of the swarm's own that spends GraphQL, grouped by read. Each item gives the read's REST form (endpoint and field map), or `none` with the reason. A field-map example: GraphQL's `mergeCommit` is null before a merge, where REST's `merge_commit_sha` is the test merge.
- The sites come from one grep run at the PR's head. It covers `"api", "graphql"` and `"pr", "(view|list|status|checks)"`, `"repo", "view"` and `"issue"` calls in internal and cmd. It also covers the helper-routed GraphQL calls, such as `h.graphql`/`graphql(` in internal/merge/queue.go:94, stop.go:89 and queued.go:192. The section names the grep it ran, so the count can be read again.
- Reads with no REST form: the merge queue (internal/merge/queue.go, stop.go and queued.go, and internal/release/mergereads.go:64), review threads (internal/review/threads.go:46), internal/leadqueue/queuedrop.go:38, reviewDecision (internal/merge/direct.go:264) and `--search` (internal/release/nonfix.go:291, the search budget). A read with no REST form stays GraphQL under every value, so it gives one answer (HLD:458).
- Say where a REST form costs more calls: internal/reconcile/reads.go:205-290 batches 50 PRs in a query.
- Say which reads already have both forms: internal/watch/reads.go, internal/waitpr/checks.go, and merge's head read through internal/merge/poll.go:174-200.

(2) Each read still in bash, with the board story that ports it, or `no port planned`. Re-check the list at the PR's head, since the ports will have moved some of these: bin/lib/merge.sh:771-783, bin/lib/lifecycle.sh:457, bin/lib/gh_cache.py:60 and bin/lib/report.py:275. bin/lib/binary.sh:181 is REST already.

(3) The weighing: conditional REST reads against the setting. A 304 spends neither budget, GraphQL is never conditional (docs/reference-merging.md:1937), and the shim refuses -f fields and graphql paths. Cite the shim in the form it has at the PR's head: port-hooks' ghshim-* stories move bin/gh-shim/gh:121-182 into Go before this story readies. Give the numbers, each read once and named by the command that read it:
- GraphQL points an hour, by loop
- the share of conditional reads answered 304

Read them from one `swarm.sh flow --since <date>` run after `gh api rate_limit`, or from .swarm/gh-calls.tsv read once. No record holds how long GraphQL sat under 2%, so the section gives no such number.

(4) If the setting is kept, `auto`'s rule. It takes the bucket with the larger share of its limit left in .swarm/gh-rate, with a margin of at least 10 points before it switches, so that close shares do not flip the form from one poll to the next. watch's REST form costs a list plus a read per PR and head, which drains REST. Say how a tie counts, and a missing line, or one whose reset has passed. Today's 2% rule stays.

(5) Before reading the numbers, write the threshold the decision will rest on. An example: keep the setting only if the three poll loops spend more than a stated share of GraphQL points an hour. Then one decision line: `gh_api: kept` or `gh_api: dropped: <reason>`. If kept, also name the reads beyond the three poll loops worth a REST form, with the GraphQL points each would save. They become the child epic gh-api-decide asks about.

Changes no code.

**Done when:**
- The section names, by file:line, every non-test site the section's own grep prints at the PR's head, the helper-routed reads included. The PR quotes the grep, its count and the section's count, and the two counts match.
- Each read has a REST form or `none` with its reason. Each bash read names its port story's slug or `no port planned`.
- The section ends with one line, `gh_api: kept` or `gh_api: dropped: <reason>`. Each number names the command that read it, and the PR quotes that one run.
- Each REST form the section gives for the three poll loops, and for each read it says is worth one, was checked once against a real PR of this repo with a read-only `gh api` GET. The section quotes the field it compared.
- The decision line follows the threshold, written before the numbers, and names the figure it rests on.
- `auto`'s rule, if kept, states its margin.
- tests/doc_check_test.sh passes through scripts/select-tests.sh --run, and the PR says the humanizer pass ran over the section.
