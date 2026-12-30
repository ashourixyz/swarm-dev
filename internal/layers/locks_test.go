package layers

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// locksFile lists every place the code takes a lock. Its header says what each column holds.
const locksFile = "docs/port/locks.tsv"

// locksNoFunc is the function of a take site outside any function.
const locksNoFunc = "-"

// locksSite is one place that takes a lock: a primitive, or a call of a function that holds one.
type locksSite struct {
	file, fn string
	expr     string // the path a primitive takes, or the call, as written, with whitespace collapsed
}

// locksRow is one row of locksFile.
type locksRow struct {
	locksSite
	line int
	lock string
	n    int
}

var (
	locksFlock = regexp.MustCompile(`^([Ff]lock|lockf)$`)
	locksOpen  = regexp.MustCompile(`[Oo]pen`)
	locksCount = regexp.MustCompile(`(?m)^# ([0-9]+) lock files`)
)

// locksScan gives the take sites of every non-test Go file of the module at root. The primitives are
// os.Mkdir, os.Link, O_EXCL and flock or lockf (an unlock is no take). A function that holds one is a lock
// function, and a call of any function or method of its bare name is a site too: a name that a mutex's
// Lock shares would make every mu.Lock() one. A lock taken some other way is not found.
func locksScan(root, module string) ([]locksSite, error) {
	records, err := walk(root, module)
	if err != nil {
		return nil, err
	}
	var sites []locksSite
	calls := map[string][]locksSite{} // by the bare name called
	lockFns := map[string]bool{}
	for _, r := range records {
		src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(r.path)))
		if err != nil {
			return nil, err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, r.path, src, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		text := func(from, to token.Pos) string {
			return strings.Join(strings.Fields(string(src[fset.Position(from).Offset:fset.Position(to).Offset])), " ")
		}
		for _, decl := range file.Decls {
			fn := locksNoFunc
			if f, ok := decl.(*ast.FuncDecl); ok {
				fn = f.Name.Name
			}
			var stack []ast.Node
			ast.Inspect(decl, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return true
				}
				stack = append(stack, n)
				var taken ast.Expr
				switch n := n.(type) {
				case *ast.Ident:
					if n.Name != "O_EXCL" {
						return true
					}
					if taken = locksOpened(stack); taken == nil {
						taken = n
					}
				case *ast.CallExpr:
					name := locksCallee(n)
					if name == nil {
						return true
					}
					calls[name.Name] = append(calls[name.Name], locksSite{r.path, fn, text(name.Pos(), n.End())})
					if taken = locksTaken(r, n, name.Name); taken == nil {
						return true
					}
				default:
					return true
				}
				sites = append(sites, locksSite{r.path, fn, text(taken.Pos(), taken.End())})
				if fn != locksNoFunc {
					lockFns[fn] = true
				}
				return true
			})
		}
	}
	for fn := range lockFns {
		sites = append(sites, calls[fn]...)
	}
	slices.SortFunc(sites, func(a, b locksSite) int { return strings.Compare(a.key(), b.key()) })
	return sites, nil
}

// key is the site as a row writes it: file, function and expr.
func (s locksSite) key() string { return s.file + "\t" + s.fn + "\t" + s.expr }

// locksCallee is the bare name call calls, nil when it calls no named function.
func locksCallee(call *ast.CallExpr) *ast.Ident {
	switch f := callee(call.Fun).(type) {
	case *ast.Ident:
		return f
	case *ast.SelectorExpr:
		return f.Sel
	}
	return nil
}

// locksTaken is the path or file that call, of the function name, takes as os.Mkdir, os.Link or a flock;
// nil when it is none of them.
func locksTaken(r fileRecord, call *ast.CallExpr, name string) ast.Expr {
	if locksFlock.MatchString(name) && len(call.Args) > 0 {
		for _, arg := range call.Args {
			if locksNames(arg, "LOCK_UN") {
				return nil
			}
		}
		return call.Args[0]
	}
	sel, ok := callee(call.Fun).(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	x, ok := sel.X.(*ast.Ident)
	if !ok {
		return nil
	}
	if imp, _ := plainImport(r, x.Name); imp != "os" {
		return nil
	}
	switch {
	case name == "Mkdir" && len(call.Args) == 2:
		return call.Args[0]
	case name == "Link" && len(call.Args) == 2:
		return call.Args[1]
	}
	return nil
}

// locksNames reports whether e names the identifier name.
func locksNames(e ast.Expr, name string) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		found = found || ok && id.Name == name
		return !found
	})
	return found
}

// locksOpened is the first argument of the innermost open call on stack, nil when there is none.
func locksOpened(stack []ast.Node) ast.Expr {
	for _, n := range slices.Backward(stack) {
		if call, ok := n.(*ast.CallExpr); ok && len(call.Args) > 0 {
			if name := locksCallee(call); name != nil && locksOpen.MatchString(name.Name) {
				return call.Args[0]
			}
		}
	}
	return nil
}

