<p align="center">
  <img src="./docs/tulparos-linkedin-mockup.png" alt="TulparOS — Açık Kaynak Yerli Sunucu Kontrol Paneli" width="100%" />
</p>

<p align="center">
  <a href="https://github.com/ysfkarakaya/tulparos/releases/latest"><img src="https://img.shields.io/github/v/release/ysfkarakaya/tulparos?style=flat-square&color=0ea5e9&label=S%C3%BCr%C3%BCm" alt="Latest Release" /></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/Lisans-Apache--2.0-10b981?style=flat-square" alt="Apache-2.0 License" /></a>
  <img src="https://img.shields.io/badge/Platform-Linux%20(amd64%2Farm64)%20%7C%20Windows-334155?style=flat-square" alt="Platforms" />
  <img src="https://img.shields.io/badge/Stack-Go%20%2B%20React%20%2B%20SQLite%20WAL-0284c7?style=flat-square" alt="Stack" />
  <img src="https://img.shields.io/badge/Telemetri-S%C4%B1f%C4%B1r-10b981?style=flat-square" alt="Zero Telemetry" />
</p>

# TulparOS

**TulparOS**, Linux (`Ubuntu/Debian/RHEL — amd64 & arm64`) ve Windows (`10/11 & Windows Server`) sunucuları tek komutla hafif, güvenli, modüler ve **iz bırakmadan kaldırılabilen (`Zero-Trace`)** modern bir hosting platformuna dönüştüren açık kaynak yerli sunucu kontrol panelidir.

---

## Kurulum ve yönetici erişimi

Kurulum sihirbazı (veya `tulpar install -i`), ilk kurulumda kullanıcıya sırayla **kurulum profilini**, **panel portunu**, **panel portunun dış erişime / güvenlik duvarına açılıp açılmayacağını** (`127.0.0.1` SSH tüneli vs `0.0.0.0` + OS Firewall) ve **ekstra açılacak özel portları** (`--open-ports`) sorar. Tekrarlı / otomasyon kurulumlarında `TULPAR_NON_INTERACTIVE=1` (veya `--host`, `--port`, `--expose-panel`, `--open-ports` bayrakları) ile soru sormadan çalışır.

- **Güvenli Varsayılan (`127.0.0.1`):** Panel yalnızca yerel döngü arayüzünde dinler. Uzak sunucuya erişmek için bilgisayarınızdan SSH tüneli açıp `http://127.0.0.1:8443` adresini açın ve terminalde verilen tek kullanımlık `Setup Token` anahtarını girin:

```bash
ssh -N -L 8443:127.0.0.1:8443 kullanici@sunucu
```

- **Genel Erişim Modu (`--expose-panel` / Etkileşimli Seçim):** Panel `0.0.0.0` üzerinde dinler ve seçilen port işletim sistemi güvenlik duvarında otomatik açılır (`tulpar uninstall` ile sıfır-iz silinir). Genel erişimde ilk girişten sonra doğrulanmış Panel HTTPS alan adı ve Gizli Giriş Yolu (Stealth Path) yapılandırılması önerilir.

Daha önce kurulmuş hizmetlerin dinleme ayarları ve güvenlik duvarı kendiliğinden değişmez; sürüm geçiş notları [PRODUCTION_REVIEW.md](docs/PRODUCTION_REVIEW.md) içindedir.

`core` yalnızca paneli, `minimal` Caddy ve PHP’yi de kurar. `web` MariaDB, phpMyAdmin ve Restic ekler. Varsayılan `full` ayrıca Roundcube, Stalwart, SFTPGo ve CoreDNS kurar. Linux ARM64 için `web` ve `full` ayrı MariaDB çalıştırılabilir dosyaları gerektirir.

## Yayımlanmış sürümü yükleme

Kurulum scriptleri en son GitHub sürümünü indirir, **`SHA256SUMS.txt`** kriptografik doğrulaması yapar ve tam hosting yığınını otomatik olarak kurar.

### Linux (`amd64` & `arm64`)
```bash
curl -fsSL https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.sh | sudo bash
```

### Windows Server / 10 / 11 (Yönetici PowerShell)
```powershell
irm https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.ps1 | iex
```

### Güncelleme & Sıfır-İz (Zero-Trace) Kaldırma
```bash
# En son GitHub sürümüne SHA-256 doğrulamalı + otomatik yedekli güncelleme
tulpar update --latest

# Kaldırmadan önce verileri kurulum dışındaki yeni bir dizinde sakla
tulpar uninstall --yes --keep-data
```

