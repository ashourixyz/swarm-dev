package layers

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Only codex-review runs codex exec review. This is the check on the Go: instructions_test.go holds the
// files of bin/, commands/ and hooks/ to it. codex is started in one place, the herdr Codex adapter; that
// adapter's StartCodex is called only from internal/codexreview; and the adapter is handed to
// codexreview only by codex-review's entry. So a second command that runs the adapter with exec review
// fails, not only a second start of codex.

// The places the rule names, by slash path under the module.
const (
	codexAdapterFile = "internal/adapter/herdr/codex.go" // the one file that starts codex
	codexReviewDir   = "internal/codexreview"            // the one package that calls StartCodex and builds exec review
	codexWiringFile  = "cmd/swarm/codex_review.go"       // the one file that hands the adapter to codexreview
	codexIfaceDir    = "internal/iface"                  // the package that declares Codex
)

// The names the rule reads.
const (
	codexProgram     = "codex"
	codexStartMethod = "StartCodex"
	codexIfaceType   = "Codex"
	codexArgExec     = "exec"
	codexArgReview   = "review"
)

// The reasons a codexFinding gives.
const (
	codexWhyStart   = "starts codex; only " + codexAdapterFile + " may"
	codexWhyCall    = "uses ." + codexStartMethod + "; only " + codexReviewDir + " may run the herdr Codex adapter"
	codexWhyArgs    = "builds an argument list holding " + codexArgExec + " and " + codexArgReview + "; only " + codexReviewDir + " may"
	codexWhyIface   = "names iface." + codexIfaceType + ", which builds the herdr Codex adapter; only " + codexWiringFile + ", " + codexReviewDir + ", " + codexIfaceDir + " and " + codexAdapterFile + " may"
	codexWhyEntry   = "hands codexreview a Codex through %s; only " + codexWiringFile + " may build the herdr Codex adapter"
	codexWhyDot     = "dot-imports %s, which hides its names from this check"
	codexStartRule  = "an exec.Command or exec.CommandContext whose program is " + codexProgram + ", by a string or a module constant, sits only in " + codexAdapterFile
	codexCallRule   = "outside " + codexReviewDir + ", no selector ." + codexStartMethod + ", called or passed as a value, and no call or composite literal whose arguments or elements hold both " + codexArgExec + " and " + codexArgReview + ", by strings or module constants"
	codexWiringRule = "iface." + codexIfaceType + " is named only in " + codexWiringFile + ", " + codexReviewDir + ", " + codexIfaceDir + " and " + codexAdapterFile + "; outside " + codexWiringFile + " and " + codexReviewDir + ", no use of a codexreview function that takes an iface." + codexIfaceType + " or a type that holds or takes one; and neither package is dot-imported"
)

// codexFinding is one place the rule fails.
type codexFinding struct {
	file string // the file's slash path relative to the root
	line int
	pkg  string
	why  string
}

func (f codexFinding) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", f.file, f.line, f.pkg, f.why)
}

// codexCheck applies the rule to the walk's records, reading each file again under root, and gives
// the findings by file and line.
func codexCheck(root, module string, records []fileRecord) ([]codexFinding, error) {
	ifacePkg, reviewPkg := module+"/"+codexIfaceDir, module+"/"+codexReviewDir
	entries, err := codexEntries(root, ifacePkg, reviewPkg, records)
	if err != nil {
		return nil, err
	}
	ix := indexConsts(records)
	fset := token.NewFileSet()
	var found []codexFinding
	for _, r := range records {
		dir := relTo(module, r.pkg)
		add := func(line int, why string) {
			found = append(found, codexFinding{file: r.path, line: line, pkg: r.pkg, why: why})
		}
		for _, imp := range r.imports {
			if imp.kind == importDot && (imp.path == ifacePkg || imp.path == reviewPkg) {
				add(imp.line, fmt.Sprintf(codexWhyDot, imp.path))
			}
		}
		for _, c := range r.calls {
			if r.path != codexAdapterFile && codexStartsCodex(ix, r, c) {
				add(c.line, codexWhyStart)
			}
		}
		for _, s := range r.selectors {
			switch {
			case s.path == ifacePkg && s.name == codexIfaceType && !codexMayName(dir, r.path):
				add(s.line, codexWhyIface)
			case s.path == reviewPkg && entries[s.name] && dir != codexReviewDir && r.path != codexWiringFile:
				add(s.line, fmt.Sprintf(codexWhyEntry, "codexreview."+s.name))
			}
		}
		if dir == codexReviewDir {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(r.path)), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.SelectorExpr:
				if n.Sel.Name == codexStartMethod {
					add(fset.Position(n.Pos()).Line, codexWhyCall)
				}
			case *ast.CallExpr:
				if codexExecReview(ix, r, n.Args) {
					add(fset.Position(n.Pos()).Line, codexWhyArgs)
				}
			case *ast.CompositeLit:
				if codexExecReview(ix, r, n.Elts) {
					add(fset.Position(n.Pos()).Line, codexWhyArgs)
				}
			}
			return true
		})
	}
	slices.SortStableFunc(found, func(a, b codexFinding) int {
		return cmp.Or(strings.Compare(a.file, b.file), cmp.Compare(a.line, b.line))
	})
	return found, nil
}

