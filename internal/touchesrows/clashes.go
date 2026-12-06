package touchesrows

import (
	"errors"
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// boardReadme is the one file in the stories folder that is no story.
const boardReadme = "README.md"

// heldStatus is the status a Clash gives a story that a review holds (it has held_by:), as
// touches_rows.py's rows say it.
const heldStatus = "held"

// noStatus is the status a Clash gives a story with no status: line.
const noStatus = "-"

// storyFileExt ends a story file's name; its slug is the name without it.
const storyFileExt = ".md"

// Clash is a story whose touches clash with another story's: its slug, and its status (heldStatus
// for a story with held_by:, noStatus for none).
type Clash struct {
	Slug, Status string
}

// ErrNoStory is Clashes' error when the stories folder has no file for the story asked about.
var ErrNoStory = errors.New("no such story")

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

// Clashes is every story in storiesDir, of any epic, whose touches clash with me's (Overlap of any
// entry of each), sorted by slug. Each story is read with Front, under its file in stateDir. me
// itself, the stories me waits on (Links) and the stories that wait on me are left out: a stacked
// story starts on its parents' branches, so neither holds the other back. A board with no file for
// me fails with ErrNoStory; a file the store cannot read fails with the store's error.
func Clashes(st iface.Store, storiesDir, me, projectDir, reposDir, stateDir string) ([]Clash, error) {
	paths, err := st.Glob(storiesDir, "*.md")
	if err != nil {
		return nil, err
	}
	fms := map[string]map[string]string{}
	var slugs []string
	for _, p := range paths {
		name := pyBasename(p)
		if name == boardReadme {
			continue
		}
		fm, err := Front(st, p, stateDir)
		if err != nil {
			return nil, err
		}
		slug := strings.TrimSuffix(name, storyFileExt)
		fms[slug] = fm
		slugs = append(slugs, slug)
	}
	mineFM, ok := fms[me]
	if !ok {
		return nil, ErrNoStory
	}
	mine, myLinks := Entries(st, mineFM, projectDir, reposDir), Links(mineFM)
	sort.Strings(slugs)
	var out []Clash
	for _, slug := range slugs {
		fm := fms[slug]
		if slug == me || myLinks[slug] || Links(fm)[me] || !clashing(Entries(st, fm, projectDir, reposDir), mine) {
			continue
		}
		status := fm["status"]
		switch {
		case fm["held_by"] != "":
			status = heldStatus
		case status == "":
			status = noStatus
		}
		out = append(out, Clash{Slug: slug, Status: status})
	}
	return out, nil
}

// clashing reports whether any entry of a overlaps any entry of b.
func clashing(a, b []Entry) bool {
	for _, x := range a {
		for _, y := range b {
			if Overlap(x, y) {
				return true
			}
		}
	}
	return false
}
