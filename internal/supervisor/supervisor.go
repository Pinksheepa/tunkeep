package supervisor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"tunkeep/internal/config"
	"tunkeep/internal/logx"
	"tunkeep/internal/probe"
	"tunkeep/internal/procutil"
	"tunkeep/internal/selfheal"
	"tunkeep/internal/status"
)

type Options struct {
	Config    *config.Config
	SSHBinary string
	StateDir  string
	// Hosts filters which hosts to supervise; empty means all.
	Hosts []string
	// Stdout mirrors event lines to stdout in addition to the per-host log file.
	Stdout bool
}

type supervisor struct {
	opts  Options
	mu    sync.Mutex
	file  *status.File
	logs  map[string]*logx.Logger
	lockP string
}

func nowStr() string {
	return time.Now().Format(time.RFC3339)
}

// Up runs the supervisor until ctx is cancelled.
func Up(ctx context.Context, opts Options) error {
	if len(opts.Config.Hosts) == 0 {
		return errors.New("no hosts configured")
	}
	hosts, err := config.SelectHosts(opts.Config.Hosts, opts.Hosts)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(opts.StateDir, "logs"), 0o755); err != nil {
		return err
	}

	s := &supervisor{opts: opts, logs: map[string]*logx.Logger{}}
	if err := s.acquireLock(); err != nil {
		return err
	}
	defer s.releaseLock()

	s.file = &status.File{
		Version:       status.SchemaVersion,
		SupervisorPID: os.Getpid(),
		StartedAt:     nowStr(),
		Hosts:         map[string]status.HostState{},
	}
	for _, h := range hosts {
		s.file.Hosts[h.Name] = status.HostState{State: "connecting"}
		l, err := logx.Open(filepath.Join(opts.StateDir, "logs", h.Name+".log"), opts.Stdout)
		if err != nil {
			s.closeLogs()
			return err
		}
		s.logs[h.Name] = l
	}
	s.persist()
	defer s.closeLogs()

	fmt.Printf("tunkeep up: %d host(s), state dir %s (Ctrl+C to stop)\n", len(hosts), opts.StateDir)

	var wg sync.WaitGroup
	for _, h := range hosts {
		wg.Add(1)
		go func(h config.Host) {
			defer wg.Done()
			s.runHost(ctx, h)
		}(h)
	}
	wg.Wait()
	return nil
}

func (s *supervisor) acquireLock() error {
	p := filepath.Join(s.opts.StateDir, "supervisor.lock")
	s.lockP = p
	if b, err := os.ReadFile(p); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 && pid != os.Getpid() && procutil.Alive(pid) {
			return fmt.Errorf("another supervisor is already running (pid %d, lock %s)", pid, p)
		}
	}
	return os.WriteFile(p, []byte(strconv.Itoa(os.Getpid())), 0o644)
}

func (s *supervisor) releaseLock() {
	if s.lockP != "" {
		_ = os.Remove(s.lockP)
	}
}

func (s *supervisor) closeLogs() {
	for _, l := range s.logs {
		_ = l.Close()
	}
}

func (s *supervisor) persist() {
	if err := status.Write(s.opts.StateDir, s.file); err != nil {
		fmt.Fprintf(os.Stderr, "tunkeep: write state: %v\n", err)
	}
}

func (s *supervisor) update(name string, fn func(*status.HostState)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hs := s.file.Hosts[name]
	fn(&hs)
	s.file.Hosts[name] = hs
	s.persist()
}

func (s *supervisor) markExit(name string, code int, errMsg, nextState string) {
	s.update(name, func(hs *status.HostState) {
		hs.State = nextState
		hs.SSHPID = 0
		hs.LastExitCode = &code
		hs.LastExitAt = nowStr()
		hs.LastError = errMsg
	})
}

func exitCodeOf(err error) int {
	if err == nil {
		return 0
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		c := ee.ExitCode()
		// Windows reports killed processes as 0xFFFFFFFF; normalize like Unix (-1).
		if c > 0x7FFFFFFF {
			c -= 1 << 32
		}
		return c
	}
	return -1
}

