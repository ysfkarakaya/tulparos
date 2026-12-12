# TulparOS — UI/UX Tasarım Sistemi ve İş Analisti Spesifikasyonu

> **Bu Dokümanın Amacı:**
> Bu dosya, **TulparOS** arayüzünün görsel dilini, etkileşim kurallarını ve iş analizi tabanlı kullanıcı akışlarını belirler. Amaç, sıradan "yapay zeka şablonu" görünümlerinden tamamen uzak, **Linear / Cloudflare / Vercel / Tailscale** hassasiyetinde, yüksek bilgi yoğunluklu ama gözü yormayan, minimum tıklamayla maksimum hız sağlayan profesyonel bir sunucu kontrol paneli üretmektir.
>
> **Zorunluluk:** Arayüz geliştiren her geliştirici ve yapay zeka asistanı, [plan.md](./plan.md) ile birlikte bu spesifikasyona birebir uymak zorundadır.

---

## 1. Tasarım Felsefesi ve "AI Slop" Yasakları

**Tasarım Kimliği:** *"Precision Infrastructure Craft"* — Sessiz otorite, keskin hizalama, anında geri bildirim, sıfır süsleme.

### Kesinlikle Yasaklanan Tasarım Hataları (Anti-Patterns)
1. **Ucuz "AI SaaS" Estetiği YASAK:** Mor/pembe/neon arka plan gradyanları, parlayan kart gölgeleri (`glow`), gereksiz glassmorphism, dekoratif 3D/blob illüstrasyonlar kullanılmaz.
2. **Gökkuşağı Gösterge Paneli YASAK:** Renk süsleme için değil, **yalnızca anlamsal durum (semantik)** ve tek bir rafine marka vurgusu için kullanılır.
3. **Kayan Sayılar YASAK:** CPU, RAM, Disk, IP, Port, Kota ve tarih değerlerinde mutlaka `font-variant-numeric: tabular-nums` kullanılır; canlı veriler güncellenirken sütunlar milimetre dahi kaymaz.
4. **Boşuna Sayfa Değiştirme YASAK:** Tek bir DNS kaydı, mail kutusu veya firewall kuralı eklemek için kullanıcı yeni bir sayfaya yönlendirilmez; bağlamı koruyan **Slide-Over Drawer** veya **satır içi (inline)** aksiyon kullanılır.
5. **Bilgisiz Hata ve Boş Ekranlar YASAK:** *"Bir hata oluştu"* yerine kök neden + aksiyon (*"Caddy yeniden yüklenemedi: Port 80 başka bir süreç tarafından kullanılıyor — [Logu Gör]"*). Boş tablolarda doğrudan birincil aksiyon butonu sunulur.
6. **Gereksiz Emoji Kalabalığı YASAK:** Arayüzde tutarlı, ince çizgili teknik ikon seti (`Lucide Icons`, `1.5px` stroke) kullanılır.

---

## 2. Görsel Kimlik & Tasarım Token'ları

TulparOS **Dark-First (Karanlık Öncelikli)** tasarlanır ve aynı hassasiyette **Crisp Light Mode** sunar. Derinlik ağır gölgelerle değil, **yüzey tonu kademesi + keskin `1px` kenarlıklarla** kurulur.

### 2.1. Yüzey ve Kenarlık Katmanları
| Token | Dark Mode (Varsayılan) | Light Mode | Kullanım |
| :--- | :--- | :--- | :--- |
| `--bg-canvas` | `#0B0D11` | `#F6F7F9` | Ana sayfa arka planı |
| `--bg-surface` | `#11141B` | `#FFFFFF` | Sidebar, ana kartlar, tablolar |
| `--bg-elevated` | `#171B24` | `#FFFFFF` | Drawer, modal, dropdown, hover yüzeyi |
| `--bg-subtle` | `#1C212C` | `#F0F2F6` | Tab aktif arka planı, kod/kopyala kutusu |
| `--border-subtle` | `#222836` | `#E3E7EF` | Standart `1px` kart/tablo kenarlığı |
| `--border-strong` | `#313A4E` | `#CBD2DF` | Input odak, aktif kenarlık |
| `--text-primary` | `#F1F5F9` | `#0F172A` | Başlıklar, ana değerler |
| `--text-secondary` | `#94A3B8` | `#475569` | Açıklamalar, tablo alt başlıkları |
| `--text-muted` | `#64748B` | `#94A3B8` | Yardımcı ipuçları, zaman damgaları |

