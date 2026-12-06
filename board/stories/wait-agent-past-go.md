---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/waitagent/past.go, internal/waitagent/past_test.go]
estimate_lines: 200
easy: false
---

# Go that nothing runs yet: wait --past's refusals and the push it waits for

Needs nothing: the repo dir and worktree_for come in as funcs, which wait-agent-switch fills (base-port's RepoDir, next-epic-reads-go's WorktreeFor); git runs through iface.Repo and gh through iface.CodeHost (on main), each under the bound it is given (wait-agent-call-bounds' WAIT_GIT_SECONDS; PAST_GH_WAIT as today). internal/waitagent/past.go, rule for rule (bin/lib/lifecycle.sh past_target, bin/lib/agents.sh past_pushed): Target (each refusal naming `wait [--stall] --past <sha> <slug>`: a sha that is not 40 hex, a conductor, a review agent by its agents.tsv role, no story file, a bad repo, no worktree, no origin; then the worktree, branch story/<slug>, origin and sha) and Pushed (HEAD another 40-hex commit, the worktree clean, gh asked only then for the PR's headRefOid, within PAST_GH_WAIT (30 s) or what is left to the deadline but never under PAST_GH_MIN (5 s), and HEAD and the clean tree read again after gh answers). This file holds no package comment and prefixes its test doubles with past.

**Done when:**
- (1) Go tests over fakes from the bash's recorded outputs: each refusal's text; HEAD unmoved (no gh call); a dirty tree (no gh call); a PR head behind; pushed; a commit made while gh answered; gh's bound at 40 s left, at 12 s and at 1 s. (2) On a worktree copy without .git, a test goes red with the second HEAD read dropped, with gh asked on a dirty tree, and with PAST_GH_MIN not applied; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
