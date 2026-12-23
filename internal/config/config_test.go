package config

import (
	"reflect"
	"strings"
	"testing"
)

func TestDefaultsAndHostOverride(t *testing.T) {
	src := `
[[hosts]]
name = "gpu-a"
target = "203.0.113.10"
forwards = ["10974:9974", "10975:9975"]

[hosts.ssh]
server_alive_interval_sec = 30

[[hosts]]
name = "gpu-b"
target = "host-b"
forwards = ["9974:9974"]
`
	cfg, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(cfg.Hosts) != 2 {
		t.Fatalf("hosts = %d, want 2", len(cfg.Hosts))
	}
	h := cfg.Hosts[0]
	if h.Name != "gpu-a" || h.Target != "203.0.113.10" {
		t.Fatalf("unexpected host identity: %+v", h)
	}
	if len(h.Forwards) != 2 || h.Forwards[0] != (Forward{Remote: 10974, Local: 9974}) || h.Forwards[1] != (Forward{Remote: 10975, Local: 9975}) {
		t.Fatalf("forwards = %+v", h.Forwards)
	}
	if h.SSH.ServerAliveIntervalSec != 30 {
		t.Errorf("override not applied: %d", h.SSH.ServerAliveIntervalSec)
	}
	// builtin defaults preserved for non-overridden fields
	if h.SSH.ServerAliveCountMax != 3 || h.SSH.ConnectTimeoutSec != 15 {
		t.Errorf("ssh defaults wrong: %+v", h.SSH)
	}
	if !h.Heal.CleanupStaleSessions || h.Heal.MinAgeSec != 15 {
		t.Errorf("heal defaults wrong: %+v", h.Heal)
	}
	if !h.Probe.Enabled || h.Probe.IntervalSec != 600 || h.Probe.TimeoutSec != 15 || h.Probe.FailuresToRestart != 2 {
		t.Errorf("probe defaults wrong: %+v", h.Probe)
	}
	if cfg.Retry.BaseSec != 5 || cfg.Retry.MaxSec != 30 || cfg.Retry.FastFailSec != 10 {
		t.Errorf("retry defaults wrong: %+v", cfg.Retry)
	}

	h2 := cfg.Hosts[1]
	if h2.SSH.ServerAliveIntervalSec != 15 {
		t.Errorf("second host should use default interval, got %d", h2.SSH.ServerAliveIntervalSec)
	}
}

func TestGlobalDefaults(t *testing.T) {
	src := `
[defaults.ssh]
identity = "C:/keys/id_ed25519"
server_alive_interval_sec = 20

[defaults.heal]
cleanup_stale_sessions = false
min_age_sec = 60

[defaults.probe]
enabled = false
interval_sec = 120

[defaults.retry]
base_sec = 2
max_sec = 10
fast_fail_sec = 4

[[hosts]]
name = "a"
target = "h1"
forwards = ["1000:2000"]
`
	cfg, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	h := cfg.Hosts[0]
	if h.SSH.Identity != "C:/keys/id_ed25519" || h.SSH.ServerAliveIntervalSec != 20 {
		t.Errorf("ssh defaults: %+v", h.SSH)
	}
	if h.Heal.CleanupStaleSessions || h.Heal.MinAgeSec != 60 {
		t.Errorf("heal defaults: %+v", h.Heal)
	}
	if h.Probe.Enabled || h.Probe.IntervalSec != 120 {
		t.Errorf("probe defaults: %+v", h.Probe)
	}
	if cfg.Retry.BaseSec != 2 || cfg.Retry.MaxSec != 10 || cfg.Retry.FastFailSec != 4 {
		t.Errorf("retry: %+v", cfg.Retry)
	}
}

func TestValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"no hosts", `[defaults.retry]`, "at least one [[hosts]]"},
		{"empty name", "[[hosts]]\ntarget=\"h\"\nforwards=[\"1:2\"]", "name is required"},
		{"bad name", "[[hosts]]\nname=\"-bad\"\ntarget=\"h\"\nforwards=[\"1:2\"]", "must match"},
		{"dup name", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nforwards=[\"1:2\"]\n[[hosts]]\nname=\"a\"\ntarget=\"h2\"\nforwards=[\"3:4\"]", "duplicate host name"},
		{"empty target", "[[hosts]]\nname=\"a\"\nforwards=[\"1:2\"]", "target is required"},
		{"no forwards", "[[hosts]]\nname=\"a\"\ntarget=\"h\"", "at least one forward"},
		{"bad forward", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nforwards=[\"abc\"]", "want remotePort:localPort"},
		{"three parts", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nforwards=[\"1:2:3\"]", "want remotePort:localPort"},
		{"port zero", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nforwards=[\"0:2\"]", "out of range"},
		{"port big", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nforwards=[\"70000:2\"]", "out of range"},
		{"dup remote", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nforwards=[\"100:200\",\"100:300\"]", "duplicate remote port"},
		{"negative interval", "[defaults.ssh]\nserver_alive_interval_sec = -1\n[[hosts]]\nname=\"a\"\ntarget=\"h\"\nforwards=[\"1:2\"]", "server_alive_interval_sec"},
		{"bad toml", "[[hosts", "parse config"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.want)
			}
		})
	}
}

func TestSSHArgs(t *testing.T) {
	src := `
[[hosts]]
name = "gpu-a"
target = "203.0.113.10"
forwards = ["10974:9974", "10975:9975"]

[hosts.ssh]
config = "C:/Users/me/.ssh/config"
identity = "C:/Users/me/.ssh/id_ed25519"
server_alive_interval_sec = 15
server_alive_count_max = 3
connect_timeout_sec = 15
extra_args = ["-v"]
`
	cfg, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	got := cfg.Hosts[0].SSHArgs()
	want := []string{
		"-N",
		"-F", "C:/Users/me/.ssh/config",
		"-i", "C:/Users/me/.ssh/id_ed25519",
		"-o", "BatchMode=yes",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-o", "ConnectTimeout=15",
		"-R", "127.0.0.1:10974:127.0.0.1:9974",
		"-R", "127.0.0.1:10975:127.0.0.1:9975",
		"-v",
		"203.0.113.10",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("SSHArgs mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestForwardsSpec(t *testing.T) {
	h := Host{Forwards: []Forward{{10974, 9974}, {10975, 9975}}}
	if got := h.ForwardsSpec(); got != "10974:9974 10975:9975" {
		t.Fatalf("ForwardsSpec = %q", got)
	}
}

func TestLocalForwards(t *testing.T) {
	src := `
[[hosts]]
name = "relay"
target = "relay-host"
local_forwards = ["22043:22"]

[[hosts]]
name = "mixed"
target = "mixed-host"
forwards = ["10974:9974"]
local_forwards = ["22054:22"]
`
	cfg, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	relay := cfg.Hosts[0]
	if relay.HasReverse() || !relay.HasLocal() {
		t.Errorf("relay host flags wrong: %+v", relay)
	}
	if len(relay.LocalForwards) != 1 || relay.LocalForwards[0] != (LocalForward{Local: 22043, Remote: 22}) {
		t.Fatalf("local forwards = %+v", relay.LocalForwards)
	}
	if got := relay.LocalForwardsSpec(); got != "22043:22" {
		t.Errorf("LocalForwardsSpec = %q", got)
	}

	gotArgs := relay.SSHArgs()
	wantArgs := []string{
		"-N",
		"-o", "BatchMode=yes",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-o", "ConnectTimeout=15",
		"-L", "127.0.0.1:22043:127.0.0.1:22",
		"relay-host",
	}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("SSHArgs mismatch\n got: %#v\nwant: %#v", gotArgs, wantArgs)
	}

	mixed := cfg.Hosts[1]
	if !mixed.HasReverse() || !mixed.HasLocal() {
		t.Errorf("mixed host flags wrong: %+v", mixed)
	}
	mixedArgs := mixed.SSHArgs()
	wantTail := []string{
		"-R", "127.0.0.1:10974:127.0.0.1:9974",
		"-L", "127.0.0.1:22054:127.0.0.1:22",
		"mixed-host",
	}
	if !reflect.DeepEqual(mixedArgs[len(mixedArgs)-len(wantTail):], wantTail) {
		t.Fatalf("mixed SSHArgs tail = %#v, want %#v", mixedArgs[len(mixedArgs)-len(wantTail):], wantTail)
	}
}

func TestLocalForwardValidation(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"bad local forward", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nlocal_forwards=[\"abc\"]", "want localPort:remotePort"},
		{"three parts", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nlocal_forwards=[\"1:2:3\"]", "want localPort:remotePort"},
		{"local port zero", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nlocal_forwards=[\"0:22\"]", "out of range"},
		{"remote port big", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nlocal_forwards=[\"22043:70000\"]", "out of range"},
		{"dup local port", "[[hosts]]\nname=\"a\"\ntarget=\"h\"\nlocal_forwards=[\"22043:22\",\"22043:23\"]", "duplicate local port"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse(tc.src)
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.want)
			}
		})
	}
}
