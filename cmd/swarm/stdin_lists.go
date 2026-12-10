package main

import (
	"fmt"
	"io"
	"strings"
)

// stdinListsSep is the byte bash puts between two lists it hands an entry on stdin. Neither a bash
// variable nor JSON text can hold a NUL byte, so no list holds one and the split is exact.
const stdinListsSep = "\x00"

// stdinLists reads the n lists bash hands an entry on stdin, as `printf '%s\0%s' "$a" "$b"` writes
// them: each list's text as read, with stdinListsSep between two lists. On stdin a list of any size
// reaches the entry, where Linux refuses an argument or a variable past 131,072 bytes. It fails when
// stdin cannot be read or holds another number of lists.
func stdinLists(r io.Reader, n int) ([]string, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("reading the lists on stdin: %w", err)
	}
	lists := strings.Split(string(b), stdinListsSep)
	if len(lists) != n {
		return nil, fmt.Errorf("stdin held %d list(s), where %d were wanted", len(lists), n)
	}
	return lists, nil
}
