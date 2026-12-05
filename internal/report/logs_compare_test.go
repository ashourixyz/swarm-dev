package report

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// logsDriver runs report.py's session log readers over the input on stdin (logsInput, as JSON) and
// prints what each gives, a line per result, in the form logsGo prints. argv[1] is bin/lib and
// argv[2] the fixture's root, which each path prints without. Counts print %.17g and dollars %.9f,
// and a float in a record as "float <%.17g>".
const logsDriver = `
import json, sys
sys.path.insert(0, sys.argv[1])
import report
root = sys.argv[2]
c = json.load(sys.stdin)
def rel(p):
    return p[len(root) + 1:] if p.startswith(root + "/") else p
def nums(t):
    return " ".join("%.17g" % x for x in t)
def floats(v):
    # A float as "float <%.17g>", which pyjson.Encode cannot write unless it is whole.
    if isinstance(v, float):
        return "float %.17g" % v
    if isinstance(v, dict):
        return {k: floats(x) for k, x in v.items()}
    if isinstance(v, list):
        return [floats(x) for x in v]
    return v
def usage(tag, p, seen):
    tok, usd, models = report.session_usage(p, seen)
    print("%s %s: %s %.9f %s" % (tag, rel(p), nums(tok), usd, json.dumps(sorted(models))))
for k, v in report.PRICES.items():
    print("price %s: %s" % (k, nums(v)))
paths = []
for s in c["sessions"]:
    p = report.session_log(c["projects"], s, c["archive"])
    print("log %s: %s" % (json.dumps(s), rel(p)))
    if p:
        paths.append(p)
for p in paths + c["paths"]:
    print("lines %s: %s" % (rel(p), json.dumps(list(report.log_lines(p)))))
    for d, model, t, cost in report.turns(p, set()):
        print("turn %s: %s %s %.9f %s" % (rel(p), json.dumps(model), nums(t), cost, json.dumps(floats(d))))
    usage("usage", p, set())
seen = set()
for p in paths:
    usage("shared", p, seen)
`

// logsInput is what both sides read: the projects and archive folders, the sessions to find in them,
// and more paths to read as logs.
type logsInput struct {
	Projects string   `json:"projects"`
	Archive  string   `json:"archive"`
	Sessions []string `json:"sessions"`
	Paths    []string `json:"paths"`
}

// usageLine is a log line of one turn, in Claude Code's shape.
func usageLine(id, model string, in, write, read, out int) string {
	return fmt.Sprintf(`{"message":{"id":%q,"model":%q,"usage":{"input_tokens":%d,`+
		`"cache_creation_input_tokens":%d,"cache_read_input_tokens":%d,"output_tokens":%d}}}`+"\n",
		id, model, in, write, read, out)
}

