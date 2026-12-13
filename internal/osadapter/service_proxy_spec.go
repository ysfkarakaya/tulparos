package osadapter

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// ProxyServiceSpec holds the persisted configuration for a non-SCM Windows child service
// supervised by `tulpar service-proxy` under Windows Service Control Manager (prevents Error 1053
// and preserves WorkDir + Env such as SFTPGO_DEFAULT_ADMIN_PASSWORD).
type ProxyServiceSpec struct {
	Name     string            `json:"name"`
	ExecPath string            `json:"exec_path"`
	Args     []string          `json:"args"`
	WorkDir  string            `json:"work_dir"`
	Env      map[string]string `json:"env,omitempty"`
	LogPath  string            `json:"log_path,omitempty"`
}

// SaveProxyServiceSpec writes a ProxyServiceSpec with restricted permissions (0600) because
// Env may contain bootstrap credentials.
func SaveProxyServiceSpec(path string, spec ProxyServiceSpec) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create service spec dir: %w", err)
	}
	raw, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(raw, '\n'), 0o600)
}

// LoadProxyServiceSpec reads a ProxyServiceSpec from disk.
func LoadProxyServiceSpec(path string) (*ProxyServiceSpec, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var spec ProxyServiceSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, err
	}
	return &spec, nil
}
