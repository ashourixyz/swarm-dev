---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [agent-field-go, base-port, review-rules-go, red-scan-reads-go, ci-gate-go-head, readers-exit, port-story]
needs: agent-field-go: agentnames.Field. base-port: the base. review-rules-go: dropped_lines_cmd's text. red-scan-reads-go: the base-merged read. ci-gate-go-head: internal/merge's exported head mode.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/reviewagent/doc.go, internal/reviewagent/athead.go, internal/reviewagent/athead_test.go, internal/reviewagent/next.go, internal/reviewagent/next_test.go, internal/reviewagent/recheck.go, internal/reviewagent/recheck_test.go, scripts/test-map.tsv:internal/reviewagent row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: the worktree and pane checks, review-agent --next and --recheck

Needs agent-field-go's agentnames.Field, base-port's base, review-rules-go's dropped_lines_cmd text, red-scan-reads-go's base-merged read and ci-gate-go-head's head mode (internal/merge is protected: called through its exported function, never edited). Go that nothing runs: Rounds, Pass, Named, Hunks, Handled, RoundLine and the CI read come in as functions, which review-agent-go fills. internal/reviewagent, whose doc.go and scripts/test-map.tsv row this story owns: AtHead (review_at_head and review_words, bin/lib/build.sh:962-995: the repo, worktree and PR head, the base-merged refusal on a start, the dirty-worktree refusal, each mode's words), OwnPane (:1000-1014), Moved (:1019-1027), Next (review_next, :1046-1093: every refusal, the followed head, .prev and .head, the three lines it prints) and Recheck (review_recheck, :1112-1163: the argument checks, the old head, the round file's pass, Named, Hunks, `gh pr view --json baseRefName,changedFiles` and the CI read each within RECHECK_CI_SECONDS or SWARM_RECHECK_CI_SECONDS, exits 0, 1, 2 and other, and the findings file and .head it writes). gh and git go through iface.CodeHost and iface.Repo, each under a context.WithTimeout made where it starts; review_at_head's and review_moved's gh reads get the bound they lack today (P5). Go tests through fakes against the bash's recorded runs.

**Done when:**
- (1) Go tests through fakes: AtHead in each mode at the head, behind it, on a base-merged head and dirty; Next for round 2, a followed head, a head back at the recorded one, and each refusal; Recheck for a pass and each refusal and CI exit. Each text and file is as the bash's recorded run gives it. (2) On a worktree copy without .git they go red with the base-merged refusal given to --next, a followed head counted as a new round, and Recheck writing the findings file on a red head; the PR quotes the FAIL lines. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- It keeps review-base-merge-pull's behaviour (issue 2037, https://github.com/ashourixyz/swarm-dev/pull/2135) and base-merge-pull-head's (issue 2205, https://github.com/ashourixyz/swarm-dev/pull/2210): AtHead fast-forwards a clean worktree to the PR's head when every new commit on the head's first-parent line is a merge, then goes on, and `--next` runs before any nudge after `base merge unchecked:`. Those stories' tests pass unchanged against the port.
