// Package conductornote decides what a note to a group's conductor does (what bash's conductor_note
// was): it goes through the Go tell, or a line says that no conductor runs or that it was not told. The
// _conductor-note entry (cmd/swarm/conductor_note.go) runs it alone, the _ready-tell entry
// (cmd/swarm/ready_tell.go) through ReadyTell for merge --board, the _story-note entry
// (cmd/swarm/story_note.go) through StoryNote for a story's merge, and the review entry
// (cmd/swarm/review.go) through ReviewNote.
package conductornote
