---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/diff_allow.py:main argv, tests/diff_allow_test.sh:dash-dash case]
estimate_lines: 30
easy: true
---

# diff_allow.py takes the `--` diff_run.sh gives it on Python 3.9

tests/diff_run.sh:1091 calls `diff_allow.py compare <allow_dir> <work> ... -- <fixtures>`.
On Python 3.9.6, the macOS system python3, argparse refuses that `--` after the optional `work` positional: `diff_allow.py: error: unrecognized arguments: -- probe`.
So tests/diff_base_test.sh fails 21 cases on a builder's Mac, on main as well, and passes in CI, whose Python is newer. diff_allow_test.sh, diff_run_skip_test.sh and tag_run_test.sh may fail locally for the same reason. Check them and say in the PR which ones do.

Fix it in diff_allow.py's main, where every caller routes through, by taking the `--` before argparse sees it. Leave diff_run.sh as it is.

**Done when:**
- tests/diff_allow_test.sh has a case that runs `compare ... -- <fixture>` and checks that it runs. On python3 3.9 the case fails with the change reverted, and the PR quotes the FAIL line and `python3 --version`.
- tests/diff_base_test.sh passes on Python 3.9.6. The PR quotes its last lines from before and after the change.
- shellcheck and scripts/select-tests.sh --run pass.
