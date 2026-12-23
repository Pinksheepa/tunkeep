package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
)

// Forward maps a remote port (bound on the tunnel host) to a local port.
type Forward struct {
	Remote int
	Local  int
}

func (f Forward) String() string {
	return fmt.Sprintf("%d:%d", f.Remote, f.Local)
}

// LocalForward maps a local port (bound on 127.0.0.1) to a remote port.
type LocalForward struct {
	Local  int
	Remote int
}

func (f LocalForward) String() string {
	return fmt.Sprintf("%d:%d", f.Local, f.Remote)
}

type SSHSettings struct {
	Config                 string
	Identity               string
	ServerAliveIntervalSec int
	ServerAliveCountMax    int
	ConnectTimeoutSec      int
	ExtraArgs              []string
}

type HealSettings struct {
	CleanupStaleSessions bool
	MinAgeSec            int
}

type ProbeSettings struct {
	Enabled           bool
	IntervalSec       int
	TimeoutSec        int
	FailuresToRestart int
}

type RetrySettings struct {
	BaseSec     int
	MaxSec      int
	FastFailSec int
}

type Host struct {
	Name          string
	Target        string
	Forwards      []Forward
	LocalForwards []LocalForward
	SSH           SSHSettings
	Heal          HealSettings
	Probe         ProbeSettings
}

// HasReverse reports whether the host has any reverse (-R) forwards.
func (h Host) HasReverse() bool { return len(h.Forwards) > 0 }

// HasLocal reports whether the host has any local (-L) forwards.
func (h Host) HasLocal() bool { return len(h.LocalForwards) > 0 }

// ForwardsSpec renders reverse forwards as "remote:local remote:local" for logs.
func (h Host) ForwardsSpec() string {
	parts := make([]string, len(h.Forwards))
	for i, f := range h.Forwards {
		parts[i] = f.String()
	}
	return strings.Join(parts, " ")
}

// LocalForwardsSpec renders local forwards as "local:remote local:remote" for logs.
func (h Host) LocalForwardsSpec() string {
	parts := make([]string, len(h.LocalForwards))
	for i, f := range h.LocalForwards {
		parts[i] = f.String()
	}
	return strings.Join(parts, " ")
}

