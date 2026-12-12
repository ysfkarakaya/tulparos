package modules

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func checkWPFlags(t *testing.T, dir string, debug bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "wp-config.php"))
	if err != nil {
		t.Fatal(err)
	}
	flags := "define('WP_DEBUG', false);\ndefine('WP_AUTO_UPDATE_CORE', 'minor');"
	want := "[false,\"minor\"]"
	if debug {
		flags = "define('WP_DEBUG', true);\ndefine('WP_AUTO_UPDATE_CORE', false);"
		want = "[true,false]"
	}
	if !strings.Contains(string(raw), flags) {
		t.Fatal("incorrect constants")
	}
	php, err := exec.LookPath("php")
	if err != nil {
		return
	}
	// Execute only the two literal declarations, never user-provided site code.
	out, err := exec.Command(php, "-n", "-r", flags+" echo json_encode([WP_DEBUG, WP_AUTO_UPDATE_CORE]);").Output()
	if err != nil || string(out) != want {
		t.Fatal("PHP flags", err)
	}
}
func TestWPConfigRefusesAmbiguousFlags(t *testing.T) {
	basic := "define('WP_DEBUG', false);\ndefine('WP_AUTO_UPDATE_CORE', 'minor');"
	for _, s := range []string{"", basic + "\n" + basic, strings.Replace(basic, "false", "getenv('DEBUG')", 1), "/*\n" + basic + "\n*/", "require 'wp-settings.php';\n" + basic} {
		if _, err := wpSettings([]byte(s), true, false); err == nil {
			t.Fatal("ambiguous config accepted")
		}
	}
}
