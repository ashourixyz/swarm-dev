package graph

// holdsup.go is what an item holds up: the reverse of BlockedWhy's read, one step and no further.

import (
	"slices"
	"strings"
)

// HoldsUp is the slugs of what <file>, a story's or epic's board file, holds up: the board's open
// stories (OpenItem), then its open epics, in board order, whose dependencies (StoryDeps: depends_on,
// and stacked_on for a stacked story) name it. An epic holds up each open story of its own too. They
// are direct ones only: what waits on one of those is not in it. An epic whose parent: is the item is
// left out, as its depends_on waits on no parent (EpicDeps). Any other file, an HLD's or "", holds up
// none, since a depends_on names stories and epics alone.
func (g Graph) HoldsUp(file string) ([]string, error) {
	epic := strings.HasPrefix(file, g.Reader.Board+"/"+graphEpics+"/")
	if !epic && !strings.HasPrefix(file, g.Reader.Board+"/"+graphStories+"/") {
		return nil, nil
	}
	r := g.graphRun()
	slug := graphBasename(file)
	var out []string
	for _, f := range r.board(graphStories) {
		if (r.holdsupNames(f, slug) || epic && r.fm(f, graphEpic) == slug) && r.openItem(f, "") {
			out = append(out, graphBasename(f))
		}
	}
	for _, f := range r.board(graphEpics) {
		if r.holdsupNames(f, slug) && !(epic && r.fmList(f, graphParent) == slug) && r.openItem(f, "") {
			out = append(out, graphBasename(f))
		}
	}
	return out, r.joined()
}

// holdsupNames is true when the item's dependencies name slug, compared whole.
func (r *graphRun) holdsupNames(file, slug string) bool {
	return slices.Contains(graphWords(r.storyDeps(file)), slug)
}
