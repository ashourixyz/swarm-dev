package sessiontail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// pythonTimeout bounds the one python3 run of the comparison test.
const pythonTimeout = time.Minute

// libDir is bin/lib, where session_mtime.py lives, relative to this package's directory.
const libDir = "../../bin/lib"

// pyReader prints what session_mtime.py's last_work gives for each path of each case, then what its
// newest gives for the case, in the format goReader prints. stdin is the JSON list of cases, each a
// list of paths. argv[1] is bin/lib, put first on sys.path.
const pyReader = `import json, sys
sys.path.insert(0, sys.argv[1])
import session_mtime as sm

out = []
for paths in json.loads(sys.stdin.read()):
    for p in paths:
        try:
            out.append("last_work %r" % (sm.last_work(p),))
        except OSError:
            out.append("last_work OSError")
    out.append("newest %r" % (sm.newest(paths),))
sys.stdout.write("".join(line + "\n" for line in out))
`

// osReader is the test's own Reader, over the files the test writes.
type osReader struct{}

func (osReader) ReadTail(path string, n int64) ([]byte, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = f.Close() }() // a read-only file: its close loses nothing
	info, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	start := max(info.Size()-n, 0)
	tail, err := io.ReadAll(io.NewSectionReader(f, start, info.Size()-start))
	return tail, info.Size(), err
}

func (osReader) Stat(path string) (fs.FileInfo, error) { return os.Stat(path) }

// pyRepr is a result as Python's %r prints it: an int, or ” for none.
func pyRepr(t int64, ok bool) string {
	if !ok {
		return "''"
	}
	return fmt.Sprint(t)
}

// goReader prints what LastWork and Newest give for the cases, in the format pyReader prints.
func goReader(cases [][]string) string {
	var out strings.Builder
	for _, paths := range cases {
		for _, p := range paths {
			if t, ok, err := LastWork(osReader{}, p); err != nil {
				out.WriteString("last_work OSError\n")
			} else {
				out.WriteString("last_work " + pyRepr(t, ok) + "\n")
			}
		}
		out.WriteString("newest " + pyRepr(Newest(osReader{}, paths)) + "\n")
	}
	return out.String()
}

// The times the logs' entries carry.
const (
	early = "2026-10-01T09:00:00.000Z"
	mid   = "2026-10-01T10:00:00.250+00:00"
	late  = "2026-10-01T11:30:00.999+05:30"
)

// fileMtime is every log's mtime: a nanosecond short of a second, which Python's float of the
// mtime rounds up to the next second, so a Go that read the seconds alone would differ.
var fileMtime = time.Unix(1_790_000_000, 999_999_999)

// line is one log entry as JSON, with its fields in the order given.
func line(fields ...string) string { return "{" + strings.Join(fields, ",") + "}" }

func ts(t string) string { return `"timestamp":"` + t + `"` }

// The entries the logs are made of.
var (
	assistantAt = func(t string) string {
		return line(`"type":"assistant"`, ts(t), `"message":{"model":"claude-opus","content":[{"type":"text","text":"hi"}]}`)
	}
	toolResultAt = func(t string) string {
		return line(`"type":"user"`, ts(t), `"message":{"role":"user","content":[{"type":"tool_result","content":"ok"}]}`)
	}
	userTextAt = func(t string) string {
		return line(`"type":"user"`, ts(t), `"message":{"role":"user","content":"carry on"}`)
	}
	// A compaction summary shaped as own work in every other way, so only its isCompactSummary keeps it out.
	compactAt = func(t string) string {
		return line(`"type":"assistant"`, `"isCompactSummary":true`, ts(t), `"message":{"model":"claude-opus","content":"summary"}`)
	}
	metaAt = func(t string) string {
		return line(`"type":"user"`, `"isMeta":1`, ts(t), `"message":{"content":[{"type":"tool_result"}]}`)
	}
	syntheticAt = func(t string) string {
		return line(`"type":"assistant"`, ts(t), `"message":{"model":"<synthetic>","content":"No response requested."}`)
	}
)

// filler is not-own-work lines, each a user text message, of exactly n bytes with their newlines.
func filler(n int) string {
	var b strings.Builder
	for n > 0 {
		l := min(n, 4000)
		base := userTextAt(early)
		if l <= len(base)+len(`,"p":""`)+1 {
			b.WriteString(strings.Repeat(" ", l-1) + "\n") // blank lines, not JSON, to make up the rest
		} else {
			pad := l - 1 - len(base) - len(`,"p":""`)
			b.WriteString(base[:len(base)-1] + `,"p":"` + strings.Repeat("a", pad) + `"}` + "\n")
		}
		n -= l
	}
	return b.String()
}

