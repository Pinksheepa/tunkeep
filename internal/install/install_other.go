//go:build !windows

package install

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func unitPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "systemd", "user", "tunkeep.service"), nil
}

const cronMarker = "# tunkeep-autostart"

// Install writes the systemd --user unit and prints next steps; with
// opts.Apply it also appends an idempotent @reboot crontab entry (SPEC §9.2).
func Install(opts Options) (string, error) {
	unit, err := unitPath()
	if err != nil {
		return "", err
	}
	content := fmt.Sprintf(`[Unit]
Description=tunkeep reverse tunnel supervisor

[Service]
ExecStart="%s" up --config "%s"
Restart=on-failure
RestartSec=10

[Install]
WantedBy=default.target
`, opts.ExePath, opts.ConfigPath)
	if err := os.MkdirAll(filepath.Dir(unit), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(unit, []byte(content), 0o644); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("wrote %s\nnext: systemctl --user daemon-reload && systemctl --user enable --now tunkeep\n(for boot start without login: loginctl enable-linger $USER)", unit)
	if opts.Apply {
		line := fmt.Sprintf(`@reboot "%s" up --config "%s" >> "%s" 2>&1 %s`,
			opts.ExePath, opts.ConfigPath, filepath.Join(opts.StateDir, "cron.log"), cronMarker)
		existing, _ := exec.Command("crontab", "-l").Output()
		if strings.Contains(string(existing), cronMarker) {
			msg += "\ncrontab: @reboot entry already present"
		} else {
			body := string(existing)
			if body != "" && !strings.HasSuffix(body, "\n") {
				body += "\n"
			}
			body += line + "\n"
			cmd := exec.Command("crontab", "-")
			cmd.Stdin = strings.NewReader(body)
			if out, err := cmd.CombinedOutput(); err != nil {
				return msg, fmt.Errorf("crontab apply failed: %v: %s", err, strings.TrimSpace(string(out)))
			}
			msg += "\ncrontab: added @reboot entry"
		}
	}
	return msg, nil
}

// Uninstall removes the generated unit file and any @reboot crontab entry.
func Uninstall(stateDir string) (string, error) {
	var parts []string
	if unit, err := unitPath(); err == nil {
		if err := os.Remove(unit); err == nil {
			parts = append(parts, "removed "+unit)
		}
	}
	if existing, err := exec.Command("crontab", "-l").Output(); err == nil && strings.Contains(string(existing), cronMarker) {
		var kept []string
		for _, ln := range strings.Split(string(existing), "\n") {
			if !strings.Contains(ln, cronMarker) {
				kept = append(kept, ln)
			}
		}
		body := strings.TrimRight(strings.Join(kept, "\n"), "\n")
		if body != "" {
			body += "\n"
		}
		cmd := exec.Command("crontab", "-")
		cmd.Stdin = strings.NewReader(body)
		if out, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("crontab cleanup failed: %v: %s", err, strings.TrimSpace(string(out)))
		}
		parts = append(parts, "removed crontab @reboot entry")
	}
	if len(parts) == 0 {
		return "nothing to remove", nil
	}
	return strings.Join(parts, "\n"), nil
}

// Status reports whether the user unit file exists.
func Status(stateDir string) (bool, string) {
	unit, err := unitPath()
	if err != nil {
		return false, err.Error()
	}
	if _, err := os.Stat(unit); err == nil {
		return true, "systemd user unit present: " + unit
	}
	return false, "systemd user unit absent: " + unit
}
