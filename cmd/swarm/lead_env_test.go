package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// If a SWARM_ name the form reads were named in any other Go file of the binary, a change to it in one
// file would leave the other reading the old name: this goes red, naming the file.
func TestLeadEnvNamesStayHere(t *testing.T) {
	names := map[string]bool{}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	lits := map[string][]string{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(n ast.Node) bool {
			if b, ok := n.(*ast.BasicLit); ok && b.Kind == token.STRING {
				if v, err := strconv.Unquote(b.Value); err == nil && strings.HasPrefix(v, "SWARM_") {
					lits[file] = append(lits[file], v)
				}
			}
			return true
		})
	}
	for _, v := range lits["lead_env.go"] {
		names[v] = true
	}
	if len(names) == 0 {
		t.Fatal("lead_env.go names no SWARM_ variable")
	}
	for file, vs := range lits {
		for _, v := range vs {
			if file != "lead_env.go" && names[v] {
				t.Errorf("%s names %s, which lead_env.go holds", file, v)
			}
		}
	}
	for _, file := range []string{"lead_wait.go", "wait.go"} {
		if len(lits[file]) > 0 {
			t.Errorf("%s names %q: a SWARM_ name the form reads goes in lead_env.go", file, lits[file])
		}
	}
}
