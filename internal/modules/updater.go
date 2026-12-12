package modules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ysfkarakaya/tulparos/internal/version"
)

const (
	DefaultGitHubRepo    = "ysfkarakaya/tulparos"
	DefaultGitHubAPIBase = "https://api.github.com"
)

// GitHubAPIBase can be overridden in tests.
var GitHubAPIBase = DefaultGitHubAPIBase

// UpdateCommitItem represents a recent commit from the upstream Git repository.
type UpdateCommitItem struct {
	SHA       string `json:"sha"`
	ShortSHA  string `json:"short_sha"`
	Message   string `json:"message"`
	Author    string `json:"author"`
	Date      string `json:"date"`
	URL       string `json:"url"`
	IsCurrent bool   `json:"is_current"`
}

// ReleaseInfo summarizes the latest GitHub Release if published.
type ReleaseInfo struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	PublishedAt string `json:"published_at"`
	HTMLURL     string `json:"html_url"`
	Body        string `json:"body"`
}

// SystemAboutInfo holds complete TulparOS version, Git, runtime, and update status metadata.
type SystemAboutInfo struct {
	AppName          string             `json:"app_name"`
	Version          string             `json:"version"`
	License          string             `json:"license"`
	RepoURL          string             `json:"repo_url"`
	RepoSlug         string             `json:"repo_slug"`
	GoVersion        string             `json:"go_version"`
	OS               string             `json:"os"`
	Arch             string             `json:"arch"`
	Mode             string             `json:"mode"`
	DataDir          string             `json:"data_dir"`
	ZeroTelemetry    bool               `json:"zero_telemetry"`
	GitRepoDetected  bool               `json:"git_repo_detected"`
	GitBranch        string             `json:"git_branch"`
	CurrentCommit    string             `json:"current_commit"`
	CurrentShortSHA  string             `json:"current_short_sha"`
	CurrentMessage   string             `json:"current_message"`
	CurrentDate      string             `json:"current_date"`
	WorkingTreeDirty bool               `json:"working_tree_dirty"`
	RemoteCommit     string             `json:"remote_commit"`
	RemoteShortSHA   string             `json:"remote_short_sha"`
	UpdateAvailable  bool               `json:"update_available"`
	CommitsBehind    int                `json:"commits_behind"`
	LastCheckedAt    string             `json:"last_checked_at"`
	CheckError       string             `json:"check_error,omitempty"`
	LatestRelease    *ReleaseInfo       `json:"latest_release,omitempty"`
	RecentCommits    []UpdateCommitItem `json:"recent_commits"`
}

// UpdateApplyResult reports the outcome of running a git pull fast-forward update.
type UpdateApplyResult struct {
	Updated        bool   `json:"updated"`
	PreviousCommit string `json:"previous_commit"`
	NewCommit      string `json:"new_commit"`
	Output         string `json:"output"`
	NeedsRebuild   bool   `json:"needs_rebuild"`
}

var (
	updaterMu       sync.Mutex
	cachedUpdateRes *SystemAboutInfo
)

