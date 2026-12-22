package status

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

const SchemaVersion = 1

// HealInfo records the last stale-session cleanup attempt (filled in M2).
type HealInfo struct {
	At       string `json:"at"`
	Killed   []int  `json:"killed"`
	PortBusy bool   `json:"port_busy"`
}

// ProbeInfo records the last remote listener probe result (filled in M2).
type ProbeInfo struct {
	OK      bool   `json:"ok"`
	At      string `json:"at"`
	Missing []int  `json:"missing"`
}

// HostState is the per-host runtime state as of the last write.
type HostState struct {
	State        string     `json:"state"`
	SSHPID       int        `json:"ssh_pid"`
	ConnectedAt  string     `json:"connected_at,omitempty"`
	ConnectCount int        `json:"connect_count"`
	LastExitCode *int       `json:"last_exit_code,omitempty"`
	LastExitAt   string     `json:"last_exit_at,omitempty"`
	LastHeal     *HealInfo  `json:"last_heal,omitempty"`
	Probe        *ProbeInfo `json:"probe,omitempty"`
	LastError    string     `json:"last_error,omitempty"`
}

// File is the on-disk state.json schema (SPEC §10.1).
type File struct {
	Version       int                  `json:"version"`
	SupervisorPID int                  `json:"supervisor_pid"`
	StartedAt     string               `json:"started_at"`
	Hosts         map[string]HostState `json:"hosts"`
}

func Path(stateDir string) string {
	return filepath.Join(stateDir, "state.json")
}

func Read(stateDir string) (*File, error) {
	b, err := os.ReadFile(Path(stateDir))
	if err != nil {
		return nil, err
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("parse state.json: %w", err)
	}
	return &f, nil
}

// Write atomically replaces state.json (tmp + rename).
func Write(stateDir string, f *File) error {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := Path(stateDir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, Path(stateDir))
}

func shortTime(s string) string {
	if s == "" {
		return "-"
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	now := time.Now()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04:05")
	}
	return t.Format("01-02 15:04")
}

// Render writes the status table described in SPEC §5.
func Render(w io.Writer, f *File) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "HOST\tSTATE\tSSH PID\tUP SINCE\tRECONNECTS\tLAST EXIT\tHEAL KILLED\tPROBE")

	names := make([]string, 0, len(f.Hosts))
	for n := range f.Hosts {
		names = append(names, n)
	}
	sort.Strings(names)

	for _, name := range names {
		hs := f.Hosts[name]
		pid := "-"
		if hs.SSHPID > 0 {
			pid = fmt.Sprintf("%d", hs.SSHPID)
		}
		upSince := "-"
		if hs.State == "up" {
			upSince = shortTime(hs.ConnectedAt)
		}
		reconnects := 0
		if hs.ConnectCount > 1 {
			reconnects = hs.ConnectCount - 1
		}
		lastExit := "-"
		if hs.LastExitCode != nil {
			lastExit = fmt.Sprintf("%d @ %s", *hs.LastExitCode, shortTime(hs.LastExitAt))
		}
		heal := "-"
		if hs.LastHeal != nil {
			heal = fmt.Sprintf("%d killed @ %s", len(hs.LastHeal.Killed), shortTime(hs.LastHeal.At))
			if hs.LastHeal.PortBusy {
				heal += " (port busy)"
			}
		}
		probe := "-"
		if hs.Probe != nil {
			if hs.Probe.OK {
				probe = fmt.Sprintf("ok @ %s", shortTime(hs.Probe.At))
			} else {
				var miss []string
				for _, p := range hs.Probe.Missing {
					miss = append(miss, fmt.Sprintf("%d", p))
				}
				probe = fmt.Sprintf("FAIL missing=%s @ %s", strings.Join(miss, ","), shortTime(hs.Probe.At))
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\n",
			name, hs.State, pid, upSince, reconnects, lastExit, heal, probe)
	}
	_ = tw.Flush()
}
