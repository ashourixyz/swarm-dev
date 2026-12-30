package events

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// caseDir holds one JSON file per case, and goldenDir what bash's append_event did on each: goldenRender's
// text of it, in <case>.txt. The bash, as it was at v0.49.1, wrote them once, under a date that answered
// fixedEpoch and the C locale. Nothing runs that bash now, so no flag rewrites them: a change to a
// line on purpose edits its golden file by hand.
const (
	caseDir   = "testdata"
	goldenDir = "testdata/golden"
)

// sampleFile is a redacted events.tsv. Its rows, each appended again with k=v, are the case sampleName.
const (
	sampleFile = "../../tests/fixtures/events/v0.29.1-sample.tsv"
	sampleName = "v0.29.1-sample"
)

// fixedEpoch is the one instant every line is written at, 2026-01-01T00:00:00Z.
const fixedEpoch = 1767225600

// sampleVersion is the plugin.json version the sample is written under.
const sampleVersion = `{"version": "0.32.0"}`

// The project a case starts from: .swarm a folder (the default), no .swarm, .swarm a regular file,
// or events.tsv a folder. The last two are writes that fail.
const (
	setupSwarmDir  = ""
	setupNoSwarm   = "no-swarm"
	setupSwarmFile = "swarm-file"
	setupLogDir    = "log-dir"
)

// swarmFileText is what .swarm holds when it is a regular file.
const swarmFileText = "not a folder\n"

// goldenCase is one file under caseDir.
type goldenCase struct {
	Comment  string          `json:"comment"`  // the check the case stands for
	Pane     *string         `json:"pane"`     // HERDR_PANE_ID; absent is unset
	Manifest json.RawMessage `json:"manifest"` // plugin.json's text, verbatim; absent is no plugin.json
	Project  string          `json:"project"`  // one of the setup constants
	Calls    []goldenCall    `json:"calls"`
}

// goldenCall is one Append call of a case.
type goldenCall struct {
	Args     []string        `json:"args"`     // Append's arguments: command, then target, outcome and fields
	Manifest json.RawMessage `json:"manifest"` // plugin.json's new text, written before this call; absent leaves it
}

// result is what one call did: its stderr and its exit status.
type result struct{ stderr, rc string }

// TestGolden makes each case's calls through the Go Appender in a temp project and compares each
// call's stderr and exit status, an Append error counting as 1, and the project's files after them,
// events.tsv's bytes among them, with what bash's append_event did, recorded under goldenDir. The
// cases are the files under caseDir and the sample's rows. If the Go changes a rule the bash had, the
// case for it goes red. It also goes red on a golden file whose case is gone.
func TestGolden(t *testing.T) {
	cases := goldenCases(t)
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			root, dir := t.TempDir(), setUp(t, c.Project)
			if len(c.Manifest) > 0 {
				writeManifest(t, root, string(c.Manifest))
			}
			got := goldenRender(t, goldenCalls(t, root, dir, c), dir)
			if want := string(readFile(t, filepath.Join(goldenDir, name+".txt"))); got != want {
				t.Errorf("%s\n%s", c.Comment, goldenDiff(got, want))
			}
		})
	}
	golden, err := filepath.Glob(filepath.Join(goldenDir, "*.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if len(golden) != len(cases) {
		t.Errorf("%d golden files in %s for %d cases", len(golden), goldenDir, len(cases))
	}
	rows := len(cases[sampleName].Calls)
	t.Logf("compared the Go Appender with bash's recorded append_event on %d cases: the %d case files in %s/ and the %d rows of %s",
		len(cases)-1+rows, len(cases)-1, caseDir, rows, sampleFile)
}

// goldenCases is every case by its golden file's name: the files under caseDir and the sample.
func goldenCases(t *testing.T) map[string]goldenCase {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(caseDir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatalf("no case files under %s", caseDir)
	}
	cases := map[string]goldenCase{sampleName: goldenSample(t)}
	for _, f := range files {
		var c goldenCase
		dec := json.NewDecoder(bytes.NewReader(readFile(t, f)))
		dec.DisallowUnknownFields() // a misspelt key would otherwise drop its setting and still pass
		if err := dec.Decode(&c); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if c.Comment == "" || len(c.Calls) == 0 {
			t.Fatalf("%s: a case needs a comment and at least one call", f)
		}
		cases[strings.TrimSuffix(filepath.Base(f), ".json")] = c
	}
	return cases
}

