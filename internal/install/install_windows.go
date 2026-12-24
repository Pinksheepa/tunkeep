//go:build windows

package install

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"tunkeep/internal/procutil"
)

func schtasksPath() string {
	return filepath.Join(os.Getenv("WINDIR"), "System32", "schtasks.exe")
}

func runSchTasks(args ...string) (string, error) {
	cmd := exec.Command(schtasksPath(), args...)
	cmd.SysProcAttr = procutil.HideWindow()
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// BuildVBS renders the hidden launcher script (SPEC §9.1).
func BuildVBS(exe, configPath, stateDir string) string {
	cmdline := fmt.Sprintf(`"%s" up --config "%s"`, exe, configPath)
	if stateDir != "" {
		cmdline += fmt.Sprintf(` --state-dir "%s"`, stateDir)
	}
	escaped := strings.ReplaceAll(cmdline, `"`, `""`)
	// Task Scheduler can record a nonzero exit code without restarting the
	// action. Retry within the launcher and return the final result.
	return "Option Explicit\r\n" +
		"Const maxRetries = 3\r\n" +
		"Dim shell, rc, retry\r\n" +
		"Set shell = CreateObject(\"WScript.Shell\")\r\n" +
		"For retry = 0 To maxRetries\r\n" +
		fmt.Sprintf("    rc = shell.Run(\"%s\", 0, True)\r\n", escaped) +
		"    If rc = 0 Or retry = maxRetries Then WScript.Quit rc\r\n" +
		"    WScript.Sleep 60000\r\n" +
		"Next\r\n"
}

// BuildTaskXML renders the Task Scheduler definition (SPEC §9.1).
func BuildTaskXML(user, vbsPath string) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.3" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>tunkeep reverse tunnel supervisor</Description>
  </RegistrationInfo>
  <Principals>
    <Principal id="Author">
      <UserId>%s</UserId>
      <LogonType>InteractiveToken</LogonType>
    </Principal>
  </Principals>
  <Settings>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <RestartOnFailure><Count>999</Count><Interval>PT1M</Interval></RestartOnFailure>
    <StartWhenAvailable>true</StartWhenAvailable>
    <UseUnifiedSchedulingEngine>true</UseUnifiedSchedulingEngine>
  </Settings>
  <Triggers>
    <LogonTrigger>
      <Delay>PT30S</Delay>
      <UserId>%s</UserId>
    </LogonTrigger>
  </Triggers>
  <Actions Context="Author">
    <Exec>
      <Command>C:\Windows\System32\wscript.exe</Command>
      <Arguments>//B //NoLogo "%s"</Arguments>
    </Exec>
  </Actions>
</Task>
`, xmlEscape(user), xmlEscape(user), xmlEscape(vbsPath))
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func encodeUTF16LE(s string) []byte {
	units := utf16.Encode([]rune(s))
	b := make([]byte, 2+2*len(units))
	b[0], b[1] = 0xFF, 0xFE
	for i, u := range units {
		binary.LittleEndian.PutUint16(b[2+2*i:], u)
	}
	return b
}

func currentUser() string {
	d := os.Getenv("USERDOMAIN")
	u := os.Getenv("USERNAME")
	if d == "" {
		return u
	}
	return d + `\` + u
}

// Install writes the hidden launcher + task XML and registers the per-user
// logon task via schtasks (no admin rights required, SPEC §9.1).
func Install(opts Options) (string, error) {
	if err := os.MkdirAll(opts.StateDir, 0o755); err != nil {
		return "", err
	}
	vbsPath := filepath.Join(opts.StateDir, "tunkeep-launch.vbs")
	xmlPath := filepath.Join(opts.StateDir, "tunkeep-task.xml")
	if err := os.WriteFile(vbsPath, []byte(BuildVBS(opts.ExePath, opts.ConfigPath, opts.StateDir)), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(xmlPath, encodeUTF16LE(BuildTaskXML(currentUser(), vbsPath)), 0o644); err != nil {
		return "", err
	}
	if out, err := runSchTasks("/Create", "/TN", DefaultTaskName, "/XML", xmlPath, "/F"); err != nil {
		return out, fmt.Errorf("schtasks /Create failed: %v: %s", err, out)
	}
	return fmt.Sprintf("installed task %q (current user, logon trigger, hidden launcher)\n  launcher: %s\n  task xml: %s",
		DefaultTaskName, vbsPath, xmlPath), nil
}

// Uninstall deletes the scheduled task and the generated launcher/XML files.
func Uninstall(stateDir string) (string, error) {
	out, err := runSchTasks("/Delete", "/TN", DefaultTaskName, "/F")
	if err != nil {
		return out, fmt.Errorf("schtasks /Delete failed: %v: %s", err, out)
	}
	var removed []string
	for _, p := range []string{
		filepath.Join(stateDir, "tunkeep-launch.vbs"),
		filepath.Join(stateDir, "tunkeep-task.xml"),
	} {
		if err := os.Remove(p); err == nil {
			removed = append(removed, p)
		}
	}
	msg := fmt.Sprintf("deleted task %q", DefaultTaskName)
	if len(removed) > 0 {
		msg += "\n  removed: " + strings.Join(removed, ", ")
	}
	return msg, nil
}

// Status reports whether the scheduled task is registered.
func Status(stateDir string) (bool, string) {
	if _, err := runSchTasks("/Query", "/TN", DefaultTaskName); err == nil {
		return true, fmt.Sprintf("task %q registered", DefaultTaskName)
	}
	return false, fmt.Sprintf("task %q not registered", DefaultTaskName)
}
