// Package report holds bin/lib/report.py's rules as Go, beside the Python copy that the flow,
// outcomes, retro and dataset helpers still import. Each part has a comparison test that
// checks the Go against the answers report.py gave for the same inputs, recorded in testdata/py, and
// fails when the Go changes. The Python copy goes when its last importer is ported.
package report
