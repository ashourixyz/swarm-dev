package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

// The paths the cases' files are at in roundsStore.
const (
	roundsTestProject = "/p r"
	roundsTestEvents  = roundsTestProject + "/.swarm/events.tsv"
)

// roundsStore is the store over files: a path's bytes, nil for a file that is there and cannot be read.
// A path it lacks is not there.
type roundsStore struct {
	iface.Store
	files map[string][]byte
}

func (s roundsStore) ReadFile(p string) ([]byte, error) {
	data, ok := s.files[p]
	switch {
	case !ok:
		return nil, fs.ErrNotExist
	case data == nil:
		return nil, fs.ErrPermission
	}
	return data, nil
}

func (s roundsStore) Stat(p string) (fs.FileInfo, error) {
	if _, ok := s.files[p]; !ok {
		return nil, fs.ErrNotExist
	}
	return nil, nil
}

// roundsCase is one case of testdata/rounds.json. Each event is [command, target, outcome], one
// events.tsv line at a fixed time and pane, or a raw line; null events is a log that cannot be read.
// want is what bash printed (review_rounds' "<round> <started>", or decline_only_round's round) and
// code its exit status.
type roundsCase struct {
	Name            string            `json:"name"`
	Slug            string            `json:"slug"`
	Sha             string            `json:"sha"`
	Events          []json.RawMessage `json:"events"`
	Head            *string           `json:"head"`
	HeadUnreadable  bool              `json:"head_unreadable"`
	Round           *string           `json:"round"`
	RoundUnreadable bool              `json:"round_unreadable"`
	Want            string            `json:"want"`
	Code            int               `json:"code"`
}

// roundsCases reads testdata/rounds.json, which tests/diff_fixtures_review_rounds.sh's rules and the
// cases of decline_only_round were recorded into from main's bash review_rounds and
// decline_only_round (bin/lib/build.sh before the port); the PR that added it quotes the recorder.
func roundsCases(t *testing.T) (rounds, declineOnly []roundsCase) {
	t.Helper()
	data, err := os.ReadFile("testdata/rounds.json")
	if err != nil {
		t.Fatal(err)
	}
	var all struct {
		Rounds      []roundsCase `json:"rounds"`
		DeclineOnly []roundsCase `json:"decline_only"`
	}
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	if len(all.Rounds) == 0 || len(all.DeclineOnly) == 0 {
		t.Fatal("rounds.json has no rounds or no decline_only cases")
	}
	return all.Rounds, all.DeclineOnly
}

// roundsFiles is c's files: its events.tsv, .head and .round.md, each left out when null.
func roundsFiles(t *testing.T, c roundsCase) roundsStore {
	t.Helper()
	files := map[string][]byte{}
	if c.Events != nil {
		var log strings.Builder
		for _, raw := range c.Events {
			log.WriteString(roundsLine(t, raw) + "\n")
		}
		files[roundsTestEvents] = []byte(log.String())
	}
	base := roundsTestProject + "/.swarm/reviews/" + c.Slug
	for _, f := range []struct {
		text       *string
		unreadable bool
		path       string
	}{{c.Head, c.HeadUnreadable, base + ".head"}, {c.Round, c.RoundUnreadable, base + ".round.md"}} {
		switch {
		case f.text == nil:
		case f.unreadable:
			files[f.path] = nil
		default:
			files[f.path] = []byte(*f.text)
		}
	}
	return roundsStore{files: files}
}

// roundsLine is one event of a case as its events.tsv line.
func roundsLine(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var line string
	if json.Unmarshal(raw, &line) == nil {
		return line
	}
	var cols [3]string
	if err := json.Unmarshal(raw, &cols); err != nil {
		t.Fatalf("an event that is no line and no [command, target, outcome]: %s", raw)
	}
	return "2026-12-01T09:00:00Z\t" + cols[0] + "\t" + cols[1] + "\tw:1\t" + cols[2]
}

// Rounds and Round give what bash's review_rounds and review_round gave for each case: one per rule
// (story starts, the tells and step-ups that count, a recheck refused with a full round due once per
// round started, review starts, a kept close and what ends it), outcomes with a key=value tail, other
// slugs, short rows, an empty slug and a log that cannot be read.
func TestRoundsRecorded(t *testing.T) {
	rounds, _ := roundsCases(t)
	for _, c := range rounds {
		st := roundsFiles(t, c)
		round, started := Rounds(st, roundsTestEvents, c.Slug)
		if got := fmt.Sprintf("%d %d", round, started); got != c.Want {
			t.Errorf("%s: Rounds gave %q, bash %q", c.Name, got, c.Want)
		}
		first, _, _ := strings.Cut(c.Want, " ")
		if got := strconv.Itoa(Round(st, roundsTestEvents, c.Slug)); got != first {
			t.Errorf("%s: Round gave %s, bash %s", c.Name, got, first)
		}
	}
}

// DeclineOnlyRound gives what bash's decline_only_round printed and exits as it did: nothing with no
// review start or no findings round since, no .head, a moved .head or a round file on another head;
// the round started with the head unmoved; a failure, printing nothing, with a .head that cannot be read.
func TestDeclineOnlyRoundRecorded(t *testing.T) {
	_, declineOnly := roundsCases(t)
	for _, c := range declineOnly {
		n, err := DeclineOnlyRound(roundsFiles(t, c), roundsTestEvents, roundsTestProject, c.Slug, c.Sha)
		got, code := "", 0
		if n != 0 {
			got = strconv.Itoa(n)
		}
		if err != nil {
			got, code = "", 1
			if n != 0 || !errors.Is(err, fs.ErrPermission) {
				t.Errorf("%s: a failure with %d and %v", c.Name, n, err)
			}
		}
		if got != c.Want || code != c.Code {
			t.Errorf("%s: DeclineOnlyRound gave %q exit %d, bash %q exit %d", c.Name, got, code, c.Want, c.Code)
		}
	}
}

// roundsTailWant is Rounds' "<round> <started>" for each target of the v0.29.1 events.tsv sample whose
// PR is past round 1 with a review started. Every other target is on round 1 or has no review started.
var roundsTailWant = map[string]string{"zzau": "2 2", "zzcl": "2 2", "zzep": "2 2"}

// If Rounds reads the outcome with its key=value tail, so an ok findings tell no longer counts, this
// goes red: the sample's targets past round 1 must be the same plain and tailed.
func TestRoundsTails(t *testing.T) {
	data, err := os.ReadFile("../../tests/fixtures/events/v0.29.1-sample.tsv")
	if err != nil {
		t.Fatal(err)
	}
	for _, tail := range []string{"", " ~~ k=v"} {
		log := strings.ReplaceAll(string(data), "\n", tail+"\n")
		st := roundsStore{files: map[string][]byte{roundsTestEvents: []byte(log)}}
		got := map[string]string{}
		for line := range strings.Lines(log) {
			slug := strings.Split(line, "\t")[2]
			if round, started := Rounds(st, roundsTestEvents, slug); round > 1 && started > 0 {
				got[slug] = fmt.Sprintf("%d %d", round, started)
			}
		}
		if !maps.Equal(got, roundsTailWant) {
			t.Errorf("tail %q: Rounds gave %v, want %v", tail, got, roundsTailWant)
		}
	}
}
