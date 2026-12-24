package upgradeclosed

// This file is what bash still ran around Check: upgrade_skip_closed's reads and lines, upgrade_closed,
// upgrade_ident and upgrade_reopen (bin/lib/lifecycle.sh), rule for rule, with Check called in process
// in place of the _upgrade-closed entry. Nothing runs it yet: the port-upgrade epic wires it into
// internal/upgrade's ListDeps (SkipClosed and Reopen).

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/sessions"
	"github.com/redscaresu/swarm-dev/internal/upgrade"
	"github.com/redscaresu/swarm-dev/internal/upgradestate"
)

// The files SkipClosed leaves in the run's folder, as bash did: herdr's and Claude Code's lists the
// check read, and the run's list it read them over.
const (
	skipHerdrFile  = "herdr.json"
	skipClaudeFile = "claude.json"
	skipListFile   = "list"
)

// The marks Reopen drops beside the closed one: a conductor's handover file, its ask and its ready.
const (
	skipMarkAsked = "asked"
	skipMarkReady = "ready"
)

// skipCheckExit is the exit code _upgrade-closed gives for a Check error that is not ErrNoList
// (cmd/swarm/upgrade_closed.go), which the could-not-run line names.
const skipCheckExit = 1

// The lines SkipClosed and Reopen print or add to the summary.
const (
	skipCutLine      = "claude agents --json %s, so the closed check skips no agent for a gone session"
	skipCutWhy       = "did not answer within %s"
	skipUnreadWhy    = "could not be read"
	skipNoListLine   = "Claude Code's list of its sessions %s before the first round, so the closed check skipped no agent for a gone session"
	skipNoRunLine    = "the closed check could not run (exit %d), so it skipped no agent as closed"
	skipReopenedLine = "%s: a new agent in pane %s took its name after it was skipped as closed, so it is moved"
)

// skipConductRole is a conductor's role in the run's list.
const skipConductRole = "conduct"

// SkipRecord is the run's record as Skip reads and marks it: internal/upgrade's Record.
type SkipRecord interface {
	upgrade.ListRecord
	Unmark(mark, name string)
}

// Skip is what the closed check reads and calls. Input's AgentsLog, ResumeDir, StateDir, LeadPane and
// Backlog are Check's; SkipClosed sets the rest. Dir is the run's folder (UPGRADE_DIR), Out takes what
// bash printed on stdout. ReadClaude is `claude agents --json` within Bound (UPGRADE_READ_MS), giving
// upgradestate.ErrCut when the bound cut it off. Sid is upgrade_sid (upgradestate's Deps.Sid) and Epic
// upgrade_epic (internal/upgrade's List.Epic).
type Skip struct {
	Input
	Store      iface.Store
	Record     SkipRecord
	Out        io.Writer
	Dir        string
	Bound      time.Duration
	ReadClaude func(bound time.Duration) ([]byte, error)
	Sid        func(name, pane string) string
	Epic       func(name, role string) string
}

// SkipClosed is upgrade_skip_closed <want>: the closed check, run once, over the first round's read of
// herdr's list (herdr) and the run's list. With an agent in the list it reads Claude Code's list
// once; a read the bound cuts says so at once. A read that fails or is cut, and a list that is no list
// (ErrNoList), skip no agent for a gone session, and say so in the summary; a Check that fails
// otherwise skips none at all, and says so. Each agent Check gives has its epic kept, so its conductor
// hears of it, and is skipped as closed with the session Check found.
func (s *Skip) SkipClosed(want string, herdr []byte, list []upgrade.ListLine) {
	in := s.Input
	in.Want, in.List, in.Herdr, in.Claude = want, s.Dir+"/"+skipListFile, s.Dir+"/"+skipHerdrFile, ""
	why := ""
	if len(list) > 0 {
		in.Claude, why = s.skipReadClaude()
	}
	if why != "" {
		in.Claude = ""
	}
	closed, err := s.skipCheck(in, herdr, list)
	switch {
	case errors.Is(err, ErrNoList):
		why = skipUnreadWhy
	case err != nil:
		s.Record.Summary(fmt.Sprintf(skipNoRunLine, skipCheckExit))
	}
	if why != "" {
		s.Record.Summary(fmt.Sprintf(skipNoListLine, why))
	}
	for _, c := range closed {
		s.Epic(c.Name, c.Role)
		s.skipMark(c.Name, c.Pane+" "+c.Session)
	}
}

