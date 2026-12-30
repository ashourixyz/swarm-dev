# bin/readonly

One file per read-only command: a command that changes nothing, so `.swarm/events.tsv` gets no line when it runs.
The file is named after the command, and its one line says what the command writes, if anything.
The binary reads the folder when a command runs (`isReadOnly` in `cmd/swarm/readonly.go`).
A name holding a dot, such as this README.md, is no command.
Each file here needs an entry of its name in the binary's table, or `TestReadOnlyNamesAreEntries` in `cmd/swarm/readonly_test.go` fails.
