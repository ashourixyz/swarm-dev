---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/waitagent/settle.go, internal/waitagent/settle_test.go]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: settle, the wait for a Claude agent's session

Needs nothing: every read comes in as a func in a Deps of its own, which wait-agent-switch fills (sessions-go's SessionState over wait-adapters' ClaudeAgents, AgentWait, screen.UsageLimit over ReadPane, pane_check, the stall, pane_quiet, past_pushed, HerdrWait, the clock). internal/waitagent/settle.go, rule for rule (bin/lib/agents.sh settle): the session read first and after each wake; past_pushed on every read, the first and last too; `herdr` handing over to HerdrWait; SETTLED (idle, waiting, gone); herdr's wait only a wake in STALL_POLL_MS slices, its status never read; a herdr wait failing other than by timing out failing the wait with its stderr; unknown said once on stderr; on busy, the usage limit first (`usage-limit <state>`), then pane_check past the resumed sum (`api error`, `model error <line>`), the stall with <since>, pane_quiet; with wake, idle taken only after a whole slice unless busy, waiting or gone came between; the last slice only to the deadline, read once more, printed and failed. Its own polls sleep through clock.Sleep unscaled, as the bash's do. This file holds no package comment and prefixes its test doubles with settle.

**Done when:**
- (1) Go tests over fakes from the bash's recorded outputs: idle at once; busy then idle; unknown twice (one stderr line); herdr; a herdr wait failing; the usage limit; an api-error and a model-error stop; a stall; a quiet pane; wake held a slice with idle throughout, and released by a busy read; a push on the first read and on the last; the deadline on busy. (2) On a worktree copy without .git, a test goes red with the usage-limit read after pane_check, with wake releasing on an unknown read, and with the deadline slice not cut to the deadline; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
