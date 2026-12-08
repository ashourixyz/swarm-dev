---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: [readonly-folder, ]
needs: readonly-folder: bin/readonly/ and tests/readonly/, where _close-cut registers as read-only.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/closeagent/cut.go, internal/closeagent/cut_test.go, cmd/swarm/close_cut.go, bin/ported/_close-cut, bin/lib/lifecycle.sh:close_cut, tests/diff_fixtures_close_cut.sh, scripts/test-map.tsv:internal/closeagent cut row, bin/readonly/_close-cut, tests/readonly/_close-cut]
estimate_lines: 170
easy: false
---

# close_cut's rule for a cut agent name runs in Go, called from the bash

Needs readonly-folder: bin/readonly/ and tests/readonly/, where _close-cut registers. The Go follow-up of close-cut-names (https://github.com/ashourixyz/swarm-dev/pull/1480, merged in bash). close_cut (bin/lib/lifecycle.sh:694-720) takes a name as given or reads it as a 32-character cut, counts the recorded agent names under the cut, and sets CLOSE_NAME or CLOSE_SHARED. New file internal/closeagent/cut.go (close-agent-go, port-close, later builds the rest of internal/closeagent and takes Cut as its func): the same rule over the recorded names, rule for rule, the cut's length a named constant. Entry `_close-cut <name>` in cmd/swarm/close_cut.go reads the recorded names through the store and prints the name to act on and whether the cut is shared, one field a line; marker bin/ported/_close-cut. close_cut runs it and sets its two variables from its output. It writes nothing, so it registers as read-only the way readonly-folder sets up: the files bin/readonly/_close-cut and tests/readonly/_close-cut. No behaviour changes. The PR names close-agent-go as the story that deletes close_cut's bash. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/closeagent/ passes with tests/name_cut_test.sh's cases as Go cases: a full name, a unique cut, a cut two recorded names share, a name shorter than the cut, no recorded name. (2) tests/diff_fixtures_close_cut.sh has fixtures for the same five cases through swarm.sh close, and tests/diff_run.sh --base <base> is clean on them. (3) tests/name_cut_test.sh and tests/events_test.sh pass. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
