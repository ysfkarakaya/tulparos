# TulparOS geliştirme sırası

Bu liste 12 Aralık 2026 tarihli kapsamı izler. Yeni bir başlığa başlamadan önce mevcut uygulamayı ve testleri kontrol et. Tamamlanan her adımı doğrulama yöntemiyle kaydet. Gerçek hesap, sunucu ve işletim sistemi gerektiren kontrolleri yerel testlerden ayrı izle.

## 1. Mevcut işlevleri tamamlama

- [x] Takvim çalıştırma, aynı dakika için tek kayıt, doğrulanmış kopyadan sonra takvim bazında yerel temizleme, duraklatma ve sürdürme.
- [x] İsteğe bağlı periyodik HTTP/SSL kontrolü ve kesinti sonrası iyileşme bildirimi. Zamanlama testi yerel sahte HTTP yanıtları kullanır.
- [ ] Canlı Restic saklama testi, uzak kopya takibi, manuel doğrulama ve zamanlanmış kurtarma provası.
- [ ] MariaDB ve PostgreSQL için ayrı içe aktarma yolları, boş sunucuda doğrulama. Gerçek Google Drive, S3, R2 ve SFTP aktarım testleri.
- [ ] Mail sunucusu hesap eşitleme, gerçek DKIM anahtarları ve dış DNS doğrulama.
- [ ] WordPress ayarlarının siteye uygulanması ve Git dağıtımında önceki sürüme dönüş.

## 2. Yedekleme ve kurtarma

- [x] Arşiv gezgini, dosya ve klasör seçimi, yalnız veritabanı, farklı domaine yükleme ve çakışma önizlemesi.
- [ ] Artımlı arşivleme, istemci tarafı şifreleme, anahtar kurtarma, Telegram ve e-posta raporları.
- [ ] Temiz kurulumdan paneli kurtarma, uzaktaki kopyaları yeniden keşfetme, eski sunucu olmadan kurtarma provası.
- [ ] OneDrive, Dropbox, Backblaze B2, Hetzner Storage Box, WebDAV ve Synology NAS hedefleri.

## 3. Sunucu yaşam döngüsü

- [ ] Windows ve Linux gerçek kurulum, yükseltme ve kaldırma testleri. Servisler, kota ve izinler için platform matrisi.
- [ ] İki sistem arasında uyumluluk raporu ve site taşıma. Dosya, SQL, PHP, DNS, SSL, görev ve izin aktarımı.
- [ ] İmzalı kararlı ve beta güncellemeler, sürüm notları, ön yedek, sağlık kontrolü ve otomatik geri dönüş.
- [ ] Tüm proje türlerinde klonlama. Dosya, site, veritabanı, e-posta ve hesaplar için 7/15/30 gün saklamalı çöp kutusu.

## 4. Koruma ve kaynaklar

- [ ] ClamAV, karantina, dosya değişikliği ve bütünlük takibi, site bazlı WAF ve bölgesel politikalar, olay zaman çizelgesi.
- [ ] Domain bazlı CPU, RAM, disk, I/O, trafik, ziyaretçiler, PHP tüketimi ve yavaş SQL. 24 saat, 7 ve 30 gün görünümleri ve anormallik bildirimleri.

## 5. Geliştirme araçları

- [ ] Composer, npm, pip, .env, Artisan, kuyruklar, Supervisor, Redis, OPcache, site bazlı PHP hata kayıtları, Git geçmişi, projede arama ve değiştirme.
- [ ] Docker ve Compose yönetimi, portlar, disk birimleri, günlükler, reverse proxy, yedekleme ve uygulama kataloğu.
- [ ] WordPress tema, eklenti ve sürüm yönetimi, deneme ortamı ve veritabanı eşitleme.

## 6. E-posta ve ticari eklentiler

- [ ] Spam, antivirüs, otomatik yanıt, catch-all, kuyruk, teslimat takibi, IMAP göçü, posta kutusu yedeği ve Roundcube.
- [ ] Abonelik yenileme ve ödeme akışı, askıya alma, destek kayıtları, bayi bakiyesi, özel fiyat, WHMCS ve Blesta.

## Zamanlayıcıların çalışma sınırları

Takvim, panel sunucusunun yerel saatini kullanır. Başlangıçta ve dakika geçişlerinde, son 24 saat içinde kaçırılmış en yeni uygun zaman işlenir. Duraklatılan takvim, yeniden açıldığı dakikadan sonraki uygun zamanda devam eder. Silinen takvimin arşivleri korunur. Elle alınan kopyalar, farklı takvimlerin kopyaları ve kurtarma öncesi dosya yedekleri otomatik temizliğe girmez. Restic için yalnız tam kimlikli kayıtlar forget ile kaldırılır, fiziksel depo bakımı ayrıca yapılır. Drive kopyalarına bu işlem uygulanmaz.

Eski tek seferlik site kontrolleri kendiliğinden dış istek üretmez. Site sahibi otomatik denetimi açar. Sandbox ortamında periyodik dış istek kapalıdır. Canlı modda kontroller yönetilen alan adını kullanır ve yönlendirme zincirini izlemez.

## Sandbox doğrulaması

12 Aralık 2026 tarihinde geçici veritabanında gerçek dakika geçişinde yeni ZIP oluştu. Chromium ile takvim duraklatma, sürdürme, ikinci takvimi ekleme ve otomatik site kontrolünü açıp kapatma sınandı. Testte her dakika çalışan kural API ile eklendi. Arayüzde hazır saat seçenekleri bulunur.

![Takvim ve ilk otomatik arşiv](panel-preview/backup-clock.webp)

![İsteğe bağlı site denetimi](panel-preview/monitor-clock.webp)

### Seçerek geri yükleme

Arşiv doğrulamasından sonra yetkili hedefi seçip dosya ve klasörleri arayın. Çakışma sayısı mevcut hedefe göre hesaplanır. Dosya yazımından önce dolu hedef için yerel dosya yedeği alınır. Bu kopya veritabanını içermez. Aktarılamayan SQL özgün arşivde kalır ve iş başarısız olarak işaretlenir. Canlı veritabanı ve uzak Restic doğrulaması bekliyor.

Sandbox ve Chromium testinde tek dosya ve klasör birlikte seçildi. Üç dosya geri yüklendi, dördüncü dosya korundu. 390 piksel genişlikte pencere taşmadı.

![Arşiv seçimi](panel-preview/browser-restore.webp)
![Mobil geri yükleme](panel-preview/browser-mobile.webp)
