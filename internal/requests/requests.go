// Package requests holds what the user asked for, as the lead records it in the project's store.
package requests

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// OwnerLead is the owner of every request. Who led when comes from the lead file.
const OwnerLead = "lead"

// LineMax is the most bytes a request's line may have.
const LineMax = 2000

// Kind is what a request points to.
type Kind string

const (
	Story Kind = "story"
	Epic  Kind = "epic"
	PR    Kind = "pr"
)

// End is how a request ended.
type End string

const (
	Done    End = "done"
	Dropped End = "dropped"
)

// Request is one thing the user asked for. The store keeps its times to the millisecond.
type Request struct {
	ID       int64
	Line     string // the lead's words, which LineError has passed
	Owner    string
	Standing bool // work with no end, such as what stays on the lead's loop
	Opened   time.Time

	// Points, PointsTo and Pointed are all set or all empty.
	Points   Kind
	PointsTo string    // the slug of the story or epic, or the PR's URL
	Pointed  time.Time // when it was last pointed

	// Ended and End are both empty while the request is open.
	Ended time.Time
	End   End
}

// LineError is why line cannot be a request's line, and nil when it can. A line goes to a terminal as it is,
// so it holds no control character, no character that hides or turns text, and no line break. The error
// never quotes the line.
func LineError(line string) error {
	switch {
	case !utf8.ValidString(line):
		return errors.New("the request's line is not valid UTF-8")
	case strings.TrimSpace(line) == "":
		return errors.New("the request's line is blank")
	case len(line) > LineMax:
		return fmt.Errorf("the request's line has %d bytes, and the most is %d", len(line), LineMax)
	case strings.ContainsFunc(line, func(c rune) bool { return unicode.In(c, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) }):
		return errors.New("the request's line has a line break, a tab or another character that does not print")
	}
	return nil
}
