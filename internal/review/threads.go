package review

// A review bot leaves its points on a PR as inline review threads, and GitHub marks each thread
// resolved or not. A review pass, the lead's merge: lines and its unmerged: lines all wait while a
// thread a bot opened is unresolved, whatever the codex setting: the review brief's threads step
// (ThreadsGate) and _pr-ready (AfterPass) hold the pass, and the heads pass (internal/prqueue) holds
// the lines. Each reads the threads here (ThreadsReader). A thread a person opened holds none of these,
// and a repo with no review bot has no bot thread, so nothing there waits. swarm.sh ready (ReadyAnswer)
// names a person's thread too, before the user is told the PR is ready.

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redscaresu/swarm-dev/internal/ghrate"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// ThreadsQuery is the GraphQL query for one page of a PR's review threads: the PR's head, each
// thread's id, whether it is resolved, its file and line, and its first comment's text and author,
// who opened the thread. It is one line, as a gh call's log takes one line a call.
const ThreadsQuery = `query($owner: String!, $name: String!, $number: Int!, $after: String) { ` +
	`repository(owner: $owner, name: $name) { pullRequest(number: $number) { headRefOid ` +
	`reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor } ` +
	`nodes { id isResolved path line originalLine comments(first: 1) { nodes { body author { __typename login } } } } } } } }`

// The GraphQL mutations Resolve runs: a reply on a thread, then its resolve.
const (
	threadsReply   = `mutation($id: ID!, $body: String!) { addPullRequestReviewThreadReply(input: {pullRequestReviewThreadId: $id, body: $body}) { comment { id } } }`
	threadsResolve = `mutation($id: ID!) { resolveReviewThread(input: {threadId: $id}) { thread { isResolved } } }`
)

// ThreadsBound bounds each gh read of a step that has no bound of its own, as _pr-ready's reads are.
const ThreadsBound = 30 * time.Second

// ThreadsHost is the host every read and write here names to gh (--hostname), the one PRRepo takes a
// PR's URL from, so a GH_HOST naming another host never answers for the PR.
const ThreadsHost = "github.com"

// threadsAPI starts each gh call here: gh api on the graphql endpoint, at ThreadsHost.
var threadsAPI = []string{"api", "graphql", "--hostname", ThreadsHost}

const (
	// threadsPages is how many pages of threads a read takes at most, and threadsPerPage how many
	// threads a page holds, as ThreadsQuery's first: asks.
	threadsPages   = 10
	threadsPerPage = 100
	// threadsBotKind is GraphQL's __typename, and REST's user.type, for a GitHub App's bot account.
	threadsBotKind = "Bot"
	// threadsBotSuffix ends the login of a bot account as GitHub's REST API spells it.
	threadsBotSuffix = "[bot]"
	// threadsSaidMax is how many characters of a thread's first line its name keeps.
	threadsSaidMax = 120
	// threadsCut ends a first line that was cut.
	threadsCut = "..."
	// threadsNoText names a thread whose first comment has no text.
	threadsNoText = "(no text)"
	// threadsOne and threadsMany start the why of a hold for one open thread and for more.
	threadsOne  = "open review-bot thread: "
	threadsMany = "open review-bot threads: "
	// threadsSep joins the names of a hold's threads.
	threadsSep = "; "
)

// Thread is one unresolved review thread.
type Thread struct {
	ID     string // GraphQL's node id, which resolveReviewThread takes
	Path   string // the file the thread is on
	Line   int    // its line in the file, or 0 when GitHub gives none (a comment on the whole file)
	Opener string // the login of who opened it, "" for an account GitHub no longer has
	Said   string // the first line of its first comment, cut to threadsSaidMax characters
}

// Name is how a line names the thread: `<path>:<line>: <first line>`, with no :<line> when it has none.
func (t Thread) Name() string {
	at := t.Path
	if t.Line > 0 {
		at += ":" + strconv.Itoa(t.Line)
	}
	return at + ": " + t.Said
}

// Threads is what one read of a PR's review threads gave: the PR's head when it was read, the
// unresolved threads a bot opened, and those a person opened, each in GitHub's order. Only swarm.sh
// ready reads People: a person's thread holds no pass and no merge.
type Threads struct {
	Head   string
	Open   []Thread
	People []Thread
}

