package main

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/sqlite"
	"github.com/redscaresu/swarm-dev/internal/adapter/store"
	"github.com/redscaresu/swarm-dev/internal/doctor"
)

// If the PATH lookup starts counting swarm-dev's gh shim as gh, a folder or a file with no execute bit
// as a program, or stops reading past the first folder, doctor says ok for a program that cannot run,
// and this goes red.
func TestOnPath(t *testing.T) {
	root := t.TempDir()
	shim, plain, later := filepath.Join(root, "gh-shim"), filepath.Join(root, "plain"), filepath.Join(root, "later")
	for _, d := range []string{shim, plain, later, filepath.Join(plain, "adir")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, mode := range map[string]os.FileMode{
		filepath.Join(shim, "gh"):          0o755,
		filepath.Join(plain, "noexec"):     0o644,
		filepath.Join(later, "herdr"):      0o755,
		filepath.Join(later, "codex"):      0o700,
		filepath.Join(later, "notthere-x"): 0o755,
	} {
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	path := strings.Join([]string{"", shim, plain, later}, string(os.PathListSeparator))
	for name, want := range map[string]bool{"gh": false, "noexec": false, "adir": false, "herdr": true, "codex": true, "claude": false} {
		if got := onPath(store.Files{}, path, name); got != want {
			t.Errorf("onPath(%q) = %v, want %v", name, got, want)
		}
	}
}

// If doctor takes any argument but --asked-file <file>, so a typo such as --fix reads as a fix it never
// makes, or its usage line stops naming that one, this goes red. The call fails before any probe, printing
// nothing on stdout.
func TestDoctorArguments(t *testing.T) {
	const want = "swarm: usage: swarm.sh doctor [--asked-file <file>]\n"
	for _, args := range [][]string{{"--fix"}, {"--asked-file"}, {"--fix", "f"}, {"--asked-file", "f", "g"}} {
		got := runFixture(t, handoff(), "", append([]string{"doctor"}, args...)...)
		if got.code != exitUsage || got.stdout != "" || got.stderr != want || len(got.writes) != 0 {
			t.Errorf("doctor %q: code %d, stdout %q, stderr %q, writes %v; want %d, nothing, %q and none", args, got.code, got.stdout, got.stderr, got.writes, exitUsage, want)
		}
	}
}

// If doctor stops reading codex's config.toml (under CODEX_HOME, else HOME's .codex), reads it past
// codexstart.Provider's rules, or stops passing the codex_web setting to the codex line, the line
// names the wrong provider or search and this goes red. PATH holds only codex, so no probe starts.
func TestDoctorCodexProvider(t *testing.T) {
	cases := []struct{ name, config, web, inHome, want string }{
		{"no codex config", "", "live", "",
			"ok: codex: provider not set in config.toml (codex's default), codex_web live: live"},
		{"openai with live", "model_provider = \"openai\"\n", "live", "",
			"ok: codex: provider openai, codex_web live: live"},
		{"bedrock with live turns search off", "model_provider = \"bedrock\"\n", "live", "",
			"ok: codex: provider bedrock, codex_web live: off, as Bedrock cannot search"},
		{"codex_web off", "model_provider = \"openai\"\n", "off", "",
			"ok: codex: provider openai, codex_web off: off"},
		{"HOME's .codex with no CODEX_HOME", "", "live", "model_provider = \"bedrock\"\n",
			"ok: codex: provider bedrock, codex_web live: off, as Bedrock cannot search"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			bin, home, codexHome := filepath.Join(root, "bin"), filepath.Join(root, "home"), filepath.Join(root, "codex")
			for _, d := range []string{bin, filepath.Join(home, ".codex"), codexHome} {
				if err := os.MkdirAll(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			writeExecutable(t, filepath.Join(bin, "codex"), "#!/bin/sh\n")
			t.Setenv("PATH", bin)
			t.Setenv("HOME", home)
			t.Setenv("CLAUDE_CONFIG_DIR", home)
			t.Setenv("CODEX_HOME", codexHome)
			if c.inHome != "" {
				t.Setenv("CODEX_HOME", "")
				if err := os.WriteFile(filepath.Join(home, ".codex", "config.toml"), []byte(c.inHome), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if c.config != "" {
				if err := os.WriteFile(filepath.Join(codexHome, "config.toml"), []byte(c.config), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			env := append(handoff(), "SWARMDEV_CFG_codex=on", "SWARMDEV_SRC_codex=config",
				"SWARMDEV_CFG_codex_web="+c.web, "SWARMDEV_SRC_codex_web=config")
			got := runFixture(t, env, "", "doctor")
			var line string
			for _, l := range strings.Split(got.stdout, "\n") {
				if strings.HasPrefix(l, "ok: codex: ") {
					line = l
				}
			}
			want := c.want + " (a pane codex's search; codex exec review never searches)"
			if line != want {
				t.Errorf("codex line %q, want %q; stdout:\n%s", line, want, got.stdout)
			}
		})
	}
}

// If doctor took one state of the store for another, or stopped giving the store this copy's release, its line
// would name the wrong fix and this goes red. TestDoctorReadsTheMachine holds a project with no store.
func TestDoctorStore(t *testing.T) {
	const newer = "missing: store: .swarm/store.db was written by "
	for _, c := range []struct {
		name, statements string // what is run on a new store; with none, a folder is in the store's place
		journal          string // what its journal holds, none when empty
		want             string // how the line starts
	}{
		{"fine", "CREATE TABLE rows (v TEXT)", "", "ok: store: fine, 8 KB (.swarm/store.db)"},
		{"newer", "PRAGMA user_version = 999; PRAGMA application_id = 60000", "", newer + "swarm-dev 0.60.0, and this is 0.58.1, which does not write to it. Fix: install 0.60.0"},
		{"newer, with this copy's release", "PRAGMA user_version = 999; PRAGMA application_id = 58001", "", newer + "a later build of swarm-dev than this one, and this is 0.58.1,"},
		{"cut short", "CREATE TABLE rows (v TEXT)", "a write left this", "missing: store: .swarm/store.db cannot be read: a write to it was cut short. Fix: none by hand"},
		{"a folder", "", "", "missing: store: .swarm/store.db cannot be read: .swarm/store.db is not a regular file. Fix: see that you may read it"},
	} {
		t.Run(c.name, func(t *testing.T) {
			home, project := t.TempDir(), t.TempDir()
			path := filepath.Join(project, sqlite.File)
			tellWrite(t, filepath.Join(home, readerPluginJSON), `{"name": "swarm-dev", "version": "0.58.1"}`)
			tellMust(t, os.Mkdir(filepath.Dir(path), 0o755))
			if c.statements == "" {
				tellMust(t, os.Mkdir(path, 0o755))
			} else {
				db, err := sql.Open("sqlite", path)
				tellMust(t, err)
				_, err = db.Exec(c.statements)
				tellMust(t, errors.Join(err, db.Close()))
			}
			if c.journal != "" {
				tellWrite(t, path+"-journal", c.journal)
			}
			var line string
			runFunc(t, append(handoff(), envHome+"="+home, envProject+"="+project), "", func(call *call) int {
				for _, r := range doctor.Checks(doctor.Found{Store: doctorStore(call)}) {
					if r.Name == "store" {
						line = r.Line()
					}
				}
				return 0
			})
			if !strings.HasPrefix(line, c.want) {
				t.Errorf("the line is\n%s\nwant one that starts\n%s", line, c.want)
			}
		})
	}
}
