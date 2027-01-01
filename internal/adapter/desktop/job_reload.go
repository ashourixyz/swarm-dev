package desktop

import "github.com/redscaresu/swarm-dev/internal/iface"

var _ iface.JobDesktop = Desktop{}

// Launchd reports whether d's system is macOS.
func (d Desktop) Launchd() bool { return d.mac() }

// ReloadJobs runs systemctl's daemon-reload, and nothing on macOS.
func (d Desktop) ReloadJobs() error {
	if d.mac() {
		return nil
	}
	_, _, err := d.jobRun("daemon-reload")
	return err
}
