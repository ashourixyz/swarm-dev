---
kind: code
status: ready
epic: stages-and-releases
risk: high
touches: [tests/diff_allow.py:compare_fixture, tests/diff_allow.py:summary, tests/diff_allow.py:main, tests/diff_allow.py:the module docstring, tests/diff_allow_test.sh:moved-call cases]
estimate_lines: 200
easy: false
---

# diff_allow.py passes a step's read calls that moved, unbroken and in order, onto the foreground

Needs no story. Add `--moved` to tests/diff_allow.py compare. It is taken with --stage only: with --base, with --only, or with no --stage it exits 2 naming the flag, as --tree-a is refused (tests/diff_allow.py:567-568). Once every entry's hunks apply (compare_fixture, tests/diff_allow.py:481-523), each step that a has and b lacks by label (the steps and step.<k> streams, tests/diff_run.sh:136-141 and :164-167) is tried on its own, in label order. It passes when all three hold: (1) every call in it is a read on one exact list: gh pr list, gh pr view, gh pr checks, gh repo view, gh api with none of -f, -F, --field, --raw-field or --input and no -X or --method but GET, and herdr agent list, agent read, pane list, pane process-info, workspace list and tab list; (2) its calls appear in b's calls:fg as one unbroken run, in the same order; (3) b's calls:fg with each passed run taken out equals a's calls:fg. A label with ` #n` (split_steps, tests/diff_run.sh:751-766) is matched by its calls like any other. A step b still has under the same label, a split or reordered run, or a call outside the list keeps the DIFF, and a call outside the list adds a line naming it. The bound is the read list, not a place: the run records no time for a step's call (tests/diff_run.sh:82-86), so a write moved ahead of a read (a merge before its CI read, HLD:337) never passes. One direction only, a step on a and the foreground on b: a call moved into a step on b loses its order against the foreground and stays red (HLD:335-337). stdout, stderr, exit and files compare as before. Each pass prints `moved: <fixture> calls:[<argv>] <first call> -> calls:fg (<n> calls)` in the summary, and --draft prints no hunk for a passed move. Risk high: diff_allow.py is the port gate too, and a pass leaking into --base would let a port PR through on a moved call (board/epics/port-merge.md:63). moved-call-flag wires the flag into tests/diff_run.sh and the workflow.

Codex on the plan PR: a move must never cross a foreground write. If tree a runs `gh pr checks` in a child step before a foreground `gh pr merge`, and tree b runs the merge and then the checks in the foreground, the three conditions above all pass, and a merge-before-CI change reads as `moved:`. So the rule rejects any moved run that, in either tree, lands on the other side of a call that writes: a `gh pr merge`, a `gh api -X` other than GET, a push, an enqueue, or any call the rule cannot class as a read. Unknown calls count as writes.

**Done when:**
- tests/diff_allow_test.sh, on out/ dirs it writes, with `compare --stage --moved`: a step's three read calls moved unbroken into b's calls:fg exit 0 with the `moved:` line. Two steps of one label (` #2`), each moved, both pass with two `moved:` lines.
- Each of these is red (exit 1, DIFF): the run split by another foreground call; the moved calls reordered; the move plus another foreground call reordered; an extra call; a dropped call; the move plus a changed stdout line; plus a changed stderr line; plus a changed exit; plus a changed file; a call moved from a's foreground into a step on b; a step's `gh pr merge` moved ahead of a's foreground `gh pr checks`, with a line naming the call; b keeping a step of the same label with one call left in it. Each is shown red by breaking the rule it guards; FAIL lines in the PR body.
- `compare --moved` with --base, with --only and with no --stage each exit 2 naming the flag. The same moved call under --stage without --moved is red, as on main.
- The module docstring states the rule and its read list.
- A rejection case: tree a runs `gh pr checks` in a child step before a foreground `gh pr merge`, tree b runs the merge then the checks in the foreground; the step is not called moved, and the run shows a difference. With the write-crossing check removed, the case goes red.
