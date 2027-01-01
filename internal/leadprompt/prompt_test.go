package leadprompt

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// promptDir holds one folder per case and expected.tsv, which record.sh wrote from the bash: one row a
// case, <case> TAB <stdout> TAB <calls> TAB <files>, the last three Go-quoted without their quotes.
// The bash's answers were recorded before the port by record.sh, since deleted. Its text and header are at
// git show v0.49.1:internal/leadprompt/testdata/record.sh
const promptDir = "testdata"

// promptCases are the cases expected.tsv must hold, so a re-recording that drops one fails.
var promptCases = []string{
	"permission", "waiting", "manual-builder", "manual-other", "login-plain", "login-bedrock-ready",
	"login-bedrock-notready", "login-bedrock-other", "api-wait", "sleep-new", "sleep-resumed", "sleep-again",
	"sent-enter", "read-fail", "clear-recheck", "deadline-first", "deadline-reads", "mark-dropped",
	"busy-unread", "carry", "kinds-fail", "rows-empty", "agents-fail", "upgrade", "rows-fail", "ps-fail",
	"reads-fail",
}

// promptRow is one recorded case.
type promptRow struct {
	name, stdout, calls, files string
}

func promptLoad(t *testing.T) []promptRow {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(promptDir, "expected.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []promptRow
	for _, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		f := strings.Split(l, "\t")
		if len(f) != 4 {
			t.Fatalf("expected.tsv row %q has %d fields, want 4", l, len(f))
		}
		for i := 1; i < 4; i++ {
			v, err := strconv.Unquote(`"` + f[i] + `"`)
			if err != nil {
				t.Fatalf("expected.tsv row %q field %d: %v", l, i, err)
			}
			f[i] = v
		}
		rows = append(rows, promptRow{name: f[0], stdout: f[1], calls: f[2], files: f[3]})
	}
	return rows
}

// promptFake answers the reads from the case's stub file, as record.sh's stubs do, and logs each call
// in the stubs' words.
type promptFake struct {
	root  string
	stub  []string
	calls []string
}

func promptNewFake(t *testing.T, name string) *promptFake {
	t.Helper()
	root := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(root, os.DirFS(filepath.Join(promptDir, name))); err != nil {
		t.Fatal(err)
	}
	// git ignores every .swarm folder, so a case keeps its own as swarm/, as record.sh reads it too.
	if err := os.Rename(filepath.Join(root, "swarm"), filepath.Join(root, ".swarm")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".swarm", "lead"), 0o755); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "stub"))
	if err != nil {
		t.Fatal(err)
	}
	return &promptFake{root: root, stub: strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")}
}

func (f *promptFake) log(s string) { f.calls = append(f.calls, s) }

func (f *promptFake) rel(p string) string { return strings.TrimPrefix(p, f.root+"/") }

// rest is the text after `<key> ` on stub's first <key> line, as record.sh's stub_rest gives it.
func (f *promptFake) rest(key string) string {
	for _, l := range f.stub {
		if k, v, _ := strings.Cut(l, " "); k == key {
			return v
		}
	}
	return ""
}

// value is the text after `<key> <arg> ` on stub's first such line, as record.sh's stub_value gives it.
func (f *promptFake) value(key, arg string) string {
	for _, l := range f.stub {
		s := strings.SplitN(l, " ", 3)
		if len(s) >= 2 && s[0] == key && s[1] == arg {
			if len(s) == 3 {
				return s[2]
			}
			return ""
		}
	}
	return ""
}

func (f *promptFake) has(key string) bool {
	for _, l := range f.stub {
		if k, _, _ := strings.Cut(l, " "); k == key {
			return true
		}
	}
	return false
}

// session is manual_mark's awk over agents.tsv: field 7 of the newest line whose field 3 is name.
func (f *promptFake) session(name string) string {
	b, _ := os.ReadFile(filepath.Join(f.root, ".swarm", "agents.tsv"))
	s := ""
	for _, l := range strings.Split(string(b), "\n") {
		if c := strings.Split(l, "\t"); len(c) >= 3 && c[2] == name {
			s = ""
			if len(c) >= 7 {
				s = c[6]
			}
		}
	}
	return s
}

