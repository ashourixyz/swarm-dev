---
kind: code
status: blocked
epic: port-guard
risk: high
port: true
depends_on: [readers-exit, port-merge, port-upgrade]
needs: the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: [internal/guard/fields.go, internal/guard/fields_test.go, internal/guard/testdata/fields.json, cmd/swarm/guard_version.go, cmd/swarm/guard_version_test.go, internal/events/events.go:New, internal/events/events_test.go:New cases]
estimate_lines: 230
easy: false
---

# Go that no hook runs: the slug=, role= and version= a guard incident line carries

Needs no story. risk high: the merge guard's incident record. (1) internal/guard/fields.go: AgentSlug and AgentFields, the agent's name passed in by the caller. NAME_MAX (32) and BUILDER_ROLES stay the guard's own constants: a protected package may not import internal/agentnames (agent-field-go), and the guard's slug rule is its own (as far as the hook can follow agent_fields without the board). tests/merge_guard_test.sh's CUT and BACKLOG cases keep the two copies from drifting. AgentFields reads <dir>/.swarm/agents.tsv through Store. The role is column 2 of the newest line whose column 3 is the name: empty when no line names it, and unread when the file cannot be read or is not UTF-8. It gives slug= when the slug is not empty, and role= whenever the role was read. (2) cmd/swarm/guard_version.go, wiring: version_field's read of <root>/.claude-plugin/plugin.json, strict UTF-8 and internal/pyjson's Decode, the version only when it is a string, given as it is; pg-run-go applies FIELD to it. (3) internal/events: NewVersioned(store, project, version, stderr), an Appender that reads no plugin.json and writes version= from the caller's value, none for "". New and its callers are unchanged. Appender's own reader strips trailing LFs and takes a manifest json.load refuses, and its fields test only ASCII whitespace, so the hook's record keeps the Python's rules through this one writer, never a second (codex). Wave 1 shares the package with six other stories: every test helper and fake this story adds is named for its file, and it uses none from a story it does not depend on. Its fake is fieldsStore. Go tests: AgentFields over internal/guard/testdata/fields.json, recorded from the Python with each agent case of merge_guard_test.sh; the version read over a manifest that is not JSON, one with no version, a number, "1.0\n", "1.0\u00e9" and a repeated key; NewVersioned beside New. The PR body carries the recording script verbatim and names the python3 version it ran. Break points: a NAME_MAX-character name keeping its slug; the first matching line's role taken, not the newest; a non-UTF-8 agents.tsv giving role=; NewVersioned reading plugin.json.

**Done when:**
- (1) go test ./internal/guard/ ./internal/events/ ./cmd/swarm/ passes, each want as the Python gave it, and internal/events' existing tests pass unchanged; gofmt -l . prints nothing; go vet ./... and go test ./internal/layers/ pass. (2) The recording script, rerun on the PR's base tree, writes testdata/fields.json byte for byte. (3) On a copy of the tree without .git, each break point turns a named case red; the PR quotes the FAIL lines.