// damagedLog is a log of lines turns skips, beside lines it counts in odd shapes, and the bytes and
// line ends text mode reads its own way.
var damagedLog = strings.Join([]string{
	"not json\n",
	"[1, 2]\n",
	`"a string"` + "\n",
	`{"message": [1]}` + "\n",
	`{"message": null}` + "\n",
	`{"message": {"id": "d1", "usage": [1]}}` + "\n",
	`{"message": {"id": "d2", "usage": {}}}` + "\n",
	`{"message": {"id": "", "usage": {"input_tokens": 1}}}` + "\n",
	`{"message": {"usage": {"input_tokens": 1}}}` + "\n",
	`{"message": {"id": ["d3"], "usage": {"input_tokens": 1}}}` + "\n",
	`{"message": {"id": "d4", "model": 5, "usage": {"input_tokens": 1}}}` + "\n",
	`{"message": {"id": "d5", "model": null, "usage": {"input_tokens": 1}}}` + "\n",
	`{"message": {"id": "d6", "model": "claude-opus-5-5", "usage": {"input_tokens": "7"}}}` + "\n",
	`{"message": {"id": "d7", "model": "claude-opus-5-5", "usage": {"output_tokens": null}}}` + "\n",
	// a bool token counts, as Python's bool is an int
	`{"message": {"id": "d8", "model": "claude-opus-5-5", "usage": {"input_tokens": true, "output_tokens": 3}}}` + "\n",
	// an unknown model, and none, cost 0
	`{"message": {"id": "d9", "model": "gpt-x", "usage": {"input_tokens": 1000}}}` + "\n",
	`{"message": {"id": "d10", "usage": {"output_tokens": 1000}}}` + "\n",
	`{"message": {"id": "d11", "model": "claude-sonnet-5", "usage": {"input_tokens": 2.5, "cache_read_input_tokens": 0.1}}}` + "\n",
	// Python's set holds 1, 1.0 and true as one id; 2.5 is an id too
	`{"message": {"id": 1, "model": "claude-haiku-5", "usage": {"input_tokens": 1}}}` + "\n",
	`{"message": {"id": 1.0, "model": "claude-haiku-5", "usage": {"input_tokens": 2}}}` + "\n",
	`{"message": {"id": true, "model": "claude-haiku-5", "usage": {"input_tokens": 3}}}` + "\n",
	`{"message": {"id": 2.5, "model": "claude-haiku-5", "usage": {"input_tokens": 4}}}` + "\n",
	// a repeated key keeps its first place and its last value
	`{"k": 1, "message": {"id": "d12", "model": "claude-fable-5", "usage": {"input_tokens": 5}}, "k": 2}` + "\n",
	"\ufeff" + usageLine("d13", "claude-opus-5-5", 1, 1, 1, 1),
	// \r\n and a lone \r end lines; bad bytes are dropped
	strings.TrimSuffix(usageLine("d14", "claude-opus-5-5", 1, 0, 0, 0), "\n") + "\r\n",
	strings.TrimSuffix(usageLine("d15", "claude-opus-5-5", 2, 0, 0, 0), "\n") + "\r",
	`{"message": {"id": "d16", "model": "claude-op` + "\xff\xc3" + `us-5", "usage": {"input_tokens": 9}}}` + "\n",
	"\n",
	// a last line with no line end
	strings.TrimSuffix(usageLine("d17", "claude-haiku-5", 1, 2, 3, 4), "\n"),
}, "")

// gz is data gzipped, in one member.
func gz(t *testing.T, data string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	if _, err := w.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// corruptMember is one gzip member that holds data in a stored deflate block that is not the last,
// then a block of the reserved type, which zlib and Go's flate both refuse as corrupt.
func corruptMember(data string) []byte {
	header := []byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 0xff} // gzip, deflate, no flags, no time, Unix
	n := len(data)
	stored := []byte{0, byte(n), byte(n >> 8), ^byte(n), ^byte(n >> 8)} // a stored block's LEN and NLEN
	const reservedFinal = 0x07                                          // BFINAL 1, BTYPE 11
	return slices.Concat(header, stored, []byte(data), []byte{reservedFinal})
}

