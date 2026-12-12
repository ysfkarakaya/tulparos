# Güvenlik Politikası (Security Policy)

## Desteklenen Sürümler
TulparOS aktif geliştirme (`0.x`) aşamasındadır. Güvenlik düzeltmeleri doğrudan `main` dalına ve en güncel sürüme uygulanır.

## Güvenlik Açığı Bildirme
Lütfen güvenlik açıklarını herkese açık GitHub Issue olarak **paylaşmayın**.

- GitHub deposundaki **Security Advisories** (*Report a vulnerability*) özelliğini kullanın.
- Açığın yeniden üretilme adımlarını, etkilenen bileşeni (Core / Agent / OSAdapter / Plugin / UI) ve mümkünse önerilen düzeltmeyi ekleyin.
- Bildirimler en geç 72 saat içinde incelenir ve doğrulanan açıklar için yama yayınlandıktan sonra koordineli açıklama yapılır.

## Temel Güvenlik İlkelerimiz
- Şifreler `argon2id`, gizli ayarlar/anahtarlar `AES-256-GCM` Secrets Vault ile korunur.
- İndirilen tüm taşınabilir servis binary'leri `catalog.lock.json` üzerinden `SHA-256` doğrulamasından geçer.
- Dosya yöneticisinde Path Traversal engeli ve eklentilerde en az yetki (least-privilege) ilkesi zorunludur.
- Varsayılan olarak sıfır telemetri (Privacy-First) uygulanır.