func (f *promptFake) deps() Deps {
	now, _ := strconv.ParseInt(f.rest("now"), 10, 64)
	minutes := int64(60)
	if m := f.rest("minutes"); m != "" {
		minutes, _ = strconv.ParseInt(m, 10, 64)
	}
	backlog := f.rest("backlog")
	if backlog == "" {
		backlog = "conduct-backlog-x"
	}
	lead := filepath.Join(f.root, ".swarm", "lead")
	token := ""
	if f.has("bedrock") {
		token = "Bedrock"
	}
	d := Deps{
		Store: store.Files{}, LeadStuck: filepath.Join(lead, "stuck"), LeadSeen: filepath.Join(lead, "seen"),
		Manual: filepath.Join(lead, "manual"), ReadsDir: filepath.Join(lead, "reads"), AgentsOK: !f.has("agents-fail"),
		Upgrading: f.has("upgrade"), Token: token, Backlog: backlog, Now: now, QuestionMinutes: minutes,
		Rows: func() ([]string, error) {
			f.log("rows")
			if f.has("rows-fail") {
				return nil, errors.New("rows failed")
			}
			var rows []string
			for _, l := range f.stub {
				if s := strings.Fields(l); len(s) == 4 && s[0] == "row" {
					rows = append(rows, s[1]+"\t"+s[2]+"\t"+s[3])
				}
			}
			return rows, nil
		},
		PollPS: func() bool { f.log("ps"); return !f.has("ps-fail") },
		Busy: func(name string, backlog bool) bool {
			flag := ""
			if backlog {
				flag = "1"
			}
			f.log("busy " + name + " " + flag)
			return f.value("busy", name) != ""
		},
		Waiting: func(name string) bool { f.log("wait " + name); return f.value("wait", name) != "" },
		ReadPane: func(pane string) (string, error) {
			f.log("read " + pane)
			if f.value("read-fail", pane) != "" {
				return "", errors.New("read failed")
			}
			return f.value("read", pane) + "\n", nil
		},
		Classify: func(files []string) []string {
			var rels, kinds []string
			for _, p := range files {
				rels = append(rels, f.rel(p))
			}
			f.log("kinds " + strings.Join(rels, " "))
			if f.has("kinds-fail") {
				return nil
			}
			for _, p := range files {
				b, _ := os.ReadFile(p)
				k := f.value("kind", strings.TrimRight(string(b), "\n"))
				if k == "" {
					k = "-"
				}
				kinds = append(kinds, k)
			}
			return kinds
		},
		ManualSlug: func(name string) (string, bool) {
			f.log("slug " + name)
			if f.value("builder", name) == "" {
				return "", false
			}
			return f.value("slug", name), true
		},
		SessionID: f.session,
		NoAgentExit: func(slug string) string {
			f.log("exit " + slug)
			return "swarm.sh restart " + slug + ", or swarm.sh hold " + slug + " <reason>"
		},
		SleepExit: func(s SleepStop) (bool, string) {
			isNew := "0"
			if s.New {
				isNew = "1"
			}
			f.log("sleep-exit " + strings.Join([]string{s.Name, s.Stop, f.rel(s.ReadFile), s.Pane, isNew, s.LastKind, s.Kind}, " "))
			if v := f.value("sleep-new", s.Name); v != "" {
				isNew = v
			}
			return isNew == "1", "none, wait --lead resumed it (swarm.sh tell " + s.Name + " resume <file>)"
		},
	}
	if f.has("deadline") {
		d.PastDeadline = func() bool { return true }
	}
	return d
}

// files is every file under .swarm/lead, sorted by path, each as `== <path>` on a line and then its
// text, as record.sh's files gives them.
func (f *promptFake) files(t *testing.T) string {
	t.Helper()
	lead := filepath.Join(f.root, ".swarm", "lead")
	var paths []string
	err := filepath.WalkDir(lead, func(p string, e fs.DirEntry, err error) error {
		if err == nil && e.Type().IsRegular() {
			paths = append(paths, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(paths)
	var b strings.Builder
	for _, p := range paths {
		text, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		b.WriteString("== " + strings.TrimPrefix(p, lead+"/") + "\n" + string(text))
	}
	return b.String()
}

// TestPromptMatchesBash goes red if the prompt: lines, the calls made or the files left under
// .swarm/lead differ from what prompt_lines did over the same case: a permission prompt; one waiting
// two and a half periods, which must say two (a status change alone is the same stop, so its first-
// found time stays); a prompt over the manual footer for a ready builder (manual, marked with its
// session) and for another agent; a login without Bedrock, and with it for a ready story's builder, a
// builder whose story is not ready and an agent that is no builder; an API error a running wait hides,
// keeping its old key; a sleep and an outage stop new, resumed and stopped again; a pane resend_pass
// sent Enter in or read this poll; a failed read; a clear pane inside STUCK_RECHECK and one past it;
// the deadline past with and without the poll's own first read; a mark dropped by a clear read and kept
// by a footer or no read; an agent left unread (busy, carried, unclassified) keeping its seen line; and
// each failure that falls back to LEAD_SEEN's prompt: lines. The exit for a builder whose story is not
// ready is LoginExit's own, which names no /login and holds for Foundry too.
func TestPromptMatchesBash(t *testing.T) {
	rows := promptLoad(t)
	var names []string
	for _, r := range rows {
		names = append(names, r.name)
		t.Run(r.name, func(t *testing.T) {
			f := promptNewFake(t, r.name)
			var got strings.Builder
			for _, l := range Lines(f.deps()) {
				got.WriteString(l + "\n")
			}
			if got.String() != r.stdout {
				t.Errorf("Lines printed\n%q\nwant the bash's\n%q", got.String(), r.stdout)
			}
			slices.Sort(f.calls)
			if calls := strings.Join(f.calls, "\n"); calls != r.calls {
				t.Errorf("Lines called\n%q\nwant the bash's\n%q", calls, r.calls)
			}
			if files := f.files(t); files != r.files {
				t.Errorf("Lines left under .swarm/lead\n%q\nwant the bash's\n%q", files, r.files)
			}
		})
	}
	for _, want := range promptCases {
		if !slices.Contains(names, want) {
			t.Errorf("expected.tsv has no case %q", want)
		}
	}
}

// TestPromptTabFields goes red if a record's fields are read other than as bash's tab-split read reads
// them: leading and trailing tabs dropped, a run of tabs one break, the last field taking the rest.
func TestPromptTabFields(t *testing.T) {
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"k\tprompt\t100\t50", []string{"k", "prompt", "100", "50"}},
		{"k\tprompt\t100\t", []string{"k", "prompt", "100", ""}},
		{"k\t\t100\t50", []string{"k", "100", "50", ""}},
		{"\t\t\t", []string{"", "", "", ""}},
		{"a\tb\tc\td\te", []string{"a", "b", "c", "d\te"}},
	} {
		if got := promptTabFields(c.in, 4); !slices.Equal(got, c.want) {
			t.Errorf("promptTabFields(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
