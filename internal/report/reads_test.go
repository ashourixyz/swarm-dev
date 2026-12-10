package report

import (
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

// If ParseReads split on spaces, or kept a repeated read, a jq filter would break apart and one repo
// would be read twice: this goes red.
func TestParseReadsSplitsOnTabsAndDropsRepeats(t *testing.T) {
	text := "gh\tpr\tlist\t-q\t.[] | .url\n\ngh\trepo\tview\to/a\ngh\tpr\tlist\t-q\t.[] | .url\n"
	got, err := ParseReads(text)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"gh", "pr", "list", "-q", ".[] | .url"}, {"gh", "repo", "view", "o/a"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseReads = %q, want %q", got, want)
	}
}

// If ParseReads took a line that runs another program, the entry would run it: this goes red.
func TestParseReadsRefusesAnotherProgram(t *testing.T) {
	if got, err := ParseReads("gh\tpr\tlist\nsh\t-c\tx\n"); !errors.Is(err, ErrNotGh) || got != nil {
		t.Errorf("ParseReads = %q, %v; want nil, ErrNotGh", got, err)
	}
}

// If RunReads ran its reads one after another, or past its limit, ten slow repos would take ten
// times one read: this goes red on the most it saw running at once.
func TestRunReadsRunsUpToTheLimitAtOnce(t *testing.T) {
	const n, limit = 10, 4
	reads := make([][]string, n)
	for i := range reads {
		reads[i] = []string{"gh", "pr", "list", string(rune('a' + i))}
	}
	var mu sync.Mutex
	running, most, done := 0, 0, 0
	RunReads(reads, limit, func([]string) {
		mu.Lock()
		running++
		most = max(most, running)
		mu.Unlock()
		time.Sleep(50 * time.Millisecond)
		mu.Lock()
		running--
		done++
		mu.Unlock()
	})
	if most != limit || done != n {
		t.Errorf("RunReads ran %d at most and %d in all; want %d at most and %d in all", most, done, limit, n)
	}
}
