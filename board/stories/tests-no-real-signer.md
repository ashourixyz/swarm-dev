---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/test_helpers.sh]
estimate_lines: 60
easy: true
---

# No test reaches the user's real git config or GPG signer

On 2026-12-11 the patch-gate-switch builder reported that tests/next_test.sh, next_release_test.sh, merge_rules_test.sh and merge_rules_gates_test.sh sign fixture commits with the user's real key: with a cold GPG agent they fail locally and open a passphrase prompt on the user's terminal for each run. The same afternoon the GPG agent went cold and nine builders stopped on signing until the user warmed it. Some tests already pin `-c commit.gpgsign=false` (tests/next_test.sh:35) but not every call (tests/next_test.sh:840 runs `commit-tree` without it), and tests/test_helpers.sh's `isolate_signer` (tests/test_helpers.sh:61) cuts the real signer off only for the tests that call it.

Every `tests/*_test.sh` sources tests/test_helpers.sh first. Have it, by default, point git at an empty config for the run (GIT_CONFIG_GLOBAL at an empty file under the test's TMPDIR, GIT_CONFIG_NOSYSTEM=1, GIT_CONFIG_COUNT and GIT_CONFIG_PARAMETERS unset) and GNUPGHOME and SSH_AUTH_SOCK at nothing real, so no fixture commit signs with the user's key and no prompt opens. `isolate_signer` stays for the tests of what signs a commit.

**Done when:**
- With a global git config that sets `commit.gpgsign=true` and a signer stub that fails, the four named tests pass.
- A test that runs `git commit` with no `-c` flags makes an unsigned commit.
- `isolate_signer`'s tests pass unchanged.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
