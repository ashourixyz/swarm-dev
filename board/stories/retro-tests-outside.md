---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [retro-go-sections, helpers-shared-base, helpers-shared-sections]
needs: retro-go-sections (helpers-shared-sections, no PR yet): the retro fixture Go section, which exits with n when <memory>/fixture-exit holds n, and its marker rule under bin/sections/retro/.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [tests/retro_test.sh:plugin copy checks]
estimate_lines: 60
easy: true
---

# Tests-only: retro_test.sh's failing-section and order checks use the Go fixture section, not a retro_aa_boom.py written into bin/lib

Needs retro-go-sections' fixture section and its marker rule. Tests only (P2's first PR), for docs/port/tests.tsv:133. tests/retro_test.sh's plugin-copy block (:117-133) writes retro_aa_boom.py and retro_zz_lib.py into a copy of bin/lib. Two of its checks hold for any runner. Rewrite them to add the fixture section's marker under the copy's bin/sections/retro/, with fixture-exit holding 3:
- the failing section prints `error: <name>: exit 3` and the run exits 1;
- every section still runs, in name order.
Keep the plugin.json version and json.py checks. The zz_lib check (a .py section imports bin/lib's report.py) guards a rule only the Python runner has. It stays until oj-switch deletes that runner. retro-go-sections adds its Go section checks to the same file: on a git conflict, keep both sides.

**Done when:**
- (1) retro_test.sh writes no retro_aa_boom.py; retro_zz_lib.py is the only .py section it writes. (2) make test TESTS=tests/retro_test.sh passes on the bash. (3) On a worktree copy without .git, the error check goes red when retro_report.py stops printing the error line for a failing exit (:23-26), and the order check goes red when it stops sorting the names (:17). The PR quotes the FAIL lines. (4) scripts/select-tests.sh --run passes.
