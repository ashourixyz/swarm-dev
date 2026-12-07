---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [base-port, foundation-exit, port-lead-queue-agents]
needs: base-port: internal/base and its fetch of `+refs/heads/<b>:refs/remotes/origin/<b>`, which FetchBranch builds on in the same package.; the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [internal/base/refs.go, internal/base/refs_test.go, internal/base/testdata/refs/, internal/base/base.go:fetch, scripts/test-map.tsv:internal/base refs row]
estimate_lines: 200
easy: false
---

# Go that nothing runs yet: fetch_branch and ref_in

Needs base-port (internal/base, and its fetch of `+refs/heads/<b>:refs/remotes/origin/<b>`). New file internal/base/refs.go, rule for rule: RefIn (ref_in, bin/lib/merge.sh:4452-4454) and FetchBranch (fetch_branch, :4456-4464). FetchBranch's fetch is base-port's fetch call, reached inside the package, so base-port need export no Fetch (contradictions). Where base-port wrote that call inline, this story moves it into one function both call (internal/base/base.go:fetch), with base's tests unchanged. Git goes through iface.Repo with the caller's env (KEY=value pairs added to the process's own). FetchBranch takes a Reads value, {Bound func() (time.Duration, bool); Cut func(read string)}: before each read it asks Bound for the time that read may take, and starts no read when Bound says none is left. Cut gets `git fetch` or `git ls-remote` for a read cut or never started, as report_read names it. So a second read gets only what is left after the first, never a fresh window (codex). FetchBranch: 0 when the fetch exits 0. Otherwise, while Bound gives time, `ls-remote --exit-code -q origin refs/heads/<b>`: 2 when it exits 2, 1 for anything else, a cut or a kill included. With no time left, ls-remote never starts, Cut gets `git ls-remote`, and FetchBranch gives 1. RefIn takes one bound: 0 when merge-base --is-ancestor exits 0, 1 when it exits 1, 2 for anything else. That includes another exit, a Code below 0 (a kill, internal/iface/iface.go:75), TimedOut, or a run error. A literal port of `(( rc <= 1 ))` would read a kill as 1 (skeptic). Constant RefReadWait = 60 s, the value refs-bound gives bash's REF_READ_WAIT, which refs-switch deletes. Go testdata records the bash's results for every case the bash shows; the cut and kill cases follow the bash's rule that any status over 1 is 2. Its scripts/test-map.tsv row.

**Done when:**
- (1) The Go test, over a fake iface.Repo that gives each GitResult, passes, each want as the bash gave it: RefIn 0, 1 and 2 for a missing ref (exit 128), and 2 for a negative Code, a TimedOut run and a run error; FetchBranch 0, 2 when ls-remote exits 2, and 1 when it exits 128, is cut or is killed; a fetch cut while Bound has time asks ls-remote; with Bound giving none after the fetch, no ls-remote starts and Cut gets `git ls-remote`; with a Bound that counts down, the second read's bound is what Bound gave it, not the first read's. The caller's env reaches each GitCall. (2) On a worktree copy without .git it goes red when: RefIn gives 1 for a missing ref; a negative Code reads as 1; ls-remote starts with no time left; ls-remote reuses the fetch's bound; the env is dropped. The PR quotes the FAIL lines. (3) gofmt -l . (empty), go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
