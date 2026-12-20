package brief

import (
	"regexp"
	"strings"
)

// trailersRE matches a trailer anywhere in a line, as brief_trailers' grep -oE read it: a <Word>-by:
// token, a name with a letter in it and no colon or quote (so a match starts at the last token before the
// email, never in the prose ahead of it), and <an email>. A placeholder such as
// Co-Authored-By: <who> <email> has no name, so it is not one.
var trailersRE = regexp.MustCompile("[A-Z][A-Za-z]*(-[A-Za-z]+)*-[Bb]y: [^<>\"`:]*[A-Za-z][^<>\"`:]* <[^<>[:space:]]+@[^<>[:space:]]+>")

// BriefTrailers is the trailers that close the commits swarm.sh makes itself (board-pr's, and merge's own
// merge of the base), as bash's brief_trailers printed them: setting's (commit_trailers, through
// ConfigTrailers), then those the project's brief, text, names, wherever a line has one, quoted or
// backticked in a sentence too. Each is on a line of its own, once, in the order first seen. It is empty
// for none.
func BriefTrailers(setting, text string) string {
	var b strings.Builder
	seen := map[string]bool{}
	add := func(line string) {
		if !seen[line] {
			seen[line] = true
			b.WriteString(line)
		}
	}
	for line := range strings.Lines(ConfigTrailers(setting)) {
		add(line)
	}
	// Line by line, as grep read it: a name never runs over a line's end.
	for line := range strings.Lines(text) {
		for _, m := range trailersRE.FindAllString(line, -1) {
			add(m + "\n")
		}
	}
	return b.String()
}
