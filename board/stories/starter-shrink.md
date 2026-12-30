---
kind: code
status: blocked
epic: go-starter-tests
risk: high
depends_on: [starter-first-call-tests, starter-run-tests, starter-fetch-tests, wrapper-gate-tests, guard-no-binary-rule]
needs: starter-first-call-tests, starter-run-tests, starter-fetch-tests: their internal/starter cases, which hold the rewrite, and their deletions, since the bash tests call functions this story removes. wrapper-gate-tests: wrapper_test.go, which holds the rewrite of bin/gh-shim/gh. guard-no-binary-rule: hook_test.go, which holds the names the hook calls in bin/binary.sh, and its deletion of merge_guard_test.sh, which pins binary_find's words.
touches: [bin/swarm.sh, bin/binary.sh, bin/gh-shim/gh, internal/starter/version_test.go, internal/plugin/bash_compare_test.go, internal/plugin/plugin.go:package comment, internal/plugin/plugin_test.go:comments, tests/config_test.sh:plugin_version cases, docs/running.md:What each line means, docs/reference-models.md:the bin/binary.sh:188 line, docs/port/README.md:the starter's part, cmd/swarm/stable_reads.go:comments, cmd/swarm/update.go:comments, internal/adapter/herdr/plugin.go:comments, internal/adapter/store/stable_store.go:comments, internal/release/confirm.go:comments, internal/stable/answers.go:comments, internal/stable/stable.go:comments]
estimate_lines: 540
---

# Cut the starter in bin/ from about 1,110 lines of bash to about 430, with every check kept

**Scope:**

bin/swarm.sh (171 lines), bin/binary.sh (880) and bin/gh-shim/gh (60) go to about 80, 315 and 35. High risk: this is the check on a release binary before it runs. No behaviour goes but the wording of a line and the lines about --list. internal/starter's tests and cmd/ghshim/shim/wrapper_test.go hold it. This story deletes no bash test file.
458 of the 1,111 lines are comments or blank, and 653 are code; both shrink. Keep one header a file: what it does, and why each part cannot be Go: it runs before there is a binary, or is what finds it.
bin/binary.sh:
- The asset names, checksum file and signer become constants. What reads scripts/build.sh --list goes: binary_copy_lists (:643), the parsing in binary_download (:776) and binary_fetch_steps (:479), binary_is_shim (:452). scripts/build.sh does not change; the four-platform and signer cases in internal/starter hold the constants equal to its --list.
- The version from plugin.json is checked against BINARY_NAME_RE before any gh call; today only binary_attest checks it (:246), after the download.
- A failed build names go.mod's Go version, as docs/running.md says. The probe of the installed Go (binary_go_older, :294) goes: go build says that itself.
- Kept as they are: binary_within's perl (:150), which bounds gh, has its own process group and stops the whole group; it is the one accepted exception (scripts/lint's KEPT_CALLS, AGENTS.md), as macOS has no timeout(1). SHA-256; gh attestation verify with the repo, signer, tag commit and refs/heads/main; the refusal of an annotated tag; the line that names both commits (binary_attested_at, :210); the quarantine check on the download, the present binary and the ghshim; the oldest gh version; a build from source in a checkout, and where a download cannot work, never after a failed check; ghshim in before swarm, each by rename and executable first; the stop on TERM, INT and HUP; exit codes; one `binary: ` line.
- Kept names, which hooks, tests or Go read: binary_find, binary_present, binary_path, binary_exe, binary_ensure, binary_source_tree (hooks/merge-guard.sh's fix), the line BINARY_NAME_RE='...' (internal/release/files_bash_test.go:24), and the plain lines BINARY_XATTR=, BINARY_ATTEST_SECONDS= and BINARY_WITHIN_GRACE=, which the Go tests rewrite in their copies.
bin/swarm.sh: plugin_version (:44-106) becomes one pattern for the layout this repo ships: a top-level version string before any nested object, the only version key in the file. Anything else prints no version and fails. internal/plugin/bash_compare_test.go goes. So do tests/config_test.sh's plugin_version cases (:466-489) and plugin_test.go's comments on them, if bash-tests-reports has not taken them first. New test in internal/starter/version_test.go: over each file of internal/plugin/testdata that is valid JSON, put in a copy as its plugin.json, the real `swarm.sh version` prints the version internal/plugin's Version gives, or prints none and exits non-zero, never another one; for the shipped file it prints exactly that version. The version and update arms, the SWARMDEV_ scrub, merge's exports, the exit 2 for wait-pr and dropped-lines and `exec -a swarm.sh` stay.
bin/gh-shim/gh: comments and layout only. The depth count and its limit, the refusal when it finds itself first, and the unset agent variables stay.
An older installed binary still runs the new copy's `bin/swarm.sh version` and `upgrade` (cmd/swarm/update.go:40, internal/release/upgrade.go:43, cmd/swarm/merge_after_steps.go:182): both keep their arguments, output and exit codes.
Docs and comments: docs/running.md's What each line means loses the --list and asset-count lines the code no longer prints; docs/reference-models.md:473 cites bin/binary.sh:188; docs/port/README.md's starter part; internal/plugin/plugin.go:1-7; Go comments that cite a function or constant that is gone (cmd/swarm/{stable_reads,update}.go, internal/adapter/herdr/plugin.go, internal/adapter/store/stable_store.go, internal/release/confirm.go, internal/stable/{answers,stable}.go).

**Done when:**
- wc -l bin/swarm.sh bin/binary.sh bin/gh-shim/gh totals 430 or less, from 1,111, and the PR gives the total for bin/ and hooks/. A kept behaviour that costs more than that is named in the PR, not dropped.
- git diff main -- internal/starter/first_call_test.go internal/starter/run_test.go internal/starter/fetch_test.go cmd/ghshim/shim/wrapper_test.go internal/guard/hook_test.go is empty, or the PR says why each changed line had to change. All pass on the new bin/, with /bin first on PATH (bash 3.2) on the builder's Mac, real-mark cases run, and in CI on Linux.
- The PR shows a Go FAIL line for each break made in the new bin/: skip the sum; skip the attestation; drop the commit; drop the source ref; take an annotated tag; drop the time limit; drop the KILL after TERM; ignore an xattr failure; skip the ghshim's mark; build after a failed attestation; put swarm in before ghshim; drop the shim's depth limit; print a nested version.
- A break in one constant (an asset name, the checksum file, the signer) turns an internal/starter test red.
- A plugin.json version of `0.31.91/../../x` makes no gh call that holds it.
- A first call with a stub gh that answers at once ends in under 10 s, and leaves no process of its own.
- With the argv and environment v0.51.2's binary gives them, `bin/swarm.sh version` and `bin/swarm.sh upgrade` print and exit on the new bin/ as on the old one. git diff main -- scripts/build.sh scripts/lint is empty.
- make check and shellcheck pass on the three files, and git grep finds each kept name above in bin/binary.sh.
- make test TESTS="tests/lint_test.sh tests/config_test.sh tests/removed_test.sh tests/timeouts_test.sh tests/loose_match_test.sh tests/speed_run_test.sh tests/merge_rules_own_release_test.sh tests/port_swarm_names_test.sh tests/doc_check_test.sh" passes, for those of them still in the tree.
- The PR gives the new test's own seconds and the go-checks-shard times.
