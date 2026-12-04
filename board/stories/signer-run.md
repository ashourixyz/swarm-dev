---
kind: code
status: blocked
epic: helpers-panes
risk: high
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: iface.Repo and the git adapter are on main.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/iface/iface.go:Repo, internal/iface/iface.go:SignerCall and SignerResult, internal/adapter/git/git.go:package comment, internal/adapter/git/signer.go, internal/adapter/git/signer_test.go, internal/merge/dropped_reads_test.go:Repo doubles, cmd/swarm/dropped_test.go:Repo doubles]
estimate_lines: 170
easy: false
---

# The repo runs git's signer programs in a process group it kills at the bound, and finds a program on PATH

No deps. Add to iface.Repo two methods and their two types, beside GitCall and GitResult. RunSigner(call SignerCall) (SignerResult, error) runs call.Argv in call.Dir: git, or a signer program git names, with no stdin and stderr dropped, in its own process group. It kills the group at call.Bound (SIGN_SECONDS, 5 s), as sign_call does (panes.py:203-221). Its result has the exit code, stdout and whether the bound cut the run; a program that cannot start is an error. LookPath(name string) (string, error) gives a bare name's path on PATH, as shutil.which finds it (panes.py:253). Repo.Run kills git alone (internal/adapter/git/git.go:35-37), so the probe's own git calls go through RunSigner too. A program read from git config is no literal, so its start line ends `// no-timeout: <reason>`, naming the group-kill bound (internal/layers/deadline_test.go). The adapter's package comment says it also runs the signer programs git names. Update every Repo test double: internal/merge/dropped_reads_test.go's droppedRecorder, droppedFake, droppedCopies and droppedScript (:103-139) gain both methods, each failing its test when called, never passing a call on to a real signer. Any double a PR merged since adds gets the same, and the PR names each. Nothing calls the methods yet. Edits no line of iface.go outside Repo and its two new types; the package comment names no interface's methods (internal/iface/iface.go:5).

From its review: (a) start each run with SysProcAttr.Setsid, as start_new_session does, and kill -pid at the bound. Add a test that the child is a session leader (its session id is its own pid). (b) Add to (1) a program that itself runs past the bound and is cut and killed. Add to (2) a mutation that bounds only the read. (c) Bound <= 0 is an error, as Run's errBound. Test it and make it a mutation. The method doc says it is only for git and the signers git names. (d) Add cmd/swarm/dropped_test.go:Repo doubles to touches. Name https://github.com/redscaresu/swarm-dev/pull/1229: whichever PR merges second gives droppedPanics and droppedBadPath both methods, each failing when called. (e) Say what LookPath does with exec.ErrDot (not found, so unknown) and with PATH unset. Test an empty PATH entry, and name the difference from shutil.which in the PR's Python-to-Go map, or in the stage's allow entry if output changes. (f) Say that an empty Dir runs in the caller's cwd, as sign_call does, and that sign-blocked-binary passes it empty, or drop Dir. Test it. (g) Say that RunSigner gives raw stdout, and that sign-go owns the text-mode reading (newlines and replacement).

**Done when:**
- (1) Adapter tests: RunSigner gives a quick program's exit code and stdout, with no stdin and its stderr dropped; it kills, at the bound, a grandchild the program left running, and says the bound cut it; a program that does not exist is an error. LookPath finds a stub on PATH and fails for a missing name. (2) On a worktree copy without.git, a test goes red with the kill sent to the child alone, and with the cut flag never set. (3) internal/layers' process-start and deadline checks pass, and go vet./... and go test./... pass with the doubles' new methods.
- The signer starts with SysProcAttr.Setsid, and a test shows the child is a session leader (its session id is its own pid).
- A program that itself runs past the bound is cut and killed, and a mutation that bounds only the read goes red.
- A bound of zero or less is an error, tested, and its removal goes red as a mutation.
- An empty PATH entry and an unset PATH each give the result the scope names, tested.
