---
kind: code
status: blocked
epic: port-hooks
depends_on: [ghshim-switch]
needs: "ghshim-switch: cmd/ghshim/, the lean shim binary, and bin/gh-shim/gh running it when it is there"
touches: ["scripts/build.sh:the ghshim binaries and the --list assets", ".github/workflows/release.yml:the ghshim assets", "bin/lib/binary.sh:the ghshim download and its checksum", "internal/stable:the release's asset list", "tests/build_release_test.sh:ghshim asset cases", "tests/binary_download_test.sh:ghshim asset cases", "tests/binary_fetch_stubs.sh:ghshim asset stubs", "tests/binary_fetch_test.sh:ghshim asset cases", "tests/binary_quarantine_test.sh:ghshim asset cases", "tests/build_test.sh:ghshim asset cases", "tests/diff_fixtures_release_confirm.sh:ghshim asset fixtures", "tests/merge_main_ci_test.sh:ghshim asset cases", "tests/merge_release_queue_test.sh:ghshim asset cases", "tests/merge_rules_own_release_test.sh:ghshim asset cases", "tests/publish_release_test.sh:ghshim asset cases", "docs/reference-merging.md:release assets lines"]
estimate_lines: 200
easy: false
port: true
---

# Ship the lean ghshim binary in each release, so an installed copy runs it

ghshim-switch (#2920) adds cmd/ghshim/, a small binary that runs the gh shim without cmd/swarm's package inits, so each gh call stays inside speed.yml's margin. Only a checkout builds it today: scripts/build.sh builds no ghshim binary, release.yml attaches none, and bin/lib/binary.sh downloads none. So an installed copy, which runs the release's assets, falls back to the swarm entry, about 10 to 15 ms more per gh call on CI, which is more than the 25% the user accepted on 2026-12-26.

Build the four `ghshim-<os>-<arch>` binaries beside the swarm ones in scripts/build.sh, list them in `--list` and in SHA256SUMS, and have release.yml attach them. Have bin/lib/binary.sh fetch and check the ghshim binary for the machine as it does the swarm one, with the same signer and checksum checks, and have bin/gh-shim/gh fall back to the swarm entry when it is missing or fails its check. Update internal/stable's asset list and the release's hand checks, which count 5 assets today, to the new count.

**Done when:**
- `scripts/build.sh --list` names the four ghshim binaries and SHA256SUMS lists them, and build-check passes on a PR that changes .claude-plugin/plugin.json.
- tests: an installed copy with the ghshim asset runs it for a gh call, one without it runs the swarm entry and says nothing, and one with a bad checksum refuses it and falls back.
- The asset count the release hand checks use and internal/stable's list both name the new count, and their tests pass.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