### 2.2. Marka & Semantik Renkler
*(Bayi White-Label desteği için `--accent-primary` tek CSS değişkeninden özelleştirilebilir.)*

| Token | Renk | Anlam & Kullanım |
| :--- | :--- | :--- |
| `--accent-primary` | `#0EA5E9` *(Hover: `#38BDF8`)* | Birincil aksiyon butonları, aktif sekme göstergesi, fokus halkası *(Çelik Turkuaz)* |
| `--brand-spark` | `#F59E0B` | TulparOS marka imzası, Impersonation şeridi, dikkat çeken uyarılar *(Kehribar)* |
| `--status-ok` | `#10B981` | Çalışan servis, geçerli SSL, başarılı yedek *(Zümrüt)* |
| `--status-warn` | `#F59E0B` | Kota %80+, SSL 14 günden az kaldı, bekleyen güncelleme |
| `--status-danger` | `#EF4444` | Çöken servis, silme/askıya alma, başarısız işlem |
| `--status-neutral` | `#64748B` | Durdurulmuş servis, pasif eklenti, taslak |

### 2.3. Tipografi & Yoğunluk
- **UI Yazı Tipi:** `Inter` *(alternatif: `Plus Jakarta Sans`)* — temiz, yüksek okunabilirlik.
- **Teknik Veri Yazı Tipi:** `JetBrains Mono` *(fallback: `Cascadia Code`, `monospace`)* — IP, Port, DNS kayıtları, dosya yolu, SSL parmak izi, log satırları, CLI komutları.
- **Yoğunluk Standardı:** Sunucu tablolarında satır yüksekliği kompakt ve taranabilir (`44px–48px`), üst başlıklar `12px uppercase` değil temiz `12px medium` (`--text-secondary`), kart iç boşlukları `16px–20px`.

---

## 3. İş Analisti Analizi: Personalar, Günlük Akışlar ve Tıklama Bütçesi

### Temel Verimlilik Hedefi (Click Budget)
Günlük operasyonların %90'ı **en fazla 1–2 tıklama** veya **`Ctrl + K`** klavye akışıyla bitirilmelidir.

### 3.1. Persona Bazlı İhtiyaç ve Öncelik Haritası

| Persona | İlk 3 Saniyede Görmek İstedikleri | En Sık Yaptığı 5 İşlem | Hız Optimizasyonu |
| :--- | :--- | :--- | :--- |
| **Admin (Sunucu Sahibi)** | Sunucu nabzı (CPU/RAM/Disk/Load), Servis sağlık şeridi, Çöken servis veya SSL/Disk uyarıları | 1) Servis restart & log görme<br>2) Bayi/Müşteri panele girme (Impersonate)<br>3) Eklenti kur/aç<br>4) Firewall port aç/kapa<br>5) Sistem güncelle/yedekle | Dashboard'da **Servis Sağlık Şeridi** (1-tık Restart + Log Drawer); tablolarda inline **Panele Gir** butonu |
| **Bayi (Reseller)** | Kendi kota özeti (Müşteri, Disk, Trafik), Askıdaki hesaplar, Son açılan müşteriler | 1) Yeni müşteri + domain + paket açma<br>2) Müşteri askıya alma / açma<br>3) Paket/kota yükseltme<br>4) Müşteri adına giriş<br>5) White-Label NS/Logo ayarı | **Tek Adımlı Hızlı Provisioning Modalı** (5 sayfaya gitmeden Müşteri + Domain + SSL + DB tek akışta!) |
| **Müşteri (Customer)** | Sitelerinin durumu (SSL, PHP/Runtime, Disk), Hızlı erişim kısayolları | 1) Domain / Subdomain + SSL açma<br>2) Dosya yükleme / düzenleme<br>3) Mail hesabı açma & Webmail<br>4) Veritabanı açma & Adminer<br>5) Yedek alma / geri yükleme | Karmaşık sistem menüleri gizlenir; ana ekranda doğrudan **Domain Kartları/Listesi** ve 1-tık kısayollar |

