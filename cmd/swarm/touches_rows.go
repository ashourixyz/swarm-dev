package main

// reposDirKey is the setting that names the folder a story's repo: checkout lives in.
const reposDirKey = "repos_dir"

// setting is the value the frame hands over for key, or "" when it hands none.
func (f frame) setting(key string) string {
	for _, s := range f.settings {
		if s.key == key {
			return s.value
		}
	}
	return ""
}
