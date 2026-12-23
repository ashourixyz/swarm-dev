package resend

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/screen"
	"github.com/redscaresu/swarm-dev/internal/sessions"
)

// Verdict is Box's answer about an idle agent's pane.
type Verdict int

const (
	BoxClear   Verdict = iota // no paste in the box
	BoxUnsent                 // a paste in the box, and no turn since
	BoxUnknown                // a paste, and no session log to say whether a turn ran
	BoxTurned                 // a paste, and a turn since
)

// AnyTurn is the since that counts any turn in the session, where the slack is never read.
const AnyTurn = "-"

// ErrPaneText is a pane's text that is not UTF-8, which python3's strict read failed on.
var ErrPaneText = errors.New("the pane's text is not UTF-8")

// BoxQuery names the agent whose session Box reads: the last line of the agents.tsv at Log that names
// Name gives its session, under the Claude projects folder Projects. Since is the prompt's time, or
// AnyTurn; Slack is the seconds before Since a turn may start and still count.
type BoxQuery struct {
	Log, Name, Projects, Since, Slack string
}

// Box is resend_pass's box check: BoxClear when screen.UnsentBrief finds no paste in text's input box.
// Otherwise it asks sessions.TurnSince whether q's session has a turn later than q.Slack seconds before
// q.Since, or any turn with a Since of AnyTurn: BoxUnsent for none, BoxTurned for one and BoxUnknown
// when it cannot say. A Slack that is not a whole number reads as a turn, as panes.py's unreadable time
// does. It writes nothing. Its errors are ErrPaneText and TurnSince's, which the pass tries again next
// poll.
func Box(store iface.Store, q BoxQuery, text string) (Verdict, error) {
	if !utf8.ValidString(text) {
		return BoxUnknown, ErrPaneText
	}
	if !screen.UnsentBrief(text) {
		return BoxClear, nil
	}
	n := 0
	if q.Since != AnyTurn {
		var err error
		if n, err = strconv.Atoi(strings.TrimSpace(q.Slack)); err != nil {
			return BoxTurned, nil
		}
	}
	s := sessions.Sessions{Store: store, Projects: q.Projects}
	turn, err := s.TurnSince(s.SessionID(q.Log, q.Name), q.Since, n)
	if err != nil {
		return BoxUnknown, err
	}
	switch turn {
	case sessions.NoTurn:
		return BoxUnsent, nil
	case sessions.Turned:
		return BoxTurned, nil
	}
	return BoxUnknown, nil
}
