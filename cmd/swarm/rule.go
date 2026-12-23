package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/brief"
)

func init() {
	// bash runs `binary_run _rule <name> [args]` where a brief's rule moved to Go: project_rules
	// (bin/lib/build.sh) runs project-rules, conduct_brief the conductor's whole brief (conduct-brief,
	// internal/brief/conduct.go), and the conductor's merge, start and hold rules
	// (conduct_merge_rule and the six it reads) the names internal/brief/conduct_merge.go registers.
	// conduct-brief (internal/brief/conduct.go) is the conductor's whole brief, which the conduct entry
	// (conduct.go) writes in process; tests/diff_fixtures_conduct_brief.sh runs it here.
	register("_rule", entry{needsFrame: true, run: ruleEntry})
}

// ruleEntry is the _rule entry: `_rule <name> [args]` prints the text of the rule internal/brief's
// table holds under name, and on stderr what the rule says there (project-rules: a missing rules.md).
// It writes nothing and exits 0. With no name, a name the table lacks or the wrong number of arguments,
// it exits exitUsage with one line.
func ruleEntry(c *call) int {
	names := strings.Join(brief.Names(), ", ")
	if len(c.args) == 0 {
		return c.die(exitUsage, "_rule takes a rule ("+names+"), and was given none")
	}
	r, ok := brief.Lookup(c.args[0])
	if !ok {
		return c.die(exitUsage, "_rule has no rule '"+c.args[0]+"' (rules: "+names+")")
	}
	// A Frame rule (finding_rule, internal/brief/review_rules.go, and the conductor's brief) reads its
	// fields from the frame; a frame with no whole CAP_ROUND, or no PROJECT_BRIEF, dies here, before it prints.
	if r.Frame {
		fields, err := ruleFrameFields(c.frame)
		if err != nil {
			return c.die(exitUsage, "_rule: "+err.Error())
		}
		r = r.WithFrame(fields)
	}
	args := c.args[1:]
	if len(args) != r.Arity {
		return c.die(exitUsage, "usage: _rule "+c.args[0]+" "+r.Args+" (takes "+strconv.Itoa(r.Arity)+", was given "+strconv.Itoa(len(args))+")")
	}
	out, warn := r.Text(brief.Input{Store: c.store, Home: c.frame.home, Project: c.frame.project, Board: c.frame.board, Setting: c.frame.setting}, args)
	// The rule's text is the run's whole answer; a stream that fails to take it cannot be told so, as
	// bash's echo and cat went on too.
	_, _ = fmt.Fprint(c.stderr, warn)
	_, _ = fmt.Fprint(c.stdout, out)
	return 0
}

// ruleFrameFields is the frame's fields a Frame rule reads: CAP_ROUND, the findings log, CLAUDE_PROJECTS and
// PROJECT_BRIEF, or the error of the first that binary_run left unset or that is no whole number.
func ruleFrameFields(f frame) (brief.Input, error) {
	capRound, err := f.capRound()
	if err != nil {
		return brief.Input{}, err
	}
	projectBrief, err := f.projectBrief()
	if err != nil {
		return brief.Input{}, err
	}
	return brief.Input{CapRound: capRound, FindingsLog: f.findingsLog, Projects: f.claudeProjects, ProjectBrief: projectBrief}, nil
}
