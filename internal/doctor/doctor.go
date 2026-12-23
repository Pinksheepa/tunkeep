package doctor

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"tunkeep/internal/config"
	"tunkeep/internal/install"
	"tunkeep/internal/procutil"
	"tunkeep/internal/remote"
	"tunkeep/internal/selfheal"
)

type Options struct {
	Config     *config.Config
	ConfigPath string
	SSHBinary  string
	StateDir   string
	// Hosts filters which hosts to inspect; empty means all.
	Hosts []string
}

type Result struct {
	Failed bool
	Warned bool
}

// Run executes the SPEC §11 checks and writes a report to w.
func Run(ctx context.Context, w io.Writer, opts Options) Result {
	var res Result
	ok := func(format string, a ...any) { fmt.Fprintf(w, "[ok]   "+format+"\n", a...) }
	fail := func(format string, a ...any) {
		res.Failed = true
		fmt.Fprintf(w, "[FAIL] "+format+"\n", a...)
	}
	warn := func(format string, a ...any) {
		res.Warned = true
		fmt.Fprintf(w, "[warn] "+format+"\n", a...)
	}
	info := func(format string, a ...any) { fmt.Fprintf(w, "[info] "+format+"\n", a...) }
	skip := func(format string, a ...any) { fmt.Fprintf(w, "[skip] "+format+"\n", a...) }

	// 1. ssh client
	version, verr := sshVersion(opts.SSHBinary)
	switch {
	case verr != nil:
		fail("ssh client: %s (%v)", opts.SSHBinary, verr)
	case isGitSSH(opts.SSHBinary):
		warn("ssh client: %s — %s (Git ssh in use; system OpenSSH recommended)", opts.SSHBinary, version)
	default:
		ok("ssh client: %s (%s)", opts.SSHBinary, version)
	}

	// 2. config (already parsed by caller)
	ok("config: %s (%d host(s))", opts.ConfigPath, len(opts.Config.Hosts))

	hosts, err := config.SelectHosts(opts.Config.Hosts, opts.Hosts)
	if err != nil {
		fail("hosts: %v", err)
		return res
	}

	// per-host remote checks: 3) connectivity, 4) remote ports, 5) stale candidates
	for _, h := range hosts {
		timeout := time.Duration(h.SSH.ConnectTimeoutSec+5) * time.Second
		client := remote.Client{SSHBinary: opts.SSHBinary, Host: h}

		start := time.Now()
		if _, err := client.Run(ctx, timeout, "true"); err != nil {
			fail("host %s: ssh connect: %v", h.Name, err)
			skip("host %s: remote port check (ssh unreachable)", h.Name)
			skip("host %s: stale candidate scan (ssh unreachable)", h.Name)
			continue
		}
		ok("host %s: ssh connect ok (%s)", h.Name, time.Since(start).Round(time.Millisecond))

		if h.HasReverse() {
			if out, err := client.Run(ctx, timeout, "ss", "-ltn"); err != nil {
				fail("host %s: remote port check: %v", h.Name, err)
			} else {
				var listening []string
				for _, f := range h.Forwards {
					if strings.Contains(out, fmt.Sprintf("127.0.0.1:%d ", f.Remote)) {
						listening = append(listening, fmt.Sprintf("%d", f.Remote))
					}
				}
				if len(listening) == 0 {
					ok("host %s: remote ports free", h.Name)
				} else {
					info("host %s: remote ports listening: %s", h.Name, strings.Join(listening, ", "))
				}
			}
		}

		if h.HasLocal() {
			var listening, missing []string
			for _, f := range h.LocalForwards {
				addr := fmt.Sprintf("127.0.0.1:%d", f.Local)
				conn, derr := net.DialTimeout("tcp", addr, 700*time.Millisecond)
				if derr != nil {
					missing = append(missing, fmt.Sprintf("%d", f.Local))
					continue
				}
				_ = conn.Close()
				listening = append(listening, fmt.Sprintf("%d", f.Local))
			}
			if len(missing) == 0 {
				ok("host %s: local forward ports listening: %s", h.Name, strings.Join(listening, ", "))
			} else {
				warn("host %s: local forward ports not listening: %s", h.Name, strings.Join(missing, ", "))
			}
		}

		if h.HasReverse() {
			checkStale(ctx, w, client, h, timeout, info, ok)
		} else {
			skip("host %s: stale candidate scan (local-forward host)", h.Name)
		}
	}

	// 6. local target ports
	for _, h := range hosts {
		for _, f := range h.Forwards {
			addr := fmt.Sprintf("127.0.0.1:%d", f.Local)
			conn, derr := net.DialTimeout("tcp", addr, 700*time.Millisecond)
			if derr != nil {
				warn("host %s: local target %s not listening", h.Name, addr)
				continue
			}
			_ = conn.Close()
			ok("host %s: local target %s listening", h.Name, addr)
		}
	}

	// 7. autostart registration
	if installed, detail := install.Status(opts.StateDir); installed {
		ok("autostart: %s", detail)
	} else {
		warn("autostart: %s — run 'tunkeep install'", detail)
	}

	// 8. state dir writable + log size
	probe := filepath.Join(opts.StateDir, ".doctor-probe")
	if err := os.MkdirAll(opts.StateDir, 0o755); err != nil {
		fail("state dir: %v", err)
	} else if err := os.WriteFile(probe, []byte("ok"), 0o644); err != nil {
		fail("state dir not writable: %v", err)
	} else {
		_ = os.Remove(probe)
		ok("state dir writable: %s", opts.StateDir)
	}
	logDir := filepath.Join(opts.StateDir, "logs")
	if entries, err := os.ReadDir(logDir); err == nil && len(entries) > 0 {
		var total int64
		count := 0
		for _, e := range entries {
			if fi, ierr := e.Info(); ierr == nil && !fi.IsDir() {
				total += fi.Size()
				count++
			}
		}
		if count > 0 {
			ok("logs: %d file(s), %.1f KB (%s)", count, float64(total)/1024, logDir)
		} else {
			info("logs: none yet")
		}
	} else {
		info("logs: none yet")
	}
	return res
}

