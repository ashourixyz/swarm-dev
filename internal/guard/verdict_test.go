package guard

import (
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// verdictRecord is testdata/verdict.json, recorded from the hook's Python by the script its PR carries.
type verdictRecord struct {
	Blocked []struct {
		Form    string `json:"form"`
		Message string `json:"message"`
	} `json:"blocked"`
	Unsafe    []verdictUnsafeCase `json:"unsafe"`
	CdRewrite []struct {
		Code    string `json:"code"`
		Rewrite string `json:"rewrite"` // "" for the Python's None
	} `json:"cd_rewrite"`
	Classes []pytextCase `json:"classes"`
}

// verdictUnsafeCase is one Unsafe the Python raised: each form of each of its raise statements, the
// cd's with and without its rewrite. A kill rule's form and the story-branch form record what their rule
// was given, and found is the fix the swarm binary gave for it.
type verdictUnsafeCase struct {
	Form    string   `json:"form"`
	Found   string   `json:"found"`
	Message string   `json:"message"`
	Kill    []string `json:"kill"`   // the words _kill-check judged
	Agent   bool     `json:"agent"`  // in an agent's session
	Merge   []string `json:"merge"`  // the git words _stack-allow check judged
	Branch  string   `json:"branch"` // the branch that git runs on
}

// verdictLoad reads testdata/verdict.json.
func verdictLoad(t *testing.T) verdictRecord {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "verdict.json"))
	if err != nil {
		t.Fatal(err)
	}
	var r verdictRecord
	if err := json.Unmarshal(data, &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Blocked) == 0 || len(r.Unsafe) == 0 || len(r.CdRewrite) == 0 || len(r.Classes) == 0 {
		t.Fatal("testdata/verdict.json lacks a section")
	}
	return r
}

// If Blocked's message drifts from the Python's MESSAGE by a byte, or its kind is not merge-blocked,
// a form goes red.
func TestVerdictBlocked(t *testing.T) {
	for _, c := range verdictLoad(t).Blocked {
		b := NewBlocked(c.Form)
		if b.Error() != c.Message || b.Form() != c.Form || b.Kind() != "merge-blocked" {
			t.Errorf("NewBlocked(%q) = %q (form %q, kind %q), want the Python's %q (merge-blocked)",
				c.Form, b.Error(), b.Form(), b.Kind(), c.Message)
		}
	}
}

// If a fix in the table drifts from the Python's raise, or the message loses its form, its closing
// period or its rewrite line, that form goes red.
func TestVerdictUnsafeMessages(t *testing.T) {
	for _, c := range verdictLoad(t).Unsafe {
		var u *Unsafe
		err := NewUnsafe(c.Form, c.Found)
		if !errors.As(err, &u) {
			t.Errorf("NewUnsafe(%q, %q) = %v, want an Unsafe", c.Form, c.Found, err)
			continue
		}
		if u.Error() != c.Message || u.Form() != c.Form || u.Kind() != "guard-blocked" {
			t.Errorf("NewUnsafe(%q, %q) = %q (form %q, kind %q), want the Python's %q (guard-blocked)",
				c.Form, c.Found, u.Error(), u.Form(), u.Kind(), c.Message)
		}
	}
}

// If the table gains a form no raise of the Python's names, or lacks one that one names, this goes red.
func TestVerdictTableIsThePythons(t *testing.T) {
	var python, table []string
	for _, c := range verdictLoad(t).Unsafe {
		if !slices.Contains(python, c.Form) {
			python = append(python, c.Form)
		}
	}
	for form := range verdictForms {
		table = append(table, form)
	}
	slices.Sort(python)
	slices.Sort(table)
	if !slices.Equal(table, python) {
		t.Errorf("the table's forms are %q, want the Python's %q", table, python)
	}
}

