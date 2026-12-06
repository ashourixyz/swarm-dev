---
kind: code
status: blocked
epic: port-tell
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/move.go, internal/adapter/store/move.go, internal/adapter/store/move_test.go, internal/tellhandoff/handoff.go, internal/tellhandoff/handoff_test.go, internal/tellhandoff/quote.go, internal/tellhandoff/quote_test.go, scripts/test-map.tsv:internal/tellhandoff row]
estimate_lines: 300
easy: false
---

# Go that nothing runs: taking a queued tell out, putting it back, and handing it to the lead

Needs nothing from this epic or another: tells-files-go's names, Lock, Queued, CheckLive and Count come in as funcs in its Deps, filled by check-wire, so the two build at once. The move: `mv -n` (agents.sh:2591,2756) needs a rename that fails when the new name is there. New file internal/iface/move.go: interface Mover, one method MoveNew(old, new), failing with an error wrapping fs.ErrExist when new is there, done atomically with a hard link then a remove. internal/adapter/store implements it in move.go. It is not on iface.Store, so no Store double changes (internal/frontmatter/frontmatter_test.go:269's `failing` lists every Store method) and internal/merge's tests are not touched. New rules package internal/tellhandoff: Take (:2651), Unsend (:2740) and Requeue (:2753). Requeue puts the tell back even with the lock held past its wait, never over a newer one. Undelivered (:2776) moves the body to .undelivered.md and writes the line in .undelivered under the lock. It picks one of its three act forms by the why's words (`the findings were delivered, but`, `herdr sent it the brief`, `may or may not have the brief`, `reply to the brief could not be read`). Its time is UTC, and each path is quoted byte for byte as bash's printf %q quotes it, for the characters a path holds; the quoter is in quote.go. With [log] it writes `tell:<kind> <slug> undelivered: <why>` through internal/events. Drop (:2665). Handoff (:2587): with live set, only while no check is live; a claimed tell first with its own why, then each queued one, oldest first. Strays and Stray (:2563,2577).

**Done when:**
- (1) Store tests: MoveNew moves to a free name, keeps the mtime, and fails wrapping fs.ErrExist over an existing file, leaving both. Go tests through fakes: Requeue with the lock free and held, a newer entry kept; Undelivered's three act forms and the goal form, each line word for word against the bash's recorded output, with a path holding a space and an apostrophe quoted as bash's %q; Handoff's order with one claimed and two queued; Strays skipping a live check. (2) Each goes red on a worktree copy without .git with its rule broken: MoveNew overwriting, the claimed tell handed on last, an apostrophe left unquoted. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass; scripts/test-map.tsv maps internal/tellhandoff.
