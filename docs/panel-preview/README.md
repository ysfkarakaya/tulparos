# Panel karşılaştırması

Görüntüler Chromium’da geçici sandbox verileriyle alındı. Ölçüm değerleri, sunucu adı ve geçici dizinler oturumdan oturuma değişebilir. Solda main dalının f28ae6d sürümü, sağda tasarım dalı yer alıyor. Büyük görmek için görsele tıklayın.

| Önce | Sonra |
|---|---|
| ![Önceki kontrol merkezi](oldoverview1440dark.webp) | ![Yeni kontrol merkezi](overview1440dark.webp) |
| ![Önceki hesaplar](oldaccounts1440light.webp) | ![Yeni hesaplar](accounts1440light.webp) |
| ![Önceki domainler](olddomains1400light.webp) | ![Yeni domainler](domains1400light.webp) |

## Satır işlemleri

![Domain menüsü](menudomains1400light.webp)

## Dar ekranlar

| Hesaplar | Domainler | Paketler |
|---|---|---|
| ![Hesap kartları](accounts390light.webp) | ![Domain kartları](domains390dark.webp) | ![Paket kartları](packages390light.webp) |

## Domain Hub ve Güvenlik Merkezi · 13 Aralık 2026

| Masaüstü | Mobil |
|---|---|
| [Domain Hub · açık](hub-light.webp) · [koyu](hub-dark.webp) | [Genel bakış](hub-mobile.webp) |
| [Giriş kalkanı ve Telegram](shield-dark.webp) | [Güvenlik sekmeleri](shield-mobile.webp) |
| [Mobil DNS kayıtları](hub-dns.webp) | [Mobil yedekler](hub-backups.webp) |

### Doğrulama

- Geçici veri dizininde `--dev --sandbox --port 9090` ile Chromium üzerinden 320, 390, 768, 1024 ve 1440 px genişlikte 10 Domain Hub bölümü kontrol edildi. Güvenlik sekmeleri ve TulparOS sayfası da 320, 390, 768 ve 1440 px genişlikte denendi.
- DNS rehberinin açılıp kapanması, IPv4 girişinin doğrulanması, şablon uygulama, DNS araması, sonuçsuz arama, yerel yedek oluşturma ve son başarılı yedek tarihi kontrol edildi. SSH alt sekmesinde yenileme, alan adı değişimi ve tarayıcı geçmişi sınandı. Veritabanı listesi için geçici HTTP 503 yanıtı ve yeniden deneme denendi.
- `npm run build` ve `go test -count=1 ./...` geçti. `TestDomainTemplateIPv4` geçersiz adresleri ve şablonun A ile SPF kayıtlarını sınar. Adres göndermeyen eski istemciler sunucu ayarını kullanmaya devam eder.
- Genel bakış paneldeki yapılandırmayı gösterir. Dış DNS yayılımı, herkese açık HTTPS erişimi, gerçek Cloudflare tüneli ve uzak depolama bu testin kapsamı dışındadır.

## Veritabanı bağlantıları ve alt domain PHP seçimi

[Genel liste](dbmain.webp) · [Domain Hub](dbhub.webp) · [Mobil](dbmobile.webp) · [Bağlantı bilgileri](dbdetails.webp) · [Alt domain PHP seçimi](phpversion.webp)

- **Veritabanları → phpMyAdmin** bölümünde yönetici, kurulu phpMyAdmin dizininin HTTPS adresini kaydeder. Alanı boş kaydetmek bağlantıyı kapatır. MariaDB satırlarındaki bağlantı yalnızca veritabanı adını iletir. Kimlik doğrulamayı phpMyAdmin yapar. Aynı sunucuyu yöneten bir kurulum kullanılmalıdır.
- Genel listede **Düzenle** ile aynı hesaba ait domain seçilebilir. Bağımsız kayıtlar domain yedeğine girmez. Domain Hub yeni kaydı seçili domaine bağlar. Ekleme, parola, erişim tercihi ve kaldırma paneldeki kaydı etkiler. SQL Gezgini kayıtlı kullanıcıyla sunucuya bağlanır ve sorguları gerçekten çalıştırır.
- Chromium ve geçici sandbox ile 320, 390, 768, 1070 ve 1440 px genişliklerde genel liste kontrol edildi. Bağlama, kaldırmayı iptal etme, SQL bağlantı hatası, filtreleme, Hub geçişi, yeni kayıt ve phpMyAdmin hedefi sınandı. Harici phpMyAdmin oturumu veya canlı SQL sunucusu kullanılmadı.
- Alt domain formunda ana domain 8.3 olarak kalırken alt domain 8.2 ile kaydedildi. Ayrı bir Linux testinde gerçek PHP-CGI 8.2 ve 8.4 ile ana domain, alt domain ve www için sürüm ve bellek sınırları kontrol edildi. Eksik sürüm HTTP 503 döndürdü. Test için TULPAR_PHP_TEST_DIR altında php/8.2/php-cgi ve php/8.4/php-cgi bulunmalıdır.
- Dahili PHP çalıştırma yöneticiye ait domainlerle sınırlıdır. Windows FastCGI portları ayrıldığı için önceki Caddy site yapılandırmaları yeniden üretilmelidir. Windows FastCGI ve Linux FPM ile gerçek sunucu testi açıktır.
- Yerelde npm run build ve go test -count=1 ./... geçti. API testleri yönetici yetkisini, adres doğrulamayı ve hesaplar arası eşleştirme engelini kapsıyor.

## Webmail

[Masaüstü](webmail.webp) · [Mobil](webmailmobile.webp)

- Genel E-posta veya Domain Hub → E-Posta bölümünde posta kutusunun yanındaki **Webmail** düğmesini kullanın. Sunucu yöneticisi TulparOS sürecinde `TULPAR_JMAP_ORIGIN` değerini posta sunucusunun HTTPS kök adresine ayarlar. Örnek değer `https://mail.example.test` şeklindedir. Paneli HTTPS üzerinden kullanın.
- Sunucu aynı adreste `/.well-known/jmap` ile oturum bilgisini ve JMAP API adresini sunmalı, HTTPS üzerinden Basic kimlik doğrulamasını desteklemelidir. Yönlendirme takip edilmez. Sandbox sadece yerel döngü adreslerine izin verir.
- Etkin panel kaydına karşılık gelen posta hesabı sunucuda da bulunmalıdır. Girişte posta sunucusunun parolası kullanılır. Panel bu hesabı otomatik açmaz. Şifreli oturum bilgisi yalnızca açık penceredeki bellekte tutulur ve 15 dakika geçerlidir.
- Gelen kutusu ve gönderilenler sayfa başına 25 ileti gösterir. Metin araması, okunma durumu, tek alıcıya yeni ileti ve yanıt desteklenir. Gönderim için aynı adresle tanımlı kimlik, taslaklar ve gönderilenler klasörleri gerekir. Saatlik sınır Webmail üzerinden yapılan gönderim denemelerine uygulanır. Sunucunun kabulü alıcıya teslim edildiği anlamına gelmez.
- Metin bölümü başına en fazla 256 KiB gösterilir. Ekler ve tam HTML görüntüleme için harici istemci gerekir. Tarayıcıda yarım kalan metin kalıcı olarak saklanmaz.
- Yerel HTTPS JMAP benzetimi ve geçici panelle okuma, arama, yanıt, gönderim sınırı ve mobil yerleşim denendi. Go testleri hatalı parola, reddedilen gönderim, panel yetkisi, geçersiz oturum ve kota kontrollerini kapsar. Canlı Stalwart hesabı ve internet üzerinden teslimat sınanmadı.