---

## Öne Çıkan Özellikler

- **Tek Binary & Düşük Kaynak Tüketimi:** Go çekirdeği + `go:embed` React/TypeScript arayüzü + CGO'suz SQLite (WAL) ve AES-256-GCM kasa — hedef boşta RAM tüketimi **~20–35 MB**.
- **Gelişmiş & Esnek Eklenti Mimarisi:** İnce çekirdek üzerine kurulu, WordPress tarzı 2 katmanlı eklenti yapısı (dahili Go driver'lar + izole `process-rpc` harici eklentiler, Hook/Filter olay sistemi, UI Slot'ları ve ZIP ile kurulum/kaldırma).
- **Çok Kanallı Bildirim & Uyarı Sistemi:** Panel içi canlı bildirim merkezi, Watchdog / SSL / Uptime / yedekleme alarmları ve **Telegram, Discord, Slack, HMAC-SHA256 Webhook** entegrasyonu.
- **Zero-Trace Kur & Kaldır:** Tüm dış sistem değişiklikleri (servisler, güvenlik duvarı, kullanıcılar, dizinler) `install-manifest.json` ile izlenir; `tulpar uninstall` sistemi kurulum öncesi haline döndürür.
- **Tam Canlı Hosting Yığını:**
  - **Web & SSL:** Caddy otomatik Let's Encrypt HTTPS, Panel Özel Alan Adı (`https://panel.domain.com`), Multi-PHP FastCGI havuzu, 10 sekmeli Domain Hub, Dosya Yöneticisi Pro & CodeMirror 6.
  - **Veritabanı:** MariaDB, PostgreSQL, Valkey + dahili SQL Gezgini + tek tıkla `/phpmyadmin/`.
  - **E-Posta:** Stalwart Mail (IMAP/SMTP/JMAP, otomatik TLS & DKIM) + bağımsız `/webmail` (dahili istemci, Roundcube, SnappyMail) + SMTP Relay.
  - **DNS, SFTP & Yedekleme:** CoreDNS canlı BIND zone yazıcı, birleşik Cloudflare DNS/Tünel otomasyonu, SFTPGo REST Admin API senkronu, Restic & Google Drive otomatik yedekleme + 1-tıkla geri yükleme.
  - **Güvenlik Kalkanı:** Gizli giriş yolu (Stealth Path), IP/CIDR whitelist, 2FA (TOTP), Aktif Oturumlar, Telegram'dan anlık geçici Cloudflare tüneli + şifresiz 2 dk Magic Login ve Çoklu-Rol RBAC (Admin / Bayi / Müşteri).
- **Sıfır Telemetri (Privacy-First):** Kurulum ve güncelleme GitHub’a, paket kaynaklarına ve bileşen sağlayıcılarına bağlanır. Kurulum herkese açık IP adresini sorgulamaz. Etkinleştirilen harici hizmetler kendi sunucularına bağlanabilir.

---

## Geliştirme (Güvenli Sandbox Modu)

Geliştirme bilgisayarına (mevcut portlara, sistem servislerine veya Firewall'a) dokunmadan çalıştırmak için:

```bash
# 1. Frontend bağımlılıklarını kur ve derle
cd web && npm ci && npm test && npm run build && cd ..

# 2. TulparOS çekirdeğini Sandbox modunda başlat
go run ./cmd/tulpar serve --dev --sandbox --port 9090
```

Canlı frontend HMR (Vite dev server) ile geliştirmek için iki terminalde:
```bash
# Terminal 1 (Vite HMR)
cd web && npm run dev

# Terminal 2 (Go API + Vite proxy)
go run ./cmd/tulpar serve --dev --sandbox --port 9090 --vite-url http://localhost:5173
```

## Dokümantasyon
- [plan.md](./plan.md) — Mimari Anayasa, teknik spesifikasyon ve Faz 0–5 yol haritası
- [design-system.md](./design-system.md) — UI/UX tasarım sistemi ve ergonomi kuralları
- [AGENTS.md](./AGENTS.md) — Yapay zeka ve geliştirici hızlı bağlam rehberi
- [docs/STATE.md](./docs/STATE.md) — Güncel geliştirme durumu ve sürüm notları

## Lisans
Bu proje [Apache License 2.0](./LICENSE) ile lisanslanmıştır.
