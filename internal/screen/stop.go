package screen

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/pathhash"
)

// This file ports bin/lib/agents.sh's pane_stop, stop_id and pane_sum. pane_stop was awk, so Stop
// splits the text at \n alone, as awk read its records, and counts lines from 1 as awk's NR did; its
// patterns take whitespace as the package's other patterns do (pyS), as APIStop, which it shares, does.

// The kinds of stop Stop gives beside KindAPIError.
const (
	KindModelError = "model-error"
	KindAutoDenied = "auto-denied"
)

// AutoDenied is the tool result (⎿) Claude Code gives when its auto mode classifier denies an action.
// An agent's own text quoting it has no ⎿ and is no stop.
var AutoDenied = regexp.MustCompile(`^` + pyS + `*⎿` + pyS + `*Error: Permission for this action was denied by the Claude Code auto mode classifier`)

// stopStatus is a 400 or 404 at the start of an API error's text, and stopModel words that name the
// model, in any case: together they make the API error a model error.
var (
	stopStatus = regexp.MustCompile(`^40[04](?:[^0-9]|$)`)
	stopModel  = regexp.MustCompile(`(?i)model id(?:[^a-z]|$)|model identifier|inference profile|model_not_found`)
)

// stopMarker is what pane_stop cut from the start of the stop's line: whitespace, then ⎿, ⏺ or ●,
// then whitespace.
var stopMarker = regexp.MustCompile(`^` + pyS + `*(?:⎿|⏺|●)?` + pyS + `*`)

// PaneStop is the stop a pane's last turn ended on, the fields of pane_stop's line.
type PaneStop struct {
	Line   int    // the stop's line number, from 1
	Kind   string // KindAPIError, KindModelError or KindAutoDenied
	Prompt int    // the line number of the last submitted prompt above the stop, 0 for none
	Text   string // the stop's line with its marker cut (stopMarker)
}

// Tab is s as pane_stop printed it, "<line>\t<kind>\t<prompt>\t<text>", with no newline.
func (s PaneStop) Tab() string {
	return fmt.Sprintf("%d\t%s\t%d\t%s", s.Line, s.Kind, s.Prompt, s.Text)
}

// stopLines splits text into lines as awk read it from a here-string or a file: at each \n, with no
// line after a final one.
func stopLines(text string) []string {
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// Stop is the stop text's last turn ended on, as pane_stop read it, and false for none. It reads
// turnLines, so the input box is not read. The stop is an APIStop line (KindModelError when its text
// starts with a 400 or 404 and names the model, else KindAPIError) or an AutoDenied tool result, with
// no reply (⏺ or ● at any indent) and no submitted prompt (a StopLine at the margin, `> text` or
// `❯ text`) after it. An agent's indented `API Error:` is neither.
func Stop(text string) (PaneStop, bool) {
	var s PaneStop
	prompt := 0
	for i, l := range turnLines(stopLines(text)) {
		n := i + 1
		switch {
		case APIStop.MatchString(l):
			e := strings.TrimLeftFunc(l[APIStop.FindStringIndex(l)[1]:], pySpace)
			s = PaneStop{Line: n, Kind: KindAPIError, Prompt: prompt}
			if stopStatus.MatchString(e) && stopModel.MatchString(e) {
				s.Kind = KindModelError
			}
		case StopLine.MatchString(l):
			s = PaneStop{}
			if strings.HasPrefix(l, ">") || strings.HasPrefix(l, "❯") {
				prompt = n
			}
		case AutoDenied.MatchString(l):
			s = PaneStop{Line: n, Kind: KindAutoDenied, Prompt: prompt}
		}
	}
	if s.Line == 0 {
		return PaneStop{}, false
	}
	l := stopLines(text)[s.Line-1]
	s.Text = l[len(stopMarker.FindString(l)):]
	return s, true
}

// StopID is stop_id's id for s in text, "<turn>/<line>": the cksum (Sum's form, its space a -) of
// text's lines from s's prompt to s, each with its newline, "-" when s has no prompt, then the cksum
// of s's text.
func StopID(text string, s PaneStop) string {
	turn := "-"
	if s.Prompt > 0 {
		ls := stopLines(text)
		turn = stopCksum(strings.Join(ls[s.Prompt-1:min(s.Line, len(ls))], "\n") + "\n")
	}
	return turn + "/" + stopCksum(s.Text)
}

// stopCksum is cksum's "<crc> <length>" for data, with a - for the space.
func stopCksum(data string) string {
	return fmt.Sprintf("%d-%d", pathhash.CRC(data), len(data))
}

// Sum is pane_sum's checksum of a pane's text, cksum's "<crc> <length>", taken as bash took it:
// trailing newlines cut, as $(...) cut them.
func Sum(text string) string {
	text = strings.TrimRight(text, "\n")
	return fmt.Sprintf("%d %d", pathhash.CRC(text), len(text))
}
