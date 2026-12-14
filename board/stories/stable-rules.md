---
kind: code
status: blocked
epic: stages-and-releases
risk: high
depends_on: [stable-parse]
needs: stable-parse: the parsed answers and their types.
touches: [internal/stable/stable.go, internal/stable/stable_test.go]
estimate_lines: 200
easy: false
---

# internal/stable judges a tag before and after stable moves, as binary_attest judges a binary

Needs stable-parse: the parsed answers. New internal/stable/stable.go judges a tag from them. Inputs are checked first, and anything else is refused before any command is built: the tag matches ^v[0-9]+\.[0-9]+\.[0-9]+$, the repo is owner/name of [A-Za-z0-9._-], the ruleset id is decimal, and every commit is 40 hex. Before the move, each of these is a named miss: the release is a draft; an asset the contract names is missing or not in state uploaded; SHA256SUMS is missing; a binary's sha256 differs from its asset's digest or its SHA256SUMS line; a binary whose attestations hold none with signer github.com/<repo>/<the contract's signer>, source ref refs/heads/main and source commit the tag's commit (binary_attest's three checks, bin/lib/binary.sh:236-247); prerelease not on the tag's commit; a tag object with no peeled commit; stable not behind the tag (compare's identical, behind and diverged each named); no ruleset named locked, or more than one. On a pass it gives the three commands, exactly and in order: `gh api --method PUT repos/<repo>/rulesets/<id> -f enforcement=disabled`, then `git push origin <commit>:refs/heads/stable`, then `gh api --method PUT repos/<repo>/rulesets/<id> -f enforcement=active`. The push is plain, with no --force and no + refspec, so git refuses a move that is not a fast-forward (stage 2's move was one, board/stories/stage2-exit.md:64). It runs none of them. Check the ruleset command against GitHub's REST docs for updating a repository ruleset. After the move: stable and prerelease both on the tag's commit, and exactly one ruleset named locked whose enforcement is active. evaluate, disabled, empty or any other value is a miss.

**Done when:**
- internal/stable table tests: a good tag passes the before check and gives the three commands, compared as exact strings in order.
- Each before miss is named: a draft; a missing binary; an asset not uploaded; no SHA256SUMS; a digest that differs from SHA256SUMS; an attestation from another workflow, from another ref and at another commit; prerelease elsewhere; stable identical, behind and diverged; no locked ruleset; two of them.
- The after check misses stable elsewhere, prerelease elsewhere, enforcement disabled, evaluate and empty, and two locked rulesets, and passes both refs on the tag with one active ruleset.
- A tag of v0.48, v0.48.0/x, -v1 and v0.48.0?x, a repo with a space or a ;, a ruleset id of 1a, and a commit that is empty or 39 hex are each refused before any command is built.
- Each case is shown red by breaking its check; FAIL lines in the PR body. go test ./internal/layers/ passes.
