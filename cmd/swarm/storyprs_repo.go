package main

import (
	"context"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/storyprs"
)

// storyprsRepoJQ is the field of gh api repos/<owner/repo> that names the repo, under its new name when
// GitHub redirects an old one.
const storyprsRepoJQ = ".full_name"

// storyprsRepo is the storyprs.Repo for the frame's project: origin's owner/repo for a name GitHub
// says is origin's repo (gh api repos/<name> --jq .full_name, within readerPRHLDBound, the bound of
// the other reads of the repo's name), and the name itself otherwise, a failed read or an origin that
// cannot be read included. It reads origin once, when it is first asked; Match asks it only for a URL
// that differs from its own in its owner/repo alone. It is nil for a call with reposAsWritten.
func storyprsRepo(c *call, host iface.CodeHost, repo iface.Repo) storyprs.Repo {
	if c.reposAsWritten {
		return nil
	}
	origin, read := "", false
	return func(name string) string {
		if !read {
			read = true
			origin = storyprsRepoOrigin(c, repo)
		}
		if origin == "" || name == origin {
			return name
		}
		ctx, cancel := context.WithTimeout(context.Background(), readerPRHLDBound)
		defer cancel()
		run := host.Run(ctx, "api", "repos/"+name, "--jq", storyprsRepoJQ)
		if run.NoStart != nil || run.CutShort || run.Signal != 0 || run.Exit != 0 {
			return name
		}
		if strings.ToLower(strings.TrimSpace(string(run.Stdout))) == origin {
			return origin
		}
		return name
	}
}

// storyprsRepoOrigin is the project's origin as storyprs.OriginRepo reads it, or "" when git cannot
// give it.
func storyprsRepoOrigin(c *call, repo iface.Repo) string {
	got, err := repo.Run(iface.GitCall{Dir: c.frame.project, Bound: readerPRHLDBound, Args: []string{"remote", "get-url", "origin"}})
	if err != nil || got.Code != 0 || got.TimedOut {
		return ""
	}
	return storyprs.OriginRepo(got.Stdout)
}
