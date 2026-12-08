---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [internal/adapter/git/signer_test.go:stubSigner]
estimate_lines: 40
easy: true
---

# The signer tests write their stub program so a parallel test's fork cannot hold it open: no more "text file busy"

On 2026-12-08 main's go-checks went red at e3fec09 (https://github.com/ashourixyz/swarm-dev/commit/e3fec09d3b873eab7d88d3d7c1ca231f68f3b89a, run 48084807403 attempt 1): `TestRunSignerKillsProgramPastBound` failed with `fork/exec /tmp/.../signer: text file busy`. The user caught it; a rerun passed. The signer tests run in parallel (`t.Parallel`), and `stubSigner` writes an executable and then runs it. If another test forks while the file is still open for writing, the child inherits that write descriptor, and Linux refuses to exec the file (ETXTBSY; golang/go#22315).

Fix the test helper, not the code under test: `stubSigner` writes the script to a temporary name in the same folder, closes it, then renames it into place (or, if a rename is not enough, retries the exec on ETXTBSY a few times with a short back-off). No production file changes.

**Done when:**
- `go test -count=50 -run 'TestRunSigner' ./internal/adapter/git/` passes on a Linux runner (or a container), quoted in the PR, where main fails it now and then.
- The helper's comment names the ETXTBSY race and the Go issue.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says): with the old helper, the `-count=50` run shows at least one text-file-busy failure, quoted.
