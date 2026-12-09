package outcomesrows

// This file holds the reader as a whole: the builder lines of agents.tsv, each read with its session
// log, paired with events.tsv, and the row printed for each from since on.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// agentCols is how many fields a builder line of agents.tsv has; a line with any other number is
// skipped.
const agentCols = 7

// The agents.tsv columns a row prints, besides those the pairing reads.
const (
	effortCol  = 5
	sessionCol = 6
)

// Paths are the files and folders the reader reads: agents.tsv, events.tsv, the Claude Code projects
// folder and close's archive of session logs.
type Paths struct {
	Agents, Events, Projects, Archive string
}

// Reader reads outcomes' rows, as outcomes_rows.py did: Logs reads each build's session log, and
// Rules pairs events.tsv with the builds.
type Reader struct {
	Logs
	Rules
}

// Rows is one row per builder line of agents.tsv (agentCols fields, its role one of roles), in
// agents.tsv order, for each build of an agents.tsv day at or after since. Every build is paired, a
// build before since among them, so a retry's attempts and tell:findings times count the earlier
// builds. A missing events.tsv reads as no events. An agents.tsv or events.tsv there that cannot be
// read, and a session log whose cwd is set and no string (ErrCwdNotText), are an error, where the
// Python stopped, and no row is given.
func (r Reader) Rows(p Paths, since string, roles []string) ([]string, error) {
	agents, err := r.Store.ReadFile(p.Agents)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", p.Agents, err)
	}
	var builds []*Build
	var paths []string // each build's session log, "" for none
	for _, line := range Lines(agents) {
		f := strings.Split(line, "\t")
		if len(f) != agentCols || !slices.Contains(roles, f[roleCol]) {
			continue
		}
		path := r.SessionLog(p.Projects, f[sessionCol], p.Archive)
		slug, err := r.SlugOf(path, f[nameCol])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		builds = append(builds, NewBuild(f, slug, r.StartedOf(path), r.Loc))
		paths = append(paths, path)
	}
	events, err := r.events(p.Events)
	if err != nil {
		return nil, err
	}
	r.Pair(builds, events)
	var rows []string
	for i, b := range builds {
		if b.Fields[dayCol] >= since {
			rows = append(rows, r.row(b, paths[i]))
		}
	}
	return rows, nil
}

// events are events.tsv's lines, none when it does not exist (os.path.exists: a failed stat counts
// as missing).
func (r Reader) events(path string) ([]string, error) {
	if _, err := r.Store.Stat(path); err != nil {
		return nil, nil
	}
	b, err := r.Store.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return Lines(b), nil
}

// row is a build's row, tab-separated: day, slug, role, model, effort, cost_usd, tokens, the four
// steer counts, attempts, pulls, started, the four token counts, close_cause, the six escalation
// steps, subagent_cost_usd, subagent_cost_by_model, subagent_tokens and the slug's tell:findings
// times. With no session log, the cost and token columns are empty and pulls is "-".
func (r Reader) row(b *Build, path string) string {
	cost, tokens := "", ""
	own := []string{"", "", "", ""}
	subCost, subModels, subTokens := "", "", ""
	if path != "" {
		u := r.Usage(path)
		cost, tokens, own = u.Cost(), u.Tokens(), u.OwnTokens()
		subCost, subModels, subTokens = u.SubCost(), u.SubModels(), u.SubTokens.String()
	}
	f := b.Fields
	cols := []string{f[dayCol], b.Slug, f[roleCol], f[modelCol], f[effortCol], cost, tokens} // outcome-scan: ok agents.tsv's model column, not events.tsv's outcome
	cols = append(cols, b.Counts()...)
	cols = append(cols, strconv.Itoa(b.N), r.Pulls(path), b.Started)
	cols = append(cols, own...)
	cols = append(cols, b.Cause)
	cols = append(cols, b.Steps()...)
	cols = append(cols, subCost, subModels, subTokens, strings.Join(b.SlugTimes, " "))
	return strings.Join(cols, "\t")
}
