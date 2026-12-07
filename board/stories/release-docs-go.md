---
kind: code
status: blocked
epic: port-release
risk: high
port: true
depends_on: [patch-rules-go, next-origin-tags, readers-exit]
needs: patch-rules-go: Deps, gitBound and Reads.PluginRepo's raw answer; next-origin-tags: origin's tag read by its peeled commit; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/release/docs.go, internal/release/docs_test.go, internal/release/testdata/docs.json, internal/release/tag.go, internal/release/tag_test.go, internal/release/testdata/tag.json, internal/release/origintag.go:uncached read export]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: the release's docs gate, its Docs: none line and its read of origin's tag

Needs patch-rules-go (port-release-gates): release.Deps, gitBound and Reads.PluginRepo, the raw answer or its failure; next-origin-tags (port-next): origin's tag read by its peeled commit (internal/release/origintag.go). Listed for the user (carve-out): it ports the docs gate. (1) Tag ports release_tag (bin/lib/merge.sh:3874-3894) rule for rule: origin's v<version> by its peeled commit, read fresh each call (as ls-remote is: if next-origin-tags exports only its cached read, this story exports the read under the cache beside it in origintag.go, one copy); no tag, unreadable, and off RELEASE_BASE, each why with the caller's hint. release-check-go reuses Tag. (2) Docs ports release_docs, docs_none, DOCS_NONE_FORMS and RELEASE_GO_CODE (:3896-3932) rule for rule. Its inputs are one struct: owner/repo, the PR body, the base branch (for the refusal text and Tag), the base commit (RELEASE_BASE, the diff's end, never the branch), the base's version, the tag (empty when release_check read none) and board_paths' lines. docs_none over the body: a trailing CR dropped, ``` fences toggled, a > quote never matching, a `- ` or `* ` bullet, an em dash, - or --, a reason of more than one byte (Go's len, as awk's length counts bytes on macOS awk and mawk) once trailing blanks and tabs go, not a <placeholder>. Then, only once docs_none has failed and no tag was given, Tag with the hint `, or give the PR body ` + DOCS_NONE_FORMS. The two `git diff --name-only <tag> <base commit>` through iface.Repo under gitBound: code over bin, commands and hooks, plus cmd, internal and go.mod in the own repo, and in every repo when PluginRepo fails, with that refusal's why. This is not patch-rules-go's own(), which reads a failed PluginRepo as foreign: the docs gate fails closed the other way (:3900-3904). A code list whose every line matches `^commands/.*\.md$`, slashes included (bash's grep, :3908), passes. Docs over README.md, AGENTS.md and docs with each board_paths line excluded, its trailing / dropped. Every refusal text as bash prints it, `--release: ` included. Unexported names start with docs or tag. Testdata recorded from the bash on a git fixture with fixed dates and identity into internal/release/testdata/docs.json and tag.json.

**Done when:**
- `go test ./internal/release/` passes, each want as the bash gave it: each accepted and refused Docs: none form, CRLF, `Docs: none — é` (accepted), code with a doc and without, commands/x.md alone and commands/sub/x.md alone (both pass), board paths excluded, the Go tree in the own repo, a foreign repo and with PluginRepo failing, a git diff that fails, no tag given and docs_none passing (Tag not called), Tag's three whys and an annotated tag.
- On a worktree copy without .git each break fails a case, and the PR quotes the FAIL lines: a fenced line accepted; the Go tree counted in a foreign repo; board paths not excluded; a failed PluginRepo read as foreign; the commands rule stopping at /; the reason counted in runes; Tag taking the tag object's SHA.
- `go test ./internal/layers/` passes: the package imports only internal/iface, internal/clock and the protected packages.
