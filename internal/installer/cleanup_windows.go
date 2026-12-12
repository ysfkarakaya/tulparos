//go:build windows

package installer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// scheduleWindowsSelfCleanup launches a detached short-lived PowerShell script from %TEMP%
// to delete rootDir after the running tulpar.exe exits (plan.md §11.5 #2).
func scheduleWindowsSelfCleanup(rootDir string) error {
	escaped := strings.ReplaceAll(rootDir, "'", "''")
	script := fmt.Sprintf(`Start-Sleep -Seconds 2
Remove-Item -LiteralPath '%s' -Recurse -Force -ErrorAction SilentlyContinue
Remove-Item -LiteralPath $MyInvocation.MyCommand.Path -Force -ErrorAction SilentlyContinue
`, escaped)

	scriptPath := filepath.Join(os.TempDir(), "tulparos-self-cleanup.ps1")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		return err
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-ExecutionPolicy", "Bypass", "-File", scriptPath)
	return cmd.Start()
}
