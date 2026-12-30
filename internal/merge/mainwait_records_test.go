package merge

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/iface"
)

// mainwaitRecordsWait is one `main o/r <sha> main <pr> 1 60 5 0 5 <dir>` of the test, run in process
// through CIGate. The base requires no check, no workflow is expected, and the test check on sha gives
// each of checks in turn, the last again.
type mainwaitRecordsWait struct {
	sha, pr, dir string
	checks       []string
	also         []recorded // gh's answers to any other call
	onSleep      func(n int)
}

func (w mainwaitRecordsWait) mainwaitRecordsRun(t *testing.T) printed {
	commit := "repos/o/r/commits/" + w.sha
	paged := func(path string, result iface.GhResult) recorded {
		return recorded{args: []string{"api", "--paginate", path + "per_page=100"}, result: result}
	}
	answers := append([]recorded{
		paged("repos/o/r/rules/branches/main?", answered(`[]`)),
		{args: []string{"api", "repos/o/r/branches/main/protection"}, result: failed(1, "gh: Branch not protected (HTTP 404)")},
		{args: []string{"api", "repos/o/r/contents/.github/workflows?ref=" + w.sha}, result: failed(1, "gh: Not Found (HTTP 404)")},
		paged("repos/o/r/actions/runs?head_sha="+w.sha+"&", answered(`{"total_count": 0, "workflow_runs": []}`)),
		paged(commit+"/status?", answered(`{"total_count": 0, "statuses": []}`)),
	}, w.also...)
	for _, state := range w.checks {
		answers = append(answers, paged(commit+"/check-runs?", answered(`{"total_count": 1, "check_runs": [{"name": "test", `+state+`}]}`)))
	}
	clock := &testClock{at: time.Unix(1_800_000_000, 0), onSleep: w.onSleep}
	var stdout, stderr bytes.Buffer
	d := Deps{Host: &seqHost{t: t, answers: answers}, Store: store.Files{}, Now: clock.now, Sleep: clock.sleep, Pid: os.Getpid(),
		Stdout: &stdout, Stderr: &stderr}
	code := CIGate(d, []string{"main", "o/r", w.sha, "main", w.pr, "1", "60", "5", "0", "5", w.dir})
	return printed{code, stdout.String(), stderr.String()}
}

// Two merges' waits over one records folder: the older one's record is there while it waits, and a newer
// wait whose commit holds its own ends it, while the newer waits on. If main's wait did not get its shared
// record, or keep it in the folder, or look for a newer one, the older merge would wait to its timeout, and
// both would file one red: this goes red. So does a wait that leaves its record behind.
func TestMainWaitSharesItsRecord(t *testing.T) {
	const going, green = `"status": "in_progress"`, `"status": "completed", "conclusion": "success"`
	dir := filepath.Join(t.TempDir(), "main-waits")
	newerWaits, olderEnded, newer := make(chan struct{}), make(chan struct{}), make(chan printed, 1)
	startNewer := func() {
		newer <- mainwaitRecordsWait{sha: shaB, pr: "8", dir: dir, checks: []string{going, green}, onSleep: func(int) {
			close(newerWaits)
			<-olderEnded
		}}.mainwaitRecordsRun(t)
	}
	older := mainwaitRecordsWait{sha: shaA, pr: "7", dir: dir, checks: []string{going},
		also: []recorded{{args: []string{"api", "repos/o/r/compare/" + shaA + "..." + shaB}, result: answered(aheadAnswer)}},
		onSleep: func(n int) {
			if n > 1 {
				return
			}
			pid := strconv.Itoa(os.Getpid())
			name := shaA + "-" + pid + ".json"
			want := `{"repo": "o/r", "base": "main", "sha": "` + shaA + `", "pr": "7", "pid": ` + pid + `, "want": []}`
			if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != want {
				t.Errorf("while the older wait waits, its record holds %s, %v; want %s", got, err, want)
			} else if held := names(t, dir); !reflect.DeepEqual(held, []string{name}) {
				t.Errorf("while the older wait waits, the folder holds %q; want its record alone", held)
			}
			go startNewer()
			select {
			case <-newerWaits:
			case got := <-newer:
				newer <- got // it ended with no sleep, which the check on it below says
			}
		}}.mainwaitRecordsRun(t)
	close(olderEnded)
	if want := (printed{ciCovered, "covered " + shaB + " 8\n", ""}); older != want {
		t.Errorf("the older wait: %+v; want %+v", older, want)
	}
	if got, want := <-newer, (printed{ciOK, "ok\n", ""}); got != want {
		t.Errorf("the newer wait: %+v; want %+v", got, want)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the records folder after both waits: %v; want it gone", err)
	}
}
