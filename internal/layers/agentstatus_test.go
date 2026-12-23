package layers

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The Go half of tests/agent_state_test.sh's rule: herdr's agent status is read only in the places
// listed here, so a Claude agent's state comes from its session everywhere else.

// agentStatusKey is the key herdr's JSON gives an agent's status under.
const agentStatusKey = "agent_status"

// statusPlace is one declaration of the module that may read agentStatusKey: a package by its slash
// path under the module, and a declaration in it by statusDecl's name.
type statusPlace struct {
	dir, decl string
	why       string
}

// statusAllowed is every place that may read herdr's agent status, each with its reason. A literal
// inside a function literal counts as the declaration around it.
var statusAllowed = []statusPlace{
	{"internal/panes", "herdrState", "agent_state's herdr fallback: herdr's word only when the session gave none"},
	{"internal/panes", "Status", "prompt_wanted's port (internal/leadlines' Wanted), through herdrState: herdr's blocked, idle or done on this project's panes says whether to read the prompt lines; the pane decides"},
	{"internal/herdrwait", "agentStatus", "wait's herdr fallback: codex, or no session recorded"},
	{"internal/herdrwait", "paneEvent", "wait's herdr event stream: codex, or no session recorded"},
	{"internal/leadqueue", "const herdrKeyStatus", "status's and next's lead-bottleneck: line: herdr's idle or done counts the agents that sit idle; events.tsv and the lead's session log decide whether the lead is busy"},
	{"internal/resend", "statusOf", "resend_pass: herdr's idle picks whose pane to read; the session log decides"},
	{"internal/stuckrows", "listedStatus", "prompt_lines: herdr's blocked, idle or done picks whose pane to read; the pane decides"},
	{"internal/prompt", "const keyStatus", "deliver_prompt's taken-up gate (Deliver): herdr's working or blocked in a prompt's reply (Once), and its read before a prompt and after one herdr named no status for (Info, Settle)"},
	{"internal/statusagents", "const keyStatus", "status's between-turns rows: herdr's done or idle, while a busy session's log shows its turn ended with only swarm.sh waits live (bgtasks.Between decides)"},
	{"internal/stalls", "type herdrList", "stalls' idle: and review-idle: lines: herdr's idle or done says a story's conductor, or its review agent, has ended its turn; a review agent's session log decides how long ago"},
	{"internal/agentnames", "const FieldStatus", "agent_field's and list_field's port: the field a bash caller names, agent_status among them, as bin/lib/agents.sh's agent_status read it; each bash caller decides"},
	{"internal/stall", "type waitEndsList", "wait --stall's end: herdr's done or idle picks whose session log to read; bgtasks.Stopped decides, as turn_stopped's does"},
	{"internal/closepanes", "HerdrStatus", "close's lists (close_lists): herdr's status for an agent no Claude session answers for (codex, none recorded, or gone), which live_agents keeps a tab for unless it is idle or done; the session decides wherever it answers"},
}

// The one place that may call panes.AgentState with a nil session: tidyPanes closes empty panes and
// retired ones, and retired is retire_agent's rename in herdr, which no session reports. herdr's done
// or idle there closes a pane only once its story or epic has left the board and its worktree holds
// nothing to lose, and the session log decides: its turn has ended with only swarm.sh waits live
// (bgtasks.Between).
const (
	panesDir        = "internal/panes"
	agentStateFunc  = "AgentState"
	noSessionDir    = "cmd/swarm"
	noSessionCaller = "tidyPanes"
	noSessionArg    = 2 // the index of AgentState's session among its arguments
)

// The reasons an agentStatusFinding gives.
const (
	whyStatusLit    = "reads " + agentStatusKey + "; only the places this check lists may read herdr's agent status"
	whyStatusTag    = "decodes " + agentStatusKey + " into a struct field; only the places this check lists may read herdr's agent status"
	whyNoSession    = "calls panes." + agentStateFunc + " with a nil session; only " + noSessionDir + "'s " + noSessionCaller + " may"
	whyStateValue   = "uses panes." + agentStateFunc + " as a value, which hides its calls from this check; call it by name"
	whyPanesDot     = "dot-imports " + panesDir + ", which hides its " + agentStateFunc + " calls from this check"
	statusRule      = "in every non-test .go file, a string, or a + of strings, that is exactly " + agentStatusKey + ", and a struct field whose JSON key is " + agentStatusKey + " in any case, sit only in the places listed below; a longer string such as pane." + agentStatusKey + "_changed is no read"
	noSessionRule   = "panes." + agentStateFunc + " is called with a nil session only from " + noSessionDir + "'s " + noSessionCaller + ", and is never passed as a value or dot-imported"
	packageLevelTag = "package level"
)

