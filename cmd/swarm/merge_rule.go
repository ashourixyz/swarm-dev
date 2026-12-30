package main

// mergeSetting is the setting conductStop (conduct.go) reads.
const mergeSetting = "merge"

// frameSetting is the value of setting key as the frame handed it over, or "" when it did not.
func frameSetting(f frame, key string) string {
	for _, s := range f.settings {
		if s.key == key {
			return s.value
		}
	}
	return ""
}
