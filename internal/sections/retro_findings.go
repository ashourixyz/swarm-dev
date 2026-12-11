package sections

import (
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/redscaresu/swarm-dev/internal/pytext"
)

// retroFindingsName is the findings section's name: its marker is bin/sections/retro/findings.
const retroFindingsName = "findings"

func init() {
	Register(RetroRunner, retroFindingsName, Section{Run: retroFindings})
}

// retroFindings is retro's findings section: the findings declined as out-of-scope or deferred since
// the window's day that are still open (their newest row is that decline) and that no story carries.
// swarm.sh retro (internal/retro's Run) writes them to the findings_open file with
// findingsopen.Open from the day, which holds the rules; this prints that file's lines as they come,
// newest first, one per finding: `<reason> <date> <kind> <pr>: <text>`, the line's first tab a space.
// A blank line, one that is only whitespace as Python's str.strip sees it, is left out. A file with no
// other line prints one line saying none were found since the tag. The file is read as UTF-8 with each
// bad sequence a U+FFFD and \r\n or a lone \r read as \n, as Python's open(errors="replace") reads it.
// A file it cannot read prints the error on stderr and exits 1; the wrong number of arguments exits 2.
func retroFindings(in Input) int {
	r, err := ReadRetro(in.Args)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, retroFindingsName+": "+err.Error())
		return 2
	}
	data, err := in.Store.ReadFile(r.Value("findings_open"))
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, retroFindingsName+": "+err.Error())
		return 1
	}
	var b strings.Builder
	for _, line := range pytext.Lines(pytext.Text(data, pytext.DecodeReplace)) {
		if strings.TrimFunc(line, notesSpace) == "" {
			continue
		}
		b.WriteString(strings.Replace(strings.TrimSuffix(line, "\n"), "\t", " ", 1) + "\n")
	}
	if b.Len() == 0 {
		b.WriteString("no out-of-scope or deferred findings open since " + r.Value("tag") + "\n")
	}
	if _, err := io.WriteString(in.Stdout, b.String()); err != nil {
		return 1
	}
	return 0
}

// notesSpace reports whether Python's str.isspace, and so str.strip, holds for r: Go's
// unicode.IsSpace and U+001C to U+001F, which Python counts as space and Go does not.
func notesSpace(r rune) bool {
	return unicode.IsSpace(r) || r >= '\x1c' && r <= '\x1f'
}
