package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"tunkeep/internal/config"
	"tunkeep/internal/doctor"
	"tunkeep/internal/install"
	"tunkeep/internal/procutil"
	"tunkeep/internal/status"
	"tunkeep/internal/supervisor"
)

var version = "dev"

func main() {
	os.Exit(run(os.Args[1:]))
}

func usage() {
	fmt.Fprint(os.Stderr, `tunkeep - SSH tunnel supervisor (reverse and local forwards)

Usage:
  tunkeep up         [--host NAME]... [--config PATH] [--state-dir DIR] [--ssh-bin PATH]
  tunkeep status     [--json] [--state-dir DIR]
  tunkeep doctor     [--host NAME]... [--config PATH] [--state-dir DIR] [--ssh-bin PATH]
  tunkeep install    [--config PATH] [--state-dir DIR] [--apply]
  tunkeep uninstall  [--state-dir DIR]
  tunkeep logs       [--host NAME] [-n N] [-f] [--state-dir DIR]
  tunkeep version
`)
}

func run(args []string) int {
	if len(args) == 0 {
		usage()
		return 2
	}
	switch args[0] {
	case "up":
		return cmdUp(args[1:])
	case "status":
		return cmdStatus(args[1:])
	case "doctor":
		return cmdDoctor(args[1:])
	case "install":
		return cmdInstall(args[1:])
	case "uninstall":
		return cmdUninstall(args[1:])
	case "logs":
		return cmdLogs(args[1:])
	case "version", "--version", "-v":
		fmt.Println("tunkeep", version)
		return 0
	case "help", "--help", "-h":
		usage()
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		usage()
		return 2
	}
}

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func resolveSSHBinary(flagVal string) (string, error) {
	if flagVal != "" {
		return flagVal, nil
	}
	if v := os.Getenv("TUNKEEP_SSH_BIN"); v != "" {
		return v, nil
	}
	if runtime.GOOS == "windows" {
		p := filepath.Join(os.Getenv("WINDIR"), "System32", "OpenSSH", "ssh.exe")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	p, err := exec.LookPath("ssh")
	if err != nil {
		return "", errors.New("ssh client not found (set --ssh-bin or TUNKEEP_SSH_BIN)")
	}
	return p, nil
}

func cmdUp(args []string) int {
	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	var hosts stringList
	fs.Var(&hosts, "host", "only supervise this host (repeatable)")
	cfgPath := fs.String("config", "", "config file path")
	stateDir := fs.String("state-dir", "", "state directory")
	sshBin := fs.String("ssh-bin", "", "ssh executable path")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	sd := config.ResolveStateDir(*stateDir)
	fail := func(code int, err error) int {
		fmt.Fprintln(os.Stderr, "tunkeep up:", err)
		appendSupervisorErrLog(sd, err)
		return code
	}

	cfg, err := config.Load(config.ResolvePath(*cfgPath))
	if err != nil {
		return fail(2, err)
	}
	bin, err := resolveSSHBinary(*sshBin)
	if err != nil {
		return fail(3, err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err = supervisor.Up(ctx, supervisor.Options{
		Config:    cfg,
		SSHBinary: bin,
		StateDir:  sd,
		Hosts:     hosts,
		Stdout:    true,
	})
	if err != nil {
		return fail(1, err)
	}
	return 0
}

// appendSupervisorErrLog records fatal startup errors that would otherwise be
// lost when running hidden under the scheduled task (stderr has no console).
func appendSupervisorErrLog(stateDir string, err error) {
	dir := filepath.Join(stateDir, "logs")
	if mkErr := os.MkdirAll(dir, 0o755); mkErr != nil {
		return
	}
	f, fErr := os.OpenFile(filepath.Join(dir, "_supervisor.err.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if fErr != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s tunkeep up: %v\n", time.Now().Format(time.RFC3339), err)
}

func cmdStatus(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	stateDir := fs.String("state-dir", "", "state directory")
	asJSON := fs.Bool("json", false, "print raw state.json")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dir := config.ResolveStateDir(*stateDir)

	f, err := status.Read(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Printf("no state file at %s (supervisor not running)\n", status.Path(dir))
			return 0
		}
		fmt.Fprintln(os.Stderr, "tunkeep status:", err)
		return 1
	}
	if *asJSON {
		b, _ := json.MarshalIndent(f, "", "  ")
		fmt.Println(string(b))
		return 0
	}
	if procutil.Alive(f.SupervisorPID) {
		fmt.Printf("supervisor pid=%d alive, started %s\n\n", f.SupervisorPID, f.StartedAt)
	} else {
		fmt.Printf("supervisor pid=%d NOT running (stale state)\n\n", f.SupervisorPID)
	}
	status.Render(os.Stdout, f)
	return 0
}

func cmdDoctor(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	var hosts stringList
	fs.Var(&hosts, "host", "check only this host (repeatable)")
	cfgPath := fs.String("config", "", "config file path")
	stateDir := fs.String("state-dir", "", "state directory")
	sshBin := fs.String("ssh-bin", "", "ssh executable path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cp := config.ResolvePath(*cfgPath)
	cfg, err := config.Load(cp)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tunkeep doctor:", err)
		return 2
	}
	bin, err := resolveSSHBinary(*sshBin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tunkeep doctor:", err)
		return 3
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	res := doctor.Run(ctx, os.Stdout, doctor.Options{
		Config:     cfg,
		ConfigPath: cp,
		SSHBinary:  bin,
		StateDir:   config.ResolveStateDir(*stateDir),
		Hosts:      hosts,
	})
	if res.Failed || res.Warned {
		return 4
	}
	return 0
}

func cmdInstall(args []string) int {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	cfgPath := fs.String("config", "", "config file path")
	stateDir := fs.String("state-dir", "", "state directory")
	apply := fs.Bool("apply", false, "non-Windows: also write @reboot crontab entry")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	cp := config.ResolvePath(*cfgPath)
	if abs, err := filepath.Abs(cp); err == nil {
		cp = abs
	}
	if _, err := config.Load(cp); err != nil {
		fmt.Fprintln(os.Stderr, "tunkeep install:", err)
		return 2
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "tunkeep install:", err)
		return 1
	}
	if abs, err := filepath.Abs(exe); err == nil {
		exe = abs
	}
	sd := config.ResolveStateDir(*stateDir)
	if abs, err := filepath.Abs(sd); err == nil {
		sd = abs
	}
	msg, err := install.Install(install.Options{ExePath: exe, ConfigPath: cp, StateDir: sd, Apply: *apply})
	if err != nil {
		fmt.Fprintln(os.Stderr, "tunkeep install:", err)
		return 1
	}
	fmt.Println(msg)
	return 0
}

func cmdUninstall(args []string) int {
	fs := flag.NewFlagSet("uninstall", flag.ContinueOnError)
	stateDir := fs.String("state-dir", "", "state directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	msg, err := install.Uninstall(config.ResolveStateDir(*stateDir))
	if err != nil {
		fmt.Fprintln(os.Stderr, "tunkeep uninstall:", err)
		return 1
	}
	fmt.Println(msg)
	return 0
}

func cmdLogs(args []string) int {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	host := fs.String("host", "", "host name (default: all hosts)")
	n := fs.Int("n", 50, "lines to show")
	follow := fs.Bool("f", false, "follow appended lines")
	stateDir := fs.String("state-dir", "", "state directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	logDir := filepath.Join(config.ResolveStateDir(*stateDir), "logs")
	var paths []string
	if *host != "" {
		paths = []string{filepath.Join(logDir, *host+".log")}
	} else {
		entries, err := os.ReadDir(logDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tunkeep logs:", err)
			return 1
		}
		for _, e := range entries {
			name := e.Name()
			if !e.IsDir() && strings.HasSuffix(name, ".log") && !strings.HasSuffix(name, ".ssh.err.log") {
				paths = append(paths, filepath.Join(logDir, name))
			}
		}
		if len(paths) == 0 {
			fmt.Println("no logs in", logDir)
			return 0
		}
	}
	for _, p := range paths {
		if err := printTail(os.Stdout, p, *n); err != nil {
			fmt.Fprintln(os.Stderr, "tunkeep logs:", err)
			return 1
		}
	}
	if *follow {
		followFiles(os.Stdout, paths)
	}
	return 0
}

func printTail(w io.Writer, path string, n int) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if n >= 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	for _, ln := range lines {
		fmt.Fprintln(w, ln)
	}
	return nil
}

func followFiles(w io.Writer, paths []string) {
	offsets := make(map[string]int64, len(paths))
	for _, p := range paths {
		if fi, err := os.Stat(p); err == nil {
			offsets[p] = fi.Size()
		}
	}
	for {
		time.Sleep(500 * time.Millisecond)
		for _, p := range paths {
			fi, err := os.Stat(p)
			if err != nil {
				continue
			}
			size := fi.Size()
			off := offsets[p]
			if size < off {
				off = 0 // file was rotated
			}
			if size > off {
				if f, err := os.Open(p); err == nil {
					if _, err := f.Seek(off, io.SeekStart); err == nil {
						buf := make([]byte, size-off)
						n, _ := f.Read(buf)
						if n > 0 {
							_, _ = w.Write(buf[:n])
						}
					}
					_ = f.Close()
				}
			}
			offsets[p] = size
		}
	}
}