// goldenSample is one call per row of sampleFile: the row's command, target and outcome, and k=v.
func goldenSample(t *testing.T) goldenCase {
	t.Helper()
	pane := "w:me"
	c := goldenCase{Comment: "the sample's rows, each with k=v", Pane: &pane, Manifest: json.RawMessage(sampleVersion)}
	for i, line := range strings.Split(strings.TrimSuffix(string(readFile(t, sampleFile)), "\n"), "\n") {
		cols := strings.Split(line, "\t")
		if len(cols) != 5 {
			t.Fatalf("%s row %d has %d columns, not 5", sampleFile, i+1, len(cols))
		}
		c.Calls = append(c.Calls, goldenCall{Args: []string{cols[1], cols[2], cols[4], "k=v"}})
	}
	return c
}

var (
	sampleTime   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$`)
	sampleURL    = regexp.MustCompile(`[A-Za-z]+://\S*`)
	sampleOwnURL = regexp.MustCompile(`^https://github\.com/o/r(/|$)`)
	// samplePrivate is a path under a user's home, or a real herdr pane id. A stand-in pane is wa:pa.
	samplePrivate = regexp.MustCompile(`/Users/\S*|(^|[^\w-])w[0-9A-Z]*:(p[0-9A-Z]+|me|0)([^\w-]|$)`)
)

// The sample's size: v0.29.1's cut has sampleTails outcomes that hold =, and a reader's test reads it all.
const (
	sampleMaxRows = 400
	sampleTails   = 37
)

// sampleFaults gives a line for each way text is no redacted sample of events.tsv.
func sampleFaults(text string) []string {
	var faults []string
	rows := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	tails := 0
	for i, row := range rows {
		cols := strings.Split(row, "\t")
		if !sampleTime.MatchString(cols[0]) {
			faults = append(faults, fmt.Sprintf("row %d's time %q is not ISO Z", i+1, cols[0]))
		}
		if strings.Contains(cols[len(cols)-1], "=") {
			tails++
		}
		if m := samplePrivate.FindString(row); m != "" {
			faults = append(faults, fmt.Sprintf("row %d holds %q", i+1, m))
		}
		for _, url := range sampleURL.FindAllString(row, -1) {
			if !sampleOwnURL.MatchString(url) {
				faults = append(faults, fmt.Sprintf("row %d holds %q, a URL outside github.com/o/r", i+1, url))
			}
		}
	}
	if len(rows) > sampleMaxRows {
		faults = append(faults, fmt.Sprintf("%d rows, over %d", len(rows), sampleMaxRows))
	}
	if tails != sampleTails {
		faults = append(faults, fmt.Sprintf("%d outcomes hold =, not %d", tails, sampleTails))
	}
	return faults
}

// If the sample gains a row that names a real person's path, pane or repo, a time readers cannot parse,
// or loses the outcomes with a tail, this goes red. Each fault is planted in a copy too,
// in place of the first row.
func TestSampleIsRedacted(t *testing.T) {
	first, rest, _ := strings.Cut(string(readFile(t, sampleFile)), "\n")
	const row = "2026-10-01T00:00:00Z\tstory\tzza\twa:pa\tok"
	for _, c := range []struct{ name, planted, want string }{
		{"as it is", first + "\n", ""},
		{"a sound row", row + " https://github.com/o/r/pull/1\n", ""},
		{"a time that is not ISO Z", "2026-10-01 00:00:00\tstory\tzza\twa:pa\tok\n", `time "2026-10-01 00:00:00" is not ISO Z`},
		{"one more outcome with =", row + " k=v\n", "38 outcomes hold =, not 37"},
		{"a /Users path", row + " /Users/someone/x.log\n", `"/Users/someone/x.log"`},
		{"a real pane id", "2026-10-01T00:00:00Z\tstory\tzza\tw3E:p2\tok\n", "w3E:p2"},
		{"the lead's pane id", row + " w:me\n", "w:me"},
		{"a URL of another repo", row + " https://github.com/acme/widgets/pull/42\n", `"https://github.com/acme/widgets/pull/42", a URL`},
		{"over 400 rows", row + "\n" + row + "\n", "401 rows, over 400"},
	} {
		got := sampleFaults(c.planted + rest)
		if c.want == "" && len(got) != 0 || c.want != "" && (len(got) != 1 || !strings.Contains(got[0], c.want)) {
			t.Errorf("%s, %s: got faults %q, want one with %q", sampleFile, c.name, got, c.want)
		}
	}
}

