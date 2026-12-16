// Package dialog is `swarm.sh dialog <slug> <accepted|dismissed>`: a conductor answered an escalate
// builder's Fable usage-credits consent (wait printed `waiting: dialog open`). It changes nothing; main
// logs `dialog <slug>` with `ok (<result>)`. It reads the board through Files and touches no file itself.
package dialog

import (
	"errors"
	"regexp"
)

// Files is the one store read Answered makes: whether a path, its symlinks followed, is a regular
// file, as bash's -f tests it. iface.Store gives it.
type Files interface {
	IsFile(path string) bool
}

// The results a conductor may log.
const (
	Accepted  = "accepted"
	Dismissed = "dismissed"
)

// usage is dialog's form, which the bad-slug line names.
const usage = "swarm.sh dialog <slug> <accepted|dismissed>"

var slugShape = regexp.MustCompile(`^[a-z0-9-]+$`)

// Answered checks a dialog answer in the order bash checked them: the slug's shape, then the story
// file under board/stories, then the result. It gives the line to print, `logged: dialog <slug>
// <result>`, or the error whose text is the line to die with, after "swarm: ", as bash died.
func Answered(fs Files, board, slug, result string) (string, error) {
	if !slugShape.MatchString(slug) {
		return "", errors.New("dialog: bad slug '" + slug + "': " + usage)
	}
	story := board + "/stories/" + slug + ".md" // as bash spells it, uncleaned
	if !fs.IsFile(story) {
		return "", errors.New("dialog: no story " + story)
	}
	if result != Accepted && result != Dismissed {
		return "", errors.New("dialog: the result must be accepted or dismissed, not '" + result + "'")
	}
	return "logged: dialog " + slug + " " + result, nil
}
