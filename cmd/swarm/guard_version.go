package main

import (
	"path/filepath"

	"github.com/redscaresu/swarm-dev/internal/iface"
	"github.com/redscaresu/swarm-dev/internal/pyjson"
)

// guardVersionManifest is the plugin.json the merge guard's version= comes from, under the plugin root.
var guardVersionManifest = filepath.Join(".claude-plugin", "plugin.json")

// guardVersion is the hook's version_field: root's plugin.json read through s and decoded by
// pyjson.Decode, which refuses text that is not UTF-8 as open(encoding="utf-8") and json.load do,
// and its version when the top level is an object and version a string, a repeated key's last. The
// version is given as it is, its LFs and spaces kept, a lone surrogate as pyjson holds it; the caller
// applies FIELD to version=<it>. It is "" when the file cannot be read or decoded, or holds no string
// version, and for an empty one, whose version= FIELD drops.
func guardVersion(s iface.Store, root string) string {
	data, err := s.ReadFile(filepath.Join(root, guardVersionManifest))
	if err != nil {
		return ""
	}
	v, err := pyjson.Decode(data)
	if err != nil {
		return ""
	}
	o, _ := v.(pyjson.Object)
	version, _ := o.Get("version")
	text, _ := version.(string)
	return text
}
