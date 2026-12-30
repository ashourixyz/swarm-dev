---
kind: code
status: blocked
epic: ci-scripts-to-go
port: true
risk: high
costs: money
depends_on: [release-plan-go]
needs: release-plan-go (cmd/releaseplan on main, with its table of breaks and its dry run)
touches: [.github/workflows/release.yml:Plan steps, .github/workflows/release.yml:Set up Go steps, .github/workflows/release.yml:comments that name publish-release.sh, scripts/publish-release.sh, tests/publish_release_test.sh, docs/reference-merging.md:Publishing a release]
estimate_lines: 35
---

# Let the Go plan decide releases and delete publish-release.sh

**Scope:**

Needs release-plan-go's cmd/releaseplan on main. `costs: money` spends nothing: it makes `swarm.sh merge` hold this PR for the user (docs/reference-merging.md:133), and their merge is the yes the epic asks for before the port is used for a real release. So the PR body opens with that: merging this lets the Go plan decide the next release. It links release-plan-go's dry run. Until the merge, releases go on with the bash plan.

- release.yml: both plan steps (:52-56, :116-120) run `go run ./cmd/releaseplan`. In the build job, move the setup-go step (:57-62) above the plan and drop its if:. In the publish job, add the same setup-go step, the same pinned SHA with cache: false, before the plan: that job holds a write token. Change no other step, permission, trigger or id. Fix the comments that name the script.
- Every push to main now needs setup-go and a cold build of cmd/releaseplan here, where a push with no bump ran the script alone, so that no blip turned main red. Say so in the PR: ci.yml, go.yml and macos.yml already set Go up on each of those pushes (6 to 8 s a job), so main gains no new kind of failure. release.yml runs only on main, so release-plan-first-use takes the time.
- Delete scripts/publish-release.sh and tests/publish_release_test.sh. No row of scripts/test-map.tsv names either. tests/dropped_holds_cases/publish-plan-recover.case is a recording that reads no real file: leave it.
- Fix docs/reference-merging.md:1884.
Every case of the deleted test is in internal/release/publish_test.go and cmd/releaseplan/main_test.go since release-plan-go, whose PR has the breaks.

**Done when:**
- `git log <release-plan-go's merge>..origin/main -- scripts/publish-release.sh tests/publish_release_test.sh` prints nothing, so that PR's table of breaks still stands. If it prints a commit, the PR moves that change to Go with a break of its own.
- Each plan step's run: text and env, taken from release.yml and run under bash -eo pipefail in a scratch clone at the last version bump and at a push with no bump, writes the same GITHUB_OUTPUT as the base's script does. The PR quotes both.
- release.yml's diff touches only the two plan steps, the two setup-go steps and comments, and zizmor is green on the PR.
- `git grep -n publish-release.sh` outside board/, docs/port-leftovers/, tests/dropped_holds_cases/ and testdata/ prints nothing.
- `go test ./internal/release ./cmd/releaseplan` passes.