// logs are the logs the cases read, by name, each as its bytes.
func logs() map[string]string {
	cutLate := assistantAt(late)
	return map[string]string{
		// The newest own work is a tool result, past a later user text message that is not.
		"tool-result.jsonl": assistantAt(early) + "\n" + toolResultAt(mid) + "\n" + userTextAt(late) + "\n",
		// The log ends on a compaction summary and a meta entry, written while idle.
		"compact.jsonl": toolResultAt(early) + "\n" + compactAt(late) + "\n" + metaAt(late) + "\n",
		// A synthetic assistant message, after the last real one.
		"synthetic.jsonl": assistantAt(mid) + "\n" + syntheticAt(late) + "\n",
		// Own work with no timestamp, one with no offset and one whose timestamp is no string: each is
		// dated by the log's mtime.
		"no-timestamp.jsonl":   assistantAt(early) + "\n" + line(`"type":"assistant"`, `"message":{}`) + "\n",
		"naive.jsonl":          assistantAt(early) + "\n" + line(`"type":"assistant"`, ts("2026-10-01T12:00:00")) + "\n",
		"number-time.jsonl":    line(`"type":"assistant"`, `"timestamp":1790000000`) + "\n",
		"empty-time.jsonl":     assistantAt(early) + "\n" + line(`"type":"assistant"`, `"timestamp":""`) + "\n",
		"no-trailing-nl.jsonl": assistantAt(early) + "\n" + toolResultAt(mid),
		// A line cut at the 64 KB block edge: the first block from the end starts inside a line, just
		// past a junk prefix, so the cut line's rest reads as own work. last_work drops a block's first
		// line, and the next pass reads the whole line, which is not JSON.
		"cut.jsonl": assistantAt(early) + "\n" + "junk" + cutLate + "\n" + filler(firstBlock-len(cutLate)-1),
		// The newest own work lies past the first block, then past the second.
		"second-block.jsonl": toolResultAt(mid) + "\n" + filler(3*firstBlock),
		"third-block.jsonl":  toolResultAt(late) + "\n" + filler(5*firstBlock),
		// A raw U+2028 inside a string, which str.splitlines would break the line at, and a \r\n end.
		"u2028.jsonl": assistantAt(early) + "\n" +
			line(`"type":"assistant"`, ts(late), "\"message\":{\"content\":\"one\u2028two\u2029three\"}") + "\r\n",
		// Lines that are no entries: JSON that is not an object, a message or content of the wrong type,
		// a type that is no string.
		"odd.jsonl": assistantAt(early) + "\n" + "[1,2]\n42\n\"type\"\nnull\n" +
			line(`"type":"user"`, ts(late), `"message":[{"type":"tool_result"}]`) + "\n" +
			line(`"type":"user"`, ts(late), `"message":{"content":["tool_result",{"type":"text"}]}`) + "\n" +
			line(`"type":["assistant"]`, ts(late)) + "\n",
		// Own work holding bytes that are not UTF-8, read as U+FFFD, and own work holding NaN.
		"bad-utf8.jsonl": assistantAt(early) + "\n" +
			line(`"type":"user"`, ts(late), `"message":{"content":[{"type":"tool_result"}]}`, `"x":"`+"\xff\xfe"+`"`) + "\n",
		"nan.jsonl": assistantAt(early) + "\n" + line(`"type":"assistant"`, ts(mid), `"x":NaN`) + "\n",
		// Times at the edges of Python's float: a microsecond short of a second rounds up, and one before
		// the epoch cuts toward zero.
		"round-up.jsonl":  line(`"type":"assistant"`, ts("9999-12-31T23:59:59.999999+00:00")) + "\n",
		"pre-epoch.jsonl": line(`"type":"assistant"`, ts("1969-12-31T23:59:59.500000+00:00")) + "\n",
		// No own work at all, and nothing at all.
		"idle.jsonl":  userTextAt(early) + "\n" + compactAt(late) + "\n",
		"empty.jsonl": "",
		// The main log and its subagents' logs, one of them newer than the main log.
		"main.jsonl":                 assistantAt(early) + "\n",
		"main/subagents/a-one.jsonl": toolResultAt(late) + "\n",
		"main/subagents/a-two.jsonl": assistantAt(mid) + "\n",
	}
}

// TestCompareWithPython runs session_mtime.py's last_work and newest and the Go over the same logs
// and compares what they give. It fails, rather than skips, when python3 cannot run.
func TestCompareWithPython(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("the comparison test needs python3 on PATH: %v", err)
	}
	lib, err := filepath.Abs(libDir)
	if err != nil {
		t.Fatalf("bin/lib: %v", err)
	}
	dir := t.TempDir()
	var cases [][]string
	for name, body := range logs() {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, fileMtime, fileMtime); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(name, "/") {
			cases = append(cases, []string{p})
		}
	}
	at := func(name string) string { return filepath.Join(dir, name) }
	cases = append(cases,
		// A subagents/ log newer than the main one, and a log removed after the glob found it.
		[]string{at("main.jsonl"), at("main/subagents/a-one.jsonl"), at("main/subagents/a-two.jsonl")},
		[]string{at("main.jsonl"), at("main/subagents/gone.jsonl"), at("main/subagents/a-two.jsonl")},
		[]string{at("gone.jsonl")},
		[]string{at("idle.jsonl"), at("empty.jsonl")},
		[]string{},
	)
	input, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pythonTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-I", "-c", pyReader, lib)
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("python3 session_mtime: %v\n%s", err, stderr.String())
	}
	py, want := strings.Split(string(got), "\n"), strings.Split(goReader(cases), "\n")
	if len(py) != len(want) {
		t.Fatalf("python3 printed %d lines, the Go %d:\npython3:\n%s\nGo:\n%s", len(py), len(want), got, goReader(cases))
	}
	i := 0
	for _, paths := range cases {
		for _, p := range append(slices.Clone(paths), "newest of "+strings.Join(paths, " ")) {
			if py[i] != want[i] {
				t.Errorf("%s: python3 %q, Go %q", strings.ReplaceAll(p, dir+"/", ""), py[i], want[i])
			}
			i++
		}
	}
}
