package screen

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// pythonTimeout bounds the one python3 run of the comparison test.
const pythonTimeout = time.Minute

// libDir is bin/lib, where panes.py lives, relative to this package's directory.
const libDir = "../../bin/lib"

// pyReaders prints what panes.py's readers give for each screen of the JSON list on stdin, as one
// JSON list: an object per screen, keyed by reader. argv[1] is bin/lib, put first on sys.path.
const pyReaders = `import json, sys
sys.path.insert(0, sys.argv[1])
import panes as p

out = []
for text in json.loads(sys.stdin.buffer.read()):
    ls = text.splitlines()
    u = p.usage_limit(text)
    b = p.box_borders(ls)
    out.append({
        "usage_limit": list(u) if u else None,
        "box_borders": list(b) if b else None,
        "input_box": p.input_box(text),
        "unsent_brief": p.unsent_brief(text),
        "turn_lines": p.turn_lines(ls),
        "stuck_kind": p.stuck_kind(text),
    })
sys.stdout.write(json.dumps(out))
`

// goReaders is what the Go gives for text, in the shape pyReaders prints: nil where Python gives None.
func goReaders(text string) map[string]any {
	ls := lines(text)
	r := map[string]any{"usage_limit": nil, "box_borders": nil, "input_box": nil, "stuck_kind": nil}
	if kind, option := UsageLimit(text); kind != "" {
		r["usage_limit"] = []any{kind, option}
	}
	if top, bottom, ok := boxBorders(ls); ok {
		r["box_borders"] = []any{float64(top), float64(bottom)}
	}
	if box, ok := InputBox(text); ok {
		r["input_box"] = strs(box)
	}
	r["unsent_brief"] = UnsentBrief(text)
	r["turn_lines"] = strs(turnLines(ls))
	if kind := StuckKind(text); kind != "" {
		r["stuck_kind"] = kind
	}
	return r
}

// strs is ss as JSON decodes a list of strings, never nil.
func strs(ss []string) []any {
	out := make([]any, 0, len(ss))
	for _, s := range ss {
		out = append(out, s)
	}
	return out
}

// compareScreens is every screen both sides read: each fixture in tests/fixtures/panes, the
// usage-limit and input box screens of screen_test.go, and screens on the text rules where Go and
// Python differ by default (line ends and Unicode whitespace and digits).
func compareScreens(t *testing.T) (names, texts []string) {
	t.Helper()
	for _, n := range fixtureNames(t) {
		names, texts = append(names, n), append(texts, fixture(t, n))
	}
	extra := append(slices.Clone(usageScreens), []struct{ name, text string }{
		{"usage-under-reply", usageLive + "⏺ Carried on.\n"},
		{"usage-quoted-option-prompt", strings.Replace(usageQuoted, "> \n", "> 3. not a prompt\n", 1)},
		{"boxed", boxed},
		{"submitted", submitted},
		{"crlf-prompt", strings.ReplaceAll(fixture(t, "prompt.txt"), "\n", "\r\n")},
		{"nbsp-option", "⏺ Ask.\n ❯\u00a01. Yes\n"},
		{"ideographic-indent", "⏺ Ask.\n\u3000❯ 1. Yes\n"},
		{"arabic-indic-digit", "⏺ Ask.\n ❯ \u0661. Yes\n"},
		{"file-separator-lines", "⏺ Ask.\x1c ❯ 1. Yes\x1c\x1f2. No\n"},
		{"next-line-space", "⏺ Ask.\n\u0085❯ 1. Yes\n"},
		{"box-prompt-nbsp", "⏺ Done.\n────\n❯\u00a0\n────\n  ⏸ manual mode on\n"},
		{"login-odd-spaces", "⏺\u00a0Login expired ·\u2003Please run /login\u3000\n────\n❯ \n────\n"},
		{"empty", ""},
	}...)
	for _, e := range extra {
		names, texts = append(names, e.name), append(texts, e.text)
	}
	return names, texts
}

// TestCompareWithPython runs panes.py's readers and the Go over the same screens and compares what
// each gives. If the Go and panes.py come to read a screen apart, this goes red. It fails, rather than
// skips, when python3 cannot run, and skips once bin/lib/panes.py is gone, when there is nothing left
// to compare.
func TestCompareWithPython(t *testing.T) {
	lib, err := filepath.Abs(libDir)
	if err != nil {
		t.Fatalf("bin/lib: %v", err)
	}
	if _, err := os.Stat(filepath.Join(lib, "panes.py")); errors.Is(err, fs.ErrNotExist) {
		t.Skip("bin/lib/panes.py is gone, so there is no Python to compare the Go with")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatalf("the comparison test needs python3 on PATH: %v", err)
	}
	names, texts := compareScreens(t)
	input, err := json.Marshal(texts)
	if err != nil {
		t.Fatalf("the screens as JSON: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), pythonTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, python, "-I", "-c", pyReaders, lib)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	got, err := cmd.Output()
	if err != nil {
		t.Fatalf("python3 panes: %v\n%s", err, stderr.String())
	}
	var py []map[string]any
	if err := json.Unmarshal(got, &py); err != nil {
		t.Fatalf("python3 printed no JSON list: %v\n%s", err, got)
	}
	if len(py) != len(texts) {
		t.Fatalf("python3 read %d screens, the Go %d", len(py), len(texts))
	}
	for i, text := range texts {
		want := goReaders(text)
		for key, pv := range py[i] {
			if gv, ok := want[key]; !ok || !reflect.DeepEqual(pv, gv) {
				t.Errorf("%s: %s: python3 %v, Go %v", names[i], key, pv, gv)
			}
		}
		if len(py[i]) != len(want) {
			t.Errorf("%s: python3 gave %d readers, the Go %d", names[i], len(py[i]), len(want))
		}
	}
}
