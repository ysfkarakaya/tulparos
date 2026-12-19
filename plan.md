# TulparOS — Mimari Tasarım ve Geliştirme Planı

> **Bu Dokümanın Amacı (Single Source of Truth):**
> Bu dosya, **TulparOS** projesinin değişmez mimari anayasası, teknik spesifikasyonu ve faz bazlı geliştirme yol haritasıdır. Projeye sonradan dahil olan herhangi bir geliştirici veya farklı bir yapay zeka asistanı, kod yazmaya başlamadan önce bu plana sadık kalmak ve ilerlemeyi bu dokümandaki takip listesi üzerinden yönetmek zorundadır.

---

## 1. Proje Kimliği ve Vizyon

| Alan | Değer |
| :--- | :--- |
| **Proje Adı** | **TulparOS** |
| **CLI Komutu** | `tulpar` (`tulpar install`, `tulpar uninstall`, `tulpar plugin ...`, `tulpar status`) |
| **Kısa Tanım** | Windows ve Linux (Ubuntu/Debian) bilgisayarları/sunucuları tek tuşla hafif, güvenli, modüler ve iz bırakmadan kaldırılabilen modern bir hosting platformuna dönüştüren açık kaynak kontrol paneli *(Hosting Operating Layer)*. |
| **Hedef Platformlar** | Windows 10/11, Windows Server (x64) ve Ubuntu/Debian Linux (x64 & ARM64) |
| **Lisans** | **Apache-2.0** (Açık kaynak, ticari dostu, patent ve marka korumalı) |
| **Varsayılan Diller** | Türkçe (`tr`) ve İngilizce (`en`) — ilk günden tam i18n desteği |

---

## 2. Değişmez Mimari Anayasa (Non-Negotiable Rules)

Bu 7 kural projenin temel kimliğidir; hiçbir özellik veya kısayol uğruna bozulamaz:

