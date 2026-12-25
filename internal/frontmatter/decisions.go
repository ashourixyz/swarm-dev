package frontmatter

// decisions.go reads a board item's decisions: block, the answers the user gave ahead of time to its
// **You:** steps, and the ids of those steps in its body.

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The decisions: block's key and the parts of a step id.
const (
	decisionsKey     = "decisions:"
	decisionsItem    = "- "
	decisionsAnswer  = ": "
	decisionsUnnamed = "you-"
)

var (
	// decisionsYou is a **You:** step: a line that starts with the mark, after its indent and an
	// optional list marker. A line that names the mark later in its text only talks about one.
	decisionsYou = regexp.MustCompile(`^\s*(?:\d+[.)]\s+|[-*+]\s+)?\*\*You:\*\*`)
	// decisionsNumbered is a numbered list item, 7. or 7) after its indent: its indent, its number, and
	// all of it up to its text, whose length is the indent its text and its own lines sit at.
	decisionsNumbered = regexp.MustCompile(`^([ \t]*)(\d+)[.)][ \t]+`)
	// decisionsDate is a decision's date, YYYY-MM-DD.
	decisionsDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
)

// Decision is one line of a decisions: block: the **You:** step it answers, the date and who gave it,
// and the answer.
type Decision struct {
	Step, Date, Who, Answer string
}

// Decisions is the item b's decisions: block, in its order: the `- <step> <YYYY-MM-DD> <who>:
// <answer>` lines under a `decisions:` line in its front matter, indented or not, up to the first line
// that is neither blank, indented nor such a line. It fails on a line of another form, a step named twice, and a decisions: line with a
// value of its own. An item with no block has none.
func Decisions(b []byte) ([]Decision, error) {
	var out []Decision
	in, delimiters := false, 0
	for _, l := range lines(b) {
		text := string(l.text)
		if text == fmDelimiter {
			if delimiters++; delimiters == 2 {
				break
			}
			continue
		}
		if delimiters != 1 {
			continue
		}
		if in && strings.TrimSpace(text) == "" {
			continue // a blank line inside the block does not end it
		}
		if in && (strings.TrimLeft(text, " \t") != text || strings.HasPrefix(text, decisionsItem)) {
			d, err := decisionsLine(strings.TrimSpace(text))
			if err != nil {
				return nil, err
			}
			if slices.ContainsFunc(out, func(o Decision) bool { return o.Step == d.Step }) {
				return nil, errors.New("decisions: step " + d.Step + " is named twice")
			}
			out = append(out, d)
			continue
		}
		in = false
		if rest, ok := strings.CutPrefix(text, decisionsKey); ok {
			if strings.TrimSpace(rest) != "" {
				return nil, errors.New("decisions: its lines go below it, one `- <step> <YYYY-MM-DD> <who>: <answer>` each")
			}
			in = true
		}
	}
	return out, nil
}

// decisionsLine reads one block line, its indent gone.
func decisionsLine(text string) (Decision, error) {
	bad := errors.New("decisions: `" + text + "` is not `- <step> <YYYY-MM-DD> <who>: <answer>`")
	rest, ok := strings.CutPrefix(text, decisionsItem)
	if !ok {
		return Decision{}, bad
	}
	head, answer, ok := strings.Cut(rest, decisionsAnswer)
	f := strings.Fields(head)
	if !ok || len(f) != 3 || !decisionsDate.MatchString(f[1]) || strings.TrimSpace(answer) == "" {
		return Decision{}, bad
	}
	return Decision{Step: f[0], Date: f[1], Who: f[2], Answer: strings.TrimSpace(answer)}, nil
}

// YouSteps is the ids of the **You:** steps in the item b's body (after its front matter), each once,
// in their order. A step's id is the number of the numbered step (7. or 7)) it starts or sits in, as
// decisionsStep reads the list's nesting; a step in no numbered step is you-1, you-2 and so on in its
// order. A **You:** line inside a code fence counts too: reading fences wrong would hide the steps
// after one, and a story with a step hidden would read as decided while it is still open.
func YouSteps(b []byte) []string {
	var out []string
	cur, at, unnamed := "", 0, 0 // the open numbered step, and the indent its own lines sit at
	for _, l := range decisionsBody(b) {
		text := string(l.text)
		cur, at = decisionsStep(text, cur, at)
		if !decisionsYou.MatchString(text) {
			continue
		}
		id := cur
		if id == "" {
			unnamed++
			id = decisionsUnnamed + strconv.Itoa(unnamed)
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// decisionsStep reads the line text against the open numbered step cur (none when ""), whose own
// lines sit at indent at, and gives the step open after it. A numbered item indented less than at (or
// at most three spaces, with none open) opens a new step; one indented further sits in cur, as a
// nested list does. Any other line that is not blank ends cur.
func decisionsStep(text, cur string, at int) (string, int) {
	if strings.TrimSpace(text) == "" {
		return cur, at
	}
	indent := len(text) - len(strings.TrimLeft(text, " \t"))
	m := decisionsNumbered.FindStringSubmatch(text)
	switch {
	case m != nil && (cur == "" && indent <= 3 || cur != "" && indent < at):
		return m[2], len(m[0])
	case cur != "" && indent >= at:
		return cur, at
	}
	return "", 0
}

// decisionsBody is b's lines past its front matter: past the second line that is exactly ---, or
// all of them when it has no second.
func decisionsBody(b []byte) []line {
	all := lines(b)
	delimiters := 0
	for i, l := range all {
		if string(l.text) == fmDelimiter {
			if delimiters++; delimiters == 2 {
				return all[i+1:]
			}
		}
	}
	return all
}

// DecisionsUnknown is a line for each decision in ds whose step is none of steps, joined by "; ", or
// "" when each names one.
func DecisionsUnknown(ds []Decision, steps []string) string {
	var bad []string
	for _, d := range ds {
		if !slices.Contains(steps, d.Step) {
			bad = append(bad, "decisions: step "+d.Step+" is no **You:** step")
		}
	}
	return strings.Join(bad, "; ")
}

// Decided is the item's decisions, when it has a **You:** step and every one has a decision:
// `decided: <step> (<who>, <date>): <answer>`, each step in its order and joined by "; ". It is "" for
// an item with no **You:** step, one with a step undecided, and one whose block does not read
// (Decisions fails), which board-pr open refuses, and one that is gone. Its error is a read that failed.
func (r Reader) Decided(item string) (string, error) {
	data, err := r.Store.ReadFile(item)
	if err != nil {
		if r.gone(item) {
			return "", nil
		}
		return "", err
	}
	ds, err := Decisions(data)
	steps := YouSteps(data)
	if err != nil || len(steps) == 0 {
		return "", nil
	}
	var parts []string
	for _, s := range steps {
		i := slices.IndexFunc(ds, func(d Decision) bool { return d.Step == s })
		if i < 0 {
			return "", nil
		}
		parts = append(parts, s+" ("+ds[i].Who+", "+ds[i].Date+"): "+ds[i].Answer)
	}
	return "decided: " + strings.Join(parts, "; "), nil
}
