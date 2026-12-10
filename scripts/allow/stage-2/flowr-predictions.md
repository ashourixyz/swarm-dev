---
story: flowr-predictions
kind: stage
---

# flow's predictions section runs on the Go, and loses its traceback

The predictions section runs as a Go section through flow_report.py, in place of flow_predictions.py.
It prints the same lines as before on fx_flow_predictions and fx_flow_predictions_body.
On fx_flow_predictions_fails, two stories merged in the window were planned by 5, a JSON number, and by "opus", so Python's sorted() cannot order the planner models.
The Python raised there: flow_report.py printed the table's header, then `error: predictions: '<' not supported between instances of 'str' and 'int'` under the heading, and a traceback on stderr.
The Go section prints the header, then fails through its Input's Fail with the same message, so stdout is the same, and it prints no traceback (P14).
flow still exits 1.
The fixtures are in tests/diff_fixtures_flow_predictions.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## flow_predictions_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_predictions.py", line 67, in <module>
-    for model in sorted(by_model):
-                 ~~~~~~^^^^^^^^^^
-TypeError: '<' not supported between instances of 'str' and 'int'
```
