package touchesrows

import "github.com/redscaresu/swarm-dev/internal/iface"

// Links gives the slugs a story waits on: Deps of its depends_on, and the stacked_on: slugs
// board.sh's build_story writes to its state file when stack_on_clash stacks it on a story it
// clashes with. Like Deps, it may hold an empty slug.
func Links(fm map[string]string) map[string]bool {
	out := Deps(fm)
	for s := range Deps(map[string]string{"depends_on": fm["stacked_on"]}) {
		out[s] = true
	}
	return out
}

// Clashes is Rows with me's own epic kept: a row for every story on the board, of any epic, whose
// touches clash with me's. bash's clash_parent reads it for stack_on_clash, which may stack a story
// on one of its own epic's, where Rows leaves those to the epic's conductor.
func Clashes(st iface.Store, b Board, me string) ([]Row, error) {
	return rows(st, b, me, true)
}
