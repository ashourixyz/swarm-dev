---
kind: code
status: ready
epic: stages-and-releases
risk: high
touches: [cmd/swarm/stable_reads.go, cmd/swarm/stable_reads_test.go, scripts/test-map.tsv]
estimate_lines: 180
easy: false
---

# cmd/swarm makes swarm.sh stable's reads: GETs, a download, attestation verify and ls-remote, each with a deadline

Needs no story. New cmd/swarm/stable_reads.go, wiring: each read is a function that gives the raw answer or a named error, and nothing calls them yet (stable-command does). The tag is checked against ^v[0-9]+\.[0-9]+\.[0-9]+$ before the first call. The repo is the plugin's, as internal/plugin's Repo gives it (bin/lib/binary.sh:771's binary_repo names the same one). The reads: `bash <plugin root>/scripts/build.sh --list`, as bin/lib/binary.sh:564 runs it; `gh api --hostname github.com --method GET repos/<repo>/releases/tags/<tag>`; `gh release download <tag> --repo <repo> --pattern <name> --dir <temp dir>` for each asset and SHA256SUMS the contract names, and each file's sha256; for each binary, `gh attestation verify <file> --hostname github.com --repo <repo> --signer-workflow github.com/<repo>/<signer> --source-ref refs/heads/main --format json`, as bin/lib/binary.sh:205-207 runs it; `git ls-remote https://github.com/<repo>.git refs/heads/stable refs/heads/prerelease refs/tags/<tag> refs/tags/<tag>^{}`; `gh api --hostname github.com --method GET repos/<repo>/rulesets`; and `gh api --hostname github.com --method GET repos/<repo>/compare/<stable>...<commit>`. Each gh and git call has a deadline made where the call is made (AGENTS.md Go layers). The temp dir is made through the store at 0700 under the run's TMPDIR and removed after, on every path. No gh call carries -f, -F, --field, --raw-field or --input; every gh api call carries --method GET; the only other gh calls are release download and attestation verify; the only git call is ls-remote.

**Done when:**
- cmd/swarm tests with a fake code host and repo: each read gives the fake's bytes, and the test asserts each call's exact argv.
- A gh call that fails, one cut at its deadline, and an ls-remote that fails each give an error naming the read. A tag of `v1/../x` gives an error with no call made.
- A test walks every call the reads can make and fails on any gh call with -f, -F, --field, --raw-field or --input, any gh api call without --method GET, and any git call but ls-remote. The temp dir is gone after a good read and after each failed one.
- Each case is shown red by breaking it; FAIL lines in the PR body. go test ./internal/layers/ passes.
