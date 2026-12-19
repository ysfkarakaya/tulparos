# TulparOS — Canlı Proje Durumu (STATE)
- Site kurtarma provası ve doğrulama API’leri eklendi. TULPAR_BACKUP_DRILL=1 ile takvim provası etkinleşir. Yerel Restic testi geçti, Drive kopya kontrolü eklendi, gerçek bulut testi açık. DKIM anahtarı ve DNS karşılaştırması eklendi, posta sunucusu imzası henüz doğrulanmadı.
- MariaDB ve PostgreSQL ayrı veritabanına geri yükleme testi geçti. scripts/test-backup-sql.sh ve sınırlamalar ROADMAP.md içinde. İşaretlenmemiş eski SQL elle aktarım bekler. WordPress yapılandırması ve Git geri dönüşü sınandı. Sınırlar ROADMAP.md içinde.
## v0.6.0 sonrası düzeltme dalı
- [28 bulgu ve geçiş notları](PRODUCTION_REVIEW.md) · Şema 026/027, yerel panel, alan adı bazlı DDNS, posta kuyruğu, SQL yedekleri ve hizmet hataları. Kaynak dal `fix/production-readiness`.
- Sıradaki doğrulamalar ayrı sunucuya kurtarma, gerçek posta/SFTP sağlayıcıları ve çalışan hizmette sürüm geçişi.
## Proje durumu ve doğrulama
- **Faz 0–5:** Çekirdek, OSAdapter (Win/Linux/Sandbox), Zero-Trace Kur/Kaldır, Multi-Tenant RBAC/2FA/Webhooks, WordPress tarzı 2 Katmanlı Eklenti Motoru, Domain Hub, DNS, Mail, MariaDB/PostgreSQL/Valkey, SFTP, Restic Backup, Firewall/Cron, PHP & Runtime Sürüm Yöneticisi, Tüneller, WordPress Toolkit & Staging, Git Auto-Deploy, cPanel/Plesk Göç, Security Advisor, Multi-Server RemoteAgent ve Kaynak İzolasyonu.
  - **UX Standartları:** Global `<Modal />`, `<ConfirmModal />`, aranabilir `<Select />` (`0` native select), `<PasswordInput />`, `<ToggleSwitch />`, minimalist `?` `<InfoTip />`, özel Dark/Light Scrollbar, History API URL Routing, global üst progress bar + yüzen `"İşlem yapılıyor..."` göstergesi, 10 sekmeli **Domain Hub (`DomainHubTabs.tsx` + akıllı Kurulum & DNS Yönlendirme Rehberi)** ve tüm modüllerde tam CRUD.
  - Domain Hub menüsü HubHeader.tsx, içerik DomainHubTabs.tsx, stiller hub.css. Koruma ve loglar ?tab=logs ile açılır. DNS şablonu ip_address alır. Güvenlik ve TulparOS sekmeleri panel.css kullanır. Sandbox testleri ve görseller docs/panel-preview/README.md içinde.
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
  - **CodeMirror 6** sözdizimi renklendirmeli kod editörü, **xterm.js + WebSocket** alt konsol, **Mail Queue**, **DDNS** ve **`React.lazy` Code-Splitting**.
  - **TulparOS Sistem, Güncelleme & Denetim Merkezi (`/tulparos`):** GitHub commit/release denetimi, tek tıkla `git pull`, **DB ↔ OS Gerçeklik Denetimi (`/api/v1/system/reconcile`)**, **Platform Yetenek Matrisi** ve **Kalıcı Görev Geçmişi (`/api/v1/jobs`)**.
  - **TulparOS Canlı Web Sunucusu (`011_site_router.sql`, `site_router.go`):** Tek tıkla açılıp kapatılabilen dahili çoklu-domain HTTP/PHP/Proxy sunucusu (`127.0.0.1:8088`), aktif Cloudflare tünellerini otomatik senkronlar.
  - **Birleşik Cloudflare Entegrasyonu & Hibrit Canlı/Simülasyon `cloudflared` (`TunnelsWorkspace.tsx`):** Temiz 4 sekmeli tünel çalışma alanı, `.com.tr` uyumlu Zone eşleme, `@ + www` otomatik ingress/CNAME, tek tıkla Canlı/Simülasyon `cloudflared` anahtarı.
  - **10 Sekmeli Domain Hub Pro, Dosya Yöneticisi Pro & Site Router Güvenlik Katmanı (`013_domain_hub_pro.sql`, `016_domain_pro_features.sql`, `DomainFileManager.tsx`, `DomainSecurityAndLogs.tsx`, `DomainHubTabs.tsx`):** Ağaç/Gruplu domain listesi + filtre çipleri + çoklu seçim toplu işlemler (`/api/v1/domains/bulk`), Domain Hub üstünde anlık **Domain Switcher** + canlı disk bilgisi, **Proje Şablonu (Blueprint)** ile domain açma, tek tıkla **Siteyi Alt Domaine Klonlama (`/clone`)**, sürükle-bırak çoklu upload / indir / ZIP sıkıştır-çıkar (`.zip`/`.tar.gz`) / yeniden adlandır / kopyala / görsel önizleme + CodeMirror 6 destekli **Dosya Yöneticisi Pro**, gerçek **HTTP Basic Auth Klasör/Site Şifreleme**, **Domain IP Engelleme**, **Özel Bakım Sayfası** ve **Canlı Erişim/Hata Logları** (4xx/5xx filtresi + `error_log`).
