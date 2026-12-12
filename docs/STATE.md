# TulparOS — Canlı Proje Durumu (STATE)

> Bu dosya her çalışma oturumu sonunda güncellenir (~45 satır). Yeni oturumda tüm kodu taramadan doğrudan buradan devam et.

## Aktif Faz
- **Faz 0 — TAMAMLANDI ✅** *(Go + React `go:embed` + SQLite WAL + AES-256-GCM Vault + Sandbox)*
- **Faz 1 — TAMAMLANDI ✅** *(`OSAdapter` Win/Linux/Sandbox + Zero-Trace Kur/Kaldır + SHA-256 `catalog.lock` + CI E2E)*
- **Faz 2 — TAMAMLANDI ✅** *(Auth/2FA + 3 Katmanlı RBAC + Impersonation + Paket/Kota + OpenAPI 3.1 + Webhooks)*
- **Faz 3 — TAMAMLANDI ✅** *(WordPress Tarzı Eklenti Motoru + Domain Hub + CaddyDriver + FileMgr + SSH Deploy Key)*
- **Faz 4 — TAMAMLANDI ✅** *(DNS + Mail + MariaDB/PostgreSQL/Valkey + SFTPGo + Restic Backup + Firewall & Cron)*
- **UX & PHP Sürüm Yöneticisi — TAMAMLANDI ✅** *(Gelişmiş PHP/Runtime Yöneticisi + Global `<Modal />`, Aranabilir `<Select />`, `?` `<InfoTip />`, Özel Scrollbar, History API URL Routing)*
- **Faz 5 — TAMAMLANDI ✅** *(Tüm Yol Haritası Tamamlandı — v1.0 RC / Üretim Sıkılaştırma Aşamasına Hazır)*

## Son Tamamlananlar (Faz 5 — Ekosistem Özellikleri)
- **Migration (`006_faz5_ecosystem.sql`) + Servis (`internal/modules/ecosystem.go`, `ecosystem_test.go`) + API (`internal/api/handlers_faz5.go`):**
  - **Tüneller (`/tunnels`):** Cloudflare Tunnel & Tailscale portsuz HTTPS yayını (token AES-256-GCM şifreli).
  - **Git Auto-Deploy (`/tunnels?tab=git`):** GitHub `X-Hub-Signature-256` HMAC-SHA256 / GitLab token doğrulamalı canlı public webhook (`/api/v1/webhooks/git/{token}`) + manuel tetikleme & dağıtım logu.
  - **WordPress Toolkit (`/wordpress`):** Tek tık kurulum (`wp-config.php` + DB), gerçek dosya kopyalamalı **Staging Klonlama**, **Push-to-Live**, inline `WP_DEBUG` & oto-güncelleme.
  - **cPanel / Plesk Göç (`/wordpress?tab=migration`):** Zip-Slip korumalı `.zip` yedek analizi ve içe aktarıcı.
  - **Security Advisor (`/security`):** 0–100 puanlama + tek tıkla sıkılaştırma (`ApplySecurityFix`) + şifreli Telegram/Discord/Webhook/E-Posta bildirim kanalları.
  - **Multi-Server & Kaynak İzolasyonu (`/nodes`):** Hibrit Windows + Ubuntu `RemoteAgent` düğüm yönetimi + `tulpar agent` CLI + `OSAdapter.ApplyResourceLimit` (Windows `Job Objects` / Linux `cgroups v2` / Sandbox).
  - **Resmi Opsiyonel Eklentiler (`internal/plugin/manager.go`):** Mağazaya `tulpar-docker`, `tulpar-ai-diagnostics` (BYOK Gemini/OpenAI/Ollama) ve `tulpar-whmcs-bridge` eklendi.
- **UI (`web/src/components/EcosystemView.tsx`):** %100 global `<Modal />`, aranabilir `<Select />`, `<PasswordInput />`, `<ToggleSwitch />`, `?` `<InfoTip />`, History API URL routing ve TR+EN i18n.

## Sıradaki Önerilen Adımlar (v1.0 Yayın Hazırlığı)
1. Gerçek üretim binary indirme & `php-cgi` Windows FastCGI Pool Supervisor / Linux `php-fpm` canlı entegrasyon testi (izole VM veya Docker/WSL).
2. Vite bundle code-splitting (`React.lazy` sayfa bazlı bölme) ve `v0.1.0` / `v1.0.0-rc1` GitHub Release (Windows `.exe` + Linux `.tar.gz` + SHA-256 checksums).
3. Kullanıcı geri bildirimlerine göre ek eklentiler veya canlı üretim servis sürücüleri.

## Bilinen Ortam Notları
- Repo: `https://github.com/ysfkarakaya/tulparos` (Commit mesajları **daima Türkçe**).
- **Test & Hata Ayıklama Kapısı (Anayasa #11):** Yeni faza geçmeden canlı Sandbox E2E + tüm testler + Windows & Ubuntu CI yeşil zorunludur.
