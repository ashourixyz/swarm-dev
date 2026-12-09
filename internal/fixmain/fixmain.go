// Package fixmain holds the two rules on a story slug that starts with fix-main-, the prefix swarm.sh
// keeps for the stories its fix_main writes. Wrote says whether fix_main wrote a story, and Why says
// why a planner's story may not take a slug. Each takes what the caller read; neither reads a file.
package fixmain

import (
	"regexp"
	"strings"
)

// Prefix starts every slug swarm.sh keeps for its own fix-main stories.
const Prefix = "fix-main-"

// slugPattern is the one slug shape fix_main writes, fix-main-<short sha>.
const slugPattern = `^fix-main-[0-9a-f]{7}$`

var slugShape = regexp.MustCompile(slugPattern)

// mainRed is the events.tsv word fix_main logs once its story is written, in the line's second
// column, with main's red sha in the third.
const mainRed = "main-red"

// whyText follows the slug in Why's line.
const whyText = " starts with fix-main-, which swarm.sh keeps for its own fix-main-<short sha> stories: " +
	"git ignores the board's stories/fix-main-*.md, so git add skips it; give the story another slug"

// Wrote reports whether swarm.sh wrote story slug as a fix-main story: slug is fix-main-<short sha>,
// and events, the bytes of events.tsv, has a line whose second tab-separated column is main-red and
// whose third starts with that short sha. events is nil when the log is missing or cannot be read,
// and then no story was written. fix_main logs that line only once the story is written, whichever
// run called it.
func Wrote(slug string, events []byte) bool {
	if !slugShape.MatchString(slug) {
		return false
	}
	sha := strings.TrimPrefix(slug, Prefix)
	for _, line := range strings.Split(string(events), "\n") {
		f := strings.Split(line, "\t")
		if len(f) > 2 && f[1] == mainRed && strings.HasPrefix(f[2], sha) {
			return true
		}
	}
	return false
}

// Why is the line that says why a planner's story may not take slug, or "" when it may. A slug that
// starts with fix-main- is swarm.sh's own, and swarm.sh git-ignores <board>/stories/fix-main-*.md in
// the clone's info/exclude, which every worktree of it shares, so a git add skips such a story and
// says nothing.
func Why(slug string) string {
	if !strings.HasPrefix(slug, Prefix) {
		return ""
	}
	return slug + whyText
}
