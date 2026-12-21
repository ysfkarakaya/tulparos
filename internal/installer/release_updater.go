package installer

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	DefaultReleaseRepo    = "ysfkarakaya/tulparos"
	DefaultReleaseAPIBase = "https://api.github.com"
)

// ReleaseAssetInfo describes a platform-matched release binary and its verified SHA-256 digest.
type ReleaseAssetInfo struct {
	TagName        string `json:"tag_name"`
	ReleaseName    string `json:"release_name"`
	HTMLURL        string `json:"html_url"`
	PublishedAt    string `json:"published_at"`
	AssetName      string `json:"asset_name"`
	AssetURL       string `json:"asset_url"`
	ExpectedSHA256 string `json:"expected_sha256"`
}

// LatestReleaseUpdateOptions configures UpdateFromLatestRelease.
type LatestReleaseUpdateOptions struct {
	RootDir        string
	RepoSlug       string
	APIBase        string
	GOOS           string
	GOARCH         string
	HealthCheckURL string
	HealthProbeFn  func(context.Context) error
}

// ReleaseUpdateResult summarizes a completed binary update from GitHub Releases.
type ReleaseUpdateResult struct {
	TagName        string `json:"tag_name"`
	AssetName      string `json:"asset_name"`
	AssetSHA256    string `json:"asset_sha256"`
	BinaryPath     string `json:"binary_path"`
	HTMLURL        string `json:"html_url"`
	RestartPending bool   `json:"restart_pending"`
}

// ExpectedReleaseAssetName returns the canonical GitHub Release filename for the given OS/arch.
func ExpectedReleaseAssetName(goos, goarch string) (string, error) {
	switch goos + "/" + goarch {
	case "windows/amd64":
		return "tulpar-windows-amd64.exe", nil
	case "linux/amd64":
		return "tulpar-linux-amd64.tar.gz", nil
	case "linux/arm64":
		return "tulpar-linux-arm64.tar.gz", nil
	default:
		return "", fmt.Errorf("no prebuilt release binary for %s/%s", goos, goarch)
	}
}

// ParseSHA256Sums extracts the 64-char hex digest for targetFile from a standard SHA256SUMS.txt body.
func ParseSHA256Sums(content, targetFile string) (string, error) {
	targetFile = filepath.Base(strings.TrimSpace(targetFile))
	if targetFile == "" {
		return "", errors.New("target filename is empty")
	}
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		digest := strings.ToLower(strings.TrimSpace(fields[0]))
		name := strings.TrimPrefix(strings.TrimSpace(fields[1]), "*")
		name = filepath.Base(strings.TrimPrefix(name, "./"))
		if name != targetFile {
			continue
		}
		if len(digest) != 64 {
			return "", fmt.Errorf("invalid sha256 length for %s", targetFile)
		}
		if _, err := hex.DecodeString(digest); err != nil {
			return "", fmt.Errorf("invalid sha256 hex for %s: %w", targetFile, err)
		}
		return digest, nil
	}
	return "", fmt.Errorf("checksum for %s not found in SHA256SUMS.txt", targetFile)
}

// FetchLatestReleaseAsset queries GitHub Releases for the latest version matching goos/goarch
// and verifies its digest from the release's SHA256SUMS.txt asset.
func FetchLatestReleaseAsset(ctx context.Context, apiBase, repoSlug, goos, goarch string) (*ReleaseAssetInfo, error) {
	if strings.TrimSpace(apiBase) == "" {
		apiBase = DefaultReleaseAPIBase
	}
	if strings.TrimSpace(repoSlug) == "" {
		repoSlug = DefaultReleaseRepo
	}
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	wantAsset, err := ExpectedReleaseAssetName(goos, goarch)
	if err != nil {
		return nil, err
	}

	client := &http.Client{Timeout: 30 * time.Second}
	relURL := strings.TrimRight(apiBase, "/") + "/repos/" + repoSlug + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, relURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "TulparOS-Updater")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("query latest release: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("github releases returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var rel struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
		Assets      []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("decode release metadata: %w", err)
	}

	var assetURL, sumsURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case wantAsset:
			assetURL = a.BrowserDownloadURL
		case "SHA256SUMS.txt":
			sumsURL = a.BrowserDownloadURL
		}
	}
	if assetURL == "" {
		return nil, fmt.Errorf("release %s does not contain asset %s", rel.TagName, wantAsset)
	}
	if sumsURL == "" {
		return nil, fmt.Errorf("release %s does not contain SHA256SUMS.txt", rel.TagName)
	}

	sReq, err := http.NewRequestWithContext(ctx, http.MethodGet, sumsURL, nil)
	if err != nil {
		return nil, err
	}
	sReq.Header.Set("User-Agent", "TulparOS-Updater")
	sResp, err := client.Do(sReq)
	if err != nil {
		return nil, fmt.Errorf("download SHA256SUMS.txt: %w", err)
	}
	defer func() { _ = sResp.Body.Close() }()
	if sResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("SHA256SUMS.txt returned HTTP %d", sResp.StatusCode)
	}
	sumsBytes, err := io.ReadAll(io.LimitReader(sResp.Body, 256<<10))
	if err != nil {
		return nil, err
	}
	expectedSHA, err := ParseSHA256Sums(string(sumsBytes), wantAsset)
	if err != nil {
		return nil, err
	}

	return &ReleaseAssetInfo{
		TagName:        rel.TagName,
		ReleaseName:    rel.Name,
		HTMLURL:        rel.HTMLURL,
		PublishedAt:    rel.PublishedAt,
		AssetName:      wantAsset,
		AssetURL:       assetURL,
		ExpectedSHA256: expectedSHA,
	}, nil
}

