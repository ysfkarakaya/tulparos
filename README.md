<p align="center">
  <img src="./tulpar-logo.png" alt="TulparOS Logo" width="380" />
</p>

# TulparOS

**TulparOS**, Windows (10/11 & Server) ve Linux (Ubuntu/Debian) bilgisayarları/sunucuları tek tuşla hafif, güvenli, modüler ve **iz bırakmadan kaldırılabilen** modern bir hosting platformuna dönüştüren açık kaynak kontrol panelidir (*Hosting Operating Layer*).

> **Durum:** Aktif geliştirme (Faz 0 — Çekirdek İskelet & Sandbox Modu)

## Temel İlkeler
- **Tek Tuşla Kur / İz Bırakmadan Kaldır (`Zero-Trace`):** Tüm dış sistem değişiklikleri `install-manifest.json` ile izlenir; `tulpar uninstall` sistemi kurulum öncesi haline döndürür.
- **Çift Platform (Windows + Linux/Ubuntu):** Tek Go çekirdeği, `OSAdapter` soyutlaması ve her iki işletim sisteminde çalışan modern taşınabilir servisler.
- **İnce Çekirdek + WordPress Tarzı Eklenti Sistemi:** Hook/Filter motoru, Tier 1 (JS/WASM Sandbox) & Tier 2 (İzole RPC Süreç) eklentiler, dinamik Frontend UI Slotları.
- **Sıfır Dış Bağımlılık:** Go + `go:embed` React/TypeScript arayüzü + CGO'suz SQLite (WAL) — hedef boşta RAM tüketimi ~20–35 MB.
- **Sıfır Telemetri (Privacy-First):** Varsayılan olarak dış sunuculara hiçbir veri gönderilmez.

## Geliştirme (Güvenli Sandbox Modu)

Geliştirme bilgisayarına (mevcut portlara, Windows servislerine veya Firewall'a) dokunmadan çalıştırmak için:

```bash
# 1. Frontend bağımlılıklarını kur ve derle
cd web && npm install && npm run build && cd ..

# 2. TulparOS çekirdeğini Sandbox modunda başlat
go run ./cmd/tulpar serve --dev --sandbox --port 9090
```

Canlı frontend HMR (Vite dev server) ile geliştirmek için iki terminalde:
```bash
# Terminal 1 (Vite HMR)
cd web && npm run dev

# Terminal 2 (Go API + Vite proxy)
go run ./cmd/tulpar serve --dev --sandbox --port 9090 --vite-url http://localhost:5173
```

## Dokümantasyon
- [plan.md](./plan.md) — Mimari Anayasa, teknik spesifikasyon ve Faz 0–5 yol haritası
- [design-system.md](./design-system.md) — UI/UX tasarım sistemi ve iş analisti ergonomi kuralları
- [AGENTS.md](./AGENTS.md) — Yapay zeka ve geliştirici hızlı bağlam rehberi
- [docs/STATE.md](./docs/STATE.md) — Güncel geliştirme durumu ve sıradaki adımlar

## Lisans
Bu proje [Apache License 2.0](./LICENSE) ile lisanslanmıştır.
