package requests

import (
	"fmt"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/next"
)

// The lines of NextLines. Neither ever holds a request's own line.
const (
	nextOpen   = "request %d is open (%s%s), exit: carry on with it, or tell the user where it stands; swarm.sh work prints its words"
	nextUnread = "requests could not be read (%s), exit: swarm.sh doctor"
)

// nextStanding marks a standing request, before its age.
const nextStanding = "standing, "

// NextLines is what swarm.sh next says of the requests in all at now: a line for each open one, by its id and
// age, in all's order, and none for an ended one. With readErr, the error of reading them, it is one line that
// says why, never none, as no line means that no request is open.
func NextLines(all []Request, readErr error, now time.Time) []string {
	if readErr != nil {
		return []string{fmt.Sprintf(nextUnread, strings.ReplaceAll(readErr.Error(), "\n", "; "))}
	}
	var lines []string
	for _, q := range all {
		if q.End != "" {
			continue
		}
		mark := ""
		if q.Standing {
			mark = nextStanding
		}
		lines = append(lines, fmt.Sprintf(nextOpen, q.ID, mark, next.WaitAgeWords(q.Opened, now)))
	}
	return lines
}