// SSHArgs builds the tunnel ssh argument vector as specified in SPEC §4.3.
func (h Host) SSHArgs() []string {
	args := []string{"-N"}
	if h.SSH.Config != "" {
		args = append(args, "-F", h.SSH.Config)
	}
	if h.SSH.Identity != "" {
		args = append(args, "-i", h.SSH.Identity)
	}
	args = append(args,
		"-o", "BatchMode=yes",
		"-o", "ExitOnForwardFailure=yes",
		"-o", fmt.Sprintf("ServerAliveInterval=%d", h.SSH.ServerAliveIntervalSec),
		"-o", fmt.Sprintf("ServerAliveCountMax=%d", h.SSH.ServerAliveCountMax),
		"-o", fmt.Sprintf("ConnectTimeout=%d", h.SSH.ConnectTimeoutSec),
	)
	for _, f := range h.Forwards {
		args = append(args, "-R", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", f.Remote, f.Local))
	}
	for _, f := range h.LocalForwards {
		args = append(args, "-L", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", f.Local, f.Remote))
	}
	args = append(args, h.SSH.ExtraArgs...)
	args = append(args, h.Target)
	return args
}

type Config struct {
	Retry RetrySettings
	Hosts []Host
}

var nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

type rawSSH struct {
	Config                 *string  `toml:"config"`
	Identity               *string  `toml:"identity"`
	ServerAliveIntervalSec *int     `toml:"server_alive_interval_sec"`
	ServerAliveCountMax    *int     `toml:"server_alive_count_max"`
	ConnectTimeoutSec      *int     `toml:"connect_timeout_sec"`
	ExtraArgs              []string `toml:"extra_args"`
}

type rawHeal struct {
	CleanupStaleSessions *bool `toml:"cleanup_stale_sessions"`
	MinAgeSec            *int  `toml:"min_age_sec"`
}

type rawProbe struct {
	Enabled           *bool `toml:"enabled"`
	IntervalSec       *int  `toml:"interval_sec"`
	TimeoutSec        *int  `toml:"timeout_sec"`
	FailuresToRestart *int  `toml:"failures_to_restart"`
}

type rawRetry struct {
	BaseSec     *int `toml:"base_sec"`
	MaxSec      *int `toml:"max_sec"`
	FastFailSec *int `toml:"fast_fail_sec"`
}

type rawDefaults struct {
	SSH   rawSSH   `toml:"ssh"`
	Heal  rawHeal  `toml:"heal"`
	Probe rawProbe `toml:"probe"`
	Retry rawRetry `toml:"retry"`
}

type rawHost struct {
	Name          string    `toml:"name"`
	Target        string    `toml:"target"`
	Forwards      []string  `toml:"forwards"`
	LocalForwards []string  `toml:"local_forwards"`
	SSH           *rawSSH   `toml:"ssh"`
	Heal          *rawHeal  `toml:"heal"`
	Probe         *rawProbe `toml:"probe"`
}

type rawConfig struct {
	Defaults rawDefaults `toml:"defaults"`
	Hosts    []rawHost   `toml:"hosts"`
}

func strOr(p *string, def string) string {
	if p != nil {
		return *p
	}
	return def
}

func intOr(p *int, def int) int {
	if p != nil {
		return *p
	}
	return def
}

func boolOr(p *bool, def bool) bool {
	if p != nil {
		return *p
	}
	return def
}

func resolveSSH(d rawSSH, o *rawSSH) SSHSettings {
	s := SSHSettings{
		Config:                 strOr(d.Config, ""),
		Identity:               strOr(d.Identity, ""),
		ServerAliveIntervalSec: intOr(d.ServerAliveIntervalSec, 15),
		ServerAliveCountMax:    intOr(d.ServerAliveCountMax, 3),
		ConnectTimeoutSec:      intOr(d.ConnectTimeoutSec, 15),
		ExtraArgs:              d.ExtraArgs,
	}
	if o != nil {
		if o.Config != nil {
			s.Config = *o.Config
		}
		if o.Identity != nil {
			s.Identity = *o.Identity
		}
		if o.ServerAliveIntervalSec != nil {
			s.ServerAliveIntervalSec = *o.ServerAliveIntervalSec
		}
		if o.ServerAliveCountMax != nil {
			s.ServerAliveCountMax = *o.ServerAliveCountMax
		}
		if o.ConnectTimeoutSec != nil {
			s.ConnectTimeoutSec = *o.ConnectTimeoutSec
		}
		if o.ExtraArgs != nil {
			s.ExtraArgs = o.ExtraArgs
		}
	}
	return s
}

func resolveHeal(d rawHeal, o *rawHeal) HealSettings {
	s := HealSettings{
		CleanupStaleSessions: boolOr(d.CleanupStaleSessions, true),
		MinAgeSec:            intOr(d.MinAgeSec, 15),
	}
	if o != nil {
		if o.CleanupStaleSessions != nil {
			s.CleanupStaleSessions = *o.CleanupStaleSessions
		}
		if o.MinAgeSec != nil {
			s.MinAgeSec = *o.MinAgeSec
		}
	}
	return s
}

func resolveProbe(d rawProbe, o *rawProbe) ProbeSettings {
	s := ProbeSettings{
		Enabled:           boolOr(d.Enabled, true),
		IntervalSec:       intOr(d.IntervalSec, 600),
		TimeoutSec:        intOr(d.TimeoutSec, 15),
		FailuresToRestart: intOr(d.FailuresToRestart, 2),
	}
	if o != nil {
		if o.Enabled != nil {
			s.Enabled = *o.Enabled
		}
		if o.IntervalSec != nil {
			s.IntervalSec = *o.IntervalSec
		}
		if o.TimeoutSec != nil {
			s.TimeoutSec = *o.TimeoutSec
		}
		if o.FailuresToRestart != nil {
			s.FailuresToRestart = *o.FailuresToRestart
		}
	}
	return s
}

func resolveRetry(d rawRetry) RetrySettings {
	return RetrySettings{
		BaseSec:     intOr(d.BaseSec, 5),
		MaxSec:      intOr(d.MaxSec, 30),
		FastFailSec: intOr(d.FastFailSec, 10),
	}
}

func parseForward(s string) (Forward, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return Forward{}, fmt.Errorf("forward %q: want remotePort:localPort", s)
	}
	remote, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return Forward{}, fmt.Errorf("forward %q: bad remote port", s)
	}
	local, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return Forward{}, fmt.Errorf("forward %q: bad local port", s)
	}
	if remote < 1 || remote > 65535 || local < 1 || local > 65535 {
		return Forward{}, fmt.Errorf("forward %q: port out of range 1-65535", s)
	}
	return Forward{Remote: remote, Local: local}, nil
}

