# TulparOS geliştirme sırası

Bu liste 12 Aralık 2026 tarihli kapsamı izler. Yeni bir başlığa başlamadan önce mevcut uygulamayı ve testleri kontrol et. Tamamlanan her adımı doğrulama yöntemiyle kaydet. Gerçek hesap, sunucu ve işletim sistemi gerektiren kontrolleri yerel testlerden ayrı izle.

## 1. Mevcut işlevleri tamamlama

- [x] Takvim çalıştırma, aynı dakika için tek kayıt, doğrulanmış kopyadan sonra takvim bazında yerel temizleme, duraklatma ve sürdürme.
- [x] İsteğe bağlı periyodik HTTP/SSL kontrolü ve kesinti sonrası iyileşme bildirimi. Zamanlama testi yerel sahte HTTP yanıtları kullanır.
- [x] Geçici yerel Restic deposunda saklama testi, manuel doğrulama ve site yedeklerinin zamanlanmış dosya kurtarma provası.
- [x] Drive kopyalarında isteğe bağlı boyut, SHA-256 ve erişim takibi. Simüle edilmiş HTTP yanıtları ve Chromium ile sınandı.
- [ ] Harici Restic deposunda saklama doğrulaması.
- [x] MariaDB ve PostgreSQL için ayrı site yedeği geri yükleme yolları, boş ve geçici iki veritabanı sunucusunda doğrulama.
- [ ] Gerçek Google Drive, S3, R2 ve SFTP aktarım testleri.
- [x] Domain bazlı DKIM anahtarı, DNS şablonu ve isteğe bağlı DNS karşılaştırması.
- [ ] Mail sunucusu hesap eşitleme, imzalayıcıya anahtar bağlama, yetkili gerçek alanda DNS ve gönderilen ileti doğrulaması.
- [x] WordPress ayarlarının panelin ürettiği wp-config.php dosyasına uygulanması ve Git dağıtımında önceki sürüme dönüş.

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

## 4. Güvenlik ve zararlı yazılım taraması

- [ ] ClamAV, karantina, dosya değişikliği ve bütünlük takibi, site bazlı WAF ve bölgesel politikalar, olay zaman çizelgesi.

## 5. Domain bazlı kaynak tüketimi

- [ ] Domain bazlı CPU, RAM, disk, I/O, trafik, ziyaretçiler, PHP tüketimi ve yavaş SQL. 24 saat, 7 ve 30 gün görünümleri ve anormallik bildirimleri.

## 6. Geliştirici merkezi

- [ ] Composer, npm, pip, .env, Artisan, kuyruklar, Supervisor, Redis, OPcache, site bazlı PHP hata kayıtları, Git geçmişi, projede arama ve değiştirme.

## 7. Mail Center Pro

- [ ] Spam, antivirüs, otomatik yanıt, catch-all, kuyruk, teslimat takibi, IMAP göçü, posta kutusu yedeği ve Roundcube.

## 8. Docker yönetimi

- [ ] Docker ve Compose yönetimi, portlar, disk birimleri, günlükler, reverse proxy, yedekleme ve uygulama kataloğu.

## 9. Gelişmiş WordPress Toolkit

- [ ] WordPress tema, eklenti ve sürüm yönetimi, deneme ortamı ve veritabanı eşitleme.

## 10. Hosting satış ve abonelik sistemi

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

### Kurtarma provası

Geri Yükle penceresindeki **Kurtarma provası** tüm site arşivini geçici bir dizine açar, boyutları ve CRC32 değerlerini diskten tekrar okur. Siteye yazmaz, SQL çalıştırmaz. Geçici diskte açılmış arşiv için yeterli alan gerekir. Panel yedekleri yalnız bütünlük kontrolünü destekler.

- `POST /api/v1/backups/{id}/verify` arşivi okur ve doğrular.
- `POST /api/v1/backups/{id}/rehearse` site provası yapar. Sonuç iş geçmişine kaydedilir.
- Sunucu ortamında `TULPAR_BACKUP_DRILL=1` her zamanlanmış site yedeğinden sonra prova yapar. Prova başarısızsa o çalışmada eski kopyalar temizlenmez. Ek disk kullanımı ve uzak indirme nedeniyle varsayılan olarak kapalıdır.

Go testleri, arayüz derlemesi, Chromium sandbox denemesi ve Restic 0.14.0 ile iki yedekten birini saklama testi geçti. Uzak hizmete bağlanılmadı.

