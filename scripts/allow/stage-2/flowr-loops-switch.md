---
story: flowr-loops-switch
kind: stage
---

# flow's review_loops section runs on the Go, and loses its traceback

The review_loops section runs as a Go section through flow_report.py, in place of flow_review_loops.py.
It prints the same lines as before on fx_flow_review_loops and fx_flow_review_loops_body.
On fx_flow_review_loops_fails, the one review-agent line is at 0001-01-01T00:00:00Z, and its local time in Los Angeles falls before year 1, so the section cannot read its local day.
The Python raised there: flow_report.py printed `error: review_loops: date value out of range` under the heading and a traceback on stderr.
The Go section fails through its Input's Fail with the same message, so stdout is the same, and it prints no traceback (P14).
flow still exits 1.
The fixtures are in tests/diff_fixtures_flow_review_loops.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## flow_review_loops_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_review_loops.py", line 152, in <module>
-    built = {s: loops(s, lines) for s, lines in by_slug.items()}
-                ~~~~~^^^^^^^^^^
-  File "<tree>/bin/lib/flow_review_loops.py", line 93, in loops
-    inwin = cmd in loop_cmds[:3] and since <= t.astimezone().date().isoformat() <= until
-                                              ~~~~~~~~~~~~^^
-OverflowError: date value out of range
```