func parseLocalForward(s string) (LocalForward, error) {
	parts := strings.Split(strings.TrimSpace(s), ":")
	if len(parts) != 2 {
		return LocalForward{}, fmt.Errorf("local forward %q: want localPort:remotePort", s)
	}
	local, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil {
		return LocalForward{}, fmt.Errorf("local forward %q: bad local port", s)
	}
	remote, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil {
		return LocalForward{}, fmt.Errorf("local forward %q: bad remote port", s)
	}
	if local < 1 || local > 65535 || remote < 1 || remote > 65535 {
		return LocalForward{}, fmt.Errorf("local forward %q: port out of range 1-65535", s)
	}
	return LocalForward{Local: local, Remote: remote}, nil
}

// Load reads and validates a config file.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(string(b))
}

// Parse parses and validates config content.
func Parse(content string) (*Config, error) {
	var raw rawConfig
	if _, err := toml.Decode(content, &raw); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	var errs []string
	cfg := &Config{Retry: resolveRetry(raw.Defaults.Retry)}

	if cfg.Retry.BaseSec <= 0 {
		errs = append(errs, "defaults.retry.base_sec must be > 0")
	}
	if cfg.Retry.MaxSec < cfg.Retry.BaseSec {
		errs = append(errs, "defaults.retry.max_sec must be >= base_sec")
	}
	if cfg.Retry.FastFailSec <= 0 {
		errs = append(errs, "defaults.retry.fast_fail_sec must be > 0")
	}
	if len(raw.Hosts) == 0 {
		errs = append(errs, "at least one [[hosts]] is required")
	}

	seen := map[string]bool{}
	for i, rh := range raw.Hosts {
		name := strings.TrimSpace(rh.Name)
		if name == "" {
			errs = append(errs, fmt.Sprintf("hosts[%d]: name is required", i))
		} else if !nameRe.MatchString(name) {
			errs = append(errs, fmt.Sprintf("hosts[%d]: name %q must match [A-Za-z0-9][A-Za-z0-9._-]*", i, name))
		} else if seen[name] {
			errs = append(errs, fmt.Sprintf("hosts[%d]: duplicate host name %q", i, name))
		}
		seen[name] = true

		target := strings.TrimSpace(rh.Target)
		if target == "" {
			errs = append(errs, fmt.Sprintf("host %q: target is required", name))
		}

		h := Host{
			Name:   name,
			Target: target,
			SSH:    resolveSSH(raw.Defaults.SSH, rh.SSH),
			Heal:   resolveHeal(raw.Defaults.Heal, rh.Heal),
			Probe:  resolveProbe(raw.Defaults.Probe, rh.Probe),
		}
		if len(rh.Forwards) == 0 && len(rh.LocalForwards) == 0 {
			errs = append(errs, fmt.Sprintf("host %q: at least one forward or local_forward is required", name))
		}
		remoteSeen := map[int]bool{}
		for _, fs := range rh.Forwards {
			f, err := parseForward(fs)
			if err != nil {
				errs = append(errs, fmt.Sprintf("host %q: %v", name, err))
				continue
			}
			if remoteSeen[f.Remote] {
				errs = append(errs, fmt.Sprintf("host %q: duplicate remote port %d", name, f.Remote))
			}
			remoteSeen[f.Remote] = true
			h.Forwards = append(h.Forwards, f)
		}
		localSeen := map[int]bool{}
		for _, ls := range rh.LocalForwards {
			f, err := parseLocalForward(ls)
			if err != nil {
				errs = append(errs, fmt.Sprintf("host %q: %v", name, err))
				continue
			}
			if localSeen[f.Local] {
				errs = append(errs, fmt.Sprintf("host %q: duplicate local port %d", name, f.Local))
			}
			localSeen[f.Local] = true
			h.LocalForwards = append(h.LocalForwards, f)
		}

		if h.SSH.ServerAliveIntervalSec <= 0 {
			errs = append(errs, fmt.Sprintf("host %q: ssh.server_alive_interval_sec must be > 0", name))
		}
		if h.SSH.ServerAliveCountMax <= 0 {
			errs = append(errs, fmt.Sprintf("host %q: ssh.server_alive_count_max must be > 0", name))
		}
		if h.SSH.ConnectTimeoutSec <= 0 {
			errs = append(errs, fmt.Sprintf("host %q: ssh.connect_timeout_sec must be > 0", name))
		}
		if h.Heal.MinAgeSec < 0 {
			errs = append(errs, fmt.Sprintf("host %q: heal.min_age_sec must be >= 0", name))
		}
		if h.Probe.Enabled {
			if h.Probe.IntervalSec <= 0 {
				errs = append(errs, fmt.Sprintf("host %q: probe.interval_sec must be > 0", name))
			}
			if h.Probe.TimeoutSec <= 0 {
				errs = append(errs, fmt.Sprintf("host %q: probe.timeout_sec must be > 0", name))
			}
			if h.Probe.FailuresToRestart <= 0 {
				errs = append(errs, fmt.Sprintf("host %q: probe.failures_to_restart must be > 0", name))
			}
		}
		cfg.Hosts = append(cfg.Hosts, h)
	}

	if len(errs) > 0 {
		return nil, fmt.Errorf("invalid config: %s", strings.Join(errs, "; "))
	}
	return cfg, nil
}

