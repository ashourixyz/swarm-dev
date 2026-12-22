---
story: release-check-switch
kind: stage
---

# merge --release's version check and base-move check run in Go

release_check and release_moved now run the binary's `_reader release-check` and `_reader release-moved` (cmd/swarm/reader_release.go, internal/release's Check and Moved) through release_reader, where bash read the PR's body itself.
release_check ran `gh pr view <pr> --repo <repo> --json body | json ...` with gh on the left of a pipe, which the run places as a background step of its own.
The Go makes the same call, with the same arguments, in the foreground, after the release PR's plugin.json reads (and the patch gate's reads, for a patch) and before the grant's.
So on every fixture that reaches the body read it moves from its own step to calls:fg.

bash read plugin.json through pr_contents, whose binary passed gh's own error to stderr.
The Go reads gh's failure as gh unable to read the file, as bash's exit code did, and prints only the refusal line, which names it.
So on fx_merge_readers_release_head_500 gh's `Server Error (HTTP 500)` line is gone from stderr.

On fx_release_docs_line_e_acute, release-docs-switch's entry already brings the base's calls to the head's CI reads, so the body read's one insertion covers it here as on the other fixtures.
macOS's bash 3.2 printed `view: unbound variable` from release_grant's EXIT trap, and its Python 3.9 a traceback of its own, and the parents' entries name CI's bash 5 and Python 3.14 output instead, so no hunk is here for them.
The merge routes fixtures (tests/diff_fixtures_merge_routes.sh, added after this story merged) cross the same change, so the tag run against a tag before this story covers it here.

## release_check_key_order calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_check_key_order calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_check_nan calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_check_nan calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_tag_annotated calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_tag_annotated calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_moved calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_moved calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=0fb128ede83c762d57849e5e1b1179272054a374
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_foreign calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json body] gh pr view 7 --repo o/r --json body

```diff
-gh pr view 7 --repo o/r --json body
```

## release_docs_foreign calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json body
```

## release_docs_commands calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_commands calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_commands_sub calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_commands_sub calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_board calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_board calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_doc calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_doc calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_no_repo calls:[bash <root>/plugin/bin/gh-shim/gh pr view 7 --repo o/r --json body] gh pr view 7 --repo o/r --json body

```diff
-gh pr view 7 --repo o/r --json body
```

## release_docs_no_repo calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json body
```

## release_docs_no_tag calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_no_tag calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_no_tag_line calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_no_tag_line calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_plain calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_plain calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_dash calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_dash calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_star calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_star calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_crlf calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_crlf calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_e_acute calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_e_acute calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_fence calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_fence calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_quote calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_quote calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_placeholder calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_placeholder calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_one_letter calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_docs_line_one_letter calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_none calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_none calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_no_hld calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_no_hld calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_draft calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_draft calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_granted calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_granted calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_unreadable calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_unreadable calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_merge_commit calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_merge_commit calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_branch_merge calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_branch_merge calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_epic_gone calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_epic_gone calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_board_state calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_board_state calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_gh_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_grant_gh_fails calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_go_docs calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_go_docs calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_port_listed calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_port_listed calls:fg

```diff
 gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_fix_true calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_fix_true calls:fg

```diff
 gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_fix_main calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_fix_main calls:fg

```diff
 gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_dependabot calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_dependabot calls:fg

```diff
 gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_renovate calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## gate_release_renovate calls:fg

```diff
 gh pr list --repo ashourixyz/swarm-dev --state merged --search merged:\>=2026-10-31 --json number\,headRefName\,mergeCommit\,author --limit 1000
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## retro_release_done calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## retro_release_done calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## merge_readers_release_file calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## merge_readers_release_file calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## merge_readers_release_head_500 stderr

```diff
-gh: Server Error (HTTP 500)
```

## release_confirm_lacks_file calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_lacks_file calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_not_uploaded calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_not_uploaded calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_draft calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_draft calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_pre_behind calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_pre_behind calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_pre_ahead calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_pre_ahead calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_pre_unread calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_pre_unread calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_no_tag calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_no_tag calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_later_tag calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_later_tag calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_off_base calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_off_base calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_ahead_off_base calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_ahead_off_base calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_queue_later_tag calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_confirm_queue_later_tag calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_not_own calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo o/r --json body] gh pr view 7 --repo o/r --json body

```diff
-gh pr view 7 --repo o/r --json body
```

## release_upgrade_not_own calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/o/r/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo o/r --json body
```

## release_upgrade_ci_red calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_ci_red calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_no_install calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_no_install calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_two_installs calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_two_installs calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_market_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_market_fails calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_no_copy calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_no_copy calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_not_run calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_not_run calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_cut_short calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_cut_short calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_list_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_list_fails calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_moves calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_upgrade_moves calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_parent_other calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_parent_other calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_parent_no_fetch calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_parent_no_fetch calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_parent_unread_log calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_parent_unread_log calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_parent_unread_gh calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_parent_unread_gh calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_queue_read_fails calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_queue_read_fails calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_queue_warning calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_queue_warning calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_queue_no_entries calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_queue_no_entries calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_queue_other calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_queue_other calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_queue_101 calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## release_queue_101 calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## merge_release_queue calls:[bash <tree>/bin/gh-shim/gh pr view 7 --repo ashourixyz/swarm-dev --json body] gh pr view 7 --repo ashourixyz/swarm-dev --json body

```diff
-gh pr view 7 --repo ashourixyz/swarm-dev --json body
```

## merge_release_queue calls:fg

```diff
 gh api -H Accept:\ application/vnd.github.raw repos/ashourixyz/swarm-dev/contents/.claude-plugin/plugin.json\?ref=1111111111111111111111111111111111111111
+gh pr view 7 --repo ashourixyz/swarm-dev --json body
```
