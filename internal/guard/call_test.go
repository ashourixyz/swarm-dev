package guard

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
)

// callCorpus is the hook's reading of each input shape, recorded from hooks/merge-guard.sh by the
// script the pg-call-go PR carries: each shape run once with callCommands' merge command and once with
// its other one, from a swarm project, with the hook's exit and stderr.
const callCorpus = "testdata/call.json"

// callCommands are the commands the recording puts in each call, by its says field: the merge rule
// refuses the first and the cd rule the second, so either refusal shows the hook read the command.
var callCommands = map[string]string{"merge": "gh pr merge 1", "other": "cd x; ls"}

// callRecord is one run of the hook in callCorpus.
type callRecord struct {
	Shape  string `json:"shape"`
	Says   string `json:"says"`
	Input  string `json:"input"` // the call's stdin, one character a byte
	Exit   int    `json:"exit"`
	Stderr string `json:"stderr"`
}

// callFailed is the hook's line for a read that raised, which names the class.
var callFailed = regexp.MustCompile(`^merge-guard: the check failed \((\w+)\), so a call that says merge is refused\n$`)

// callHookDir is the folder a test's getwd gives.
const callHookDir = "/the/hook/folder"

func callGetwd() (string, error) { return callHookDir, nil }

// callMergeRecords is callCorpus's runs with the merge command, by shape.
func callMergeRecords(t *testing.T) map[string]callRecord {
	t.Helper()
	raw, err := os.ReadFile(callCorpus)
	if err != nil {
		t.Fatalf("cannot read %s: %v", callCorpus, err)
	}
	var records []callRecord
	if err := json.Unmarshal(raw, &records); err != nil {
		t.Fatalf("cannot parse %s: %v", callCorpus, err)
	}
	merge := map[string]callRecord{}
	for _, r := range records {
		if r.Says == "merge" {
			merge[r.Shape] = r
		}
	}
	if len(merge) == 0 {
		t.Fatalf("%s holds no run with the merge command", callCorpus)
	}
	return merge
}

