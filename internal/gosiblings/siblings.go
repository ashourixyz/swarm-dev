// Package gosiblings decides which stories build beside a story in the same Go package. Two
// stories whose touches name different files in one package do not clash, so they build at once,
// and a name both declare shows only once both are merged. Siblings names those stories, and Refs
// the branches a build before a push must merge to see such a name.
package gosiblings

import (
	"path"
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// Story is what Siblings reads of one story on the board: its slug, its status (as Front gives it,
// state file first), whether it has a held_by:, whether a story/<slug> branch is in its repo's clone
// or on origin as the clone last fetched it (its build has started), the slugs it waits on (Links)
// and its touches (Entries).
type Story struct {
	Slug, Status string
	Held         bool
	Started      bool
	Links        map[string]bool
	Entries      []touchesrows.Entry
}

// Sibling is one story that builds beside the asked story, and a package folder both name a .go
// file in.
type Sibling struct {
	Slug, Dir string
}

// Line is the sibling as the _go-siblings entry prints it: `sibling <slug> <package dir>`.
func (s Sibling) Line() string {
	return "sibling " + s.Slug + " " + s.Dir
}

// The statuses of a story that is being built or has a PR: review is set when its PR opens, and
// building is what an older swarm.sh wrote for a started build. A ready story is building only
// once its branch exists (Started), and a blocked one only while a held_by: keeps its PR.
const (
	statusReview   = "review"
	statusBuilding = "building"
	statusReady    = "ready"
)

// goExt is the suffix of a Go source file, test files included: a _test.go file shares its folder's
// package, so its names can clash too.
const goExt = ".go"

// mainRef is the ref a build before a push always merges: a sibling that merged and left the board
// has its files there.
const mainRef = "origin/main"

// storyRefPrefix is the remote-tracking ref of a story's branch, before its slug.
const storyRefPrefix = "origin/story/"

// active reports whether s is being built or in review: status review or building, a held_by:, or
// ready with its branch made.
func active(s Story) bool {
	switch {
	case s.Status == statusReview || s.Status == statusBuilding || s.Held:
		return true
	case s.Status == statusReady:
		return s.Started
	}
	return false
}

// pkgKey is one Go package folder in one repo ("" for the project's own).
type pkgKey struct{ repo, dir string }

// goDirs is each package folder, in its repo, that entries name a .go file in.
func goDirs(entries []touchesrows.Entry) map[pkgKey]bool {
	out := map[pkgKey]bool{}
	for _, e := range entries {
		if strings.HasSuffix(e.File, goExt) {
			out[pkgKey{repo: e.Repo, dir: path.Dir(e.File)}] = true
		}
	}
	return out
}

// Siblings gives, for the story me, each other story that is being built or in review (active),
// that neither waits on (by depends_on or stacked_on:, either way round), and whose touches name a
// .go file in a package folder of the same repo where me's touches name one. It gives one Sibling
// for each such story and folder, sorted by slug, then folder. A stacked story starts on its
// parents' branches, so a parent's names are already in its build. ok is false when me is not
// among stories.
func Siblings(stories []Story, me string) (sibs []Sibling, ok bool) {
	var mine Story
	for _, s := range stories {
		if s.Slug == me {
			mine, ok = s, true
		}
	}
	if !ok {
		return nil, false
	}
	myDirs := goDirs(mine.Entries)
	for _, s := range stories {
		if s.Slug == me || !active(s) || mine.Links[s.Slug] || s.Links[me] {
			continue
		}
		for k := range goDirs(s.Entries) {
			if myDirs[k] {
				sibs = append(sibs, Sibling{Slug: s.Slug, Dir: k.dir})
			}
		}
	}
	sort.Slice(sibs, func(i, j int) bool {
		if sibs[i].Slug != sibs[j].Slug {
			return sibs[i].Slug < sibs[j].Slug
		}
		return sibs[i].Dir < sibs[j].Dir
	})
	return sibs, true
}

// Refs gives the refs a build before a push merges: origin/story/<slug> for each sibling whose
// branch onOrigin names (by slug), once each in sibs' order, then always origin/main. A sibling with
// no branch on origin has nothing to merge yet.
func Refs(sibs []Sibling, onOrigin map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range sibs {
		if onOrigin[s.Slug] && !seen[s.Slug] {
			seen[s.Slug] = true
			out = append(out, storyRefPrefix+s.Slug)
		}
	}
	return append(out, mainRef)
}
