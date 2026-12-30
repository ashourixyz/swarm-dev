---
kind: code
status: ready
epic: ci-scripts-to-go
port: true
depends_on: []
touches: [internal/stable/build_script_test.go, tests/build_test.sh, .github/workflows/macos.yml:SUBSET]
estimate_lines: 165
---

# Move build.sh's test to Go

**Scope:**

No needs. scripts/build.sh stays bash and does not change. An installed copy with no binary, and maybe no Go, runs its `--list` to learn which files to download (bin/binary.sh:480, :644, :784), and a second copy of the contract in Go could drift from it. scripts/pre-commit stays too: nine lines of sh that git runs at commit time with no binary, and no test covers it. Say both in the PR body.

Move tests/build_test.sh to internal/stable/build_script_test.go. It runs the real script with `bash` from PATH and a stub go that logs GOOS, GOARCH, CGO_ENABLED and its arguments, and writes its -o file. Write the stub under syscall.ForkLock. Name no test TestMoved...: the merge queue's macOS run skips those.
- To move: --list's whole text, its ten lines written out (:49-58, :60-61). TestParseContractReal (internal/stable/answers_test.go:164) counts eight assets and compares the signer with the script's own text, so another workflow, checksum name or platform passes it. The signer file exists (:59).
- --list runs no go, and prints the same with no go on PATH (:46-48, :63-68); a build into a missing --out and then into one that holds other files writes only its nine files, with eight go calls that carry CGO_ENABLED=0 and -trimpath, and sums that match, in --list's order (:70-98); a failed linux/arm64 build, and a failed ghshim build that it names, leave no SHA256SUMS, an older one included, and keep the other files (:100-112); a relative --out is taken from the current directory (:114-118); an unknown argument exits 2 (:121).
- CI covers: cmd/swarm and cmd/ghshim are main packages (:90): go.yml's build contract step (:133) builds the real eight.

macos.yml: take tests/build_test.sh out of SUBSET and its comment (:47, :58), as make test fails on a named file that is gone. macos-shard 1 runs internal/stable's tests under bash 3.2 (:117-123), so the script keeps its macOS run. Leave scripts/test-map.tsv: it skips a deleted test.

**Done when:**
- `go test ./internal/stable` passes, and passes again on macOS with a folder that links bash to /bin/bash (3.2) first on PATH.
- The PR has a table of breaks in scripts/build.sh, each red in tests/build_test.sh and in the Go test: drop a platform; name another workflow that exists (.github/workflows/go.yml) as the signer; name the checksum file SHA512SUMS; drop -trimpath; drop CGO_ENABLED=0; empty the whole --out first; leave an old SHA256SUMS after a failed build; take a relative --out from the repo root; exit 0 on an unknown argument.
- scripts/build.sh is not in the PR's diff, and `git grep -nE '(^|[^a-z_])build_test\.sh'` prints nothing outside board/, docs/port-leftovers/, tests/dropped_holds_cases/ and scripts/test-map.tsv.
- The PR gives internal/stable's test time before and after.
