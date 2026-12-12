package modules

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckForUpdatesAgainstGitHubMock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/commits") {
			_, _ = w.Write([]byte(`[
				{"sha":"aaaaaaa111111111111111111111111111111111","html_url":"https://github.com/ysfkarakaya/tulparos/commit/aaaaaaa","commit":{"message":"Yeni ozellik eklendi\nDetay","author":{"name":"Yusuf","date":"2026-12-12T15:00:00Z"}}},
				{"sha":"bbbbbbb222222222222222222222222222222222","html_url":"https://github.com/ysfkarakaya/tulparos/commit/bbbbbbb","commit":{"message":"Onceki commit","author":{"name":"Yusuf","date":"2026-12-12T14:00:00Z"}}}
			]`))
			return
		}
		if strings.Contains(r.URL.Path, "/releases/latest") {
			_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","name":"TulparOS v0.2.0","published_at":"2026-12-12T15:00:00Z","html_url":"https://github.com/ysfkarakaya/tulparos/releases/tag/v0.2.0","body":"Release notes"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	prev := GitHubAPIBase
	GitHubAPIBase = srv.URL
	defer func() { GitHubAPIBase = prev }()

	info := CheckForUpdates(context.Background(), "sandbox", ".dev-data")
	if info.CheckError != "" {
		t.Fatalf("unexpected check error: %s", info.CheckError)
	}
	if info.RemoteShortSHA != "aaaaaaa" || len(info.RecentCommits) != 2 {
		t.Fatalf("unexpected commits parsed: %+v", info)
	}
	if info.LatestRelease == nil || info.LatestRelease.TagName != "v0.2.0" {
		t.Fatalf("expected latest release v0.2.0, got %+v", info.LatestRelease)
	}
	if !info.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=true against newer mock commit")
	}
}
