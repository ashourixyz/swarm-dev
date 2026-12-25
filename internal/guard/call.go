package guard

import "strings"

// The classes of the exceptions main()'s read of the call raises past json.load, as the hook's
// `merge-guard: the check failed (<class>), so a call that says merge is refused` line names them.
const (
	CallAttributeError    = "AttributeError"    // a .get on a value that is no dict
	CallTypeError         = "TypeError"         // os.path.realpath of a cwd that is no str
	CallValueError        = "ValueError"        // a cwd with a NUL byte, which no system call takes
	CallFileNotFoundError = "FileNotFoundError" // os.getcwd when the folder the hook runs in is gone
)

// CallError is a failure to read the hook's call, named by the class of the exception the Python
// raises at that step, so the caller can name it in the check-failed line.
type CallError struct {
	Class  string // the exception's class, such as AttributeError
	Detail string // what was wrong, for a person
}

func (e *CallError) Error() string { return e.Class + ": " + e.Detail }

// PyClass is the class the hook's check-failed line names.
func (e *CallError) PyClass() string { return e.Class }

// CallRead is one hook call as main() reads it, before the project lookup.
type CallRead struct {
	Code   string // tool_input's command, when it is a string
	IsCode bool   // whether it is one: a call whose command is not a string passes after the project lookup
	Cwd    string // the call's cwd, or the folder the hook runs in when the call's is falsy; not yet physical
}

// ReadCall is main()'s read of call, the value json.load gives for the hook's stdin, in main()'s
// order. call holds nil, bool, string, int64, float64, []any and map[string]any, as the wiring's
// guardInput gives them; any other type (an int past int64) reads as true and as no object.
//
// call must be an object, else AttributeError. A falsy tool_input (null, false, 0, "", [], {}) reads
// as {}, and any other that is no object is AttributeError. The command is tool_input's "command",
// of any type: one that is no string is kept, with IsCode false, as main() passes it only after the
// project lookup. A falsy cwd is getwd's folder, whose failure is FileNotFoundError, as os.getcwd
// raises; a cwd that is no string is TypeError, as os.path.realpath raises, and one with a NUL byte
// is ValueError. main() reads tool_name nowhere, so a Monitor call reads as a Bash call does.
func ReadCall(call any, getwd func() (string, error)) (CallRead, error) {
	top, ok := call.(map[string]any)
	if !ok {
		return CallRead{}, &CallError{CallAttributeError, "the call is not an object"}
	}
	input := top["tool_input"]
	if callFalsy(input) {
		input = map[string]any{}
	}
	tool, ok := input.(map[string]any)
	if !ok {
		return CallRead{}, &CallError{CallAttributeError, "tool_input is not an object"}
	}
	cwd, err := callCwd(top["cwd"], getwd)
	if err != nil {
		return CallRead{}, err
	}
	code, isCode := tool["command"].(string)
	return CallRead{Code: code, IsCode: isCode, Cwd: cwd}, nil
}

// callCwd is the folder `call.get("cwd") or os.getcwd()` names, checked as os.path.realpath checks
// it.
func callCwd(v any, getwd func() (string, error)) (string, error) {
	if callFalsy(v) {
		dir, err := getwd()
		if err != nil {
			return "", &CallError{CallFileNotFoundError, "cannot read the folder the hook runs in: " + err.Error()}
		}
		return dir, nil
	}
	cwd, ok := v.(string)
	if !ok {
		return "", &CallError{CallTypeError, "the cwd is not a string"}
	}
	if strings.ContainsRune(cwd, 0) {
		return "", &CallError{CallValueError, "the cwd holds a NUL byte"}
	}
	return cwd, nil
}

// callFalsy reports whether Python reads v as false: None, False, a zero int or float (-0.0 too,
// NaN never), and an empty string, list or object. Any other type is true.
func callFalsy(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case bool:
		return !v
	case int64:
		return v == 0
	case float64:
		return v == 0
	case string:
		return v == ""
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}
	return false
}
