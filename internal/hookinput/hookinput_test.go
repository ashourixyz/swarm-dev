package hookinput

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// casesFile holds the cases, each with what every hook's shell held after its read. It was
// recorded once, before the hooks lose their python3, by running each hook's own lines (its
// `input="$(cat)"`, its python3 snippet and its read) under the bash and python3 it names, in a
// UTF-8 locale, with the case's input on stdin.
const casesFile = "testdata/cases.json"

// leadStop is what lead-stop.sh holds after `{ read -r active; read -r cwd; }`, or Exit when its
// python3 failed and the hook exited 0.
type leadStop struct {
	Exit   bool   `json:"exit"`
	Active string `json:"active"`
	Cwd    string `json:"cwd"`
}

// agentState is what agent-state.sh holds after its reads (seq, the time, aside), or Exit when
// its python3 failed and the hook exited 0.
type agentState struct {
	Exit   bool   `json:"exit"`
	ID     string `json:"id"`
	Event  string `json:"event"`
	Source string `json:"source"`
	Reason string `json:"reason"`
}

// reminder is the cwd user-caught-reminder.sh's command substitution left, empty when its
// python3 failed.
type reminder struct {
	Cwd string `json:"cwd"`
}

type hookCase struct {
	Name       string     `json:"name"`
	Input      *string    `json:"input"`
	InputHex   string     `json:"input_hex"`
	Repeat     [][3]any   `json:"repeat"`
	LeadStop   leadStop   `json:"lead_stop"`
	AgentState agentState `json:"agent_state"`
	Reminder   reminder   `json:"reminder"`
}

// input builds the case's stdin: its text, or its bytes in hex when they are not UTF-8, with each
// repeat's marker replaced by its unit that many times (a deep nesting, a long int).
func (c hookCase) input(t *testing.T) []byte {
	t.Helper()
	var data []byte
	if c.Input != nil {
		data = []byte(*c.Input)
	} else {
		var err error
		if data, err = hex.DecodeString(c.InputHex); err != nil {
			t.Fatalf("%s: input_hex: %v", c.Name, err)
		}
	}
	for _, r := range c.Repeat {
		marker, unit, count := r[0].(string), r[1].(string), int(r[2].(float64))
		data = []byte(strings.ReplaceAll(string(data), marker, strings.Repeat(unit, count)))
	}
	return data
}

// Each hook's read, as its Go caller will make it from Fields.

func readLeadStop(v Values) leadStop {
	if v.Fails(KeyCwd) {
		return leadStop{Exit: true}
	}
	active := ""
	if v.StopHookActive {
		active = "1"
	}
	return leadStop{Active: active, Cwd: ShellRead(v.Cwd)}
}

func readAgentState(v Values) agentState {
	if v.Fails(KeySessionID, KeyHookEventName, KeySource, KeyReason) {
		return agentState{Exit: true}
	}
	return agentState{ID: ShellRead(v.SessionID), Event: ShellRead(v.HookEventName),
		Source: ShellRead(v.Source), Reason: ShellRead(v.Reason)}
}

func readReminder(v Values) reminder {
	if v.Fails(KeyCwd) {
		return reminder{}
	}
	return reminder{Cwd: v.Cwd}
}

// TestFieldsAsTheHooksRead goes red when Fields or ShellRead gives any hook a value its bash and
// python3 did not hold: an LF value kept, stop_hook_active set for anything but true, a trim of
// more than spaces and tabs, the reminder's cwd trimmed, a lone surrogate printed.
func TestFieldsAsTheHooksRead(t *testing.T) {
	raw, err := os.ReadFile(casesFile)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Cases []hookCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Cases) == 0 {
		t.Fatalf("%s has no cases", casesFile)
	}
	for _, c := range doc.Cases {
		t.Run(c.Name, func(t *testing.T) {
			v := Fields(c.input(t))
			if got := readLeadStop(v); got != c.LeadStop {
				t.Errorf("lead-stop: got %#v, want %#v", got, c.LeadStop)
			}
			if got := readAgentState(v); got != c.AgentState {
				t.Errorf("agent-state: got %#v, want %#v", got, c.AgentState)
			}
			if got := readReminder(v); got != c.Reminder {
				t.Errorf("reminder: got %#v, want %#v", got, c.Reminder)
			}
		})
	}
}