// agentStatusFinding is one read of herdr's agent status, or one no-session call, the rule fails.
type agentStatusFinding struct {
	file string // the file's slash path relative to the root
	line int
	pkg  string // the package of the file
	decl string // the declaration around it, by statusDecl's name
	why  string
}

func (f agentStatusFinding) String() string {
	return fmt.Sprintf("%s:%d: %s %s: %s", f.file, f.line, f.pkg, f.decl, f.why)
}

// statusDecl names a top-level declaration: a function by its name and a method as Recv.Name, but a
// type, variable or constant by its keyword and first name ("type herdrList", "var x"), so an entry
// for a function never matches a variable of its name. An import, or a declaration with no name, is
// packageLevelTag.
func statusDecl(decl ast.Decl, spec ast.Spec) string {
	if fn, ok := decl.(*ast.FuncDecl); ok {
		if fn.Recv != nil && len(fn.Recv.List) == 1 {
			return recvName(fn.Recv.List[0].Type) + "." + fn.Name.Name
		}
		return fn.Name.Name
	}
	gen, _ := decl.(*ast.GenDecl)
	switch s := spec.(type) {
	case *ast.TypeSpec:
		return "type " + s.Name.Name
	case *ast.ValueSpec:
		if gen != nil && len(s.Names) > 0 {
			return gen.Tok.String() + " " + s.Names[0].Name
		}
	}
	return packageLevelTag
}

// recvName is a receiver's type name, without its pointer or type arguments.
func recvName(e ast.Expr) string {
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.ParenExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return t.Name
		default:
			return fmt.Sprintf("%T", e)
		}
	}
}

// foldString gives the value of e when e is one string literal or a + of them, parenthesised at
// will.
func foldString(e ast.Expr) (string, bool) {
	if b, ok := ast.Unparen(e).(*ast.BinaryExpr); ok {
		if b.Op != token.ADD {
			return "", false
		}
		x, okX := foldString(b.X)
		y, okY := foldString(b.Y)
		return x + y, okX && okY
	}
	return stringLit(e)
}

// jsonKey is the JSON key encoding/json gives field: its json tag's name, else its own name. It is
// "" for a field the tag skips with "-", and for an embedded one with no tag name.
func jsonKey(field *ast.Field, name string) string {
	if field.Tag != nil {
		if tag, err := strconv.Unquote(field.Tag.Value); err == nil {
			key, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
			if key == "-" {
				return ""
			}
			if key != "" {
				return key
			}
		}
	}
	return name
}

// isNil reports whether e is the identifier nil, parenthesised at will.
func isNil(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil"
}

// statusScan is one file's pass: the findings and the reads the rule allows.
type statusScan struct {
	r        fileRecord
	fset     *token.FileSet
	dir      string          // the file's package, by its slash path under the module
	panesPkg string          // the import path of the module's internal/panes
	panes    map[string]bool // the file's plain import names of panesPkg
	found    []agentStatusFinding
	allowed  []string
}

// agentStatusCheck applies the rule to the walk's records, reading each file again under root. It
// gives the findings, by file and line, and the reads it allows as "file:line: pkg decl reads
// agent_status".
func agentStatusCheck(root, module string, records []fileRecord) (found []agentStatusFinding, allowed []string, err error) {
	fset := token.NewFileSet()
	for _, r := range records {
		f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(r.path)), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, nil, err
		}
		s := statusScan{r: r, fset: fset, dir: relTo(module, r.pkg), panesPkg: module + "/" + panesDir, panes: map[string]bool{}}
		for _, imp := range r.imports {
			switch {
			case imp.path != s.panesPkg:
			case imp.kind == importDot:
				s.fail(imp.line, packageLevelTag, whyPanesDot)
			case imp.kind == importPlain:
				s.panes[imp.name] = true
			}
		}
		for _, decl := range f.Decls {
			if gen, ok := decl.(*ast.GenDecl); ok {
				for _, spec := range gen.Specs {
					s.inspect(spec, statusDecl(decl, spec))
				}
				continue
			}
			s.inspect(decl, statusDecl(decl, nil))
		}
		found, allowed = append(found, s.found...), append(allowed, s.allowed...)
	}
	slices.SortStableFunc(found, func(a, b agentStatusFinding) int {
		return cmp.Or(strings.Compare(a.file, b.file), cmp.Compare(a.line, b.line))
	})
	return found, allowed, nil
}

