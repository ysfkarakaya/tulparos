# AGENTS.md — TulparOS AI & Geliştirici Hızlı Bağlam Rehberi

> **TOKEN TASARRUFU KURALI:** Bu repoda tüm dosyaları sıfırdan tarama!
> Çalışmaya başlamadan önce yalnızca şu 2 küçük dosyayı oku:
> 1. `docs/STATE.md` (Şu an neredeyiz, son değişiklikler ve sıradaki 3 görev)
> 2. `docs/CODEBASE_MAP.md` (Varsa — sıkıştırılmış kod haritası; yalnızca düzenleyeceğin 1–2 dosyayı aç)
>
> Mimari veya UI kararı gerektiğinde ilgili bölümü `plan.md` ve `design-system.md` üzerinden kontrol et.

## Proje Özeti
- **Ad / CLI:** TulparOS (`tulpar`) — Apache-2.0 açık kaynak, cross-platform (**Windows + Linux/Ubuntu**) hafif hosting kontrol paneli.
- **Stack:** Go (`chi`, `cobra`, CGO'suz `modernc.org/sqlite` WAL, `gopsutil`) + `go:embed` React/TypeScript/Vite/Tailwind (`i18next` TR+EN).
- **Hedef:** ~20–35 MB RAM, tek binary, tek tuşla kur & **Zero-Trace** kaldır, WordPress tarzı 2 katmanlı eklenti mimarisi.

## Kırmızı Çizgiler (Asla İhlal Etme)
1. **Ana PC'yi Koruma:** Geliştirme ve testte her zaman `--dev --sandbox` (`SandboxOSAdapter`, port `9090`, `.dev-data/`) kullan. Kullanıcı açıkça istemedikçe ana makineye gerçek servis/firewall/kullanıcı kurma.
2. **OS Soyutlaması:** Windows/Linux özel kodları sadece `internal/osadapter/` içine (`*_windows.go` / `*_linux.go`) yaz.
3. **Zero-Trace Manifest:** Sisteme dokunan her işlem `install-manifest.json`'a yazılmalı ve `uninstall` ters sırayla temizlemeli.
4. **İnce Çekirdek:** DNS, Mail, MariaDB/PostgreSQL, SFTP, Backup, Tunnel, WordPress gibi büyük modülleri çekirdeğe gömme; eklenti (`Plugin` / `Driver`) olarak tasarla.
5. **SQLite Güvenliği:** `WAL` modu, `busy_timeout=5000`, `foreign_keys=ON`, **tek yazıcı bağlantısı (`SetMaxOpenConns(1)`)** + ayrı read-only pool kullan.
6. **Gizli Veriler:** Token/şifre/secret verilerini `internal/secrets` (`AES-256-GCM`) ile şifrele; asla loglama.
7. **Anti-AI-Slop UI:** Mor/neon gradyan, boş dev kart, kayan rakam yasak. `design-system.md` kurallarına uy: Dark-First + Light token'lar, `tabular-nums`, Drawer/Modal/Tab matrisi, tüm metinlerde `tr.json` + `en.json` i18n.
8. **Tekerleği Yeniden İcat Etme:** Kanıtlanmış açık kaynak motorları/kütüphaneleri kullan (Caddy, Stalwart, CoreDNS/`libdns`, SFTPGo, Restic, Radix UI, `cmdk`, `CodeMirror 6`, `xterm.js`).
9. **Test & Hata Ayıklama Kapısı (Zorunlu):** Yapılan bir sistemi/özelliği gerçek akışta test etmeden, hatalarını ayıklamadan ve CI'ı yeşil görmeden **asla** bir sonraki faza/işleme geçme.

## Sık Kullanılan Komutlar
- **Backend test:** `go test ./...`
- **Frontend build:** `cd web && npm.cmd run build` *(PowerShell'de `npm.cmd` kullan)*
- **Sandbox dev çalıştır:** `go run ./cmd/tulpar serve --dev --sandbox --port 9090`
- **Kod haritasını güncelle:** `npx.cmd repomix --compress`

## Oturum Sonu Devir Kuralı
Anlamlı bir görev bitirdiğinde:
1. `plan.md` içindeki ilgili Faz checkbox'larını `[x]` yap.
2. `docs/STATE.md` dosyasını (maksimum 60 satır) güncelleyerek bir sonraki oturumun sıfırdan aramasını engelle.
3. **Commit dili:** Tüm `git commit` başlık ve açıklamalarını **Türkçe** yaz.
