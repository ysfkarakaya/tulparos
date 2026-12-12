//go:build !windows && !linux

package osadapter

// NewNative falls back to SandboxAdapter on unsupported host operating systems.
func NewNative() OSAdapter {
	return NewSandbox()
}
