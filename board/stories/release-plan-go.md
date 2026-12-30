---
kind: code
status: ready
epic: ci-scripts-to-go
port: true
risk: high
depends_on: []
touches: [internal/release/publish.go, internal/release/publish_test.go, cmd/releaseplan/main.go, cmd/releaseplan/main_test.go, AGENTS.md:cmd/releaseplan layout line]
estimate_lines: 560
---

# Write the release's plan in Go, beside publish-release.sh

**Scope:**

No needs. scripts/publish-release.sh only reads: release.yml's own steps draft, attach, publish and move. This adds its plan in Go, which no workflow runs yet. release.yml, the script and its test stay unchanged until release-switch-to-go, whose merge is the user's yes.

Code:
- internal/release/publish.go: the script's plan (:23-236), each decision in its order and each line word for word, but for one arm: Deps.Files (confirm.go:403) reads the nine file names, and its own words replace the script's at :158-168. git goes through Deps.Git, gh through iface.CodeHost. Reuse confirmUploaded (:238), TagVersion for a version's shape, and checkFields with checkAbove (check.go) for `greater`, never VersionGT, which wraps past 2^63. Read gh's answers with merge.Loads; the releases' answer may be several arrays one after another, as jq -s takes them.
- A 404 is an answer only on the tag and branch reads: gh exits 1 with `HTTP 404` on stderr. Any other failure refuses with the first line of gh's stderr. Give the gh reads no timeout: the job's timeout bounds them today.
- cmd/releaseplan/main.go, wiring only. It reads REPO, SHA, BEFORE, REF (default prerelease) and GITHUB_OUTPUT, and runs `bash scripts/build.sh --list` through store.Files' ReleaseContract. On success it appends one steps= line, and tag= unless the steps are none. On a refusal, or an output it cannot write, it says why on one line and exits 1.
- AGENTS.md's layout list gains cmd/releaseplan/, below cmd/ghshim/.

Cases of tests/publish_release_test.sh. Go covers none today. All go to internal/release/publish_test.go as one table with a fake code host that fails a call it has no answer for, each case checking the steps, the exact line and the gh calls made:
- no bump plans none with no gh call (:152-155); a bump plans every step, with the four reads in order (:157-163); BEFORE all zeros or empty (:164-167); the branch at or past the commit drops move (:169-174);
- version refusals with no gh call: 1.2, lower, a trailing newline, empty (:176-186);
- tag refusals: annotated, on another commit, at the commit with no release or only a draft (:188-201);
- finishing a failed run: published with all nine files (:203-216), a draft on page 1 or 2 (:236-248);
- release refusals: a file missing or not uploaded, published with no tag, a draft at another commit, two drafts, a diverged branch (:218-233, :249-264);
- a missing or diverged branch, each failed read, a 404 on the releases (:266-296).
The script refuses in arms its test never reaches. Add a case for each, with the exact line and no steps: a branch answer that names no commit (:107); a compare status it does not know (:115); a tag answer that names no object (:127); a releases answer that is no list, and a release with no true or false draft (:142-147); build.sh --list failing, and naming no asset (:158-168); assets it cannot read (:180); a bad SHA, REPO and REF (:201-204); a plugin.json it cannot read at SHA (:206).
To cmd/releaseplan/main_test.go, one run of the program each, with stub gh written under syscall.ForkLock: GITHUB_OUTPUT's exact lines on a plan; an empty file and exit 1 on a refusal; exit 1 and the refusal line when GITHUB_OUTPUT cannot be written (:67).

**Done when:**
- `go test ./internal/release ./cmd/releaseplan ./internal/layers` passes.
- The PR has a table of breaks, each red in tests/publish_release_test.sh and in the Go test: take an annotated tag; take a tag on another commit; skip the uploaded check on the nine files; finish a draft of another commit; take two drafts; take a diverged branch; keep move when the branch is at the commit; read only the first page of releases; take a 404 on the releases as none; call gh on a push with no bump. Each break is made twice, once in the bash script and once in the Go, in a copy of the worktree without .git; the PR quotes both FAIL lines.
- One break in the Go for each added refusal case, with its FAIL line, among them an unknown compare status read as `drop move`, and an unwritable GITHUB_OUTPUT that exits 0.
- Dry run, read-only, with GITHUB_OUTPUT a temp file: the bash and the Go plan write the same lines and print the same text against the real repo in each of these, and the PR quotes both. (1) The last three version bumps (SHA the bump commit, BEFORE its parent) and three pushes with no bump: none. (2) Three bumps again with REF=stable, which is behind v0.51.0 to v0.51.2 on 2026-12-30: `move` and tag=. (3) A scratch branch pushed to origin with one version-only commit to 0.99.0 on main's tip: `draft attach publish move` and tag=v0.99.0. No workflow runs on a push to it, and it is deleted after.
- Nothing is drafted, tagged or moved: `gh release list`, the tags and the prerelease and stable branches are the same before and after.
- The PR changes no workflow and no file under scripts/ or tests/.
