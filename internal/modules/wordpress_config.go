package modules

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var wpFlags = regexp.MustCompile(`(?m)^([ \t]*define[ \t]*\([ \t]*['"](WP_DEBUG|WP_AUTO_UPDATE_CORE)['"][ \t]*,[ \t]*)(true|false|'minor'|"minor")([ \t]*\)[ \t]*;[ \t]*\r?)$`)

func wpSettings(raw []byte, debug, auto bool) ([]byte, error) {
	matches := wpFlags.FindAllSubmatchIndex(raw, -1)
	if len(matches) != 2 || bytes.Count(raw, []byte("WP_AUTO_UPDATE_CORE")) != 1 ||
		bytes.Contains(raw, []byte("/*")) || bytes.Contains(raw, []byte("<<<")) ||
		bytes.Contains(raw[:matches[1][0]], []byte("wp-settings.php")) {
		return nil, errors.New("wp-config.php must contain unambiguous literal WP_DEBUG and WP_AUTO_UPDATE_CORE definitions")
	}
	var out bytes.Buffer
	pos := 0
	seen := map[string]bool{}
	for _, m := range matches {
		k := string(raw[m[4]:m[5]])
		if seen[k] {
			return nil, errors.New("duplicate WordPress setting")
		}
		seen[k] = true
		out.Write(raw[pos:m[6]])
		value := strconv.FormatBool(debug)
		if k == "WP_AUTO_UPDATE_CORE" {
			value = "false"
			if auto {
				value = "'minor'"
			}
		}
		out.WriteString(value)
		pos = m[7]
	}
	out.Write(raw[pos:])
	return out.Bytes(), nil
}

func replaceWPConfig(path string, before, after []byte) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("regular wp-config.php required")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tulpar-config-*.php")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(after)
	if err = errors.Join(err, tmp.Sync(), tmp.Chmod(info.Mode().Perm()), tmp.Close()); err != nil {
		return err
	}
	current, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, current) {
		return errors.New("wp-config.php changed during update")
	}
	return os.Rename(tmp.Name(), path)
}

func (h *HostingService) PatchWordPress(ctx context.Context, id string, debug, auto bool) error {
	tx, err := h.store.Writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var dir string
	if err = tx.QueryRowContext(ctx, "SELECT install_path FROM wordpress_sites WHERE id=?", id).Scan(&dir); err != nil {
		return err
	}
	path := filepath.Join(dir, "wp-config.php")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return errors.New("invalid wp-config.php")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	next, err := wpSettings(raw, debug, auto)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE wordpress_sites SET debug_mode=?,auto_update=? WHERE id=?", debug, auto, id); err != nil {
		return err
	}
	if bytes.Equal(raw, next) {
		return tx.Commit()
	}
	if err = replaceWPConfig(path, raw, next); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return errors.Join(err, replaceWPConfig(path, next, raw))
	}
	return nil
}

func configureStaging(path, oldURL, newURL, oldDB, newDB string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	next, err := wpSettings(raw, true, false)
	if err != nil {
		return err
	}
	s := string(next)
	for _, pair := range [][2]string{{oldURL, newURL}, {oldDB, newDB}} {
		if pair[0] == "" || pair[1] == "" || !strings.Contains(s, "'"+pair[0]+"'") {
			return errors.New("unknown WordPress staging configuration")
		}
		s = strings.ReplaceAll(s, "'"+pair[0]+"'", "'"+pair[1]+"'")
	}
	return replaceWPConfig(path, raw, []byte(s))
}