---

## 4. Yerleşim Mimarisi (Layout Anatomy — Hangi Buton Nerede?)

```text
+------------------------------------------------------------------------------+
| [⚠️ Impersonation Şeridi — Sadece başka kullanıcı olarak girildiğinde görünür] |
+------------------+-----------------------------------------------------------+
| [TulparOS Logo]  | Breadcrumb (Müşteriler / ahmet / example.com)            |
| [Sunucu Seçici]  |        [ Ctrl+K  Ara veya komut çalıştır... ]             |
|  ● win-srv-01    |        [ + Hızlı Oluştur ▾ ]  [ ⟳ İşler ] [ 🔔 ] [ >_ ]  |
+------------------+-----------------------------------------------------------+
| GENEL            |                                                           |
|  • Kontrol Mrkz  |   [SAYFA BAŞLIĞI]                      [Birincil Buton]   |
|  • Domainler     |   [Sekme 1] [Sekme 2] [Sekme 3] [Eklenti Sekmesi...]      |
|                  |   -----------------------------------------------------   |
| KAYNAKLAR        |                                                           |
|  • Dosyalar      |   [Yüksek bilgi yoğunluklu, temiz içerik alanı]           |
|  • Veritabanları |                                                           |
|  • E-Posta       |                                                           |
|  • DNS           |                                                           |
|  • Yedekler      |                                                           |
|                  |                                                           |
| YÖNETİM (Admin)  |                                                           |
|  • Müşteriler    |                                                           |
|  • Paketler      |                                                           |
|  • Servisler     |                                                           |
|  • Güvenlik/FW   |                                                           |
|  • Eklentiler    |                                                           |
|  • Ayarlar       |                                                           |
+------------------+                                                           |
| RAM 32% | DSK 41%|                               [Sağdan Açılan Drawer -->]  |
| TR/EN | ☀/☾ | 👤 |                         [Alt Sağ Canlı İşlem/Toast Alanı] |
+------------------+-----------------------------------------------------------+
```

