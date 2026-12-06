package touchesrows

// The clash check's rows: what bash's touches_rows printed through bin/lib/touches_rows.py's main
// mode, and what touches_overlap (bin/lib/build.sh) reads for story and story --strict.

import (
	"sort"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// Board names the folders Rows reads: Stories, the board's stories folder; State, the stories'
// state folder under .swarm/board-state; Project, the project's root; and Repos, the repos_dir
// setting, where a story's repo: checkout lives.
type Board struct {
	Stories, State, Project, Repos string
}

// Row is one story whose touches clash with the story Rows was asked about: its slug, its epic
// ("none" for no epic), its status ("held" when it has a held_by:, "-" for none) and each of its
// entries that clashes, as file or file:part, once each, in its touches' order.
type Row struct {
	Slug, Epic, Status string
	Entries            []string
}

// Line is the row as touches_overlap reads it: its four fields joined by tabs, the entries by ", ".
func (r Row) Line() string {
	return strings.Join([]string{r.Slug, r.Epic, r.Status, strings.Join(r.Entries, ", ")}, "\t")
}

// noEpic, held and noStatus are what a row says for no epic:, a held_by: and no status:. readme is
// the stories folder's own README, which is no story, and mdGlob matches the story files.
const (
	noEpic   = "none"
	held     = "held"
	noStatus = "-"
	readme   = "README.md"
	mdGlob   = "*.md"
)

// StoryMissing is the error Rows gives when me is no story on the board.
type StoryMissing struct{ Slug string }

func (e StoryMissing) Error() string { return "no story " + e.Slug + " on the board" }

// Rows gives a row for each story on the board whose touches clash (Overlap) with me's, sorted by
// slug. It leaves out me itself, a story me waits on (its parent, by depends_on or stacked_on: Links),
// a story that waits on me (its child), since a stacked story starts on its parents' branches, and a story of me's own epic,
// which its conductor orders. A story with no epic: is in no epic, so it is never left out for
// that. Each story's front matter is read as Front reads it, so a value swarm.sh wrote to its state
// file wins, and the stories folder's README.md is no story. The error is Front's for any story
// file, or StoryMissing when me has no file.
func Rows(st iface.Store, b Board, me string) ([]Row, error) {
	return rows(st, b, me, false)
}

// rows is Rows, and with anyEpic Clashes, which keeps the stories of me's own epic.
func rows(st iface.Store, b Board, me string, anyEpic bool) ([]Row, error) {
	paths, err := st.Glob(b.Stories, mdGlob)
	if err != nil {
		return nil, err
	}
	fms := map[string]map[string]string{}
	for _, p := range paths {
		if strings.HasSuffix(p, "/"+readme) {
			continue
		}
		fm, err := Front(st, p, b.State)
		if err != nil {
			return nil, err
		}
		fms[dropChars(pyBasename(p), storyExt)] = fm
	}
	mine, ok := fms[me]
	if !ok {
		return nil, StoryMissing{Slug: me}
	}
	mineEntries, myDeps := Entries(st, mine, b.Project, b.Repos), Links(mine)
	slugs := make([]string, 0, len(fms))
	for s := range fms {
		slugs = append(slugs, s)
	}
	sort.Strings(slugs)
	var out []Row
	for _, slug := range slugs {
		fm := fms[slug]
		if slug == me || myDeps[slug] || Links(fm)[me] || !anyEpic && fm["epic"] != "" && fm["epic"] == mine["epic"] {
			continue
		}
		if hit := clashing(Entries(st, fm, b.Project, b.Repos), mineEntries); len(hit) > 0 {
			out = append(out, Row{Slug: slug, Epic: orDefault(fm["epic"], noEpic), Status: status(fm), Entries: hit})
		}
	}
	return out, nil
}

// clashing is each of theirs that clashes with one of mine, as file or file:part, once each in
// theirs' order.
func clashing(theirs, mine []Entry) []string {
	var out []string
	seen := map[string]bool{}
	for _, e := range theirs {
		for _, m := range mine {
			if !Overlap(e, m) {
				continue
			}
			name := e.File
			if e.Part != "" {
				name += ":" + e.Part
			}
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
			break
		}
	}
	return out
}

// status is a row's status: held for a story with a held_by:, else its status:, or "-" for none.
func status(fm map[string]string) string {
	if fm["held_by"] != "" {
		return held
	}
	return orDefault(fm["status"], noStatus)
}

// orDefault is v, or def when v is empty.
func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
