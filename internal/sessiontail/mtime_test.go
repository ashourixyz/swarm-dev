package sessiontail

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// memInfo is a file's info with only its mtime set.
type memInfo struct {
	fs.FileInfo
	mtime time.Time
}

func (i memInfo) ModTime() time.Time { return i.mtime }

// memReader is a Reader over one log held in memory, noting the n of each ReadTail.
type memReader struct {
	log   string
	mtime time.Time
	reads []int64
}

func (r *memReader) ReadTail(_ string, n int64) ([]byte, int64, error) {
	r.reads = append(r.reads, n)
	size := int64(len(r.log))
	return []byte(r.log[max(size-n, 0):]), size, nil
}

func (r *memReader) Stat(string) (fs.FileInfo, error) { return memInfo{mtime: r.mtime}, nil }

func decode(t *testing.T, s string) any {
	t.Helper()
	v, err := pyjson.Decode([]byte(s))
	if err != nil {
		t.Fatalf("%s: %v", s, err)
	}
	return v
}

// TestOwnWork goes red if someone counts a compaction, meta or synthetic entry, or a user message
// with no tool result, as the agent's own work, or reads a false flag as set.
func TestOwnWork(t *testing.T) {
	for _, c := range []struct {
		entry string
		want  bool
	}{
		{`{"type":"assistant","message":{"model":"claude-opus"}}`, true},
		{`{"type":"assistant"}`, true},
		{`{"type":"user","message":{"content":[{"type":"text"},{"type":"tool_result"}]}}`, true},
		{`{"type":"assistant","isCompactSummary":false,"isMeta":0}`, true},
		{`{"type":"assistant","isCompactSummary":true}`, false},
		{`{"type":"user","isMeta":"yes","message":{"content":[{"type":"tool_result"}]}}`, false},
		{`{"type":"assistant","message":{"model":"<synthetic>"}}`, false},
		{`{"type":"user","message":{"content":"carry on"}}`, false},
		{`{"type":"user","message":{"content":[{"type":"text"}]}}`, false},
		{`{"type":"system","message":{"content":[{"type":"tool_result"}]}}`, false},
		{`[{"type":"assistant"}]`, false},
	} {
		if got := OwnWork(decode(t, c.entry)); got != c.want {
			t.Errorf("OwnWork(%s) = %v, want %v", c.entry, got, c.want)
		}
	}
}

// TestLastWorkReadsGrowingBlocks goes red if someone changes the first block or how fast the blocks
// grow, or stops reading once a block reaches the log's start.
func TestLastWorkReadsGrowingBlocks(t *testing.T) {
	own := `{"type":"assistant","timestamp":"2026-10-01T09:00:00Z"}` + "\n"
	r := &memReader{log: own + strings.Repeat("not json\n", 300_000/len("not json\n"))}
	got, ok, err := LastWork(r, "log")
	if err != nil || !ok || got != time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC).Unix() {
		t.Fatalf("LastWork = %d, %v, %v", got, ok, err)
	}
	if want := []int64{64 << 10, 256 << 10, 1 << 20}; !slices.Equal(r.reads, want) {
		t.Errorf("read blocks of %v bytes, want %v", r.reads, want)
	}
	r = &memReader{log: strings.Repeat("not json\n", 300_000/len("not json\n"))}
	if _, ok, err := LastWork(r, "log"); ok || err != nil || len(r.reads) != 3 {
		t.Errorf("LastWork of a log with no own work: %v, %v after %d reads, want false, nil after 3", ok, err, len(r.reads))
	}
}

// TestLastWorkDatesByMtime goes red if someone dates an entry with no offset by the log's mtime in
// whole seconds alone: Python's float of an mtime a nanosecond short of a second is the next second.
func TestLastWorkDatesByMtime(t *testing.T) {
	r := &memReader{log: `{"type":"assistant","timestamp":"2026-10-01T09:00:00"}`, mtime: time.Unix(1_790_000_000, 999_999_999)}
	if got, ok, err := LastWork(r, "log"); err != nil || !ok || got != 1_790_000_001 {
		t.Errorf("LastWork = %d, %v, %v, want 1790000001", got, ok, err)
	}
}
