# TulparOS v0.6.0 sonrası doğrulama ve geçiş notları

İnceleme tabanı [c6aa473](https://github.com/ysfkarakaya/tulparos/commit/c6aa4736a2f4fa676710d3c53dbb35569645f910). Bu liste 28 bulgunun koddaki karşılığını ve test sınırlarını gösterir. Dalın geçerli doğrulama sonuçları [GitHub Actions](https://github.com/ysfkarakaya/tulparos/actions?query=branch%3Afix%2Fproduction-readiness) üzerinde commit bazında tutulur.

## Dalı ayrı bir ortamda deneme

Go, Node.js 22.13+ ve Git olan bir ortamda boş çalışma dizini kullanın.

```bash
git clone --branch fix/production-readiness --single-branch https://github.com/ysfkarakaya/tulparos.git
cd tulparos
cd web && npm ci && npm test && npm run build && cd ..
go test ./...
go run ./cmd/tulpar serve --dev --sandbox --host 127.0.0.1 --port 9090 --data-dir .dev-data
```

Tarayıcıda [yerel paneli](http://127.0.0.1:9090) açın. Tek satırlık yayımlanmış sürüm kurucuları bu dalı almaz. Yerel Go testleri harici motorlar eksikse bazı senaryoları atlar. CI içindeki `integration` işi beklenen beş testin her biri için başarı kaydı arar.

## Mevcut sunucuyu geçirmeden önce

1. Hizmetlerin tutarlı veri kopyasını, kurulu sürümü, manifesti ve kasa anahtarını bağımsız ve erişimi sınırlı bir ortamda koruyun. Tek başına site arşivi tam sunucu kurtarması sağlamaz. `--keep-data` ile kaldırma, kopya doğrulandıktan sonra kurulumu siler. Düzenli yedek almak için kaldırma komutunu kullanmayın.
2. Şema 026 ve 027 geçişlerini mevcut verinin bir kopyasında deneyin. Önceki global DDNS ayarı kendiliğinden çalışmaz. İstenen her alan adı için yeniden etkinleştirin. Yerel adres NAT arkasında genel IP’den farklı olabilir.
3. Eski kuyruk satırlarında özgün ileti yoksa yeniden gönderim engellenir. Kesinti anında gönderim sonucu belirsiz kalan bir öğeyi tekrar göndermeden önce SMTP kayıtlarını kontrol edin. SMTP kabulü alıcının gelen kutusuna teslim garantisi vermez.
4. Yeni panel hizmeti yalnızca geri döngü adresinde dinler. Mevcut hizmetin bağlandığı adresi ayrıca inceleyin. Uzak erişim için [SSH tüneli yönergesini](../README.md) kullanın.
5. Yükseltmeden sonra hizmeti kontrollü biçimde yeniden başlatın. Sağlık yanıtındaki sürüm, veritabanı ve kasa durumunu kontrol edin. Başarısızlıkta hizmeti durdurup önceki ikili dosya ve onunla uyumlu veri kopyasını birlikte değerlendirin. Geçiş sonrası yazılmış veriyi eski kopyayla otomatik olarak ezmeyin.

## Bulgular ve kontroller

| No | Uygulanan değişiklik | Doğrulama veya sınır |
|---|---|---|
| 01 | Kurulum içi ve mevcut yedek hedefleri reddedilir. | `TestKeepDataIndependentAndComplete` |
| 02 | Yönetilen servisler kopya öncesi durdurulur. Veriler, yapılandırma, siteler, eklentiler ve çalışma ortamları dosya bazında doğrulanır. | İki örnek site ve veri dosyaları. Harici depolar ve çalışan posta sunucusu ayrıca sınanmalı. |
| 03 | Yükleme ve düzenleme, tamamlanmış geçici dosyayı hedefe taşır. | `TestAtomicReplacement` kesinti ve boyut aşımı |
| 04 | ZIP ve TAR üyelerinin ilan edilen boyutu ve okunan baytlar denetlenir. | Üye başına koruma. Çok dosyalı arşivin tamamı tek işlem değildir. |
| 05 | DDNS seçilen alanın @ ve www A kayıtlarını hedefler. | İkinci alanın kayıtları ve aralık kontrolü |
| 06 | Yeni panel yerel adreste başlar. Yeni dış panel kuralı açılmaz. | Windows ve Ubuntu çekirdek kurulumları. Harici TLS ayrıca yapılandırılır. |
| 07 | Panel seçimi ilk siteden bağımsız tutulur. | Node testleri ve Chromium |
| 08 | Tam panel ve snapshot arşivlerine kayıtlı SQL dökümleri eklenir. | Panelde yalnız veritabanı kapsamı SQLite içindir. Ayrı site SQL geri yüklemesi MariaDB ve PostgreSQL ile sınanır. |
| 09 | Restic silmede `forget` çalışır. Silme başarısızsa indeks kaydı korunur. | Yerel hata ve geçici Restic deposu. Fiziksel alanın boşalması için depo bakım ilkesi geçerlidir. |
| 10 | MIME ve alıcılar şifrelenir. Başarılı SMTP kabulü kuyruk sonucunu belirler. | `TestQueueSMTPAcceptance` ve `TestDurableMailRetry` |
| 11 | İki webmail akışı dış alıcıları tek kayıt üzerinden işler. | Gerçek dış sağlayıcı ile uçtan uca deneme ayrıca gerekli. |
| 12 | IMAP araması sunucuda yapılır, UID sonuçları sayfalanır. | 85 UID ile sayfa sınırları. Canlı IMAP sunucusu ayrıca sınanmalı. |
| 13 | Zamanlayıcı yerel IPv4 ve alan adı bazlı aralığı kullanır. | Geçersiz adres reddi ve işlem sonucu kaydı |
| 14 | Motor hatasında panel ayar değişikliği geri alınır. | Kayıt korunumu ve iki motorda parola değiştirme |
| 15 | Yapılandırılmamış veya desteklenmeyen canlı motora başarı dönülmez. | Gerçek oluşturma, bağlantı, silme ve kaynak kullanıcıyı koruyan SQL geri yüklemesi |
| 16 | Caddy doğrulama ve yeniden yükleme hataları API’ye iletilir. Eski dosya korunur. | Linux sahte Caddy testi. Yeni alan kaydı hata sonrası düzeltme için kalabilir. |
| 17 | PHP ayar dosyası ve SQL kaydı birlikte denetlenir. | Yazılamayan hedef ve PHP 8.2/8.4 senaryoları |
| 18 | Alan adı ve hesap silme ortak kalıcı temizlik listesine yazılır. | Caddy ve DNS dosyaları yeniden denenir. Müşteri dosyaları korunur. |
| 19 | Posta ve SFTP sağlayıcı hatalarında panel kaydı korunur. | Yerel HTTP test sunucusuyla 503, 404 ve 204 |
| 20 | Kurulu bileşenlerin yönetim parolaları kasadan alınır. Eşleştirilemeyen bilgilerde kurulum durur. | `TestBootstrapReusesCredentials` |
| 21 | Aday sürüm ayrı veri dizininde başlatılır, sağlık ve sürüm denetlenir. Eski ikili dosya saklanır. | İki işletim sisteminde aday süreç, başarısız sağlık kontrolü, ikili dosya geri dönüşü ve SQLite bütünlük testi. Çalışan üretim hizmetinde geçiş ayrıca sınanmalı. |
| 22 | ARM64 betiği mevcut MariaDB hizmetini durdurmaz veya devre dışı bırakmaz. | Gerçek ARM64 hizmetiyle saha testi açık. |
| 23 | Geçersiz profil ve dolu kurulum kökü envanter yazımından önce reddedilir. | İkinci kurulum ve önceki verilerin korunması |
| 24 | Sistemden sağlanan MariaDB için kısa işaretçi SHA-256 gibi kesilmez. | ARM64 emülasyonunda CLI ve örnek çalıştırılabilir dosya |
| 25 | Cron takvim denetimi, dört eşzamanlı iş, sınırlı çıktı ve gecikmiş dakikaları tarama eklenir. | En çok 60 dakikalık telafi. Kalıcı dağıtık görev kuyruğu bulunmuyor. |
| 26 | i18next 26.3.4 sürümüne sabitlenir, npm taraması orta seviyede de durur. | Temiz kurulum, derleme, dil dosyaları ve bağımlılık kontrolleri |
| 27 | Tam profil indirme, özet doğrulama, yapılandırma, veri koruma ve kaldırma CI kapsamındadır. | Tam profil sandbox kullanır. Çekirdek hizmeti geçici Windows ve Ubuntu makinelerinde gerçekten kurulur. |
| 28 | Desteklenen profil örnekleri, ağ davranışı ve yerel erişim belgelenir. | Harici IP sorgusu kaldırıldı. PHP paket adresi ve FrankenPHP özetleri yenilendi. |

## Saha doğrulaması

Canlıya geçiş için ayrılmış bir sunucuda iki müşterinin dosyalarını, veritabanı satırlarını ve posta içeriklerini bağımsız kopyadan geri getirin. Eski sürümden geçişi ve geri dönüşü aynı verinin kopyasında sınayın. Gerçek Stalwart, SFTPGo, IMAP, Cloudflare ve varsa Google Drive bağlantılarında işlemleri kendi sağlayıcı kayıtlarıyla karşılaştırın. Bu adımlar için CI örnekleri veya durum kodları tek başına yeterli kanıt sağlamaz.
