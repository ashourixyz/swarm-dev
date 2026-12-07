---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [prq-arms, foundation-exit, port-lead-queue-prs]
needs: prq-arms: the _lead-reads arm, lead_bridge_reads and cmd/swarm/lead_reads.go (shared touches parts); the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/lifecycle.sh:lead_bridge_reads agent kinds, cmd/swarm/lead_reads.go:agent kinds, cmd/swarm/lead_reads_test.go:agent kinds, tests/lead_reads_test.sh:agent kinds cases, docs/port/exit-codes.tsv:_lead-reads rows]
estimate_lines: 250
easy: false
---

# The lead's bash arm answers the agent reads that stay bash until stage 3

Needs prq-arms: the `_lead-reads` arm, its body lead_bridge_reads and cmd/swarm/lead_reads.go (shared touches parts). These reads stay bash while this epic builds, since their Go is stage 3's and stage 3 waits on readers-exit: `claude agents --json` (wait-adapters' ClaudeAgents), herdr pane process-info (wait-agent-runner's ProcessInfo), builder_model (builder-model-go), build_exists (build-exists-go), upgrade_holder, manual_slug and is_builder (wait-agent-is-builder), and pr_held (bin/lib/board.sh:2006, merge's money hold; no story ports it, as pr-stories-go and costs-go port only its parts). P3: the Go takes each as a func, never a copy. New kinds of `_lead-reads`, one bash start per call: claude-agents <seconds> (the read under within; a failure or a hang is an exit); process-info <pane> <seconds> (stuck_test_run's read, same form); the caller gives both bounds, so STUCK_READ_WAIT can go with stuck_lines (lqa-stuck-switch); builder-model <slug>...; build-exists <repo dir> <slug>...; upgrade (upgrade_holder's line); manual-slug <agent>... (one line each: the agent, manual_slug's slug or -, and is_builder's 0 or 1, since the Bedrock login exit needs both, bin/lib/lifecycle.sh:4628-4629); pr-held <PR URL>... (one line each: pr_held's reason, or - for none; a story it cannot read gives its fail-closed reason). A Go func per kind in cmd/swarm/lead_reads.go, taking the bridge runner as prq-arms' do. Every kind only reads, so events.tsv is left as it was.

**Done when:**
- (1) cmd/swarm tests with a stub runner: each new kind's func parses the stub's output, and a failed bridge is an error, never an empty answer. (2) tests/lead_reads_test.sh runs each new kind on a fixture project: a claude stub's listing, and one that hangs past the bound (an exit, within the bound plus 5 s); a process-info stub; a builder on record and none; a worktree and none; an upgrade pid alive and gone; manual-slug for a ready story's builder, a builder whose story is not ready, and an agent that is no builder; pr-held for an unheld PR, one a costs: money story lists, and one a story that cannot be read lists. Each leaves events.tsv as it was. (3) On a worktree copy without .git, manual-slug's is_builder column fixed at 1, and pr-held answering only its first URL, each go red; the PR quotes the FAIL lines. (4) shellcheck, make check, gofmt -l ., go vet ./..., go test ./... and scripts/select-tests.sh --run pass.
