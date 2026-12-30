package codexreview

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// outputTestDir holds codex output logs and bash.tsv, what bin/swarm.sh's codex_limit, codex_unreachable,
// the asked read (grep -m 1 -E CODEX_ASK_RE | cut -c 1-200) and codex_findings printed for each, run
// over these files by bash 3.2 with the functions and regexes taken from bin/swarm.sh as they stood.
// A "-" there is no output (no limit, no count, no asked line); missing.log is a log that does not exist.
const outputTestDir = "testdata/output/"

// outputTestRow is one bash.tsv row.
type outputTestRow struct {
	name, limit, unreachable, findings, asked string
}

// outputTestRows reads bash.tsv's rows, past its header.
func outputTestRows(t *testing.T) []outputTestRow {
	t.Helper()
	b, err := os.ReadFile(outputTestDir + "bash.tsv")
	if err != nil {
		t.Fatal(err)
	}
	var rows []outputTestRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		if strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) != 5 {
			t.Fatalf("bash.tsv row %q has %d fields, want 5", l, len(f))
		}
		rows = append(rows, outputTestRow{f[0], f[1], f[2], f[3], f[4]})
	}
	return rows
}

// outputTestDash is what Limit, Asked and Findings give, written as bash.tsv writes it.
func outputTestDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func TestOutputMatchesBash(t *testing.T) {
	rows := outputTestRows(t)
	if len(rows) < 14 {
		t.Fatalf("bash.tsv has %d rows, want each of the 14 recorded logs", len(rows))
	}
	for _, r := range rows {
		log := outputTestDir + r.name + ".log"
		t.Run(r.name+"/limit", func(t *testing.T) {
			if got := outputTestDash(Limit(store.Files{}, log)); got != r.limit {
				t.Errorf("Limit = %q, bash printed %q", got, r.limit)
			}
		})
		t.Run(r.name+"/unreachable", func(t *testing.T) {
			got := "no"
			if Unreachable(store.Files{}, log) {
				got = "yes"
			}
			if got != r.unreachable {
				t.Errorf("Unreachable = %s, bash said %s", got, r.unreachable)
			}
		})
		t.Run(r.name+"/asked", func(t *testing.T) {
			if got := outputTestDash(Asked(store.Files{}, log)); got != r.asked {
				t.Errorf("Asked = %q, bash printed %q", got, r.asked)
			}
		})
		t.Run(r.name+"/findings", func(t *testing.T) {
			n, ok := Findings(store.Files{}, log)
			got := "-"
			if ok {
				got = strconv.Itoa(n)
			}
			if got != r.findings {
				t.Errorf("Findings = %s, bash printed %s", got, r.findings)
			}
		})
	}
}

// TestOutputRecordedKinds pins what the recorded logs stand for, so a re-recording that changed them
// cannot pass unseen.
func TestOutputRecordedKinds(t *testing.T) {
	want := map[string]string{
		"usage-curly": "usage", "usage-straight": "usage", "rate-foundry": "rate", "rate-429": "rate",
		"retry-500": "-", "limit-quoted": "-", "reconnect-three-blank": "unreachable", "reconnect-two-other": "-",
		"reconnect-broken-run": "-", "stream": "unreachable", "missing": "-",
	}
	findings := map[string]string{"findings-two": "3", "findings-near": "0", "missing": "-"}
	for _, r := range outputTestRows(t) {
		if w, ok := want[r.name]; ok && r.limit != w {
			t.Errorf("bash.tsv's %s limit is %q, want %q", r.name, r.limit, w)
		}
		if w, ok := findings[r.name]; ok && r.findings != w {
			t.Errorf("bash.tsv's %s findings is %q, want %q", r.name, r.findings, w)
		}
	}
	if _, err := os.Stat(outputTestDir + "missing.log"); !os.IsNotExist(err) {
		t.Errorf("missing.log must not exist: %v", err)
	}
	if got := Asked(store.Files{}, outputTestDir+"approval-300.log"); len(got) != outputAskedBytes {
		t.Errorf("Asked on the 300-byte line is %d bytes, want %d", len(got), outputAskedBytes)
	}
}

func TestOutputWhy(t *testing.T) {
	for kind, want := range map[string]string{
		"usage": "usage limit", "rate": "rate limit", "unreachable": "unreachable", "timeout": "timeout", "": "",
	} {
		if got := Why(kind); got != want {
			t.Errorf("Why(%q) = %q, want %q", kind, got, want)
		}
	}
}