- **Üretim Sertleştirme & Gerçek Motor Bağlantıları (Denetim Düzeltmeleri):**
  - **HATA 01 (Yedekleme):** Sahte `completed` kaldırıldı; kaynak dizini / uzak hedef (`RESTIC_REPOSITORY`) doğrulaması, `VACUUM INTO` WAL SQLite anlık görüntüsü ve `zip.OpenReader` bütünlük doğrulaması eklendi (`engine='zip-local'` / `'restic'`).
  - **HATA 02 (Migration):** 32 MiB sessiz kesme kaldırıldı; diskten akışlı okuma (1 GiB arşiv / 512 MiB dosya), taşmada açık hata + otomatik staging geri alma (`rolled_back`) ve gerçek BIND `.db` DNS içe aktarma eklendi.
  - **HATA 03 & 06 (PHP & WordPress):** `LoadCatalog` + `DownloadAndExtract` + gerçek `--version` doğrulaması (`VerifyRuntimeBinary`) ve gerçek `wordpress.org/latest.zip` indirme/açma + tuzlu `wp-config.php` + staging URL dönüşümü bağlandı; kurulum yoksa dürüstçe `simulated` işaretlenir.
  - **HATA 04 & 05 (Git Deploy & OS Limitleri):** `TriggerGitDeploy` gerçek `RunRealGitDeploy`'a bağlandı; Windows Job Objects (`SetInformationJobObject` + açık handle haritası) ve Linux cgroups v2 (`systemctl` hata kontrolü) dürüst `enforced` takibiyle sertleştirildi.
  - **Motor Bağlantıları & Zero-Trace:** `TestAlertChannel → DispatchAlertHTTP`, `EmitWebhookEvent → DispatchWebhook`, 5 dk periyodik DDNS işçisi, `supervisor.NewWatchdog`, `WriteValidateAndReload` + `NewFastCGIPool`, Tier-2 `StartProcessRPC` ve WAL-güvenli (`VACUUM INTO`) artımlı manifest kurucu (`installer.go`) bağlandı.
  - **Panel Giriş Kalkanı, Telegram Uzaktan Koruması & Magic Login (`015_access_shield.sql`, `access_shield.go`, `telegram_guard.go`, `handlers_shield.go`, `AccessShieldPanel.tsx`):** İsteğe bağlı Gizli Giriş Yolu (Stealth Path + 404/Drop), IP/CIDR Whitelist, Cloudflare `CF-IPCountry` ülke filtresi, Sadece Tünel Modu, `tulpar unlock` CLI kurtarma, tek tıkla / Telegram inline butonlu geçici Cloudflare Quick Tunnel (`EphemeralPanelTunnel`, TTL otomatik kapanış), tek tıkla **Chat ID Otomatik Yakalama**, **2 dakikalık tek kullanımlık şifresiz Magic Login (`⚡ Tünel Aç & Otomatik Gir`)**, birleşik Telegram uyarı köprüsü ve **Aktif Oturumlar Yönetimi (`/api/v1/auth/sessions`)**.
  - **Birleşik Güvenlik Merkezi, Canlı Topbar & Süper Global Arama (`EcosystemView.tsx`, `App.tsx`, `HostingModulesView.tsx`):** `/security` 4 sekmeli tek merkez (Skor & Öneriler | Giriş Kalkanı & Telegram | Güvenlik Duvarı | Uyarılar & Oturumlar), üst barda canlı `Router :8088` + aktif `Geçici Tünel` pill'leri, `Ctrl+K` / üst aramada **Domainler + Kullanıcılar/Bayiler + Hızlı Aksiyonlar + Sayfalar + Servisler** anlık arama ve global kaynaklardan doğrudan Domain Hub geçişi.
  - **Kurumsal Platform Paketi (`017_enterprise_platform.sql`, `enterprise_ops.go`, `enterprise_dev.go`, `enterprise_eco.go`, `EnterpriseModalsAndCards.tsx`):** 1-Tıkla Yedek Geri Yükleme (`RestoreBackup`) + Otomatik Yedek Takvimi (`backup_policies`), Domain Canlı Uptime & SSL Sertifika Bekçisi (Telegram uyarılı), Site Trafik/IP Analitiği & Tek Tıkla IP Engelleme, Dahili SQL Veritabanı Gezgini (Tablolar, Sorgu, `.sql` Export/Import), Node.js/Python Dahili Uygulama Süreç Yöneticisi (PM2 + şifreli `.env` + canlı log), JMAP Webmail (TULPAR_JMAP_ORIGIN, internal/plugin/webmail, 024_webmail.sql, yerel HTTPS benzetimiyle sınandı, gerçek sunucu eşitlemesi açık) ve Test Mail Gönderici, Topbar Bildirim Çanı, 1-Tıkla Uygulama Mağazası (Laravel/Next.js/FastAPI/n8n/Ghost/Uptime Kuma), White-Label Karşılama/404/Bakım Sayfaları ve AES-256-GCM Şifreli `.tulparpack` Sunucu Taşıma Paketi.
  - **Çoklu-Rol RBAC & Kiracı İzolasyonu (`rbac_guard.go`, `shield_and_rbac_test.go`):** Admin/Root, Reseller ve Customer rolleri için tüm modül uçlarında sıkı sahiplik/IDOR koruması ve rol bazlı temiz arayüz menüsü.