// goldenCalls makes the case's calls on one Appender, as one process, with the case's pane.
func goldenCalls(t *testing.T, root, project string, c goldenCase) []result {
	setPane(t, c.Pane)
	var stderr bytes.Buffer
	a := New(store.Files{}, project, root, &stderr)
	res := make([]result, len(c.Calls))
	for i, call := range c.Calls {
		if len(call.Manifest) > 0 {
			writeManifest(t, root, string(call.Manifest))
		}
		stderr.Reset()
		err := a.Append(time.Unix(fixedEpoch, 0), call.Args[0], arg(call.Args, 1), arg(call.Args, 2), tail(call.Args, 3)...)
		res[i] = result{stderr.String(), exitStatus(err)}
	}
	return res
}

// setUp is a fresh project in the state setup names.
func setUp(t *testing.T, setup string) string {
	t.Helper()
	dir := t.TempDir()
	swarm := filepath.Join(dir, ".swarm")
	switch setup {
	case setupSwarmDir:
		mkdir(t, swarm)
	case setupNoSwarm:
	case setupSwarmFile:
		writeFile(t, swarm, []byte(swarmFileText))
	case setupLogDir:
		mkdir(t, filepath.Join(dir, LogFile))
	default:
		t.Fatalf("unknown project %q", setup)
	}
	return dir
}

// goldenRender is a golden file's text: a line for each call's exit status and stderr, then every path under
// dir, d and the path for a folder, f and the path for a file and its lines quoted under it.
func goldenRender(t *testing.T, res []result, dir string) string {
	t.Helper()
	var b strings.Builder
	for i, r := range res {
		fmt.Fprintf(&b, "call %d: exit %s, stderr %q\n", i, r.rc, r.stderr)
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			b.WriteString("d " + rel + "\n")
			return nil
		}
		b.WriteString("f " + rel + "\n")
		for line := range strings.Lines(string(readFile(t, p))) {
			fmt.Fprintf(&b, "  %q\n", line)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// goldenDiff names the first line where got and want differ, with both lines.
func goldenDiff(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	i := 0
	for i < len(g) && i < len(w) && g[i] == w[i] {
		i++
	}
	return fmt.Sprintf("line %d\n got  %s\n want %s", i+1, arg(g, i), arg(w, i))
}

// setPane sets paneVar to *pane, or unsets it when pane is nil, and unsets forbidVar.
func setPane(t *testing.T, pane *string) {
	t.Helper()
	t.Setenv(forbidVar, "") // t.Setenv restores both after the test
	if err := os.Unsetenv(forbidVar); err != nil {
		t.Fatal(err)
	}
	if pane != nil {
		t.Setenv(paneVar, *pane)
		return
	}
	t.Setenv(paneVar, "")
	if err := os.Unsetenv(paneVar); err != nil {
		t.Fatal(err)
	}
}

// exitStatus is an Append's error as bash's exit status: 1 for an error, else 0.
func exitStatus(err error) string {
	if err != nil {
		return "1"
	}
	return "0"
}

// arg is args[i], or empty when the call has no such argument, as bash's ${i:-} reads it.
func arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// tail is args from i on, or none.
func tail(args []string, i int) []string {
	if i < len(args) {
		return args[i:]
	}
	return nil
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}