func checkStale(ctx context.Context, w io.Writer, client remote.Client, h config.Host, timeout time.Duration, info, ok func(string, ...any)) {
	out, err := client.Run(ctx, timeout, "id", "-un")
	if err != nil {
		info("host %s: stale candidate scan skipped: %v", h.Name, err)
		return
	}
	me := strings.TrimSpace(strings.Split(strings.TrimSpace(out), "\n")[0])
	psOut, err := client.Run(ctx, timeout, "ps", "-ww", "-eo", "pid,etime,args")
	if err != nil {
		info("host %s: stale candidate scan skipped: %v", h.Name, err)
		return
	}
	sessions := selfheal.FindStaleSessions(psOut, me, h.Heal.MinAgeSec)
	if len(sessions) == 0 {
		ok("host %s: no stale session candidates", h.Name)
		return
	}
	parts := make([]string, len(sessions))
	for i, s := range sessions {
		parts[i] = fmt.Sprintf("pid=%d age=%s", s.PID, formatAge(s.EtimeSec))
	}
	info("host %s: sshd session candidates: %s (an active -N tunnel session also matches; ignore while the tunnel is up)", h.Name, strings.Join(parts, ", "))
}

func formatAge(sec int) string {
	if sec >= 86400 {
		return fmt.Sprintf("%dd%02dh", sec/86400, (sec%86400)/3600)
	}
	if sec >= 3600 {
		return fmt.Sprintf("%dh%02dm", sec/3600, (sec%3600)/60)
	}
	return fmt.Sprintf("%dm%02ds", sec/60, sec%60)
}

func sshVersion(bin string) (string, error) {
	cmd := exec.Command(bin, "-V")
	cmd.SysProcAttr = procutil.HideWindow()
	out, err := cmd.CombinedOutput()
	line := strings.TrimSpace(strings.Split(strings.TrimSpace(string(out)), "\n")[0])
	if line == "" {
		line = "unknown version"
	}
	if err != nil && line == "" {
		return "", err
	}
	return line, nil
}

func isGitSSH(bin string) bool {
	return strings.Contains(strings.ToLower(bin), "git")
}
