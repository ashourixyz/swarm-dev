package sections

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/recurring"
	"github.com/redscaresu/swarm-dev/internal/report"
)

// retroRecurringName is the recurring section's name: its marker is bin/sections/retro/recurring.
const retroRecurringName = "recurring"

func init() {
	Register(RetroRunner, retroRecurringName, Section{Run: retroRecurring})
}

// retroRecurring is retro's recurring section, which retro_recurring.py was: the finding kinds fixed
// or escaped on 3 or more distinct PRs from the window's day through today, folded, that have no
// check, as recurring.RetroRows lists them. It reads findings.tsv's fixed and escaped rows
// (recurring.DatedFixes, through the findings readers' reviewer list), takes today from internal/clock, and
// finds a kind's check story with recurring.CheckStory on the board through in.Repo.
// It prints RetroRows' lines, or the one line that says none is left. A day that is not YYYY-MM-DD,
// a findings.tsv it cannot read, and a check story git cannot look up print the error on stderr and
// exit 1 with nothing on stdout, where the Python raised before it printed. The wrong number of
// arguments exits 2.
func retroRecurring(in Input) int {
	r, err := ReadRetro(in.Args)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, retroRecurringName+": "+err.Error())
		return 2
	}
	lines, err := retroRecurringLines(in, r)
	if err != nil {
		_, _ = fmt.Fprintln(in.Stderr, retroRecurringName+": "+err.Error())
		return 1
	}
	if _, err := io.WriteString(in.Stdout, strings.Join(lines, "\n")+"\n"); err != nil {
		return 1
	}
	return 0
}

// retroRecurringLines is the section's lines over r's day, findings and board, or the first error.
func retroRecurringLines(in Input, r Retro) ([]string, error) {
	since, err := time.Parse(time.DateOnly, r.Value("day"))
	if err != nil {
		return nil, fmt.Errorf("the window's day %q is not YYYY-MM-DD", r.Value("day"))
	}
	today, err := clock.Today()
	if err != nil {
		return nil, err
	}
	fixes, err := recurring.DatedFixes(report.Findings{Store: in.Store, Getenv: in.Getenv}, r.Value("findings"), today)
	if err != nil {
		return nil, err
	}
	var checkErr error
	check := func(kind string) (recurring.Check, bool) {
		c, ok, err := recurring.CheckStory(in.Repo, r.Value("board"), kind)
		if err != nil && checkErr == nil {
			checkErr = err
		}
		return c, ok
	}
	lines := recurring.RetroRows(fixes, check, recurring.Through(since, today))
	if checkErr != nil {
		return nil, checkErr
	}
	return lines, nil
}
