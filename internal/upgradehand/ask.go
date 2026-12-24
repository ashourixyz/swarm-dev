// Package upgradehand holds swarm.sh upgrade's handovers (bin/lib/lifecycle.sh), moved to Go file by
// file. Nothing runs them yet: the upg-wire story wires them into the upgrade entry.
package upgradehand

// This file is the asks for each conductor's handover: upgrade_ask, upgrade_request,
// upgrade_conductor_gone, upgrade_say and upgrade_env, rule for rule and text for text. The agent's
// state, the prompt, the note, the run's left, closed and summary lines, the unanswered bound and the
// round's story table come in as funcs in AskDeps, which upg-wire fills.

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/notes"
	"github.com/redscaresu/swarm-dev/internal/upgrade"
)

// The states AskDeps.State gives that Ask and Say act on, as upgrade_state prints them.
const (
	askIdle = "idle"
	askGone = "gone"
)

// How a conductor was asked, as bash's asked- file holds it (UPGRADE_SAID).
const (
	AskPrompt = "prompt"
	AskNote   = "note"
)

// The conductor's role and the backlog's epic, as upgrade_env reads them.
const (
	askConduct = "conduct"
	askBacklog = "backlog"
)

// askPaused ends the pause marker beside the conductor's inbox (upgrade_paused); askHandover and
// askHandoverN name a handover file, .swarm/handover-<epic>-<date>[-<n>].md.
const (
	askPaused    = ".upgrade"
	askHandover  = "handover-%s-%s.md"
	askHandoverN = "handover-%s-%s-%d.md"
	askSwarm     = ".swarm"
	askStories   = "stories"
	askStoryExt  = ".md"
)

// The texts Ask, Request and ConductorGone send and leave, word for word as bash's.
const (
	askRequest = "swarm.sh upgrade is moving this epic's agents to swarm-dev %s, restarting each with " +
		"--resume, so it keeps its context. Write a handover to %s: each open PR with its review round, " +
		"what its builder still owes, and any findings you have not sent. Then end your turn: start " +
		"nothing and run no wait or watch until upgrade tells you to carry on."
	askUnread   = "swarm.sh upgrade could not read your state, so it does not move you: ignore its request, and carry on as before, on the version you run."
	askNoEnv    = "asked for no handover: "
	askNotAsked = "could not be asked for a handover"
	askGoneWhy  = "its Claude session is gone, so it wrote no handover"
	askNotTold  = "%s: could not be told to carry on; tell it by hand"
)

// AskRecord is the run's record (internal/upgrade's Record) as AskHandovers keeps a conductor's
// handover in it.
type AskRecord interface {
	Marked(mark, name string) bool
	Mark(mark, name string)
	Unmark(mark, name string)
	Kept(key, name string) (string, bool)
	Keep(key, name, value string)
}

// AskHandovers is, per conductor, what bash kept in the run's folder, kept in the run's record under
// bash's file names: its handover file (hand-, upgrade.ListMarkHand), how it was asked (asked-) and
// whether it was idle with its handover in this round (ready-). So the list's reads of hand- and the
// closed check's reopen, which drops all three, act on the same state the asks do. It reads a
// handover file through Store, as bash's -s does.
type AskHandovers struct {
	Store  iface.Store
	Record AskRecord
	// names is every conductor ever asked, for Names; the record says which still are.
	names map[string]bool
}

// NewAskHandovers is a run's empty handovers, kept in rec, reading files through st.
func NewAskHandovers(st iface.Store, rec AskRecord) *AskHandovers {
	return &AskHandovers{Store: st, Record: rec, names: map[string]bool{}}
}

// Asked says whether the run asked name for its handover (hand-).
func (h *AskHandovers) Asked(name string) bool { return h.Record.Marked(upgrade.ListMarkHand, name) }

// Names is the conductors the run asked for their handover, in name order.
func (h *AskHandovers) Names() []string {
	var out []string
	for _, n := range slices.Sorted(maps.Keys(h.names)) {
		if h.Asked(n) {
			out = append(out, n)
		}
	}
	return out
}

