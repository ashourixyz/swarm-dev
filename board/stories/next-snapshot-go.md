---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [release-reads-wiring, graph-go, foundation-exit, port-release-gates]
needs: release-reads-wiring: release.Reads' snapshot-first answers and board_snap_records; graph-go: the board listing over iface.Store; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/boardsnap/doc.go, internal/boardsnap/snapshot.go, internal/boardsnap/snapshot_test.go, internal/boardsnap/testdata/, scripts/test-map.tsv:internal/boardsnap row]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: the board snapshot a report reads from

Needs release-reads-wiring: release.Reads' snapshot-first get_fm and bash board_snap_records (board/stories/release-reads-wiring.md:15), and graph-go: the board listing (iface.Store.Glob). Today report_start takes a snapshot of the board (board_snapshot, bin/lib/board.sh:36), and get_fm answers from it while the report runs, so an edit made during the report shows only on the next one (bin/lib/merge.sh:2729-2734). release-reads-wiring reads that snapshot from a running bash report, and a Go next starts none. New rules package internal/boardsnap, rule for rule from bin/lib/board.sh:36-170 (board_snapshot to board_snap_written): what is read at the start (each epic and story file and their state files, through iface.Store), the keys it answers, a file new since the start (not seen), a file gone since the start (answered as the snapshot holds it), and a write this process makes during the report, which later reads see (board_snap_written), while another process's write is not seen. It gives release.Reads its snapshot-first answers, so next-switch hands one snapshot to every reader. Unexported names start with snap. Go testdata records the bash's outputs.

**Done when:**
- (1) The Go test passes, each want as the bash gave it: a key read at the start, a file edited after it, a new file, a gone file, an own state write and another process's.
- (2) On a worktree copy without .git, it goes red when a read after the start sees another process's edit, and when an own write is not seen. The PR quotes the FAIL lines.
- (3) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
