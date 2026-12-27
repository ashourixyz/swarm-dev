package store

import (
	"errors"
	"io/fs"
	"reflect"
	"syscall"
	"time"
)

// atimeFields name the access time in syscall.Stat_t on the OSes the binary is built for: Atim on
// Linux, Atimespec on darwin. The module holds no per-OS files that declare a name, as its source scans
// would read two like-named functions as one package declaring a name twice, so accessTime finds the
// field by name.
var atimeFields = []string{"Atim", "Atimespec"}

// errNoAccessTime says a stat gave no access time accessTime can read.
var errNoAccessTime = errors.New("the stat holds no access time this OS's syscall.Stat_t names")

// accessTime returns info's access time to the nanosecond, from the *syscall.Stat_t os.Stat gives,
// or errNoAccessTime when info holds none, so KeepMeta never sets a time it did not read.
func accessTime(info fs.FileInfo) (time.Time, error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return time.Time{}, errNoAccessTime
	}
	v := reflect.ValueOf(st).Elem()
	for _, name := range atimeFields {
		field := v.FieldByName(name)
		if !field.IsValid() {
			continue
		}
		if ts, ok := field.Interface().(syscall.Timespec); ok {
			return time.Unix(ts.Unix()), nil
		}
	}
	return time.Time{}, errNoAccessTime
}
