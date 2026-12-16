package installer

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"
)

const ManifestSchemaVersion = 1

// Manifest records every host modification made by TulparOS so uninstall leaves zero trace (plan.md §6.2).
type Manifest struct {
	SchemaVersion  int      `json:"schema_version"`
	InstalledAt    string   `json:"installed_at"`
	TulparVersion  string   `json:"tulpar_version"`
	OS             string   `json:"os"`
	RootDir        string   `json:"root_dir"`
	PanelPort      int      `json:"panel_port"`
	Services       []string `json:"services"`
	FirewallRules  []string `json:"firewall_rules"`
	OSUsers         []string `json:"os_users"`
	ScheduledTasks  []string `json:"scheduled_tasks"`
	PathEntries     []string `json:"path_entries"`
	StackProfile    string   `json:"stack_profile,omitempty"`
	StackComponents []string `json:"stack_components,omitempty"`
}

// NewManifest returns an initialized manifest for a fresh install.
func NewManifest(rootDir, ver string, port int) *Manifest {
	return &Manifest{
		SchemaVersion:  ManifestSchemaVersion,
		InstalledAt:    time.Now().UTC().Format(time.RFC3339),
		TulparVersion:  ver,
		OS:             runtime.GOOS,
		RootDir:        rootDir,
		PanelPort:      port,
		Services:       []string{},
		FirewallRules:  []string{},
		OSUsers:        []string{},
		ScheduledTasks: []string{},
		PathEntries:    []string{},
	}
}

// ManifestPath returns the standard location of install-manifest.json under rootDir.
func ManifestPath(rootDir string) string {
	return filepath.Join(rootDir, "config", "install-manifest.json")
}

// LoadManifest loads install-manifest.json from rootDir.
func LoadManifest(rootDir string) (*Manifest, error) {
	raw, err := os.ReadFile(ManifestPath(rootDir))
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	return &m, nil
}

// Save writes the manifest atomically (temp file + rename) to prevent partial corruption.
func (m *Manifest) Save() error {
	target := ManifestPath(m.RootDir)
	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return fmt.Errorf("create manifest dir: %w", err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal manifest: %w", err)
	}
	tmp := target + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o640); err != nil {
		return fmt.Errorf("write temp manifest: %w", err)
	}
	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit manifest: %w", err)
	}
	return nil
}

func appendUnique(slice *[]string, val string) {
	if val == "" || slices.Contains(*slice, val) {
		return
	}
	*slice = append(*slice, val)
}

func (m *Manifest) RecordService(name string)      { appendUnique(&m.Services, name) }
func (m *Manifest) RecordFirewallRule(name string) { appendUnique(&m.FirewallRules, name) }
func (m *Manifest) RecordOSUser(name string) { appendUnique(&m.OSUsers, name) }

func (m *Manifest) RemoveOSUser(name string) {
	if name == "" {
		return
	}
	out := m.OSUsers[:0]
	for _, u := range m.OSUsers {
		if u != name {
			out = append(out, u)
		}
	}
	m.OSUsers = out
}
func (m *Manifest) RecordTask(name string)         { appendUnique(&m.ScheduledTasks, name) }
func (m *Manifest) RecordPathEntry(p string)         { appendUnique(&m.PathEntries, p) }
func (m *Manifest) RecordStackComponent(name string) { appendUnique(&m.StackComponents, name) }
