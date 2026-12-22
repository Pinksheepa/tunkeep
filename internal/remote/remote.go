package remote

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"tunkeep/internal/config"
	"tunkeep/internal/procutil"
)

// Client runs one-shot commands on a tunnel host over a fresh ssh connection.
// Every invocation is bounded by a hard timeout (SPEC §7/§8): the ssh client is
// killed when the deadline passes, which also covers the known Windows
// OpenSSH hang where a stalled connection never returns on its own.
type Client struct {
	SSHBinary string
	Host      config.Host
}

const waitDelay = 2 * time.Second

// envPrefix is passed as the first remote argv element, so the remote shell
// sees `PATH=$PATH:/usr/sbin:/sbin <cmd...>`. Non-interactive ssh commands on
// Debian/Ubuntu do not get /usr/sbin on PATH, where ss lives.
const envPrefix = "PATH=$PATH:/usr/sbin:/sbin"

// Run executes the remote command (argv is joined by ssh) and returns stdout.
func (c Client) Run(ctx context.Context, timeout time.Duration, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	sshArgs := make([]string, 0, 8+len(args))
	if c.Host.SSH.Config != "" {
		sshArgs = append(sshArgs, "-F", c.Host.SSH.Config)
	}
	if c.Host.SSH.Identity != "" {
		sshArgs = append(sshArgs, "-i", c.Host.SSH.Identity)
	}
	sshArgs = append(sshArgs,
		"-o", "BatchMode=yes",
		"-o", fmt.Sprintf("ConnectTimeout=%d", c.Host.SSH.ConnectTimeoutSec),
		c.Host.Target,
		envPrefix,
	)
	sshArgs = append(sshArgs, args...)

	cmd := exec.CommandContext(cctx, c.SSHBinary, sshArgs...)
	cmd.SysProcAttr = procutil.HideWindow()
	cmd.WaitDelay = waitDelay
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb

	err := cmd.Run()
	if err == nil {
		return out.String(), nil
	}
	if errors.Is(cctx.Err(), context.DeadlineExceeded) {
		return "", fmt.Errorf("remote command timed out after %s", timeout)
	}
	if msg := firstLine(errb.String()); msg != "" {
		return out.String(), fmt.Errorf("%v: %s", err, msg)
	}
	return out.String(), err
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}