func (s *supervisor) backoff(fastFails int) time.Duration {
	r := s.opts.Config.Retry
	if fastFails <= 1 {
		return time.Duration(r.BaseSec) * time.Second
	}
	shift := fastFails - 1
	if shift > 10 {
		shift = 10
	}
	d := int64(r.BaseSec) << uint(shift)
	if max := int64(r.MaxSec); d > max {
		d = max
	}
	return time.Duration(d) * time.Second
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func nonNilInts(v []int) []int {
	if v == nil {
		return []int{}
	}
	return v
}

func (s *supervisor) runHost(ctx context.Context, h config.Host) {
	l := s.logs[h.Name]
	errPath := filepath.Join(s.opts.StateDir, "logs", h.Name+".ssh.err.log")
	fastFails := 0

	for {
		if ctx.Err() != nil {
			return
		}
		s.update(h.Name, func(hs *status.HostState) {
			hs.State = "connecting"
			hs.SSHPID = 0
		})
		l.Eventf(h.Name, "connecting target=%s forwards=%s", h.Target, h.ForwardsSpec())
		if h.HasLocal() {
			l.Eventf(h.Name, "local forwards=%s", h.LocalForwardsSpec())
		}

		cmd := exec.Command(s.opts.SSHBinary, h.SSHArgs()...)
		cmd.SysProcAttr = procutil.HideWindow()
		var errFile *os.File
		if f, err := os.OpenFile(errPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
			errFile = f
			cmd.Stderr = f
		}

		started := time.Now()
		startErr := cmd.Start()
		if errFile != nil {
			_ = errFile.Close()
		}
		if startErr != nil {
			fastFails++
			s.markExit(h.Name, -1, startErr.Error(), "backoff")
			delay := s.backoff(fastFails)
			l.Eventf(h.Name, "spawn failed: %v; retry in %s", startErr, delay)
			if !sleepCtx(ctx, delay) {
				return
			}
			continue
		}

		waitCh := make(chan error, 1)
		go func() { waitCh <- cmd.Wait() }()

		promoted := false
		cancelled := false
		var waitErr error
		fastFailTimer := time.NewTimer(time.Duration(s.opts.Config.Retry.FastFailSec) * time.Second)

		select {
		case waitErr = <-waitCh:
			fastFailTimer.Stop()
		case <-fastFailTimer.C:
			promoted = true
			fastFails = 0
			s.update(h.Name, func(hs *status.HostState) {
				hs.State = "up"
				hs.SSHPID = cmd.Process.Pid
				hs.ConnectedAt = nowStr()
				hs.ConnectCount++
				hs.LastError = ""
			})
			l.Eventf(h.Name, "up pid=%d", cmd.Process.Pid)
			waitErr, cancelled = s.waitWhileUp(ctx, h, cmd, waitCh, l)
		case <-ctx.Done():
			fastFailTimer.Stop()
			_ = cmd.Process.Kill()
			<-waitCh
			cancelled = true
		}

		if cancelled {
			s.update(h.Name, func(hs *status.HostState) {
				hs.State = "stopped"
				hs.SSHPID = 0
			})
			l.Eventf(h.Name, "stopping (context cancelled)")
			return
		}

		code := exitCodeOf(waitErr)
		uptime := time.Since(started).Round(time.Second)
		errMsg := ""
		if waitErr != nil {
			errMsg = waitErr.Error()
		}
		if !promoted {
			fastFails++
		}

		healEnabled := h.HasReverse() && h.Heal.CleanupStaleSessions && ctx.Err() == nil
		nextState := "backoff"
		if healEnabled {
			nextState = "healing"
		}
		s.markExit(h.Name, code, errMsg, nextState)
		l.Eventf(h.Name, "ssh exited code=%d uptime=%s", code, uptime)

		if healEnabled {
			res := selfheal.Cleanup(ctx, s.opts.SSHBinary, h, time.Duration(h.Probe.TimeoutSec)*time.Second)
			if res.Attempted {
				s.update(h.Name, func(hs *status.HostState) {
					hs.LastHeal = &status.HealInfo{
						At:       res.At.Format(time.RFC3339),
						Killed:   nonNilInts(res.Killed),
						PortBusy: res.PortBusy,
					}
				})
				switch {
				case res.Err != "":
					l.Eventf(h.Name, "heal: %s", res.Err)
				case len(res.Killed) > 0:
					l.Eventf(h.Name, "healed: killed stale remote sshd sessions %v", res.Killed)
					if res.PortBusy {
						l.Eventf(h.Name, "heal warning: forwarded port still busy after cleanup")
					}
				default:
					l.Eventf(h.Name, "heal: no stale remote sessions")
				}
			}
		}

		if ctx.Err() != nil {
			s.update(h.Name, func(hs *status.HostState) {
				hs.State = "stopped"
				hs.SSHPID = 0
			})
			return
		}
		delay := s.backoff(fastFails)
		s.update(h.Name, func(hs *status.HostState) {
			hs.State = "backoff"
		})
		l.Eventf(h.Name, "retry in %s", delay)
		if !sleepCtx(ctx, delay) {
			return
		}
	}
}

// waitWhileUp blocks until the tunnel ssh exits or ctx is cancelled, running
// the periodic remote listener probe (SPEC §8) when enabled.
func (s *supervisor) waitWhileUp(ctx context.Context, h config.Host, cmd *exec.Cmd, waitCh <-chan error, l *logx.Logger) (error, bool) {
	var tick <-chan time.Time
	if h.Probe.Enabled {
		t := time.NewTicker(time.Duration(h.Probe.IntervalSec) * time.Second)
		defer t.Stop()
		tick = t.C
	}
	probeFails := 0
	probeTimeout := time.Duration(h.Probe.TimeoutSec) * time.Second

	for {
		select {
		case waitErr := <-waitCh:
			return waitErr, false
		case <-ctx.Done():
			_ = cmd.Process.Kill()
			<-waitCh
			return nil, true
		case <-tick:
			res := probe.Check(ctx, s.opts.SSHBinary, h, probeTimeout)
			if ctx.Err() != nil {
				_ = cmd.Process.Kill()
				<-waitCh
				return nil, true
			}
			s.update(h.Name, func(hs *status.HostState) {
				hs.Probe = &status.ProbeInfo{OK: res.OK, At: nowStr(), Missing: nonNilInts(res.Missing)}
			})
			if res.OK {
				if probeFails > 0 {
					l.Eventf(h.Name, "probe recovered after %d failure(s)", probeFails)
				}
				probeFails = 0
				continue
			}
			probeFails++
			if res.Err != "" {
				l.Eventf(h.Name, "probe failed (%d/%d): %s", probeFails, h.Probe.FailuresToRestart, res.Err)
			} else {
				l.Eventf(h.Name, "probe failed (%d/%d): missing ports %v", probeFails, h.Probe.FailuresToRestart, res.Missing)
			}
			if probeFails >= h.Probe.FailuresToRestart {
				l.Eventf(h.Name, "probe failed %d consecutive times; restarting tunnel ssh pid=%d", probeFails, cmd.Process.Pid)
				_ = cmd.Process.Kill()
			}
		}
	}
}