![Masaüstü](panel-preview/drill-desktop.webp)
![Mobil](panel-preview/drill-mobile.webp)

### Site yedeklerinde veritabanı kurtarma

Yeni yedekler motoru ZIP kaydında belirtir. MariaDB için SQL, PostgreSQL için pg_dump özel biçimi (.pgdump) kullanılır. Geri yükleme, hedef domain sahibine ait eşleşen veritabanı kaydındaki kullanıcıyla yeni bir restore_ veritabanı oluşturmaya çalışır. Kaynağın üzerine yazılmaz ve sitenin bağlantısı değişmez. Başarıdan sonra yeni veritabanı panele kaydedilir.

Motoru belirsiz eski SQL, eşleşmeyen domain, sandbox modu, eksik istemci veya yetersiz oluşturma yetkisi durumunda aktarım bekler. Yönetici hesabıyla yeniden denenmez. Oluşturmadan sonra aktarım başarısız olursa kısmi veritabanının adı sonuçta gösterilir. Otomatik silme yapılmaz. Bu işlem tüm sunucuyu sıfırdan kurmaz.

İzole Linux test ortamında `bash scripts/test-backup-sql.sh` çalıştırıldı. Test yerel geçici MariaDB 11.8.9 ve PostgreSQL 17.12 örnekleri açar ve kapatır. Her iki motorda yedekteki 42 yeni kopyaya aktarıldı, kaynaktaki 99 korundu. Farklı domain ve sandbox denemeleri beklemeye alındı. Prova veritabanı çalıştırmadan bir döküm saydı. Test için iki motorun araçları PATH içinde olmalıdır.

### DKIM ve posta sağlığı

DNS şablonu uygulanırken özel default TXT veya CNAME kaydı yoksa domain için RSA 2048 anahtarı oluşturulur. Özel anahtar panel kasası ile şifrelenir. Önceki örnek değer şablon yeniden uygulandığında değiştirilir. BIND çıktısında uzun TXT kaydı bölünür. Paneldeki durum sadece yerel anahtar biçimini bildirir.

**DNS’te doğrula** sistem çözümleyicisinden seçilen TXT kaydını sorgular. Sandbox dışarıya DNS sorgusu göndermez. DNS eşleşmesi Stalwart imzalama veya teslimat kanıtı değildir. RBL sorgusu olmadan temiz sonucu gösterilmez.

Go testlerinde anahtar çifti, tekrar uygulama, özel kayıt koruması, DNS eşleşmesi, uyuşmazlık, çoklu kayıt, eksik kayıt ve zaman aşımı denetlendi. Chromium sandbox ekranları aşağıdadır.

![E-posta sağlığı](panel-preview/mail-desktop.webp)
![Mobil e-posta sağlığı](panel-preview/mail-mobile.webp)

### WordPress ayarları ve Git yayını

Panelin oluşturduğu wp-config.php dosyasında WP_DEBUG ve WP_AUTO_UPDATE_CORE güncellenir. Otomatik güncelleme açıldığında küçük sürümler etkinleşir. Belirsiz veya dinamik tanımlar reddedilir. Deneme sitesi yayına alınırken canlı yapılandırma korunur. Yerel WordPress test arşiviyle kurulum, ayar değişikliği, klon ve yayına alma test edildi. PHP 8.4 ile sabit değerleri doğrulandı. Gerçek WordPress güncellemesi yapılmadı.

Git önce aynı diskte ayrı bir dizinde derlenir. Başarısız derleme ve derleme sırasında site dosyalarının değişmesi yayını durdurur. Panel son iki dosya sürümü arasında geçiş yapabilir. Değiştirilmiş dizin ve eski işlem belirteci reddedilir. Veritabanı ve derlemenin çalışma dizini dışındaki etkileri bu işlemle geri alınmaz. Dizin değişimi sırasında kısa erişim kesintisi olabilir. Sembolik bağlantı ve özel dosya içeren ağaçlar desteklenmez. Başarılı dağıtımlarda eski dizinler .tulpar-previous- önekiyle site dizini yanında kalır. Otomatik temizleme yoktur, disk kullanımı izlenmelidir.

Go testleri başarısız derleme, dosya değişikliği, eski istek ve çift yönlü dönüşü kapsar. Chromium sandbox testinde iki yerel Git sürümü yayımlandı ve panelden ilk sürüme dönüldü.

![Git dağıtımı](panel-preview/git-panel.webp)
![Mobil onay](panel-preview/git-mobile.webp)
