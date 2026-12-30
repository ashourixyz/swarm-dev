package initproject

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// templatesHome is the plugin's root, whose git history and templates these tests read, and
// templatesBase is Board.base's path from it.
const (
	templatesHome = "../.."
	templatesBase = "templates/docs/Board.base"
)

// templatesHeading is a section of the HLD template: its name, then two spaces or more and what goes in it.
var templatesHeading = regexp.MustCompile(`(?m)^## (\S+(?: \S+)*)  `)

// If init stops copying one of the plugin's own templates, or changes a byte of one, or the HLD template
// loses its grants line or a section, or Board.base its view on the HLDs or on the retros, a new
// project's board lacks it and this goes red. TestBoardAsTheBashRecorded holds the copy's rules over a
// frozen copy of the templates; this reads the real ones.
func TestTemplatesReachANewBoard(t *testing.T) {
	f := repoBuild(t, repoCase{})
	var out bytes.Buffer
	repoOK(t, projectOn(f, "docs", &out).Run())
	files := repoTemplates(t, f.home)
	for _, name := range []string{".obsidian/app.json", "Board.base", "epics/README.md", "hld/README.md", "retros/README.md", "stories/README.md"} {
		if !slices.Contains(files, name) {
			t.Errorf("templates/docs has no %s", name)
		}
	}
	for _, name := range files {
		if !strings.Contains(out.String(), "copied docs/"+name+"\n") {
			t.Errorf("init did not say it copied docs/%s; its output:\n%s", name, out.String())
			continue
		}
		if repoRead(t, f.root+"/p/docs/"+name) != repoRead(t, f.home+"/templates/docs/"+name) {
			t.Errorf("docs/%s is not its template, byte for byte", name)
		}
	}

	hld := repoRead(t, f.root+"/p/docs/hld/README.md")
	if !strings.Contains(hld, "\ngrants: []\n") {
		t.Error("the HLD template has no line grants: []")
	}
	var sections []string
	for _, m := range templatesHeading.FindAllStringSubmatch(hld, -1) {
		sections = append(sections, m[1])
	}
	if want := []string{"Problem", "Goals", "Non-goals", "Current state", "Design", "Alternatives", "Risks and safety", "Rollout",
		"Open questions", "Epics"}; !slices.Equal(sections, want) {
		t.Errorf("the HLD template's sections are %q, want %q", sections, want)
	}
	// The Retros view picks files by a covers: value, so README.md and the notes in retros/ stay out.
	base := repoRead(t, f.root+"/p/docs/Board.base")
	for _, view := range []string{"        - file.inFolder(\"hld\")\n", "    name: Retros\n    filters:\n      not:\n        - covers.isEmpty()\n"} {
		if !strings.Contains(base, view) {
			t.Errorf("Board.base has no view with\n%s", view)
		}
	}
}

// If the template Board.base changes and the outgoing one's sha256 is not added to boardBasePast, init
// calls every board that holds it edited and never updates it: this goes red, naming the sum to add.
// It reads each version in git history, so it needs the full history, which go.yml checks out.
func TestTemplatesPastBoardBasesAreKnown(t *testing.T) {
	if strings.TrimSpace(repoGit(t, templatesHome, "rev-parse", "--is-shallow-repository")) == "true" {
		t.Skip("a shallow clone: git history does not hold every past templates/docs/Board.base")
	}
	current := repoRead(t, templatesHome+"/"+templatesBase)
	past := map[string]bool{}
	for commit := range strings.FieldsSeq(repoGit(t, templatesHome, "log", "--format=%H", "--", templatesBase)) {
		text := repoGit(t, templatesHome, "show", commit+":"+templatesBase)
		if text == current {
			continue
		}
		raw := sha256.Sum256([]byte(text))
		sum := hex.EncodeToString(raw[:])
		past[sum] = true
		if !slices.Contains(boardBasePast, sum) {
			t.Errorf("boardBasePast has no %s, the sha256 of %s at %s", sum, templatesBase, commit)
		}
	}
	if len(past) < len(boardBasePast) {
		t.Errorf("git history has %d past versions of %s, and boardBasePast %d; want each of them in history", len(past), templatesBase, len(boardBasePast))
	}
}