// fail records a finding at line in decl.
func (s *statusScan) fail(line int, decl, why string) {
	s.found = append(s.found, agentStatusFinding{file: s.r.path, line: line, pkg: s.r.pkg, decl: decl, why: why})
}

// read records a read of agentStatusKey at pos in decl: allowed where statusAllowed lists decl in
// the file's package, else a finding.
func (s *statusScan) read(pos token.Pos, decl, why string) {
	line := s.fset.Position(pos).Line
	if slices.ContainsFunc(statusAllowed, func(p statusPlace) bool { return p.dir == s.dir && p.decl == decl }) {
		s.allowed = append(s.allowed, fmt.Sprintf("%s:%d: %s %s reads %s", s.r.path, line, s.r.pkg, decl, agentStatusKey))
		return
	}
	s.fail(line, decl, why)
}

// inspect walks node, a top-level declaration or spec named decl, for reads of agentStatusKey and
// for panes.AgentState calls with a nil session or uses of it as a value.
func (s *statusScan) inspect(node ast.Node, decl string) {
	called := map[ast.Expr]bool{}
	ast.Inspect(node, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit, *ast.BinaryExpr:
			if v, ok := foldString(n.(ast.Expr)); ok {
				if v == agentStatusKey {
					s.read(n.Pos(), decl, whyStatusLit)
				}
				return false // a + of strings is judged whole
			}
		case *ast.StructType:
			for _, field := range n.Fields.List {
				names := []string{""}
				if len(field.Names) > 0 {
					names = names[:0]
					for _, id := range field.Names {
						names = append(names, id.Name)
					}
				}
				for _, name := range names {
					if strings.EqualFold(jsonKey(field, name), agentStatusKey) {
						s.read(field.Pos(), decl, whyStatusTag)
						break
					}
				}
			}
		case *ast.CallExpr:
			fun := callee(n.Fun)
			called[fun] = true
			if s.callsAgentState(fun) && (len(n.Args) <= noSessionArg || isNil(n.Args[noSessionArg])) &&
				(s.dir != noSessionDir || decl != noSessionCaller) {
				s.fail(s.fset.Position(n.Pos()).Line, decl, whyNoSession)
			}
		case *ast.FuncDecl:
			called[n.Name] = true // the declaration's own name, which is no use
		case *ast.Field:
			for _, id := range n.Names {
				called[id] = true // a field, parameter or method named AgentState
			}
		case *ast.KeyValueExpr:
			called[n.Key] = true // a struct literal's field name: no func is a map key or an index
		case *ast.SelectorExpr:
			called[n.Sel] = true // a field or method named AgentState, which the case below must not read
			if !called[n] && s.selectsAgentState(n) {
				s.fail(s.fset.Position(n.Pos()).Line, decl, whyStateValue)
			}
		case *ast.Ident:
			// Inside internal/panes, AgentState read by its bare name is the function as a value. A
			// local of that name counts too, so the check fails closed.
			if !called[n] && s.dir == panesDir && n.Name == agentStateFunc {
				s.fail(s.fset.Position(n.Pos()).Line, decl, whyStateValue)
			}
		}
		return true
	})
}

// callsAgentState reports whether fun, a call's function, names panes.AgentState: a selector on one
// of the file's plain import names of internal/panes, or the bare name inside internal/panes. As
// with the walk's selectors, a local variable that shadows the import name still counts, so the
// check fails closed.
func (s *statusScan) callsAgentState(fun ast.Expr) bool {
	if id, ok := fun.(*ast.Ident); ok {
		return s.dir == panesDir && id.Name == agentStateFunc
	}
	sel, ok := fun.(*ast.SelectorExpr)
	return ok && s.selectsAgentState(sel)
}

// selectsAgentState reports whether sel is X.AgentState with X one of the file's plain import names
// of internal/panes.
func (s *statusScan) selectsAgentState(sel *ast.SelectorExpr) bool {
	x, ok := sel.X.(*ast.Ident)
	return ok && sel.Sel.Name == agentStateFunc && s.panes[x.Name]
}

