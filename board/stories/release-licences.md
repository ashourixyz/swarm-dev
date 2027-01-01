---
kind: code
status: blocked
epic: store-driver
depends_on: [sqlite-adapter]
needs: "sqlite-adapter (go.mod's require block, which names the modules)"
touches: ["scripts/build.sh:list", "scripts/build.sh:build", "internal/stable/answers.go:ParseContract", "internal/stable/answers_test.go:answersTestContract", "internal/stable/answers_test.go:TestParseContract", "internal/stable/build_script_test.go:buildScriptGo", "internal/stable/build_script_test.go:the licence file", "internal/release/confirm.go:Files", "internal/release/confirm_test.go:the licence file", "internal/release/publish_test.go:the licence file", ".github/workflows/release.yml:dist/ holds what scripts/build.sh --list names", ".github/workflows/release.yml:Attach the binaries and the checksums file", ".github/workflows/go.yml:The build contract", ".github/workflows/build-check.yml:dist/ holds what scripts/build.sh --list names", "docs/reference-merging.md:Releases", "docs/reference-merging.md:The build check", "docs/reference-merging.md:Publishing a release", "internal/stable/stable.go:the release files", "internal/stable/stable_test.go:the licence file", "internal/stable/build_script_test.go:TestBuildScriptBuild", "internal/release/publish_test.go:publishContract", "cmd/swarm/moved_merge_gates_test.go:the nine files", "cmd/swarm/moved_merge_after_test.go:the nine files", "cmd/swarm/moved_merge_rules_test.go:the nine files", "commands/swarm.md:its nine files", "docs/lead-by-hand.md:Cutting a release by hand", "docs/reference-merging.md:Commands"]
estimate_lines: 270
risk: high
---

# Each release carries every licence file of each module it links

Needs from sqlite-adapter: go.mod's require block, which gives `go list -deps` the modules to read licences from. Before it there are none.
scripts/build.sh writes one more file, THIRD-PARTY-LICENSES. For each module that `go list -deps` links into cmd/swarm or cmd/ghshim on any of the four platforms, it holds a heading with the module, its version and the file's path, then the file's text. The files are those whose name holds LICENSE, LICENCE, COPYING, COPYRIGHT, NOTICE or PATENTS in any case, anywhere in the module but under testdata/, and that are no .go file. The driver has renamed its own SQLite licence once. mathutil has one in a subfolder, memory has four and golang.org/x/sys has a PATENTS.
Run `go list` into a variable for each platform and check its exit, since a loop over `$(go list ...)` swallows a failure. The build fails, with no SHA256SUMS written, when go list fails, when cmd/swarm links no module, or when a linked module has no such file. The checks of dist/ refuse an empty file.
--list gains one line, `licences<TAB>THIRD-PARTY-LICENSES`, and still runs no go. SHA256SUMS keeps naming the binaries alone, since bin/binary.sh and the attestation read it so.
Each reader of --list learns the line. ParseContract (internal/stable/answers.go) keeps the name in its Contract, and `swarm.sh stable` refuses a release that lacks the file or has not finished uploading it (internal/stable/stable.go). Files (internal/release/confirm.go) skips a kind it does not know, so without this change a release that lacks the file counts as whole.
The four checks that dist/ holds what --list names: release.yml's two jobs, go.yml's build contract step and build-check.yml. release.yml's upload loop takes the file too.
docs/reference-merging.md, commands/swarm.md (`its nine files`) and docs/lead-by-hand.md say so where they list or count a release's files. AGENTS.md needs no change after sqlite-adapter. Three fixtures give a fake release of nine files and go red: they gain the tenth.

**Done when:**

1. A build script test with a stub go that names two module folders finds each licence file's whole text under its module and version, one in a subfolder and a LICENSE-3RD-PARTY.md among them, and none from testdata/. Match LICENSE alone and it goes red. A file named SQLITE-LICENSE is found too. A module with no licence file, a go list that fails and a cmd/swarm that links no module each fail the build and leave no SHA256SUMS.
2. The PR quotes the headings of the file the real scripts/build.sh made: every module TestLinkedModules logs for the two programs, with four files for modernc.org/sqlite and two for modernc.org/libc.
3. A publish test: a published release that lacks the file is refused by plan, and the line names it. Leave the kind out of Files and it goes red.
4. TestBuildScriptListNoGo and TestParseContractReal pass with the new line, and `swarm.sh stable`'s tests pass.
5. release.yml runs only on main, so the builder runs its check step's and its upload loop's shell on a real dist/ with GNU find, since macOS's has no -printf, and with gh a stub, and quotes the ten names it would upload. The step exits 0 on the whole dist/ first, and then exits 1 with its `does not hold exactly` line once THIRD-PARTY-LICENSES is gone, and again when it is empty. The build contract step is green on the PR.
6. `swarm.sh stable` prints no command that moves the ref for a release that lacks the file, and none for one whose file has not finished uploading. Leave the name out of Contract and it goes red.
