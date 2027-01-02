package main

// request.go is swarm.sh request, which keeps what the user asked for in the project's store
// (internal/requests). Only the lead's session may run it. The words come from a file and never from an
// argument, which the process list and events.tsv would show, so no error here quotes an argument or the
// words.

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/leadfile"
)

const (
	requestCommand  = "request"
	requestStanding = "--standing" // marks work with no end
)

// requestFailed is the exit code of a run that was refused or stored nothing.
const requestFailed = 1

// requestVerb is one verb of the command.
type requestVerb struct {
	form string                                                 // its arguments, for the usage line
	run  func(c *call, record sqlite.Record, args []string) int // args are those after the verb
}

// requestVerbs are the verbs by name. Each verb's file adds its own from an init.
var requestVerbs = map[string]requestVerb{}

func init() {
	register(requestCommand, entry{needsFrame: true, run: func(c *call) int { return requestCmd(c, recordStore(c)) }})
	requestVerbs["add"] = requestVerb{form: "[" + requestStanding + "] <file>", run: requestAdd}
}

// requestCmd is the entry, over the store record. It checks the session before it looks at an argument, so
// no verb can run without the check.
func requestCmd(c *call, record sqlite.Record) int {
	if why := requestNotLead(c); why != "" {
		return requestDie(c, why)
	}
	if len(c.args) > 0 {
		if verb, ok := requestVerbs[c.args[0]]; ok {
			return verb.run(c, record, c.args[1:])
		}
	}
	return requestUsage(c)
}

// requestNotLead is why this session may not change a request, and "" for the session that leads c's
// project (hookLead.leads). It names swarm.sh lead only when no lead is recorded, since that command would
// take the lead from a session that has it. It is a check and no wall: a process with the user's rights can
// open the store's file, and a subagent of the lead runs in the lead's session.
func requestNotLead(c *call) string {
	if os.Getenv(leadCmdEnvAgent) != "" || os.Getenv(leadCmdEnvGhCaller) != "" {
		return "an agent's session records and changes no request (" + leadCmdEnvAgent + " or " + leadCmdEnvGhCaller + " is set)"
	}
	session := os.Getenv(leadfile.EnvSession)
	if (hookLead{store: c.store, agents: herdr.Runner{Ctx: c.ctx}, getenv: os.Getenv, session: session}).leads(c.frame.project) {
		return ""
	}
	if !leadfile.ValidID(session) {
		return "only the lead records and changes a request, and " + leadfile.EnvSession + " holds no session id to tell it by"
	}
	rows, err := leadfile.File{Store: c.store, Path: leadfile.Path(c.frame.project)}.Read()
	if err != nil {
		return "only the lead records and changes a request, and the lead file cannot be read: " + err.Error()
	}
	state := leadfile.Replay(rows)
	if state.Lead == "" {
		return "only the lead records and changes a request, and no lead is recorded: run swarm.sh lead in the session that leads, then try again"
	}
	if by, ok := state.Superseded(session); ok {
		return leadfile.SupersededLine(by.At)
	}
	return "another session leads this project, and only that one records and changes a request"
}

// requestAdd is the verb add: it stores the one line of the file it is given as a request of the lead's.
// The file stays as it is, for the lead to delete once the line is stored.
func requestAdd(c *call, record sqlite.Record, args []string) int {
	standing := len(args) > 0 && args[0] == requestStanding
	if standing {
		args = args[1:]
	}
	if len(args) != 1 {
		return requestUsage(c)
	}
	// A regular file alone: a pipe's text is gone once read, and one with no writer would wait forever.
	text, err := store.Files{}.ReadRegular(args[0])
	if err != nil {
		return requestDie(c, "the file to read the line from cannot be read, and nothing was stored: "+requestFileWhy(err))
	}
	id, err := record.RequestAdd(strings.TrimSuffix(string(text), "\n"), standing, clock.Real())
	if err != nil {
		return requestDie(c, err.Error()+". The file still holds the text.")
	}
	_, _ = fmt.Fprintf(c.stdout, "request %d: recorded\n", id) // the request is stored, also when stdout takes no line
	return 0
}

// requestFileWhy is why a file could not be read, without its path: the lead may have typed the words there.
func requestFileWhy(err error) string {
	if at := (*fs.PathError)(nil); errors.As(err, &at) {
		return at.Err.Error()
	}
	return "the system gave no reason"
}

// requestDie ends the run with why, on one line, as an error of several parts has a newline between them.
func requestDie(c *call, why string) int {
	return c.die(requestFailed, requestCommand+": "+strings.ReplaceAll(why, "\n", "; "))
}

// requestUsage ends a run whose arguments fit no verb with each verb's form.
func requestUsage(c *call) int {
	var forms []string
	for _, name := range slices.Sorted(maps.Keys(requestVerbs)) {
		forms = append(forms, "swarm.sh "+requestCommand+" "+name+" "+requestVerbs[name].form)
	}
	return c.die(exitUsage, "usage: "+strings.Join(forms, " | "))
}