// DownloadAndStageReleaseBinary downloads the release asset, verifies its SHA-256 against
// asset.ExpectedSHA256, extracts the executable if it is a .tar.gz archive, and returns
// the staged binary path along with the staged binary's own SHA-256 hex digest.
func DownloadAndStageReleaseBinary(ctx context.Context, asset *ReleaseAssetInfo, tmpDir string) (string, string, error) {
	if asset == nil || asset.AssetURL == "" || asset.ExpectedSHA256 == "" {
		return "", "", errors.New("incomplete release asset metadata")
	}
	if err := os.MkdirAll(tmpDir, 0o750); err != nil {
		return "", "", err
	}

	client := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.AssetURL, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "TulparOS-Updater")
	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("download release asset: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("download release asset HTTP %d", resp.StatusCode)
	}

	dlPath := filepath.Join(tmpDir, filepath.Base(asset.AssetName))
	out, err := os.OpenFile(dlPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o750)
	if err != nil {
		return "", "", err
	}
	hasher := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(out, hasher), io.LimitReader(resp.Body, 256<<20))
	closeErr := out.Close()
	if copyErr != nil {
		return "", "", fmt.Errorf("write release asset: %w", copyErr)
	}
	if closeErr != nil {
		return "", "", closeErr
	}

	gotHex := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(gotHex, asset.ExpectedSHA256) {
		_ = os.Remove(dlPath)
		return "", "", fmt.Errorf("SHA-256 mismatch for %s: got %s, want %s", asset.AssetName, gotHex, asset.ExpectedSHA256)
	}

	// Windows direct binary
	if strings.HasSuffix(strings.ToLower(asset.AssetName), ".exe") {
		return dlPath, gotHex, nil
	}

	// Linux .tar.gz archive -> extract tulpar binary safely
	if strings.HasSuffix(strings.ToLower(asset.AssetName), ".tar.gz") {
		binPath, binSHA, err := extractTulparFromTarGz(dlPath, tmpDir)
		if err != nil {
			return "", "", err
		}
		return binPath, binSHA, nil
	}

	return dlPath, gotHex, nil
}

func extractTulparFromTarGz(archivePath, destDir string) (string, string, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = f.Close() }()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", "", fmt.Errorf("open gzip stream: %w", err)
	}
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", "", fmt.Errorf("read tar entry: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		base := filepath.Base(hdr.Name)
		if base != "tulpar" && base != "tulpar.exe" {
			continue
		}
		outPath := filepath.Join(destDir, base)
		out, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return "", "", err
		}
		h := sha256.New()
		_, copyErr := io.Copy(io.MultiWriter(out, h), io.LimitReader(tr, 200<<20))
		closeErr := out.Close()
		if copyErr != nil {
			return "", "", copyErr
		}
		if closeErr != nil {
			return "", "", closeErr
		}
		return outPath, hex.EncodeToString(h.Sum(nil)), nil
	}
	return "", "", errors.New("tulpar binary not found inside release archive")
}

// UpdateFromLatestRelease performs an end-to-end SHA-256 verified update from GitHub Releases
// using Manager.Update (WAL DB snapshot + atomic Rename-Swap + automatic rollback).
func (m *Manager) UpdateFromLatestRelease(ctx context.Context, opts LatestReleaseUpdateOptions) (*ReleaseUpdateResult, error) {
	if opts.RootDir == "" {
		opts.RootDir = m.adapter.DefaultRootDir()
	}
	asset, err := FetchLatestReleaseAsset(ctx, opts.APIBase, opts.RepoSlug, opts.GOOS, opts.GOARCH)
	if err != nil {
		return nil, err
	}

	tmpDir, err := os.MkdirTemp("", "tulpar-release-update-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	candidatePath, candidateSHA, err := DownloadAndStageReleaseBinary(ctx, asset, tmpDir)
	if err != nil {
		return nil, err
	}

	if err := m.Update(ctx, UpdateOptions{
		RootDir:         opts.RootDir,
		CandidateBinary: candidatePath,
		ExpectedSHA256:  candidateSHA,
		ExpectedVersion: asset.TagName,
		HealthCheckURL:  opts.HealthCheckURL,
		HealthProbeFn:   opts.HealthProbeFn,
	}); err != nil {
		return nil, err
	}

	// Update manifest version if present
	if mf, err := LoadManifest(opts.RootDir); err == nil && mf != nil {
		mf.TulparVersion = asset.TagName
		if mf.RootDir == "" {
			mf.RootDir = opts.RootDir
		}
		if err := mf.Save(); err != nil {
			return nil, fmt.Errorf("binary staged, manifest save failed: %w", err)
		}
	}

	return &ReleaseUpdateResult{
		TagName:        asset.TagName,
		AssetName:      asset.AssetName,
		AssetSHA256:    asset.ExpectedSHA256,
		BinaryPath:     filepath.Join(opts.RootDir, "bin", BinaryName()),
		HTMLURL:        asset.HTMLURL,
		RestartPending: true,
	}, nil
}
