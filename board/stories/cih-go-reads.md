---
kind: code
status: blocked
epic: helpers-flow-queues
risk: high
port: true
depends_on: [go-report-gh, go-gh-cache-records, go-gh-cache-files, helpers-shared-base, helpers-shared-sections]
needs: go-report-gh (helpers-shared-report, open PR https://github.com/ashourixyz/swarm-dev/pull/1227): report.GH, its Call, Error and Limit. go-gh-cache-records (helpers-shared-gh-cache, open PR https://github.com/ashourixyz/swarm-dev/pull/1249): Cached, Pull, Commits, Forget, AsOf and Closed. go-gh-cache-files (helpers-shared-gh-cache, open PR https://github.com/ashourixyz/swarm-dev/pull/1242): the cache root. iface.CodeHost's Run (ci-gate-go-gh, https://github.com/ashourixyz/swarm-dev/pull/1221), report.Control and PRKey are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/cihealth/reads.go, internal/cihealth/reads_test.go, internal/cihealth/testdata/reads.json]
estimate_lines: 600
easy: false
---

# Go that nothing runs yet: ci_health's PR reads, attempts, tally and gh cap

Needs GH from go-report-gh, the record helpers from go-gh-cache-records and the root from go-gh-cache-files; CodeHost is on main. New rules package internal/cihealth, with its package comment in reads.go, as bin/lib/flow_ci_health.py:7-31,39-120,206-209 has it, rule for rule:
- RED, GH_SECONDS 10, FLAKY_CALLS 100, LOG_SECONDS 60, RELIST_DAYS 3, RUN_DAYS 90, FAILED, RUN_FIELDS and GITHUB, and one value for a run's state: the GH, the WHY map and the flaky call count;
- Drop (report.Control cut); HeadRuns (pull, branch, commits, the runs on the PR's commits, cached once the PR is closed and every run completed, then forget) and PRRuns, each read once per PR;
- Conclusions (an earlier attempt cached once it has ended), Attempts and Tally;
- Stop and Capped: at most FLAKY_CALLS gh calls, and none once gh's hourly limit is spent, the error saying which; CachedRun.
Capped and Stop guard the gh login's hourly limit, which the lead and every agent share (the epic's L2), so this story is risk: high: the PR lists each path that makes a gh call and shows the cap and the spent limit stopping it. Every unexported package-level name reads.go adds starts with reads, since window, time and flaky are built beside it. flow_ci_health.py's functions sit under its __main__ guard, so they can be called alone. A Go test drives a fake CodeHost with scripted gh answers over a temp cache, each want recorded once from those functions over the same answers into internal/cihealth/testdata/reads.json, so it starts no python3; the PR shows the run. Cases: a PR with no branch, one with no commits, no runs listed, a run still in progress, a rerun's earlier attempt, an attempt gh cannot read, red then green on one sha, workflow and event, red on push and green on pull_request, the cap reached, the limit spent mid-run.

From its review: Keep the one story. Splitting out the cap makes cih-switch -> cih-go-time -> cih-go-reads -> cap 4 deep. Instead, raise the estimate to about 600 and say in the plan why it cannot split, and close the gaps in scope and done_when. (1) Capped returns (any, error) with Stop as a typed error. Conclusions takes its reader as func(args ...string) (any, error): health passes GH and flaky passes Capped. The fetch closure keeps the Stop, and Conclusions returns it after Cached, so a Stop never reads as unreadable. (2) Each case's want records the ordered gh call log and the cache tree after, not just the return values. A second pass over the warm cache records its calls: none for a closed PR whose runs have all completed. (3) Add cases: one PR read twice, a failed one too, with its calls made once. The cap at exactly FLAKY_CALLS. The limit spent by Capped's own call. Conclusions through Capped stopping at the cap. A run with no attempt. A non-ASCII digit in a PR URL. (4) Add mutations: the memo removed, the attempts key spelled wrong, the attempt's done predicate never true, Conclusions given GH in place of Capped, and Capped's post-call limit check removed. (5) Spell \d, \s and \S in GITHUB and FAILED as internal/report/gh.go:28-31 does. (6) Name each site where Python raises, and the error it returns with str(e)'s text, for cih-switch's in.Fail. (7) Say 'the PR shows the python3 run that recorded reads.json', as recurring-go-rules does. Fix the needs line: go-report-gh is merged (https://github.com/ashourixyz/swarm-dev/pull/1227).

It stays one story of about 600 lines: splitting the cap out would make the chain cih-switch, cih-go-time, cih-go-reads, cap 4 deep.

**Done when:**
- (1) The Go test passes. (2) On a worktree copy without .git it goes red when Tally pairs a flake across two events, when Capped calls gh once the limit is spent, when Capped lets a call through past FLAKY_CALLS, and when HeadRuns caches an open PR's runs. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
- Every fix its review names in the scope is covered by a case that goes red when that fix is removed.
