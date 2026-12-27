package iface

// LoadStore is the Store with one more method, which status's and next's run-times row needs
// (internal/runtimes). It sits in its own file, so the Store in iface.go is unchanged.
// internal/adapter/store's Files implements it.
type LoadStore interface {
	Store
	// LoadAverage returns the machine's 1-minute load average, the first number uptime prints, read
	// from the kernel with no process started, where MachineLoad runs uptime and getconf. Its error is
	// for a system it cannot ask, or an answer that is no load.
	LoadAverage() (float64, error)
}