// writeLogs writes each file under root, making its folders.
func writeLogs(t *testing.T, root string, files map[string][]byte) {
	t.Helper()
	for name, data := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// logsFixture writes the fixture under a new root and returns the root and what both sides read.
// The projects and archive folders are named with [ and *, beside decoys their names match as
// patterns, so a reader that takes either folder as a pattern reads a decoy's log.
func logsFixture(t *testing.T) (string, logsInput) {
	t.Helper()
	root := t.TempDir()
	const projects, archive = "proj[x]*", "arch[v]*"
	var big strings.Builder
	for i := range 2000 {
		big.WriteString(usageLine(fmt.Sprintf("b%d", i), "claude-opus-5-5", i, 2*i, 3*i, 4*i))
	}
	bigGz := gz(t, big.String())
	crc := slices.Clone(gz(t, usageLine("c1", "claude-opus-5-5", 1, 0, 0, 0)))
	crc[len(crc)-8] ^= 0xff
	logs := map[string][]byte{
		// tests/cost_test.sh's logs: a message logged twice, and a second model
		projects + "/p/s-code.jsonl": []byte(usageLine("m1", "claude-opus-5-5", 1000000, 0, 0, 1000000) +
			usageLine("m1", "claude-opus-5-5", 1000000, 0, 0, 1000000)),
		projects + "/p/s-survey.jsonl": []byte(usageLine("m2", "claude-sonnet-5", 0, 0, 10000000, 0)),
		// three models, and m1 again, which a seen shared with s-code skips
		projects + "/q/s-two.jsonl": []byte(usageLine("m5", "claude-opus-5-5", 10, 20, 30, 40) +
			usageLine("m6", "claude-haiku-5-5", 50, 60, 70, 80) + usageLine("m7", "claude-fable-5", 1, 2, 3, 4) +
			usageLine("m1", "claude-opus-5-5", 1000000, 0, 0, 1000000)),
		projects + "/p/s-damaged.jsonl":                 []byte(damagedLog),
		projects + "/p/s[1]*.jsonl":                     []byte(usageLine("m8", "claude-opus-5-5", 8, 0, 0, 0)),
		projects + "/p/s1.jsonl":                        []byte(usageLine("decoy-s1", "claude-haiku-5", 1, 1, 1, 1)),
		projects + "/.hidden/s-hidden.jsonl":            []byte(usageLine("m11", "claude-opus-5-5", 1, 0, 0, 0)),
		"projx/p/s-code.jsonl":                          []byte(usageLine("decoy-projects", "claude-haiku-5", 1, 1, 1, 1)),
		archive + "/2026-01-01-story-a-s-code.jsonl.gz": gz(t, usageLine("old", "claude-opus-5-5", 9, 9, 9, 9)),
		archive + "/2026-01-01-story-a-s-arch.jsonl.gz": gz(t, usageLine("m10", "claude-opus-5-5", 100, 0, 0, 7)+
			usageLine("m10", "claude-opus-5-5", 100, 0, 0, 7)),
		"archv/2026-01-01-decoy-s-gone.jsonl.gz": gz(t, usageLine("decoy-archive", "claude-haiku-5", 1, 1, 1, 1)),
		archive + "/x-s-half.jsonl.gz":           bigGz[:len(bigGz)/2],
		archive + "/x-s-third.jsonl.gz":          bigGz[:len(bigGz)/3],
		archive + "/x-s-trailer.jsonl.gz":        bigGz[:len(bigGz)-5],
		archive + "/x-s-last.jsonl.gz":           bigGz[:len(bigGz)-1],
		archive + "/x-s-header.jsonl.gz":         bigGz[:5],
		archive + "/x-s-whole.jsonl.gz":          bigGz,
		archive + "/x-s-plain.jsonl.gz":          []byte(usageLine("p1", "claude-opus-5-5", 1, 0, 0, 0)),
		archive + "/x-s-empty.jsonl.gz":          nil,
		archive + "/x-s-crc.jsonl.gz":            crc,
		archive + "/x-s-multi.jsonl.gz": append(gz(t, usageLine("g1", "claude-opus-5-5", 1, 0, 0, 0)),
			gz(t, usageLine("g2", "claude-opus-5-5", 2, 0, 0, 0))...),
		// corrupt deflate data loses its member's lines, though a member before it keeps its own
		archive + "/x-s-corrupt.jsonl.gz": corruptMember(usageLine("k1", "claude-opus-5-5", 1, 0, 0, 0)),
		archive + "/x-s-good-corrupt.jsonl.gz": slices.Concat(gz(t, usageLine("k2", "claude-opus-5-5", 2, 0, 0, 0)),
			corruptMember(usageLine("k3", "claude-opus-5-5", 3, 0, 0, 0))),
		// zero padding between and after members is skipped, so a last line with no line end stays;
		// zeros before the first member are no gzip header
		archive + "/x-s-padded.jsonl.gz": slices.Concat(gz(t, usageLine("z1", "claude-opus-5-5", 1, 0, 0, 0)),
			make([]byte, 7), gz(t, strings.TrimSuffix(usageLine("z2", "claude-opus-5-5", 2, 0, 0, 0), "\n")), make([]byte, 3)),
		archive + "/x-s-zeros-first.jsonl.gz": slices.Concat(make([]byte, 2), gz(t, usageLine("z3", "claude-opus-5-5", 3, 0, 0, 0))),
		// a member ending in \r, then bytes that are no member: the \r's line is lost
		archive + "/x-s-cr.jsonl.gz": append(gz(t, usageLine("r1", "claude-opus-5-5", 1, 0, 0, 0)+
			strings.TrimSuffix(usageLine("r2", "claude-opus-5-5", 2, 0, 0, 0), "\n")+"\r"), "xx"...),
	}
	writeLogs(t, root, logs)
	return root, logsInput{
		Projects: filepath.Join(root, projects),
		Archive:  filepath.Join(root, archive),
		Sessions: []string{
			"s-code", "s-survey", "s-two", "s-damaged", "s[1]*", "s-hidden", "s-arch", "s-gone",
			"s-half", "s-third", "s-trailer", "s-last", "s-header", "s-whole", "s-plain", "s-empty",
			"s-crc", "s-multi", "s-cr", "s-corrupt", "s-good-corrupt", "s-padded", "s-zeros-first",
			"s-none", "", "-",
		},
		Paths: []string{filepath.Join(root, "none.jsonl"), filepath.Join(root, projects), ""},
	}
}

// logsPython is logsDriver's output under the python3 on PATH, with python3 -I so no PYTHONPATH or
// user site reaches it.
func logsPython(t *testing.T, root string, in logsInput) string {
	t.Helper()
	lib, err := filepath.Abs(filepath.Join("..", "..", "bin", "lib"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(lib, "report.py")); err != nil {
		t.Fatalf("report.py is not where the test looks: %v", err)
	}
	stdin, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pythonSeconds*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-I", "-c", logsDriver, lib, root)
	cmd.Stdin = bytes.NewReader(stdin)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("python3 -I over report.py: %v\n%s", err, stderr.String())
	}
	return string(out)
}

// floats is v with each float64 in it as logsDriver's floats writes it.
func floats(v any) any {
	switch v := v.(type) {
	case float64:
		return fmt.Sprintf("float %.17g", v)
	case pyjson.Object:
		o := make(pyjson.Object, len(v))
		for i, m := range v {
			o[i] = pyjson.Member{Key: m.Key, Value: floats(m.Value)}
		}
		return o
	case []any:
		l := make([]any, len(v))
		for i, x := range v {
			l[i] = floats(x)
		}
		return l
	}
	return v
}

// logsGo is what the Go gives for the same input, printed as logsDriver prints it.
func logsGo(t *testing.T, root string, in logsInput) string {
	t.Helper()
	l := Logs{Store: store.Files{}}
	var b strings.Builder
	rel := func(p string) string { return strings.TrimPrefix(p, root+"/") }
	enc := func(v any) string {
		out, err := pyjson.Encode(v)
		if err != nil {
			t.Fatalf("pyjson.Encode(%#v): %v", v, err)
		}
		return string(out)
	}
	nums := func(x []float64) string {
		s := make([]string, len(x))
		for i, n := range x {
			s[i] = fmt.Sprintf("%.17g", n)
		}
		return strings.Join(s, " ")
	}
	usage := func(tag, p string, seen Seen) {
		tok, usd, models := l.SessionUsage(p, seen)
		names := []any{}
		for _, m := range slices.Sorted(func(yield func(string) bool) {
			for m := range models {
				if !yield(m) {
					return
				}
			}
		}) {
			names = append(names, m)
		}
		fmt.Fprintf(&b, "%s %s: %s %.9f %s\n", tag, rel(p), nums(tok[:]), usd, enc(names))
	}
	for _, fp := range Prices {
		fmt.Fprintf(&b, "price %s: %s\n", fp.Family, nums(fp.Price[:]))
	}
	var paths []string
	for _, s := range in.Sessions {
		p := l.SessionLog(in.Projects, s, in.Archive)
		fmt.Fprintf(&b, "log %s: %s\n", enc(s), rel(p))
		if p != "" {
			paths = append(paths, p)
		}
	}
	for _, p := range append(slices.Clone(paths), in.Paths...) {
		lines := []any{}
		for _, line := range l.LogLines(p) {
			lines = append(lines, line)
		}
		fmt.Fprintf(&b, "lines %s: %s\n", rel(p), enc(lines))
		for _, tn := range l.Turns(p, Seen{}) {
			fmt.Fprintf(&b, "turn %s: %s %s %.9f %s\n", rel(p), enc(tn.Model), nums(tn.Tokens[:]), tn.USD, enc(floats(tn.Record)))
		}
		usage("usage", p, Seen{})
	}
	seen := Seen{}
	for _, p := range paths {
		usage("shared", p, seen)
	}
	return b.String()
}

// The fixture's lines that pin what each side must give, so two sides that both broke cannot agree:
// the duplicate m1 counted once at opus's prices, close's copy read only when no live log is there,
// both folders and the session read literally, a cut .gz keeping its whole lines and losing the line
// a held-back \r ends, corrupt deflate data losing its member, and zero padding skipped.
var logsPinned = []string{
	`usage proj[x]*/p/s-code.jsonl: 1000000 0 0 1000000 24.000000000 ["claude-opus-5-5"]`,
	`usage proj[x]*/p/s-survey.jsonl: 0 0 10000000 0 2.000000000 ["claude-sonnet-5"]`,
	`shared proj[x]*/q/s-two.jsonl: 61 82 103 124 0.001713750 ["claude-fable-5", "claude-haiku-5-5", "claude-opus-5-5"]`,
	`log "s-arch": arch[v]*/2026-01-01-story-a-s-arch.jsonl.gz`,
	`usage arch[v]*/2026-01-01-story-a-s-arch.jsonl.gz: 100 0 0 7 0.000540000 ["claude-opus-5-5"]`,
	`log "s[1]*": proj[x]*/p/s[1]*.jsonl`,
	`log "s-hidden": `,
	`log "s-gone": `,
	`usage arch[v]*/x-s-trailer.jsonl.gz: 1999000 3998000 5997000 7996000 201.099400000 ["claude-opus-5-5"]`,
	`usage arch[v]*/x-s-cr.jsonl.gz: 1 0 0 0 0.000004000 ["claude-opus-5-5"]`,
	`usage arch[v]*/x-s-corrupt.jsonl.gz: 0 0 0 0 0.000000000 []`,
	`usage arch[v]*/x-s-good-corrupt.jsonl.gz: 2 0 0 0 0.000008000 ["claude-opus-5-5"]`,
	`usage arch[v]*/x-s-padded.jsonl.gz: 3 0 0 0 0.000012000 ["claude-opus-5-5"]`,
	`usage arch[v]*/x-s-zeros-first.jsonl.gz: 0 0 0 0 0.000000000 []`,
	`lines arch[v]*/x-s-header.jsonl.gz: []`,
	`lines arch[v]*/x-s-plain.jsonl.gz: []`,
}

// If SessionLog read a folder as a pattern, Turns or report.py's turns counted an id twice, or
// LogLines read a damaged .gz, a bad byte or a line end differently from report.py, a line here would
// differ between the two sides.
func TestLogsMatchPython(t *testing.T) {
	root, in := logsFixture(t)
	py, goes := logsPython(t, root, in), logsGo(t, root, in)
	pl, gl := strings.Split(py, "\n"), strings.Split(goes, "\n")
	for i := range max(len(pl), len(gl)) {
		var p, g string
		if i < len(pl) {
			p = pl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if p != g {
			t.Errorf("line %d differs:\npython3: %s\nGo:      %s", i+1, p, g)
		}
	}
	for _, want := range logsPinned {
		if !slices.Contains(pl, want) {
			t.Errorf("python3 printed no line %q", want)
		}
	}
	for _, want := range []string{"lines arch[v]*/x-s-half.jsonl.gz: [", "lines arch[v]*/x-s-last.jsonl.gz: ["} {
		if !strings.Contains(py, want+`"{`) {
			t.Errorf("python3 read no whole line from the cut log %q", want)
		}
	}
}
