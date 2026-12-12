# TulparOS — Canlı Proje Durumu (STATE)

> Bu dosya her çalışma oturumu sonunda güncellenir (~45 satır). Yeni oturumda tüm kodu taramadan doğrudan buradan devam et.

## Aktif Faz
- **Faz 0 — TAMAMLANDI ✅**
- **Faz 1 — TAMAMLANDI ✅** *(Windows + Ubuntu GitHub Actions Zero-Trace E2E YEŞİL)*
- **Faz 2 — TAMAMLANDI ✅** *(Auth/2FA, RBAC, Impersonation, Paket/Kota, OpenAPI/Webhooks)*
- **Faz 3 — TAMAMLANDI ✅** *(WordPress Tarzı Eklenti Motoru, Domain Hub, CaddyDriver, FileMgr, SSH)*
- **Faz 4 — TAMAMLANDI ✅** *(DNS, Mail, MariaDB/PostgreSQL/Valkey, SFTP, Restic Backup, Firewall & Cron)*
- **Sıradaki Faz:** **Faz 5 — Fark Yaratan Ekosistem Özellikleri (Tunnel, WordPress Toolkit & Staging, Git Auto-Deploy, cPanel/Plesk Importer, Multi-Server RemoteAgent, Security Advisor & AI Teşhis)**

## Tamamlananlar (Faz 4)
- **Migration (`004_hosting_modules.sql`):** `dns_records`, `mailboxes`, `hosted_databases`, `sftp_accounts`, `backups`, `cron_jobs`.
- **Modül Servisi (`internal/modules/hosting.go` + `hosting_test.go`):**
  - **DNS:** Tüm kayıt tipleri (`A/AAAA/CNAME/MX/TXT/SRV/CAA/NS`), tek tık Web+Mail+SPF/DKIM/DMARC şablonu, RFC 1035 BIND Zone export.
  - **Mail:** Argon2id mail hesapları, kota & saatlik gönderim limiti, forwarder, DKIM/SPF/DMARC/RBL/Port-25 sağlık kontrolü, AES-256-GCM şifreli SMTP Relay.
  - **Veritabanı & SFTP & Backup:** MariaDB/PostgreSQL/Valkey (+ Remote DB toggle), SFTPGo Chroot hesapları, Restic uyumlu gerçek sıkıştırılmış site snapshot arşivi.
  - **Firewall & Cron:** `OSAdapter` ortak Firewall CRUD + Cron `Run Now` ve çıkış kodu/süre/çıktı geçmişi.
- **API & UI:** `internal/api/handlers_faz4.go` + `web/src/components/HostingModulesView.tsx` — sol menüdeki tüm kaynaklar %100 canlı ekrana bağlandı.

## Sıradaki 3 Görev (Faz 5)
1. `plugin-tunnel` (Cloudflare Tunnel / Tailscale ile port açmadan & statik IP olmadan yayın) + `plugin-wordpress` (WP Toolkit & Staging klonlama).
2. `plugin-git-deploy` (GitHub/GitLab webhook deploy) + `plugin-migration` (cPanel/Plesk yedek arşivi içe aktarıcı).
3. Multi-Server `RemoteAgent` + Security Advisor tek tık düzeltme + Opsiyonel `plugin-docker` / `plugin-ai-diagnostics` (BYOK).

## Bilinen Ortam Notları
- Repo: `https://github.com/ysfkarakaya/tulparos` (Commit mesajları **daima Türkçe**).
- **Test & Hata Ayıklama Kapısı (Anayasa #11):** Yeni faza geçmeden canlı Sandbox E2E + tüm testler + Windows & Ubuntu CI yeşil zorunludur.
