# tests/readonly

One empty file per file in `bin/readonly/`, named after the same read-only command.
`tests/events_test.sh` fails when the two folders do not name the same commands, so a command cannot be declared read-only without a test file changing too.
A name holding a dot, such as this README.md, is no command.