// statusAnchors is each place statusAllowed lists, and the one no-session caller, that has no
// top-level declaration of its statusDecl name in its package under root, as "dir decl". The check is
// only as good as its anchors: a listed place renamed or deleted allows nothing, and passes unseen,
// as tests/agent_state_test.sh's "allowlisted <fn> is defined" checks guard its bash places.
func statusAnchors(root, module string, records []fileRecord) ([]string, error) {
	fset := token.NewFileSet()
	declared := map[string]bool{}
	for _, r := range records {
		f, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(r.path)), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		dir := relTo(module, r.pkg)
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				declared[dir+" "+statusDecl(decl, nil)] = true
				continue
			}
			for _, spec := range gen.Specs {
				declared[dir+" "+statusDecl(decl, spec)] = true
			}
		}
	}
	places := append(slices.Clone(statusAllowed), statusPlace{dir: noSessionDir, decl: noSessionCaller})
	var missing []string
	for _, p := range places {
		if !declared[p.dir+" "+p.decl] {
			missing = append(missing, p.dir+" "+p.decl)
		}
	}
	return missing, nil
}

// statusLines is each finding as its String, in order.
func statusLines(found []agentStatusFinding) []string {
	lines := make([]string, 0, len(found))
	for _, f := range found {
		lines = append(lines, f.String())
	}
	return lines
}

