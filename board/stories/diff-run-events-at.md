---
kind: code
status: ready
depends_on: []
touches: ["tests/diff_run.sh:normalize", "tests/diff_run_test.sh:events-at offset case"]
estimate_lines: 30
easy: true
fix: true
---

# The differential run masks .swarm/lead/events-at's byte offset, so a longer plugin version is no difference

v0.48.10's release PR (#2821) was dropped from the merge queue on failed_checks. diff-run-shard (2) and (4) differed on every `.swarm/lead/events-at` fixture file: `-77 <inode>` on one side, `+78 <inode>` on the other (run 51611179897, job 159523548519). These fixtures include lead_prs_ps_fails, lead_prs_view_fails, lead_stuck_sign_git_fails and lead_stuck_unknown.

events-at holds wait --lead's byte offset into .swarm/events.tsv, and an events line carries the plugin version. v0.48.10 is the first patch whose version is a character longer than its base's: `0.48.10` against `0.48.9`. So the offset differs by one byte, though nothing else does. normalize (tests/diff_run.sh:419-445) already masks the version in text (`version=<version>`, :434) and in .swarm/versions/ (:439). The fixtures mask events-at's inode (tests/diff_fixtures_lead_prs.sh:78). Nothing masks its offset.

Add one mask to normalize, beside :439: in a file whose path ends `/.swarm/lead/events-at`, the leading number becomes `<offset>`. The inode mask stays as it is, and so does every other file. A version of the same length gives the same lines as today. This is a tests/ change only, so it ships in a patch.

**Done when:**
- tests/diff_run_test.sh has a case where the two trees' plugin.json versions differ in length (`0.48.9` and `0.48.10`) and an events-at fixture is compared. It reports no difference.
- With the new mask removed, that case goes red. The PR quotes the FAIL line.
- An events-at file whose second field differs is still reported as a difference, so the inode check is not masked.
- tests/diff_run_test.sh and scripts/select-tests.sh --run pass, and the diff run passes on main.
