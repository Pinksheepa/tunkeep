package probe

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"tunkeep/internal/config"
	"tunkeep/internal/remote"
)

// Result is the outcome of one listener probe (SPEC §8).
type Result struct {
	OK      bool
	Missing []int
	Err     string
}

// MissingPorts returns the remote ports not listening on 127.0.0.1 according
// to `ss -ltn` output.
func MissingPorts(ssOutput string, forwards []config.Forward) []int {
	var missing []int
	for _, f := range forwards {
		if !strings.Contains(ssOutput, fmt.Sprintf("127.0.0.1:%d ", f.Remote)) {
			missing = append(missing, f.Remote)
		}
	}
	return missing
}

// MissingLocalPorts returns the local ports not accepting connections on
// 127.0.0.1.
func MissingLocalPorts(forwards []config.LocalForward) []int {
	var missing []int
	for _, f := range forwards {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", f.Local), 700*time.Millisecond)
		if err != nil {
			missing = append(missing, f.Local)
			continue
		}
		_ = conn.Close()
	}
	return missing
}

// Check runs `ss -ltn` on the host with a hard timeout and verifies that every
// reverse forward's remote port is listening on 127.0.0.1. Local forwards are
// verified by dialing their local listening port.
func Check(ctx context.Context, sshBin string, host config.Host, timeout time.Duration) Result {
	var missing []int
	var errs []string
	if host.HasReverse() {
		client := remote.Client{SSHBinary: sshBin, Host: host}
		out, err := client.Run(ctx, timeout, "ss", "-ltn")
		if err != nil {
			for _, f := range host.Forwards {
				missing = append(missing, f.Remote)
			}
			errs = append(errs, err.Error())
		} else {
			missing = append(missing, MissingPorts(out, host.Forwards)...)
		}
	}
	if host.HasLocal() {
		missing = append(missing, MissingLocalPorts(host.LocalForwards)...)
	}
	return Result{OK: len(missing) == 0 && len(errs) == 0, Missing: missing, Err: strings.Join(errs, "; ")}
}
