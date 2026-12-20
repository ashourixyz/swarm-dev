package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reconcile"
)

// combinedIntoGhBound bounds each of combinedInto's two gh reads on its own.
const combinedIntoGhBound = 30 * time.Second

// combinedIntoHost is the host both reads go to: the one reconcile.ParsePR takes a URL on, whatever
// GH_HOST names.
const combinedIntoHost = "github.com"

// combinedInto is the read reconcile makes of a PR that closed unmerged, before it reopens the story:
// who closed the PR and its comments, each read through host under its own deadline, judged with
// reconcile.Combined. It is Into when the closer said the PR was combined into another, None when no
// comment of the closer's says so, or when the one that does names the PR itself, and Unread, with why
// on stderr, when a read failed or the URL is not a GitHub PR's. The error is the *RateLimitError of a read
// GitHub's rate limit refused.
func combinedInto(stderr io.Writer, host iface.CodeHost, url string) (reconcile.Result, error) {
	unread := func(err error) (reconcile.Result, error) {
		var limit *reconcile.RateLimitError
		if errors.As(err, &limit) {
			return reconcile.Result{}, err
		}
		_, _ = fmt.Fprintln(stderr, "swarm: reconcile: "+err.Error())
		return reconcile.Result{Outcome: reconcile.Unread}, nil
	}
	pr, err := reconcile.ParsePR(url)
	if err != nil {
		return unread(err)
	}
	closer, comments, err := combinedIntoRead(host, pr)
	if err != nil {
		return unread(err)
	}
	got := reconcile.Combined(closer, comments, nil)
	if got.Outcome == reconcile.Into && got.Into == pr.Number {
		return reconcile.Result{Outcome: reconcile.None}, nil // a PR combined into itself went nowhere
	}
	return got, nil
}

// combinedIntoRead reads the login that closed pr and pr's comments, oldest first. The error names the
// first read that failed. The comments are not read once the closer's read failed, nor when GitHub
// names no closer (closed_by is null), since reconcile.Combined counts no comment then.
func combinedIntoRead(host iface.CodeHost, pr reconcile.PR) (string, []reconcile.Comment, error) {
	issue := "repos/" + pr.Owner + "/" + pr.Repo + "/issues/" + strconv.Itoa(pr.Number)
	out, err := combinedIntoGh(host, issue)
	if err != nil {
		return "", nil, err
	}
	closer, err := reconcile.Closer(out)
	if err != nil {
		return "", nil, fmt.Errorf("gh api %s: %w", issue, err)
	}
	if closer == "" {
		return "", nil, nil // GitHub names no closer, so no comment can count: the comments go unread
	}
	out, err = combinedIntoGh(host, issue+"/comments?per_page=100", "--paginate")
	if err != nil {
		return "", nil, err
	}
	comments, err := reconcile.Comments(out)
	if err != nil {
		return "", nil, fmt.Errorf("gh api %s/comments: %w", issue, err)
	}
	return closer, comments, nil
}

// combinedIntoGh runs one gh api read of path on combinedIntoHost, with flags before the path, under
// combinedIntoGhBound, and gives its stdout, or why it failed: a *reconcile.RateLimitError, naming REST's
// reset, when GitHub's rate limit refused it.
func combinedIntoGh(host iface.CodeHost, path string, flags ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), combinedIntoGhBound)
	defer cancel()
	args := append(append([]string{"api"}, flags...), path, "--hostname", combinedIntoHost)
	got := host.Run(ctx, args...)
	if err := reconcile.RateLimited(host, got, combinedIntoGhBound, ghrate.KeyREST); err != nil {
		return nil, err
	}
	switch {
	case got.NoStart != nil:
		return nil, fmt.Errorf("gh could not start: %w", got.NoStart)
	case got.CutShort:
		return nil, errors.New("gh api " + path + " ran past " + combinedIntoGhBound.String())
	case got.Exit != 0:
		return nil, errors.New("gh api " + path + " failed (exit " + strconv.Itoa(got.Exit) + ")")
	}
	return got.Stdout, nil
}
