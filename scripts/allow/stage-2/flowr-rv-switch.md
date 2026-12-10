---
story: flowr-rv-switch
kind: stage
---

# flow's reviewers section runs on the Go, and loses its traceback

The reviewers section runs as a Go section through flow_report.py, in place of flow_reviewers.py.
It prints the same lines as before on fx_flow_reviewers and fx_flow_reviewers_body.
On fx_flow_reviewers_fails, the one row with a PR dated in the window has an empty tells_findings, which int() refuses.
The Python raised there: flow_report.py printed `error: reviewers: invalid literal for int() with base 10: ''` under the heading and a traceback on stderr.
The Go section fails through its Input's Fail with the same message, so stdout is the same, and it prints no traceback (P14).
flow still exits 1.
The fixtures are in tests/diff_fixtures_flow_reviewers.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## flow_reviewers_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_reviewers.py", line 106, in <module>
-    rounds[pr_key(r["pr"])] += int(r["tells_findings"])
-                               ~~~^^^^^^^^^^^^^^^^^^^^^
-ValueError: invalid literal for int() with base 10: ''
```
