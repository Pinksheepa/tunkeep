package selfheal

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"tunkeep/internal/config"
	"tunkeep/internal/remote"
)

const maxKillPerRound = 8

// Result is the outcome of one cleanup attempt (SPEC §7).
type Result struct {
	At        time.Time
	Attempted bool
	Killed    []int
	PortBusy  bool
	Err       string
}

var (
	psLineRe   = regexp.MustCompile(`^\s*(\d+)\s+(\S+)\s+sshd:\s+(\S+)\s*$`)
	etimeDayRe = regexp.MustCompile(`^(\d+)-(\d+):(\d+):(\d+)$`)
	etimeHMSRe = regexp.MustCompile(`^(\d+):(\d+):(\d+)$`)
	etimeMSRe  = regexp.MustCompile(`^(\d+):(\d+)$`)
)

// ParseEtime converts a ps ELAPSED value (MM:SS, HH:MM:SS, D-HH:MM:SS) to
// seconds. Unparseable input yields 0.
func ParseEtime(s string) int {
	if m := etimeDayRe.FindStringSubmatch(s); m != nil {
		return atoi(m[1])*86400 + atoi(m[2])*3600 + atoi(m[3])*60 + atoi(m[4])
	}
	if m := etimeHMSRe.FindStringSubmatch(s); m != nil {
		return atoi(m[1])*3600 + atoi(m[2])*60 + atoi(m[3])
	}
	if m := etimeMSRe.FindStringSubmatch(s); m != nil {
		return atoi(m[1])*60 + atoi(m[2])
	}
	return 0
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// StaleSession is one candidate sshd session found on the remote host.
type StaleSession struct {
	PID      int
	EtimeSec int
}

// FindStaleSessions returns candidate sessions from `ps -ww -eo pid,etime,args`.
//
// A plain `sshd: <user>` title (no @pts/@notty suffix) is the signature of an
// ssh -N session; interactive shells show `@pts/N`, remote-command sessions
// show `@notty`. Only sessions owned by the current user and older than
// minAgeSec are returned (SPEC §7.3).
func FindStaleSessions(psOutput, me string, minAgeSec int) []StaleSession {
	var out []StaleSession
	for _, line := range strings.Split(psOutput, "\n") {
		m := psLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if m[3] != me {
			continue
		}
		age := ParseEtime(m[2])
		if age < minAgeSec {
			continue
		}
		pid, err := strconv.Atoi(m[1])
		if err != nil || pid <= 0 {
			continue
		}
		out = append(out, StaleSession{PID: pid, EtimeSec: age})
	}
	return out
}

// ParseStaleSessions returns candidate pids from `ps -ww -eo pid,etime,args`.
func ParseStaleSessions(psOutput, me string, minAgeSec int) []int {
	sessions := FindStaleSessions(psOutput, me, minAgeSec)
	pids := make([]int, len(sessions))
	for i, s := range sessions {
		pids[i] = s.PID
	}
	return pids
}

// Cleanup kills the user's own stale plain sshd sessions on the host so the
// forwarded ports are released before the next reconnect (SPEC §7).
// Failures are reported in Result.Err and never panic; the caller proceeds to
// backoff + reconnect either way.
func Cleanup(ctx context.Context, sshBin string, host config.Host, timeout time.Duration) Result {
	res := Result{At: time.Now()}
	// Local-only hosts have no remote forwarded listeners to release, and
	// killing bare sshd sessions could take down other tunnels of the same user.
	if !host.Heal.CleanupStaleSessions || !host.HasReverse() {
		return res
	}
	res.Attempted = true
	client := remote.Client{SSHBinary: sshBin, Host: host}

	out, err := client.Run(ctx, timeout, "id", "-un")
	if err != nil {
		res.Err = "id -un: " + err.Error()
		return res
	}
	me := firstLine(out)
	if me == "" {
		res.Err = "id -un: empty output"
		return res
	}

	psOut, err := client.Run(ctx, timeout, "ps", "-ww", "-eo", "pid,etime,args")
	if err != nil {
		res.Err = "ps: " + err.Error()
		return res
	}

	pids := ParseStaleSessions(psOut, me, host.Heal.MinAgeSec)
	if len(pids) == 0 {
		return res
	}
	if len(pids) > maxKillPerRound {
		pids = pids[:maxKillPerRound]
	}

	killArgs := append([]string{"kill"}, intsToStrings(pids)...)
	if _, err := client.Run(ctx, timeout, killArgs...); err != nil {
		res.Killed = pids
		res.Err = "kill: " + err.Error()
		return res
	}
	res.Killed = pids

	// Confirm the forwarded ports are no longer held by a stale listener.
	select {
	case <-ctx.Done():
		res.Err = ctx.Err().Error()
		return res
	case <-time.After(time.Second):
	}
	ssOut, err := client.Run(ctx, timeout, "ss", "-ltn")
	if err != nil {
		return res
	}
	for _, f := range host.Forwards {
		if strings.Contains(ssOut, fmt.Sprintf("127.0.0.1:%d ", f.Remote)) {
			res.PortBusy = true
		}
	}
	return res
}

func intsToStrings(v []int) []string {
	out := make([]string, len(v))
	for i, n := range v {
		out[i] = strconv.Itoa(n)
	}
	return out
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}
