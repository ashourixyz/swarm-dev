---
status: active
parent: no-more-bash
depends_on: []
---

# The starter and hooks are small, and Go tests run the real files

Something must fetch and check the binary before it exists, so bin/swarm.sh, bin/binary.sh and bin/gh-shim/gh stay bash. Only bash tests run their download, attestation, quarantine and build paths today, and no Go test runs a hook. Those are 19 files, 5,725 lines.

**Done when:**
1. Go tests run the real starter and hook files, on Linux and under macOS's bash 3.2, for each path the bash tests cover today.
2. bin/ and hooks/ hold about 400 lines of bash, from about 1,440. Each hook only gates, finds the binary and runs it. Each part left says why it cannot be Go.
3. With the binary missing, stale or quarantined, merge-guard refuses every Bash call that names a merge, or that it cannot read, and says how to get the binary back.
4. The hook files keep their paths. An older binary's calls to the new copy's `bin/swarm.sh version` and `upgrade` still work, and the asset names and signer in `scripts/build.sh` are unchanged.
5. For each case it moves, the PR shows a break in the product that both the bash test and the Go test catch.
6. Each PR gives the macOS and merge queue times before and after, inside the parent's limits.
7. Each file on the list below is gone.

**Out of scope:** the templates `swarm.sh init` ships to other projects, which have no binary.
**Constraints:** The parent's Constraints hold here. The survey's rows are in `.swarm/no-more-bash/` on the lead's machine: the plan copies what a builder needs into each story. The guard's fallback is a safety path: its story is `risk: high`. A file with both hook and product cases is taken whole.
**Areas:** bin/swarm.sh:plugin_version, bin/swarm.sh:version and update arms, bin/swarm.sh:SWARMDEV_ scrub, bin/binary.sh:binary_within, bin/binary.sh:binary_go_older, bin/binary.sh:binary_go_want, bin/binary.sh:binary_fallback, bin/binary.sh:binary_copy_lists, bin/binary.sh:binary_attested_at, bin/gh-shim/gh:no-binary fallback, hooks/merge-guard.sh:cannot_run and the word readers, hooks/lead-stop.sh, hooks/agent-state.sh, hooks/user-caught-reminder.sh, .github/workflows/macos.yml:Run the bash subset, the files below, scripts/test-map.tsv:their rows
**Your part:** agree that merge-guard with no binary refuses by a short, stricter rule in place of today's word-by-word reader. It may refuse a harmless command until the binary is back; it never lets a merge through.

**Files** (each is `tests/<name>_test.sh`): binary_attest, binary_build, binary_dispatch, binary_download, binary_fallback, binary_fetch, binary_find, binary_quarantine, binary_source, binary_version, env_allowlist, gh_calls, guard_binary_there, guard_lose_forms, hooks_json, lead_stop, merge_guard, update, user_caught_reminder.
