package outsidejob

import "strings"

// execStart starts the one line of systemd's service file that JobArgs reads.
const execStart = "ExecStart="

// JobArgs reads back what the job runs from text, the first of JobFiles as Files writes it: the program,
// RunCommand, the plugin's id and the path of Claude Code's installed_plugins.json. It gives false for any
// other text.
func JobArgs(mac bool, text string) ([]string, bool) {
	args := serviceArgs(text)
	if mac {
		args = plistArgs(text)
	}
	return args, len(args) == 4 && args[1] == RunCommand
}

// plistText undoes xmlText.
var plistText = strings.NewReplacer("&amp;", "&", "&lt;", "<", "&gt;", ">")

// plistArgs is the plist's one array, which plist writes with a <string> on each line.
func plistArgs(text string) []string {
	_, array, _ := strings.Cut(text, "<array>\n")
	array, _, _ = strings.Cut(array, "</array>")
	var args []string
	for line := range strings.Lines(array) {
		if arg, found := strings.CutPrefix(strings.TrimSpace(line), "<string>"); found {
			args = append(args, plistText.Replace(strings.TrimSuffix(arg, "</string>")))
		}
	}
	return args
}

// JobVar reads back one variable of the job's environment from the same text, and whether the job sets it.
func JobVar(mac bool, text, name string) (string, bool) {
	if mac {
		_, rest, set := strings.Cut(text, "\t\t<key>"+name+"</key>\n\t\t<string>")
		value, _, _ := strings.Cut(rest, "</string>")
		return plistText.Replace(value), set
	}
	for line := range strings.Lines(text) {
		if words, found := strings.CutPrefix(line, `Environment="`+name+"="); found {
			return strings.ReplaceAll(unquote(`"` + words)[0], "%%", "%"), true
		}
	}
	return "", false
}

// serviceArgs undoes unitWord for ExecStart's first word, and unitArg for each word after it.
func serviceArgs(text string) []string {
	for line := range strings.Lines(text) {
		words, found := strings.CutPrefix(strings.TrimSuffix(line, "\n"), execStart)
		if !found {
			continue
		}
		args := unquote(words)
		for i := range args {
			args[i] = strings.ReplaceAll(args[i], "%%", "%")
			if i > 0 {
				args[i] = strings.ReplaceAll(args[i], "$$", "$")
			}
		}
		return args
	}
	return nil
}

// unquote gives the words of s, each in double quotes, with a backslash before a quote or a backslash
// taken out. What stands outside the quotes is dropped.
func unquote(s string) []string {
	var words []string
	var word strings.Builder
	in, escaped := false, false
	for _, r := range s {
		switch {
		case escaped:
			word.WriteRune(r)
			escaped = false
		case in && r == '\\':
			escaped = true
		case r == '"':
			if in {
				words = append(words, word.String())
				word.Reset()
			}
			in = !in
		case in:
			word.WriteRune(r)
		}
	}
	return words
}
