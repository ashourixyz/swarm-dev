---
story: flowq-start-failures
kind: stage
---

# flow's start_failures section runs on the Go, and loses its traceback

The start_failures section runs as a Go section through flow_report.py, in place of flow_start_failures.py.
It prints the same lines as before on fx_flow_start_failures and fx_flow_start_failures_body.
On fx_flow_start_failures_fails, a failed start's time is aware and its restart's is naive, so the section cannot subtract them.
The Python raised there: flow_report.py printed `error: start_failures: can't subtract offset-naive and offset-aware datetimes` under the heading and a traceback on stderr.
The Go section fails through its Input's Fail with the same message, so stdout is the same, and it prints no traceback (P14).
flow still exits 1, and merges still prints.
On fx_flow_start_failures_unreadable, events.tsv is a folder, so the section cannot read it.
The Python raised there, and flow printed its OSError's text under the heading and a traceback on stderr.
The Go fails through Fail with Go's os error text, so the error line names the same path in Go's words, and it prints no traceback.
The fixtures are in tests/diff_fixtures_flow_start_failures.sh.
The traceback is the diff-run job's, from Ubuntu's python3 3.14, whose runpy has run_path at line 287 (a macOS 3.14.7 has it at 294).

## flow_start_failures_fails stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_start_failures.py", line 57, in <module>
-    back = any(s == slug and o and 0 <= (u - t).total_seconds() <= RESTART_SECONDS for s, u, _, o in starts[i + 1:])
-           ^^^
-  File "<tree>/bin/lib/flow_start_failures.py", line 57, in <genexpr>
-    back = any(s == slug and o and 0 <= (u - t).total_seconds() <= RESTART_SECONDS for s, u, _, o in starts[i + 1:])
-                                         ~~^~~
-TypeError: can't subtract offset-naive and offset-aware datetimes
```

## flow_start_failures_unreadable stdout

```diff
-error: start_failures: [Errno 21] Is a directory: '<root>/proj/.swarm/events.tsv'
+error: start_failures: read <root>/proj/.swarm/events.tsv: is a directory
```

## flow_start_failures_unreadable stderr

```diff
-Traceback (most recent call last):
-  File "<tree>/bin/lib/flow_report.py", line 71, in <module>
-    runpy.run_path(os.path.join(here, f"flow_{name}.py"), init_globals=dict(ctx), run_name="__main__")
-    ~~~~~~~~~~~~~~^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^^
-  File "<frozen runpy>", line 287, in run_path
-  File "<frozen runpy>", line 98, in _run_module_code
-  File "<frozen runpy>", line 88, in _run_code
-  File "<tree>/bin/lib/flow_start_failures.py", line 37, in <module>
-    for line in open(events, errors="ignore") if os.path.exists(events) else ():
-                ~~~~^^^^^^^^^^^^^^^^^^^^^^^^^
-IsADirectoryError: [Errno 21] Is a directory: '<root>/proj/.swarm/events.tsv'
```
