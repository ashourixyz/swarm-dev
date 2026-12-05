---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [ci-gate-go-cache-store, store-session-reads, helpers-shared-base, helpers-shared-sections]
needs: ci-gate-go-cache-store (helpers-ci-gate-cache, https://github.com/ashourixyz/swarm-dev/pull/1231) and store-session-reads (helpers-panes, blocked, no PR): both change internal/iface/iface.go:Store and internal/frontmatter/frontmatter_test.go:failing too. This story uses nothing either adds; it waits because they clash across epics.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/iface/iface.go:Store, internal/adapter/store/store.go:ReadDir, WriteFile and KeepMeta, internal/adapter/store/store_test.go:ReadDir, WriteFile and KeepMeta cases, internal/frontmatter/frontmatter_test.go:failing]
estimate_lines: 170
easy: false
---

# The store lists a folder, writes a file and copies a file's mode and times, which handover's copy needs

Waits for ci-gate-go-cache-store's and store-session-reads' Store changes (a clash across epics); uses nothing from them. handover.py lists folders, writes files and keeps their mode and times (:106, :141-183, :193). The Store has no method for any of these (internal/iface/iface.go:48-80). Add three, each with adapter tests:
- ReadDir(path): one folder's entries, dot names included, each with its type, a symlink not followed, sorted by name; or the os error, kept as the *fs.PathError the os gives, so a caller can read its errno. This is os.listdir's and os.walk's listing.
- WriteFile(path, data): create or truncate, 0666 before the umask, as open(path, 'wb') does.
- KeepMeta(src, dest): dest's permission bits set to src's mode & 0o777, and its access and modification times to src's to the nanosecond, as os.chmod and os.utime(ns=...) do.
Every Store test double gains them: internal/frontmatter/frontmatter_test.go's failing, and any other on the base by then. cmd/swarm/frame_test.go's recordingStore embeds store.Files and needs none.

**Done when:**
- (1) Adapter tests: ReadDir lists a dot file and a symlink to a folder as a symlink, and fails on a missing folder and on a file with an error that carries ENOENT and ENOTDIR; WriteFile truncates; KeepMeta copies a 0640 mode and both times to the nanosecond where the file system keeps them. (2) On a worktree copy without .git, each test goes red when its method is broken: ReadDir following a symlink, WriteFile appending, KeepMeta dropping the access time. The PR quotes the FAIL lines. (3) go vet ./..., go test ./... and scripts/select-tests.sh --run pass.
