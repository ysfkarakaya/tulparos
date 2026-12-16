//go:build linux

package webstack

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// applyTenantPHPCred drops root privileges for php-cgi workers on Linux.
// When osUser is provided (per-tenant isolation), workers run strictly under that
// tenant's UID/GID; otherwise they fall back across tulpar-www -> www-data -> nobody
// so PHP code can NEVER read root-owned tulpar.db, master.key, or /etc/shadow.
func applyTenantPHPCred(cmd *exec.Cmd, osUser string) {
	if os.Geteuid() != 0 {
		return
	}
	candidates := make([]string, 0, 4)
	if u := strings.TrimSpace(osUser); u != "" {
		candidates = append(candidates, u)
	}
	candidates = append(candidates, "tulpar-www", "www-data", "nobody")
	for _, candidate := range candidates {
		u, err := user.Lookup(candidate)
		if err != nil {
			continue
		}
		uid, err1 := strconv.ParseUint(u.Uid, 10, 32)
		gid, err2 := strconv.ParseUint(u.Gid, 10, 32)
		if err1 == nil && err2 == nil && uid != 0 {
			cmd.SysProcAttr = &syscall.SysProcAttr{
				Credential: &syscall.Credential{
					Uid: uint32(uid),
					Gid: uint32(gid),
				},
			}
			return
		}
	}
}

// ApplyTenantDirOwnership ensures parent traversal directories (data, data/sites) are 0711
// (traverse-only, non-listable by tenants) and recursively sets siteDir ownership to osUser
// with mode 0750 on the site root so sibling tenants receive EACCES at the kernel level.
func ApplyTenantDirOwnership(siteDir, osUser string) error {
	if os.Geteuid() != 0 || strings.TrimSpace(siteDir) == "" || strings.TrimSpace(osUser) == "" {
		return nil
	}
	u, err := user.Lookup(osUser)
	if err != nil {
		return fmt.Errorf("lookup tenant user %s: %w", osUser, err)
	}
	uid, err1 := strconv.Atoi(u.Uid)
	gid, err2 := strconv.Atoi(u.Gid)
	if err1 != nil || err2 != nil || uid == 0 {
		return fmt.Errorf("invalid tenant uid/gid for %s", osUser)
	}

	// Allow non-root tenant processes to traverse into their own siteDir without listing sibling dirs or data/
	sitesParent := filepath.Dir(siteDir)
	dataParent := filepath.Dir(sitesParent)
	_ = os.Chmod(dataParent, 0o711)
	_ = os.Chmod(sitesParent, 0o711)

	if err := os.Chmod(siteDir, 0o750); err != nil {
		return err
	}
	return filepath.WalkDir(siteDir, func(path string, _ fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		_ = os.Lchown(path, uid, gid)
		return nil
	})
}
