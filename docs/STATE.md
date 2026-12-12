# TulparOS — Canlı Proje Durumu (STATE)

> Bu dosya her çalışma oturumu sonunda güncellenir (~45 satır). Yeni oturumda tüm kodu taramadan doğrudan buradan devam et.

## Proje Durumu: TÜM PLAN (FAZ 0–5 + ÜRETİM PAKETİ A/B/C) TAMAMLANDI ✅
- **Faz 0–5:** Çekirdek, OSAdapter (Win/Linux/Sandbox), Zero-Trace Kur/Kaldır, Multi-Tenant RBAC/2FA/Webhooks, WordPress tarzı 2 Katmanlı Eklenti Motoru, Domain Hub, DNS, Mail, MariaDB/PostgreSQL/Valkey, SFTP, Restic Backup, Firewall/Cron, PHP & Runtime Sürüm Yöneticisi, Tüneller, WordPress Toolkit & Staging, Git Auto-Deploy, cPanel/Plesk Göç, Security Advisor, Multi-Server RemoteAgent ve Kaynak İzolasyonu.
  - **UX Standartları:** Global `<Modal />`, `<ConfirmModal />`, aranabilir `<Select />` (`0` native select), `<PasswordInput />`, `<ToggleSwitch />`, minimalist `?` `<InfoTip />`, özel Dark/Light Scrollbar, History API URL Routing, global üst progress bar + yüzen `"İşlem yapılıyor..."` göstergesi, 9 sekmeli tam **Domain Hub (`DomainHubTabs.tsx` + akıllı Kurulum & DNS Yönlendirme Rehberi)** ve tüm modüllerde tam CRUD.

## Son Tamamlananlar (Üretim Paketleri A + B + C)
- **Paket A (Gerçek Çekirdek İşçiler & Güvenlik):**
  - Otomatik ECDSA P-256 Self-Signed Panel HTTPS (`internal/api/tls.go`, `tulpar serve --tls`).
  - Periyodik `Usage Collector` (gerçek disk MB + Inode tarayıcı, `POST /api/v1/system/usage-scan`).
  - Gerçek 5 alanlı Arka Plan Cron Zamanlayıcı (`internal/modules/workers.go`).
  - Gerçek HTTP Alert/Webhook Gönderici (Telegram Bot API, Discord, HMAC-SHA256 Webhook).
  - Gerçek Token Doğrulamalı Multi-Server `RemoteAgent` HTTP Heartbeat (`POST /api/v1/agent/heartbeat` + `tulpar agent`).
  - Hafif `DDNS Gözlemcisi` (`007_queue_ddns.sql`, `GET/PUT /api/v1/dns/ddns`, `POST /api/v1/dns/ddns/sync`).
- **Paket B (Gerçek Servis Motorları & Tier 2 RPC):**
  - Windows `php-cgi` FastCGI Process Pool Supervisor + Caddy Validate-Before-Reload (`internal/webstack/fastcgi_pool.go`).
  - Streaming SHA-256 Doğrulamalı + Zip-Slip Korumalı Binary İndirici (`internal/installer/downloader.go` + genişletilmiş `catalog.lock.json`).
  - Gerçek `git clone/fetch/reset` + Build Komutu Yürütücüsü (`internal/modules/git_runner.go`).
  - Tier 2 `process-rpc` Harici Binary Eklenti Çalıştırıcısı (`internal/plugin/runtime_rpc.go`).
- **Paket C (Pro UI & Otomatik Yayın):**
  - **CodeMirror 6** sözdizimi renklendirmeli kod editörü (`web/src/components/CodeEditor.tsx`).
  - **xterm.js + Go WebSocket (`/api/v1/terminal/ws`)** gerçek etkileşimli alt konsol (`web/src/components/WebTerminal.tsx`).
  - **Mail Queue** yönetimi (`007_queue_ddns.sql` + `HostingModulesView.tsx`) ve **DDNS** arayüzü.
  - **TulparOS Sistem & Git Güncelleme Merkezi (`updater.go`, `handlers_updater.go`, `TulparOSAboutView.tsx`):** Sol menü altındaki tıklanabilir `TulparOS` butonu üzerinden sürüm/sistem/Git bilgileri, GitHub'dan anlık commit & release denetimi (`/system/update/check`) ve temiz çalışma dizininde tek tıkla `git pull` güncellemesi (`/system/update/apply`).
  - **TulparOS Canlı Web Sunucusu (`011_site_router.sql`, `internal/webstack/site_router.go`, `SiteRouterControl.tsx`):** Tek tıkla açılıp kapatılabilen dahili çoklu-domain HTTP/PHP/Proxy sunucusu (`127.0.0.1:8088`), açıldığında aktif Cloudflare tünellerini otomatik bu porta senkronlar ve canlı trafik loglarını gösterir.
  - **Birleşik Cloudflare Entegrasyonu & Hibrit Canlı/Simülasyon `cloudflared` (`008_cloudflare.sql`, `009_cf_autotunnel.sql`, `010_cf_live_connector.sql`, `cloudflare.go`, `cloudflared_runner.go`, `CloudflarePanel.tsx`):** Gerçek Cloudflare API v4 doğrulaması (AES-256-GCM Vault), `.com.tr` uyumlu Zone eşleme, özel LAN IP koruması, kök domainde otomatik `@ + www` Tunnel Ingress/CNAME, 4 adımlı Token Rehberi, tek tıkla açılıp kapatılabilen **Gerçek `cloudflared` / Simülasyon** anahtarı, izole `.dev-data/bin/cloudflared` indirici ve canlı tünel logları (`/tunnels/{id}/logs`).
  - **`React.lazy` + `manualChunks` Code-Splitting** (ana bundle `537 kB → 94 kB`, gzip `29 kB`).
  - **GitHub Release Pipeline** (`.github/workflows/release.yml`: Windows `amd64`, Linux `amd64` & `arm64`, `SHA256SUMS.txt`).

## Bilinen Ortam Notları
- Repo: `https://github.com/ysfkarakaya/tulparos` (Commit mesajları **daima Türkçe**).
- Yayın almak için: `git tag v0.1.0 && git push origin v0.1.0` → `.github/workflows/release.yml` otomatik çalışır.