// locksRows reads the rows of a lock list's text, with a line for each fault in the list itself: a row
// that is not seven fields with a whole number last, one that repeats another's file, function and expr,
// and a header whose count of lock files is not the rows'.
func locksRows(text string) (rows []locksRow, faults []string) {
	locks := map[string]bool{}
	seen := map[string]int{}
	for i, line := range strings.Split(text, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		n, err := 0, error(nil)
		if len(f) == 7 {
			n, err = strconv.Atoi(f[6])
		}
		if len(f) != 7 || slices.Contains(f, "") || err != nil || n < 1 {
			faults = append(faults, fmt.Sprintf("line %d: %q is not lock, protocol, stale, file, function, expr and n (a whole number), tab-separated", i+1, line))
			continue
		}
		row := locksRow{locksSite{f[3], f[4], f[5]}, i + 1, f[0], n}
		if first, ok := seen[row.key()]; ok {
			faults = append(faults, fmt.Sprintf("line %d repeats the file, function and expr of line %d", row.line, first))
			continue
		}
		seen[row.key()] = row.line
		rows = append(rows, row)
		for lock := range strings.SplitSeq(row.lock, " + ") {
			if !strings.HasPrefix(lock, "<caller's path>") {
				locks[lock] = true
			}
		}
	}
	said := "no count"
	if m := locksCount.FindStringSubmatch(text); m != nil {
		said = m[1]
	}
	if said != strconv.Itoa(len(locks)) {
		faults = append(faults, fmt.Sprintf("the header says %s lock files, the rows name %d: change its '# <n> lock files' line", said, len(locks)))
	}
	return rows, faults
}

// locksMissing gives a line for each site that has no row, or that its function takes more often than
// its row's n. A row with fewer sites passes.
func locksMissing(sites []locksSite, rows []locksRow) []string {
	n := map[string]int{}
	for _, r := range rows {
		n[r.key()] = r.n
	}
	takes := map[string]int{}
	for _, s := range sites {
		takes[s.key()]++
	}
	var faults []string
	for _, key := range slices.Sorted(maps.Keys(takes)) {
		if takes[key] > n[key] {
			faults = append(faults, fmt.Sprintf("the code takes %q %d time(s), its row says %d: add or set the row <lock>\t<protocol>\t<stale>\t%s\t%d",
				key, takes[key], n[key], key, takes[key]))
		}
	}
	return faults
}

// If the scan stops finding a way to take a lock, or takes a look-alike for one, this goes red.
func TestLockScanFindsEachForm(t *testing.T) {
	sites, err := locksScan(filepath.Join("testdata", "locks"), fixtureModule)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range sites {
		got = append(got, s.key())
	}
	const x = "internal/x/x.go\t"
	want := []string{
		x + "-\t\"top\"",
		x + "-\tO_EXCL",
		x + "Exclusive\tother",
		x + "Exclusive\tpath",
		x + "Exclusive\tpath",
		x + "Take\tp+\".d\"",
		x + "Take\tp+\".pid\"",
		x + "held\tint(f.Fd())",
		x + "use\tExclusive( \"a\", \"b\", )",
		x + "use\tTake(\"again\")",
		x + "use\tTake(dir)",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the take sites of testdata/locks:\n got %q\nwant %q", got, want)
	}
}

// If a fault in a lock list passes, or a sound list fails, this goes red.
func TestLockRowFaults(t *testing.T) {
	const good = "# 2 lock files\nl\tp\ts\ta.go\tf\tx\t1\nl + m\tp\ts\ta.go\tf\ty\t2\n<caller's path>\tp\ts\ta.go\tg\tz\t1\n"
	a := func(expr string) locksSite { return locksSite{"a.go", "f", expr} }
	for _, c := range []struct {
		name, text string
		sites      []locksSite
		want       string // in the one fault; "" is none
	}{
		{"sound, with fewer takes than its rows", good, []locksSite{a("x"), a("y")}, ""},
		{"six fields", good + "l\tp\ts\ta.go\tf\tw\n", nil, "line 5: "},
		{"an empty field", good + "l\tp\t\ta.go\tf\tw\t1\n", nil, "line 5: "},
		{"n no whole number", good + "l\tp\ts\ta.go\tf\tw\t0\n", nil, "line 5: "},
		{"a repeated row", good + "m\tp\ts\ta.go\tf\tx\t3\n", nil, "line 5 repeats the file, function and expr of line 2"},
		{"a wrong count", strings.Replace(good, "# 2", "# 3", 1), nil, "the header says 3 lock files, the rows name 2"},
		{"no count", strings.Replace(good, "# 2 lock files", "#", 1), nil, "the header says no count"},
		{"a take with no row", good, []locksSite{a("w")}, `"a.go\tf\tw" 1 time(s), its row says 0`},
		{"a take more than the row's n", good, []locksSite{a("x"), a("x")}, `"a.go\tf\tx" 2 time(s), its row says 1`},
	} {
		rows, faults := locksRows(c.text)
		faults = append(faults, locksMissing(c.sites, rows)...)
		if c.want == "" && len(faults) != 0 || c.want != "" && (len(faults) != 1 || !strings.Contains(faults[0], c.want)) {
			t.Errorf("%s: got faults %q, want one with %q", c.name, faults, c.want)
		}
	}
}

// If code takes a lock that docs/port/locks.tsv has no row for, or more often than its row says, or the
// list has a fault of its own, this goes red with the row to add.
func TestLockListMatchesTheCode(t *testing.T) {
	root, module := moduleRoot(t)
	text, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(locksFile)))
	if err != nil {
		t.Fatal(err)
	}
	sites, err := locksScan(root, module)
	if err != nil {
		t.Fatal(err)
	}
	if len(sites) == 0 {
		t.Fatal("the scan finds no take site in the module")
	}
	for _, s := range sites {
		t.Logf("takes a lock: %s", s.key())
	}
	rows, faults := locksRows(string(text))
	for _, f := range append(faults, locksMissing(sites, rows)...) {
		t.Errorf("%s: %s", locksFile, f)
	}
}
