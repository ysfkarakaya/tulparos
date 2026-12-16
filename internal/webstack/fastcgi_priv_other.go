//go:build !linux

package webstack

import "os/exec"

// applyTenantPHPCred is a no-op on non-Linux hosts; PHP hardening still enforces
// open_basedir and disable_functions in php-cgi arguments.
func applyTenantPHPCred(_ *exec.Cmd, _ string) {}

// ApplyTenantDirOwnership is a no-op on non-Linux hosts.
func ApplyTenantDirOwnership(_, _ string) error { return nil }