// If an Unsafe for stop.go's two forms or the story-branch form loses the fix its rule raised it with,
// or the table holds a copy of that fix, or stop.go's constants stop naming the forms, a form goes red.
func TestVerdictRaisedFixes(t *testing.T) {
	raised := 0
	for _, c := range verdictLoad(t).Unsafe {
		form, found := c.Form, ""
		switch {
		case c.Kill != nil:
			form, found = StopKill(c.Kill, c.Agent, nil)
		case c.Merge != nil:
			found = StoryMergeRefusal(StoryMerge(c.Merge, []string{c.Branch}), c.Branch)
		default:
			continue
		}
		raised++
		if form != c.Form || found != c.Found {
			t.Errorf("the rule raised %q with %q, want the binary's %q with %q", form, found, c.Form, c.Found)
		}
		if f := verdictForms[form].fix; f != "" {
			t.Errorf("the table holds the fix %q for %q, whose rule gives it", f, form)
		}
		want := "merge-guard: blocked (" + c.Form + "). " + c.Found + "."
		if err := NewUnsafe(form, found); err == nil || err.Error() != want || c.Message != want {
			t.Errorf("NewUnsafe(%q, %q) = %v, want %q, the Python's being %q", form, found, err, want, c.Message)
		}
	}
	if raised != 3 {
		t.Errorf("the record raised %d forms with their rule's fix, want stop signal, pattern-kill and the story-branch form", raised)
	}
}

// If a form changes whether it loses work, stop signal or the story-branch form marked as losing it among
// them, this goes red: the no-binary wrapper refuses every form that does.
func TestVerdictLosesWork(t *testing.T) {
	want := []string{
		"cd before ;",
		"git checkout in the main checkout", "git switch in the main checkout", "git restore in the main checkout",
		"git stash in the main checkout", "git clean in the main checkout", "git reset in the main checkout",
		"git reset --hard would drop work in the main checkout", "git restore would drop work in the main checkout",
		"git clean would drop work in the main checkout",
		"git checkout over uncommitted changes",
		StopFormPattern,
	}
	var got []string
	for form, f := range verdictForms {
		if f.losesWork {
			got = append(got, form)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the forms that lose work are %q, want %q", got, want)
	}
}

// If NewUnsafe makes an Unsafe for a form the table lacks, or takes a found its form's fix does not, a
// case goes red.
func TestVerdictNoUnsafeOffTheTable(t *testing.T) {
	for _, c := range []struct{ form, found string }{
		{"a form the table lacks", ""},
		{"a form the table lacks", "its fix"},
		{"gh pr checks", ""},
		{"Cd before ;", ""},
		{"gh pr checks loop", "a fix the table already holds"},
		{"git clean would drop work in the main checkout", ""},
		{StopFormSignal, ""},
		{"merge of another story's branch", ""},
	} {
		var u *Unsafe
		if err := NewUnsafe(c.form, c.found); err == nil || errors.As(err, &u) {
			t.Errorf("NewUnsafe(%q, %q) = %v, want an error that is no Unsafe", c.form, c.found, err)
		}
	}
}

// If a file of the package makes an Unsafe anywhere but NewUnsafe (a literal, new(Unsafe) or a var of
// the type), so one can carry a form the table lacks, this names the line.
func TestVerdictUnsafeOnlyFromNewUnsafe(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go files: %v", err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == "NewUnsafe" {
				continue
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if verdictMakesUnsafe(n) {
					t.Errorf("%s makes an Unsafe outside NewUnsafe", fset.Position(n.Pos()))
				}
				return true
			})
		}
	}
}

// verdictMakesUnsafe reports whether n makes an Unsafe value: Unsafe{...}, new(Unsafe) or var x Unsafe.
func verdictMakesUnsafe(n ast.Node) bool {
	isUnsafe := func(e ast.Expr) bool { id, ok := e.(*ast.Ident); return ok && id.Name == "Unsafe" }
	switch n := n.(type) {
	case *ast.CompositeLit:
		return isUnsafe(n.Type)
	case *ast.CallExpr:
		return len(n.Args) == 1 && isUnsafe(n.Args[0]) && verdictIsNew(n.Fun)
	case *ast.ValueSpec:
		return isUnsafe(n.Type)
	}
	return false
}

// verdictIsNew reports whether fun is the builtin new.
func verdictIsNew(fun ast.Expr) bool {
	id, ok := fun.(*ast.Ident)
	return ok && id.Name == "new"
}

// If CdRewrite takes a rest with a lone &, two ;, a newline, a backslash or a comment, misses a Python
// space at the code's ends or inside it, or trims the rest otherwise, a case goes red.
func TestVerdictCdRewrite(t *testing.T) {
	for _, c := range verdictLoad(t).CdRewrite {
		if got := CdRewrite(c.Code); got != c.Rewrite {
			t.Errorf("CdRewrite(%q) = %q, want the Python's %q", c.Code, got, c.Rewrite)
		}
	}
}
