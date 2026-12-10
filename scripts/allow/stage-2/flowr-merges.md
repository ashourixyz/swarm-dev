---
story: flowr-merges
kind: stage
---

# flow's merges section runs on the Go, and loses its traceback

The merges section runs as a Go section through flow_report.py, in place of flow_merges.py.
It prints the same lines as before on fx_flow_merges and fx_flow_merges_body.
On fx_flow_merges_fails, the one finish line is at the first instant of year 1 in UTC, so its local day under America/New_York falls in year 0.
The Python raised there: flow_report.py printed `error: merges: year must be in 1..9999, not 0` under the heading and a traceback on stderr.
The Go section fails through its Input's Fail with the same message, so stdout is the same, and it prints no traceback (P14).
flow still exits 1.
The fixtures are in tests/diff_fixtures_flow_merges.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14: runpy's run_path is at line 287, and the two collections frames are at lines 614 and 709 of /usr/lib/python3.14/collections/__init__.py. A macOS 3.14.7 has them at 294, 617 and 712.

## flow_merges_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_merges.py", line 34, in <module>
-    days = collections.Counter(datetime.date.fromtimestamp(t).isoformat() for t in last.values())
-  File "/usr/lib/python3.14/collections/__init__.py", line 614, in __init__
-    self.update(iterable, **kwds)
-    ~~~~~~~~~~~^^^^^^^^^^^^^^^^^^
-  File "/usr/lib/python3.14/collections/__init__.py", line 709, in update
-    _count_elements(self, iterable)
-    ~~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^
-  File "<tree>/bin/lib/flow_merges.py", line 34, in <genexpr>
-    days = collections.Counter(datetime.date.fromtimestamp(t).isoformat() for t in last.values())
-                               ~~~~~~~~~~~~~~~~~~~~~~~~~~~^^^
-ValueError: year must be in 1..9999, not 0
```
