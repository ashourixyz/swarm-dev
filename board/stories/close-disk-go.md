---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/disk.go, internal/adapter/store/disk.go, internal/adapter/store/disk_test.go]
estimate_lines: 120
easy: true
---

# Go that nothing runs yet: a folder's size on disk as du -sk counts it

Needs nothing from this epic or another. tidy_worktrees runs du -sk for the freed size (lifecycle.sh:2205-2279), and the port drops du. New interface DiskUsage {DiskKB(path string) (int64, error)} in internal/iface/disk.go, implemented in internal/adapter/store/disk.go: each file's and folder's allocated blocks summed once per inode, as du -sk does, in KB. iface.Store is not edited, so no Store test double changes and no story that edits Store clashes.

**Done when:**
- (1) go test ./internal/adapter/store/ passes: DiskKB equals du -sk's number on a tree with a hard link, a sparse file and an empty folder, and fails on a missing path. (2) On a worktree copy without .git, a hard link counted twice goes red; the PR quotes the FAIL line. (3) gofmt, go vet and go test ./internal/layers/ pass.
