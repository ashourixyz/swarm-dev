---
kind: code
status: ready
epic: ci-scripts-to-go
port: true
risk: high
depends_on: []
touches: [internal/boardonly/gate.go, internal/boardonly/gate_test.go, cmd/boardonly/main.go, cmd/boardonly/main_test.go, internal/release/check.go:checkCompare, internal/release/check_test.go:TestCheckCompare, AGENTS.md:cmd/boardonly and internal/boardonly layout lines]
estimate_lines: 530
---

# Write CI's board-only gate in Go, beside the bash one

**Scope:**

No needs. This adds the Go gate; no workflow runs it yet. scripts/board-only.sh and tests/board_only_test.sh stay unchanged until gate-switch-to-go. The gate is split in two so that "the base's copy judges" stays true: once this is on main, the base of each later PR holds the Go gate.

Code:
- internal/boardonly/gate.go, a rules package: scripts/board-only.sh:85-166, each verdict with its reason text. It reaches git and gh through iface.Repo and iface.CodeHost, and imports no adapter. Keep the git arguments (`diff --name-only --no-renames <base>...HEAD`) and the choice of a newer base (:88-92).
- plugin.json's compare (:107-119) is release.checkCompare (internal/release/check.go:174), which has the same Python's rules: text after the object is refused, both versions must be x.y.z, fields of any length compare exactly. Export it as CheckCompare and call it with base "main"; its refusals keep its own words. Write no second compare: json.Decoder takes text after the object, and release.VersionGT wraps past 2^63 and skips a field that is not digits.
- It reads main's CI in process: merge.CIGate(merge.Deps{Host, Getenv: always "", Stdout: a buffer, Context: a 60 s timeout}, []string{"gate", repo, base}) (internal/merge/cigate.go:79). Exit 0 is green, 1 is red, 2 waits for the next try, anything else runs everything. The bash builds ./cmd/swarm and runs `_ci-gate gate` for this.
- Constants, not settings: 240 s between tries, 5 tries, 60 s a read, at most 80 check runs and 80 statuses (POLL_DEFAULT to MAX_ITEMS_DEFAULT).
- cmd/boardonly/main.go, wiring only: gh.Host{Group: true}, git.Repo and clock.Sleep. It prints `board-only: <true|false> (<why>)`, then appends `board_only=<true|false>` to GITHUB_OUTPUT as its last act, so a crash, or an output it cannot write, exits non-zero with no verdict and fails the job. The limit of a read is a package variable that only its test sets.

Leave out, as nothing needs it in Go: the four GATE_ overrides (:73-79, :120-123, only the bash test sets them), the timeout program (:124), the SWARMDEV_BIN lookup and the go build (:127-138), the time cap (:149; five reads of at most 60 s and four waits bound it already), and the own-files list (:97; those files are outside board/, so they run everything anyway, with the reason `<path> is outside board/`).

Cases of tests/board_only_test.sh:
- Go covers: 250 check runs judged in two reads (:229-233) by TestGateBoundsItsReadsPast100CheckRunsWithHeadsVerdict (internal/merge/gate_test.go:117). A hung or TERM-deaf gh killed with what it started (:242-247) by TestLeadBasesHungGhGroup (cmd/swarm/lead_bases_test.go:380), which runs gh.Host with Group. The compare's edges by TestCheckCompare (internal/release/check_test.go:490).
- To internal/boardonly/gate_test.go, on a real git repo in t.TempDir: each diff verdict (:132-147); a change to ci.yml, cmd/boardonly/main.go or internal/boardonly/gate.go runs everything (:149-158); a later main merged in, GitHub's merge checkout, and a stacked base (:160-186); plugin.json with another field changed, a bad version, an older one, no JSON, deleted (:257-266), and, new, with text after the object.
- To the same file with a fake code host and sleep, each with its verdict, reason, count of gh reads and count of sleeps: :214-228, :234-235, :250-253, and a read cut at its timeout.
- To cmd/boardonly/main_test.go, new: the program run whole (os.Args[0] started again, as cmd/swarm's runMain does) with a stub gh on PATH, written under syscall.ForkLock: a version-only release on a green main writes board_only=true; a board-only PR writes board_only=true with no gh call; a GITHUB_OUTPUT it cannot write exits non-zero. And in process, with a short limit, a gh that hangs gives board_only=false.
- Nothing left to check once the gate is Go: :236-241, :248-249, :254-256, :420-461.
- :268-418 (the workflows) belong to gate-switch-to-go.
AGENTS.md's layout list gains internal/boardonly/, and cmd/boardonly/ above cmd/swarm/ (release-plan-go adds its line below cmd/ghshim/, so the two do not conflict).

**Done when:**
- `go test ./internal/boardonly ./cmd/boardonly ./internal/layers ./internal/merge ./internal/release` passes, and none of them says `no test files`.
- The PR has a table of breaks, each red in both tests/board_only_test.sh and the Go test: drop --no-renames; drop the board README arm (:99); drop the newer-base step (:88-92); take a version that is not greater; skip the compare of plugin.json's other fields; take red as waiting; skip the re-read of main's tip (:163-165); raise the 80-item limit. Each break is made twice, once in the bash script and once in the Go, in a copy of the worktree without .git; the PR quotes both FAIL lines.
- Three breaks in Go alone, each red in cmd/boardonly's or internal/boardonly's test: take text after plugin.json's object; pass the program no sleep or no code host; exit 0 when GITHUB_OUTPUT cannot be written.
- Both gates, run in a scratch clone, give the same verdict and reason on four merged PRs: a board-only one, one that changes a board README, a mixed one and a version bump. HEAD is the squash commit, BASE_SHA its parent, GITHUB_EVENT_NAME=pull_request, GITHUB_REPOSITORY the repo, GITHUB_OUTPUT a temp file, and refs/remotes/origin/main set to that parent, or both only say the diff is empty. The one difference allowed is `is the gate's own` against `is outside board/`.
- The fast path runs for real, read-only: in that clone, with main's CI green, commit a version-only bump on main's tip, set BASE_SHA and refs/remotes/origin/main to that tip, and both gates write board_only=true with the same reason. The PR quotes both.
- `go list -deps ./cmd/boardonly | wc -l` prints under 140 (./cmd/swarm prints 401), so the build each CI job will make stays small.
- The PR changes no workflow and no file under scripts/ or tests/.
