package main

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/guard"
)

// guardInputCorpus is the hook's reading of each input shape, recorded from hooks/merge-guard.sh by
// the script the pg-call-go PR carries: each shape run once with guardInputCommands' merge command and
// once with its other one, from a swarm project, with the hook's exit and stderr.
const guardInputCorpus = "../../internal/guard/testdata/call.json"

// guardInputCommands are the commands the recording puts in each call, by its says field: the merge
// rule refuses the first and the cd rule the second, so either refusal shows the hook read the command.
var guardInputCommands = map[string]string{"merge": "gh pr merge 1", "other": "cd x; ls"}

// guardInputRecord is one run of the hook in guardInputCorpus.
type guardInputRecord struct {
	Shape  string `json:"shape"`
	Says   string `json:"says"`
	Input  string `json:"input"` // the call's stdin, one character a byte
	Exit   int    `json:"exit"`
	Stderr string `json:"stderr"`
}

// guardInputFailed is the hook's line for a read that raised, which names the class.
var guardInputFailed = regexp.MustCompile(`^merge-guard: the check failed \((\w+)\), so a call that says merge is refused\n$`)

// guardInputBytes is s, one character a byte, as the corpus keeps a call's stdin.
func guardInputBytes(t *testing.T, s string) []byte {
	t.Helper()
	b := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xff {
			t.Fatalf("the corpus input %q holds %U, which is no byte", s, r)
		}
		b = append(b, byte(r))
	}
	return b
}

// guardInputRead is guardInput and then guard.ReadCall over data, with the hook's folder from getwd.
func guardInputRead(data []byte) (guard.CallRead, error) {
	v, err := guardInput(data)
	if err != nil {
		return guard.CallRead{}, err
	}
	return guard.ReadCall(v, func() (string, error) { return "/the/hook/folder", nil })
}

// guardInputClass is the class err names through PyClass, "" for none.
func guardInputClass(err error) string {
	if p, ok := errors.AsType[interface {
		error
		PyClass() string
	}](err); ok {
		return p.PyClass()
	}
	if err != nil {
		return "an error with no PyClass: " + err.Error()
	}
	return ""
}

// guardInputLoad is the corpus's runs, and each shape's class: the one its run with the merge command
// names in the check-failed line, "" for none. A read error refuses only a call that says merge, so
// the run with the other command passes on the same error.
func guardInputLoad(t *testing.T) ([]guardInputRecord, map[string]string) {
	t.Helper()
	raw, err := os.ReadFile(guardInputCorpus)
	if err != nil {
		t.Fatalf("cannot read %s: %v", guardInputCorpus, err)
	}
	var records []guardInputRecord
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatalf("cannot parse %s: %v", guardInputCorpus, err)
	}
	classes := map[string]string{}
	for _, r := range records {
		if r.Says != "merge" {
			continue
		}
		classes[r.Shape] = ""
		if m := guardInputFailed.FindStringSubmatch(r.Stderr); m != nil {
			classes[r.Shape] = m[1]
		}
	}
	if len(records) == 0 || len(records) != 2*len(classes) {
		t.Fatalf("%s holds %d runs of %d shapes, want one with each command for each shape", guardInputCorpus, len(records), len(classes))
	}
	return records, classes
}

// Each recorded call, read from its bytes, gives the class the hook named, and a read with none finds
// the run's command exactly where the hook's rule refused it. If guardInput decoded bytes that are not
// UTF-8 with replacement, that call would read where the hook raised UnicodeDecodeError: the "bytes
// that are not UTF-8" cases go red. If ReadCall read a non-empty list tool_input as {}, the "tool_input
// a non-empty list" cases go red.
func TestGuardInputGivesTheHooksClass(t *testing.T) {
	records, classes := guardInputLoad(t)
	for _, r := range records {
		want := classes[r.Shape]
		read, err := guardInputRead(guardInputBytes(t, r.Input))
		if got := guardInputClass(err); got != want {
			t.Errorf("%s, %s: the read gave the class %q, the hook %q (exit %d, stderr %q)", r.Shape, r.Says, got, want, r.Exit, r.Stderr)
			continue
		}
		refused := strings.HasPrefix(r.Stderr, "merge-guard: blocked (")
		if found := read.IsCode && read.Code == guardInputCommands[r.Says]; want == "" && found != refused {
			t.Errorf("%s, %s: the read found the command %v (%+v), but the hook's rule refused it %v", r.Shape, r.Says, found, read, refused)
		}
	}
}

// Nesting past pyjson's depth is RecursionError, as json.load raises past Python's recursion limit;
// an int past int64 reads as true, so as tool_input it is AttributeError; and an object in a list is
// a map too, holding a repeated key's last value.
func TestGuardInputBeyondTheCorpus(t *testing.T) {
	for _, c := range []struct {
		name, input, want string
	}{
		{"nested past pyjson's depth", strings.Repeat("[", 10001) + strings.Repeat("]", 10001), "RecursionError"},
		{"tool_input an int past int64", `{"tool_input": 99999999999999999999}`, guard.CallAttributeError},
		{"a byte order mark", "\ufeff{}", "JSONDecodeError"},
		{"a lone surrogate's bytes", "{\"tool_input\": {\"command\": \"\xed\xa0\x80\"}}", "UnicodeDecodeError"},
	} {
		if _, err := guardInputRead([]byte(c.input)); guardInputClass(err) != c.want {
			t.Errorf("%s: the read gave %v, want the class %q", c.name, err, c.want)
		}
	}
	v, err := guardInput([]byte(`[{"a": 1, "a": {"b": [{"c": "x", "c": "y"}]}}]`))
	if err != nil {
		t.Fatalf("guardInput gave %v", err)
	}
	inner := v.([]any)[0].(map[string]any)["a"].(map[string]any)["b"].([]any)[0].(map[string]any)
	if inner["c"] != "y" {
		t.Errorf("the nested object gave %#v, want c to be its last value, y", inner)
	}
}
