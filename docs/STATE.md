# TulparOS — Canlı Proje Durumu (STATE)

> Bu dosya her çalışma oturumu sonunda güncellenir (~45 satır). Yeni oturumda tüm kodu taramadan doğrudan buradan devam et.

## Aktif Faz
- **Faz 0 — TAMAMLANDI ✅**
- **Faz 1 — TAMAMLANDI ✅**
- **Sıradaki Faz:** **Faz 2 — Auth/2FA, Admin → Bayi → Müşteri, Paket/Kota, Impersonation & OpenAPI/Webhooks**

## Tamamlananlar (Faz 0 + Faz 1)
- **OS Soyutlama (`internal/osadapter/`):** `OSAdapter` arayüzleri + `SandboxAdapter` (in-memory) + gerçek **Windows** (`windows/svc/mgr` SCM, Defender Firewall `netsh`, PID 4 `HTTP.sys` teşhisi, Admin kontrolü) + gerçek **Linux/Ubuntu** (`systemd` unit, `ufw`, `useradd`, `systemd-resolved` Port 53 teşhisi).
- **Zero-Trace Kur/Kaldır & Güncelleme (`internal/installer/`):**
  - `manifest.go`: Atomik `install-manifest.json` kaydı.
  - `catalog.go` + `catalog.lock.json`: Sabitlenmiş servis kataloğu + 64-hex `SHA-256` doğrulayıcı.
  - `installer.go` + `cleanup_windows.go`: `Install`, ters sıralı `Uninstall` (`--keep-data`, Windows gecikmeli kendini silme), Rename-Swap `Update` (otomatik `tulpar.db` yedek + sağlık testi başarısızsa otomatik rollback).
- **Dayanıklılık (`internal/supervisor/`):** `Watchdog` (otomatik restart + 3 hata eşiğinde alarm) + `ValidateAndApplyConfig` (validate-before-reload + rollback).
- **CLI (`cmd/tulpar/`):** `serve` (native Windows SCM runner destekli), `install`, `uninstall`, `status`, `doctor` (`--json`), `update`, `safe-mode`, `auth reset-admin`, `firewall unban <ip>`, `version`.
- **Tek Satır Script & Çift-OS CI:** `scripts/install.ps1`, `scripts/install.sh`, `.github/workflows/ci.yml` (`windows-latest` + `ubuntu-latest` Zero-Trace E2E).
- **Kontrol Merkezi UI (`web/`):** Canlı 2sn SVG telemetri grafikleri (`CPU/RAM`, `Ağ RX/TX`, `Disk/Panel`), sparkline KPI'lar, 0–100 Güvenlik göstergesi, canlı SQLite Audit akışı, sekmeli Servis Drawer, alttan konsol (`>_`), `Ctrl+K`, TR/EN, Dark/Light, mobil drawer.

## Sıradaki 3 Görev (Faz 2)
1. `internal/db/migrations/002_auth_rbac.sql` + `internal/auth/`: Argon2id şifreleme, HttpOnly Session/JWT, TOTP 2FA, Brute-Force koruma + İlk Kurulum Sihirbazı.
2. `internal/core/`: 3 katmanlı RBAC (`admin` → `reseller` → `customer`), Impersonation (+ güvenlik şeridi), White-Label, Paket & Kota motoru (`Usage Collector` + Inode + Soft/Hard limit), Askıya Alma (`suspend`/`unsuspend`), Bildirim şablonları.
3. `/api/v1` + OpenAPI 3.1 + API Keys + HMAC Outbound Webhooks + React tarafında Login, Kurulum Sihirbazı, Bayi/Müşteri/Paket ekranları (Slide-Over Drawer + Hızlı Provisioning Modalı).

## Bilinen Ortam Notları
- Windows 11 Pro (`c:\laragon\www\winpanel`), Go `1.27.4`, Node `v22.19.0`, Git `2.31.1`.
- PowerShell'de `npm.cmd` / `npx.cmd` kullan. Geliştirmede daima `--dev --sandbox --port 9090`.
