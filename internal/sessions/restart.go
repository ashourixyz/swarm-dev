package sessions

import "fmt"

// TookPrompt is lifecycle.sh's restart_took scan over the session log at path: true when one of its
// lines is a JSON object whose type is "user", with no isSidechain set (a Task subagent's entry), that
// IsPrompt counts as a prompt: the session's brief, or a later prompt, landed. Lines are read in order,
// as Python's text mode reads them (bad bytes as U+FFFD), and a line that is no JSON object is
// skipped. A path of "" is no log, and false. Its error is the read's, for a log that cannot be read,
// or IsPrompt's or a line nested past pyjson's limit, met before any prompt: where the inline Python
// raised and so exited non-zero. Each error goes with false.
func (s Sessions) TookPrompt(path string) (bool, error) {
	if path == "" {
		return false, nil
	}
	data, err := s.Store.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("sessions: cannot read the session log %s: %w", path, err)
	}
	for _, l := range textLines(data) {
		d, err := entry(l)
		if err != nil {
			return false, err
		}
		if d == nil || !isText(get(d, "type"), "user") || truthy(get(d, "isSidechain")) {
			continue
		}
		p, err := IsPrompt(d)
		if err != nil || p {
			return p, err
		}
	}
	return false, nil
}
