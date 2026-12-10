---
story: flowr-model-fit
kind: stage
---

# flow's model_fit section runs on the Go, and loses its traceback

The model_fit section runs as a Go section through flow_report.py, in place of flow_model_fit.py.
It prints the same lines as before on fx_flow_model_fit and fx_flow_model_fit_body.
On fx_flow_model_fit_fails, outcomes' rows have no attempts column, so the section cannot pick a story's first build.
The Python raised KeyError there: flow_report.py printed `error: model_fit: 'attempts'` under the heading and a traceback on stderr.
The Go section fails through its Input's Fail with the same message, so stdout is the same, and it prints no traceback (P14).
flow still exits 1.
The fixtures are in tests/diff_fixtures_flow_model_fit.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## flow_model_fit_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_model_fit.py", line 54, in <module>
-    first = min(rs, key=lambda r: num(r["attempts"]))
-  File "<tree>/bin/lib/flow_model_fit.py", line 54, in <lambda>
-    first = min(rs, key=lambda r: num(r["attempts"]))
-                                      ~^^^^^^^^^^^^
-KeyError: 'attempts'
```
