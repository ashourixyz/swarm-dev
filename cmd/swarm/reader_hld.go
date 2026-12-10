package main

import (
	"errors"
	"path"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/frontmatter"
	"github.com/redscaresu/swarm-dev/internal/hld"
)

// The _reader forms over the board's HLDs, each run by bash in bin/lib/board.sh: item-hld by
// item_hld, item-grants by granted_merge, hld-grants by hld_grants, hld-due by hld_due, epics-last by
// epics_last, hld-epics by hld_epics and hld-resuming by plannable_epics.
const (
	readerItemHLD     = "item-hld"
	readerItemGrants  = "item-grants"
	readerHLDGrants   = "hld-grants"
	readerHLDDue      = "hld-due"
	readerEpicsLast   = "epics-last"
	readerHLDEpics    = "hld-epics"
	readerHLDResuming = "hld-resuming"
)

// The words a yes-or-no form prints for each file, the in-repo argument's two values, as bash's
// BOARD_IN_REPO holds them, and the end of a board file's name.
const (
	readerHLDYes    = "yes"
	readerHLDNo     = "no"
	readerHLDInRepo = "1"
	readerHLDOut    = "0"
	readerHLDExt    = ".md"
)

// readerHLDForm is one form over the board's HLDs: lead is how many arguments come before its files,
// inRepo says the one lead argument is 0 or 1 (BOARD_IN_REPO), and line is its answer for one file,
// given those arguments.
type readerHLDForm struct {
	lead   int
	inRepo bool
	use    string // the arguments, as its usage line names them
	line   func(c *call, lead []string, file string) (string, error)
}

// readerHLDForms is the table of the forms reader_hld.go registers, by name.
var readerHLDForms = map[string]readerHLDForm{
	readerItemHLD:     {lead: 2, use: "<epics dir> <hld dir> <item>...", line: readerHLDItem},
	readerItemGrants:  {use: "<item>...", line: readerHLDItemGrants},
	readerHLDGrants:   {use: "<hld file>...", line: readerHLDFileGrants},
	readerHLDDue:      {lead: 1, inRepo: true, use: "<in-repo 0|1> <hld file>...", line: readerHLDFileDue},
	readerEpicsLast:   {use: "<hld file>...", line: readerHLDFileEpicsLast},
	readerHLDEpics:    {use: "<hld name>...", line: readerHLDNameEpics},
	readerHLDResuming: {lead: 1, inRepo: true, use: "<in-repo 0|1> <epic file>...", line: readerHLDEpicResuming},
}

func init() {
	for name := range readerHLDForms {
		registerReader(name, readerForm{run: func(c *call) int { return readerHLD(c, name) }})
	}
}

// readerHLD is `_reader <form> [lead args] <file>...` for a form of readerHLDForms: one line for each
// file, in their order, each its answer and a LF, printed in one write once every file is read, so
// bash can pair the lines with the files it passed. A read bash took as no value goes on stderr, each
// of its lines after "swarm: ", and the file gets the answer bash gave. A grants: that dies (its
// *hld.DieError) goes on stderr as die prints it, the file gets an empty line, the run goes on to the
// next file, and it exits 1 after the last; with one file that is bash's die, its partial grants
// aside, which every caller drops. Else it exits 0. Too few arguments, or an in-repo argument that is
// not 0 or 1, exits exitUsage with one line; a stdout that fails to take the lines exits 1.
func readerHLD(c *call, name string) int {
	f := readerHLDForms[name]
	if len(c.args) <= f.lead {
		return c.die(exitUsage, "_reader "+name+" takes "+f.use+", and was given "+strconv.Itoa(len(c.args))+" argument(s)")
	}
	lead, files := c.args[:f.lead], c.args[f.lead:]
	if f.inRepo && lead[0] != readerHLDInRepo && lead[0] != readerHLDOut {
		return c.die(exitUsage, "_reader "+name+": the in-repo argument is "+strconv.Quote(lead[0])+", not 0 or 1")
	}
	var out strings.Builder
	code := 0
	for _, file := range files {
		v, err := f.line(c, lead, file)
		var die *hld.DieError
		switch {
		case errors.As(err, &die):
			code = c.die(1, die.Msg)
			v = ""
		case err != nil:
			for _, l := range strings.Split(err.Error(), "\n") {
				_, _ = c.stderr.Write([]byte("swarm: " + l + "\n"))
			}
		}
		out.WriteString(v + "\n")
	}
	if _, err := c.stdout.Write([]byte(out.String())); err != nil {
		return c.die(1, "_reader "+name+": cannot print: "+err.Error())
	}
	return code
}

