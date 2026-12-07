---
kind: code
status: blocked
epic: port-guard
risk: high
port: true
depends_on: [readers-exit, port-merge, port-upgrade]
needs: the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: [internal/guard/checkout.go, internal/guard/checkout_test.go, internal/guard/testdata/checkout.json]
estimate_lines: 300
easy: false
---

# Go that no hook runs: the guard's bounded git, its project lookup, and the files a checkout or reset would overwrite

Needs no story. risk high: the merge guard. internal/guard/checkout.go reaches git only through iface.Repo.Run and files only through iface.Store (P5). git: `git -C <d> <args>` with LC_ALL=C added. Every call takes gitBound, a named constant of 10 s: the Python bounds no git, and hooks.json gives the guard no timeout, so a hung git would stall every Bash call. A git that exits non-zero or cannot start reads as the Python's None. A call the bound cuts (GitResult.TimedOut) is no failed git: it returns ErrGitBound, which every caller passes up, and pg-run-go makes the guard answer that it cannot judge, so the hook refuses by word (fail closed, the lead's call; contradictions). Output that is not UTF-8 is an error whose PyClass() is UnicodeDecodeError, as text=True raises past git()'s except. git_dirs, main_checkout, swarm_dir and project are the Python's rule: one `rev-parse --path-format=absolute --show-toplevel --git-common-dir`, both paths made physical through Store.RealPath, and the main checkout as the common dir's parent plus the cwd's part under the top. Fewer than two lines is an error whose PyClass() is ValueError, as the unpack raises. It is not internal/retro's MainCheckout from retro-reads-go, which is swarm.sh's two-call rule with no real paths and a 30 s bound (contradictions). A cwd that does not exist still walks up from its cleaned path, as os.path.realpath allows. status, overwrites (UNMERGED skipped, a staged change only when asked) and drops_changes (with its `rev-parse --verify --quiet <w>^{tree}`). A status line the Python's indexing raises on is an error with that class, so the fail-open rules let the call through (merge_guard_test.sh's oddgit case). displaced: ls-files -z and ls-tree -r -z; a folder at a file's path (Stat, not a symlink by Lstat); a file at one of its folders; one `git hash-object -- <path>` per same-path file, where a failed hash counts as other content. Wave 1 shares the package with six other stories: every test helper and fake this story adds is named for its file, and it uses none from a story it does not depend on. Its fakes are checkoutRepo and checkoutStore, each embedding its interface so it implements only what the tests call; pg-loss-rules-go reuses them. Go tests over internal/guard/testdata/checkout.json, the git outputs and wants recorded from the Python. The PR body carries the recording script verbatim and names the python3 version it ran. Break points: hash-object batched into one call; a symlink to a folder counted as a folder; overwrites counting a conflicted path; a call the bound cuts read as a failed git.

**Done when:**
- (1) go test ./internal/guard/ passes, each want as the Python gave it, and a cut-short git in git_dirs, status and displaced each gives ErrGitBound; gofmt -l . prints nothing; go vet ./... and go test ./internal/layers/ pass, the deadline and protected checks among them; every Repo.Run call sets Bound to gitBound. (2) The recording script, rerun on the PR's base tree, writes testdata/checkout.json byte for byte. (3) On a copy of the package, each break point turns a named case red; the PR quotes the FAIL lines.
