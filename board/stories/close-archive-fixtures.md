---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [nopy-expect, readers-exit, port-agent-starts]
needs: nopy-expect: FX_EXPECT, which fx_archive_body sets; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_archive.sh:archive_log copy compare, tests/diff_fixtures_archive.sh:fx_archive_body]
estimate_lines: 110
easy: true
---

# The session archive's fixtures compare the copy by its content, and a frame-free body fixture

Needs nopy-expect's FX_EXPECT, which the body fixture sets. Tests only, on the bash. (1) tests/diff_fixtures_archive.sh compares each archived copy decompressed (gunzip -c in the fixture), with its file name and mode, not its gzip bytes: Go's compress/gzip writes other bytes for the same content. (2) archive_project runs the whole frame (tests/diff_fixtures_archive.sh:19), whose own awk runs before dispatch (bin/swarm.sh:120), so its fixtures can never be listed for awk (P13). Add fx_archive_body: the same session as fx_archive_session, with the binary's `_archive` run directly with the frame's variables when bin/ported/_archive is there, and nothing on a tree without it, its output and exit dropped so both trees match, as fx_pane_clear_body does. It sets FX_EXPECT to a line the run prints.

**Done when:**
- (1) tests/diff_run.sh --base <main> <main> is clean on every archive fixture, run twice. (2) On a worktree copy without .git, the archived content cut short makes fx_archive_session differ, and a copy with only its gzip header's mtime changed stays clean. The PR quotes the hunk. (3) tests/nopy_test.sh and scripts/select-tests.sh --run pass.