// statusFixture applies the rule to the fixture tree testdata/agentstatus/<dir>.
func statusFixture(t *testing.T, dir string) (found []agentStatusFinding, allowed []string) {
	t.Helper()
	dir = path.Join("agentstatus", dir)
	found, allowed, err := agentStatusCheck(filepath.Join("testdata", filepath.FromSlash(dir)), fixtureModule, walkFixture(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	return found, allowed
}

// TestAgentStatusFixtures asserts the exact findings on the fixture trees under
// testdata/agentstatus/, written out here. bad/ reads agent_status in a function no entry lists, in
// a function with a listed name in another package, in a variable with a listed name, in a method,
// at package level and through a + of strings. It decodes it into struct fields by tag, in another
// case and by a field's own name. It calls panes.AgentState with a nil session outside tidyPanes,
// in a variable named tidyPanes and in panes itself, passes it as a value, by its import and by its
// bare name inside panes, and dot-imports panes. clean/ has each listed place and tidyPanes, a
// field named AgentState, and pane.agent_status_changed and a JSON string in other functions: it has
// no finding, and every listed place's read is allowed.
func TestAgentStatusFixtures(t *testing.T) {
	m := fixtureModule
	at := func(file string, line int, pkg, decl, why string) string {
		return fmt.Sprintf("%s:%d: %s/%s %s: %s", file, line, m, pkg, decl, why)
	}
	want := []string{
		at("cmd/app/main.go", 13, "cmd/app", "main", whyNoSession),
		at("cmd/app/main.go", 14, "cmd/app", "main", whyNoSession),
		at("cmd/app/main.go", 16, "cmd/app", "main", whyStateValue),
		at("cmd/app/main.go", 21, "cmd/app", "tidyPanes", whyNoSession),
		at("cmd/swarm/tidy.go", 6, "cmd/swarm", "var tidyPanes", whyNoSession),
		at("internal/dot/dot.go", 5, "internal/dot", packageLevelTag, whyPanesDot),
		at("internal/panes/panes.go", 10, "internal/panes", "other", whyNoSession),
		at("internal/panes/panes.go", 14, "internal/panes", "herdr", whyStatusLit),
		at("internal/panes/panes.go", 19, "internal/panes", "alias", whyStateValue),
		at("internal/resend/rows.go", 4, "internal/resend", "var statusOf", whyStatusLit),
		at("internal/rules/read.go", 6, "internal/rules", "const key", whyStatusLit),
		at("internal/rules/read.go", 10, "internal/rules", "other", whyStatusLit),
		at("internal/rules/read.go", 15, "internal/rules", "herdrState", whyStatusLit),
		at("internal/rules/read.go", 21, "internal/rules", "lister.statusOf", whyStatusLit),
		at("internal/rules/read.go", 25, "internal/rules", "joined", whyStatusLit),
		at("internal/rules/read.go", 31, "internal/rules", "later", whyStatusLit),
		at("internal/rules/tags.go", 7, "internal/rules", "type list", whyStatusTag),
		at("internal/rules/tags.go", 8, "internal/rules", "type list", whyStatusTag),
		at("internal/rules/tags.go", 9, "internal/rules", "type list", whyStatusTag),
		at("internal/rules/tags.go", 16, "internal/rules", "decode", whyStatusTag),
		at("internal/statusagents/keys.go", 4, "internal/statusagents", "var keyStatus", whyStatusLit),
	}
	found, allowed := statusFixture(t, "bad")
	if got := statusLines(found); !slices.Equal(got, want) {
		t.Errorf("findings on agentstatus/bad:\n got %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
	if len(allowed) != 0 {
		t.Errorf("reads allowed on agentstatus/bad, want none: %q", allowed)
	}

	found, allowed = statusFixture(t, "clean")
	if len(found) != 0 {
		t.Errorf("findings on agentstatus/clean, want none:\n%s", strings.Join(statusLines(found), "\n"))
	}
	wantAllowed := []string{
		"internal/agentnames/agentnames.go:5: " + m + "/internal/agentnames const FieldStatus reads agent_status",
		"internal/closepanes/tabs.go:6: " + m + "/internal/closepanes HerdrStatus reads agent_status",
		"internal/herdrwait/herdrwait.go:5: " + m + "/internal/herdrwait agentStatus reads agent_status",
		"internal/herdrwait/herdrwait.go:12: " + m + "/internal/herdrwait paneEvent reads agent_status",
		"internal/leadqueue/bottleneck.go:5: " + m + "/internal/leadqueue const herdrKeyStatus reads agent_status",
		"internal/panes/panes.go:8: " + m + "/internal/panes herdrState reads agent_status",
		"internal/prompt/settle.go:4: " + m + "/internal/prompt const keyStatus reads agent_status",
		"internal/resend/rows.go:5: " + m + "/internal/resend statusOf reads agent_status",
		"internal/stall/wait_ends.go:6: " + m + "/internal/stall type waitEndsList reads agent_status",
		"internal/stalls/read.go:6: " + m + "/internal/stalls type herdrList reads agent_status",
		"internal/statusagents/keys.go:7: " + m + "/internal/statusagents const keyStatus reads agent_status",
		"internal/stuckrows/rows.go:6: " + m + "/internal/stuckrows listedStatus reads agent_status",
	}
	if !slices.Equal(allowed, wantAllowed) {
		t.Errorf("the reads agentstatus/clean makes, which the rule allows:\n got %s\nwant %s",
			strings.Join(allowed, "\n     "), strings.Join(wantAllowed, "\n     "))
	}
}

// TestRealTreeAgentStatus applies the rule to the module itself. It logs the rule, each place that
// may read herdr's agent status with its reason, the one no-session caller and each read it allows.
func TestRealTreeAgentStatus(t *testing.T) {
	root, module := moduleRoot(t)
	records, err := walk(root, module)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("agent status rule: %s", statusRule)
	for _, p := range statusAllowed {
		t.Logf("may read %s: %s %s: %s", agentStatusKey, p.dir, p.decl, p.why)
	}
	t.Logf("no-session rule: %s", noSessionRule)
	found, allowed, err := agentStatusCheck(root, module, records)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range allowed {
		t.Logf("allows %s", a)
	}
	for _, f := range found {
		t.Error(f)
	}
}

// TestAgentStatusAnchors fails when a place statusAllowed lists, or the no-session caller, is not
// declared in its package. If someone renames herdrState or listedStatus, or moves one to another
// package, without its entry, this goes red. On agentstatus/clean every place is declared; on
// agentstatus/bad none is, since a listed name there is a variable, a method or in another package.
// So a place added to statusAllowed needs a declaration in agentstatus/clean, or this goes red too.
func TestAgentStatusAnchors(t *testing.T) {
	var all []string
	for _, p := range statusAllowed {
		all = append(all, p.dir+" "+p.decl)
	}
	all = append(all, noSessionDir+" "+noSessionCaller)
	for _, c := range []struct {
		dir  string
		want []string
	}{{"clean", nil}, {"bad", all}} {
		dir := path.Join("agentstatus", c.dir)
		missing, err := statusAnchors(filepath.Join("testdata", filepath.FromSlash(dir)), fixtureModule, walkFixture(t, dir))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(missing, c.want) {
			t.Errorf("places with no declaration on %s (each place statusAllowed lists needs one in testdata/agentstatus/clean, and none in testdata/agentstatus/bad):\n got %q\nwant %q", dir, missing, c.want)
		}
	}

	root, module := moduleRoot(t)
	records, err := walk(root, module)
	if err != nil {
		t.Fatal(err)
	}
	missing, err := statusAnchors(root, module, records)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range missing {
		t.Errorf("%s is listed as a place that may read %s, or as the no-session caller, but is not declared there; rename its entry with it", m, agentStatusKey)
	}
}
