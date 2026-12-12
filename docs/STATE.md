# TulparOS — Canlı Proje Durumu (STATE)

> Bu dosya her çalışma oturumu sonunda güncellenir (~45 satır). Yeni oturumda tüm kodu taramadan doğrudan buradan devam et.

## Aktif Faz
- **Faz 0 — TAMAMLANDI ✅**
- **Faz 1 — TAMAMLANDI ✅** *(Windows + Ubuntu GitHub Actions Zero-Trace E2E YEŞİL)*
- **Faz 2 — TAMAMLANDI ✅** *(Canlı Sandbox E2E + Hata Ayıklama Kapısı geçti)*
- **Faz 3 — TAMAMLANDI ✅** *(WordPress Tarzı Eklenti Motoru + Domain Hub + FileMgr + SSH)*
- **Sıradaki Faz:** **Faz 4 — Resmi (First-Party) Hosting Eklentileri Paketi (DNS, Mail, DB, SFTP, Restic Backup, Firewall & Cron UI)**

## Tamamlananlar (Faz 3)
- **Migration (`003_plugins_domains.sql`):** `domains`, `plugins`, `ssh_keys`.
- **WordPress Tarzı Eklenti Sistemi (`internal/hooks/`, `internal/plugin/`, `pkg/pluginsdk/`):**
  - `hooks.Bus`: Öncelik sıralı `AddAction`/`DoAction` + `AddFilter`/`ApplyFilters` + panic izolasyonu + `UnregisterPlugin`.
  - Tier 1 (`runtime_goja.go` — Goja sandbox-js VM, izin denetimli `tulpar.addAction`/`addFilter`/`log`/`getConfig`) & Tier 2 (`pkg/pluginsdk` NDJSON stdio RPC).
  - `plugin.Manager`: İzin onaylı Marketplace (3 resmi başlangıç eklentisi: `tulpar-waf-headers`, `tulpar-telegram-alerts`, `tulpar-edge-cache`), Zip-Slip korumalı `.zip` yükleyici, `Activate`/`Deactivate`/`Uninstall`, dinamik `ActiveUISlots`.
  - Plugin DX CLI: `tulpar plugin init <ad>` ve `tulpar plugin dev <klasor>`.
- **Domain Hub, CaddyDriver, FileMgr & SSH (`internal/webstack/`, `internal/filemgr/`, `internal/core/domains_ssh.go`):**
  - `CaddyDriver`: Linux `php-fpm` / Windows FastCGI pool, Node/Python proxy, Bakım Modu `503`, `webserver.site_config.filter` ile eklenti enjeksiyonu.
  - `filemgr`: `SafeJoin` Path Traversal & Zip-Slip engelli List/Read/Write/Mkdir/Zip/Unzip/Delete.
  - `domains_ssh.go`: Paket `max_domains` kota denetimli Domain CRUD, PHP extension toggle, `ed25519` Deploy Key üretimi.
- **React UI (`web/src/components/`):** `PluginSlot` (Error Boundary), `PluginsView` (Mağaza, İzin Modalı, Deklaratif Ayar Drawer'ı, `.zip` yükleme), `DomainsView` (Domain Hub, canlı Caddyfile önizleme, Dosya Yöneticisi + Kod Editörü, SSH/Deploy Keys).

## Sıradaki 3 Görev (Faz 4)
1. `plugin-dns` (Zone/Kayıt CRUD, A/AAAA/CNAME/MX/TXT/SRV/CAA/NS, otomatik Web+Mail SPF/DKIM/DMARC şablonu, BIND export, `libdns` & DDNS gözlemcisi).
2. `plugin-mail` (Stalwart sürücüsü, hesap/forwarder/alias/autoresponder, DKIM/SPF/DMARC, saatlik limit/Queue/RBL, SMTP Relay) + `plugin-database` (MariaDB/PostgreSQL/Valkey, Adminer SSO, SQL dump).
3. `plugin-sftp` (SFTPGo) + `plugin-backup` (Restic Local/S3/R2/SFTP) + Ortak Firewall & Cron (`Run Now` + geçmiş) UI.

## Bilinen Ortam Notları
- Repo: `https://github.com/ysfkarakaya/tulparos` (Commit mesajları **daima Türkçe**).
- **Test & Hata Ayıklama Kapısı (Anayasa #11):** Yeni faza geçmeden canlı Sandbox E2E + tüm testler + Windows & Ubuntu CI yeşil zorunludur.
