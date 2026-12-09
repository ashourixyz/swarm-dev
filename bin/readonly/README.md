# bin/readonly

One file per read-only command: a command that changes nothing, so `.swarm/events.tsv` gets no line when it runs.
The file is named after the command, and its one line says what the command writes, if anything.
`bin/swarm.sh` adds each file's name to `READ_ONLY_COMMANDS` as it loads.
A name holding a dot, such as this README.md, is no command.
Each file here needs an empty file of the same name in `tests/readonly/`, or `tests/events_test.sh` fails.
