---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [internal/swarms/swarms.go, internal/swarms/swarms_test.go, internal/swarms/testdata/, scripts/test-map.tsv:internal/swarms row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: which swarms herdr runs on this machine

Needs no story: the path hash comes in as a func, which swarms-switch fills with path-hash-entry's internal/pathhash.PathHash, so this is not a second copy of it. New rules package internal/swarms: the swarms program (bin/lib/agents.sh:3049-3139) rule for rule. The three lists are parsed: an entry that is not an object is skipped, and a list that is not JSON fails with `swarm: swarms: herdr gave a <kind> list that is not JSON`. A pane's dir is its cwd taken up to the nearest folder with .claude/swarm/config; a story worktree's `<dir>-wt/<slug>` maps to <dir> when <dir> has the config; a worktree of a repo with no config is skipped. The board is the last board_dir line of the config, `#` comments cut, ~ from HOME, made real. The lead-agents record rows are read from each project some pane is in. The leads are the `swarm-lead · <label>` workspaces, each one's dir its first pane's. Each other workspace's owner comes from its first pane's dir, or a record with its id and label. Its label part must equal the lead's label, the dir's name, or the dir's name and its path hash, and the dir must be the lead's or hold it in its board. A label with no ` · ` is left out. The output: the lead's workspace first; `<pane> (no name)` for an agent with no name; `no agents`; `(no pane)`; `no swarm runs here: ...` with no lead. Files through iface.Store; HOME, the separator, the record's name and the hash func are arguments. Go testdata records the bash's outputs, and the test's hash func answers from hashes recorded with cksum. Its scripts/test-map.tsv row.

**Done when:**
- (1) The Go test passes, each want as the bash printed it: no lead; owned by dir, by a board with ~, by a record, and by the dir's name and hash; a shared dir name left out; an older label; a worktree of an unconfigured repo; an agent with no name; a list that is not JSON. (2) On a worktree copy without .git it goes red when a label part matches by prefix and when the first board_dir line wins. The PR quotes the FAIL lines. (3) go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
