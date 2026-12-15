//go:build linux

package webstack

import (
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"syscall"
)

// applyUnprivilegedPHPCred drops root privileges for php-cgi workers on Linux
// (falling back across tulpar-www -> www-data -> nobody) so customer PHP code
// can NEVER read root-owned tulpar.db, master.key, or /etc/shadow.
func applyUnprivilegedPHPCred(cmd *exec.Cmd) {
	if os.Geteuid() != 0 {
		return
	}
	for _, candidate := range []string{"tulpar-www", "www-data", "nobody"} {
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