1. **Tek Tuşla Kur / İz Bırakmadan Kaldır (Zero-Trace Lifecycle):**
   - TulparOS ve yönettiği tüm servisler tek bir ana dizinde yaşar (`C:\TulparOS\` veya `/opt/tulparos/`).
   - Sistemin dışına yapılan **her** dokunuş (Windows Service / systemd unit, Firewall kuralı, izole sistem kullanıcısı, zamanlanmış görev) zorunlu olarak `install-manifest.json` dosyasına kaydedilir.
   - `tulpar uninstall` komutu manifesti ters sırayla işler ve sistemde **sıfır çöp** bırakarak kurulum öncesi haline döndürür *(opsiyonel `--keep-data` ile kullanıcı site/DB yedekleri saklanabilir)*.
2. **İnce Çekirdek + Eklenti Öncelikli (Thin Core, Plugin-First):**
   - Çekirdek asla şişirilmez. Yeni özellikler çekirdeğin içine gömülmek yerine **WordPress tarzı Eklenti SDK & Hook/Filter sistemi** üzerinden geliştirilir.
   - DNS, Mail, Veritabanı, SFTP, Yedekleme, WordPress Toolkit, Tunnel, Docker gibi büyük bileşenlerin tamamı **Resmi (First-Party) Eklenti** olarak yazılır. Böylece eklenti sistemi ilk günden bizzat doğrulanır (*dogfooding*) ve kullanıcı sadece ihtiyacı olan modülleri kurar.
3. **Çift Platform Ortaklığı (Windows + Linux):**
   - İş mantığının %85–90'ı işletim sisteminden tamamen bağımsızdır.
   - İşletim sistemine özel her işlem `OSAdapter` arayüzü ve Go build tag'leri (`*_windows.go`, `*_linux.go`) arkasında soyutlanır.
   - Yönetilen servisler (Caddy, Stalwart, CoreDNS, SFTPGo, MariaDB, PostgreSQL) her iki işletim sisteminde de native çalışabilen ortak araçlardan seçilir.
4. **Sıfır Dış Bağımlılık & Tek Binary:**
   - Panel çekirdeği tek çalıştırılabilir dosyadır (`tulpar.exe` / `tulpar`).
   - React/TypeScript arayüzü `go:embed` ile binary içine gömülür.
   - Panelin kendi veritabanı CGO'suz saf Go **SQLite (WAL modu)** olur; müşteri veritabanları çökse bile panel çalışmaya devam eder.
   - Hedef boşta RAM tüketimi: **~20–35 MB**.
5. **Control Plane ↔ Agent Ayrımı (Multi-Server'a Hazır Mimari):**
   - Web API / UI asla doğrudan shell veya OS çağrısı yapmaz; tüm sistem emirleri `AgentClient` arayüzü üzerinden geçer.
   - Tek sunuculu kurulumda `LocalAgent` aynı süreç içinde çalışır; ileride aynı arayüzle uzak Windows ve Ubuntu düğümleri (**Hybrid Cluster / Multi-Server**) tek panelden yönetilir.
6. **Güvenli Geliştirme Modu (Sandbox / Dev Mode):**
   - Geliştiricinin veya test eden kullanıcının ana bilgisayarına (ör. Laragon portları `80/443/3306`, Windows servisleri, Firewall) dokunmadan çalışabilen `--dev --sandbox` modu zorunludur (`SandboxOSAdapter` + izole yüksek portlar, ör. `:9090`).
7. **Sürücü (Driver) Soyutlaması:**
   - Web sunucusu, DNS, Mail, Veritabanı, Depolama gibi bileşenler doğrudan bir ürüne bağlanmaz; arayüz (`WebDriver`, `DNSDriver`, `MailDriver`, `StorageDriver`) arkasında çalışır. İleride IIS, Nginx, Cloudflare DNS, PowerDNS veya S3 alternatifleri çekirdek değişmeden eklenebilir.
8. **Özel UI/UX Tasarım Sistemi & İş Analisti Ergonomisi ([design-system.md](./design-system.md)):**
   - Sıradan "yapay zeka şablonu" tasarımlar (mor/neon gradyanlar, boş dev kartlar, dağınık akışlar) kesinlikle yasaktır.
   - Tüm ekranlar, renk/tipografi token'ları, Modal / Slide-Over Drawer / Tab / Inline karar matrisi, tıklama bütçesi (1–2 tık) ve persona akışları [design-system.md](./design-system.md) spesifikasyonuna birebir uymak zorundadır.
9. **Tekerleği Yeniden İcat Etme — Kanıtlanmış Açık Kaynak Önceliği (Stand on Giants):**
   - Mail sunucusu, DNS, SSL/ACME, şifreli artımlı yedekleme, web terminali, kod editörü gibi karmaşık ve kritik bileşenler **asla sıfırdan yazılmaz**.
   - Kendini kanıtlamış, aktif, hafif ve Windows+Linux uyumlu açık kaynak motorlar/kütüphaneler kullanılır; TulparOS bunları ortak sürücü/eklenti arayüzü, `install-manifest.json` ve tek tip UX altında orkestre eder.
   - **Lisans Uyumu Kuralı:** Çekirdek Go binary'sine derlenen kütüphaneler `Apache-2.0 / MIT / BSD / MPL-2.0` uyumlu seçilir. Ayrı süreç/binary olarak çalıştırılan yönetilen servisler (ör. Stalwart, SFTPGo, MariaDB, Technitium) izole dış binary olduğu için `Apache-2.0` çekirdekle sorunsuz birlikte çalışır.
10. **Sıfır Telemetri & Gizlilik Önceliği (Zero Telemetry / Privacy-First):**
    - TulparOS varsayılan olarak hiçbir kullanım, IP veya sunucu verisini dış sunuculara göndermez. Yalnızca kullanıcı açıkça etkinleştirdiğinde veya talep ettiğinde GitHub Releases sürüm denetimi / eklenti kataloğu sorgusu yapar.
11. **Test & Hata Ayıklama Kapısı (Test-First / Zero-Defect Gate):**
    - Yapılan hiçbir modül, ekran veya API ucu **gerçekten test edilip hataları ayıklanmadan** bir sonraki faza veya yeni özelliğe geçilmez.
    - Her özellik sonrasında: (1) Birim ve entegrasyon testleri (`go test ./...`), (2) Frontend typecheck/build (`npm run build`), (3) Canlı Sandbox akış doğrulaması (API + UI etkileşimleri) ve (4) GitHub Actions çift-OS CI yeşil kontrolü zorunludur. Hata varsa önce tamamen giderilir, sonra ilerlenir.

---

## 3. Teknoloji Yığını (Tech Stack)

### 3.1. Çekirdek & Agent (Backend + CLI)
- **Dil:** Go `1.23+`
- **HTTP / API Router:** `chi` (hafif, standart `net/http` uyumlu) + WebSocket (`coder/websocket` veya `gorilla/websocket`)
- **CLI Framework:** `spf13/cobra`
- **Panel Veritabanı:** SQLite (`modernc.org/sqlite`, CGO gerektirmez, cross-compile sorunsuz, WAL modu) + versiyonlu SQL migration motoru
- **Sistem Metrikleri:** `shirou/gopsutil/v4` (Windows + Linux ortak CPU/RAM/Disk/Ağ)
- **Windows Servis Yönetimi:** `golang.org/x/sys/windows/svc`
- **Kimlik Doğrulama & Güvenlik:** `argon2id` şifre hashleme, JWT / Secure HttpOnly Session, TOTP 2FA, Rate Limiter & Brute-Force Guard
- **Loglama:** Yapılandırılmış JSON log (`log/slog`)

### 3.2. Web Arayüzü (Frontend — Binary İçine Gömülü)
- **Framework:** React `19` + TypeScript + Vite
- **Stil & UI:** Tailwind CSS + erişilebilir bileşen seti (Radix/shadcn yaklaşımı), Karanlık & Aydınlık Tema
- **Durum & Veri:** TanStack Query (sunucu durumu) + Zustand (yerel durum)
- **Çoklu Dil:** `i18next` (`tr`, `en` ilk günden zorunlu)
- **UX Özellikleri:** `Ctrl + K` Komut Paleti, Responsive mobil yönetim, canlı WebSocket log/metrik akışı, dinamik Eklenti UI Slot yükleyici

### 3.3. Yönetilen Taşınabilir Servisler (Portable Stack)
Hepsi `<ROOT>/services/` altında izole çalışır, hem Windows hem Linux native binary'lerine sahiptir:

| Katman | Varsayılan Servis | Alternatif / İleride Driver | Yönetim Şekli |
| :--- | :--- | :--- | :--- |
| **Web & Otomatik SSL** | **Caddy** (HTTP/3 + dahili ACME/Let's Encrypt) | Nginx, Windows IIS | Local Admin JSON API |
| **DNS Sunucusu** | **CoreDNS** (veya Technitium DNS) | Cloudflare API, PowerDNS | Zone dosya + API/Reload |
| **E-Posta Sunucusu** | **Stalwart Mail** (SMTP/IMAP/JMAP/DKIM/SPF/DMARC/Spam) | SMTP Relay (Brevo/SES/Mailgun) | Local REST API |
| **Webmail** | **SnappyMail** veya **Roundcube** | — | SSO (Tek Tıkla Giriş) |
| **FTP / FTPS / SFTP** | **SFTPGo** (Chroot + Kota destekli) | — | Local REST API |
| **Müşteri DB & Önbellek** | Portable **MariaDB** & **PostgreSQL** + **Valkey** (BSD Redis çatalı) | — | Native SQL/Cache Driver + Adminer SSO |
| **Yedekleme Motoru** | **Restic** (BSD-2, tek binary, şifreli & artımlı yedek) | — | CLI/JSON çıktı + Local/S3/R2/SFTP |
| **Tünel / Portsuz Yayın** | **cloudflared** (Apache-2.0) / **Tailscale** | WireGuard | Eklenti süreç yönetimi |
| **Harici DNS Sağlayıcıları** | **`libdns`** (MIT — Cloudflare, Route53 vb. 50+ sağlayıcı) | — | Native Go kütüphanesi |
| **Uygulama Runtime'ları** | İzole **PHP** (8.1–8.4 + Extension Yöneticisi + **Composer / WP-CLI**), **Node.js**, **Python**, **Go**, **.NET** | Docker (Eklenti) | `<ROOT>/runtimes/` altında çoklu sürüm |

### 3.4. Frontend & Backend İçin Kanıtlanmış Açık Kaynak Kütüphaneler
- **Backend (Go):** `chi` (HTTP), `cobra` (CLI), `modernc.org/sqlite` (DB), `gopsutil` (Metrik), `pquerna/otp` (2FA TOTP), `goja` / `wazero` (Tier 1 Eklenti Sandbox), `hashicorp/go-plugin` veya yerel JSON-RPC (Tier 2 İzole Eklenti), `libdns` (50+ harici DNS sağlayıcı).
- **Frontend (React/TS):** `Radix UI` (erişilebilir Modal/Drawer/Tab/Dropdown/ContextMenu), `cmdk` (`Ctrl+K` Komut Paleti), `TanStack Query & Table`, `CodeMirror 6` (Dosya Yöneticisi kod editörü), `xterm.js` (Web Terminali), `Lucide React` (ikonlar), `i18next` (TR/EN), hafif sparkline/grafik kütüphanesi.

---

## 4. Üst Düzey Sistem Mimarisi

```mermaid
flowchart TB
    subgraph UI["Web Arayüzü (React/TS - go:embed)"]
        AdminUI["Admin / Bayi / Müşteri Ekranları"]
        Slots["Dinamik Eklenti UI Slotları"]
        CmdPal["Ctrl+K Komut Paleti & Canlı Terminal"]
    end

    subgraph Core["TulparOS Control Plane (Tek Binary - Go)"]
        API["REST + WebSocket API + WHMCS/Otomasyon API"]
        Auth["Auth / RBAC (Admin->Bayi->Müşteri) / 2FA / Impersonation"]
        Quota["Paket & Kota Motoru + Suspend/Unsuspend"]
        HookBus["WordPress Tarzı Hook (Action) & Filter Otobüsü"]
        PluginMgr["Eklenti Yöneticisi & Marketplace"]
        DB[("SQLite (tulpar.db - WAL)")]
        JobQ["Arka Plan İş Kuyruğu & Bildirim Otobüsü"]
    end

    subgraph Plugins["Eklenti Katmanı (İzole & Sökülüp Takılabilir)"]
        Tier1["Tier 1: Hafif Sandbox Eklentiler (JS/WASM)"]
        Tier2["Tier 2: İzole Süreç Eklentileri (Local RPC - Go/Py/Node/Rust/C#)"]
    end

    subgraph Agent["Agent Katmanı (Local veya Uzak Node)"]
        AgentAPI["AgentClient Arayüzü"]
        OS["OSAdapter (Windows / Linux / Sandbox)"]
        Sup["Service Supervisor & Manifest Tracker"]
    end

    subgraph Services["Taşınabilir Servisler (C:\TulparOS\ veya /opt/tulparos/)"]
        Web["Caddy (Web+SSL)"]
        DNS["CoreDNS / Technitium"]
        Mail["Stalwart Mail"]
        SFTP["SFTPGo"]
        MDB["MariaDB / PostgreSQL"]
        RT["PHP / Node / Python Runtimes"]
    end

    UI <--> API
    API <--> Auth
    API <--> Quota
    API <--> HookBus
    API <--> PluginMgr
    Core <--> DB
    Core <--> JobQ
    PluginMgr <--> Tier1
    PluginMgr <--> Tier2
    HookBus <--> Plugins
    Core <--> AgentAPI
    AgentAPI <--> OS
    AgentAPI <--> Sup
    Sup <--> Services
```

---

## 5. Dizin Yapıları

### 5.1. Sunucu Kurulum Dizini (Runtime — Tek Klasörde Kapsüllenmiş)
Windows: `C:\TulparOS\` | Linux/Ubuntu: `/opt/tulparos/`

```text
<TULPAR_ROOT>/
├── bin/
│   └── tulpar(.exe)             # Ana çekirdek + gömülü UI + CLI
├── config/
│   ├── tulpar.yaml              # Panel yapılandırması (port, mod, log seviyesi)
│   └── install-manifest.json    # Tek tuşla kaldırma için tüm dış sistem izleri
├── data/
│   ├── tulpar.db                # Panel SQLite veritabanı (WAL)
│   ├── certs/                   # Panel ve site SSL sertifikaları
│   └── backups/                 # Yerel yedekler ve anlık görüntüler
├── services/                    # Portable yönetilen servisler
│   ├── caddy/
│   ├── coredns/
│   ├── stalwart/
│   ├── sftpgo/
│   ├── mariadb/
│   └── postgresql/
├── runtimes/                    # Çoklu sürüm uygulama çalışma zamanları
│   ├── php/8.2/ , 8.3/ , 8.4/
│   ├── node/20/ , 22/
│   └── python/3.12/
├── plugins/                     # Kurulu eklentiler (her biri kendi klasöründe)
│   ├── official-dns/
│   ├── official-mail/
│   └── custom-telegram-alerts/
├── sites/                       # Müşteri barındırma alanları (izole)
│   └── <username>/
│       ├── domains/<domain.com>/public_html/
│       ├── logs/
│       └── tmp/
└── logs/                        # Panel ve servis logları
```

### 5.2. Kaynak Kod Monorepo Yapısı (GitHub)

```text
tulparos/
├── plan.md                      # Bu mimari anayasa ve faz takip dokümanı
├── design-system.md             # UI/UX tasarım sistemi ve iş analisti spesifikasyonu
├── README.md                    # Proje tanıtımı (TR/EN), tek satır kurulum
├── LICENSE                      # Açık kaynak lisansı
├── Makefile / Taskfile.yml      # Geliştirme, build, test kısayolları
├── go.mod / go.sum
├── cmd/
│   └── tulpar/                  # CLI giriş noktası (serve, install, uninstall, plugin, update)
├── internal/
│   ├── core/                    # İş mantığı (auth, rbac, reseller, quota, domain, audit, jobs)
│   ├── api/                     # HTTP/REST/WS handler'lar, middleware, automation API
│   ├── db/                      # SQLite bağlantısı, migrations/, repository'ler
│   ├── hooks/                   # Action (event) ve Filter (modifier) motoru
│   ├── plugin/                  # Eklenti yükleyici, izin denetimi, Tier 1 (JS/WASM) & Tier 2 (RPC)
│   ├── agent/                   # AgentClient arayüzü, LocalAgent, (ileride RemoteAgent)
│   ├── osadapter/               # OS soyutlama arayüzü
│   │   ├── adapter.go           # Ortak interface'ler
│   │   ├── windows.go           # //go:build windows
│   │   ├── linux.go             # //go:build linux
│   │   └── sandbox.go           # Dev/Test için izole mock adapter
│   ├── installer/               # Kurulum, install-manifest.json, temiz kaldırma, auto-update
│   ├── drivers/                 # WebDriver (Caddy), DNSDriver, MailDriver, DBDriver arayüzleri
│   └── notify/                  # Bildirim otobüsü (E-posta, Telegram, Discord, Webhook)
├── pkg/
│   └── pluginsdk/               # Dış eklenti geliştiricileri için halka açık Go SDK
├── plugins/                     # Resmi (First-Party) eklenti kaynak kodları
│   ├── dns-coredns/
│   ├── mail-stalwart/
│   ├── db-mariadb/
│   ├── sftp-sftpgo/
│   ├── backup-s3/
│   ├── tunnel-cloudflare/
│   └── wordpress-toolkit/
├── web/                         # React + TypeScript + Vite kaynak kodu
│   ├── src/
│   │   ├── core/                # Auth, Router, Theme, i18n, Command Palette
│   │   ├── plugins/             # Dinamik UI Slot Registry & Eklenti Yükleyici
│   │   ├── pages/               # Admin, Reseller, User ekranları
│   │   └── locales/             # tr.json, en.json
│   └── embed.go                 # dist/ klasörünü Go binary'ye gömer
├── scripts/
│   ├── install.ps1              # Windows tek satır kurulum scripti
│   └── install.sh               # Ubuntu/Linux tek satır kurulum scripti
└── .github/
    └── workflows/
        ├── ci.yml               # Windows + Ubuntu otomatik kur -> test -> kaldır -> çöp kontrolü
        └── release.yml          # Multi-arch binary + SHA256 + GitHub Release
```

---

## 6. Tek Tuşla Kurulum, Kaldırma ve Manifest Protokolü

### 6.1. Tek Satır Kurulum
- **Windows (PowerShell — Yönetici):**
  ```powershell
  irm https://raw.githubusercontent.com/<org>/tulparos/main/scripts/install.ps1 | iex
  ```
- **Ubuntu / Linux (Bash — Root/Sudo):**
  ```bash
  curl -fsSL https://raw.githubusercontent.com/<org>/tulparos/main/scripts/install.sh | sudo bash
  ```
- Kurulum tamamlandığında tek kullanımlık kurulum bağlantısı verilir; kullanıcı tarayıcıda **Kurulum Sihirbazı** ile admin şifresini, hostname'i, dili ve ilk kurulacak resmi eklentileri (Web+SSL, DNS, Mail, DB, SFTP vb.) seçer.

### 6.2. `install-manifest.json` Sözleşmesi
Kurulum sırasında veya yeni bir eklenti/servis açıldığında işletim sistemine dokunan **her kayıt** buraya eklenir:

```json
{
  "schema_version": 1,
  "installed_at": "2026-12-12T15:30:00Z",
  "tulpar_version": "0.1.0",
  "os": "windows",
  "root_dir": "C:\\TulparOS",
  "services": [
    "TulparOS-Core",
    "TulparOS-Caddy"
  ],
  "firewall_rules": [
    "TulparOS-Panel-8443",
    "TulparOS-HTTP-80",
    "TulparOS-HTTPS-443"
  ],
  "os_users": [
    "tulpar_site_demo"
  ],
  "scheduled_tasks": [
    "TulparOS-AutoBackup"
  ],
  "path_entries": [
    "C:\\TulparOS\\bin"
  ]
}
```

### 6.3. Tek Tuşla Temiz Kaldırma (`tulpar uninstall`)
1. Kullanıcı onayı alır (CLI'da `--yes`, opsiyonel `--keep-data` ile `sites/` ve `backups/` yedek klasörüne alınır).
2. Kurulu tüm eklentilerin `uninstall` kancasını çalıştırır.
3. Manifest'teki `scheduled_tasks` silinir.
4. Manifest'teki `services` durdurulur ve işletim sisteminden silinir.
5. Manifest'teki `firewall_rules` kaldırılır.
6. Manifest'teki `os_users` temizlenir.
7. `path_entries` geri alınır.
8. `<TULPAR_ROOT>` klasörü tamamen silinir *(Windows'ta çalışan `tulpar.exe` kendini silmek için kısa ömürlü temizleyici süreç bırakır)*.
9. Sonuçta **Zero-Trace Doğrulama Raporu** yazdırılır.

### 6.4. Geliştirme & Güvenli Test Modu (`Sandbox Mode`)
```bash
tulpar serve --dev --sandbox --port 9090 --data-dir ./.dev-data
```
- `SandboxOSAdapter` aktif olur: Gerçek Windows Servisi, systemd, Firewall veya sistem kullanıcısı oluşturmaz; tüm işlemleri bellek/yerel klasör içinde simüle eder.
- Ana bilgisayardaki Laragon, IIS, Apache veya MySQL ile **sıfır port çakışması** yaşanır.

---

## 7. WordPress Tarzı Gelişmiş Eklenti Mimarisi

TulparOS'un en güçlü yönü, çekirdeğe dokunmadan yeni özellik eklenebilmesidir.

### 7.1. Eklenti Paketi & `plugin.json` Manifesti
Her eklenti bir klasör veya `.zip` paketidir:

```json
{
  "id": "official-telegram-alerts",
  "name": "Telegram Alerts",
  "version": "1.0.0",
  "min_core_version": "0.3.0",
  "author": "TulparOS Team",
  "license": "Apache-2.0",
  "runtime": "sandbox-js",
  "entry": "main.js",
  "ui_entry": "ui/bundle.js",
  "permissions": [
    "hooks:subscribe:auth.login_failed",
    "hooks:subscribe:backup.failed",
    "hooks:subscribe:service.crashed",
    "http:outbound:api.telegram.org",
    "settings:read_write"
  ],
  "ui_slots": [
    { "slot": "settings.tabs", "id": "telegram", "title_key": "Telegram" },
    { "slot": "dashboard.widgets", "id": "telegram-status", "title_key": "Alerts" }
  ],
  "lifecycle": {
    "install": "onInstall",
    "activate": "onActivate",
    "deactivate": "onDeactivate",
    "uninstall": "onUninstall"
  }
}
```

### 7.2. Çift Katmanlı Eklenti Çalışma Motoru
Go'nun yerel `plugin` paketi Windows'ta çalışmadığı için çift platformda kusursuz çalışan **2 kademeli** model kullanılır:

1. **Tier 1 — Hafif Sandbox Eklentiler (`sandbox-js` / `wasm`):**
   - Gömülü JS motoru (`goja`) veya WebAssembly (`wazero` / Extism) içinde çalışır.
   - Paneli asla çökertemez, sadece `permissions` ile izin verilen API'lere erişebilir.
   - Bildirimler, Cloudflare/DNS API bağlayıcıları, WHMCS/WISECP köprüleri, özel güvenlik kuralları için idealdir.
2. **Tier 2 — İzole Süreç Eklentileri (`process-rpc`):**
   - HashiCorp/Terraform modeli: Eklenti ayrı bir süreç olarak çalışır ve çekirdekle güvenli yerel JSON-RPC / gRPC (Named Pipe / Unix Socket) üzerinden konuşur.
   - Geliştirici eklentiyi **Go, Python, Node.js, Rust veya C#** ile yazabilir.
   - Süreç çökerse ana panel etkilenmez; çekirdek eklentiyi otomatik yeniden başlatır veya devre dışı bırakır.
   - Mail, DNS, Docker, WordPress Toolkit, Antivirüs, cPanel Importer gibi ağır eklentiler için kullanılır.

### 7.3. Hook (Action) ve Filter Katalog Tasarımı
- **Actions (Olaylar — Asenkron veya Senkron Dinlenebilir):**
  - Kullanıcı/Bayi: `user.created`, `user.updated`, `user.suspended`, `user.unsuspended`, `user.deleted`, `reseller.package.changed`
  - Domain/Web: `domain.created`, `domain.deleted`, `ssl.issued`, `ssl.renewed`, `ssl.expiring_soon`
  - Servis/Sistem: `service.started`, `service.stopped`, `service.crashed`, `backup.started`, `backup.completed`, `backup.failed`
  - Güvenlik: `auth.login_success`, `auth.login_failed`, `firewall.ip_banned`
- **Filters (Veri Değiştiriciler — Öncelik Sırasıyla Zincirlenir):**
  - `webserver.site_config.filter` *(Örn: WAF eklentisi tüm sitelere kural ekler)*
  - `dns.default_records.filter` *(Örn: Yeni domain'e özel TXT/MX şablonu ekler)*
  - `quota.evaluate.filter` *(Örn: Özel kota kuralları)*
  - `ui.navigation.filter` *(Rol bazlı menü ekleme/düzenleme)*
  - `dashboard.widgets.filter`

### 7.4. Dinamik Arayüz (UI Slot Sistemi)
Eklentiler paneli yeniden derlemeden arayüze iki yoldan entegre olur:
1. **Deklaratif Schema UI (JSON):** Basit ayar formları, tablolar ve aksiyon butonları için sıfır JS yazarak panelin kendi tema/bileşenleriyle otomatik çizilir.
2. **Dinamik ES Module / Web Component (`ui/bundle.js`):** Zengin ekranlar için eklenti kendi JS paketini sunar; panel izinli `window.TulparUI` SDK'sı üzerinden güvenli şekilde ilgili slot'a bağlar.

**Standart UI Slotları:**
- `sidebar.admin`, `sidebar.reseller`, `sidebar.user`
- `dashboard.widgets`
- `domain.tabs` *(Domain detayına sekme: WordPress, Git Deploy, Cache, SSL vb.)*
- `settings.tabs`
- `topbar.actions`

### 7.5. Eklenti Mağazası (Marketplace) & Güvenlik
- Açık kaynak GitHub tabanlı `registry.json` üzerinden tek tıkla arama, kurma, güncelleme ve kaldırma.
- Ayrıca `.zip` yükleme veya Git URL ile özel/topluluk eklentisi kurulumu.
- Her eklenti kendi izole depolama alanına (`plugins/<id>/data/` ve scoped KV/SQLite) sahiptir; kaldırıldığında iz bırakmaz.
- Kurulumda **Açık İzin Onay Ekranı** gösterilir; eklentiye yalnızca onaylanan yetkileri içeren kısa ömürlü scoped API token verilir.

---

## 8. Çekirdek Veri Modeli & Multi-Tenant (Bayi) Hiyerarşisi

### 8.1. Rol Hiyerarşisi
- **`admin` (Sunucu Sahibi):** Tüm sistem, düğümler (nodes), servisler, güvenlik duvarı, eklenti mağazası, bayiler ve tüm müşteriler üzerinde tam yetki.
- **`reseller` (Bayi):** Kendi üst kotası dahilinde alt paketler tanımlar, müşteri açar/askıya alır, kendi markasını (White-Label logo, başlık, özel nameserver `ns1/ns2`) kullanır.
- **`customer` (Müşteri):** Sadece kendisine atanan paket kotaları dahilinde domain, SSL, dosya, DB, mail, FTP, cron ve yedeklerini yönetir.
- **Impersonation:** `admin` → `reseller`/`customer`, `reseller` → kendi `customer`'ına tek tıkla geçiş yapabilir; tüm işlemler `audit_logs` tablosuna `impersonated_by` alanıyla kaydedilir.

### 8.2. Temel Çekirdek Tabloları (`tulpar.db`)
- `nodes`: Sunucu düğümleri (`local` + ileride uzak Windows/Linux sunucular, OS tipi, durum, kaynak özeti)
- `users`: `id`, `username`, `email`, `password_hash`, `role`, `parent_id`, `status (active|suspended)`, `totp_secret`, `locale`, `branding_json`
- `packages`: `id`, `owner_id` (admin veya bayi), `name`, `disk_mb`, `bandwidth_mb`, `max_inodes`, `quota_policy (soft|hard)`, `max_domains`, `max_subdomains`, `max_databases`, `max_mailboxes`, `hourly_mail_limit`, `max_ftp_accounts`, `max_cron_jobs`, `allowed_runtimes_json`, `cpu_limit_pct`, `ram_limit_mb`
- `subscriptions`: Kullanıcı ↔ Paket eşleşmesi ve periyodik **Usage Collector** tarafından güncellenen anlık disk/trafik/inode kullanım önbelleği
- `domains`: `id`, `user_id`, `node_id`, `name`, `type (primary|addon|subdomain|alias|redirect)`, `document_root`, `runtime_type`, `runtime_version`, `ssl_enabled`, `force_https`, `maintenance_mode`, `status`
- `ssh_keys`: Kullanıcı SSH Public Key ve site bazlı otomatik üretilen `ed25519` Deploy Key kayıtları
- `notification_templates`: Admin ve Bayi bazlı özelleştirilebilir hoş geldin, SSL bitişi ve kota uyarı şablonları
- `plugins`: `id`, `version`, `runtime`, `status (installed|active|disabled|error)`, `granted_permissions_json`, `config_json`
- `api_keys`: Dış otomasyon (WHMCS / WISECP / FOSSBilling) için kapsamlı (scoped) anahtarlar
- `jobs`: Arka plan görevleri (SSL yenileme, yedekleme, eklenti kurulumu, göç işlemleri)
- `audit_logs`: Kim, hangi IP'den, kimin adına, hangi kaynağı ne zaman değiştirdi

---

## 9. Çekirdek vs Resmi Eklentiler Sınır Matrisi

| Bileşen | Konum | Açıklama |
| :--- | :--- | :--- |
| Kur/Kaldır (`manifest.json`), Auto-Update | **Çekirdek** | Zero-trace yaşam döngüsü |
| `OSAdapter` (Windows / Linux / Sandbox) | **Çekirdek** | Servis, Firewall, İzolasyon, Cron, Metrik |
| Auth, 2FA, Admin/Bayi/Müşteri, Kota, Impersonation | **Çekirdek** | Multi-tenant & WHMCS/WISECP REST API |
| Hook/Filter Motoru & Eklenti Yöneticisi | **Çekirdek** | Tier 1 (JS/WASM) + Tier 2 (RPC) + UI Slots |
| Domain, Web (Caddy) & Otomatik SSL | **Çekirdek** | Statik, PHP, Reverse Proxy (Node/Py/Go/.NET) |
| Web Dosya Yöneticisi & Canlı Log / Terminal | **Çekirdek** | Günlük temel yönetim |
| Bildirim Otobüsü, Audit Log, i18n, `Ctrl+K` | **Çekirdek** | Modern çekirdek UX & güvenlik |
| **DNS Sunucusu** (`CoreDNS` / `Technitium` / `Cloudflare`) | **Resmi Eklenti** | DNS kayıtları, şablonlar, DNSSEC, BIND export |
| **Mail Sunucusu** (`Stalwart` + Webmail + SMTP Relay) | **Resmi Eklenti** | Hesaplar, DKIM/SPF/DMARC, sağlık testi, Relay |
| **Veritabanı** (`MariaDB` & `PostgreSQL` + Adminer SSO) | **Resmi Eklenti** | DB/Kullanıcı/Yetki, uzaktan erişim, SQL Dump |
| **FTP / SFTP** (`SFTPGo`) | **Resmi Eklenti** | Dizin kilitlemeli (chroot) hesaplar & kota |
| **Yedekleme & Snapshot** (Local / S3 / R2 / SFTP) | **Resmi Eklenti** | Zamanlanmış tam yedek & hızlı site snapshot |
| **Tunnel / Statik IP'siz Yayın** (Cloudflare Tunnel / Tailscale) | **Resmi Eklenti** | Port açmadan ev/ofis PC'den HTTPS yayın |
| **WordPress Toolkit & Staging** | **Resmi Eklenti** | Tek tık WP kurulum, staging klonlama, canlıya alma |
| **Git Auto-Deploy** | **Resmi Eklenti** | GitHub/GitLab webhook ile otomatik yayın |
| **Migration Importer** (cPanel / Plesk) | **Resmi Eklenti** | Mevcut yedek arşivlerinden otomatik taşıma |
| **Security Advisor & Brute-Force Guard** | **Resmi Eklenti** | 0–100 güvenlik skoru & tek tıkla düzeltme |
| **Multi-Server Remote Agent** | **Resmi Eklenti / Modül** | Tek panelden hibrit Windows + Ubuntu kümesi |
| **AI Log Teşhisi** (BYOK: Gemini/OpenAI/Ollama) | **Opsiyonel Eklenti** | Hata loglarından otomatik çözüm önerisi |
| **Docker / Container Yöneticisi** | **Opsiyonel Eklenti** | Konteyner ve Compose yönetimi |

---

## 10. OS Soyutlama Katmanı (`OSAdapter`) Sözleşmesi

`internal/osadapter/adapter.go` aşağıdaki net arayüzleri tanımlar:

| Arayüz | Windows (`windows.go`) | Ubuntu/Linux (`linux.go`) | Sandbox (`sandbox.go`) |
| :--- | :--- | :--- | :--- |
| `ServiceManager` | Windows SCM (`x/sys/windows/svc`) | `systemd` unit dosyaları | Bellek içi sahte servis durumu |
| `FirewallManager` | Windows Defender Firewall (`netsh`/COM) | `ufw` / `nftables` | Bellek içi kural listesi |
| `UserIsolator` | Yerel Windows Kullanıcısı + NTFS ACL | `useradd` + `chown/chmod` | Yerel alt dizin simülasyonu |
| `CronManager` | Windows Task Scheduler (`schtasks`/COM) | `/etc/cron.d/tulpar-*` | Bellek içi zamanlayıcı |
| `ResourceLimiter` | Windows `Job Objects` (CPU/RAM) | `cgroups v2` (systemd slice) | No-op / loglama |
| `MetricsProvider` | `gopsutil` | `gopsutil` | `gopsutil` (salt okunur) |

---

## 11. Üretim Dayanıklılığı, Güvenlik, Ağ ve CI/CD Stratejisi

### 11.1. Dayanıklılık & Kendini İyileştirme (Reliability & Self-Healing)
- **Service Watchdog:** Yönetilen servislerden biri (Caddy, CoreDNS, Stalwart, MariaDB, SFTPGo) beklenmedik biçimde durursa otomatik olarak backoff politikasıyla yeniden başlatılır; 3 kez üst üste çökerse Bildirim Otobüsü üzerinden (Telegram/Discord/E-posta) acil uyarı gönderilir.
- **Doğrulamadan Yeniden Yükleme Yasağı (Validate-Before-Reload):** Web, DNS veya Mail yapılandırmaları diske yazılıp servis reload edilmeden önce mutlaka sözdizimi doğrulamasından geçer; hata varsa çalışan servis **asla bozulmaz**, son çalışan sağlam yapılandırmaya otomatik geri dönülür.
- **Ortam & Port Tanı Aracı (`tulpar doctor`):** Kurulum öncesi ve sorun anında tek komutla `80 / 443 / 53 / 25 / 3306 / 8443` port çakışmalarını (IIS, Laragon, Ubuntu `systemd-resolved`), disk/RAM yeterliliğini, yönetici yetkisini ve Port 25 mail çıkış durumunu denetler; somut çözüm önerileri sunar.
- **Atomik Güncelleme & Otomatik Rollback (`tulpar update`):** Güncelleme öncesi `tulpar.db` otomatik yedeklenir (`tulpar.db.pre-<ver>.bak`); yeni binary SHA-256 ile doğrulanır ve 15 saniye içinde sağlık kontrolünden geçemezse otomatik olarak önceki sürüme ve veritabanına geri döner.
- **Acil Kurtarma CLI (`Emergency Recovery`):** Sunucu konsolundan çevrimdışı kurtarma komutları:
  - `tulpar safe-mode` *(tüm 3. parti eklentileri devre dışı bırakarak paneli güvenli açar)*
  - `tulpar auth reset-admin` *(admin şifresi ve 2FA sıfırlama)*
  - `tulpar firewall unban <ip>` *(yanlışlıkla banlanan yönetici IP'sini anında açma)*
- **Gerçek Kota Ölçümü & Inode Koruması (`Usage Collector`):** Site + DB + Mail + Yedek toplam disk, aylık trafik ve **Inode (dosya sayısı)** periyodik hesaplanır; `%80 / %95` eşiğinde uyarı gönderilir, `%100` sınırında paketin `soft` (uyarı) veya `hard` (yükleme/mail engeli) politikası uygulanır.
- **Mail Suistimal Koruması & Kuyruk Yönetimi:** Hesap/domain bazlı saatlik giden mail limiti (`hourly_mail_limit`), bekleyen/takılan mailler için **Mail Queue** görüntüleme/silme/yeniden deneme ekranı ve otomatik **RBL (IP Kara Liste)** denetimi.
- **Cron Çalışma Geçmişi & Anlık Tetikleme:** Her zamanlanmış görevde son çalışma zamanı, çıkış kodu (`exit code`), çalışma süresi, çıktı logu ve **`Şimdi Çalıştır (Run Now)`** aksiyonu.

### 11.2. Güvenlik Standartları & Supply-Chain Koruması
- **HTTPS Varsayılanı:** Tüm panel trafiği HTTPS (otomatik self-signed veya Let's Encrypt) üzerinden gider.
- **Şifreli Gizli Veri Kasası (Secrets Vault at Rest):** S3 anahtarları, Cloudflare API token'ları, SMTP Relay parolaları, TOTP secret'ları ve eklenti gizli ayarları SQLite içinde asla düz metin saklanmaz; `AES-256-GCM` ile şifrelenir (anahtar Windows'ta DPAPI / sıkı ACL, Linux'ta `0600` izinli `master.key` ile korunur).
- **SHA-256 Doğrulama (Supply-Chain):** Kurulumda veya eklenti mağazasından indirilen tüm harici servis binary'leri (Caddy, Stalwart, SFTPGo, Restic, MariaDB vb.) resmi SHA-256 checksum doğrulamasından geçmeden asla çalıştırılmaz.
- **Erişim & Dosya Güvenliği:** Brute-force koruma, CSRF/CORS sıkılaştırması, eklentiler için en az yetki ilkesi (least privilege), şifre/API anahtarları için `argon2id` / SHA-256, dosya yöneticisinde kesin **Path Traversal** engeli (`filepath.Clean` + root prefix doğrulaması).

### 11.3. API, Webhook, Eklenti DX ve Ağ Yönetimi
- **Versiyonlu API & OpenAPI:** Tüm panel/otomasyon uçları ilk günden `/api/v1/...` altında versiyonlanır; otomatik **OpenAPI 3.1 (Swagger)** şeması (`/api/v1/docs`) ve **HMAC-SHA256 imzalı Outbound Webhooks** sunulur.
- **Eklenti Geliştirici Deneyimi (Plugin DX):** `tulpar plugin init <ad>` (hazır şablon oluşturucu) ve `tulpar plugin dev ./klasor` (hot-reload canlı geliştirme) CLI komutları ile açık kaynak topluluğu 5 dakikada eklenti yazabilir.
- **Ağ, IPv4/IPv6 & Dinamik IP (DDNS):** VPS sunucularında domain bazlı **Dedicated IPv4/IPv6** ataması; ev/ofis bilgisayarlarında ise dış IP değiştiğinde DNS kayıtlarını otomatik güncelleyen hafif **DDNS Gözlemcisi** desteklenir.

### 11.4. Çift-OS Otomatik Doğrulama (GitHub Actions)
Her `push` ve `pull_request` işleminde **paralel olarak** `windows-latest` ve `ubuntu-latest` üzerinde şu test matrisi koşar:

1. **Derleme & Birim Testleri:** Go unit testleri + React TypeScript typecheck/build.
2. **Gerçek Kurulum Testi:** Üretilen binary ile gerçek `tulpar install` çalıştırılır.
3. **Entegrasyon Testi:** Panel HTTPS/HTTP sağlık kontrolü, `tulpar doctor`, Admin/Bayi/Müşteri oluşturma, Domain ekleme, örnek eklenti yükleme/aktif etme/hook tetikleme test edilir.
4. **Zero-Trace Kaldırma Testi:** `tulpar uninstall --yes` çalıştırılır; ardından işletim sisteminde `TulparOS-*` servisi, firewall kuralı, kullanıcı veya `<TULPAR_ROOT>` kalıntısı **kaldıysa pipeline FAIL eder!**

### 11.5. Bilinen Platform Tuzakları ve Kesin Mühendislik Çözümleri (Red-Team Audit)
Kodlama aşamasında üretim kalitesini korumak için aşağıdaki 8 platform tuzağına karşı belirtilen çözümler **zorunludur**:

1. **Windows PHP-FPM Yokluğu:** Linux'ta `php-fpm` kullanılır; Windows'ta ise tek istekli `php-cgi.exe` sınırını aşmak için Go ile yazılmış dahili **FastCGI Process Pool Supervisor** (N adet worker + otomatik yenileme + Caddy load-balance) kullanılır.
2. **Windows Dosya Kilidi (Update & Uninstall):** Güncellemede **Rename-Swap** tekniği (`tulpar.exe` → `tulpar.exe.old`, yeni binary yaz, restart, `.old` sil); kaldırmada tüm DB/log handle'ları kapatılıp `%TEMP%` üzerinden 2sn gecikmeli kendini silen temizleyici süreç çalıştırılır.
3. **SQLite `SQLITE_BUSY` Kilitlenmesi:** `WAL` modu + `busy_timeout=5000` + `foreign_keys=ON` + Go tarafında **tek yazıcı havuzu (`SetMaxOpenConns(1)`)** ile ayrı çoklu okuyucu (read-only) bağlantı havuzu kullanılır.
4. **Ubuntu `systemd-resolved` (Port 53) & Windows `HTTP.sys` (Port 80 / PID 4):** DNS sunucusu `0.0.0.0:53` yerine makinenin ağ arayüzü IP'sine bind edilerek Ubuntu'nun yerel DNS çözümleyicisi bozulmaz. `tulpar doctor` hem `systemd-resolved` hem Windows PID 4 (`HTTP.sys`) çakışmalarını özel tespit eder.
5. **Windows Home vs Pro/Server İzolasyon Farkı:** Windows Server/Pro'da tam yerel izole kullanıcı (`PasswordNeverExpires`) + NTFS ACL; Windows Home'da otomatik algılanan hafif izolasyon (`TulparSiteRunner` + sıkı dizin ACL + `open_basedir` + SFTPGo sanal chroot) uygulanır.
6. **Dış Servis Sürüm Kırılması (`latest` Yasağı):** İndirilen servisler asla körü körüne `latest` çekmez; her TulparOS sürümü kendi test ettiği **`catalog.lock.json`** (sabit sürüm + SHA-256 hash) dosyasını kullanır.
7. **3. Parti Eklenti UI Çökmesi & XSS Koruması:** Her Eklenti UI Slot'u **React Error Boundary** ile sarılır. Basit eklentiler **Deklaratif JSON Schema UI**, gelişmiş JS eklentileri ise **Shadow DOM / İzole Iframe + `postMessage` Köprüsü** üzerinden mount edilir.
8. **`go:embed` Geliştirme Hızı:** `tulpar serve --dev --sandbox` modunda Go sunucusu gömülü `dist/` yerine **Vite Dev Server**'a (`localhost:5173`) reverse proxy yaparak anlık HMR sağlar; `go:embed` yalnızca production build'de devreye girer.

---

## 12. Faz Bazlı Uygulama Yol Haritası & İlerleme Takibi

> **Kural:** Her faz tamamlandığında ilgili maddeler `[x]` olarak işaretlenir ve bir sonraki faza ancak fazın "Tamamlanma Kriteri (DoD)" sağlandığında geçilir.

### Faz 0 — Temel İskelet, GitHub & Geliştirme Ortamı
- [x] `Apache-2.0` `LICENSE`, `README.md`, `CONTRIBUTING.md`, `SECURITY.md`, `.gitignore`, `AGENTS.md`, `docs/STATE.md`, `repomix.config.json` oluşturulması
- [x] Go modülü (`cmd/tulpar`) + React/TypeScript/Vite (`web/`) iskeleti ve `go:embed` entegrasyonu
- [x] SQLite (`modernc.org/sqlite`) bağlantı + migration altyapısı + `AES-256-GCM` Secrets Vault temeli
- [x] `tulpar serve --dev --sandbox` modunun ayağa kaldırılması (ana PC'yi kirletmeden çalışma)
- [x] GitHub Actions `ci.yml` taslağı (`windows-latest` + `ubuntu-latest` build & test)
- **DoD:** Tek bir `tulpar` binary derlenir, `--dev --sandbox` ile açılır, gömülü React arayüzü sağlık durumunu gösterir ve CI her iki OS'te yeşil geçer.

### Faz 1 — `OSAdapter`, `tulpar doctor` ve Tek Tuşla Kur / Kaldır Motoru
- [x] `OSAdapter` arayüzleri + `SandboxOSAdapter`, `WindowsOSAdapter`, `LinuxOSAdapter` çekirdek implementasyonu
- [x] `install-manifest.json` okuma/yazma/geri alma motoru + indirilen servisler için **SHA-256 doğrulayıcı** (`catalog.lock.json`)
- [x] `tulpar install`, `tulpar uninstall` (`--keep-data`, `--yes`), `tulpar status`, `tulpar doctor`, `tulpar update` (atomik rollback'li) ve Acil Kurtarma CLI (`safe-mode`, `auth reset-admin`, `firewall unban`) komutları
- [x] Service Watchdog (otomatik yeniden başlatma + backoff) ve Validate-Before-Reload altyapısı
- [x] `scripts/install.ps1` (Windows) ve `scripts/install.sh` (Ubuntu) kurulum scriptleri
- [x] GitHub Actions üzerinde **Zero-Trace Kur → Doğrula → Kaldır → Çöp Kontrolü** E2E testi (`.github/workflows/ci.yml`)
- **DoD:** Hem `windows-latest` hem `ubuntu-latest` üzerinde tek komutla kurulur, servis olarak başlar, `tulpar doctor` temiz rapor verir ve tek komutla iz bırakmadan kalkar.

### Faz 2 — Çekirdek Yönetim: Auth, Bayi (Reseller), Kota, Modern UI & i18n
- [x] Auth sistemi (Argon2id, Session/JWT, 2FA TOTP, Brute-Force koruma) + İlk Kurulum Sihirbazı
- [x] 3 katmanlı RBAC (`admin` → `reseller` → `customer`), Impersonation (+ güvenlik şeridi), White-Label ayarları
- [x] Paket & Kota motoru (**Usage Collector**: Disk + Trafik + **Inode** + Soft/Hard limit), Askıya Alma (Suspend/Unsuspend), Bayi destekli **Bildirim & Hoş Geldin Şablonları**, Audit Log, `/api/v1` + **OpenAPI 3.1** + **HMAC Outbound Webhooks** + API Keys
- [x] [design-system.md](./design-system.md) uyumlu React arayüzü: Dark-First + Light tema, `tr` + `en` i18n, `Ctrl+K` Komut Paleti, Slide-Over Drawer / Modal / Konsol, canlı sparkline & çok serili sistem metrikleri
- **DoD:** Admin bayi açabilir, bayi paket ve müşteri açabilir, müşteri kotasıyla kısıtlanır, tek tıkla askıya alınıp geri açılabilir ve tüm ekranlar `design-system.md` standartlarını karşılar.

### Faz 3 — WordPress Tarzı Eklenti Motoru + Web/SSL (Caddy) + Dosya Yöneticisi
- [x] `HookBus` (Action & Filter motoru) + `PluginManager` (Manifest, İzin onay sistemi, Yaşam döngüsü)
- [x] Tier 1 (`sandbox-js` Goja) ve Tier 2 (`process-rpc`) eklenti çalıştırıcıları + halka açık `pkg/pluginsdk`
- [x] Eklenti DX: `tulpar plugin init` ve `tulpar plugin dev` (canlı sandbox-js doğrulama)
- [x] Frontend Dinamik UI Slot sistemi (`dashboard.widgets`, `domain.tabs` + React Error Boundary) + Eklenti Mağazası (`.zip` yükleme + İzin Onay Modalı + Deklaratif JSON Ayar Drawer'ı)
- [x] **Domain Hub** & Web yönetimi (`WebDriver` + **CaddyDriver** + Hook-Filtered Caddyfile + PHP çoklu sürüm / **Extension Yöneticisi** / Node / Python / Reverse Proxy + Bakım Modu + SSL/Force HTTPS)
- [x] Akıllı Web Dosya Yöneticisi (Path Traversal korumalı, kod editörü `Ctrl+S`, zip/unzip) + **SSH & ed25519 Deploy Key Yöneticisi** + Hızlı Konsol (`>_`)
- **DoD:** Çekirdeğe tek satır dokunmadan dışarıdan bir örnek eklenti yüklenip menüye/domaine sekme ekleyebilir ve gerçek bir domain SSL ile yayınlanabilir.

### Faz 4 — Resmi (First-Party) Hosting Eklentileri Paketi
- [x] `plugin-dns`: DNS kayıtları (`A/AAAA/CNAME/MX/TXT/SRV/CAA/NS`) + Tek tık Web+Mail+SPF/DKIM/DMARC Şablonu + RFC 1035 BIND Export
- [x] `plugin-mail`: Stalwart uyumlu Mail hesapları + Forwarder + Otomatik DKIM/SPF/DMARC & RBL sağlık testi + **Saatlik Gönderim Limiti** + Şifreli SMTP Relay (Brevo/Mailgun/SES)
- [x] `plugin-database`: Portable **MariaDB & PostgreSQL + Valkey (Redis Cache)** + Kullanıcı/Yetki + Remote DB aç/kapa
- [x] `plugin-sftp`: SFTPGo Chroot dizin kilitlemeli hesaplar + kota
- [x] `plugin-backup`: **Restic** uyumlu şifreli yedekleme & gerçek `.zip` hızlı site snapshot (Local / S3 / R2 / SFTP hedefleri)
- [x] Sistem araçları: Ortak Firewall UI (Windows Defender / Linux UFW / Sandbox) & Cron/Task Scheduler UI (**Çalışma Geçmişi + Şimdi Çalıştır**)
- **DoD:** Tam teşekküllü gerçek bir hosting kontrol paneli olarak Web + SSL + DNS + Mail + DB + FTP + Backup uçtan uca çalışır.

### Faz 5 — Fark Yaratan Ekosistem Özellikleri
- [x] `plugin-tunnel`: Cloudflare Tunnel / Tailscale ile port açmadan & statik IP olmadan yayın
- [x] `plugin-wordpress`: WordPress Toolkit (tek tık kurulum, Staging klonlama, Push-to-Live)
- [x] `plugin-git-deploy`: GitHub/GitLab webhook ile otomatik site yayını
- [x] `plugin-migration`: cPanel / Plesk yedek arşivi içe aktarıcı
- [x] `plugin-security-advisor`: 0–100 güvenlik skoru, tek tıkla düzeltme ve Uptime/Telegram/Discord bildirimleri
- [x] Kaynak İzolasyonu (Linux `cgroups v2` + Windows `Job Objects`)
- [x] Multi-Server `RemoteAgent` desteği (Tek panelden hibrit Windows + Ubuntu yönetimi)
- [x] Opsiyonel eklentiler: `plugin-docker`, `plugin-ai-diagnostics` (BYOK), `plugin-whmcs-bridge`

---

## 13. Yapay Zeka & Geliştirici Devir Protokolü (Continuity Guide)

Bu projeye yeni bir sohbet oturumunda, farklı bir yapay zeka aracında veya başka bir geliştirici olarak devam ederken şu sırayı izle:

1. **Önce bu `plan.md` dosyasını ve [design-system.md](./design-system.md) UI/UX spesifikasyonunu baştan sona oku** ve Bölüm 12'deki en son tamamlanan `[x]` maddesini tespit et.
2. **Bölüm 2'deki 11 Mimari Anayasa kuralını asla ihlal etme:**
   - İşletim sistemine özel kod yazıyorsan mutlaka `internal/osadapter/` içine koy.
   - Sisteme yeni servis/firewall/kullanıcı ekliyorsan mutlaka `install-manifest.json`'a işle.
   - Yeni bir özellik ekliyorsan önce *"Bu çekirdekte mi olmalı yoksa eklenti mi?"* diye Bölüm 9'daki matrise bak.
   - Yeni UI metinleri yazarken sabit metin yerine `i18n` anahtarlarını (`tr.json` ve `en.json`) kullan.
3. **Kendi test bilgisayarını koru:** Geliştirme sırasında aksini kullanıcı açıkça istemedikçe daima `--dev --sandbox` modunu kullan; gerçek sistem kurulum/kaldırma doğrulamasını GitHub Actions veya izole VM üzerinden yap.
4. **Her anlamlı kilometre taşında `plan.md` içindeki ilgili checkbox'ları güncelle** ve varsa önemli mimari kararları aşağıya ekle.

---

## 14. Mimari Karar Günlüğü (ADR — Decision Log)

| Tarih | Karar | Gerekçe |
| :--- | :--- | :--- |
| 2026-12-12 | Proje adı **TulparOS** (`tulpar`), teknoloji yığını **Go + React/TS (embed) + SQLite (CGO'suz)** olarak belirlendi. | Tek binary, ~20–35 MB RAM, Windows + Linux ortak çalışma, sıfır dış bağımlılık. |
| 2026-12-12 | **İnce Çekirdek + WordPress Tarzı Çift Katmanlı Eklenti Mimarisi** (Tier 1 JS/WASM + Tier 2 Local RPC + UI Slots) seçildi. | Go `plugin` paketinin Windows'ta çalışmaması ve açık kaynakta güvenli, dil bağımsız genişletilebilirlik hedefi. |
| 2026-12-12 | **Zero-Trace Manifest** (`install-manifest.json`) ve **Sandbox Dev Modu** zorunlu kılındı. | Test bilgisayarlarını kirletmeden geliştirme ve tek tuşla %100 temiz kur/kaldır garantisi. |
| 2026-12-12 | Açık kaynak lisansı **Apache-2.0** olarak belirlendi. | Maksimum topluluk benimsenmesi, kurumsal katkı rahatlığı, patent ve marka koruması. |

## Yedek ve göç doğrulaması
- [x] Domain veritabanını yedekle ve eksik SQL çıktısında tam yedeği durdur.
- [x] Restic snapshot kimliğini kaydet ve arşivi geri okuyarak doğrula.
- [x] Bekleyen SQL aktarımını panelde ayır.
- [ ] Canlı MariaDB ve PostgreSQL geri yükleme testi ile S3, R2 ve SFTP sağlayıcı testleri.

## Geliştirici dosya çalışma alanı
- [x] Klasör ağacı, çoklu seçim, sekmeli CodeMirror ve toplu kaydetme
- [x] Sürüm denetimli kayıt, yeni dosya çakışması ve kaydedilmemiş sekme uyarıları

## Panel tasarımı
- [x] Domain Hub ve genel e-posta ekranında JMAP posta kutusu, okuma, arama, yanıt ve metin gönderimi
- [x] Veritabanları ve Domain Hub için ortak arama, filtre, domain eşleştirme, SQL Gezgini ve harici phpMyAdmin bağlantısı
- [x] Alt domain için bağımsız PHP seçimi, sürüm doğrulaması ve ayrı Windows FastCGI portları
- [x] Domain Hub genel bakışı, 10 bölüm, adreslenebilir alt sekmeler ve dar ekranlarda bölüm seçimi
- [x] DNS arama, değer kopyalama, IPv4 doğrulamalı şablon ve mobil DNS ile yedek listeleri
- [x] Güvenlik Merkezi ve TulparOS güncellemelerinde ortak açık ve koyu tema sekmeleri
- [x] İçerik kartları, tablolar, sekmeler, form kontrolleri ve işlem menüleri
- [x] Dar ekranlarda hesap, domain ve paket kartları
- [x] Mobil üst menü, ekran içinde kalan açılır listeler ve kısa Hızlı etiketi
- [x] Genel Yedekler sayfasında domain geri yükleme, doğrulanmış işlem öncesi dosya kopyası ve SQL özeti
- [x] Google Drive eklentisi, OAuth bağlantısı, token yenileme, klasör yönetimi, yerel ZIP aktarımı ve doğrulanmış yerel kopya

## Üretim hazırlığı
- [x] Takvim bazlı yedekleme ve yerel saklama testleri, otomatik site kontrolü, takvimi durdurma ve sürdürme
- [x] Arşiv gezgini, hedef seçimi, çakışma önizlemesi, dosya ve klasör seçimi, bekleyen SQL testi
- [x] Manuel doğrulama, site kurtarma provası ve geçici Restic deposunda saklama testi
- [x] Google Drive kopyaları için durum ve son kontrol zamanı
- [x] MariaDB ve PostgreSQL site yedeklerini ayrı veritabanına geri yükleme ve geçici sunucularda sınama
- [x] Şifreli DKIM anahtarı, DNS şablonu, anahtar karşılaştırması ve e-posta sağlık ekranı
- [x] WordPress ayarlarını dosyaya uygulama, canlı yapılandırmayı koruma ve Git geri dönüşü
- [ ] Canlı ortam ve kalan modül doğrulamaları için [geliştirme sırası](docs/ROADMAP.md)

## v0.6.0 incelemesi sonrasında

- [x] Kaldırma yedeği, atomik dosya yazma, yerel ilk bağlantı ve bileşen envanterini koruma
- [x] DDNS alan adı seçimi, SQL kapsamı, Restic silme ve posta kuyruğu düzeltmeleri
- [x] Caddy, PHP, posta, SFTP ve veritabanı hata sonuçlarını panele iletme
- [x] Güncelleme adayını ayrı süreçte başlatma ve eski çalıştırılabilir dosyayı koruma
- [x] Kurulum, tarayıcı, hata senaryoları ve gerçek SQL motorları için CI kapsamını genişletme
- [ ] [Saha doğrulamaları](docs/PRODUCTION_REVIEW.md) ve ayrı sunucuda tam kurtarma provası
