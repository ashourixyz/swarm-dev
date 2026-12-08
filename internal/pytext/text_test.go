package pytext

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// textCase is one case of testdata/text.json: the bytes, and what python3 read from them in text
// mode with errors="ignore" and "replace", the lines `for line in f` gave, and subprocess's
// text=True output or the UnicodeDecodeError it raised.
type textCase struct {
	Name, Hex       string
	Ignore, Replace string
	IgnoreLines     []string `json:"ignore_lines"`
	ReplaceLines    []string `json:"replace_lines"`
	Strict          *string
	StrictError     string `json:"strict_error"`
}

// textStoryCases are the cases the recording must hold, so a re-recording that drops one fails.
var textStoryCases = []string{`\r\n`, `lone \r`, "bad UTF-8", "no final newline"}

func TestTextAgainstPython(t *testing.T) {
	b, err := os.ReadFile("testdata/text.json")
	if err != nil {
		t.Fatal(err)
	}
	var rec struct {
		Recorded struct{ Python string }
		Cases    []textCase
	}
	if err := json.Unmarshal(b, &rec); err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded with python3 %s", rec.Recorded.Python)
	var names []string
	for _, c := range rec.Cases {
		names = append(names, c.Name)
		t.Run(c.Name, func(t *testing.T) { textCheck(t, c) })
	}
	for _, want := range textStoryCases {
		if !slices.Contains(names, want) {
			t.Errorf("testdata/text.json has no case %q", want)
		}
	}
}

func textCheck(t *testing.T, c textCase) {
	in, err := hex.DecodeString(c.Hex)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []struct {
		name   string
		decode func([]byte) string
		text   string
		lines  []string
	}{
		{"ignore", DecodeIgnore, c.Ignore, c.IgnoreLines},
		{"replace", DecodeReplace, c.Replace, c.ReplaceLines},
	} {
		got := Text(in, mode.decode)
		if got != mode.text {
			t.Errorf("Text(%x, %s) = %q, python3 %q", in, mode.name, got, mode.text)
		}
		if lines := Lines(got); !slices.Equal(lines, mode.lines) {
			t.Errorf("Lines of %s text = %q, python3 %q", mode.name, lines, mode.lines)
		}
	}
	got, err := Strict(in)
	switch {
	case c.Strict == nil && (err == nil || err.Error() != c.StrictError):
		t.Errorf("Strict(%x) = %q, %v; python3 raised %q", in, got, err, c.StrictError)
	case c.Strict != nil && (err != nil || got != *c.Strict):
		t.Errorf("Strict(%x) = %q, %v; python3 %q", in, got, err, *c.Strict)
	}
}
