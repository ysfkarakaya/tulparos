# TulparOS Katkı Rehberi (Contributing)

TulparOS açık kaynak bir projedir ve tüm katkılara açıktır.

## Başlamadan Önce
1. Mimari sınırları ve 10 değişmez anayasa kuralını görmek için [plan.md](./plan.md) dosyasını okuyun.
2. Arayüz değişikliği yapacaksanız [design-system.md](./design-system.md) kurallarına (Dark-First token'lar, Drawer/Modal/Tab matrisi, `tabular-nums`, `tr`/`en` i18n) mutlaka uyun.
3. İşletim sistemine özel kodları (`*_windows.go`, `*_linux.go`) yalnızca `internal/osadapter/` içine yazın.
4. Çekirdeğe gömülen yeni bağımlılıkların `Apache-2.0`, `MIT`, `BSD` veya `MPL-2.0` uyumlu olduğundan emin olun.

## Pull Request Kontrol Listesi
- [ ] Yapılan özellik canlı Sandbox ortamında uçtan uca test edildi ve tespit edilen tüm hatalar ayıklandı (**Test & Hata Ayıklama Kapısı**).
- [ ] `go test ./...` tüm testler geçiyor.
- [ ] `cd web && npm run build` hatasız derleniyor.
- [ ] Yeni UI metinleri hem `tr.json` hem `en.json` dosyalarına eklendi.
- [ ] Sisteme dokunan yeni bir bileşen varsa `install-manifest.json` kaydı ve temiz kaldırma adımı eklendi.
- [ ] GitHub Actions (`windows-latest` ve `ubuntu-latest`) pipeline'ı yeşil geçiyor.
