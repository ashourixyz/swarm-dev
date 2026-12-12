package main

// next_prompts.go hands next.PromptLines its reads: wait --lead's queue and stuck record, and the
// stopped agents in the herdr list next already read, through the same row program prompt_lines runs
// (internal/stuckrows). It reads no pane.

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/next"
	"github.com/redscaresu/swarm-dev/internal/report"
	"github.com/redscaresu/swarm-dev/internal/sessiontail"
	"github.com/redscaresu/swarm-dev/internal/stuckrows"
)

// wait --lead's files PromptLines reads, under the project.
const (
	nextPromptsSeenFile  = "/.swarm/lead/seen"
	nextPromptsStuckFile = "/.swarm/lead/stuck"
)

// nextPromptsHead starts a prompt: line in the queue: with none there, there is nothing to read.
const nextPromptsHead = "prompt: "

// nextPromptsRoles is CO_WRITER_ROLES (bin/lib/lifecycle.sh): the roles whose agents talk with the
// user in their own pane, which prompt_lines never reads, so their rows are left out here too.
const nextPromptsRoles = "hld epic"

// nextPromptsMinutesKey is the setting a prompt stop's wait is measured in.
const nextPromptsMinutesKey = "question_minutes"

// prompts is next.PromptLines over this run's reads. With no prompt: line in the queue it reads
// nothing more. The rows are checked only against a herdr list that worked and a row program that
// read it; otherwise every queue line stays, as wait --lead keeps them when it cannot check.
func (w *nextWire) prompts() []string {
	project := w.c.frame.project
	seen, err := w.base.ReadFile(project + nextPromptsSeenFile)
	if err != nil || !bytes.Contains(seen, []byte(nextPromptsHead)) {
		return nil
	}
	in := next.PromptIn{Seen: seen, Now: clock.Real().Unix()}
	in.QuestionMinutes, _ = strconv.Atoi(w.c.frame.setting(nextPromptsMinutesKey))
	in.Stuck, _ = w.base.ReadFile(project + nextPromptsStuckFile) // no record: every line has moved on
	if listing, ok := w.agentList(); ok {
		rows, err := stuckrows.Rows(stuckrows.Input{
			Agents: []byte(listing), Own: strings.Join(w.ownPanes(), " "), Roles: nextPromptsRoles,
			AgentsLog: w.c.readOrNil(w.c.frame.agentsLog), Stuck: in.Stuck, Work: w.promptsWork,
		})
		in.Rows, in.Checked = rows, err == nil
	}
	return next.PromptLines(in)
}

// promptsWork is the epoch second of the newest own work in session's main log, as _stuck-rows reads
// it, and false with no log, no such entry or a read that failed.
func (w *nextWire) promptsWork(session string) (int64, bool) {
	path := report.Logs{Store: w.c.store}.SessionLog(w.c.frame.claudeProjects, session, "")
	if path == "" {
		return 0, false
	}
	t, ok, err := sessiontail.LastWork(w.c.store, path)
	return t, ok && err == nil
}
