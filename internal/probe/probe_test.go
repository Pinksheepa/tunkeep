package probe

import (
	"reflect"
	"testing"

	"tunkeep/internal/config"
)

const ssSample = `State   Recv-Q  Send-Q  Local Address:Port   Peer Address:Port
LISTEN  0       128     127.0.0.1:10974      0.0.0.0:*
LISTEN  0       4096    0.0.0.0:22           0.0.0.0:*
LISTEN  0       128     127.0.0.1:10975      0.0.0.0:*
`

func TestMissingPortsAllListening(t *testing.T) {
	fw := []config.Forward{{Remote: 10974, Local: 9974}, {Remote: 10975, Local: 9975}}
	if got := MissingPorts(ssSample, fw); len(got) != 0 {
		t.Fatalf("expected none missing, got %v", got)
	}
}

func TestMissingPortsOneMissing(t *testing.T) {
	fw := []config.Forward{{Remote: 10974, Local: 9974}, {Remote: 20000, Local: 9975}}
	got := MissingPorts(ssSample, fw)
	if !reflect.DeepEqual(got, []int{20000}) {
		t.Fatalf("MissingPorts = %v, want [20000]", got)
	}
}

func TestMissingPortsPrefixCollision(t *testing.T) {
	// 1097 must not match the listener on 10974.
	fw := []config.Forward{{Remote: 1097, Local: 9974}}
	got := MissingPorts(ssSample, fw)
	if !reflect.DeepEqual(got, []int{1097}) {
		t.Fatalf("MissingPorts = %v, want [1097]", got)
	}
}

func TestMissingPortsEmptyOutput(t *testing.T) {
	fw := []config.Forward{{Remote: 10974, Local: 9974}}
	got := MissingPorts("", fw)
	if !reflect.DeepEqual(got, []int{10974}) {
		t.Fatalf("MissingPorts = %v, want [10974]", got)
	}
}
