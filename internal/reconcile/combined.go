// Package reconcile holds the rules of bin/lib/board.sh's reconcile_board, and of review's hand-over,
// that have moved to Go. It starts no process and touches no file itself: the wiring in cmd/swarm hands
// Combined gh's answers, and BuildDeps and ReadsDeps the repo, code host, store and closes their rules run
// through.
package reconcile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
)

// Outcome is what Combined made of a closed PR's comments.
type Outcome int

const (
	// Unread: a read of the closer or the comments failed, so whether the PR was combined is unknown.
	// reconcile then leaves the story as it is, and the next pass reads again.
	Unread Outcome = iota
	// None: both reads worked and no comment of the closer's names another PR. reconcile reopens the
	// story, as it did before this rule.
	None
	// Into: the closer said the PR was combined into another, whose number Result.Into holds.
	Into
)

// Result is Combined's answer: an Outcome, and with Into the number of the PR the closed one was
// combined into.
type Result struct {
	Outcome Outcome
	Into    int
}

// Comment is one comment on a PR's conversation, as gh's issue comments read gives it.
type Comment struct {
	Author string
	Body   string
}

// combinedMarker is the words a closer writes to say where a closed PR's work went: "combined into #"
// and a whole number with no leading zero, not followed by a letter, digit or _. It is case-sensitive.
var combinedMarker = regexp.MustCompile(`combined into #([1-9][0-9]*)\b`)

// Combined judges a PR that closed unmerged from who closed it (closer, a login) and its comments,
// oldest first. readErr is the error of either read, or nil when both worked; with one it gives Unread.
// A comment counts only when its author is closer, so no other commenter can repoint a story. The first
// comment of the closer's that holds the marker gives Into with its number; with none it gives None. An
// empty closer (GitHub names no one) matches no author, so it gives None.
func Combined(closer string, comments []Comment, readErr error) Result {
	if readErr != nil {
		return Result{Outcome: Unread}
	}
	if closer == "" {
		return Result{Outcome: None}
	}
	for _, c := range comments {
		if c.Author != closer {
			continue
		}
		m := combinedMarker.FindStringSubmatch(c.Body)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil { // a number too big for an int names no PR
			continue
		}
		return Result{Outcome: Into, Into: n}
	}
	return Result{Outcome: None}
}

// ghUser is the part of a GitHub user object these reads keep: its login.
type ghUser struct {
	Login string `json:"login"`
}

// Closer is the login of whoever closed the PR, from gh's read of the PR's issue
// (repos/<owner>/<repo>/issues/<n>). It is "" when GitHub names no one (closed_by is null). It fails
// on an answer that is not a JSON object.
func Closer(issue []byte) (string, error) {
	var got struct {
		ClosedBy *ghUser `json:"closed_by"`
	}
	if err := json.Unmarshal(issue, &got); err != nil {
		return "", fmt.Errorf("the issue read is not JSON: %w", err)
	}
	if got.ClosedBy == nil {
		return "", nil
	}
	return got.ClosedBy.Login, nil
}

// Comments is each comment, oldest first, from gh's paged read of the PR's issue comments
// (gh api --paginate repos/<owner>/<repo>/issues/<n>/comments), which writes one JSON array per page,
// one after another. An empty answer is no comments. It fails on anything that is not such arrays.
func Comments(pages []byte) ([]Comment, error) {
	dec := json.NewDecoder(bytes.NewReader(pages))
	var all []Comment
	for {
		var page []struct {
			User *ghUser `json:"user"`
			Body string  `json:"body"`
		}
		err := dec.Decode(&page)
		if errors.Is(err, io.EOF) {
			return all, nil
		}
		if err != nil {
			return nil, fmt.Errorf("the comments read is not JSON arrays: %w", err)
		}
		for _, c := range page {
			author := ""
			if c.User != nil {
				author = c.User.Login
			}
			all = append(all, Comment{Author: author, Body: c.Body})
		}
	}
}

// prURL is a GitHub pull request's URL: https://github.com/<owner>/<repo>/pull/<number>.
// Its number may have leading zeros, as bin/lib/board.sh's pr_key takes it; ParsePR reads it as a number.
var prURL = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+)/pull/([0-9]+)$`)

// PR is a pull request named by its repo and number.
type PR struct {
	Owner, Repo string
	Number      int
}

// ParsePR reads a PR's URL. It fails on anything but https://github.com/<owner>/<repo>/pull/<number>,
// so the owner and repo it gives are safe to put in a gh api path.
func ParsePR(url string) (PR, error) {
	m := prURL.FindStringSubmatch(url)
	if m == nil || m[1] == "." || m[1] == ".." || m[2] == "." || m[2] == ".." { // no GitHub name is a dot path

		return PR{}, fmt.Errorf("%q is not a GitHub PR URL (https://github.com/<owner>/<repo>/pull/<number>)", url)
	}
	n, err := strconv.Atoi(m[3])
	if err != nil {
		return PR{}, fmt.Errorf("%q has a PR number too big to read", url)
	}
	if n == 0 {
		return PR{}, fmt.Errorf("%q names PR 0, which GitHub never numbers", url)
	}
	return PR{Owner: m[1], Repo: m[2], Number: n}, nil
}