// readerHLDReader is the frame's board, read through the call's store.
func readerHLDReader(c *call) frontmatter.Reader {
	return frontmatter.Reader{Store: c.store, Board: c.frame.board, ProjectDir: c.frame.project}
}

// readerHLDPlan is the frame's board for the planning reads, in the repo when inRepo is 1.
func readerHLDPlan(c *call, inRepo string) hld.PlanBoard {
	return hld.PlanBoard{Reader: readerHLDReader(c), InRepo: inRepo == readerHLDInRepo}
}

// readerHLDBool is a yes-or-no form's word for b.
func readerHLDBool(b bool) string {
	if b {
		return readerHLDYes
	}
	return readerHLDNo
}

// readerHLDItem is item-hld's line: hld.ItemHLD over the item, its epics and hld dirs the two lead
// arguments (an empty one is the board's): the agreed HLD file, or "".
func readerHLDItem(c *call, lead []string, item string) (string, error) {
	return hld.ItemHLD(readerHLDReader(c), item, lead[0], lead[1])
}

// readerHLDItemGrants is item-grants' line: the grants of the agreed HLD over the item (ItemHLD, the
// board's epics and hld dirs, then Grants), space-separated in their order, or "" for an item under
// none, as bash's item_hld then hld_grants give them.
func readerHLDItemGrants(c *call, _ []string, item string) (string, error) {
	h, err := hld.ItemHLD(readerHLDReader(c), item, "", "")
	if h == "" {
		return "", err
	}
	g, gerr := readerHLDFileGrants(c, nil, h)
	return g, errors.Join(err, gerr)
}

// readerHLDFileGrants is hld-grants' line: hld.Grants over the file, space-separated in their order,
// with its *hld.DieError when its grants: dies.
func readerHLDFileGrants(c *call, _ []string, file string) (string, error) {
	g, err := hld.Grants(readerHLDReader(c), file)
	return strings.Join(g, " "), err
}

// readerHLDFileDue is hld-due's line: hld.PlanBoard.Due over the file, plan, finish or "".
func readerHLDFileDue(c *call, lead []string, file string) (string, error) {
	return readerHLDPlan(c, lead[0]).Due(file)
}

// readerHLDFileEpicsLast is epics-last's line: yes when ## Epics is the HLD's last section
// (hld.PlanBoard.EpicsLast over the board's epics), else no.
func readerHLDFileEpicsLast(c *call, _ []string, file string) (string, error) {
	last, err := readerHLDPlan(c, readerHLDInRepo).EpicsLast(file)
	return readerHLDBool(last), err
}

// readerHLDNameEpics is hld-epics' line: the slug of each epic on the board whose hld: is the name
// (hld.PlanBoard.Epics), space-separated in board order, or "" for none.
func readerHLDNameEpics(c *call, _ []string, name string) (string, error) {
	epics, err := readerHLDPlan(c, readerHLDInRepo).Epics(name, false)
	slugs := make([]string, 0, len(epics))
	for _, e := range epics {
		slugs = append(slugs, readerHLDSlug(e))
	}
	return strings.Join(slugs, " "), err
}

// readerHLDEpicResuming is hld-resuming's line: yes when a rerun of an interrupted /plan-hld will
// overwrite the epic (hld.PlanBoard.Resuming), else no; always no in the repo.
func readerHLDEpicResuming(c *call, lead []string, epic string) (string, error) {
	resuming, err := readerHLDPlan(c, lead[0]).Resuming(epic)
	return readerHLDBool(resuming), err
}

// readerHLDSlug is `basename <file> .md`: the file's last part, less a .md that is not the whole of it.
func readerHLDSlug(file string) string {
	base := path.Base(file)
	if base == readerHLDExt {
		return base
	}
	return strings.TrimSuffix(base, readerHLDExt)
}
