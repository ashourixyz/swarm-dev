---
kind: code
status: blocked
epic: go-starter-tests
port: true
depends_on: [starter-first-call-tests, starter-run-tests]
needs: starter-first-call-tests: first_call_test.go's installed copy, stub gh and constant-line helpers, and its deletions, which leave tests/binary_fetch_stubs.sh with no user but this story's files. starter-run-tests: the bash 3.2 check on every macOS shard, which these cases need on shard 1, and its edit of the same one-line SUBSET.
touches: [internal/starter/fetch_test.go, cmd/swarm/update_test.go:the update cases, tests/binary_fetch_test.sh, tests/binary_download_test.sh, tests/binary_quarantine_test.sh, tests/update_test.sh, tests/binary_fetch_stubs.sh, .github/workflows/macos.yml:SUBSET]
estimate_lines: 390
---

# Move the tests of the starter's download, its quarantine check and update from bash to Go

**Scope:**

Deletes tests/binary_fetch_test.sh (576 lines), tests/binary_download_test.sh (261), tests/binary_quarantine_test.sh (288), tests/update_test.sh (295) and tests/binary_fetch_stubs.sh (171), whose other users starter-first-call-tests has deleted. bin/ does not change.
New file internal/starter/fetch_test.go, on first_call_test.go's installed copy and stub gh, through the real bin/swarm.sh. starter-shrink rewrites bin/ next: assert exit code, stdout, files, which calls ran, and that stderr is one line starting `binary: ` that names the cause. No whole sentence, no function name.
Two things a PATH stub cannot reach. xattr runs by the absolute path in the line BINARY_XATTR=/usr/bin/xattr (bin/binary.sh, about :845): rewrite that one line in the case's own temp copy, with first_call_test.go's constant-line helper. The present binary's check reads OSTYPE, and the download's reads uname: set OSTYPE=darwin24 or linux-gnu in the environment and use the uname stub, so both run on Linux too.
Left, to internal/starter/fetch_test.go:
- fetch: the first call installs both files, runs the binary with SWARMDEV_BIN=<copy>/swarm and leaves no .fetch-*; a second call starts no gh, uname or sum program and keeps inode and mtime (l.194-215). A ghshim in the release is attested with the same signer, commit and ref, and a gh call then runs it; with a wrong sum, a failed attestation or none in the release there is no ghshim, one left by an earlier fetch goes, the call goes on, and a gh call runs `swarm _gh-shim` (l.217-258)
- fetch: a wrong checksum exits 1, installs nothing and asks for no attestation (l.293-300)
- fetch, two calls at once (l.323-428): both downloads are held until both have arrived, then both exit 0 and leave one good binary. With each rename onto <copy>/swarm held by an mv stub: at the first, ghshim is in and swarm is not; at the second, its source is already executable and in a .fetch-* folder, and the binary the first call put in place runs meanwhile
- fetch: this copy's gh-shim, first on PATH, is never run by the fetch (l.432-463)
- fetch, stopped during the download (l.466-553): a TERM to its pid, or an INT to its group, exits non-zero, and leaves no gh or child of it, no <copy>/swarm and no executable file in any .fetch-* folder. A .fetch-* folder may be left: today's test allows that race, so do not pin its absence. After a KILL to the group, the next call fetches into a folder of its own
- fetch: update in a copy with no binary fetches before any claude call (l.555-565)
- download: gh is asked once, for the asset, the ghshim and SHA256SUMS, on github.com; uname to asset for the four platforms, with the names equal to the real scripts/build.sh --list; a binary-mode sum line passes; refused: a wrong sum, a name that only starts or ends like the asset, an asset listed twice or not at all, no sha256sum or shasum (l.122-250)
- quarantine: marked, unmarked, a longer attribute name, xattr failing and xattr missing, for the download, the present binary and the ghshim: only unmarked runs, and the line names the mark; a marked download is never attested; uname or OSTYPE saying Linux starts no xattr (l.121-188). On macOS, a real `xattr -w com.apple.quarantine` on the download and on a present binary: each is refused, and the present one runs once the mark is gone (l.191-285). Mark only an inert file (a NUL byte, no #!), never a program: macOS opens a Gatekeeper dialog on one
- a caller's BINARY_XATTR, or an xattr first on PATH, skips no check
- update, the starter's side: no binary, no source and a failed download print the line and the warning with no claude call, exit 0; the binary's update entry gets the plugin ID and marketplace from whole path segments (plugins/cache, not plugins/caches or xplugins/cache), whatever installs are recorded (l.112-134, 29-35)
Left, to cmd/swarm/update_test.go, where the test binary runs update over a stub claude:
- marketplace update, then plugin update, and nothing else; from a checkout, the one recorded install is taken; none or two call no claude and warn (l.135-151)
- the new copy's `swarm.sh version` runs once, after the plugin update, with SWARMDEV_BIN unset, from installPath though a newer folder exists; no user entry, two, no swarm.sh there, or only the other marketplace's entry gives one line and no run (l.153-210)
- SWARM_UPDATE_WAIT=2 with a sleeping copy returns within 10 s with that line. With a new copy that is this tree's real bin/, whose fetch hangs in a stub gh, no gh is left once update returns; the same with a gh that ignores TERM, with the copy's BINARY_WITHIN_GRACE line set to 1 (l.221-258)
Covered already: installs and installPath: TestInstalledAsPluginInstalledAnswered, TestInstallPathAsInstalledPathAnswered (internal/plugin/install_test.go:109,:133); a signal to update: TestUpdateSignalStopsTheNewCopysGroup, TestUpdateSignalKillsATermDeafGroupAfterTheGrace (cmd/swarm/update_test.go:139,:151); the frame a fetched binary builds (fetch l.262-269): TestMainBuildsTheFrameUnderSwarmSh (cmd/swarm/main_test.go:557); attested at another commit, and a failed attestation (fetch l.302-318): starter-first-call-tests' cases in first_call_test.go.
Not moved, as starter-shrink stops reading --list or no input reaches them: another signer in --list (fetch l.272-281), SUMS-X and the nine list_case rows (download l.162-177, 205-233), and a call of binary_download with no folder (l.251-258).
macos.yml: SUBSET and its comment lines lose binary_fetch, binary_download, binary_quarantine and update.
No test is named TestBashCompare or TestMoved*: the merge queue's macOS run skips those (.github/workflows/macos.yml:109,:120). Write each stub program under syscall.ForkLock, as writeExecutable does (cmd/swarm/main_test.go:59); cmd/swarm/exec_write_test.go checks every package.

**Done when:**
- git ls-files shows none of the five files; git grep of their names finds only board/, docs/port-leftovers/, scripts/test-map.tsv, recorded data and comments under tests/.
- go test ./internal/starter/ and go test -run Update ./cmd/swarm pass with /bin first on PATH (bash 3.2) on the builder's Mac, real-mark cases run and not skipped, and in CI's go-checks on Linux.
- The PR has a table: each left case, its break, the bash FAIL line and the Go FAIL line. At least: skip the sum; take a sum line whose name only ends with the asset's; put swarm in before ghshim; make the file executable after the rename; leave gh running on a TERM; ignore an xattr failure; skip the ghshim's mark; attest a marked download; read BINARY_XATTR from the environment; call claude with no binary; leave SWARMDEV_BIN set for the new copy; drop the KILL after TERM in the new copy's fetch.
- A changed asset name in a copy's scripts/build.sh turns the four-platform case red.
- bin/ and hooks/ have no diff against main.
- The PR gives the new tests' own seconds and the go-checks-shard times.