// SelectHosts filters hosts by name; empty names returns all. Unknown names error.
func SelectHosts(all []Host, names []string) ([]Host, error) {
	if len(names) == 0 {
		return all, nil
	}
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var out []Host
	found := map[string]bool{}
	for _, h := range all {
		if want[h.Name] {
			out = append(out, h)
			found[h.Name] = true
		}
	}
	for _, n := range names {
		if !found[n] {
			return nil, fmt.Errorf("unknown host %q (not in config)", n)
		}
	}
	return out, nil
}

// DefaultPath returns the platform default config file location.
func DefaultPath() string {
	if runtime.GOOS == "windows" {
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "tunkeep", "config.toml")
		}
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "tunkeep", "config.toml")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "tunkeep", "config.toml")
}

// DefaultStateDir returns the platform default state/log directory.
func DefaultStateDir() string {
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "tunkeep")
		}
	}
	if xdg := os.Getenv("XDG_STATE_HOME"); xdg != "" {
		return filepath.Join(xdg, "tunkeep")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "state", "tunkeep")
}

// ResolvePath picks the config path: flag > TUNKEEP_CONFIG > platform default.
func ResolvePath(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	if v := os.Getenv("TUNKEEP_CONFIG"); v != "" {
		return v
	}
	return DefaultPath()
}

// ResolveStateDir picks the state dir: flag > TUNKEEP_STATE_DIR > platform default.
func ResolveStateDir(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	if v := os.Getenv("TUNKEEP_STATE_DIR"); v != "" {
		return v
	}
	return DefaultStateDir()
}
