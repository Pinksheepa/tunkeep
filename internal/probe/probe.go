package probe

import (
	"context"
	"fmt"
	"strings"
	"time"

	"tunkeep/internal/config"
	"tunkeep/internal/remote"
)

// Result is the outcome of one remote listener probe (SPEC §8).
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

// Check runs `ss -ltn` on the host with a hard timeout and verifies that every
// forward's remote port is listening on 127.0.0.1.
func Check(ctx context.Context, sshBin string, host config.Host, timeout time.Duration) Result {
	client := remote.Client{SSHBinary: sshBin, Host: host}
	out, err := client.Run(ctx, timeout, "ss", "-ltn")
	if err != nil {
		missing := make([]int, 0, len(host.Forwards))
		for _, f := range host.Forwards {
			missing = append(missing, f.Remote)
		}
		return Result{OK: false, Missing: missing, Err: err.Error()}
	}
	missing := MissingPorts(out, host.Forwards)
	return Result{OK: len(missing) == 0, Missing: missing}
}
