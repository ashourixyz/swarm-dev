package main

import (
	"context"
	"errors"
	"fmt"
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
	checked, err := w.loginsChecked(names)
	if err != nil {
		return err
	}
	for _, line := range logins.Unchecked(w.slug, checked) {
		_, _ = fmt.Fprintln(w.c.stderr, line) // a line that cannot be shown changes no decision
	}
	file := logins.File{Store: w.c.store, Now: clock.Real, Sleep: clock.Sleep, Project: w.c.frame.project}
	if err := file.Record(checked); err != nil {
		_, _ = fmt.Fprintln(w.c.stderr, w.slug+": .swarm/logins could not be brought up to date ("+err.Error()+"), so it may not name the logins that stop a build")
	}
	if why := logins.Refusal(w.slug, checked); why != "" {
		return errors.New(why)
	}
	return nil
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