## Bilinen Ortam Notları
- Repo: `https://github.com/ysfkarakaya/tulparos` (Commit mesajları **daima Türkçe**).
- Yayın almak için: `git tag v0.1.0 && git push origin v0.1.0` → `.github/workflows/release.yml` otomatik çalışır.
## Yedek ve göç düzeltmeleri
- DatabaseWorkspace genel liste ve Domain Hub için ortaktır. Eski kayıtlar elle bağlanır. Yönetici phpMyAdmin HTTPS adresini kaydedebilir. Yedek yalnızca aynı kullanıcıya ve domaine bağlı veritabanlarını içerir.
- MariaDB için TULPAR_MYSQL_ADMIN_HOST / TULPAR_MYSQL_ADMIN_PORT, PostgreSQL için PGHOST / PGPORT kullanılır. Varsayılan bağlantı yerel sunucu ve standart porttur.
- Uzak hedeflerde RESTIC_REPOSITORY_S3, RESTIC_REPOSITORY_R2 veya RESTIC_REPOSITORY_SFTP gerekir. Yerel snapshot için RESTIC_REPOSITORY kullanılabilir. Yeni snapshot içindeki /backup.zip geri okunarak doğrulanır. Geçici disk alanı gerekir.
- SQL aktarılamadan dosya taşıma tamamlanırsa durum pending_import olur. Otomatik tekrar yoktur.
## Dosya yöneticisi ve kod editörü
- DomainFileManager ile CodeEditor ortak FileExplorer kullanır. Ctrl+P yüklenen klasörleri filtreler. Ctrl+S etkin sekmeyi, Ctrl+Shift+S değişen sekmeleri kaydeder.
- Dosya API'si ETag, If-Match ve If-None-Match destekler. Editör UTF-8 metin ve dosya başına 2 MiB ile sınırlıdır. Kaydedilmemiş içerik yalnızca açık sekmede tutulur.
- Chromium ve geçici Go sandbox ile iki dosya kaydı, sekmeler arası geri alma, arama, yeni dosya, kayıt çakışması ve kapatma uyarısı sınandı.

## Panel görünümü
- Ortak içerik stilleri web/src/styles/panel.css içinde. Header ve ana navigasyon tokens.css kullanıyor.
- RowActions satır menüsü hesap, domain ve servis listelerinde kullanılır. Hesap ve domain listeleri 880 px, paketler 940 px kapsayıcı genişliğinde kart düzenine geçer.
- SiteRouter seçilen PHP kanalını doğrular. Alt domain sürümü bağımsızdır. Windows FastCGI portları değişti. Testler ve ekranlar docs/panel-preview/README.md içinde.
- Üst menüde 640 px ve altında konsol, yenileme, dil ve tema profil menüsündedir. Hızlı oluşturma dar ekranda artı simgesiyle açılır.
- Domain ve genel yedek ekranları RestoreBackup kullanır. Panel arşivleri tek bir domaine yüklenemez.
- Google Drive eklentisi internal/plugin/gdrive, 018_google_drive.sql ve DriveSettings ile çalışır. Kurulum ve test görüntüleri docs/google-drive/README.md içinde. Canlı Google hesabı denenmedi.
- Zamanlayıcılar `019_backup_schedule.sql` ile etkinleşir. `v0.5.1` SSRF/CSRF/RBAC sertleştirmesi + **`v0.6.0` Kurumsal Güvenlik Olgunluğu:** Linux kiracı başına özel `tulpar_u_*` UID/GID + `0750` dizin + izole on-demand PHP FastCGI havuzları (`tenant_isolation.go`), haftalık & her commit'te çalışan `govulncheck` + `npm audit` + katalog SHA-256 güvenlik CI'ı (`.github/workflows/security.yml`), canlı kurulumda tek kullanımlık `data/setup.token` (mode `0600`, ilk admin sonrası otomatik silinir) + kurulum ekranı UI desteği tamamlandı.
