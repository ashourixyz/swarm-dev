---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing unmerged: iface.Repo, report.Git.GitFetch, report.PRKey and the store's ReadFile and IsFile are on main.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/dataset/git.go, internal/dataset/git_test.go, internal/dataset/testdata/git.json]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: dataset.py's git reads (the planned story text and each PR's diff), in internal/dataset

Go that nothing runs yet (P10; dataset-switch switches it). New rules package internal/dataset, with its package comment, gains dataset.py's git rules, rule for rule:
- Git (:9-11): stdout, or '' when git fails; DefaultRef (:13-14);
- the fetch once per repo top (:16-25), through report.Git.GitFetch, with its stderr line when it fails;
- Planned (:27-37): the oldest first-parent commit that added stories/<slug>.md, fetched first, else the board's file now;
- DiffOf (:51-79): from gh's merge commit; a rebase told by its commits' first lines against gh's headlines, where a cut headline ends with …; a squash or merge against its first parent; the `(#N)` and `Merge pull request #N` fallback; the board's own story and epic files left out; none and none when git cannot.
Git runs through iface.Repo.Run. dataset.py's git calls have no bound, so DATASET_GIT_SECONDS, 60 s, and a cut answers as a failing git does. The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/dataset/testdata/git.json, recorded once from dataset.py over the same git fixtures, one SWARM_PRS row per case (inputs.text, diff_lines and diff_files), and the PR shows that python3 run. The test builds each fixture repo with git's names and dates pinned, so its commits are the ones recorded. Fixtures: a squash, a merge commit, a rebase of three commits, a rebase whose headline gh cut, a merge sha not on the branch, a subject over two lines, a board in a subfolder of the repo, a shallow clone.

**Done when:**
- (1) The Go test passes over those fixtures. (2) On a worktree copy without .git it goes red when DiffOf counts the story's own file, when a rebase is diffed against its first parent only, and when a second Fetch of the same top fetches again. The PR quotes the FAIL lines. (3) go test ./internal/layers/ passes. (4) go test ./... and scripts/select-tests.sh --run pass.
