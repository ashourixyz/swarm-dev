---
kind: code
status: ready
epic: store-driver
depends_on: []
touches: ["internal/layers/modules.txt", "internal/layers/modules_test.go", ".github/workflows/go.yml:go.sum is absent or empty", ".github/workflows/go.yml:go list -m all names only this module", "AGENTS.md:the go.mod row"]
estimate_lines: 150
risk: high
---

# One check names every module the binaries may link, and today it names none

The rule that no outside code gets into a binary is held by two steps of go.yml, which refuse any line in go.sum and any second module in `go list -m all`.
Neither can name an exception. A go.mod that requires the SQLite driver names about 25 modules, and the binaries link 10.
This story swaps the check and lets nothing new in. `sqlite-adapter` adds the ten names.

internal/layers/modules.txt names the modules a binary may link, one path a line, `#` for a comment. It ships with no name.
TestLinkedModules in internal/layers/modules_test.go runs `go list -deps -test ./...` for the four release platforms and fails on a module the file does not name.
It is a subset check: a platform may link fewer than the file names.
For cmd/ghshim, cmd/boardonly and cmd/releaseplan it allows no module at all.
It also fails on any module that is replaced (`.Module.Replace`), an allowed one too: a replaced module keeps its name and leaves no line in go.sum, so someone else's code could pass under it.
A `go list` that fails, or that prints nothing, fails the test.
The test logs the modules of each binary.

go.yml loses its two steps. go-checks-main already runs internal/layers with -v, so that step is the one check, and it runs on a laptop too.
The go.mod row of AGENTS.md says the standard library and the modules in internal/layers/modules.txt, and no other doc is left saying more than is true.

**Done when:**

1. TestLinkedModules passes on the tree, where no binary links a module.
2. On a module the test makes, each of these gives a finding that names the module: one the file does not name, one that only a test imports, and one the file names but that a local folder replaces. Drop -test, the file's check or the replace check, and its case goes red.
3. The same made module, with the three small programs, gives a finding for a named module that one of them links.
4. A go list that fails gives a failure and never an empty pass.
5. The PR shows go-checks-main's log line for the test, and every check on the PR is green.
