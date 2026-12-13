package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/ysfkarakaya/tulparos/internal/installer"
	"github.com/ysfkarakaya/tulparos/internal/plugin/phpmyadmin"
	"github.com/ysfkarakaya/tulparos/internal/plugin/webmail"
)

func (s *Server) tulparRootDir() string {
	return filepath.Dir(s.cfg.DataDir)
}

func (s *Server) handleListStack(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	cat, err := installer.LoadCatalog()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	rootDir := s.tulparRootDir()
	type item struct {
		Name        string `json:"name"`
		Version     string `json:"version"`
		License     string `json:"license"`
		SHA256      string `json:"sha256"`
		Supported   bool   `json:"supported"`
		Installed   bool   `json:"installed"`
		TargetDir   string `json:"target_dir"`
		ServiceName string `json:"service_name,omitempty"`
	}
	svcNames := map[string]string{
		"caddy":    "TulparOS-Caddy",
		"mariadb":  "TulparOS-MariaDB",
		"stalwart": "TulparOS-Stalwart",
		"sftpgo":   "TulparOS-SFTPGo",
		"coredns":  "TulparOS-CoreDNS",
	}
	names := make([]string, 0, len(cat.Services))
	for k := range cat.Services {
		names = append(names, k)
	}
	sort.Strings(names)

	out := make([]item, 0, len(names))
	for _, name := range names {
		svc := cat.Services[name]
		art, ok := cat.Find(name, runtime.GOOS, runtime.GOARCH)
		target := installer.ComponentTargetDir(rootDir, name)
		installed := false
		if entries, err := os.ReadDir(target); err == nil && len(entries) > 0 {
			installed = true
		}
		out = append(out, item{
			Name:        name,
			Version:     svc.Version,
			License:     svc.License,
			SHA256:      art.SHA256,
			Supported:   ok,
			Installed:   installed,
			TargetDir:   target,
			ServiceName: svcNames[name],
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"components": out,
		"profiles":   []string{"core", "minimal", "web", "full"},
		"os":         runtime.GOOS,
		"arch":       runtime.GOARCH,
	})
}

func (s *Server) handleInstallStackComponent(w http.ResponseWriter, r *http.Request) {
	if !s.requireAdmin(w, r) {
		return
	}
	name := strings.ToLower(strings.TrimSpace(chi.URLParam(r, "component")))
	cat, err := installer.LoadCatalog()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if _, ok := cat.Find(name, runtime.GOOS, runtime.GOARCH); !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported stack component: " + name})
		return
	}

	rootDir := s.tulparRootDir()
	jobID := s.hostingSvc.StartJob(r.Context(), "stack.install", name, "Yığın bileşeni SHA-256 doğrulamasıyla kuruluyor: "+name)
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Minute)
	defer cancel()

	sha, n, err := installer.InstallStackComponent(ctx, rootDir, name, nil)
	if err != nil {
		s.hostingSvc.FinishJob(context.Background(), jobID, "failed", err.Error(), nil)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	mgr := installer.NewManager(s.adapter)
	manifest, _ := installer.LoadManifest(rootDir)
	if manifest != nil {
		manifest.RecordStackComponent(name)
	}
	registerSvc := !s.cfg.Sandbox && s.adapter.IsElevated()
	addFW := !s.cfg.Sandbox && s.adapter.IsElevated()
	bootRes, bootErr := mgr.BootstrapStackComponent(ctx, manifest, rootDir, name, registerSvc, addFW, !s.cfg.Sandbox)
	if bootErr != nil {
		s.hostingSvc.FinishJob(context.Background(), jobID, "failed", bootErr.Error(), nil)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": bootErr.Error()})
		return
	}

	switch name {
	case "phpmyadmin":
		host, port := pmaDBHostPort()
		_ = phpmyadmin.Configure(s.cfg.DataDir, host, port)
	case "roundcube", "snappymail":
		cfg := s.hostingSvc.GetWebmailConfig(r.Context())
		_ = webmail.ConfigureEngine(s.cfg.DataDir, name, webmail.EngineMailSettings{
			IMAPHost: cfg.IMAPHost, IMAPPort: cfg.IMAPPort, IMAPTLS: cfg.IMAPTLS,
			SMTPHost: cfg.SMTPHost, SMTPPort: cfg.SMTPPort, SMTPTLS: cfg.SMTPTLS,
			Domains: s.listAllDomainNames(r.Context()),
		})
	}
	if manifest != nil {
		_ = manifest.Save()
	}

	s.hostingSvc.FinishJob(context.Background(), jobID, "completed", fmt.Sprintf("%s kuruldu (%d dosya, sha256:%s)", name, n, sha[:12]), map[string]any{"sha256": sha, "files": n})
	ac := getAuth(r)
	s.coreSvc.RecordAudit(r.Context(), ac.User.Username, impName(ac), "stack.component.installed", name, r.RemoteAddr, sha[:12])
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "installed",
		"component": name,
		"sha256":    sha,
		"files":     n,
		"bootstrap": bootRes,
	})
}
