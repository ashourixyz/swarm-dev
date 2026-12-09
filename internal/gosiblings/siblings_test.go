package gosiblings

import (
	"reflect"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/touchesrows"
)

// story is a Story with status ready and its branch made, touching each file in the project's own
// repo.
func story(slug string, files ...string) Story {
	s := Story{Slug: slug, Status: statusReady, Started: true, Links: map[string]bool{}}
	for _, f := range files {
		s.Entries = append(s.Entries, touchesrows.Entry{File: f})
	}
	return s
}

// If Siblings stops matching two building stories by their Go package folder, a pair that adds
// files to internal/x builds blind to each other again, and this goes red.
func TestSiblingsSamePackage(t *testing.T) {
	stories := []Story{story("a", "internal/x/a.go", "docs/a.md"), story("b", "internal/x/b.go")}
	got, ok := Siblings(stories, "a")
	want := []Sibling{{Slug: "b", Dir: "internal/x"}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("Siblings(a) = %v, %v; want %v, true", got, ok, want)
	}
	if got[0].Line() != "sibling b internal/x" {
		t.Fatalf("Line() = %q", got[0].Line())
	}
}

// If Siblings stops leaving out a story either side depends on, a stacked child that already has
// its parent's files is told to merge the parent again, and this goes red.
func TestSiblingsDependsOnIsNot(t *testing.T) {
	child := story("b", "internal/x/b.go")
	child.Links["a"] = true
	stories := []Story{story("a", "internal/x/a.go"), child}
	for _, me := range []string{"a", "b"} {
		if got, ok := Siblings(stories, me); !ok || len(got) != 0 {
			t.Fatalf("Siblings(%s) = %v, %v; want none", me, got, ok)
		}
	}
}

// If Siblings matches any two Go files, not files in one package folder, every Go story is told
// about every other, and this goes red.
func TestSiblingsDifferentPackagesAreNot(t *testing.T) {
	stories := []Story{story("a", "internal/x/a.go"), story("b", "internal/y/b.go"), story("c", "internal/x/sub/c.go")}
	if got, ok := Siblings(stories, "a"); !ok || len(got) != 0 {
		t.Fatalf("Siblings(a) = %v, %v; want none", got, ok)
	}
}

// If Siblings counts a story nobody is building, a story merely ready (no branch) or later is
// named, and this goes red; a story in review, or held with its PR, still counts.
func TestSiblingsOnlyActive(t *testing.T) {
	idle := story("b", "internal/x/b.go")
	idle.Started = false
	later := story("c", "internal/x/c.go")
	later.Status = "later"
	review := story("d", "internal/x/d.go")
	review.Status, review.Started = statusReview, false
	held := story("e", "internal/x/e.go")
	held.Status, held.Held = "blocked", true
	got, _ := Siblings([]Story{story("a", "internal/x/a.go"), idle, later, review, held}, "a")
	want := []Sibling{{Slug: "d", Dir: "internal/x"}, {Slug: "e", Dir: "internal/x"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Siblings(a) = %v; want %v", got, want)
	}
}

// A story the board does not have gives ok false, so the entry says so rather than print nothing.
func TestSiblingsMissingStory(t *testing.T) {
	if _, ok := Siblings([]Story{story("a", "internal/x/a.go")}, "z"); ok {
		t.Fatal("Siblings(z) found a story the board does not have")
	}
}

// If Refs names a sibling whose branch is not on origin, the build merges a ref that does not
// exist and fails, and if it drops origin/main a sibling that merged and left the board goes
// unchecked: either way this goes red.
func TestRefs(t *testing.T) {
	sibs := []Sibling{{Slug: "b", Dir: "internal/x"}, {Slug: "b", Dir: "internal/y"}, {Slug: "c", Dir: "internal/x"}}
	got := Refs(sibs, map[string]bool{"b": true})
	want := []string{"origin/story/b", "origin/main"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Refs = %v; want %v", got, want)
	}
	if got := Refs(nil, nil); !reflect.DeepEqual(got, []string{"origin/main"}) {
		t.Fatalf("Refs with no sibling = %v; want [origin/main]", got)
	}
}
