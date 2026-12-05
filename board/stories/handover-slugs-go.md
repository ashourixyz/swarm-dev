---
kind: code
status: blocked
epic: helpers-reports
risk: high
port: true
depends_on: [handover-store-methods, handover-names-go, helpers-shared-base, helpers-shared-sections]
needs: handover-store-methods: Store.ReadDir. handover-names-go: CredentialNamed and PANE_RECORD. iface.Repo.Run and the store's Lstat, Stat and ReadFile are on main (internal/iface/iface.go:22-80).; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/handover/slugs.go, internal/handover/slugs_test.go, internal/handover/testdata/slugs.json]
estimate_lines: 240
easy: false
---

# Go that nothing runs yet: handover.py's known slugs and this project's pane ids

Needs ReadDir from handover-store-methods, and CredentialNamed and PANE_RECORD from handover-names-go. Go that nothing runs yet (P10; handover-switch switches it). internal/handover gains, rule for rule:
- KnownSlugs (:92-115): the story and epic names in `git -C <checkout> log --format= --name-only -- <rel>/stories <rel>/epics`, then the board's folders now (untracked files too), then agents.tsv's 3rd column where it is set, with README dropped. KnownSlugs decides the slug exemption in CredentialNamed (:124), so an extra name copies a file named like a credential: a leak. Git runs through iface.Repo.Run with HANDOVER_GIT_SECONDS, 60 s, as the Python's git has no bound. A failed or cut git adds no name, never its partial output. git prints a non-ASCII path quoted, and the Python reads it so.
- OwnPanes (:187-199): no panes when state/ is a symlink or no folder; else each name in state/ that Readable allows, CredentialNamed first and then a regular file, read for PANE_RECORD lines.
Files are read as Python's text mode reads them: errors='replace', and \r\n and a lone \r end a line too (agents.tsv at :110-111, a pane record at :197-198).
The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/handover/testdata/slugs.json, recorded once from known_slugs and own_panes over the same trees, and the PR shows that python3 run. The trees pin git's names and dates, so the recording holds. A cut git has no Python answer, so its want is the failed git's. Cases: git history with README.md and a quoted non-ASCII path, a failed git and one cut at the bound, the board in its own repo, untracked story files, agents.tsv with short rows, an empty 3rd column, \r and \r\n lines and invalid UTF-8, pane records with CRLF, a credential-named file in state/, state/ as a symlink, a pane record line with \xa0.
A recording store wraps the store adapter in the test. It fails the test on any read of a credential-named file in state/, and on any read through state/ when it is a symlink.

From its review: 1) Move Readable (:127-133) into handover-names-go. It needs only Store.Lstat and Store.IsFile, both on main (internal/adapter/store/store.go:55, :272), so names-go keeps no dependencies. slugs-go's needs then says 'handover-names-go: CredentialNamed, Readable and PANE_RECORD', and copy-go drops Readable from its scope. Do not make copy-go depend on slugs-go: that adds a level to the chain. 2) Correct the lead's chain count to 6 and add ci-gate-go-records to it. Say plainly that the extra depth is clash-only and inherited from handover-store-methods. 3) needs: name pytext.DecodeReplace for errors='replace'. Add the CRLF and lone-CR translation to internal/pytext as an exported function, and add internal/pytext/decode.go to touches. Or give a reason for a local copy. 4) Scope: if git's stdout is not UTF-8, KnownSlugs fails (as report.gitText does), and so does the handover. In OwnPanes, a state/ that cannot be listed, or a regular pane record that cannot be read, is an error. Record both from the Python, as tracebacks with a non-zero exit. 5) The recording and the Go test both run git with GIT_CONFIG_GLOBAL=/dev/null and GIT_CONFIG_NOSYSTEM=1. KnownSlugs takes iface.Repo, and the cut-git case uses a fake Repo that returns TimedOut with partial stdout. 6) Add cases: a file named token and a folder named x.md in stories/, and a .txt path in git history. Add mutations to done_when (2): 'the board listing keeps a name that does not end .md' and 'agents.tsv is read without errors=replace'. Each should go red.

**Done when:**
- (1) The Go test passes over those cases, each answer as the Python gave it. (2) On a worktree copy without .git it goes red when README is kept, when the wrong agents.tsv column is read, when a cut git's partial output is used, and when OwnPanes reads a file before its name check (the recording store). The PR quotes the FAIL lines. (3) go test ./internal/layers/ passes. (4) go test ./... and scripts/select-tests.sh --run pass.
- Every fix its review names in the scope is covered by a case that goes red when that fix is removed.
