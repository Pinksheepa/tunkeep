package selfheal

import (
	"context"
	"reflect"
	"testing"
	"time"

	"tunkeep/internal/config"
)

func TestParseEtime(t *testing.T) {
	cases := map[string]int{
		"05:07":       307,
		"12:34:56":    45296,
		"2-03:04:05":  2*86400 + 3*3600 + 4*60 + 5,
		"10-00:00:01": 10*86400 + 1,
		"bogus":       0,
		"":            0,
	}
	for in, want := range cases {
		if got := ParseEtime(in); got != want {
			t.Errorf("ParseEtime(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestParseStaleSessions(t *testing.T) {
	// Line shapes produced by `ps -ww -eo pid,etime,args`.
	ps := `    PID     ELAPSED COMMAND
 100044       00:05 sshd: alice
 200010       00:40 sshd: alice
 300020     2-03:04:05 sshd: alice
 400030       01:00 sshd: alice@notty
 400031       01:00 sshd: alice@pts/0
 500040       01:00 sshd: bob
 600050       01:00 sshd: alice2
 700060       00:10 sshd: alice
 800070       15:00 sshd: alice [priv]
 900080       00:30 root      sshd: alice
`
	got := ParseStaleSessions(ps, "alice", 15)
	want := []int{200010, 300020}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseStaleSessions = %v, want %v", got, want)
	}
}

func TestParseStaleSessionsNoMatches(t *testing.T) {
	ps := `    PID     ELAPSED COMMAND
 400030       01:00 sshd: alice@notty
 400031       01:00 sshd: alice@pts/0
 500040       01:00 sshd: other
`
	if got := ParseStaleSessions(ps, "alice", 15); len(got) != 0 {
		t.Fatalf("expected no candidates, got %v", got)
	}
}

func TestParseStaleSessionsMinAgeZero(t *testing.T) {
	ps := " 123 00:01 sshd: alice\n"
	if got := ParseStaleSessions(ps, "alice", 0); !reflect.DeepEqual(got, []int{123}) {
		t.Fatalf("expected [123], got %v", got)
	}
}

func TestCleanupSkipsLocalOnlyHost(t *testing.T) {
	h := config.Host{
		Heal:          config.HealSettings{CleanupStaleSessions: true, MinAgeSec: 15},
		LocalForwards: []config.LocalForward{{Local: 22043, Remote: 22}},
	}
	res := Cleanup(context.Background(), "tunkeep-test-missing-ssh", h, time.Second)
	if res.Attempted {
		t.Fatalf("Cleanup attempted for local-only host")
	}
}
