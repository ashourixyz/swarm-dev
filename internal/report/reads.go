package report

import (
	"errors"
	"strings"
	"sync"
)

// The rules of the binary's _report-reads entry: the gh reads a report (next) makes once per repo,
// read from its input and run at once, so a board of many repos reads them all in about the time of
// its slowest. Each read goes through the poll cache, where the report's own read of it, made after,
// finds its answer.

// ReadsAtOnce is the most reads RunReads runs at the same time. A board's reads are a few per repo,
// and GitHub allows far more concurrent requests than this.
const ReadsAtOnce = 16

// readProgram is the one program a read may run, as the poll cache's command form runs only gh.
const readProgram = "gh"

// ErrNotGh is ParseReads' error for a line that does not start with gh.
var ErrNotGh = errors.New("a read must start with " + readProgram)

// ParseReads returns the reads text holds: one a line, its words split by tabs, so a word may hold
// spaces (a jq filter). A blank line is skipped, and a read that repeats one before it is dropped, as
// two runs of one read would only wait on each other's lock. A line whose first word is not gh gives
// ErrNotGh and no reads.
func ParseReads(text string) ([][]string, error) {
	var reads [][]string
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		argv := strings.Split(line, "\t")
		if argv[0] != readProgram {
			return nil, ErrNotGh
		}
		if seen[line] {
			continue
		}
		seen[line] = true
		reads = append(reads, argv)
	}
	return reads, nil
}

// RunReads calls run once for each read, at most limit at once (1 when limit is below 1), and
// returns once every call has returned.
func RunReads(reads [][]string, limit int, run func(argv []string)) {
	limit = max(limit, 1)
	slots := make(chan struct{}, limit)
	var wg sync.WaitGroup
	for _, argv := range reads {
		slots <- struct{}{}
		wg.Add(1)
		go func(argv []string) {
			defer wg.Done()
			defer func() { <-slots }()
			run(argv)
		}(argv)
	}
	wg.Wait()
}
