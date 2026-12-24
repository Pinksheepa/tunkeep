//go:build windows

package install

import (
	"encoding/binary"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestBuildVBS(t *testing.T) {
	vbs := BuildVBS(`C:\Tools\tunkeep.exe`, `C:\Users\me\AppData\Roaming\tunkeep\config.toml`, `C:\Users\me\AppData\Local\tunkeep`)
	if !strings.Contains(vbs, `CreateObject("WScript.Shell")`) {
		t.Fatalf("missing shell object: %s", vbs)
	}
	want := `rc = shell.Run("""C:\Tools\tunkeep.exe"" up --config ""C:\Users\me\AppData\Roaming\tunkeep\config.toml"" --state-dir ""C:\Users\me\AppData\Local\tunkeep""", 0, True)`
	if !strings.Contains(vbs, want) {
		t.Fatalf("unexpected Run line:\n%s\nwant substring:\n%s", vbs, want)
	}
	if !strings.Contains(vbs, "WScript.Quit rc") {
		t.Fatalf("exit code not propagated:\n%s", vbs)
	}
}

func TestBuildVBSWithoutStateDir(t *testing.T) {
	vbs := BuildVBS(`C:\t\a.exe`, `C:\t\c.toml`, "")
	if strings.Contains(vbs, "--state-dir") {
		t.Fatalf("state-dir should be omitted: %s", vbs)
	}
}

func TestBuildTaskXML(t *testing.T) {
	xml := BuildTaskXML(`PC\alice`, `C:\a&b\launch.vbs`)
	for _, want := range []string{
		`<UserId>PC\alice</UserId>`,
		`<LogonType>InteractiveToken</LogonType>`,
		`<Delay>PT30S</Delay>`,
		`<Arguments>//B //NoLogo "C:\a&amp;b\launch.vbs"</Arguments>`,
		`<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>`,
		`<Count>999</Count>`,
		`<Command>C:\Windows\System32\wscript.exe</Command>`,
	} {
		if !strings.Contains(xml, want) {
			t.Errorf("xml missing %q", want)
		}
	}
}

func TestEncodeUTF16LE(t *testing.T) {
	src := `<?xml version="1.0"?><a>tunkeep 隧道</a>`
	b := encodeUTF16LE(src)
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xFE {
		t.Fatalf("missing UTF-16LE BOM")
	}
	units := make([]uint16, 0, (len(b)-2)/2)
	for i := 2; i+1 < len(b); i += 2 {
		units = append(units, binary.LittleEndian.Uint16(b[i:]))
	}
	if got := string(utf16.Decode(units)); got != src {
		t.Fatalf("roundtrip mismatch: %q", got)
	}
}
