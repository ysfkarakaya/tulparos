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
