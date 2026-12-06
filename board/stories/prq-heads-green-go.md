---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [ci-gate-go-head, foundation-exit, port-next]
needs: ci-gate-go-head: internal/merge's head mode, called in-process.; the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [internal/prqueue/doc.go, internal/prqueue/heads.go, internal/prqueue/heads_test.go, internal/prqueue/testdata/heads/, scripts/test-map.tsv:internal/prqueue row]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: a PR's head, whether a PR's heads are green, and the held PRs' heads

Needs ci-gate-go-head: internal/merge's head mode, called in-process as the one copy. New rules package internal/prqueue with its doc.go (every file is the lead queue's PR lines; unexported names start with the file's stem). heads.go, rule for rule from bin/lib/lifecycle.sh:2982-3116: PRHead (gh pr view within the wait bash passes, LEAD_PRS_WAIT; a MERGED read appends `G <time> <url>` to LEAD_MERGES), HeadsGreen (0/1/2, the LEAD_GREEN cache unless fresh, the known-heads table, base and count checks, ci_gate head within the wait with 3 or a cut read unread never red, green heads to LEAD_GREEN.new, the red head it stopped at), HeldHeads (the hold URLs bash passes in, each head to LEAD_HELD as `<url> <head> <epoch>` with the pass's start second, written through a temp file). The wait is a parameter: bash keeps LEAD_PRS_WAIT's one default. gh through iface.CodeHost with context.WithTimeout; time through internal/clock. Every gh call has the same arguments, in the same order, as the bash makes it, since the differential run compares the calls (tests/diff_run.sh:126-129). Go testdata records the bash's outputs.

**Done when:**
- (1) Go tests with a fake CodeHost and store: a cached head, a fresh read, a red head, ci_gate 3 and a cut read as unread, a missing base or count, a URL that is not a PR, a MERGED read's G line, a held head that cannot be read left out, and the gh arguments of each read. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included; scripts/select-tests.sh --run passes.
