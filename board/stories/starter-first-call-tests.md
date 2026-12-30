---
kind: code
status: ready
epic: go-starter-tests
port: true
depends_on: []
touches: [internal/starter/first_call_test.go, tests/binary_attest_test.sh, tests/binary_version_test.sh, tests/binary_fallback_test.sh, tests/guard_binary_there_test.sh]
estimate_lines: 340
---

# Move the tests of a new copy's checks before its first call (attestation, version, build fallback) from bash to Go

**Scope:**

Deletes tests/binary_attest_test.sh (339 lines), tests/binary_version_test.sh (148), tests/binary_fallback_test.sh (244) and tests/guard_binary_there_test.sh (171). None is in macos.yml's SUBSET. bin/ and hooks/ do not change. tests/binary_fetch_stubs.sh stays: starter-fetch-tests deletes it with its last users.
New test-only package internal/starter, file first_call_test.go. Each case makes an installed copy (<tmp>/plugins/cache/swarm-dev/swarm-dev/<version> with bin/, hooks/, .claude-plugin/, scripts/build.sh, go.mod and cmd/, no .git) and runs its real bin/swarm.sh with stub gh, uname and go first on PATH. The release asset is a small script that logs its arguments and SWARMDEV_BIN. The stub gh serves --version, release download (any tag), api .../git/ref/tags/ and attestation verify, logs each call, and can fail, answer oddly, hang, or ignore TERM. tests/binary_fetch_stubs.sh is the pattern. Start the helpers' names with copy or stub, as starter-run-tests adds run_test.go to the package and starter-fetch-tests reuses them.
A limit in seconds is a constant line in bin/binary.sh (BINARY_ATTEST_SECONDS=60 at about :119, BINARY_WITHIN_GRACE=3), assigned whatever the environment says. A hang case rewrites that one line in its own temp copy; the helper fails unless exactly one line matches.
starter-shrink rewrites bin/ later. Assert exit code, stdout, which files are installed, which gh calls ran with which signer, commit and ref, and that stderr is one line starting `binary: ` that names the cause. Assert no whole sentence and no function name.
Covered already:
- a newer version published gives the WARNING: TestVersionEntry (cmd/swarm/version_test.go:35)
- a moved builder's PATH starts at the new copy's bin (guard_binary_there (c)): TestUpgradePathPutsTheGivenRootFirst (cmd/swarm/upgrade_path_test.go:27)
Left, all to internal/starter:
- attest (l.228-319), through `swarm.sh status`: the tag is read, then one verify with the repo, the signer, the tag's commit and refs/heads/main; the signer equals the one the real scripts/build.sh --list prints. Refused, exit 1, nothing installed: attested at another commit (the line names both commits); built from another branch; gh failing; the verify failing while the list names the tag's commit; bytes that are not the release's; the tag read failing; a short commit; an annotated tag (`tag <sha>`, not `commit <sha>`). A verify or a tag read that hangs ends at the limit with no gh left, with a gh that ignores TERM too.
- attest l.325-335: a plugin.json version of `0.31.91/../../x` exits 1, installs nothing and makes no `gh api` call. A plugin.json with no version exits 1 and says to reinstall; a -pre copy's lines name swarm-dev@swarm-dev-pre.
- a caller's BINARY_ATTEST_SECONDS, or any other of the file's constants set in the environment, changes no check.
- version (l.105-121): with no binary, stdout is the version line alone and the binary is installed; a failed download exits 0 with one more line, on stderr, no WARNING and no binary. An older version's gh-shim folder first on PATH is never run (l.135-146).
- fallback (l.156-238): offline, not logged in, no asset, riscv64, gh too old, a gh whose version line is odd, no gh: each builds from source, runs the command, exits 0 and says so in one line. The same with go failing or absent exits 1, naming the reason and go.mod's Go version, with no <copy>/swarm. A wrong checksum or a failed attestation never runs go. A folder at <copy>/swarm is not built into. A KILL mid-build leaves no <copy>/swarm, and the next call builds. A stub go that writes a script to -o stands in for the build; one case runs the real go on a main.go of a few lines.
- guard_binary_there: after a first call (status), and after the new copy's own `swarm.sh version`, which update runs, that copy's hooks/merge-guard.sh runs <copy>/swarm as `_guard merge <root>`. upgrade and an agent start reach the same fetch through swarm.sh, so these stand for them.
Not moved: the stub's own checks (attest l.172-199), and a copy with no scripts/build.sh (fallback l.206-211), as starter-shrink stops reading --list.
No test is named TestBashCompare or TestMoved*: the merge queue's macOS run skips those (.github/workflows/macos.yml:109,:120). Write each stub program under syscall.ForkLock, as writeExecutable does (cmd/swarm/main_test.go:59); cmd/swarm/exec_write_test.go checks every package.

**Done when:**
- git ls-files shows none of the four files; git grep of their names finds only board/, docs/port-leftovers/, scripts/test-map.tsv, recorded data and comments under tests/.
- go test ./internal/starter/ passes with /bin first on PATH (bash 3.2) on the builder's Mac, and in CI's go-checks on Linux.
- The PR has a table: each left case above, the break made in a copy's bin/ or hooks/, the bash FAIL line and the Go FAIL line. At least: skip the attestation; verify against no commit; verify against no source ref; take an annotated tag; drop the time limit; drop the KILL after TERM; call gh api with the version unchecked; exit 1 when version's download fails; run go after a wrong checksum; build into a folder; run the gh-shim first on PATH; have the hook look for its binary in another folder.
- A break in cmd/swarm/upgrade_path.go that puts another root first turns TestUpgradePathPutsTheGivenRootFirst red.
- bin/ and hooks/ have no diff against main.
- The PR gives the new tests' own seconds and the go-checks-shard times.
