package installer

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ProfileComponents returns the ordered list of pinned catalog components for an install profile.
func ProfileComponents(profile string) ([]string, error) {
	switch strings.ToLower(strings.TrimSpace(profile)) {
	case "", "core":
		return nil, nil
	case "minimal":
		return []string{"caddy", "php"}, nil
	case "web":
		return []string{"caddy", "php", "mariadb", "phpmyadmin", "restic"}, nil
	case "full":
		return []string{"caddy", "php", "mariadb", "phpmyadmin", "roundcube", "stalwart", "sftpgo", "restic", "coredns"}, nil
	default:
		return nil, fmt.Errorf("unknown install profile %q (valid: core, minimal, web, full)", profile)
	}
}

// ComponentTargetDir maps a catalog service name to its isolated Zero-Trace folder under rootDir.
func ComponentTargetDir(rootDir, name string) string {
	switch name {
	case "php":
		return filepath.Join(rootDir, "data", "runtimes", "php", "8.3")
	case "phpmyadmin":
		return filepath.Join(rootDir, "data", "apps", "phpmyadmin")
	case "roundcube":
		return filepath.Join(rootDir, "data", "apps", "webmail", "roundcube")
	case "snappymail":
		return filepath.Join(rootDir, "data", "apps", "webmail", "snappymail")
	default:
		return filepath.Join(rootDir, "services", name)
	}
}

// InstallStackComponent downloads, SHA-256 verifies, and extracts a single catalog component under rootDir.
func InstallStackComponent(ctx context.Context, rootDir, name string, client *http.Client) (string, int, error) {
	cat, err := LoadCatalog()
	if err != nil {
		return "", 0, err
	}
	art, ok := cat.Find(name, runtime.GOOS, runtime.GOARCH)
	if !ok {
		// MariaDB Foundation does not publish generic linux/arm64 bintars; allow system mariadbd installed by install.sh.
		if name == "mariadb" && runtime.GOOS == "linux" && runtime.GOARCH == "arm64" {
			if _, err := exec.LookPath("mariadbd"); err == nil {
				return "system-mariadbd", 0, nil
			}
		}
		return "", 0, fmt.Errorf("no catalog artifact for %s on %s/%s", name, runtime.GOOS, runtime.GOARCH)
	}
	if len(strings.TrimSpace(art.SHA256)) != 64 {
		return "", 0, fmt.Errorf("refusing unpinned artifact for %s (invalid sha256)", name)
	}
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Minute}
	}
	dest := ComponentTargetDir(rootDir, name)
	return DownloadAndExtract(ctx, client, art.URL, art.SHA256, dest)
}
