package webstack

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

var phpChannel = regexp.MustCompile(`^[1-9][0-9]?\.(0|[1-9][0-9]?)$`)
var phpBanner = regexp.MustCompile(`^PHP ([0-9]+\.[0-9]+)(?:\.|\s)`)
var phpVersions sync.Map

type binaryVersion struct {
	info    os.FileInfo
	channel string
}

func isFrankenPHP(path string) bool {
	return strings.Contains(strings.ToLower(filepath.Base(path)), "frankenphp")
}

// Check the actual engine, including PATH and third-party installations. Never
// silently run a different PHP version when a requested channel is missing.
func verifyPHP(ctx context.Context, path, channel string) bool {
	stat, err := os.Stat(path)
	if err != nil || !stat.Mode().IsRegular() {
		return false
	}
	if v, ok := phpVersions.Load(path); ok {
		cached := v.(binaryVersion)
		if os.SameFile(stat, cached.info) && stat.ModTime() == cached.info.ModTime() && stat.Size() == cached.info.Size() {
			return cached.channel == channel
		}
	}
	probe, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if isFrankenPHP(path) {
		cmd = exec.CommandContext(probe, path, "php-cli", "-n", "-v")
	} else {
		cmd = exec.CommandContext(probe, path, "-n", "-v")
	}
	cmd.Env = minimalPHPEnv()
	data, err := cmd.Output()
	if err != nil {
		return false
	}
	fields := phpBanner.FindStringSubmatch(strings.TrimSpace(string(data)))
	if len(fields) != 2 {
		return false
	}
	phpVersions.Store(path, binaryVersion{stat, fields[1]})
	return fields[1] == channel
}

func resolvePHP(ctx context.Context, root, channel string, cgiOnly bool) (string, bool, bool) {
	if channel == "" {
		channel = "8.3"
	}
	if !phpChannel.MatchString(channel) {
		return "", false, false
	}
	candidates := []string{"php-cgi", "php", "frankenphp", "frankenphp-linux-x86_64", "frankenphp-linux-aarch64"}
	for _, name := range candidates {
		cgi := name == "php-cgi"
		if cgiOnly && !cgi {
			break
		}
		suffix := ""
		if runtime.GOOS == "windows" {
			suffix = ".exe"
		}
		var paths []string
		if root != "" {
			searchDirs := []string{filepath.Join(root, "php", channel)}
			// Also check legacy <rootDir>/runtimes/php/<channel> when root is <rootDir>/data/runtimes
			if filepath.Base(root) == "runtimes" && filepath.Base(filepath.Dir(root)) == "data" {
				searchDirs = append(searchDirs, filepath.Join(filepath.Dir(filepath.Dir(root)), "runtimes", "php", channel))
			}
			for _, dir := range searchDirs {
				for _, rel := range []string{"", "bin", "*", filepath.Join("*", "bin")} {
					matches, _ := filepath.Glob(filepath.Join(dir, rel, name+suffix))
					paths = append(paths, matches...)
				}
			}
		}
		if !strings.HasPrefix(name, "frankenphp") {
			for _, n := range []string{name + channel, name} {
				if p, err := exec.LookPath(n + suffix); err == nil {
					paths = append(paths, p)
				}
			}
		} else if p, err := exec.LookPath(name + suffix); err == nil {
			paths = append(paths, p)
		}
		if runtime.GOOS == "windows" {
			matches, _ := filepath.Glob(filepath.Join(`C:\laragon\bin\php`, "php*"+channel+"*", name+suffix))
			paths = append(paths, matches...)
		}
		for _, p := range paths {
			if ctx.Err() != nil {
				return "", false, false
			}
			if verifyPHP(ctx, p, channel) {
				return p, cgi, true
			}
		}
	}
	return "", false, false
}
