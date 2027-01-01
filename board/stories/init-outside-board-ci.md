---
kind: code
status: ready
fix: true
depends_on: []
touches: ["internal/initproject/repo.go:CI", "internal/initproject/repo_test.go:the board outside the repo"]
estimate_lines: 60
easy: true
---

# init names the .swarm/ check for a repo whose board is outside it

`swarm.sh init` in a repo that has its own workflows prints the steps to add to them: the board-only gate, and the one that refuses files under `.swarm/`.
With a board outside the repo it prints only `left   .github/workflows (it exists)` (`Repo.CI` in `internal/initproject/repo.go`), so the user is never told of the second step, which such a repo needs just as much.
The gate is rightly left out there.

**Done when:**

1. With workflows of its own and a board outside the repo, `init` prints the step that refuses files under `.swarm/`, and nothing about the board-only gate. Nothing is written to the workflows.
2. A test holds the exact lines, and the case of a board inside the repo prints what it does today.
3. A second run prints the same and changes nothing.
