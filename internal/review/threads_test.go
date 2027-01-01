package review

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

const (
	threadsTestURL  = "https://github.com/o/svc/pull/10"
	threadsTestHead = "1111111111111111111111111111111111111111"
	threadsTestNew  = "2222222222222222222222222222222222222222"
	// threadsTestAfter is the cursor the stub's first page ends on, when it has another.
	threadsTestAfter = "c1"
)

// threadsTestNode is one thread of the stub's answer.
type threadsTestNode struct {
	id, path, login, kind, body string
	line                        int
	resolved                    bool
}

// json is the node as GitHub's GraphQL answer gives it.
func (n threadsTestNode) json() string {
	author := `{"__typename":"` + n.kind + `","login":"` + n.login + `"}`
	if n.login == "" {
		author = "null"
	}
	line := "null"
	if n.line > 0 {
		line = strconv.Itoa(n.line)
	}
	body, _ := json.Marshal(n.body)
	return `{"id":"` + n.id + `","isResolved":` + strconv.FormatBool(n.resolved) + `,"path":"` + n.path +
		`","line":` + line + `,"originalLine":` + line + `,"comments":{"nodes":[{"body":` + string(body) + `,"author":` + author + `}]}}`
}

// threadsTestPage is a page of the stub's answer at head, holding nodes, with another page after it
// when more.
func threadsTestPage(head string, more bool, nodes ...threadsTestNode) string {
	parts := make([]string, len(nodes))
	for i, n := range nodes {
		parts[i] = n.json()
	}
	cursor := ""
	if more {
		cursor = threadsTestAfter
	}
	return `{"data":{"repository":{"pullRequest":{"headRefOid":"` + head + `","reviewThreads":{"pageInfo":{"hasNextPage":` +
		strconv.FormatBool(more) + `,"endCursor":"` + cursor + `"},"nodes":[` + strings.Join(parts, ",") + `]}}}}}`
}

// threadsTestGh is a gh stub: each gh api graphql read of ThreadsQuery gets the next of pages (the
// last again when they run out), and every call fails with fail when it is set; a reply is answered as
// posted, and a resolve with resolved. It logs each call's arguments but the query and its -f.
type threadsTestGh struct {
	calls    *[]string
	pages    []string
	fail     string
	resolved string
}

func (h threadsTestGh) Run(_ context.Context, args ...string) iface.GhResult {
	q := ""
	var rest []string
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "query="); ok {
			q, rest = v, rest[:len(rest)-1] // the -f before it
			continue
		}
		rest = append(rest, a)
	}
	reads := 0
	for _, c := range *h.calls {
		if strings.Contains(c, "-F number=") {
			reads++
		}
	}
	*h.calls = append(*h.calls, strings.Join(rest, " "))
	switch {
	case h.fail != "":
		return iface.GhResult{Exit: 1, Stderr: []byte(h.fail + "\n")}
	case q == threadsReply:
		return iface.GhResult{Stdout: []byte(`{"data":{"addPullRequestReviewThreadReply":{"comment":{"id":"r1"}}}}`)}
	case q == threadsResolve:
		return iface.GhResult{Stdout: []byte(h.resolved)}
	case q != ThreadsQuery:
		return iface.GhResult{Exit: 2, Stderr: []byte("unexpected gh call")}
	}
	return iface.GhResult{Stdout: []byte(h.pages[min(reads, len(h.pages)-1)])}
}

// threadsTestOpen reads threadsTestURL's open review-bot threads through a stub that answers with
// pages, bot_logins set to bots, and gives what it read and the gh calls it made.
func threadsTestOpen(t *testing.T, bots []string, pages ...string) (Threads, []string, error) {
	t.Helper()
	var calls []string
	got, err := ThreadsReader{Host: threadsTestGh{calls: &calls, pages: pages}, Bots: bots}.Open(threadsTestURL)
	return got, calls, err
}

// The bots and people of the cases.
var (
	threadsTestBot    = threadsTestNode{id: "T1", path: "a.go", line: 12, login: "coderabbitai", kind: "Bot", body: "_Potential issue_\n\nThe loop never ends."}
	threadsTestPerson = threadsTestNode{id: "T2", path: "b.go", line: 3, login: "alice", kind: "User", body: "Why this name?"}
	threadsTestDone   = threadsTestNode{id: "T3", path: "c.go", line: 7, login: "coderabbitai", kind: "Bot", body: "Fixed now.", resolved: true}
)

