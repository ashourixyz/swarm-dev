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

// upgradeEnvTestLits is each SWARM_ string literal of the binary's Go files but its tests, by file.
func upgradeEnvTestLits(t *testing.T) map[string][]string {
	t.Helper()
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
	return lits
}

// If a SWARM_ name upgrade reads were named in another Go file of the binary, as status's read of the
// read bound once was, a change to it in one file would leave the other reading the old name: this
// goes red, naming the file. A literal that starts with one of the names (NAME=value) counts too.
func TestUpgradeEnvNamesStayHere(t *testing.T) {
	lits := upgradeEnvTestLits(t)
	names := lits["upgrade_env.go"]
	for _, want := range []string{"SWARM_UPGRADE_WAIT_MS", "SWARM_UPGRADE_GRACE_MS", "SWARM_UPGRADE_READ_MS", "SWARM_UPGRADE_STOP_MS", "SWARM_UPGRADE_WORKER"} {
		if !strings.Contains(" "+strings.Join(names, " ")+" ", " "+want+" ") {
			t.Errorf("upgrade_env.go does not name %s", want)
		}
	}
	for file, vs := range lits {
		if file == "upgrade_env.go" {
			continue
		}
		for _, v := range vs {
			for _, n := range names {
				if v == n || strings.HasPrefix(v, n+"=") {
					t.Errorf("%s names %s, which upgrade_env.go holds", file, v)
				}
			}
		}
	}
	for _, file := range []string{"upgrade.go", "upgrade_status.go", "upgrade_start.go"} {
		if len(lits[file]) > 0 {
			t.Errorf("%s names %q: a SWARM_ name upgrade reads goes in upgrade_env.go", file, lits[file])
		}
	}
}

// If a bound read past bash's rules (READ_MS under its floor, or a word; GRACE_MS a word) stood, or the
// stop bound read a word, this goes red.
func TestUpgradeEnvReadsAsBash(t *testing.T) {
	cases := []struct {
		env         map[string]string
		grace, stop int64
		read        int
		worker      bool
	}{
		{map[string]string{}, upgradeEnvGraceDefault, 120000, upgradeEnvReadDefault, false},
		{map[string]string{upgradeEnvGraceMs: "200", upgradeEnvReadMs: "2500", upgradeEnvStopMs: "5", upgradeEnvWorker: "1"}, 200, 5, 2500, true},
		{map[string]string{upgradeEnvGraceMs: "x", upgradeEnvReadMs: "999", upgradeEnvStopMs: "0"}, upgradeEnvGraceDefault, 120000, upgradeEnvReadDefault, false},
		{map[string]string{upgradeEnvReadMs: "01000", upgradeEnvStopMs: "1e3", upgradeEnvWorker: "yes"}, upgradeEnvGraceDefault, 120000, upgradeEnvReadDefault, false},
	}
	for _, c := range cases {
		e := upgradeEnvRead(c.env)
		if e.graceMs != c.grace || e.stopMsValue() != c.stop || e.readMs != c.read || e.worker != c.worker {
			t.Errorf("upgradeEnvRead(%v) = grace %d, stop %d, read %d, worker %v; want %d, %d, %d, %v",
				c.env, e.graceMs, e.stopMsValue(), e.readMs, e.worker, c.grace, c.stop, c.read, c.worker)
		}
	}
}
