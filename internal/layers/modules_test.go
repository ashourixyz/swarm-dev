package layers

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/stable"
)

// modulesFile names the modules a binary may link, one path a line, # for a comment.
const modulesFile = "internal/layers/modules.txt"

// modulesSwarm is the one program that may link a module.
const modulesSwarm = "cmd/swarm"

// modulesTestMain is a package every test binary's generated main imports, and no program may.
const modulesTestMain = "testing/internal/testdeps"

// modulesPackage is one package as go list prints it. Module is nil for a standard package alone.
type modulesPackage struct {
	ImportPath, Name, ForTest string
	Standard                  bool
	Deps                      []string
	Module                    *struct {
		Path, Dir string
		Main      bool
		Replace   *struct{ Path string }
	}
}

// modulesNamed is the module paths in the text of modulesFile.
func modulesNamed(text string) []string {
	var named []string
	for line := range strings.Lines(text) {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line != "" {
			named = append(named, line)
		}
	}
	return named
}

// modulesList is every package that the programs and the tests of the module at root link on platform, an
// <os>/<arch>. It lists them without cgo, as scripts/build.sh builds, and with it, as a go build or a go
// test in a checkout may, so a package both link is there twice.
func modulesList(root, platform string) ([]modulesPackage, error) {
	goos, goarch, _ := strings.Cut(platform, "/")
	var pkgs []modulesPackage
	for _, cgo := range []string{"0", "1"} {
		cmd := exec.Command("go", "list", "-deps", "-test", "-json=ImportPath,Name,ForTest,Standard,Deps,Module", "./...")
		cmd.Dir = root
		cmd.Env = append(cmd.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED="+cgo)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list for %s: %w: %s", platform, err, stderr.Bytes())
		}
		if len(out) == 0 {
			return nil, fmt.Errorf("go list for %s printed no package: %s", platform, stderr.Bytes())
		}
		for dec := json.NewDecoder(bytes.NewReader(out)); ; {
			var p modulesPackage
			if err := dec.Decode(&p); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return nil, fmt.Errorf("go list for %s: %w", platform, err)
			}
			if !p.Standard && p.Module == nil {
				return nil, fmt.Errorf("go list for %s gives %s no module", platform, p.ImportPath)
			}
			pkgs = append(pkgs, p)
		}
	}
	return pkgs, nil
}

// modulesCheck judges what the module named module, at root, links on platform. It gives a finding for each
// module named leaves out, each that a replace, go.work or vendor/ can have put other code under, and each
// that a program but modulesSwarm links. links is the modules of each program, by its path under root.
func modulesCheck(root, module, platform string, named []string) (found []string, links map[string][]string, err error) {
	pkgs, err := modulesList(root, platform)
	if err != nil {
		return nil, nil, err
	}
	from := map[string]string{} // import path to its module, for the packages of other modules
	for _, p := range pkgs {
		if p.Standard || p.Module.Path == module {
			continue
		}
		m := p.Module
		from[p.ImportPath] = m.Path
		if !slices.Contains(named, m.Path) {
			found = append(found, fmt.Sprintf("%s is linked on %s, and %s does not name it", m.Path, platform, modulesFile))
		}
		// go.work makes a folder's module a main one, and a module in vendor/ has no Dir.
		if m.Replace != nil || m.Main || m.Dir == "" {
			found = append(found, fmt.Sprintf("%s is linked on %s from a replace, go.work or vendor/, which can put other code under its name", m.Path, platform))
		}
	}
	links = map[string][]string{}
	for _, p := range pkgs {
		if p.Name != "main" || p.ForTest != "" || slices.Contains(p.Deps, modulesTestMain) {
			continue // no program, or a test's build of one
		}
		program := relTo(module, p.ImportPath)
		linked := links[program]
		for _, dep := range p.Deps {
			if m, ok := from[dep]; ok {
				linked = append(linked, m)
			}
		}
		slices.Sort(linked)
		links[program] = slices.Compact(linked)
	}
	for program, linked := range links {
		for _, m := range linked {
			if program != modulesSwarm {
				found = append(found, fmt.Sprintf("%s links %s on %s, and only %s may link a module", program, m, platform, modulesSwarm))
			}
		}
	}
	slices.Sort(found)
	return slices.Compact(found), links, nil
}

