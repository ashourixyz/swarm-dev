---
kind: code
status: blocked
epic: reliability
depends_on: [review-wait-spans, review-wait-evidence]
needs: review-wait-spans: the review_wait_spans column and the exported allocator. review-wait-evidence: internal/reviewwait's stretches and their order.
touches: [internal/sections/flow_review_wait.go, internal/sections/flow_review_wait_test.go, bin/sections/flow/review_wait, tests/diff_fixtures_flow_review_wait.sh, scripts/test-map.tsv:internal/sections flow row, scripts/allow/stage-3/review-wait-section.md, docs/reference-logs.md:§ Flow and features review_wait section paragraph, docs/reference-logs.md:§ Commands flow list review_wait item, internal/ghcache/records.go:keepCommits]
estimate_lines: 220
easy: false
---

# flow's review_wait section splits review wait into its causes and names the largest

Needs from review-wait-spans: the review_wait_spans column and the exported allocator; from review-wait-evidence: internal/reviewwait's stretches and cause order. A new flow section `review_wait`: internal/sections/flow_review_wait.go, registered with Register(FlowRunner, ...), and an empty marker bin/sections/flow/review_wait. Over the PRs time_in_state counts (each PR once, by its build that started first, dated in the window: internal/sections/flow_time_in_state.go), it cuts each PR's review_wait_spans by internal/reviewwait's stretches with the exported allocator, in the cause order review-wait-evidence gives. It reads events.tsv through the Store, as flow_panes and flow_review_loops do. It reads merges of main and their commit times only through ghcache's Commits, as merge_ins does (internal/sections/flow_merge_ins.go:201-240), and only for PRs whose main_merges is above 0. So with the cache warm it makes no gh call of its own, and a PR whose commits cannot be read puts those minutes in a `merge-ins unread` remainder. It prints one TSV row per epic and `all`, each with each part's minutes and share of review wait (stacked, merges, stopped, rounds) and each named remainder (quiet, not logged, merge-ins unread, other). It ends with one line naming the largest part and its share. A zero says what it means: none logged, or not measured for PRs before stops were logged (rules.md). Add tests/diff_fixtures_flow_review_wait.sh, and name the new heading's lines in scripts/allow/stage-3/review-wait-section.md, since every flow fixture prints all sections. In docs/reference-logs.md add a list item at its sorted place in the flow list and a paragraph near time_in_state's; never lengthen the one-sentence section list (:365-366). If you run it on the real repo, run it once after `gh api rate_limit`, with --since today, and say so in the PR (AGENTS.md:396-402).

Codex on the plan PR: `ghcache.Commits` keeps only `sha` and `commit.message` (`keepCommits`, internal/ghcache/records.go), even on a cache miss, so the merge-in times this section needs are not in its one permitted source. Keep the commit's committer date in `keepCommits` too. A cached entry written before this has no date: read it as unknown and count that PR under the section's unknown line, never as zero minutes.

**Done when:**
- A Go test over outcomes rows: each row's parts and remainders sum to that row's review_wait_min, and the all row's total equals time_in_state's review wait over the same rows; it goes red when one part is left out of the sum.
- Two causes covering one minute give it to the cause the order puts first, and the test pins that order.
- The last line names the part with the most minutes, and a tie is broken in the fixed order the test pins.
- A part with no minutes prints what its zero means, and a window of PRs all before v0.30.1 shows stopped as not measured, not 0.
- With ghcache holding every PR's commits, the section makes no gh call (the stub logs none), and a PR whose commits gh cannot give shows its minutes as merge-ins unread.
- tests/diff_fixtures_flow_review_wait.sh runs, and the section shows under `## review_wait` in `swarm.sh flow`, with its marker present.
- docs/reference-logs.md lists the section as its own list item and describes its columns, and tests/doc_check_test.sh passes.
- A Go test reads a merged PR's commits through `ghcache.Commits`, a fresh miss and an old date-free cache entry: the fresh one gives the merge-in time, the old one counts as unknown; with `keepCommits` back to sha and message, the fresh case goes red.
