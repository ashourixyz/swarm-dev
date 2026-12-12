# What the bash's Python printed for each gh answer

Each `<case>.json` is a `gh pr list` answer.
Its `<case>.want` holds what open_story_prs' inline Python (bin/lib/lifecycle.sh, at commit 37d3dca1) gave for it, run with python3 3.14.7 under a UTF-8 locale.
The first line is `exit <n>`, the Python's exit code.
The rest is its stdout, byte for byte.
`TestReposRowsAsPython` in `repos_test.go` holds the Go to these files.
