package waitpr

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// greenStore is a Store of folders only: MkdirAll, MakeDir (mkdir(2): fs.ErrExist when there) and
// RemoveDir.
type greenStore struct {
	iface.Store
	dirs map[string]bool
}

func newGreenStore() *greenStore { return &greenStore{dirs: map[string]bool{}} }

func (s *greenStore) MkdirAll(p string) error { s.dirs[p] = true; return nil }

func (s *greenStore) MakeDir(p string) error {
	if s.dirs[p] {
		return fs.ErrExist
	}
	s.dirs[p] = true
	return nil
}

func (s *greenStore) RemoveDir(p string) error { delete(s.dirs, p); return nil }

const greenMark = "/p/.swarm/first-green/o+r#7"

type greenLine struct{ command, target, outcome, field string }

func greenDeps(s *greenStore, lines *[]greenLine, err error) GreenDeps {
	return GreenDeps{Store: s, Project: "/p", Append: func(c, t, o string, f ...string) error {
		*lines = append(*lines, greenLine{c, t, o, f[0]})
		return err
	}}
}

func TestGreenOncePerPR(t *testing.T) {
	s := newGreenStore()
	var lines []greenLine
	d := greenDeps(s, &lines, nil)
	d.FirstGreen("o/r", "7", "story/my-slug", "abc")
	d.FirstGreen("o/r", "7", "story/my-slug", "def")
	loopEq(t, []greenLine{{"first-green", "my-slug", "ok", "sha=abc"}}, lines, "the second green wait finds the marker")
	loopEq(t, true, s.dirs[greenMark])
}

func TestGreenNotAStoryBranch(t *testing.T) {
	s := newGreenStore()
	var lines []greenLine
	d := greenDeps(s, &lines, nil)
	d.FirstGreen("o/r", "7", "feature", "abc")
	d.FirstGreen("o/r", "7", "story/", "abc")
	loopEq(t, 0, len(lines))
	loopEq(t, 0, len(s.dirs))
}

func TestGreenUnwritableEventsRemovesTheMarker(t *testing.T) {
	s := newGreenStore()
	var lines []greenLine
	d := greenDeps(s, &lines, errors.New("events.tsv: permission denied"))
	d.FirstGreen("o/r", "7", "story/my-slug", "abc")
	loopEq(t, false, s.dirs[greenMark], "the marker goes, so the next green wait tries again")
	d.FirstGreen("o/r", "7", "story/my-slug", "abc")
	loopEq(t, 2, len(lines))
}