// callClass is the class err names through PyClass, "" for none.
func callClass(err error) string {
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

// callObject is a decoded JSON object.
type callObject = map[string]any

// callShapes are the recorded shapes as Go values, the merge command in each, as the wiring's
// guardInput decodes them. The shapes a decode alone decides (callDecodeShapes) are guardInput's.
func callShapes() map[string]any {
	m := callCommands["merge"]
	tool := callObject{"command": m}
	return map[string]any{
		"a command":                      callObject{"tool_name": "Bash", "tool_input": tool},
		"a Monitor call":                 callObject{"tool_name": "Monitor", "tool_input": tool},
		"tool_input null":                callObject{"tool_input": nil, "command": m},
		"tool_input false":               callObject{"tool_input": false, "command": m},
		"tool_input 0":                   callObject{"tool_input": int64(0), "command": m},
		"tool_input -0.0":                callObject{"tool_input": math.Copysign(0, -1), "command": m},
		`tool_input ""`:                  callObject{"tool_input": "", "command": m},
		"tool_input []":                  callObject{"tool_input": []any{}, "command": m},
		"tool_input {}":                  callObject{"tool_input": callObject{}, "command": m},
		"tool_input true":                callObject{"tool_input": true, "command": m},
		"tool_input 1":                   callObject{"tool_input": int64(1), "command": m},
		"tool_input NaN":                 callObject{"tool_input": math.NaN(), "command": m},
		"tool_input a non-empty list":    callObject{"tool_input": []any{tool}},
		"tool_input a string":            callObject{"tool_input": m},
		"a list at the top":              []any{callObject{"tool_input": tool}},
		"a string at the top":            m,
		`cwd ""`:                         callObject{"tool_input": tool, "cwd": ""},
		"cwd []":                         callObject{"tool_input": tool, "cwd": []any{}},
		"cwd a number":                   callObject{"tool_input": tool, "cwd": int64(5)},
		"cwd a list":                     callObject{"tool_input": tool, "cwd": []any{"/"}},
		"cwd with a NUL":                 callObject{"tool_input": tool, "cwd": "/x\x00y"},
		"a command that is not a string": callObject{"tool_input": callObject{"command": []any{m}}},
		"NaN":                            callObject{"tool_input": tool, "n": math.NaN()},
	}
}

// callDecodeShapes are the recorded shapes whose reading the decode decides: guardInput's test reads
// them from their bytes.
var callDecodeShapes = map[string]bool{
	"bad JSON": true, "bytes that are not UTF-8": true, "a repeated key": true, "a repeated key in tool_input": true,
}

// If ReadCall read a non-empty list tool_input as {}, a call that says merge would pass where the
// hook refuses it with AttributeError: the "tool_input a non-empty list" case goes red. Each shape's
// class is the one the hook's check-failed line names, and a read with none must find the command
// exactly where the hook's merge rule refused it.
func TestReadCallGivesTheHooksClass(t *testing.T) {
	records, shapes := callMergeRecords(t), callShapes()
	for shape := range records {
		if _, ok := shapes[shape]; !ok && !callDecodeShapes[shape] {
			t.Errorf("%s records %q, which callShapes lacks", callCorpus, shape)
		}
	}
	for shape, value := range shapes {
		r, ok := records[shape]
		if !ok {
			t.Errorf("%s does not record %q", callCorpus, shape)
			continue
		}
		want := ""
		if m := callFailed.FindStringSubmatch(r.Stderr); m != nil {
			want = m[1]
		}
		read, err := ReadCall(value, callGetwd)
		if got := callClass(err); got != want {
			t.Errorf("%s: ReadCall gave the class %q, the hook %q (exit %d, stderr %q)", shape, got, want, r.Exit, r.Stderr)
			continue
		}
		refused := strings.HasPrefix(r.Stderr, "merge-guard: blocked (")
		if found := read.IsCode && read.Code == callCommands["merge"]; want == "" && found != refused {
			t.Errorf("%s: ReadCall found the command %v (%+v), but the hook's merge rule refused it %v", shape, found, read, refused)
		}
	}
}

// A falsy cwd is the folder the hook runs in, from getwd; when getwd fails, the read raises
// FileNotFoundError, as os.getcwd does once that folder is gone. A cwd that is a string is kept as
// given, and getwd is not asked.
func TestReadCallCwd(t *testing.T) {
	tool := callObject{"command": "ls"}
	gone := func() (string, error) { return "", errors.New("getwd: no such file or directory") }
	_, err := ReadCall(callObject{"tool_input": tool}, gone)
	if got := callClass(err); got != CallFileNotFoundError {
		t.Errorf("no cwd and a getwd that fails gave the class %q, want %q", got, CallFileNotFoundError)
	}
	for _, c := range []struct {
		cwd  any
		want string
	}{{nil, callHookDir}, {false, callHookDir}, {int64(0), callHookDir}, {callObject{}, callHookDir}, {"rel/dir", "rel/dir"}} {
		read, err := ReadCall(callObject{"tool_input": tool, "cwd": c.cwd}, callGetwd)
		if err != nil || read.Cwd != c.want || read.Code != "ls" || !read.IsCode {
			t.Errorf("cwd %#v gave %+v and %v, want the cwd %q and the command ls", c.cwd, read, err, c.want)
		}
	}
	if _, err := ReadCall(callObject{"tool_input": tool, "cwd": "/a/b"}, gone); err != nil {
		t.Errorf("a cwd that is a string asked getwd: %v", err)
	}
}

// callTestBig stands for a value of a type ReadCall does not name, such as pyjson's int past int64:
// it reads as true and as no object or string, as a Python int that is no 0 does.
type callTestBig string

// A value of a type ReadCall does not name is true: as tool_input it is AttributeError, as cwd
// TypeError, and as the command it is kept as no string.
func TestReadCallOtherTypes(t *testing.T) {
	big := callTestBig("99999999999999999999")
	for _, c := range []struct {
		call any
		want string
	}{
		{callObject{"tool_input": big}, CallAttributeError},
		{callObject{"tool_input": callObject{"command": "ls"}, "cwd": big}, CallTypeError},
		{big, CallAttributeError},
		{nil, CallAttributeError},
	} {
		if _, err := ReadCall(c.call, callGetwd); callClass(err) != c.want {
			t.Errorf("ReadCall(%#v) gave %v, want the class %q", c.call, err, c.want)
		}
	}
	read, err := ReadCall(callObject{"tool_input": callObject{"command": big}}, callGetwd)
	if err != nil || read.IsCode || read.Code != "" {
		t.Errorf("a command of another type gave %+v and %v, want no string and no error", read, err)
	}
}
