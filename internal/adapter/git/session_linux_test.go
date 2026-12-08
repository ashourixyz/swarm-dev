package git

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ownSession gives the session id of the process it runs in. Linux's syscall package has no Getsid,
// so it reads the session field of /proc/self/stat: the fourth field after the command's closing
// parenthesis, after the state, the parent's pid and the process group.
func ownSession() (int, error) {
	b, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0, err
	}
	s := string(b)
	fields := strings.Fields(s[strings.LastIndex(s, ")")+1:])
	if len(fields) < 4 {
		return 0, fmt.Errorf("/proc/self/stat has no session field: %q", s)
	}
	return strconv.Atoi(fields[3])
}
