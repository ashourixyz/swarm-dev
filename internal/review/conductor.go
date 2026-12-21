package review

// conductorNoEpic is what note_group takes for a story with no epic.
const conductorNoEpic = "-"

// ConductorDeps is what Conductor reads. internal/next imports this package, so the wiring
// (cmd/swarm/story_conductor.go) hands next's two rules in.
type ConductorDeps struct {
	// Epic is the story's epic: line, empty for none or a story file it cannot read, as bash's
	// `fm <story file> epic 2>/dev/null || true` read it.
	Epic func(slug string) string
	// NoteGroup is next's NoteGroup: the group, an epic or - for none, a note about the story goes to,
	// a fix-main story's owner's when one is known. Its error is a read the answer went on without.
	NoteGroup func(slug, epic string) (string, error)
	// GroupConductor is next's GroupConductor: a group's conductor, the backlog's for -.
	GroupConductor func(group string) string
}

// Conductor is story_conductor <slug>: the conductor a review agent of <slug> tells when it stops: its
// epic's, or the backlog conductor's for a story with no epic, but for a fix-main story the conductor
// that started its build (NoteGroup: an epic's conductor builds one). The error is NoteGroup's.
func Conductor(d ConductorDeps, slug string) (string, error) {
	epic := d.Epic(slug)
	if epic == "" {
		epic = conductorNoEpic
	}
	group, err := d.NoteGroup(slug, epic)
	return d.GroupConductor(group), err
}