### Her Bölgenin Net Görevi
1. **Sol Sidebar (`236px`, daraltılabilir `60px` ikon modu):**
   - Üstte **Sunucu/Node Seçici** (OS ikonu `Windows` / `Ubuntu` + yeşil nabız noktası; ileride Multi-Server'da sunucular arası 1-tık geçiş).
   - Ortada rol bazlı filtrelenmiş **maksimum 3 grup**, eklentilerin dinamik olarak kendi menü öğesini ekleyebildiği `sidebar.*` slotu.
   - En altta kompakt sistem kaynak göstergesi (sadece Admin), Dil (`TR/EN`), Tema (`Dark/Light`) ve Profil menüsü.
2. **Üst Global Bar (`56px`, yapışkan/sticky):**
   - **Sol:** Mobil hamburger + tıklanabilir Breadcrumb yolu.
   - **Orta:** Modern **`Ctrl + K` Komut & Arama Çubuğu** (rounded `8px`, sol arama ikonu + sağda `Ctrl` `K` çift tuş rozeti, odak halkası).
   - **Sağ (Standart Kontrol & Profil Bölgesi):**
     - **`+ Hızlı Oluştur` Dropdown**, **Web Terminal (`>_`)**, **Yenile**
     - İnce dikey ayırıcı (`1px`)
     - **`TR/EN` Dil**, **Gece/Gündüz Tema (`☀/☾`)** ve **Kullanıcı Avatar / Profil Dropdown** (kullanıcı adı, rol rozeti, API/2FA ayarları ve Çıkış).
3. **Impersonation Güvenlik Şeridi:**
   - Admin veya Bayi bir müşterinin paneline geçtiğinde en üstte sabit kehribar şerit çıkar:
     `Şu anda "ahmet (Müşteri)" hesabındasınız — [Kendi Panelime Dön]`

---

## 5. Etkileşim Desenleri Karar Matrisi (Modal vs Drawer vs Tab vs Inline)

Geliştiriciler ve AI asistanları her yeni ekran/işlem tasarlarken **şu kural tablosuna uymak zorundadır:**

| Bileşen Tipi | Ne Zaman Kullanılır? | Somut Örnekler | Ergonomi İnceliği |
| :--- | :--- | :--- | :--- |
| **Slide-Over Drawer** *(Sağdan `480px–640px`)* | Ekleme, düzenleme, hızlı detay inceleme, log görüntüleme | DNS kaydı ekle, Mail kutusu aç, DB oluştur, Firewall kuralı ekle, Servis logu oku, Eklenti ayarları | Arkadaki tablo görünür kalır. Seri veri girişi için **`Kaydet ve Yeni Ekle`** butonu bulunur. `Esc` ile kapanır. |
| **Odaklı Modal** *(Ortada `440px–680px`)* | Yıkıcı/kritik onaylar, çok adımlı sihirbazlar, güvenlik izin onayları | Domain/Müşteri silme, Tek tuşla kaldırma (`uninstall`), Hızlı Müşteri+Domain Kurulum Sihirbazı, Eklenti İzin Onayı, `Ctrl+K` Paleti | Yıkıcı işlemlerde **Etki Özeti** (*"3 mail + 1 DB silinecek"*) ve hedef adı yazarak onaylama zorunludur. |
| **Tab (Sekme) Yapısı** | Tek bir ana varlığın tüm alt modüllerini tek merkezde toplama | **Domain Hub** (`Genel`, `Web/Runtime`, `SSL`, `DNS`, `Mail`, `DB`, `Dosyalar`, `Loglar`, `[Eklenti Sekmeleri]`), Kullanıcı Detayı, Ayarlar | URL senkronlu (`?tab=dns`), sekme başlığında canlı sayaç/durum rozeti (`SSL ✓`, `Mail 4`, `Log !`). |
| **Inline Switch / Popover** | Tek tıkla aç/kapa veya tek değer değiştirme | HTTPS Zorla, Bakım Modu, PHP sürümü seçimi, Eklenti Aktif/Pasif, Firewall kuralı aç/kapa | Sayfa yenilenmez; **Optimistic UI** ile anında tepki verir, hata olursa otomatik geri alır ve Toast gösterir. |
| **1-Tık Kopyala (Copy Chip)** | Her türlü teknik metin | Sunucu IP, NS1/NS2, DB Host/User, Dosya yolu, API Key, DKIM/TXT değeri | Tıklanınca 1.5sn `✓ Kopyalandı` geri bildirimi verir; metin seçme zahmetini yok eder. |
| **Canlı İşlem Çekmecesi (Job Dock)** | 3 saniyeden uzun süren asenkron işlemler | Let's Encrypt SSL alma, Tam Yedekleme, Eklenti indirme/kurma, WordPress kurulumu | Ekranı dondurmaz; kullanıcı çalışmaya devam ederken sağ altta canlı adım/log ilerlemesini görür. |

---

## 6. Kritik Ekranların Detaylı Ergonomi Blueprint'leri

### 6.1. Kontrol Merkezi (Dashboard)
- **Üst Şerit (4 Kompakt KPI Kartı):** CPU, RAM, Disk, Ağ Trafiği — her kartta anlık yüzde (`tabular-nums`), son 1 saatlik ince **sparkline çizgi grafiği** ve alt bilgi (örn. `14.2 GB / 64 GB`).
- **Servis Sağlık Şeridi (Tek Satır Yatay Bar):** `Caddy ●`, `CoreDNS ●`, `Stalwart ●`, `MariaDB ●`, `SFTPGo ●` — her hapın üstüne tıklayınca mini popover açılır: `[Yeniden Başlat] [Durdur] [Canlı Log]`.
- **İki Sütunlu Ana Alan:**
  - *Sol (%65):* Eklenti Widget Slotları (`dashboard.widgets`) + Hızlı Durum Özeti (Aktif Domainler, Yaklaşan SSL Yenilemeleri, Son Yedek Durumu).
  - *Sağ (%35):* Son Denetim Kayıtları (Audit Feed) & Sistem Uyarıları (Security Advisor ipuçları).

### 6.2. Domain Hub (Panelin Kalbi — En Çok Kullanılan Ekran)
Kullanıcı bir domaine tıkladığında her şeyi tek bir merkezden yönetir:
- **Yapışkan Üst Başlık (Header Action Bar):**
  - Sol: `● example.com` + Runtime rozeti (`PHP 8.3` / `Node 22`) + SSL rozeti (`HTTPS Aktif · 74 gün`) + IP kopyala çipi (`192.168.1.10 ❐`).
  - Sağ: **`Siteyi Aç ↗`**, **`Dosyalar`**, **`SSL Yenile`**, **`•••` (Askıya Al, Klonla/Staging, Yedek Al, Sil)**.
- **Sekmeler (Tabs):**
  1. `Genel Bakış` (Disk/Trafik kotası, hızlı kartlar, site erişim bilgileri)
  2. `Web & Runtime` (Document root, PHP sürüm seçici + `php.ini` hızlı ayarlar, Node/Python reverse proxy, özel Caddy kuralları, 301 yönlendirme)
  3. `SSL / TLS` (Let's Encrypt 1-tık al/yenile, Wildcard DNS-01, HTTP→HTTPS inline switch, sertifika detayı)
  4. `DNS` (Akıllı DNS tablosu + hızlı satır ekleme + *"Mail/Web Şablonu Uygula"* butonu)
  5. `E-Posta` (Mail hesapları, kota çubukları, 1-tık Webmail, DKIM/SPF/DMARC sağlık kutusu, Forwarder/Alias alt sekmeleri)
  6. `Veritabanları` (DB listesi, kullanıcı yetkileri, 1-tık Adminer SSO, 1-tık SQL Dump/Import)
  7. `Dosyalar` (Doğrudan bu domainin kök dizinine açılan gömülü Dosya Yöneticisi)
  8. `Loglar` (Erişim & Hata logları, canlı WebSocket akışı, arama/filtreleme, seviye rengi)
  9. `+ Eklenti Sekmeleri` (`domain.tabs` slotu — ör. WordPress, Git Deploy, Cache, Tunnel)

### 6.3. Akıllı Web Dosya Yöneticisi
- **Üst Araç Çubuğu:** Tıklanabilir dizin yolu (Breadcrumb) + `[+ Yeni Dosya]` `[+ Klasör]` `[↑ Yükle]` `[Ara]`.
- **Sürükle-Bırak Yükleme:** Tüm tablo alanı dosya bırakma bölgesidir; yükleme ilerlemesi sağ alt Job Dock'ta görünür.
- **Sağ Tık Bağlam Menüsü (Context Menu):** Düzenle, İndir, Yeniden Adlandır, Sıkıştır (Zip), Çıkar (Unzip), İzinler (ACL/Chmod), Yolu Kopyala, Sil.
- **Çoklu Seçim Alt Barı:** Birden fazla dosya seçilince alttan yüzen aksiyon çubuğu çıkar (`3 öğe seçildi: [Zip] [Taşı] [Sil]`).
- **Dahili Kod Editörü:** Drawer veya tam ekran modalda syntax highlighting (`CodeMirror` / `Monaco`), `Ctrl+S` ile anında kayıt.

### 6.4. Eklenti Yöneticisi & Mağazası (WordPress Deneyimi)
- **Üst Sekmeler:** `Kurulu Eklentiler (6)` | `Eklenti Mağazası` | `Güncellemeler (1)` + sağda `[.zip Yükle]`.
- **Kart / Liste Görünümü:** Her eklentide resmi/topluluk rozeti, çalışma tipi (`Sandbox` / `İzole Süreç`), tek tık **Aktif/Pasif Switch**, **`Ayarlar` (Drawer)** ve **`Kaldır` (Modal — veri temizleme seçeneğiyle)**.
- **İzin Onay Modalı:** Yeni eklenti kurulurken talep ettiği izinler sade Türkçe/İngilizce açıklamalarla listelenir (ör. *"DNS kayıtlarını okuyup düzenleyebilir"*, *"Dış API'ye istek atabilir: api.telegram.org"*).

### 6.5. İlk Kurulum Sihirbazı & Tek Tuşla Kaldırma Ekranı
- **Kurulum Sihirbazı (3 Hızlı Adım):**
  1. Dil (`Türkçe / English`) + Tema + Admin hesabı & 2FA önerisi.
  2. Profil Seçimi: **Hafif Web** *(Caddy + PHP/Node + Dosya)* | **Tam Hosting** *(+ DNS, Mail, MariaDB, SFTP, Yedek)* | **Özel Seçim** (tek tek işaretle).
  3. Canlı kurulum ilerleme ekranı ve bitişte tek tıkla panele giriş.
- **Kaldırma Ekranı (Ayarlar → Sistem Yaşam Döngüsü):**
  - `install-manifest.json` içeriğini şeffafça listeler (*"Kaldırılacaklar: 4 servis, 5 firewall kuralı, 1 klasör"*).
  - Checkbox: `[x] Müşteri sitelerini ve veritabanlarını C:\TulparOS-Backup\ içine yedekle`.
  - Onay kutusuna `TULPAR-KALDIR` yazdırarak güvenli tek tık temizlik.

---

## 7. Klavye Kısayolları, Erişilebilirlik ve Performans Kuralları

### 7.1. Klavye Kısayolları (Power-User Hızı)
- `Ctrl + K` (macOS `Cmd + K`) → Global Komut Paleti & Arama
- `Esc` → Açık Drawer / Modal / Popover kapat
- `G` ardından `H` → Kontrol Merkezi (Home)
- `G` ardından `D` → Domainler
- `G` ardından `U` → Kullanıcılar / Müşteriler
- `G` ardından `S` → Servisler
- `G` ardından `P` → Eklentiler
- `?` → Kısayol yardım modalı

### 7.2. Hız ve Algılanan Performans
- **Skeleton Loading:** Sayfa geçişlerinde boş beyaz/siyah ekran veya zıplayan düzen (layout shift) yerine içerik şekline uyan ince skeleton iskeletleri.
- **TanStack Query Akıllı Önbellek:** Sekmeler arası geçiş anında (`0ms`) eski önbellekten çizilir, arkada sessizce güncellenir.
- **Büyük Tablolarda Sayfalama & Anlık Filtre:** 500+ domain veya 1000+ DNS kaydı olan sunucularda donma olmadan hızlı filtreleme.
- **Erişilebilirlik:** Tüm butonlarda `aria-label`, klavye `Tab` navigasyonu, net `:focus-visible` halkası, `prefers-reduced-motion` desteği.
- **Tam Responsive:** Telefondan/tabletten acil durumda servis yeniden başlatma, site askıya alma ve log okuma sorunsuz çalışır (sidebar mobil drawer'a dönüşür).

---

## 10. Global Form & Etkileşim Bileşenleri Standardı (`web/src/components/UI.tsx`)

Panel genelinde tutarlı kullanıcı alışkanlığı ve modern görünüm için tüm ekranlar aşağıdaki ortak global bileşen ve CSS kurallarını kullanır; **ham tarayıcı `<select>` veya düz şifre input'u yasaktır**:

- **Genel `<Modal />`:** Ortalanmış dialog, cam efektli arka plan (`backdrop-filter: blur(4px)`), ikonlu başlık + alt açıklama, kaydırılabilir gövde, sabit alt aksiyon şeridi, `Esc` ve dış tıklama ile kapanma (`createPortal`).
- **Aranabilir Global `<Select />`:** Tüm açılır listelerde dahili Türkçe uyumlu canlı arama kutusu, klavye navigasyonu (`↑`/`↓`/`Enter`/`Esc`), alt açıklama ve rozet (`badge`) desteği, `createPortal` ile Modal/Tablo içinde taşmadan otomatik yukarı/aşağı konumlanma.
- **Minimalist `?` `<InfoTip />` & `<FieldLabel />`:** Teknik kavramların yanında 15px `?` rozeti; hover ve odaklanmada ekran kenarından taşmadan açıklayıcı ipucu gösterir.
- **`<PasswordInput />` & `<ToggleSwitch />` & Özel Checkbox:** Şifre alanlarında göz ikonuyla göster/gizle, tüm form kontrollerinde tutarlı `38px` (`33px` compact) yükseklik, yumuşak odak halkası (`0 0 0 3px var(--accent-soft)`) ve özel stilize edilmiş checkbox'lar.
- **History API URL Yönlendirmesi (`web/src/router.ts`):** Tüm menü, domain alt sayfaları (`/domains/<domain>`) ve sekmeler (`?tab=...`) tarayıcı URL geçmişi ve `F5` yenileme ile tam senkronizedir.
