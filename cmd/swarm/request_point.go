package main

// request_point.go has the verbs of swarm.sh request that change a request by its id: point, drop and forget.
// requestCmd has checked that the lead runs them. An argument can hold the user's words by mistake, and a
// refusal goes to events.tsv, so none quotes one that names nothing on the board.

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/boarditem"
	"github.com/redscaresu/swarm-dev/internal/clock"
	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/reconcile"
	"github.com/redscaresu/swarm-dev/internal/requests"
)

const (
	requestPointStatus = "status"
	requestPointDone   = "done" // the status of a story or epic whose work has ended
)

// requestPointFolders are the board's folders of what a request can point to by a slug.
var requestPointFolders = map[requests.Kind]string{requests.Story: nextStories, requests.Epic: nextEpics}

func init() {
	requestVerbs["point"] = requestVerb{form: "<id> story|epic|pr <slug or PR URL>", run: requestPoint}
	requestVerbs["drop"] = requestVerb{form: "<id>", run: requestPointDrop}
	requestVerbs["forget"] = requestVerb{form: "<id>", run: requestPointForget}
}

// requestPoint is the verb point: it stores which story, epic or PR an open request is about, and never how
// that stands. It asks GitHub nothing, so a PR that has merged, or that is not there, is taken too.
func requestPoint(c *call, record sqlite.Record, args []string) int {
	if len(args) != 3 {
		return requestUsage(c)
	}
	kind, to := requests.Kind(args[1]), args[2]
	if kind != requests.PR && requestPointFolders[kind] == "" {
		return requestUsage(c)
	}
	if why := requestPointRefusal(c, kind, to); why != "" {
		return requestDie(c, why+"; nothing was stored")
	}
	return requestPointChange(c, record, args[0], true, fmt.Sprintf("points to %s %s", kind, to), func(q requests.Request) error {
		return record.RequestPoint(q, kind, to, clock.Real())
	})
}

// requestPointDrop is the verb drop: it ends an open request, a standing one too, that the user no longer wants.
func requestPointDrop(c *call, record sqlite.Record, args []string) int {
	if len(args) != 1 {
		return requestUsage(c)
	}
	return requestPointChange(c, record, args[0], true, "dropped", func(q requests.Request) error {
		return record.RequestEnd(q, requests.Dropped, clock.Real())
	})
}

// requestPointForget is the verb forget: it removes a request, open or ended, with its words.
func requestPointForget(c *call, record sqlite.Record, args []string) int {
	if len(args) != 1 {
		return requestUsage(c)
	}
	return requestPointChange(c, record, args[0], false, "removed from the store", record.RequestForget)
}

// requestPointRefusal is why no request may point to the item to of kind, and "" when one may. A story or
// epic must be on the board and not done. A slug that one of each has is refused, since a finish line in
// events.tsv gives the slug alone.
func requestPointRefusal(c *call, kind requests.Kind, to string) string {
	if kind == requests.PR {
		if _, _, ok := reconcile.PRKey(to); !ok {
			return "the PR's URL is not of the form https://github.com/<owner>/<repo>/pull/<number>"
		}
		return ""
	}
	if !boarditem.Slug.MatchString(to) {
		return "the slug is empty or has a character other than a-z, 0-9 and -"
	}
	file := func(kind requests.Kind) string {
		return c.frame.board + "/" + requestPointFolders[kind] + "/" + to + readerItemFileExt
	}
	story, epic := c.store.IsFile(file(requests.Story)), c.store.IsFile(file(requests.Epic))
	switch {
	case story && epic:
		return "the board has a story and an epic with that slug, and nothing could tell which of them finished"
	case kind == requests.Story && epic:
		return "that slug is an epic's, not a story's"
	case kind == requests.Epic && story:
		return "that slug is a story's, not an epic's"
	case !story && !epic:
		return fmt.Sprintf("the board has no %s with that slug", kind)
	}
	status, _, err := readerHLDReader(c).GetFM(file(kind), requestPointStatus)
	if err != nil {
		return fmt.Sprintf("the status of that %s cannot be read: %v", kind, err) // err can name the slug, which is an item's here
	}
	if strings.TrimSpace(string(status)) == requestPointDone {
		return fmt.Sprintf("that %s is done", kind)
	}
	return ""
}

// requestPointChange runs change on the request with the id that text gives, and says did by that id. With
// open it refuses a request that has ended.
func requestPointChange(c *call, record sqlite.Record, text string, open bool, did string, change func(requests.Request) error) int {
	q, err := requestPointFind(record, text)
	if err == nil && open && q.End != "" {
		err = fmt.Errorf("request %d has ended already (%s); nothing was stored", q.ID, q.End)
	}
	if err == nil {
		err = change(q)
	}
	if err != nil {
		return requestDie(c, err.Error())
	}
	_, _ = fmt.Fprintf(c.stdout, "request %d: %s\n", q.ID, did) // the change is stored, also when stdout takes no line
	return 0
}

// requestPointFind is the request with the id that text gives, which is matched whole.
func requestPointFind(record sqlite.Record, text string) (requests.Request, error) {
	id, err := strconv.ParseInt(text, 10, 64)
	if err != nil || strconv.FormatInt(id, 10) != text {
		return requests.Request{}, errors.New("the id is not a whole number, such as the 3 of request 3; nothing was stored")
	}
	all, err := record.Requests()
	if errors.Is(err, iface.ErrRecordUnread) {
		// As a write does, this rolls back a write that was cut short, and moves a damaged store aside.
		if err := record.Mend(); err != nil {
			return requests.Request{}, err
		}
		all, err = record.Requests()
	}
	if err != nil {
		return requests.Request{}, err
	}
	for _, q := range all {
		if q.ID == id {
			return q, nil
		}
	}
	return requests.Request{}, fmt.Errorf("request %d is not there; nothing was stored", id)
}
