// Package leadprompt holds the rules of wait --lead's prompt: lines, moved from prompt_lines in
// bin/lib/lifecycle.sh: which agents' panes a poll reads, what each read found, the record of it the
// next poll reads (.swarm/lead/stuck), the manual mark, and the line each stop gets with its exit.
// cmd/swarm/prompt_lines.go runs it, as the binary's _prompt-lines entry.
//
// It is a rules package: it reads and writes files only through iface.Store and takes every other
// read (herdr, ps, the classifier, the board, the time) as a func or a value its wiring hands in.
package leadprompt