// The story's cases, each on the read the pass, the merge: lines and the unmerged: lines all make:
// if an unresolved bot thread stopped holding (not read, or read as a person's), or a resolved one,
// a person's or none at all started holding, or a repo with no review bot made more than its one read,
// a row goes red. Each open thread is named by its path, its line and its first line.
func TestThreadsHoldOnlyAnOpenBotThread(t *testing.T) {
	for _, c := range []struct {
		name  string
		nodes []threadsTestNode
		bots  []string
		want  string
	}{
		{"an unresolved bot thread holds and is named", []threadsTestNode{threadsTestBot}, nil, "open review-bot thread: a.go:12: _Potential issue_"},
		{"resolved threads pass", []threadsTestNode{threadsTestDone}, nil, ""},
		{"a PR with no threads passes", nil, nil, ""},
		{"an unresolved thread a person opened does not hold", []threadsTestNode{threadsTestPerson}, nil, ""},
		{"a login bot_logins names holds", []threadsTestNode{threadsTestPerson}, []string{"Alice"}, "open review-bot thread: b.go:3: Why this name?"},
		{"a login ending [bot] holds", []threadsTestNode{{id: "T4", path: "d.go", line: 1, login: "ci[bot]", kind: "User", body: "x"}}, nil, "open review-bot thread: d.go:1: x"},
		{"each open one is named", []threadsTestNode{threadsTestBot, threadsTestPerson, threadsTestDone, {id: "T5", path: "e.go", login: "copilot", kind: "Bot", body: "y"}}, nil,
			"open review-bot threads: a.go:12: _Potential issue_; e.go: y"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, calls, err := threadsTestOpen(t, c.bots, threadsTestPage(threadsTestHead, false, c.nodes...))
			if err != nil {
				t.Fatal(err)
			}
			if why := ThreadsWhy(got.Open); why != c.want {
				t.Errorf("ThreadsWhy = %q; want %q", why, c.want)
			}
			if got.Head != threadsTestHead {
				t.Errorf("head = %q; want %q", got.Head, threadsTestHead)
			}
			// A repo with no review bot has nothing to wait for: one read, and the answer.
			// --hostname pins the read to the PR's own host, whatever GH_HOST says.
			if want := "api graphql --hostname github.com -f owner=o -f name=svc -F number=10"; len(calls) != 1 || calls[0] != want {
				t.Errorf("gh calls = %q; want one read, %q", calls, want)
			}
		})
	}
}

// If a read that fails, an answer that is not the query's, a page with no head, no page info or no
// threads list, or a thread with no comment list or no first comment were read as no open thread, a PR with an open bot thread would pass: each row goes red with no error.
// So does a read that stops after its first page, or reads a PR whose head moved between pages as one.
func TestThreadsReadFailsClosed(t *testing.T) {
	bot := threadsTestBot
	for _, c := range []struct {
		name  string
		pages []string
		fail  string
	}{
		{"gh fails", []string{threadsTestPage(threadsTestHead, false)}, "HTTP 502"},
		{"no JSON", []string{"<html>"}, ""},
		{"no pull request", []string{`{"data":{"repository":{"pullRequest":null}}}`}, ""},
		{"no head", []string{`{"data":{"repository":{"pullRequest":{"reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[]}}}}}`}, ""},
		{"no page info", []string{`{"data":{"repository":{"pullRequest":{"headRefOid":"` + threadsTestHead + `","reviewThreads":{"nodes":[]}}}}}`}, ""},
		{"a thread with no isResolved", []string{`{"data":{"repository":{"pullRequest":{"headRefOid":"` + threadsTestHead + `","reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[{"id":"T","comments":{"nodes":[]}}]}}}}}`}, ""},
		{"no threads list", []string{`{"data":{"repository":{"pullRequest":{"headRefOid":"` + threadsTestHead + `","reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":null}}}}}`}, ""},
		{"an unresolved thread with no comment list", []string{`{"data":{"repository":{"pullRequest":{"headRefOid":"` + threadsTestHead + `","reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[{"id":"T","isResolved":false,"comments":{}}]}}}}}`}, ""},
		{"an unresolved thread with no first comment", []string{`{"data":{"repository":{"pullRequest":{"headRefOid":"` + threadsTestHead + `","reviewThreads":{"pageInfo":{"hasNextPage":false},"nodes":[{"id":"T","isResolved":false,"comments":{"nodes":[null]}}]}}}}}`}, ""},
		{"the head moved between pages", []string{threadsTestPage(threadsTestHead, true), threadsTestPage(threadsTestNew, false, bot)}, ""},
		{"more pages than a read takes", []string{threadsTestPage(threadsTestHead, true)}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			var calls []string
			got, err := ThreadsReader{Host: threadsTestGh{calls: &calls, pages: c.pages, fail: c.fail}}.Open(threadsTestURL)
			if err == nil {
				t.Errorf("Open gave %+v and no error; want an error", got)
			}
		})
	}
	got, calls, err := threadsTestOpen(t, nil, threadsTestPage(threadsTestHead, true), threadsTestPage(threadsTestHead, false, bot))
	if err != nil || len(got.Open) != 1 || len(calls) != 2 || !strings.HasSuffix(calls[1], "-f after="+threadsTestAfter) {
		t.Errorf("two pages: got %+v, %v, calls %q; want the second page's thread, read after %s", got, err, calls, threadsTestAfter)
	}
}