// codexMayName reports whether a file, in package dir at path file, may name iface.Codex.
func codexMayName(dir, file string) bool {
	return dir == codexIfaceDir || dir == codexReviewDir || file == codexWiringFile || file == codexAdapterFile
}

// codexStartsCodex reports whether c is an exec.Command or exec.CommandContext whose program is
// codexProgram, as a string literal or a module constant, bare or as a path such as /usr/bin/codex.
func codexStartsCodex(ix constIndex, r fileRecord, c callRecord) bool {
	prog := map[string]int{"Command": 0, "CommandContext": 1}
	i, ok := prog[c.name]
	if c.path != startExecPath || !ok || len(c.args) <= i {
		return false
	}
	v, ok := codexString(ix, r, c.args[i])
	return ok && path.Base(v) == codexProgram
}

// codexExecReview reports whether exprs, a call's arguments or a composite literal's elements, hold
// both codexArgExec and codexArgReview, as strings or module constants. A key: value element counts
// by its value.
func codexExecReview(ix constIndex, r fileRecord, exprs []ast.Expr) bool {
	var exec, review bool
	for _, e := range exprs {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			e = kv.Value
		}
		v, _ := codexString(ix, r, e)
		exec, review = exec || v == codexArgExec, review || v == codexArgReview
	}
	return exec && review
}

// codexString gives the string e names in file r: a string literal or a + of them, or a module
// constant. A local that shadows a constant's name counts as the constant, so the check fails closed.
func codexString(ix constIndex, r fileRecord, e ast.Expr) (string, bool) {
	if v, ok := foldString(e); ok {
		return v, true
	}
	k, ok := ix.constValue(r, callRecord{}, e)
	return k.value, ok && k.str
}

// codexEntries reads internal/codexreview's files under root and gives the names through which a
// caller hands it a Codex: each function with an iface.Codex parameter, each struct type with an
// iface.Codex field, and the receiver type of each method with an iface.Codex parameter.
func codexEntries(root, ifacePkg, reviewPkg string, records []fileRecord) (map[string]bool, error) {
	entries := map[string]bool{}
	fset := token.NewFileSet()
	for _, r := range records {
		if r.pkg != reviewPkg {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(r.path)), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		names := map[string]bool{}
		for _, imp := range r.imports {
			if imp.path == ifacePkg && imp.kind == importPlain {
				names[imp.name] = true
			}
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if !codexTakes(d.Type.Params, names) {
					continue
				}
				if d.Recv != nil && len(d.Recv.List) == 1 {
					entries[recvName(d.Recv.List[0].Type)] = true
				} else {
					entries[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					if st, ok := ts.Type.(*ast.StructType); ok && codexTakes(st.Fields, names) {
						entries[ts.Name.Name] = true
					}
				}
			}
		}
	}
	return entries, nil
}

