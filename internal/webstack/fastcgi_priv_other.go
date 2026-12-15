//go:build !linux

package webstack

import "os/exec"

// applyUnprivilegedPHPCred is a no-op on non-Linux hosts; PHP hardening still enforces
// open_basedir and disable_functions in php-cgi arguments.
func applyUnprivilegedPHPCred(_ *exec.Cmd) {}
