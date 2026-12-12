package leadagents

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// queueProduce is record.sh's produce: the producer's out lines, then its die or rc status.
func (f *stuckFake) queueProduce(p string) ([]string, int) {
	var lines []string
	for _, v := range f.all("out") {
		if k, l, _ := strings.Cut(v, " "); k == p {
			lines = append(lines, l)
		}
	}
	for _, key := range []string{"die", "rc"} {
		if v := f.value(key, p); v != "" {
			rc, _ := strconv.Atoi(v)
			return lines, rc
		}
	}
	return lines, 0
}

// queueProducer is a producer that logs call and gives p's lines.
func (f *stuckFake) queueProducer(call, p string) QueueProducer {
	return func() ([]string, int) { f.log(call); return f.queueProduce(p) }
}

func (f *stuckFake) queueStory(story string) string {
	return strings.TrimSuffix(filepath.Base(story), ".md")
}

// queueDeps answers lead_queue's reads as record.sh's stubs do.
func (f *stuckFake) queueDeps() QueueDeps {
	board := f.root + "/board/stories"
	return QueueDeps{
		Store: store.Files{}, LeadSeen: f.root + "/.swarm/lead/seen",
		Warn: func(line string) { f.stderr.WriteString(line + "\n") },
		Holds: func(quiet bool) (string, int) {
			f.log("holds")
			f.holds++
			if fails, _ := strconv.Atoi(f.rest("holds-fail")); f.holds <= fails {
				if !quiet {
					f.stderr.WriteString("protected_holds: cannot read the holds\n")
				}
				rc := 1
				if v := f.rest("holds-rc"); v != "" {
					rc, _ = strconv.Atoi(v)
				}
				return "", rc
			}
			return strings.Join(f.all("holds"), "\n"), 0
		},
		Stories: func() []string {
			f.log("board stories")
			m, _ := filepath.Glob(board + "/*.md")
			return m
		},
		HeldFor: func(story string) (string, int) {
			f.log("get_fm " + f.rel(story) + " held_for")
			if v := f.value("heldfor-fail", f.queueStory(story)); v != "" {
				rc, _ := strconv.Atoi(v)
				return "", rc
			}
			b, _ := os.ReadFile(story)
			for _, l := range strings.Split(string(b), "\n") {
				if v, ok := strings.CutPrefix(l, "held_for:"); ok {
					return strings.TrimLeft(v, " "), 0
				}
			}
			return "", 0
		},
		Escalated: func(story string) bool {
			f.log("escalated " + f.rel(story))
			return f.value("escalated", f.queueStory(story)) != ""
		},
		Review: func(holds string) ([]string, int) {
			f.log("review " + strings.ReplaceAll(holds+"\n", "\n", "|"))
			return f.queueProduce("review")
		},
		Idle: func(tail string) ([]string, error) {
			f.log("idle " + tail)
			if f.has("idle-fail") {
				return nil, errors.New("warning: the idle check failed (touches_rows.py --idle); " + tail)
			}
			lines, _ := f.queueProduce("idle")
			return lines, nil
		},
		NoAgent:    f.queueProducer("noagent record", "noagent"),
		Stop:       f.queueProducer("stop", "stop"),
		ReviewIdle: f.queueProducer("review-idle", "review-idle"),
		Plans:      f.queueProducer("plans", "plans"),
		Stuck: func() (Stuck, int) {
			f.log("stuck")
			var prs []string
			if v := f.rest("stuck-prs"); v != "" {
				prs = strings.Split(v, " ")
			}
			lines, rc := f.queueProduce("stuck")
			return Stuck{Lines: lines, PRs: prs}, rc
		},
		PRs: func(stuck []string) ([]string, int) {
			call := "prs"
			for _, u := range stuck {
				call += " " + u
			}
			f.log(call)
			return f.queueProduce("prs")
		},
		QueueDropped: f.queueProducer("queue-dropped", "queue-dropped"),
		Restack:      f.queueProducer("restack", "restack"),
		MainRed:      f.queueProducer("main-red", "main-red"),
		Reported:     f.queueProducer("reported", "reported"),
		Sign:         f.queueProducer("sign", "sign"),
		Unpushed:     f.queueProducer("unpushed", "unpushed"),
	}
}

// TestQueueSlugIsBasename goes red if queueSlug names a story other than `basename <file> .md` does:
// the folder and the .md dropped, and a file named only .md kept whole.
func TestQueueSlugIsBasename(t *testing.T) {
	for in, want := range map[string]string{"/b/stories/a.md": "a", "a.md": "a", "/b/stories/.md": ".md", "/b/x.txt": "x.txt"} {
		if got := queueSlug(in); got != want {
			t.Errorf("queueSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestQueueSeenKeepsPrefix goes red if queueSeen keeps a line of LEAD_SEEN other than grep '^idle: '
// does, or fails on a file that is not there.
func TestQueueSeenKeepsPrefix(t *testing.T) {
	p := filepath.Join(t.TempDir(), "seen")
	if err := os.WriteFile(p, []byte("idle: a\nstuck: x idle: b\nidle: c"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := queueSeen(store.Files{}, p, queueIdle); !slices.Equal(got, []string{"idle: a", "idle: c"}) {
		t.Errorf("queueSeen = %q, want the two idle: lines", got)
	}
	if got := queueSeen(store.Files{}, p+".gone", queueIdle); got != nil {
		t.Errorf("queueSeen of no file = %q, want none", got)
	}
}