// If a binary or a test links a module modules.txt does not name, or one whose code is swapped under its name, on a
// platform we release for, or a program but cmd/swarm links any: this goes red. It logs what each links.
func TestLinkedModules(t *testing.T) {
	root, module := moduleRoot(t)
	text, err := os.ReadFile(filepath.Join(root, modulesFile))
	if err != nil {
		t.Fatal(err)
	}
	list, err := exec.Command(filepath.Join(root, "scripts", "build.sh"), "--list").Output()
	if err != nil {
		t.Fatalf("scripts/build.sh --list: %v", err)
	}
	contract, err := stable.ParseContract(list)
	if err != nil {
		t.Fatal(err)
	}
	platforms := map[string]bool{}
	for _, asset := range contract.Assets {
		platforms[asset.Platform] = true
	}
	for _, platform := range slices.Sorted(maps.Keys(platforms)) {
		found, links, err := modulesCheck(root, module, platform, modulesNamed(string(text)))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range found {
			t.Error(f)
		}
		for _, program := range []string{"cmd/boardonly", "cmd/ghshim", "cmd/releaseplan", modulesSwarm} {
			if _, ok := links[program]; !ok {
				t.Errorf("go list for %s lists no program %s", platform, program)
			}
		}
		for _, program := range slices.Sorted(maps.Keys(links)) {
			linked := strings.Join(links[program], " ")
			if linked == "" {
				linked = "no module"
			}
			t.Logf("%s on %s links %s", program, platform, linked)
		}
	}
}

// modulesPlatform is the fixtures' platform. No machine that runs the tests is one, so a check that left
// GOOS or GOARCH to the machine misses the file made for it.
const modulesPlatform = "windows/386"

// On a module made here, over a module proxy made here: if the check stops seeing one of these links, its
// case goes red.
func TestLinkedModulesFindings(t *testing.T) {
	const (
		named     = "package main\n\nimport _ \"example.com/named\"\n"
		other     = "package main\n\nimport _ \"example.com/other\"\n"
		program   = "package main\n\nfunc main() {}\n"
		unnamed   = "example.com/other is linked on " + modulesPlatform + ", and " + modulesFile + " does not name it"
		swapped   = "example.com/named is linked on " + modulesPlatform + " from a replace, go.work or vendor/, which can put other code under its name"
		smallOnly = " links example.com/named on " + modulesPlatform + ", and only cmd/swarm may link a module"
	)
	modulesProxy(t, "example.com/named", "example.com/other")
	for _, c := range []struct {
		name   string
		files  map[string]string // beside go.mod and cmd/swarm/main.go
		gomod  string            // go.mod's lines after its go line
		vendor bool
		want   []string
	}{
		{name: "a named module", files: map[string]string{"cmd/swarm/a.go": named}},
		{name: "an unnamed module", files: map[string]string{"cmd/swarm/a.go": other}, want: []string{unnamed}},
		{name: "an unnamed module a test imports", files: map[string]string{"cmd/swarm/a_test.go": other}, want: []string{unnamed}},
		{name: "an unnamed module one platform imports", files: map[string]string{"cmd/swarm/a_windows_386.go": other}, want: []string{unnamed}},
		{name: "an unnamed module cgo imports", files: map[string]string{"cmd/swarm/a.go": "//go:build cgo\n\n" + other}, want: []string{unnamed}},
		{name: "an unnamed module a build without cgo imports", files: map[string]string{"cmd/swarm/a.go": "//go:build !cgo\n\n" + other}, want: []string{unnamed}},
		{name: "a named module a folder replaces", gomod: "replace example.com/named => ./local\n",
			files: map[string]string{"cmd/swarm/a.go": named, "local/go.mod": "module example.com/named\n", "local/a.go": "package named\n"}, want: []string{swapped}},
		{name: "a named module go.work takes from a folder",
			files: map[string]string{"cmd/swarm/a.go": named, "local/go.mod": "module example.com/named\n", "local/a.go": "package named\n",
				"go.work": "go 1.24\n\nuse (\n\t.\n\t./local\n)\n"}, want: []string{swapped}},
		{name: "a named module in vendor", files: map[string]string{"cmd/swarm/a.go": named}, vendor: true, want: []string{swapped}},
		{name: "a named module the small programs link",
			files: map[string]string{"cmd/swarm/a.go": named, "cmd/ghshim/main.go": program, "cmd/ghshim/a.go": "package main\n\nimport _ \"example.com/m/cmd/ghshim/shim\"\n",
				"cmd/ghshim/shim/a.go":  "package shim\n\nimport _ \"example.com/named\"\n",
				"cmd/boardonly/main.go": program, "cmd/boardonly/a.go": named, "cmd/releaseplan/main.go": program, "cmd/releaseplan/a.go": named},
			want: []string{"cmd/boardonly" + smallOnly, "cmd/ghshim" + smallOnly, "cmd/releaseplan" + smallOnly}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			modulesWrite(t, root, "go.mod", "module example.com/m\n\ngo 1.24\n"+c.gomod)
			modulesWrite(t, root, "cmd/swarm/main.go", program)
			for name, text := range c.files {
				modulesWrite(t, root, name, text)
			}
			modulesGo(t, root, "mod", "tidy")
			if c.vendor {
				modulesGo(t, root, "mod", "vendor")
			}
			found, links, err := modulesCheck(root, "example.com/m", modulesPlatform, modulesNamed("# a comment\n\nexample.com/named # why\n"))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(found, c.want) {
				t.Errorf("findings:\n%s\nwant:\n%s", strings.Join(found, "\n"), strings.Join(c.want, "\n"))
			}
			if _, ok := links[modulesSwarm]; !ok {
				t.Errorf("the programs are %q; want %s among them", slices.Sorted(maps.Keys(links)), modulesSwarm)
			}
		})
	}
}

