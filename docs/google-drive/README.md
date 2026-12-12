# Google Drive ve yedek yönetimi

Yönetici hesabıyla **Eklentiler → Eklenti Mağazası → Google Drive** yolunu izleyin. İzinleri inceleyip eklentiyi etkinleştirin. Kurulu Eklentiler altında Ayarlar'a veya Yedekler sayfasındaki Google Drive düğmesine basın.

Aşağıdaki ekran görüntüleri geçici TulparOS test ortamından alındı. Google bağlantısından sonraki hesap, klasör ve aktarım geçmişi örnek verilerle gösteriliyor. Bu görüntüler canlı Google aktarımı kanıtı değildir.

## 1. Mağaza ve kurulum

![Mağaza](drive-store.webp)

1. [Google Cloud Console](https://console.cloud.google.com/) üzerinden bir proje seçin. [Drive API](https://console.cloud.google.com/apis/library/drive.googleapis.com) hizmetini etkinleştirin.
2. [Hedef kitle ve test kullanıcılarını](https://console.cloud.google.com/auth/audience) ayarlayın. Harici ve Testing durumundaki projelerde Drive izniyle verilen yenileme tokeni 7 gün sonra sona erebilir. [Google token süreleri](https://developers.google.com/identity/protocols/oauth2#expiration)
3. [OAuth istemcileri](https://console.cloud.google.com/auth/clients) sayfasında Web uygulaması oluşturun. Panelin gösterdiği yönlendirme adresini değiştirmeden kaydedin. Örnek görüntüdeki adres yalnızca test ortamına aittir. İnternete açık panelde HTTPS kullanın.
4. İstemci kimliğini ve gizli anahtarı yalnızca paneldeki alanlara girin. **Google ile bağlan** düğmesiyle hesabınızı seçin. Panel oturumunu açık tutun ve 10 dakika içinde onayı tamamlayın. Uygulama drive.file izni ve çevrimdışı erişim ister.
5. Alternatif olarak aynı OAuth istemcisine ait mevcut bir yenileme tokeni girebilirsiniz. İzin iptal edilirse yeniden bağlanın.

![Bağlantı](drive-connect.webp)

<details><summary>Mevcut token ile bağlantı</summary>

![Elle token girişi](drive-token.webp)

</details>

## 2. Hesap ve token yönetimi

Bağlantıyı test etmek depolama bilgisini de sorgular. Erişim tokeninin bitmesine iki dakikadan az kaldığında bir sonraki Drive işleminde yenileme yapılır. Bağlantıyı kesmek yerel yetki bilgilerini siler. Google iznini kaldırmak Google tarafındaki yetkiyi de iptal eder. Eklentiyi pasifleştirmek otomatik kopyalamayı durdurur. Eklentiyi kaldırmak kasadaki bağlantıyı siler. Drive dosyaları korunur.

![Örnek hesap](drive-account.webp)

## 3. Hedef klasör ve otomatik aktarım

Yeni bir klasör oluşturun veya uygulamanın erişebildiği klasörlerden birini seçin. Tüm arşivi tek seferde aktarmak için otomatik kopyalamayı açmak yeterli değildir. Otomatik kopyalama etkinleştirme zamanından itibaren oluşan yerel ZIP kayıtlarını dakikada bir, birer birer işler. Bir domain seçebilir veya panel arşivlerini de kapsayan tüm kayıtları seçebilirsiniz. Mevcut yedekleri tek tek gönderebilirsiniz. Yedek oluşturma takvimi ayrı yönetilir.

![Örnek aktarım ayarları](drive-sync.webp)

Panel kasası OAuth bilgilerini şifreler. ZIP arşivlerine ayrıca parola veya istemci tarafı şifreleme eklenmez. Drive hedefinin paylaşım ayarlarını kontrol edin. Restic deposundaki uzak snapshot'lar bu aktarımın kapsamı dışındadır.

## 4. Kopyayı geri alma

Drive kopyaları sekmesi bu kurulumda kaydedilmiş son 500 aktarımı gösterir. Dosya boyutu ve SHA-256 eşleşirse **Yerel kopya al** işlemi Yedekler listesine yeni bir kayıt ekler. Dosyayı siteye uygulamak için ayrıca **Geri Yükle** onayı gerekir. Panel veritabanı kaybolmuşsa kopya kayıtları da kaybolur. Bu ekran Drive'da bağımsız bir felaket kurtarma taraması yapmaz.

![Örnek aktarım geçmişi](drive-copies.webp)

![Yedekler](drive-backups.webp)

## 5. Mobil kullanım

| Yedekler | Aktarım ayarları |
|---|---|
| ![Mobil yedekler](drive-backups-mobile.webp) | ![Mobil aktarım](drive-mobile.webp) |

## 6. Domain geri yükleme

Mevcut site dosyaları için önce doğrulanmış bir yerel dosya kopyası oluşturulur. Aynı adlı dosyalar değiştirilir. Arşivde yer almayan dosyalar silinmez. SQL aktarımı ayrı değerlendirilir ve elle aktarılması gereken dosyalar sonuçta belirtilir. Panel arşivleri tek bir domaine uygulanamaz.

| Onay | Geçici ortamda işlem sonucu |
|---|---|
| ![Geri yükleme onayı](restore-confirm.webp) | ![İşlem sonucu](restore-finish.webp) |

## Kopyayı yeniden denetleme

Drive kopyaları sekmesinde **Drive’da denetle** ile Google’ın bildirdiği boyut ve SHA-256 değeri, ilk yükleme kaydıyla karşılaştırılır. Bu işlem arşivi indirmez. Son kontrol zamanı ile sonuç hesap ve dosya bazında saklanır. Dosya bulunamadığında erişim yetkisi kaybolmuş da olabilir. Geçici API hatası önceki sonucu değiştirmez. Panel otomatik olarak yeni kopya oluşturmaz veya silmez.

Örnek ekranlar simüle edilmiş sağlayıcı yanıtıyla sandbox ortamında alınmıştır. Gerçek hesap doğrulaması bekliyor.

![Drive denetimi](copy-desktop.webp)
![Mobil denetim](copy-mobile.webp)
