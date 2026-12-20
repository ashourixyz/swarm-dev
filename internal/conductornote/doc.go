// Package conductornote decides what a note to a group's conductor does (bash's conductor_note,
// bin/lib/merge.sh): it goes through the Go tell, or a line says that no conductor runs or that it was
// not told. The _conductor-note entry (cmd/swarm/conductor_note.go) runs it for ready_tell and
// review_note, and the _story-note entry (cmd/swarm/story_note.go) for story_note, through StoryNote.
package conductornote
