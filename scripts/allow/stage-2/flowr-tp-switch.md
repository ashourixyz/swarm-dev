---
story: flowr-tp-switch
kind: stage
---

# flow's throughput section runs on the Go, and loses its traceback

The throughput section runs as a Go section through flow's runner, in place of flow_throughput.py.
It prints the same lines as before on fx_flow_throughput and fx_flow_throughput_body.
On fx_flow_throughput_fails, outcomes' rows have no started column, and the section reads it for the one row paired with a builder line.
The Python raised KeyError there: flow_report.py printed `error: throughput: 'started'` under the heading and a traceback on stderr.
The Go section fails through its Input's Fail with the same message, so stdout and the exit are the same, and it prints no traceback (P14).
The fixtures are in tests/diff_fixtures_flow_throughput.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## flow_throughput_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_throughput.py", line 39, in <module>
-    built = [(r, a, t) for r, a in zip(rows, agents) for t in [secs(r["started"] or r["date"] + "T00:00:00")] if t is not None]
-                                                                    ~^^^^^^^^^^^
-KeyError: 'started'
```
