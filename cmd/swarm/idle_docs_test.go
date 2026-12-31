package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// If a doc that tells the lead what an idle: line says, and what to do for it, stops quoting it as next
// prints it, the lead looks for words that never come: this goes red. Each row is a doc and how its quote
// starts, past the item it names. The quote ends at its backtick.
func TestIdleDocsQuoteTheLines(t *testing.T) {
	root := t.TempDir()
	old := time.Now().Add(-time.Hour)
	write := func(name, text string) {
		file := filepath.Join(root, name)
		nextTestWrite(t, file, text)
		if err := os.Chtimes(file, old, old); err != nil {
			t.Fatal(err)
		}
	}
	for name, front := range map[string]string{
		"epics/draft": "status: draft\ndepends_on: [gone]", "epics/later": "status: later\ndepends_on: [gone]",
		"epics/planned": "status: later\ndepends_on: [gone]", "stories/p": "status: later\nkind: code\nepic: planned",
		"epics/unplanned": "status: active", "epics/led": "status: active", "stories/story": "status: ready\nkind: code",
		"stories/clasher": "status: ready\nkind: code\ntouches: [x.go:F]", "stories/reviewed": "status: review\nkind: code\ntouches: [x.go:F]",
	} {
		write("docs/"+name+".md", "---\n"+front+"\n---\n")
	}
	nextTestWrite(t, filepath.Join(root, ".swarm", "led", "lead.json"), `{"stories":[{"slug":"a"},{"slug":"b"}]}`)
	c := &call{stdin: strings.NewReader(""), stderr: os.Stderr, store: store.Files{},
		frame: frame{project: root, board: filepath.Join(root, "docs"), agentKinds: "code docs chore", backlog: "conduct-backlog", backlogSet: true,
			eventsLog: filepath.Join(root, ".swarm", "events.tsv"), settings: []setting{{key: queueMinutesKey, value: "30"}}}}
	w, err := newNextWire(c, nextMode{})
	if err != nil {
		t.Fatal(err)
	}
	printed, err := w.idle().IdleNow("")
	if err != nil {
		t.Fatal(err)
	}
	const swarm, lead = "commands/swarm.md", "has a plan whose lead is done"
	const clash = "is ready with no build, waits on"
	for _, q := range []struct{ doc, item, slug, start string }{
		{swarm, "idle: <story> ", "story", "is ready with no build"},
		{swarm, "idle: <story> ", "clasher", clash},
		{"docs/reference-building.md", "idle: <story> ", "clasher", clash},
		{"docs/reference-lead.md", "idle: <story> ", "clasher", clash},
		{swarm, "idle: epic <epic> ", "draft", "can start, exit: tell"},
		{swarm, "idle: epic <epic> ", "later", "can start, exit: swarm.sh plan-unasked"},
		{swarm, "idle: epic <epic> ", "planned", "can start, exit: the user"},
		{swarm, "idle: epic <epic> ", "unplanned", "has no plan running"},
		{swarm, "idle: epic <epic> ", "led", lead},
		{"commands/plan-epic.md", "idle: epic $1 ", "led", lead},
		{"docs/reference-building.md", "idle: epic <epic> ", "led", lead},
	} {
		text, err := os.ReadFile(filepath.Join(tellRepo(t), q.doc))
		if err != nil {
			t.Fatal(err)
		}
		_, rest, ok := strings.Cut(string(text), "`"+q.item+q.start)
		if !ok {
			t.Errorf("%s has no quote that starts `%s%s", q.doc, q.item, q.start)
			continue
		}
		rest, _, _ = strings.Cut(rest, "`")
		quote := strings.NewReplacer("<epic>", q.slug, "<story>", q.slug, "$1", q.slug, "<n>", "2",
			"<blocker>", "reviewed", "<file:part>", "x.go:F").Replace(q.item + q.start + rest)
		if !slices.Contains(printed, quote) {
			t.Errorf("%s quotes %q, which is none of the lines next prints: %q", q.doc, quote, printed)
		}
	}
}
