---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [bin/lib/lifecycle.sh:the --past form's conductor check, internal/waitagent/past.go:the conductor check]
estimate_lines: 40
easy: false
---

# `swarm.sh wait --stall --past` takes a builder whose story slug starts with `conduct-`

`swarm.sh wait --stall --past <sha> <slug>` refuses every name that starts with `conduct-` as a conductor's: `waits on a builder, not the conductor <name>`.
A story may have such a slug, and then its builder has that name.
Two do today, conduct-merge-rules-go (#2460) and conduct-stop-rules-go (#2461).
Each one's review agent runs this wait on its builder after it sends findings, is refused, and stops with no review passed, every time it is started again.

The check is in bin/lib/lifecycle.sh (the `--past` form) and in internal/waitagent/past.go, its Go twin.
Tell a builder from a conductor by the role on the name's newest `.swarm/agents.tsv` line, as past.go does already for a `review-*` slug, and not by the name alone.
A name with no line there keeps today's refusal.

The bash half is a fix to code not ported yet, under AGENTS.md's exception for a bug that breaks the swarm's own loop.

**Done when:**
- `wait --stall --past <sha> conduct-x` waits on the builder of a story named conduct-x, and still refuses a conductor named conduct-x, with the same message. A test has each case for the bash and for the Go.
- With the fix reverted in a worktree copy without .git, the builder case goes red, and the PR quotes the FAIL line.
- gofmt -l . prints nothing; go vet ./..., go test ./..., shellcheck and scripts/select-tests.sh --run pass.