func runGit(ctx context.Context, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func collectLocalAbout(ctx context.Context, mode, dataDir string) SystemAboutInfo {
	info := SystemAboutInfo{
		AppName:       "TulparOS",
		Version:       version.Version,
		License:       "Apache-2.0",
		RepoSlug:      DefaultGitHubRepo,
		RepoURL:       "https://github.com/" + DefaultGitHubRepo,
		GoVersion:     runtime.Version(),
		OS:            runtime.GOOS,
		Arch:          runtime.GOARCH,
		Mode:          mode,
		DataDir:       dataDir,
		ZeroTelemetry: true,
		GitBranch:     "main",
		CurrentCommit: version.Commit,
		RecentCommits: []UpdateCommitItem{},
	}

	if fullSHA, err := runGit(ctx, "rev-parse", "HEAD"); err == nil && len(fullSHA) >= 7 {
		info.GitRepoDetected = true
		info.CurrentCommit = fullSHA
		info.CurrentShortSHA = fullSHA[:7]
		if br, bErr := runGit(ctx, "rev-parse", "--abbrev-ref", "HEAD"); bErr == nil && br != "" {
			info.GitBranch = br
		}
		if meta, mErr := runGit(ctx, "log", "-1", "--format=%s|%cI"); mErr == nil {
			parts := strings.SplitN(meta, "|", 2)
			if len(parts) >= 1 {
				info.CurrentMessage = parts[0]
			}
			if len(parts) == 2 {
				info.CurrentDate = parts[1]
			}
		}
		if st, sErr := runGit(ctx, "status", "--porcelain"); sErr == nil && st != "" {
			info.WorkingTreeDirty = true
		}
	} else if len(info.CurrentCommit) >= 7 {
		info.CurrentShortSHA = info.CurrentCommit[:7]
	} else {
		info.CurrentShortSHA = info.CurrentCommit
	}
	return info
}

// GetSystemAbout returns TulparOS build/Git info merged with the most recent cached update check.
func GetSystemAbout(ctx context.Context, mode, dataDir string) SystemAboutInfo {
	info := collectLocalAbout(ctx, mode, dataDir)
	updaterMu.Lock()
	defer updaterMu.Unlock()
	if cachedUpdateRes != nil {
		info.RemoteCommit = cachedUpdateRes.RemoteCommit
		info.RemoteShortSHA = cachedUpdateRes.RemoteShortSHA
		info.LatestRelease = cachedUpdateRes.LatestRelease
		info.LastCheckedAt = cachedUpdateRes.LastCheckedAt
		info.CheckError = cachedUpdateRes.CheckError
		info.RecentCommits = make([]UpdateCommitItem, len(cachedUpdateRes.RecentCommits))
		copy(info.RecentCommits, cachedUpdateRes.RecentCommits)
		recomputeUpdateDiff(&info)
	}
	return info
}

func recomputeUpdateDiff(info *SystemAboutInfo) {
	info.CommitsBehind = 0
	info.UpdateAvailable = false
	if info.RemoteCommit == "" {
		return
	}
	foundLocal := false
	for i := range info.RecentCommits {
		isCur := info.CurrentCommit != "" &&
			(info.RecentCommits[i].SHA == info.CurrentCommit ||
				(len(info.CurrentShortSHA) >= 7 && strings.HasPrefix(info.RecentCommits[i].SHA, info.CurrentShortSHA)))
		info.RecentCommits[i].IsCurrent = isCur
		if isCur && !foundLocal {
			foundLocal = true
			info.CommitsBehind = i
		}
	}
	if !foundLocal && info.CurrentCommit != "" && info.CurrentCommit != "local" && info.RemoteCommit != info.CurrentCommit {
		info.CommitsBehind = len(info.RecentCommits)
	}
	if info.CommitsBehind > 0 {
		info.UpdateAvailable = true
	}
	if info.LatestRelease != nil && info.LatestRelease.TagName != "" {
		normCur := strings.TrimPrefix(strings.TrimSuffix(info.Version, "-dev"), "v")
		normRel := strings.TrimPrefix(info.LatestRelease.TagName, "v")
		if normRel != "" && normRel != normCur && info.CommitsBehind == 0 && !info.GitRepoDetected {
			info.UpdateAvailable = true
		}
	}
}

func githubGetJSON(ctx context.Context, url string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "TulparOS-Updater/1.0")
	if tok := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); tok != "" {
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return errors.New("not found")
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("GitHub API HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// CheckForUpdates queries GitHub (commits on current branch + latest release) and compares with local HEAD.
func CheckForUpdates(ctx context.Context, mode, dataDir string) SystemAboutInfo {
	info := collectLocalAbout(ctx, mode, dataDir)
	base := strings.TrimRight(GitHubAPIBase, "/")
	if base == "" {
		base = DefaultGitHubAPIBase
	}
	branch := info.GitBranch
	if branch == "" || branch == "HEAD" {
		branch = "main"
	}

	var ghCommits []struct {
		SHA     string `json:"sha"`
		HTMLURL string `json:"html_url"`
		Commit  struct {
			Message string `json:"message"`
			Author  struct {
				Name string `json:"name"`
				Date string `json:"date"`
			} `json:"author"`
		} `json:"commit"`
	}

	commitsURL := fmt.Sprintf("%s/repos/%s/commits?sha=%s&per_page=10", base, DefaultGitHubRepo, branch)
	if err := githubGetJSON(ctx, commitsURL, &ghCommits); err != nil {
		info.CheckError = err.Error()
	} else if len(ghCommits) > 0 {
		info.RemoteCommit = ghCommits[0].SHA
		if len(info.RemoteCommit) >= 7 {
			info.RemoteShortSHA = info.RemoteCommit[:7]
		}
		items := make([]UpdateCommitItem, 0, len(ghCommits))
		for _, c := range ghCommits {
			firstLine := strings.SplitN(strings.TrimSpace(c.Commit.Message), "\n", 2)[0]
			short := c.SHA
			if len(short) > 7 {
				short = short[:7]
			}
			items = append(items, UpdateCommitItem{
				SHA:      c.SHA,
				ShortSHA: short,
				Message:  firstLine,
				Author:   c.Commit.Author.Name,
				Date:     c.Commit.Author.Date,
				URL:      c.HTMLURL,
			})
		}
		info.RecentCommits = items
	}

	var rel ReleaseInfo
	if err := githubGetJSON(ctx, fmt.Sprintf("%s/repos/%s/releases/latest", base, DefaultGitHubRepo), &rel); err == nil && rel.TagName != "" {
		info.LatestRelease = &rel
	}

	info.LastCheckedAt = time.Now().UTC().Format(time.RFC3339)
	recomputeUpdateDiff(&info)

	updaterMu.Lock()
	cp := info
	cachedUpdateRes = &cp
	updaterMu.Unlock()

	return info
}

// ApplyGitUpdate safely fast-forwards the local Git repository from origin/<branch> when working tree is clean.
func ApplyGitUpdate(ctx context.Context) (*UpdateApplyResult, error) {
	prevSHA, err := runGit(ctx, "rev-parse", "--short", "HEAD")
	if err != nil {
		return nil, errors.New("bu kurulum bir Git deposu içinde çalışmıyor; yeni sürümü GitHub Releases üzerinden indirebilirsiniz")
	}
	if dirty, _ := runGit(ctx, "status", "--porcelain"); dirty != "" {
		return nil, errors.New("yerel çalışma dizininde commit edilmemiş değişiklikler var — veri kaybını önlemek için otomatik git pull durduruldu")
	}
	branch, err := runGit(ctx, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil || branch == "" || branch == "HEAD" {
		branch = "main"
	}

	out, err := runGit(ctx, "pull", "--ff-only", "origin", branch)
	if err != nil {
		return nil, fmt.Errorf("git pull başarısız: %s (%w)", out, err)
	}
	newSHA, _ := runGit(ctx, "rev-parse", "--short", "HEAD")
	updated := newSHA != "" && newSHA != prevSHA
	return &UpdateApplyResult{
		Updated:        updated,
		PreviousCommit: prevSHA,
		NewCommit:      newSHA,
		Output:         out,
		NeedsRebuild:   updated,
	}, nil
}
