---
kind: code
status: ready
epic: stages-and-releases
risk: high
touches: [internal/stable/answers.go, internal/stable/answers_test.go, scripts/test-map.tsv]
estimate_lines: 190
easy: false
---

# internal/stable reads the release, attestation, ref, ruleset and compare answers as exact records

Needs no story. New internal/stable/answers.go, a rules package: no process, file or network, and no adapter import (AGENTS.md Go layers). Pure parsers over the raw bytes stable-reads gives. The build contract is `scripts/build.sh --list` (scripts/build.sh:7-11): asset lines, one checksums line and exactly one signer line, with no name kept in Go (build.sh:3-4); no asset line, or a signer count other than one, is an error. The release is `gh api --method GET repos/<o>/<r>/releases/tags/<tag>`: draft, and each asset's name, state and digest. Each binary's `gh attestation verify --format json` answer gives each attestation's verified signer workflow, source ref and source commit (bin/lib/binary.sh:123-124 reads the commit). `git ls-remote <repo URL> refs/heads/stable refs/heads/prerelease refs/tags/<tag> refs/tags/<tag>^{}` is read by exact refname only: the peeled ^{} line stands for a tag object, and a line for any other name (refs/heads/x/stable, refs/tags/stable) is ignored, never matched by its tail. The rulesets list, `gh api --method GET repos/<o>/<r>/rulesets`, gives each ruleset's id, name, enforcement and source type. The compare answer, `gh api --method GET repos/<o>/<r>/compare/<stable>...<tag commit>`, gives its status. Every commit kept is 40 lowercase hex (bin/lib/binary.sh:120). Any other value, an empty answer or malformed JSON is an error naming the answer, never an empty pass. Check each field name against GitHub's REST docs for releases, rulesets and compare, and against gh's attestation verify output.

**Done when:**
- internal/stable table tests: each parser over a good answer gives its fields. Over malformed JSON, an empty answer and a commit that is not 40 hex, each gives an error naming the answer.
- ls-remote: a refs/heads/x/stable decoy at another commit and a refs/tags/stable line are ignored. An annotated tag's ^{} line gives the commit, and its tag object is never taken as the commit.
- The contract: no asset line, and two signer lines, are errors. Each case is shown red by breaking it; FAIL lines in the PR body.
- go test ./internal/layers/ passes.
