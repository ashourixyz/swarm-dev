package initproject

import (
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// claudeNowVar pins internal/clock's now, in epoch seconds, and claudeNow is the instant it pins.
const (
	claudeNowVar = "SWARM_DASH_NOW"
	claudeNow    = 1765843200
)

// If AutoModeDone stops writing the local date it gets from internal/clock, a newline after it, this
// goes red. TestBoardAsTheBashRecorded checks its line, its die text and that it leaves init's step out.
func TestClaudeAutoModeDoneWritesToday(t *testing.T) {
	t.Setenv(claudeNowVar, strconv.Itoa(claudeNow))
	project := t.TempDir()
	line, err := AutoModeDone(store.Files{}, project)
	if err != nil {
		t.Fatal(err)
	}
	if want := "recorded that auto mode's setup ran, in .swarm/auto-mode-done; init no longer prints that step"; line != want {
		t.Errorf("line %q, want %q", line, want)
	}
	got, err := os.ReadFile(project + "/" + claudeDone)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Unix(claudeNow, 0).In(time.Local).Format(time.DateOnly) + "\n"; string(got) != want {
		t.Errorf("%s holds %q, want %q", claudeDone, got, want)
	}
}
