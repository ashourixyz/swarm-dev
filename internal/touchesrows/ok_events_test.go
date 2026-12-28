package touchesrows

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// okEventsFixture is the redacted events.tsv sample tests/events_tail_helpers.sh describes.
const okEventsFixture = "../../tests/fixtures/events/v0.29.1-sample.tsv"

// okEventsRead is OkEvents over text, from a file of its own.
func okEventsRead(t *testing.T, text string) map[EventKey][]float64 {
	t.Helper()
	path := filepath.Join(t.TempDir(), "events.tsv")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	ev, err := OkEvents(store.Files{}, path)
	if err != nil {
		t.Fatal(err)
	}
	return ev
}

// If OkEvents reads a line's outcome with its key=value tail, a copy of the fixture with a tail on
// every row loses its bare ok lines. If it takes only a bare ok, the hold and report lines, whose
// outcomes are ok (...), go. tests/events_tail_flow_test.sh ran both checks over the Python copy.
func TestOkEventsFixture(t *testing.T) {
	data, err := os.ReadFile(okEventsFixture)
	if err != nil {
		t.Fatal(err)
	}
	plain := okEventsRead(t, string(data))
	if tailed := okEventsRead(t, strings.ReplaceAll(string(data), "\n", " ~~ k=v\n")); !reflect.DeepEqual(plain, tailed) {
		t.Errorf("OkEvents over the tailed copy = %v, want the plain fixture's %v", tailed, plain)
	}
	var got []string
	for k := range plain {
		if k.Command == "hold" || k.Command == "report" {
			got = append(got, k.Command+"\t"+k.Target)
		}
	}
	slices.Sort(got)
	if want := []string{"hold\tzzan", "report\tbacklog"}; !slices.Equal(got, want) {
		t.Errorf("the fixture's ok hold and report lines = %q, want %q", got, want)
	}
}