// A bot's first line reaches the lead's queue and an agent's screen. If a control character or a line
// break of its own got through, or a long line were kept whole, the line could hide or break what
// follows it, and this goes red.
func TestThreadNameIsOneCleanLine(t *testing.T) {
	long := strings.Repeat("x", threadsSaidMax+10)
	for body, want := range map[string]string{
		"\n\n  first\tline  \nsecond": "first line",
		"red \x1b[31mtext\x1b[0m":     "red [31mtext [0m",
		long:                          strings.Repeat("x", threadsSaidMax) + threadsCut,
		"":                            threadsNoText,
		"  \n\t\n":                    threadsNoText,
	} {
		if got := threadsFirst(body); got != want {
			t.Errorf("threadsFirst(%q) = %q; want %q", body, got, want)
		}
	}
	if got := (Thread{Path: "a\nb.go", Said: "s"}).Name(); got != "a\nb.go: s" {
		t.Errorf("Name kept the path as given: %q", got)
	}
}

// If Resolve wrote to a thread that is not one of the PR's open review-bot threads (a person's, one
// resolved already), wrote with no reply, wrote to a host GH_HOST names in place of the PR's, or
// called a resolve GitHub did not confirm a success, a person's review could be dismissed or a failure
// read as done, and a row goes red.
func TestResolveTouchesOnlyAnOpenBotThread(t *testing.T) {
	page := threadsTestPage(threadsTestHead, false, threadsTestBot, threadsTestPerson, threadsTestDone)
	ok := `{"data":{"resolveReviewThread":{"thread":{"isResolved":true}}}}`
	for _, c := range []struct {
		name, id, reply, answer string
		refused, fails          bool
		writes                  int
	}{
		{"an open bot thread is answered and resolved", "T1", "fixed in abc1234", ok, false, false, 2},
		{"a person's thread is refused", "T2", "no", ok, true, true, 0},
		{"a resolved thread is refused", "T3", "no", ok, true, true, 0},
		{"an empty reply is refused", "T1", " \n", ok, true, true, 0},
		{"a resolve GitHub does not confirm fails", "T1", "fixed", `{"data":{"resolveReviewThread":{"thread":{"isResolved":false}}}}`, false, true, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			var calls []string
			got, err := ThreadsReader{Host: threadsTestGh{calls: &calls, pages: []string{page}, resolved: c.answer}}.Resolve(threadsTestURL, c.id, c.reply)
			var refused ThreadsRefused
			if (err != nil) != c.fails || errors.As(err, &refused) != c.refused {
				t.Fatalf("Resolve gave %v; want failure %v, refused %v", err, c.fails, c.refused)
			}
			writes := 0
			for _, call := range calls {
				if !strings.HasPrefix(call, "api graphql --hostname github.com ") {
					t.Errorf("gh call %q names no --hostname github.com", call)
				}
				if strings.Contains(call, "-f id="+c.id) {
					writes++
				}
			}
			if writes != c.writes {
				t.Errorf("gh writes = %d (%q); want %d", writes, calls, c.writes)
			}
			if !c.fails && got.Name() != "a.go:12: _Potential issue_" {
				t.Errorf("resolved %q; want a.go's thread", got.Name())
			}
		})
	}
}

// If the setting's logins were split only at commas or kept empty ones, or a bot counted only by one
// of its marks, a bot's thread would pass, and this goes red.
func TestReviewBotsSetting(t *testing.T) {
	if got := ParseBots(" ci-bot, Reviewer ,,other "); strings.Join(got, "|") != "ci-bot|Reviewer|other" {
		t.Errorf("ParseBots = %q", got)
	}
	for _, c := range []struct {
		login, kind string
		want        bool
	}{
		{"coderabbitai", "Bot", true},
		{"dependabot[bot]", "User", true},
		{"reviewer", "User", true},
		{"REVIEWER", "User", true},
		{"alice", "User", false},
		{"", "", false},
	} {
		if got := IsBot(c.login, c.kind, []string{"Reviewer", ""}); got != c.want {
			t.Errorf("IsBot(%q, %q) = %v; want %v", c.login, c.kind, got, c.want)
		}
	}
}

// A read GitHub refuses for a spent GraphQL budget is ThreadsLimited with the reset, and its text is what
// any failed read's is. If it were a plain error, wait --lead would send the lead to gh auth status for
// nothing; if another failure, the secondary limit too, were ThreadsLimited, a broken gh would wake nobody.
func TestThreadsLimitedIsOnlyASpentBudget(t *testing.T) {
	const reset = 1700000600
	for _, c := range []struct {
		fail    string
		limited bool
	}{
		{"gh: API rate limit already exceeded for user ID 1.", true},
		{"gh: You have exceeded a secondary rate limit. (HTTP 403)", false},
		{"gh: Bad gateway (HTTP 502)", false},
	} {
		asked := 0
		r := ThreadsReader{Host: threadsTestGh{calls: new([]string), fail: c.fail}, Reset: func() int64 { asked++; return reset }}
		_, err := r.Open(threadsTestURL)
		var got ThreadsLimited
		if is := errors.As(err, &got); is != c.limited || is != (asked == 1) || is && got.Reset != reset {
			t.Errorf("%s: limited %t with reset %d, asked %d times; want limited %t", c.fail, is, got.Reset, asked, c.limited)
		}
		if want := "gh api graphql failed (exit 1): " + c.fail; err == nil || err.Error() != want {
			t.Errorf("%s: error %v; want %q", c.fail, err, want)
		}
	}
}
