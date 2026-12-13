package plugin

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var validPluginID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,48}$`)

// UISlotDecl declares where a plugin injects a UI widget, tab, or menu item (plan.md §7.4).
type UISlotDecl struct {
	Slot        string `json:"slot"` // sidebar.admin | dashboard.widgets | domain.tabs | settings.tabs
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Badge       string `json:"badge,omitempty"`
}

// SettingField defines a declarative JSON Schema UI field rendered automatically by TulparOS.
type SettingField struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"` // text | password | number | boolean | select
	Default     any    `json:"default,omitempty"`
	Placeholder string `json:"placeholder,omitempty"`
	Options     []string `json:"options,omitempty"`
}

// Manifest matches plugin.json (plan.md §7.1).
type Manifest struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Version        string         `json:"version"`
	MinCoreVersion string         `json:"min_core_version,omitempty"`
	Author         string         `json:"author"`
	License        string         `json:"license,omitempty"`
	Description    string         `json:"description,omitempty"`
	Runtime        string         `json:"runtime"` // sandbox-js | process-rpc
	Entry          string         `json:"entry"`
	Permissions    []string       `json:"permissions"`
	UISlots        []UISlotDecl   `json:"ui_slots,omitempty"`
	SettingsSchema []SettingField `json:"settings_schema,omitempty"`
}

// ParseManifest validates and decodes plugin.json bytes.
func ParseManifest(raw []byte) (*Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("invalid plugin.json: %w", err)
	}
	if !validPluginID.MatchString(m.ID) {
		return nil, fmt.Errorf("invalid plugin id %q (use lowercase alphanumeric + hyphen)", m.ID)
	}
	if m.Name == "" || m.Version == "" {
		return nil, errors.New("plugin name and version are required")
	}
	if m.Runtime != "sandbox-js" && m.Runtime != "process-rpc" {
		return nil, fmt.Errorf("unsupported plugin runtime %q (must be sandbox-js or process-rpc)", m.Runtime)
	}
	if m.Entry == "" {
		return nil, errors.New("plugin entry file is required")
	}
	if strings.Contains(m.Entry, "\\") || strings.Contains(m.Entry, "\x00") || filepath.IsAbs(m.Entry) {
		return nil, fmt.Errorf("invalid plugin entry path %q", m.Entry)
	}
	cleanEntry := filepath.ToSlash(filepath.Clean(m.Entry))
	if cleanEntry == "." || cleanEntry == ".." || strings.HasPrefix(cleanEntry, "../") || strings.HasPrefix(cleanEntry, "/") {
		return nil, fmt.Errorf("plugin entry path escapes plugin directory: %q", m.Entry)
	}
	m.Entry = cleanEntry
	if m.Permissions == nil {
		m.Permissions = []string{}
	}
	return &m, nil
}
