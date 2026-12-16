---
kind: code
status: blocked
epic: port-board-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/bound_env.go, cmd/swarm/bound_env_test.go, scripts/test-map.tsv:cmd/swarm/bound_env row]
estimate_lines: 70
easy: true
---

# One Go helper reads a SWARM_*_WAIT as within reads its seconds

Needs no story. No Go reads a SWARM_*_WAIT yet (cmd/swarm/wait_env.go, which wait-agent-switch plans, reads the wait command's own settings, not this rule), and board-pr-switch, pull-switch and init-switch each need one; the board's other *_WAIT ports need it too. iface.Repo.Run refuses a Bound that is not positive (internal/iface/iface.go:106-108), so passing 0 through would fail every git call. New cmd/swarm/bound_env.go: boundEnv(name, default) gives the default when the variable is unset or empty, and otherwise its value as within reads its seconds (bin/lib/merge.sh:3085): perl's numeric reading of the text (leading blanks skipped, the leading number taken, a non-number 0), a value below 1 being 1 s, fractions kept. Wiring only: the frame's environment, no file. No caller yet.

**Done when:**
- (1) go test ./cmd/swarm/ -run BoundEnv passes with each want recorded from perl -e 'my $t = shift; $t = 1 if $t < 1; print $t' on '0', '0.5', '1.5', '60', '2x', 'x', '-3', '1e1' and ' 4', and the default for unset and for ''. (2) On a worktree copy without .git, FAIL lines with the floor dropped and with fractions cut to whole seconds; the PR quotes them. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass.
