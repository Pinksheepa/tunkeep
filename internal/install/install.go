package install

// Options configures Install.
type Options struct {
	ExePath    string
	ConfigPath string
	StateDir   string
	// Apply is only used on non-Windows: also write a @reboot crontab entry.
	Apply bool
}

// DefaultTaskName is the Windows scheduled task name (SPEC §9.1).
const DefaultTaskName = "tunkeep"
