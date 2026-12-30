package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// execWriteFunc is what one name's functions in a package's tests do: every name they use, whether one
// starts t.Parallel or holds syscall.ForkLock, and each call that writes a file at an executable mode.
type execWriteFunc struct {
	uses             map[string]bool
	parallel, locked bool
	writes           []token.Pos
}

// execWriteMode reports whether e is an octal literal with an executable bit.
func execWriteMode(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT || len(lit.Value) < 2 || lit.Value[0] != '0' {
		return false
	}
	mode, err := strconv.ParseInt(lit.Value, 0, 64)
	return err == nil && mode&0o111 != 0
}

// execWriteRead adds what fd does to fn. A write is a call whose name says so, os.WriteFile or a helper such
// as tidyCmdWrite. A chmod most often puts a folder's mode back, so it does not count: a plain write that a
// chmod then makes a program is not seen.
func execWriteRead(fd *ast.FuncDecl, fn *execWriteFunc) {
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Ident:
			fn.uses[n.Name] = true
			fn.locked = fn.locked || n.Name == "ForkLock"
		case *ast.CallExpr:
			name := ""
			switch f := n.Fun.(type) {
			case *ast.Ident:
				name = f.Name
			case *ast.SelectorExpr:
				name = f.Sel.Name
			}
			fn.parallel = fn.parallel || name == "Parallel"
			if strings.Contains(strings.ToLower(name), "write") && slices.ContainsFunc(n.Args, execWriteMode) {
				fn.writes = append(fn.writes, n.Pos())
			}
		}
		return true
	})
}

// execWriteFinds gives the calls in one package's test files that write a program with no hold on
// syscall.ForkLock, in a function a parallel test reaches. It follows names, not types, so a method
// counts for every method of its name. It does not see a mode held in a variable or a helper of another
// package.
func execWriteFinds(files []*ast.File) []token.Pos {
	funcs := map[string]*execWriteFunc{}
	for _, file := range files {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if funcs[fd.Name.Name] == nil {
				funcs[fd.Name.Name] = &execWriteFunc{uses: map[string]bool{}}
			}
			execWriteRead(fd, funcs[fd.Name.Name])
		}
	}
	var finds []token.Pos
	seen := map[string]bool{}
	var walk func(name string)
	walk = func(name string) {
		fn := funcs[name]
		if fn == nil || seen[name] {
			return
		}
		seen[name] = true
		if !fn.locked {
			finds = append(finds, fn.writes...)
		}
		for use := range fn.uses {
			walk(use)
		}
	}
	for name, fn := range funcs {
		if fn.parallel {
			walk(name)
		}
	}
	slices.Sort(finds)
	return finds
}

// If a parallel test in any package writes a program without writeExecutable's lock, or its like, Linux
// can refuse the program's exec with "text file busy" (writeExecutable says why), and this goes red. A
// second, locked write of the same file does not help: the child still holds the first write's fd.
func TestParallelTestsWriteProgramsUnderForkLock(t *testing.T) {
	t.Parallel()
	fset, dirs, root := token.NewFileSet(), map[string][]*ast.File{}, tellRepo(t)
	for _, top := range []string{"cmd", "internal"} {
		tellMust(t, filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && d.Name() == "testdata" {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, "_test.go") {
				return nil
			}
			file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
			dirs[filepath.Dir(path)] = append(dirs[filepath.Dir(path)], file)
			return err
		}))
	}
	if len(dirs[filepath.Join(root, "cmd", "swarm")]) == 0 {
		t.Fatal("read no test file of cmd/swarm")
	}
	for _, dir := range slices.Sorted(maps.Keys(dirs)) {
		for _, pos := range execWriteFinds(dirs[dir]) {
			t.Errorf("%s: a parallel test reaches this write of a program: hold syscall.ForkLock for every write of it, as writeExecutable does", fset.Position(pos))
		}
	}
}

// If the check stops following a helper, counts a serial test's write, a locked one or a folder's mode, or
// passes a helper given the mode, this goes red.
func TestExecWriteFinds(t *testing.T) {
	t.Parallel()
	const src = `package p
func inParallel(t *testing.T) { t.Parallel(); help(t); locked(t); os.MkdirAll(d, 0o755); os.Chmod(d, 0o700) }
func help(t *testing.T) {
	os.WriteFile(p, b, 0o755)
	write(p, b, 0755)
	os.WriteFile(p, b, 0o644)
}
func locked(t *testing.T) { syscall.ForkLock.RLock(); os.WriteFile(p, b, 0o755); syscall.ForkLock.RUnlock() }
func serial(t *testing.T) { os.WriteFile(p, b, 0o755) }
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p_test.go", src, parser.SkipObjectResolution)
	tellMust(t, err)
	var lines []int
	for _, pos := range execWriteFinds([]*ast.File{file}) {
		lines = append(lines, fset.Position(pos).Line)
	}
	if want := []int{4, 5}; !slices.Equal(lines, want) {
		t.Errorf("the check found writes on lines %v, want %v", lines, want)
	}
}
