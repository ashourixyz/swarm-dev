package plugin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// installData is testdata/install.json: what the bash and Python of plugin_installed, installed_path,
// LATEST_URL and release_path gave on each case, recorded before the port deletes them. Its how field
// says how.
const installData = "install.json"

// The stand-ins install.json's lines hold for the case's own paths.
const (
	installFileMark = "{file}"
	installRootMark = "{root}"
)

// installUnset is what plugin_installed's case set PLUGIN's marketplace and MARKETPLACE to before the call.
const installUnset = "unset"

// installRecord is install.json.
type installRecord struct {
	Installed   []installedCase   `json:"installed"`
	InstallPath []installPathCase `json:"install_path"`
	LatestURL   []latestURLCase   `json:"latest_url"`
	Layout      []layoutEntry     `json:"layout"`
	ReleasePath []releasePathCase `json:"release_path"`
}

// installedFile is a case's installed_plugins.json: Text, or no file when Text is null, or a folder.
type installedFile struct {
	Text   *string `json:"text"`
	Folder bool    `json:"folder"`
}

// installedCase is plugin_installed on one file, and PLUGIN, MARKETPLACE and PLUGIN_WHY after.
type installedCase struct {
	Why    string `json:"why"`
	Name   string `json:"name"`
	Cached bool   `json:"cached"`
	installedFile
	Want struct {
		Code        int    `json:"code"`
		Plugin      string `json:"plugin"`
		Marketplace string `json:"marketplace"`
		PluginWhy   string `json:"plugin_why"`
	} `json:"want"`
}

// installPathCase is installed_path on one file and ID, and its exit code and stdout.
type installPathCase struct {
	Why string `json:"why"`
	ID  string `json:"id"`
	installedFile
	Want struct {
		Code int    `json:"code"`
		Out  string `json:"out"`
	} `json:"want"`
}

// installReadRecord reads install.json, failing the test on a section with no case.
func installReadRecord(t *testing.T) installRecord {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(testdata, installData))
	if err != nil {
		t.Fatal(err)
	}
	var r installRecord
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if len(r.Installed) == 0 || len(r.InstallPath) == 0 || len(r.LatestURL) == 0 || len(r.ReleasePath) == 0 {
		t.Fatalf("%s has a section with no case", installData)
	}
	return r
}

// installPut makes f's installed_plugins.json under a new temp folder and returns its path.
func installPut(t *testing.T, f installedFile) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "plugins", "installed_plugins.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	switch {
	case f.Folder:
		err := os.Mkdir(path, 0o755)
		if err != nil {
			t.Fatal(err)
		}
	case f.Text != nil:
		if err := os.WriteFile(path, []byte(*f.Text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

// TestInstalledAsPluginInstalledAnswered: on each recorded case, Installed leaves PLUGIN, MARKETPLACE and
// PLUGIN_WHY as plugin_installed did, with its exit code. If someone counts a project-scope entry, an
// ID with another plugin part or no marketplace, a value that is no list, or reads a cached copy's file,
// the case for it goes red.
func TestInstalledAsPluginInstalledAnswered(t *testing.T) {
	for _, c := range installReadRecord(t).Installed {
		t.Run(c.Why, func(t *testing.T) {
			file := installPut(t, c.installedFile)
			id, why, ok := Installed(store.Files{}, file, c.Name, c.Cached)
			code, plugin, market := 1, c.Name+idSep+installUnset, installUnset
			if ok {
				code = 0
			}
			if id != "" {
				plugin, market = id, id[strings.Index(id, idSep)+len(idSep):]
			}
			got := [4]any{code, plugin, market, strings.ReplaceAll(why, file, installFileMark)}
			want := [4]any{c.Want.Code, c.Want.Plugin, c.Want.Marketplace, c.Want.PluginWhy}
			if got != want {
				t.Errorf("Installed gives exit, PLUGIN, MARKETPLACE, PLUGIN_WHY %q; plugin_installed gave %q", got, want)
			}
		})
	}
}

// TestInstallPathAsInstalledPathAnswered: on each recorded case, InstallPath gives installed_path's exit
// code and line. If someone matches the ID by prefix, takes a project entry, or changes a why line or
// which shape of file cannot be read, the case for it goes red.
func TestInstallPathAsInstalledPathAnswered(t *testing.T) {
	for _, c := range installReadRecord(t).InstallPath {
		t.Run(c.Why, func(t *testing.T) {
			file := installPut(t, c.installedFile)
			out, ok := InstallPath(store.Files{}, file, c.ID)
			code := 1
			if ok {
				code = 0
			}
			out = strings.ReplaceAll(out, file, installFileMark)
			if code != c.Want.Code || out != c.Want.Out {
				t.Errorf("InstallPath gives exit %d and %q; installed_path gave exit %d and %q", code, out, c.Want.Code, c.Want.Out)
			}
		})
	}
}
