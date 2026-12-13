package installer

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

//go:embed catalog.lock.json
var embeddedCatalog []byte

// CatalogArtifact describes a pinned platform binary download and its expected SHA-256 digest.
type CatalogArtifact struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
}

// CatalogService describes a pinned portable service entry.
type CatalogService struct {
	Version   string                     `json:"version"`
	License   string                     `json:"license"`
	Artifacts map[string]CatalogArtifact `json:"artifacts"`
}

// ServiceCatalog represents catalog.lock.json.
type ServiceCatalog struct {
	SchemaVersion int                       `json:"schema_version"`
	Description   string                    `json:"description"`
	Services      map[string]CatalogService `json:"services"`
}

// LoadCatalog parses the embedded pinned service catalog.
func LoadCatalog() (*ServiceCatalog, error) {
	var c ServiceCatalog
	if err := json.Unmarshal(embeddedCatalog, &c); err != nil {
		return nil, fmt.Errorf("parse embedded catalog.lock.json: %w", err)
	}
	return &c, nil
}

// Find looks up a pinned artifact for a service and OS/architecture pair (e.g. "windows/amd64" or "any").
func (c *ServiceCatalog) Find(service, goos, goarch string) (CatalogArtifact, bool) {
	if c == nil {
		return CatalogArtifact{}, false
	}
	svc, ok := c.Services[service]
	if !ok {
		return CatalogArtifact{}, false
	}
	for _, key := range []string{goos + "/" + goarch, goos + "-" + goarch, "any"} {
		if art, found := svc.Artifacts[key]; found && art.URL != "" {
			return art, true
		}
	}
	return CatalogArtifact{}, false
}

// ComputeSHA256 returns the lowercase hex SHA-256 hash of a file on disk.
func ComputeSHA256(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("open file for sha256: %w", err)
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", fmt.Errorf("hash file: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// VerifySHA256 verifies a file matches expectedHex (case-insensitive) and rejects unpinned placeholders.
func VerifySHA256(filePath, expectedHex string) error {
	expected := strings.ToLower(strings.TrimSpace(expectedHex))
	if len(expected) != 64 {
		return errors.New("refusing to verify binary: expected SHA-256 must be a valid 64-character hex digest")
	}
	actual, err := ComputeSHA256(filePath)
	if err != nil {
		return err
	}
	if actual != expected {
		return fmt.Errorf("SHA-256 mismatch for %s: got %s, want %s", filePath, actual, expected)
	}
	return nil
}
