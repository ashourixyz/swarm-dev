package store

import (
	"encoding/binary"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/redscaresu/swarm-dev/internal/iface"
)

var _ iface.LoadStore = Files{}

// loadProcFile is where Linux gives its load averages, the 1-minute one first.
const loadProcFile = "/proc/loadavg"

// loadSysctl reads darwin's vm.loadavg, a struct loadavg's bytes. load_darwin.go sets it, as Go's syscall
// has Sysctl there alone; it is nil on Linux, which reads loadProcFile.
var loadSysctl func() (string, error)

// Where darwin's struct loadavg (sys/resource.h) holds the 1-minute average, a 4-byte whole number of
// scale-ths, and that scale, an 8-byte one after the three averages and their padding.
const (
	loadScaleAt = 16
	loadSize    = loadScaleAt + 8
)

// errLoad says this system gave no load average LoadAverage can read.
var errLoad = errors.New("no load average could be read")

// LoadAverage reads vm.loadavg on darwin and /proc/loadavg on Linux, where uptime gets it too. It starts
// no process.
func (Files) LoadAverage() (float64, error) {
	if loadSysctl != nil {
		answer, err := loadSysctl()
		if err != nil {
			return 0, err
		}
		return loadFromSysctl(answer)
	}
	data, err := os.ReadFile(loadProcFile)
	if err != nil {
		return 0, err
	}
	return loadFromProc(string(data))
}

// loadFromProc is the 1-minute load average in /proc/loadavg's text, its first field.
func loadFromProc(text string) (float64, error) {
	first, _, _ := strings.Cut(text, " ")
	avg, err := strconv.ParseFloat(first, 64)
	if err != nil {
		return 0, errLoad
	}
	return avg, nil
}

// loadFromSysctl is the 1-minute load average in vm.loadavg's bytes. Go's Sysctl drops a last zero byte, as
// it reads the answer as a C string, so the scale's top byte may be missing.
func loadFromSysctl(answer string) (float64, error) {
	if len(answer) < loadSize-1 || len(answer) > loadSize {
		return 0, errLoad
	}
	raw := make([]byte, loadSize)
	copy(raw, answer)
	scale := binary.LittleEndian.Uint64(raw[loadScaleAt:])
	if scale == 0 {
		return 0, errLoad
	}
	return float64(binary.LittleEndian.Uint32(raw)) / float64(scale), nil
}
