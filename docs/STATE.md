# TulparOS — Canlı Proje Durumu (STATE)

> Bu dosya her çalışma oturumu sonunda güncellenir (~45 satır). Yeni oturumda tüm kodu taramadan doğrudan buradan devam et.

## Aktif Faz
- **Faz 0 — TAMAMLANDI ✅**
- **Faz 1 — TAMAMLANDI ✅** *(Windows + Ubuntu GitHub Actions Zero-Trace E2E YEŞİL)*
- **Faz 2 — TAMAMLANDI ✅** *(Auth/2FA, RBAC, Impersonation, Paket/Kota, OpenAPI/Webhooks)*
- **Faz 3 — TAMAMLANDI ✅** *(WordPress Tarzı Eklenti Motoru, Domain Hub, CaddyDriver, FileMgr, SSH)*
- **Faz 4 — TAMAMLANDI ✅** *(DNS, Mail, MariaDB/PostgreSQL/Valkey, SFTP, Restic Backup, Firewall & Cron)*
- **UX & PHP Sürüm Yöneticisi Güncellemesi — TAMAMLANDI ✅**
- **Sıradaki Faz:** **Faz 5 — Fark Yaratan Ekosistem Özellikleri (Tunnel, WordPress Toolkit & Staging, Git Auto-Deploy, cPanel/Plesk Importer, Multi-Server RemoteAgent, Security Advisor & AI Teşhis)**

## Son Tamamlananlar (UX + Gelişmiş PHP & Runtime Yöneticisi)
- **Migration (`005_runtimes.sql`) + Servis (`internal/modules/runtimes.go`, `runtimes_test.go`) + API (`internal/api/handlers_runtimes.go`):**
  - PHP (`8.4`, `8.3`, `8.2`, `8.1`, denetimle `8.5`), Node.js (`22`, `20`), Python (`3.12`) katalog yönetimi.
  - Tek tıkla indirme/kurma, yama güncelleme, varsayılan sürüm atama, kullanan domain sayısı takibi, **opsiyonel Otomatik Güncelleme (`auto_update`)**, `php.ini` (`memory_limit`, `upload_max_filesize`, `max_execution_time`) ayarları ve kullanımdaki/varsayılan sürüm silme koruması.
- **Ortak UI Bileşenleri (`web/src/components/UI.tsx` + `tokens.css`):**
  - Genel kullanımlı ortalanmış `<Modal />` (Header+İkon+Alt başlık, Body, Footer, `Esc`/Backdrop, Portal) — Yeni Domain, Yeni Hesap, Yeni Paket, Eklenti İzin/Ayar, Kod Editörü, BIND Export, SMTP Relay ve `php.ini` modallarında standartlaştırıldı.
  - Minimalist **`?` `<InfoTip />`** bilgilendirici tooltip (`createPortal` ile taşma korumalı) + `<ToggleSwitch />` tüm modüllerde (`tr.json` + `en.json`) eklendi.
- **PHP & Runtimes Ekranı (`web/src/components/RuntimesView.tsx`) + Akıllı Domain Modalı (`DomainsView.tsx`):**
  - Domain oluştururken ve Domain Hub'da yalnızca sunucuda kurulu olan sürümler dinamik dropdown ile seçilir; yeni sürüm kurmak için doğrudan `PHP & Runtimes` bağlantısı sunulur.

## Sıradaki 3 Görev (Faz 5)
1. `plugin-tunnel` (Cloudflare Tunnel / Tailscale ile port açmadan & statik IP olmadan yayın) + `plugin-wordpress` (WP Toolkit & Staging klonlama).
2. `plugin-git-deploy` (GitHub/GitLab webhook deploy) + `plugin-migration` (cPanel/Plesk yedek arşivi içe aktarıcı).
3. Multi-Server `RemoteAgent` + Security Advisor tek tık düzeltme + Opsiyonel `plugin-docker` / `plugin-ai-diagnostics` (BYOK).

## Bilinen Ortam Notları
- Repo: `https://github.com/ysfkarakaya/tulparos` (Commit mesajları **daima Türkçe**).
- **Test & Hata Ayıklama Kapısı (Anayasa #11):** Yeni faza geçmeden canlı Sandbox E2E + tüm testler + Windows & Ubuntu CI yeşil zorunludur.
