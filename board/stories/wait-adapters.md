---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [panes-runner-methods, lead-session-go, handover-store-methods, store-session-reads, gh-host-in, readers-exit]
needs: panes-runner-methods and lead-session-go: iface.AgentRunner and the herdr adapter's files, the part Sleep and ClaudeAgents join. handover-store-methods and store-session-reads: iface.Store, the part Mkdir joins. gh-host-in: gh.Host's Dir field, beside which Env goes.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/iface.go:AgentRunner, internal/iface/iface.go:Store, internal/adapter/herdr/sleep.go, internal/adapter/herdr/sleep_test.go, internal/adapter/herdr/claude.go, internal/adapter/herdr/claude_test.go, internal/adapter/store/store.go:Mkdir, internal/adapter/store/store_test.go:Mkdir cases, internal/adapter/gh/gh.go:Host, internal/adapter/gh/gh_test.go:Env cases, cmd/swarm/gh_env.go, cmd/swarm/gh_env_test.go, docs/port/swarm-names.tsv:SWARM_GH_ETAG row, docs/port/swarm-names.tsv:SWARM_GH_RATE row, docs/port/swarm-names.tsv:SWARM_POLL_CACHE rows, scripts/test-map.tsv:cmd/swarm/gh_env row]
estimate_lines: 260
easy: false
---

# The adapters give wait-pr and watch a pause that runs sleep, a one-folder mkdir, a gh run with added variables and Claude's agent list

Needs AgentRunner as panes-runner-methods and lead-session-go leave it, Store as handover-store-methods and store-session-reads leave it, and gh.Host's Dir from gh-host-in: each edits the same part. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. Go that nothing runs. (1) AgentRunner.Sleep(ctx, arg) runs the sleep program found on PATH with arg as given (`20`, `0.600`), in internal/adapter/herdr/sleep.go. tests/wait_pr_test.sh, watch_cache_test.sh, gh_rate_backoff_test.sh and gh_graphql_polls_test.sh log and steer every pause through a sleep stub on PATH, so the Go's pauses must start sleep as bash's do. (2) AgentRunner.ClaudeAgents(ctx) runs `claude agents --json` under the caller's deadline and returns its stdout, for watch's waiting lines (claude_agents, bin/lib/agents.sh:892). (3) Store.Mkdir(path) makes one folder and fails with fs.ErrExist when it is there, as mkdir does for first-green's marker (docs/port/locks.tsv's first-green rows). (4) gh.Host gains Env, variables added to the process's for each run. cmd/swarm/gh_env.go holds SWARM_GH_ETAG, SWARM_GH_RATE and the three SWARM_POLL_CACHE names. It builds a plain and a conditional Host and the Getenv overlay that merge.Deps passes to the poll cache, so no rules package names them, and it adds itself to those swarm-names.tsv rows. A double that embeds the interface needs no edit; the PR names any it changes.

**Done when:**
- Adapter tests: Sleep runs a stub sleep from PATH with the arg byte for byte and returns its failure; ClaudeAgents returns a stub claude's stdout and is cut at its deadline; Mkdir makes a folder, then fails with fs.ErrExist; a Host with Env gives gh those variables beside the process's, and the zero Host gives none.
- Each test goes red on a worktree copy without .git with its rule broken (Sleep through time.Sleep, ClaudeAgents with no deadline, Mkdir as MkdirAll, Env dropped); the PR quotes the FAIL lines.
- tests/port_swarm_names_test.sh passes with the rows' files updated.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