// If a go list that fails, prints nothing or names no module passed as a tree that links nothing, the
// check would hold nothing: this goes red.
func TestLinkedModulesListFails(t *testing.T) {
	const gomod = "module example.com/m\n\ngo 1.24\n"
	modulesProxy(t)
	for _, c := range []struct {
		name  string
		files map[string]string
		off   string // GO111MODULE
		want  string
	}{
		{name: "a module go.mod does not require", want: "exit status 1",
			files: map[string]string{"go.mod": gomod, "a.go": "package a\n\nimport _ \"example.com/other\"\n"}},
		{name: "no package", want: "printed no package", files: map[string]string{"go.mod": gomod}},
		{name: "no module", want: "no module", files: map[string]string{"a.go": "package a\n"}, off: "off"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("GO111MODULE", c.off)
			root := t.TempDir()
			for name, text := range c.files {
				modulesWrite(t, root, name, text)
			}
			found, links, err := modulesCheck(root, "example.com/m", modulesPlatform, nil)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("the error is %v, findings %q, programs %v; want an error that says %q", err, found, links, c.want)
			}
		})
	}
}

// modulesProxy serves v1.0.0 of each module, one empty package, from a folder, and has go read modules
// from there alone, with a cache and settings of its own.
func modulesProxy(t *testing.T, modules ...string) {
	t.Helper()
	proxy := t.TempDir()
	for _, module := range modules {
		gomod := "module " + module + "\n"
		var archive bytes.Buffer
		zipped := zip.NewWriter(&archive)
		for name, text := range map[string]string{"go.mod": gomod, "a.go": "package " + module[strings.LastIndex(module, "/")+1:] + "\n"} {
			w, err := zipped.Create(module + "@v1.0.0/" + name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(w, text); err != nil {
				t.Fatal(err)
			}
		}
		if err := zipped.Close(); err != nil {
			t.Fatal(err)
		}
		at := module + "/@v/"
		modulesWrite(t, proxy, at+"list", "v1.0.0\n")
		modulesWrite(t, proxy, at+"v1.0.0.info", `{"Version":"v1.0.0"}`)
		modulesWrite(t, proxy, at+"v1.0.0.mod", gomod)
		modulesWrite(t, proxy, at+"v1.0.0.zip", archive.String())
	}
	for key, value := range map[string]string{
		"GOPROXY": "file://" + filepath.ToSlash(proxy), "GOMODCACHE": t.TempDir(), "GOSUMDB": "off", "GOENV": "off",
		"GOFLAGS": "-modcacherw", // so t.TempDir can remove the cache
		"GOWORK":  "", "GO111MODULE": "", "GOPRIVATE": "", "GONOPROXY": "",
	} {
		t.Setenv(key, value)
	}
}

// modulesWrite writes the file name, a slash path, under root.
func modulesWrite(t *testing.T, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// modulesGo runs go in root.
func modulesGo(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %q: %v\n%s", args, err, out)
	}
}
