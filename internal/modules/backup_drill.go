package modules

import (
	"context"
	"errors"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type BackupDrill struct {
	Files int   `json:"files"`
	Dumps int   `json:"sql_files"`
	Bytes int64 `json:"bytes"`
}

// Rehearse extraction and read the staged files back. Never run SQL or site code.
func (h *HostingService) RehearseBackup(ctx context.Context, id string) (report BackupDrill, err error) {
	release, err := AcquireJobSlot(ctx, "backup-drill")
	if err != nil {
		return report, err
	}
	defer release()
	job := h.StartJob(ctx, "backup-drill", id, "Kurtarma provası")
	defer func() {
		status, msg := JobStatusCompleted, "Geçici dizindeki dosyalar doğrulandı"
		if err != nil {
			status, msg = JobStatusFailed, "Kurtarma provası tamamlanamadı"
		}
		h.FinishJob(context.WithoutCancel(ctx), job, status, msg, map[string]any{"backup_id": id, "files": report.Files, "sql_files": report.Dumps, "bytes": report.Bytes})
	}()
	z, closeArchive, err := h.openSiteArchive(ctx, id)
	if err != nil {
		return report, err
	}
	defer closeArchive()
	entries, _, err := selectEntries(z.File, RestoreOptions{})
	if err != nil {
		return report, err
	}
	dir, err := os.MkdirTemp("", "tulpar-drill-*")
	if err != nil {
		return report, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	root, err := os.OpenRoot(dir)
	if err != nil {
		return report, err
	}
	defer root.Close()
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return report, err
		}
		rel := filepath.FromSlash(entry.Name)
		if err = extractBackupFile(root, entry, rel); err != nil {
			return report, err
		}
		file, e := root.Open(rel)
		if e != nil {
			return report, e
		}
		sum := crc32.NewIEEE()
		n, e := io.Copy(sum, file)
		if e = errors.Join(e, file.Close()); e != nil {
			return report, e
		}
		if uint64(n) != entry.UncompressedSize64 || sum.Sum32() != entry.CRC32 {
			return report, errors.New("staged file checksum mismatch")
		}
		if strings.HasPrefix(entry.Name, "databases/") {
			if n == 0 {
				return report, errors.New("empty SQL dump")
			}
			report.Dumps++
		} else {
			report.Files++
		}
		report.Bytes += n
	}
	return report, ctx.Err()
}
