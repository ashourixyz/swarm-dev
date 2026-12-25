package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/redscaresu/swarm-dev/internal/adapter/store"
)

// guardVersionRoot is a plugin root whose plugin.json holds text.
func guardVersionRoot(t *testing.T, text string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".claude-plugin"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, guardVersionManifest), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

// Each want is what the hook's version_field gave (python3 3.9.6) for the same plugin.json, as
// version=<want>, or nothing for "": "" also stands for its version=, which FIELD drops, for an empty
// version. If guardVersion stripped a trailing LF or a space as readVersion does, took a repeated key's
// first value, read a number, a manifest that is not UTF-8 or one with a BOM, or kept a value after
// text that is not JSON, a case goes red.
func TestGuardVersion(t *testing.T) {
	folder := t.TempDir()
	if err := os.MkdirAll(filepath.Join(folder, guardVersionManifest), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, json, want string }{
		{"a version", `{"version": "0.48.10"}`, "0.48.10"},
		{"not JSON", `{"version": `, ""},
		{"no version", `{"name": "swarm-dev"}`, ""},
		{"a number", `{"version": 1.0}`, ""},
		{"NaN", `{"version": NaN}`, ""},
		{"null", `{"version": null}`, ""},
		{"1.0 then an escaped LF, kept", `{"version": "1.0\n"}`, "1.0\n"},
		{"1.0 then a raw CR, refused", "{\"version\": \"1.0\r\"}", ""},
		{"a space inside, kept", `{"version": "1.0 beta"}`, "1.0 beta"},
		{"an empty version", `{"version": ""}`, ""},
		{"1.0 then an escaped e-acute", `{"version": "1.0\u00e9"}`, "1.0\u00e9"},
		{"1.0 then a raw e-acute", "{\"version\": \"1.0\u00e9\"}", "1.0\u00e9"},
		{"a repeated key: the last", `{"version": "1.0", "version": "2.0"}`, "2.0"},
		{"a byte that is not UTF-8", "{\"version\": \"1.0\xff\"}", ""},
		{"a UTF-8 byte order mark", "\xef\xbb\xbf{\"version\": \"1.0\"}", ""},
		{"text after the object", `{"version": "1.0"} x`, ""},
		{"CRLF line ends", "{\"version\":\r\n \"1.0\"}\r\n", "1.0"},
		{"a list", `["version"]`, ""},
		{"a string", `"1.0"`, ""},
	} {
		if got := guardVersion(store.Files{}, guardVersionRoot(t, c.json)); got != c.want {
			t.Errorf("%s: guardVersion over %q = %q, want %q", c.name, c.json, got, c.want)
		}
	}
	for name, root := range map[string]string{"no plugin.json": t.TempDir(), "a folder in plugin.json's place": folder} {
		if got := guardVersion(store.Files{}, root); got != "" {
			t.Errorf("%s: guardVersion = %q, want \"\"", name, got)
		}
	}
}
