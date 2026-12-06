package merge

// main_wait's rerun of a red run's failed jobs (bin/lib/ci_gate.py:995-1019), and red_line
// (:1038-1044), over hostCalls' gh. main_wait's loop calls mainPoll's read, then step on what read
// gives, then mainPoll's verdict. Nothing runs it yet: until the switch, ci_gate.py's copy decides.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// reruns is main_wait's rerun of one wait. The runs it reruns go into poll's again, and the checks
// those reruns made stale into poll's stale, which poll's read marks rerunRequested.
type reruns struct {
	host hostCalls
	repo string
	secs float64          // the fresh wait a rerun that starts gives, in seconds
	now  func() time.Time // Python's time.time()
	poll *mainPoll
	// held is the red lines held at the last read step saw: red, if the wait runs out first.
	held []string
	// missed is the reruns in a row that failed on a transient gh error (rerun_missed).
	missed int
}

// newReruns is the rerun of p's wait on repo, through d's gh and clock, with a fresh wait of secs.
func (p *mainPoll) newReruns(d Deps, repo string, secs float64) *reruns {
	if p.again == nil {
		p.again = map[string]rerunMade{}
	}
	if p.stale == nil {
		p.stale = map[[2]string]bool{}
	}
	return &reruns{host: hostCalls{d.Host}, repo: repo, secs: secs, now: d.Now, poll: p}
}

// rerunPoll is what step makes of one read: the red line a refusal ends the wait on (CI_RED), or ""
// when there was none, and the wait's end, as step was given it, or secs past the last rerun that
// started.
type rerunPoll struct {
	refused string
	end     float64
}

// step runs main_wait's rerun on read, before verdict judges what is left of it. When every red
// check is from an Actions run not yet rerun, the reds leave read.red: they are held while any of those
// runs has not finished ('finishing before its rerun'), and else each run's failed jobs are rerun (see
// rerun). Any other red stays in read.red for verdict, which ends the wait on it.
func (r *reruns) step(ctx context.Context, read *mainRead, end float64) (rerunPoll, error) {
	p := rerunPoll{end: end}
	r.held = nil
	if len(read.red) == 0 || slices.ContainsFunc(read.ids, func(i string) bool {
		_, rerun := r.poll.again[i]
		return i == "" || rerun
	}) {
		return p, nil
	}
	if slices.ContainsFunc(read.ids, func(i string) bool { return read.going[i] }) {
		r.held = read.red
		read.rwait = append(read.rwait, suffixed(read.red, ", finishing before its rerun")...)
	} else if err := r.rerun(ctx, read, &p); err != nil {
		return rerunPoll{}, err
	} else if p.refused != "" {
		return p, nil
	}
	read.red = nil
	return p, nil
}

// rerun asks gh to rerun the failed jobs of each of read's runs, in id order, and adds ", rerun" to
// each red line it waits on. A rerun that starts resets missed, keeps the run in again with its red
// checks, gives the wait a fresh secs, and makes those checks stale. A refusal ends the wait red, its
// note naming the refusal and the runs whose rerun is under way. A transient gh error holds the reds
// and stops there, a missed poll; the readTries-th in a row is an Err. A gh error that is not an Err
// fails it.
func (r *reruns) rerun(ctx context.Context, read *mainRead, p *rerunPoll) error {
	tried := map[string]any{}
	for _, run := range read.runs {
		k, ok, err := idKey(pyGet(run, "id"))
		if err != nil {
			return err
		}
		if ok {
			tried[k] = pyOr(pyGet(run, "run_attempt"), Int("1"))
		}
	}
	ids := map[string]rerunMade{} // set(ids), for sortedRuns to sort as Python's sorted() does
	for _, i := range read.ids {
		ids[i] = rerunMade{}
	}
	var started []string
	for _, i := range sortedRuns(ids) {
		_, err := r.host.gh(ctx, "run", "rerun", i, "--failed", "--repo", r.repo)
		var failed *Err
		if err != nil && !errors.As(err, &failed) {
			return err
		}
		if err != nil && !transient.MatchString(ghWords(err)) {
			var under []string
			for _, j := range sortedRuns(r.poll.again) {
				if slices.Contains(started, j) || read.going[j] {
					under = append(under, j)
				}
			}
			p.refused = redLine(read.red, redNotes{
				refused: fmt.Sprintf("A rerun of run %s's failed jobs was refused: %s", i, err), under: under})
			return nil
		}
		if err != nil {
			if r.missed++; r.missed == readTries {
				return errf("%s (%d reruns in a row failed)", err, r.missed)
			}
			r.held = read.red
			read.rwait = append(read.rwait, "a rerun failed: "+err.Error())
			break
		}
		if err := r.started(read, i, tried[i], p); err != nil {
			return err
		}
		started = append(started, i)
	}
	read.rwait = append(read.rwait, suffixed(read.red, ", rerun")...)
	return nil
}

// started keeps run i, whose rerun has started, as rerun says. attempt is the run_attempt (or 1) that
// read's run of id i had, nil when read had no such run.
func (r *reruns) started(read *mainRead, i string, attempt any, p *rerunPoll) error {
	r.missed = 0
	made := rerunMade{attempt: pyOr(attempt, Int("1"))}
	var stale [][2]string
	for n, j := range read.ids {
		if j != i {
			continue
		}
		made.names, made.red = append(made.names, Str(pyGet(read.bad[n], "name"))), append(made.red, read.red[n])
		k, err := staleKey(read.bad[n])
		if err != nil {
			return err
		}
		stale = append(stale, k)
	}
	r.poll.again[i] = made
	p.end = float64(r.now().UnixNano())/float64(time.Second) + r.secs
	for _, k := range stale {
		r.poll.stale[k] = true
	}
	return nil
}

// ghWords is the text of gh error err after its first ": ", gh's own words, which transient matches.
func ghWords(err error) string {
	parts := strings.SplitN(err.Error(), ": ", 2)
	return parts[len(parts)-1]
}

// suffixed is each of lines with s after it.
func suffixed(lines []string, s string) []string {
	out := make([]string, len(lines))
	for n, l := range lines {
		out[n] = l + s
	}
	return out
}

// redNotes is what a red line may say after its checks: the runs rerun once whose rerun failed too,
// why a rerun was refused, and the runs whose rerun is under way. Each run is its id's digits
// (runKey), and each list is in id order, as verdict and rerun give them.
type redNotes struct {
	failed  []string
	refused string
	under   []string
}

// redLine is ci_gate.py's red_line: "red <checks>", then a second line, "note: <why>", when n says
// anything.
func redLine(red []string, n redNotes) string {
	var why []string
	for _, i := range n.failed {
		why = append(why, fmt.Sprintf("Run %s's failed jobs were rerun once, and the rerun failed too", i))
	}
	if n.refused != "" {
		why = append(why, n.refused)
	}
	for _, i := range n.under {
		why = append(why, fmt.Sprintf("A rerun of run %s's failed jobs is under way", i))
	}
	line := "red " + strings.Join(red, "; ")
	if len(why) > 0 {
		line += "\nnote: " + strings.Join(why, "; ")
	}
	return line
}
