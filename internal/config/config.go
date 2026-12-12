package config

import (
	"fmt"
	"path/filepath"
)

// Config holds runtime configuration for the TulparOS server.
type Config struct {
	Host       string
	Port       int
	Dev        bool
	Sandbox    bool
	TLSEnabled bool
	DataDir    string
	ViteURL    string
}

// DefaultConfig returns safe development-friendly defaults.
func DefaultConfig() Config {
	return Config{
		Host:    "127.0.0.1",
		Port:    9090,
		Dev:     false,
		Sandbox: false,
		DataDir: ".dev-data",
		ViteURL: "",
	}
}

// Addr returns host:port listen address.
func (c Config) Addr() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

// DBPath returns the SQLite database path inside DataDir.
func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "tulpar.db")
}

// MasterKeyPath returns the Secrets Vault master key path inside DataDir.
func (c Config) MasterKeyPath() string {
	return filepath.Join(c.DataDir, "master.key")
}