// codexTakes reports whether fields, a parameter or field list, has one of type iface.Codex, by a
// pointer or as a variadic too, with iface spelled as one of names.
func codexTakes(fields *ast.FieldList, names map[string]bool) bool {
	if fields == nil {
		return false
	}
	for _, field := range fields.List {
		t := ast.Unparen(field.Type)
		if el, ok := t.(*ast.Ellipsis); ok {
			t = ast.Unparen(el.Elt)
		}
		if star, ok := t.(*ast.StarExpr); ok {
			t = ast.Unparen(star.X)
		}
		if sel, ok := t.(*ast.SelectorExpr); ok && sel.Sel.Name == codexIfaceType {
			if x, ok := sel.X.(*ast.Ident); ok && names[x.Name] {
				return true
			}
		}
	}
	return false
}

// codexFixture applies the rule to the fixture tree testdata/codexreview/<dir>, as finding lines.
func codexFixture(t *testing.T, dir string) []string {
	t.Helper()
	dir = path.Join("codexreview", dir)
	found, err := codexCheck(filepath.Join("testdata", filepath.FromSlash(dir)), fixtureModule, walkFixture(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	lines := make([]string, 0, len(found))
	for _, f := range found {
		lines = append(lines, f.String())
	}
	return lines
}

// TestCodexReviewFixtures asserts the exact findings on the fixture trees under
// testdata/codexreview/, written out here. Both trees hold the allowed places: the adapter starting
// codex, codexreview calling StartCodex with exec review, and codex_review.go handing it the adapter.
// bad/ adds a second adapter file that starts codex with exec review, by a string and by a constant;
// a command outside codexreview that calls StartCodex with exec review and takes it as a value; a
// rules package that builds exec review from constants; a second file that builds the adapter, as an
// iface.Codex and through codexreview's Review and Deps; and dot imports of iface and codexreview.
// clean/ has no finding.
func TestCodexReviewFixtures(t *testing.T) {
	m := fixtureModule
	at := func(file string, line int, pkg, why string) string {
		return fmt.Sprintf("%s:%d: %s/%s: %s", file, line, m, pkg, why)
	}
	want := []string{
		at("cmd/swarm/lint.go", 12, "cmd/swarm", codexWhyCall),
		at("cmd/swarm/lint.go", 12, "cmd/swarm", codexWhyArgs),
		at("cmd/swarm/lint.go", 17, "cmd/swarm", codexWhyCall),
		at("cmd/swarm/wire.go", 10, "cmd/swarm", codexWhyIface),
		at("cmd/swarm/wire.go", 14, "cmd/swarm", fmt.Sprintf(codexWhyEntry, "codexreview.Review")),
		at("cmd/swarm/wire.go", 18, "cmd/swarm", fmt.Sprintf(codexWhyEntry, "codexreview.Deps")),
		at("cmd/swarm/wire.go", 21, "cmd/swarm", codexWhyIface),
		at("cmd/swarm/wire.go", 22, "cmd/swarm", fmt.Sprintf(codexWhyEntry, "codexreview.Runner")),
		at("internal/adapter/herdr/second.go", 13, "internal/adapter/herdr", codexWhyStart),
		at("internal/adapter/herdr/second.go", 13, "internal/adapter/herdr", codexWhyArgs),
		at("internal/adapter/herdr/second.go", 18, "internal/adapter/herdr", codexWhyStart),
		at("internal/dot/dot.go", 4, "internal/dot", fmt.Sprintf(codexWhyDot, m+"/"+codexReviewDir)),
		at("internal/dot/dot.go", 5, "internal/dot", fmt.Sprintf(codexWhyDot, m+"/"+codexIfaceDir)),
		at("internal/rules/args.go", 10, "internal/rules", codexWhyArgs),
	}
	if got := codexFixture(t, "bad"); !slices.Equal(got, want) {
		t.Errorf("findings on codexreview/bad:\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	if got := codexFixture(t, "clean"); len(got) != 0 {
		t.Errorf("findings on codexreview/clean, want none:\n%s", strings.Join(got, "\n"))
	}
}

// TestRealTreeCodexReview applies the rule to the module itself, and logs what it covers.
func TestRealTreeCodexReview(t *testing.T) {
	root, module := moduleRoot(t)
	records, err := walk(root, module)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("codex start rule: %s", codexStartRule)
	t.Logf("codex exec review rule: %s", codexCallRule)
	t.Logf("codex adapter rule: %s", codexWiringRule)
	found, err := codexCheck(root, module, records)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range found {
		t.Error(f)
	}
}