// ThreadsWhy is the why of a hold for open, the open threads of one or more PRs: each thread's Name
// after "open review-bot thread: ", or "open review-bot threads: " for more than one, joined by "; ".
// It is "" for none.
func ThreadsWhy(open []Thread) string {
	if len(open) == 0 {
		return ""
	}
	names := make([]string, len(open))
	for i, t := range open {
		names[i] = t.Name()
	}
	start := threadsOne
	if len(open) > 1 {
		start = threadsMany
	}
	return start + strings.Join(names, threadsSep)
}

// ParseBots is the bot_logins setting's logins: separated by commas, blanks or both, empty ones left
// out.
func ParseBots(setting string) []string {
	return strings.FieldsFunc(setting, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

// IsBot reports whether an author counts as a review bot: a GitHub bot account (its GraphQL
// __typename is kind), a login ending in [bot], or a login bots names, matched as GitHub matches
// logins, whatever their case. An author GitHub no longer has (a deleted account) is none.
func IsBot(login, kind string, bots []string) bool {
	if kind == threadsBotKind || strings.HasSuffix(login, threadsBotSuffix) {
		return true
	}
	for _, b := range bots {
		if login != "" && strings.EqualFold(login, b) {
			return true
		}
	}
	return false
}

// ThreadsReader reads a PR's open review-bot threads through gh.
type ThreadsReader struct {
	Host  iface.CodeHost
	Bound time.Duration // each gh read's bound; ThreadsBound when it is 0
	Bots  []string      // the bot_logins setting's logins (ParseBots)
	// Reset is when GitHub's GraphQL budget resets, in epoch seconds, asked once a read is refused for a
	// spent one, for ThreadsLimited. nil gives 0.
	Reset func() int64
}

// ThreadsLimited is a read GitHub refused because its GraphQL budget is spent (ghrate.RefusedGraphQL).
// Nothing is wrong with gh, and the same read works after Reset, in epoch seconds, 0 for not known.
type ThreadsLimited struct {
	Reset int64
	Why   string // the error's text, as any other failed read gives it
}

func (e ThreadsLimited) Error() string { return e.Why }

// Open reads url's review threads, a page at a time, and gives the PR's head and each unresolved
// thread, those a bot opened (IsBot) apart from those a person did. A read that fails, an answer it cannot parse, a page that names no head
// or a head that changed between pages, and a PR with more than threadsPages pages of threads, are an
// error, never a PR with no open thread. A read refused for a spent GraphQL budget is ThreadsLimited.
func (r ThreadsReader) Open(url string) (Threads, error) {
	repo, n, ok := PRRepo(url)
	if !ok {
		return Threads{}, errors.New(url + " is not a GitHub PR URL")
	}
	owner, name, _ := strings.Cut(repo, "/")
	var got Threads
	after := ""
	for range threadsPages {
		args := append(slices.Clone(threadsAPI), "-f", "query="+ThreadsQuery, "-f", "owner="+owner, "-f", "name="+name,
			"-F", "number="+strconv.Itoa(n))
		if after != "" {
			args = append(args, "-f", "after="+after)
		}
		out, err := r.run(args)
		if err != nil {
			return Threads{}, err
		}
		page, err := parseThreads(out, r.Bots)
		if err != nil {
			return Threads{}, err
		}
		if got.Head != "" && page.head != got.Head {
			return Threads{}, errors.New("the PR's head moved from " + got.Head[:7] + " to " + page.head[:7] + " while its threads were read")
		}
		got.Head = page.head
		got.Open = append(got.Open, page.open...)
		got.People = append(got.People, page.people...)
		if !page.more {
			return got, nil
		}
		after = page.cursor
	}
	return Threads{}, errors.New("the PR has more than " + strconv.Itoa(threadsPages*threadsPerPage) + " review threads, more than one read takes")
}

// ThreadsRefused is Resolve's error for a resolve it refused, with nothing written: an empty reply, or
// a thread that is not one of the PR's open review-bot threads.
type ThreadsRefused string

func (e ThreadsRefused) Error() string { return string(e) }

// Resolve posts reply on url's open review-bot thread id, then resolves the thread, and gives it. It
// reads url's open threads first and refuses an id that is not one of them (a thread a person opened,
// one resolved already, another PR's), or an empty reply, with nothing written (ThreadsRefused). A resolve GitHub does
// not answer as resolved is an error, after the reply is posted.
func (r ThreadsReader) Resolve(url, id, reply string) (Thread, error) {
	if strings.TrimSpace(reply) == "" {
		return Thread{}, ThreadsRefused("the reply is empty: a resolved thread says why")
	}
	got, err := r.Open(url)
	if err != nil {
		return Thread{}, err
	}
	var t Thread
	for _, o := range got.Open {
		if o.ID == id {
			t = o
		}
	}
	if t.ID == "" {
		return Thread{}, ThreadsRefused(strconv.Quote(id) + " is none of " + url + "'s open review-bot threads")
	}
	if _, err := r.run(append(slices.Clone(threadsAPI), "-f", "query="+threadsReply, "-f", "id="+id, "-f", "body="+reply)); err != nil {
		return Thread{}, errors.New("the reply was not posted: " + err.Error())
	}
	out, err := r.run(append(slices.Clone(threadsAPI), "-f", "query="+threadsResolve, "-f", "id="+id))
	if err != nil {
		return Thread{}, errors.New("the reply was posted, and the resolve failed: " + err.Error())
	}
	var a struct {
		Data *struct {
			Resolve *struct {
				Thread *struct {
					Resolved bool `json:"isResolved"`
				} `json:"thread"`
			} `json:"resolveReviewThread"`
		} `json:"data"`
	}
	if json.Unmarshal(out, &a) != nil || a.Data == nil || a.Data.Resolve == nil || a.Data.Resolve.Thread == nil || !a.Data.Resolve.Thread.Resolved {
		return Thread{}, errors.New("the reply was posted, and GitHub did not answer the resolve with a resolved thread")
	}
	return t, nil
}

// run runs gh with args within the reader's bound, and gives its stdout, or why it failed.
func (r ThreadsReader) run(args []string) ([]byte, error) {
	bound := r.Bound
	if bound <= 0 {
		bound = ThreadsBound
	}
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	got := r.Host.Run(ctx, args...)
	switch {
	case got.NoStart != nil:
		return nil, errors.New("gh could not start: " + readyOneLine(got.NoStart.Error()))
	case got.CutShort:
		return nil, errors.New("gh api graphql ran past " + bound.String())
	case got.Exit != 0:
		why := "gh api graphql failed (exit " + strconv.Itoa(got.Exit) + ")"
		if e := readyOneLine(string(got.Stderr)); e != "" {
			why += ": " + e
		}
		if ghrate.RefusedGraphQL(args, got) {
			limited := ThreadsLimited{Why: why}
			if r.Reset != nil {
				limited.Reset = r.Reset()
			}
			return nil, limited
		}
		return nil, errors.New(why)
	}
	return got.Stdout, nil
}

// threadsPage is one page of a read: the PR's head, its open bot threads, those people opened, and
// whether another page follows, after cursor.
type threadsPage struct {
	head   string
	open   []Thread
	people []Thread
	more   bool
	cursor string
}

// threadsAnswer is the shape of ThreadsQuery's answer. Every field a page needs is a pointer, so a
// field GitHub left out is told apart from a false or an empty one.
type threadsAnswer struct {
	Data *struct {
		Repository *struct {
			PullRequest *struct {
				Head    *string `json:"headRefOid"`
				Threads *struct {
					PageInfo *struct {
						More   *bool  `json:"hasNextPage"`
						Cursor string `json:"endCursor"`
					} `json:"pageInfo"`
					Nodes *[]*threadsNode `json:"nodes"`
				} `json:"reviewThreads"`
			} `json:"pullRequest"`
		} `json:"repository"`
	} `json:"data"`
}

// threadsNode is one thread in ThreadsQuery's answer.
type threadsNode struct {
	ID       string `json:"id"`
	Resolved *bool  `json:"isResolved"`
	Path     string `json:"path"`
	Line     *int   `json:"line"`
	Original *int   `json:"originalLine"`
	Comments *struct {
		Nodes *[]*struct {
			Body   string `json:"body"`
			Author *struct {
				Kind  string `json:"__typename"`
				Login string `json:"login"`
			} `json:"author"`
		} `json:"nodes"`
	} `json:"comments"`
}

// parseThreads reads one page of ThreadsQuery's answer, keeping each unresolved thread, in open when its
// first comment's author is a bot (IsBot) and in people otherwise. A page with no PR, no head, no threads list (an empty one is a
// list) or no page info, a thread with no resolved flag or no comment list, an unresolved thread with
// no first comment to say who opened it, or another page with no cursor, is an error: none of them
// shows that no bot thread is open. A first comment whose author is null is GitHub's deleted account,
// no bot.
func parseThreads(data []byte, bots []string) (threadsPage, error) {
	var a threadsAnswer
	if err := json.Unmarshal(data, &a); err != nil {
		return threadsPage{}, errors.New("gh api graphql gave no JSON answer: " + err.Error())
	}
	if a.Data == nil || a.Data.Repository == nil || a.Data.Repository.PullRequest == nil {
		return threadsPage{}, errors.New("gh api graphql gave no pull request")
	}
	pr := a.Data.Repository.PullRequest
	switch {
	case pr.Head == nil || !heldHeadRE.MatchString(*pr.Head):
		return threadsPage{}, errors.New("gh api graphql gave no full head SHA")
	case pr.Threads == nil || pr.Threads.Nodes == nil || pr.Threads.PageInfo == nil || pr.Threads.PageInfo.More == nil:
		return threadsPage{}, errors.New("gh api graphql gave no review threads with their page info")
	case *pr.Threads.PageInfo.More && pr.Threads.PageInfo.Cursor == "":
		return threadsPage{}, errors.New("gh api graphql gave another page of review threads with no cursor")
	}
	page := threadsPage{head: *pr.Head, more: *pr.Threads.PageInfo.More, cursor: pr.Threads.PageInfo.Cursor}
	for _, t := range *pr.Threads.Nodes {
		if t == nil || t.Resolved == nil || t.Comments == nil || t.Comments.Nodes == nil {
			return threadsPage{}, errors.New("gh api graphql gave a review thread with no isResolved or comments")
		}
		if *t.Resolved {
			continue
		}
		if len(*t.Comments.Nodes) == 0 || (*t.Comments.Nodes)[0] == nil {
			return threadsPage{}, errors.New("gh api graphql gave an unresolved review thread with no first comment, so who opened it is unknown")
		}
		first := (*t.Comments.Nodes)[0]
		thread := Thread{ID: t.ID, Path: threadsText(t.Path), Line: threadsLine(t), Said: threadsFirst(first.Body)}
		if first.Author != nil {
			thread.Opener = threadsText(first.Author.Login)
		}
		if first.Author == nil || !IsBot(first.Author.Login, first.Author.Kind, bots) {
			page.people = append(page.people, thread)
			continue
		}
		page.open = append(page.open, thread)
	}
	return page, nil
}

// threadsLine is a thread's line: its line on the head, else the line it was opened on, else 0.
func threadsLine(t *threadsNode) int {
	switch {
	case t.Line != nil && *t.Line > 0:
		return *t.Line
	case t.Original != nil && *t.Original > 0:
		return *t.Original
	}
	return 0
}

// threadsFirst is a comment's first line with text, as threadsText cleans it, cut to threadsSaidMax
// characters, or threadsNoText when it has none.
func threadsFirst(body string) string {
	for _, l := range strings.Split(body, "\n") {
		if l = threadsText(l); l == "" {
			continue
		}
		if utf8.RuneCountInString(l) > threadsSaidMax {
			l = strings.TrimSpace(string([]rune(l)[:threadsSaidMax])) + threadsCut
		}
		return l
	}
	return threadsNoText
}

// threadsText is s on one line that a terminal shows as it is: each control character a space, and
// each run of blanks one space, trimmed. A bot's text reaches the lead's queue and an agent's screen,
// so it carries no escape sequence or line break of its own.
func threadsText(s string) string {
	return strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }), " ")
}