// skipReadClaude reads Claude Code's list into the run's folder: its path, or why it could not be read.
func (s *Skip) skipReadClaude() (path, why string) {
	path = s.Dir + "/" + skipClaudeFile
	data, err := s.ReadClaude(s.Bound)
	if errors.Is(err, upgradestate.ErrCut) {
		why = fmt.Sprintf(skipCutWhy, upgradestate.Said(s.Bound))
		_, _ = fmt.Fprintf(s.Out, skipCutLine+"\n", why) // a log that takes no line costs no answer
		return path, why
	}
	if err != nil || s.Store.WriteFile(path, data) != nil {
		return path, skipUnreadWhy
	}
	return path, ""
}

// skipCheck writes herdr's list and the run's list where in names them, as bash's files, and runs
// Check over them; a file it cannot write fails as Check's read of it would.
func (s *Skip) skipCheck(in Input, herdr []byte, list []upgrade.ListLine) ([]Closed, error) {
	var b strings.Builder
	for _, l := range list {
		b.WriteString(l.String() + "\n")
	}
	if err := s.Store.WriteFile(in.List, []byte(b.String())); err != nil {
		return nil, err
	}
	if err := s.Store.WriteFile(in.Herdr, append(append([]byte{}, herdr...), '\n')); err != nil {
		return nil, err
	}
	return Check(s.Store, in)
}

// Closed is upgrade_closed <name> <pane>: the run skips name as closed, its marker holding Ident's
// pane and session, so a new agent under the name is not skipped with it (Reopen). It is never waited
// on, sent a key or restarted, and Tally names it once on its `skipped (closed):` line.
func (s *Skip) Closed(name, pane string) { s.skipMark(name, s.Ident(name, pane)) }

// skipMark is upgrade_closed with its marker given: nothing when name is already skipped as closed.
func (s *Skip) skipMark(name, ident string) {
	if s.Record.Marked(upgrade.ListMarkClosed, name) {
		return
	}
	s.Record.Keep(upgrade.ListMarkClosed, name, ident)
	names, _ := s.Record.Kept(upgrade.RecordKeepClosed, "")
	s.Record.Keep(upgrade.RecordKeepClosed, "", names+" "+name)
}

// Ident is upgrade_ident <name> <pane>: the pane and its session, the one herdr has there now (Sid)
// or else agents.tsv's, space-separated.
func (s *Skip) Ident(name, pane string) string {
	sid := s.Sid(name, pane)
	if sid == "" {
		sid = sessions.Sessions{Store: s.Store}.SessionID(s.AgentsLog, name)
	}
	return pane + " " + sid
}

// Reopen is upgrade_reopen: each agent in list skipped as closed whose ident is not the one its marker
// holds, as when its conductor started a new agent under its name, has its marker, a conductor's
// handover records and its name on the `skipped (closed):` line dropped, so the run moves the new one,
// with a summary line saying so. It gives the conductors it reopened, in list order.
func (s *Skip) Reopen(list []upgrade.ListLine) []string {
	var reopened []string
	for _, l := range list {
		was, ok := s.Record.Kept(upgrade.ListMarkClosed, l.Name)
		if l.Name == "" || !ok || was == s.Ident(l.Name, l.Pane) {
			continue
		}
		for _, m := range []string{upgrade.ListMarkClosed, upgrade.ListMarkHand, skipMarkAsked, skipMarkReady} {
			s.Record.Unmark(m, l.Name)
		}
		s.skipDropName(l.Name)
		s.Record.Summary(fmt.Sprintf(skipReopenedLine, l.Name, l.Pane))
		if l.Role == skipConductRole {
			reopened = append(reopened, l.Name)
		}
	}
	return reopened
}

// skipDropName takes name off the run's names skipped as closed, each after a space.
func (s *Skip) skipDropName(name string) {
	names, _ := s.Record.Kept(upgrade.RecordKeepClosed, "")
	var kept strings.Builder
	for n := range strings.FieldsSeq(names) {
		if n != name {
			kept.WriteString(" " + n)
		}
	}
	s.Record.Keep(upgrade.RecordKeepClosed, "", kept.String())
}
