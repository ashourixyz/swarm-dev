package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/gh"
	"github.com/redscaresu/swarm-dev/internal/adapter/herdr"
	"github.com/redscaresu/swarm-dev/internal/agentenv"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/logins"
)

// storyLoginsBound is how long each login's read may take.
const storyLoginsBound = 10 * time.Second

// storyLoginsGh is gh's read of its own login, which GitHub charges nothing for. gh auth status exits 1
// offline, and for another host's login, so it cannot tell.
var storyLoginsGh = []string{"api", "--hostname", "github.com", "--include", "rate_limit"}

// logins is Build's login step, names being the story's env: names: it checks gh's login, and Claude's when
// this session runs on one, keeps what it found in .swarm/logins and refuses the start on a bad one. A login
// that could not be checked, or a file that could not be written, is said and stops nothing.
func (w storyWire) logins(names string) error {
	lists, err := agentenv.Load()
	if err != nil {
		return err
	}
	env := w.loginsEnv(lists, names)
	named := ""
	if names != "" {
		named = w.slug
	}
	var checked []logins.Checked
	for _, l := range []logins.Login{logins.Gh, logins.Claude} {
		checked = append(checked, logins.Checked{Login: l, State: w.loginsState(l, env), Story: named})
	}
	for _, line := range logins.Unchecked(w.slug, checked) {
		_, _ = fmt.Fprintln(w.c.stderr, line) // a line that cannot be shown changes no decision
	}
	if err := storyLoginsFile(w.c).Record(checked); err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, w.slug+": .swarm/logins could not be brought up to date ("+err.Error()+"), so it may not name the logins that stop a build")
	}
	if why := logins.Refusal(w.slug, checked); why != "" {
		return errors.New(why)
	}
	return nil
}

// storyLoginsFile is c's project's .swarm/logins.
func storyLoginsFile(c *call) logins.File {
	return logins.File{Store: c.store, Now: clock.Real, Sleep: clock.Sleep, Project: c.frame.project}
}

// storyLoginsAgain checks the login of each of rows again, as a start from this session would: with the row's
// story's env: names and agent_env's. It takes each row whose login works, or that a start here no longer checks,
// out of .swarm/logins and says so on stderr. A row whose story names a variable this session lacks stays, as the
// check would be of another login. It ends by c.ctx's deadline, in a wait for the file's lock too.
func storyLoginsAgain(c *call, rows []logins.Row) error {
	lists, err := agentenv.Load()
	if err != nil {
		return err
	}
	environ := os.Environ()
	w := storyWire{c: c, env: agentEnvMap(environ), environ: environ}
	var checked []logins.Checked
	var said []string
	for _, r := range rows {
		names := ""
		if r.Story != "" && !w.loginsUnused(r.Login) {
			w.slug, w.file = r.Story, c.frame.board+"/stories/"+r.Story+".md"
			if names, err = w.storyEnv(); err != nil {
				continue
			}
		}
		state := w.loginsState(r.Login, w.loginsEnv(lists, names))
		switch state {
		case logins.Fine:
			said = append(said, "the "+string(r.Login)+" login works again, so it is off the list")
		case logins.Unused:
			said = append(said, "no build here uses the "+string(r.Login)+" login, so it is off the list")
		default: // kept as it is: a bad one recorded again could put back a row that a start has just taken out
			continue
		}
		checked = append(checked, logins.Checked{Login: r.Login, State: state, Story: r.Story, Since: r.Since})
	}
	if len(checked) == 0 {
		return nil
	}
	file := storyLoginsFile(c)
	if end, ok := c.readCtx().Deadline(); ok {
		if file.Wait = end.Sub(clock.Real()); file.Wait <= 0 {
			return context.DeadlineExceeded
		}
	}
	if err := file.Record(checked); err != nil {
		return err
	}
	for _, line := range said {
		_, _ = fmt.Fprintln(c.stderr, nextWarnHead+line) // the row is gone, whether or not the line can be shown
	}
	return nil
}

// loginsUnused reports whether no build started from this session uses l: Claude's, when it runs on a provider.
func (w storyWire) loginsUnused(l logins.Login) bool {
	return l == logins.Claude && !logins.OnClaude(func(name string) string { return w.env[name] })
}

// loginsState is what l's own check says of it under env. A login this version does not know is not checked.
func (w storyWire) loginsState(l logins.Login, env []string) logins.State {
	switch {
	case w.loginsUnused(l):
		return logins.Unused
	case l == logins.Gh:
		return w.loginsGh(env)
	case l == logins.Claude:
		return logins.ClaudeState(herdr.Runner{Group: true, Ctx: w.c.ctx}.ClaudeLogin(env, storyLoginsBound))
	}
	return logins.NotChecked
}

// loginsChecked checks gh's login, and Claude's when this session runs on one, each in what an agent gets of
// this session's environment, names being the story's env: names. doctor reads the logins through it too, with
// no names, so it and a start use one check. It needs w's c, env and environ alone.
func (w storyWire) loginsChecked(names string) ([]logins.Checked, error) {
	lists, err := agentenv.Load()
	if err != nil {
		return nil, err
	}
	env := w.loginsEnv(lists, names)
	checked := []logins.Checked{{Login: logins.Gh, State: w.loginsGh(env)}}
	if logins.OnClaude(func(name string) string { return w.env[name] }) {
		call := herdr.Runner{Group: true, Ctx: w.c.ctx}.ClaudeLogin(env, storyLoginsBound)
		checked = append(checked, logins.Checked{Login: logins.Claude, State: logins.ClaudeState(call)})
	}
	return checked, nil
}

// loginsGh is gh's state under env.
func (w storyWire) loginsGh(env []string) logins.State {
	ctx, cancel := context.WithTimeout(w.c.readCtx(), storyLoginsBound)
	defer cancel()
	return logins.GhState(gh.Host{Env: env, EnvOnly: true, Group: true}.Run(ctx, storyLoginsGh...))
}

// loginsEnv is what the builder gets of this session's environment, as agentenv's LaunchText picks it: a
// token only this session has would pass the check and never reach the agent.
func (w storyWire) loginsEnv(lists agentenv.Lists, names string) []string {
	given, _ := agentenv.AgentEnvNames(w.c.frame.setting("agent_env"), w.environ) // the start warns of each one missing
	keep := slices.Concat(lists.AgentEnv, given, strings.Fields(names))
	var env []string
	for name, value := range w.env {
		if slices.Contains(keep, name) || slices.ContainsFunc(lists.AgentPrefixes, func(p string) bool { return strings.HasPrefix(name, p) }) {
			env = append(env, name+"="+value)
		}
	}
	return env
}