// Kept is name's handover file, "" when it was never asked (cat hand- that fails).
func (h *AskHandovers) Kept(name string) string {
	v, _ := h.Record.Kept(upgrade.ListMarkHand, name)
	return v
}

// How is how name was last asked, AskPrompt or AskNote, "" when it never was.
func (h *AskHandovers) How(name string) string {
	v, _ := h.Record.Kept(upgrade.ListMarkAsked, name)
	return v
}

// Ready says whether name was idle with its handover in this round (ready-).
func (h *AskHandovers) Ready(name string) bool { return h.Record.Marked(upgrade.ListMarkReady, name) }

// Unready drops name's ready mark, as rm -f ready- does.
func (h *AskHandovers) Unready(name string) { h.Record.Unmark(upgrade.ListMarkReady, name) }

// Written says whether name's handover file holds any text, as [[ -s ]] does.
func (h *AskHandovers) Written(name string) bool { return askNonEmpty(h.Store, h.Kept(name)) }

// askHand keeps file as name's handover file (echo > hand-).
func (h *AskHandovers) askHand(name, file string) {
	h.names[name] = true
	h.Record.Keep(upgrade.ListMarkHand, name, file)
}

// askNonEmpty is [[ -s path ]]: the path, followed, is there and holds a byte or more.
func askNonEmpty(st iface.Store, path string) bool {
	if path == "" {
		return false
	}
	fi, err := st.Stat(path)
	return err == nil && fi.Size() > 0
}

// AskDeps is what Ask, Request, ConductorGone, Say and Env read and call. Project is PROJECT_DIR, Board
// BOARD and BuilderRoles BUILDER_ROLES. The texts Prompt and Note send have no line end: the wiring
// writes each to its file as bash's printf '%s\n' did.
type AskDeps struct {
	Store        iface.Store
	Hand         *AskHandovers
	Project      string
	Board        string
	BuilderRoles []string

	// Day is date +%F, the local date.
	Day func() string
	// State is upgrade_state: idle, gone, unknown or busy.
	State func(name, pane string) string
	// Unanswered is upgrade_unanswered <name> <state>: true once the bound has left name.
	Unanswered func(name, state string) bool
	// Prompt is deliver_prompt; Note is tell_agent <name> note, its output dropped.
	Prompt func(name, pane, text string) error
	Note   func(name, text string) error
	// Left is upgrade_left, Closed upgrade_closed, and Summary adds a line to the run's summary.
	Left    func(name, why string)
	Closed  func(name, pane string)
	Summary func(line string)
	// EpicEnv is epic_env <epic> ("" for the backlog's) and StoryEnv story_env <story file>: the env:
	// names, or the refusal as the error.
	EpicEnv  func(epic string) (string, error)
	StoryEnv func(story string) (string, error)
	// Story is the slug of the first row of the round's story table (upgrade_stories <name> builder)
	// whose builder is name, "" for none.
	Story func(name string) string
}

// Paused is upgrade_paused: the file beside the conductor's inbox that says upgrade asked it for a
// handover and has not yet told it to carry on.
func (d AskDeps) Paused(name string) string {
	return notes.Deps{Project: d.Project}.Inbox(name) + askPaused
}

// Ask is upgrade_ask <conductor> <pane> <epic> <version>: where the conductor is with its handover,
// true once it waits no more. The first time, its env: names are checked (refused: it is left, asked
// for nothing), its file is the first free .swarm/handover-<epic>-<date>[-<n>].md, and it is asked
// (Request). Each round its pause marker is kept fresh; one the unanswered bound leaves is unpaused,
// loses its ready mark and is told to carry on; a gone one goes to ConductorGone; an idle one with its
// file written is ready, and one asked by note that is idle with no file is asked again by prompt.
func (d AskDeps) Ask(name, pane, epic, version string) bool {
	if !d.Hand.Asked(name) {
		if _, err := d.Env(name, askConduct, epic); err != nil {
			d.Left(name, askNoEnv+err.Error())
			return true
		}
		d.Hand.askHand(name, d.askFree(epic))
		if d.Request(name, pane, version) != nil {
			_ = d.Store.Remove(d.Paused(name))
			d.Left(name, askNotAsked)
			return true
		}
	}
	_ = d.Store.WriteFile(d.Paused(name), nil)
	st := d.State(name, pane)
	if d.Unanswered(name, st) { // left: unpaused, and told to carry on, as at the end of the wait
		_ = d.Store.Remove(d.Paused(name))
		d.Hand.Unready(name)
		if d.Say(name, pane, askUnread) != nil {
			d.Summary(fmt.Sprintf(askNotTold, name))
		}
		return true
	}
	switch st {
	case askGone:
		d.ConductorGone(name, pane)
		return true
	case askIdle:
		if d.Hand.Written(name) {
			d.Hand.Record.Mark(upgrade.ListMarkReady, name)
			return true
		}
		if d.Hand.How(name) == AskNote {
			_ = d.Request(name, pane, version)
		}
	}
	d.Hand.Unready(name)
	return false
}

