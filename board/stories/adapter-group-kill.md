---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [signer-run, finished-binary, readers-exit, port-wait-pr]
needs: signer-run: the group start and kill in internal/adapter/git/signer.go, which the git adapter's Run reuses. finished-binary: its edit of internal/adapter/git/git.go:Run (stdin), which this edits after.; the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/adapter/git/git.go:Run group kill, internal/adapter/git/git_test.go:group cases, internal/adapter/gh/gh.go:Run group kill, internal/adapter/gh/gh_test.go:group cases]
estimate_lines: 160
easy: false
---

# The git and gh adapters kill a call's whole process group at its bound, as within does

Needs signer-run's group start and kill (internal/adapter/git/signer.go) and finished-binary's edit of the git adapter's Run. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: every Go git and gh call runs through these two adapters. bash's within kills the whole child group (bin/lib/merge.sh:2757), but Repo.Run kills git alone (internal/adapter/git/git.go:37) and CodeHost.Run gh alone (internal/adapter/gh/gh.go:40). So a ported fetch, ls-remote, push or signed commit that times out can leave a child running (git-remote-https, ssh, gpg). Repo.Run and CodeHost.Run start their child in a process group of its own and kill the group when the bound or the context ends, keeping Env, stdin and stderr as they are. The git adapter reuses signer-run's group start and kill in its own package. The gh adapter holds the same few lines, since no adapter may import another (internal/layers/imports_test.go:94). Output does not change; the iface types do not change.

**Done when:**
- Go tests in both adapters: a stub git and a stub gh on PATH that start a sleeping child and outlive the bound leave no process of that group alive once Run returns; a context cancelled mid-run does the same; Env, stdin and the last stderr line come back as before.
- Each goes red on a worktree copy without .git with the group start dropped; the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
