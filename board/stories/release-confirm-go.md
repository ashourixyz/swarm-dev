---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [patch-rules-go, readers-exit]
needs: patch-rules-go: Deps (Host, Store, Clock); the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/confirm.go, internal/release/confirm_test.go, internal/release/testdata/confirm.json, internal/release/files_bash_test.go, docs/port/tests.tsv:release files_bash row]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: a release counts as done only once its tag, files and prerelease ref are in place

Needs patch-rules-go (port-release-gates): Deps (Host, Store, Clock). Listed for the user (carve-out): it ports the release's confirmation. Ports release_confirmed, release_files, release_left, release_on_base and release_compare (bin/lib/merge.sh:3516-3614) rule for rule. Files(build path, list func): build.sh's path checked through Deps.Store first (`<path> is missing`, :3575), then `--list`'s output through a func the caller gives (release-confirm-switch and release-upgrade-go pass plugin-starts-go's Script; this story takes no iface.Plugin, so it does not wait for it); each asset line's third field and each sha256 checksums line's second, in order, each name matched against BINARY_NAME_RE, bad naming the last bad name as bash does; the five why lines, each naming build.sh (missing, --list failed, not one sha256 line, no asset line, a bad name). That regex is bin/lib/binary.sh:675's, which binary_download keeps until bash-retired, so the Go constant is a second copy for that long: internal/release/files_bash_test.go, in internal/frontmatter/bash_compare_test.go's pattern, matches the same names with bash's BINARY_NAME_RE and the Go constant (empty, .x, -x, a/b, 'a b', a non-ASCII name, swarm-linux-amd64) and fails, never skips, when it cannot cut BINARY_NAME_RE from bin/lib/binary.sh; its docs/port/tests.tsv row (text, rewrite-from-outside, retired-with: bash-retired, bash-retired). Confirmed takes one input struct: owner/repo, merge commit, version, base, the exact commit (RELEASE_EXACT, set by the queue path, explicit, never read from the environment), the wait's raw value (SWARM_RELEASE_WAIT, else RELEASE_WAIT 600 s), the poll's raw value (the caller's `${SWARM_MERGE_POLL:-$(scaled MERGE_POLL)}`, as ci_gate takes it at :1821, so no Go copy of MERGE_POLL exists) and a Sleep func (the wiring gives internal/clock's Nap; a test gives a fake). Each gh read (git/ref/tags/v<v>, releases/tags/v<v>, git/ref/heads/prerelease, compare/<a>...<b>) bounded by the time left with RELEASE_READ_FLOOR (15 s); a tag's commit judged once until it moves; the exact commit's at-once `other` failure; the draft flag and each file by exact name in state uploaded; prerelease equal to the tag, not ahead; the unmet answer as RELEASE_UNMET's five kinds with their fields. RELEASE_BRANCH, RELEASE_WAIT and RELEASE_READ_FLOOR are Go constants here. JSON read as the json helper reads it: a missing key fails the read. Unexported names start with confirm. Testdata recorded from the bash into internal/release/testdata/confirm.json.

**Done when:**
- `go test ./internal/release/` passes with a fake CodeHost and a fake clock, each want as the bash gave it: confirmed at once; a draft, then published; a missing file; one not uploaded; prerelease behind, then at the tag; prerelease ahead of the tag (unmet); prerelease unreadable; a tag on a later base commit; one off the base; a compare that fails, judged again on the next poll; the exact commit set with the tag elsewhere (fails with no second read); build.sh missing, --list failing, two sha256 lines, no asset line and two bad names (the last named); a read past the deadline still given 15 s; the wait ending with no tag.
- files_bash_test.go passes against main's bash, and with BINARY_NAME_RE renamed in a copy of binary.sh it fails, not skips; the PR quotes the FAIL line.
- On a worktree copy without .git each break fails a case, and the PR quotes the FAIL lines: a draft accepted; prerelease ahead of the tag accepted; the 15 s floor dropped; the exact commit ignored.
- `go test ./internal/layers/` passes: no time read outside the clock.
