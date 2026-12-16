---
kind: code
status: blocked
epic: port-wait-pr
risk: high
port: true
depends_on: [ci-gate-switch, readers-exit, merge-rate-limit-wait, workflow-file-cache]
needs: ci-gate-switch: every mode on main and its cmd/swarm callers, which this threads Context and Getenv through.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/cigate.go:Deps, internal/merge/gh.go:transient, internal/merge/gh.go:Run sites, internal/merge/pollcache_lock.go:newPollOn, internal/merge/pollcache_lock.go:pollThrough, internal/merge/pollcache.go:newPollCache, internal/merge/pollcache_lock_test.go:context cases, internal/merge/cigate_test.go:Getenv case, internal/merge/cigate.go:CIGate]
estimate_lines: 250
easy: false
---

# internal/merge takes a parent context and its environment from Deps, and exports its transient pattern

Needs every mode of internal/merge on main, as ci-gate-switch leaves it. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. risk high: internal/merge is protected, so the user merges it. Plumbing only; no rule changes. (1) Deps gains Context; nil means context.Background. Every CodeHost.Run in internal/merge derives its context from it, and so does pollThrough's wait on a held cache lock (internal/merge/pollcache_lock.go:86-92). So a caller's deadline or stop ends the whole call, cache-lock waits and paginated and expected-workflow reads included. The PR lists each Run site. (2) newPollOn and newPollCache read SWARM_POLL_CACHE, SWARM_POLL_CACHE_SECONDS and the age-note path through Deps.Getenv, not os.Getenv (pollcache_lock.go:55, pollcache.go:48). cmd/swarm's callers pass os.Getenv, so the CLI behaves as before. (3) The transient pattern (internal/merge/gh.go) is exported as merge.Transient, unchanged, so wait-pr's loop holds no second copy.

Re-read note (gh-budget, https://github.com/ashourixyz/swarm-dev/pull/2049): that epic adds two Run sites in internal/merge that Deps.Context must reach: queued_rate.go's `gh api rate_limit` read (merge-rate-limit-wait) and wfcache.go's wrapper (workflow-file-cache). workflow-file-cache installs its wrapper in CIGate beside newPollOn's call, so this story's touches name cigate.go:CIGate too.

**Done when:**
- Go tests: with the cache lock held and maxAge 10, a call whose Context ends in 1 s returns within 2 s as cut and makes no read after; a Getenv overlay, with nothing in the process environment, turns the cache on and names the age note; merge.Transient passes TestTransientMatchesAsPythonDoes.
- Every existing internal/merge test and tests/ci_gate_cases_test.sh pass unchanged.
- The new tests go red on a worktree copy without .git with the lock wait ignoring the context, and with os.Getenv read in place of Deps.Getenv; the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
