---
kind: code
status: blocked
epic: port-board-readers
risk: high
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/protected.go, internal/merge/protected_test.go, internal/merge/protected_bash_test.go, internal/layers/protected_test.go:protectedDirs]
estimate_lines: 260
easy: false
---

# The protected-path lists and the own-repo answer are Go rules in internal/merge, with a test per path

Against main at d928fe2f. A package with no caller yet. Add internal/merge/protected.go. It carries three lists exactly from bin/lib/board.sh:2540-2580: the every-repo list (`.claude/`, `.github/`, `hooks/`, and a root-only Makefile, GNUmakefile or makefile), OWN_PROTECTED (internal/guard/, internal/merge/, internal/release/, internal/agentenv/, internal/layers/, .claude-plugin/), and OWN_CODE as a named subset (OWN_PROTECTED minus .claude-plugin/), which merge_protected = code merges unheld. OwnRepo(repo, pluginRepo string, ok bool) gives one of three states: own, not own, unknown (plugin_repo could not answer); it lower-cases repo, as own_repo does. It is the one copy, which pr-hld-go and protected-switch reuse. Protected(paths, own state, anyCase) returns the protected paths in order; unknown counts as own (fails closed). The any-case form is protected_hold's. OwnDir(path, anyCase) and CodeDir(path, anyCase) answer own_unknown's and the code filter's questions. Whole directories with their trailing slash, so internal/guardian/x and internal/layersx/y are none. It imports only iface and clock. Tests: a table with one named case per entry and per case form. Named cases: unknown own-repo holding an own dir in a foreign repo; any-case holding Hooks/x.sh and INTERNAL/Merge/x; case-sensitive leaving Hooks/x.sh alone; negatives internal/guardian/x, internal/layersx/y, sub/Makefile and docs/hooks/x; every OWN_CODE dir in the own list; .claude-plugin/ not in OWN_CODE. Make internal/layers' check exact: protectedDirs equals the Go own list minus internal/layers/ and .claude-plugin/, both ways. Until protected-switch deletes the bash lists, a comparison test in the style of frontmatter-compare (internal/merge/protected_bash_test.go) runs bash's protected_paths, own_repo and OWN_CODE filter on the same candidate paths, both forms and all three own states, and fails on any difference. It skips with a message once board.sh has no protected_paths, and protected-switch deletes it. Unexported package-level names start with protected: other stories add files to internal/merge at the same time.

**Done when:**
- `go test ./internal/merge/ ./internal/layers/` passes, with every named case above. The comparison test passes against main's bash, and fails when OWN_CODE in board.sh drops a dir. The PR body has a FAIL line from a worktree copy for each of 3 mutations: an entry dropped from the Go list, unknown treated as not own, and the any-case form made case-sensitive. Adding a dir to the Go own list that protectedDirs lacks fails the layers test, and the PR body shows that FAIL too.