// askFree is the first handover file of epic today that is not there: .swarm/handover-<epic>-<date>.md,
// else -2, -3 and on.
func (d AskDeps) askFree(epic string) string {
	day := d.Day()
	dir := filepath.Join(d.Project, askSwarm)
	file := filepath.Join(dir, fmt.Sprintf(askHandover, epic, day))
	for n := 2; askThere(d.Store, file); n++ {
		file = filepath.Join(dir, fmt.Sprintf(askHandoverN, epic, day, n))
	}
	return file
}

// askThere is [[ -e path ]]: the path, followed, is there.
func askThere(st iface.Store, path string) bool {
	_, err := st.Stat(path)
	return err == nil
}

// Request is upgrade_request <conductor> <pane> <version>: the inbox folder and pause marker made,
// then the conductor asked (Say) to write its handover to its file and end its turn. How it went,
// prompt or note, is kept even when the send fails.
func (d AskDeps) Request(name, pane, version string) error {
	paused := d.Paused(name)
	if err := d.Store.MkdirAll(filepath.Dir(paused)); err != nil {
		return err
	}
	if err := d.Store.WriteFile(paused, nil); err != nil {
		return err
	}
	how, err := d.say(name, pane, fmt.Sprintf(askRequest, version, d.Hand.Kept(name)))
	d.Hand.Record.Keep(upgrade.ListMarkAsked, name, how)
	return err
}

// ConductorGone is upgrade_conductor_gone <conductor> <pane>: the asked conductor's Claude session is
// gone. Its pause and ready marks go; it is skipped as closed once its handover is written, else left.
func (d AskDeps) ConductorGone(name, pane string) {
	_ = d.Store.Remove(d.Paused(name))
	d.Hand.Unready(name)
	if d.Hand.Written(name) {
		d.Closed(name, pane)
		return
	}
	d.Left(name, askGoneWhy)
}

// Say is upgrade_say <conductor> <pane> <text>: a prompt when the conductor is idle, else a note in
// its inbox, which it reads after its wait.
func (d AskDeps) Say(name, pane, text string) error {
	_, err := d.say(name, pane, text)
	return err
}

// say is Say, and says which way the text went (UPGRADE_SAID).
func (d AskDeps) say(name, pane, text string) (string, error) {
	if d.State(name, pane) == askIdle {
		return AskPrompt, d.Prompt(name, pane, text)
	}
	return AskNote, d.Note(name, text)
}

// Env is upgrade_env <name> <role> [epic]: the env: names a restart gives name again. A conductor's
// are its epic's (EpicEnv, of none for the backlog's), a builder's its story's (StoryEnv, its story
// from the round's table), any other agent's none. A refusal is the error, its text the one bash
// printed as the names.
func (d AskDeps) Env(name, role, epic string) (string, error) {
	if role == askConduct {
		if epic == askBacklog {
			epic = ""
		}
		return d.EpicEnv(epic)
	}
	if !slices.Contains(d.BuilderRoles, role) {
		return "", nil
	}
	slug := d.Story(name)
	if slug == "" {
		return "", nil
	}
	return d.StoryEnv(filepath.Join(d.Board, askStories, slug+askStoryExt))
}
