---
kind: chore
status: ready
port: true
depends_on: []
touches: [internal/panecheck/testdata, internal/workspaces/testdata, internal/swarms/testdata, internal/reviewagent/testdata, internal/graph/testdata, internal/screen/testdata, internal/conduct/testdata, internal/merge/testdata, internal/epicguard/testdata, internal/brief/testdata, internal/leadstop/testdata, internal/rung/testdata]
estimate_lines: 900
---

# Delete the scripts that recorded what the deleted bash printed

The user asked on 2026-12-30 for more dead bash to be found and deleted.
`internal/*/testdata/**/record.sh` wrote the answers the Go tests replay, by running the bash in `bin/lib/`. That folder is gone, so a recorder that ran it cannot run again. There are 14, about 960 lines.

**Scope:**
- Delete each `record.sh` that needs bash the repo no longer has. Keep one that still works or that a test runs, and say which: `internal/merge/testdata/contents/record.sh` and `internal/leadstop/testdata/started/record.sh` name no `bin/lib/` file, so read those first.
- Keep every recorded answer and every `fixture.sh` and `project.sh` the tests run.
- Fix the comments and docs that tell a reader to run a deleted recorder: say the answers were recorded from the bash and are now changed by hand.

**Done when:**
- No `record.sh` is left that names a file the repo does not have.
- `git grep` finds no mention of a deleted recorder outside board/, docs/hld and past records.
- `go test ./internal/...` passes with no test changed but for comments.
