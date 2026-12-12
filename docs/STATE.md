# TulparOS — Canlı Proje Durumu (STATE)

> Bu dosya her çalışma oturumu sonunda güncellenir (~45 satır). Yeni oturumda tüm kodu taramadan doğrudan buradan devam et.

## Aktif Faz
- **Faz 0 — TAMAMLANDI ✅**
- **Faz 1 — TAMAMLANDI ✅**
- **Faz 2 — TAMAMLANDI ✅**
- **Sıradaki Faz:** **Faz 3 — WordPress Tarzı Eklenti Motoru + Domain Hub / Caddy SSL + Dosya Yöneticisi**

## Tamamlananlar (Faz 2)
- **Migration & Şema (`internal/db/migrations/002_auth_rbac.sql`):** `users`, `sessions`, `packages`, `subscriptions`, `api_keys`, `webhooks`, `notification_templates`.
- **Kimlik & Güvenlik (`internal/auth/`):** `argon2id` şifre hashleme, SHA-256 oturum/API token üretimi, `pquerna/otp` TOTP 2FA (secret `AES-256-GCM` Vault'ta şifreli), kayan pencereli `BruteForceGuard`.
- **Multi-Tenant Çekirdek (`internal/core/`):** 3 katmanlı RBAC (`admin` → `reseller` → `customer`), `Impersonate` / `StopImpersonate` (+ `audit_logs.impersonated_by`), `EvaluateQuotaWarning` (Disk + Trafik + Inode + `%80/%95/100` + Soft/Hard), `Suspend`/`Unsuspend`, White-Label marka ayarları, WHMCS/WISECP uyumlu `API Keys`, `HMAC-SHA256` Outbound Webhooks, Bildirim Şablonları.
- **API & OpenAPI (`internal/api/`):** `/api/v1/openapi.json`, `/api/v1/docs`, `/api/v1/auth/*`, `/api/v1/users/*`, `/api/v1/packages`, `/api/v1/api-keys`, `/api/v1/webhooks`, `/api/v1/templates`, `/api/v1/branding`.
- **React UI (`web/src/components/`):** `AuthViews` (İlk Kurulum Sihirbazı + Login + 2FA), `AccountsView` (Bayi/Müşteri, Impersonate, Askıya Al, Kota çubukları, Modal & Drawer), `PackagesView` (Slide-Over Drawer), `AutomationView` (API Keys, Webhooks, 2FA, Şablonlar, White-Label), **Impersonation Güvenlik Şeridi**.

## Sıradaki 3 Görev (Faz 3)
1. `internal/hooks/` + `internal/plugin/`: WordPress tarzı Action/Filter otobüsü, `plugin.json` manifest & izin onayı, Tier 1 (`sandbox-js` Goja) & Tier 2 (`process-rpc`) eklenti çalıştırıcısı, `pkg/pluginsdk`, `tulpar plugin init/dev`.
2. Frontend Dinamik UI Slot sistemi (`sidebar.*`, `dashboard.widgets`, `domain.tabs`, `settings.tabs`) + Eklenti Mağazası (`registry.json` + `.zip` yükleme) + Error Boundary izolasyonu.
3. **Domain Hub** (`WebDriver` + Portable Caddy + SSL + PHP/Node/Proxy + Bakım Modu) + Akıllı Web Dosya Yöneticisi (Path Traversal korumalı + kod editörü) + SSH/Deploy Key yöneticisi.

## Bilinen Ortam Notları
- Repo: `https://github.com/ysfkarakaya/tulparos` (Commit mesajları **daima Türkçe**).
- Windows 11 Pro (`c:\laragon\www\winpanel`), Go `1.27.4`, Node `v22.19.0`. PowerShell'de `npm.cmd` / `npx.cmd` kullan; geliştirme `--dev --sandbox --port 9090`.
