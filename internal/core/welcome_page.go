package core

import (
	"fmt"
	"html"
	"strings"
)

// RenderDefaultWelcomePage generates TulparOS's modern, self-contained, zero-dependency
// default landing page for newly provisioned domains and subdomains (with optional White-Label brand name).
func RenderDefaultWelcomePage(domainName, runtimeType, runtimeVersion string, sslEnabled bool, brandOverride ...string) string {
	brandName := "TulparOS"
	if len(brandOverride) > 0 && strings.TrimSpace(brandOverride[0]) != "" {
		brandName = strings.TrimSpace(brandOverride[0])
	}
	safeBrand := html.EscapeString(brandName)
	safeDomain := html.EscapeString(strings.TrimSpace(domainName))
	rt := strings.ToUpper(strings.TrimSpace(runtimeType))
	if rt == "" {
		rt = "PHP"
	}
	rv := strings.TrimSpace(runtimeVersion)
	rtLabel := rt
	if rv != "" && !strings.EqualFold(rv, rt) {
		rtLabel = rt + " " + rv
	}
	safeRT := html.EscapeString(rtLabel)
	sslLabel := "HTTPS / TLS 1.3"
	if !sslEnabled {
		sslLabel = "HTTP"
	}

	return fmt.Sprintf(`<!doctype html>
<html lang="tr">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>%s — TulparOS</title>
  <style>
    :root {
      --bg: #070a10;
      --surface: rgba(15, 20, 30, 0.84);
      --elevated: rgba(22, 29, 43, 0.72);
      --border: rgba(148, 163, 184, 0.14);
      --border-strong: rgba(56, 189, 248, 0.34);
      --text: #f1f5f9;
      --muted: #94a3b8;
      --dim: #64748b;
      --accent: #0ea5e9;
      --accent-soft: rgba(14, 165, 233, 0.12);
      --ok: #10b981;
      --ok-soft: rgba(16, 185, 129, 0.14);
      --spark: #f59e0b;
    }
    * { box-sizing: border-box; }
    html, body {
      margin: 0;
      min-height: 100%%;
      background-color: var(--bg);
      color: var(--text);
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Inter, Roboto, Helvetica, Arial, sans-serif;
      -webkit-font-smoothing: antialiased;
    }
    body {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      padding: 32px 18px;
      position: relative;
      overflow-x: hidden;
      background-image:
        radial-gradient(64rem 34rem at 50%% -12%%, rgba(14, 165, 233, 0.18), transparent 62%%),
        radial-gradient(36rem 22rem at 85%% 108%%, rgba(245, 158, 11, 0.08), transparent 60%%),
        linear-gradient(rgba(148, 163, 184, 0.04) 1px, transparent 1px),
        linear-gradient(90deg, rgba(148, 163, 184, 0.04) 1px, transparent 1px);
      background-size: auto, auto, 38px 38px, 38px 38px;
      background-position: center top, center bottom, center center, center center;
    }
    .shell {
      width: 100%%;
      max-width: 780px;
      display: flex;
      flex-direction: column;
      gap: 16px;
      animation: fadeUp 0.5s cubic-bezier(0.16, 1, 0.3, 1) both;
    }
    @keyframes fadeUp {
      from { opacity: 0; transform: translateY(12px); }
      to { opacity: 1; transform: translateY(0); }
    }
    .topbar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 12px;
      flex-wrap: wrap;
      padding: 0 4px;
    }
    .brand {
      display: inline-flex;
      align-items: center;
      gap: 10px;
      font-weight: 700;
      letter-spacing: -0.02em;
      font-size: 15px;
      color: var(--text);
    }
    .brand-mark {
      width: 30px;
      height: 30px;
      border-radius: 8px;
      display: grid;
      place-items: center;
      background: linear-gradient(135deg, rgba(14, 165, 233, 0.22), rgba(14, 165, 233, 0.05));
      border: 1px solid var(--border-strong);
      box-shadow: 0 0 24px rgba(14, 165, 233, 0.18);
    }
    .brand-tag {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11px;
      color: var(--dim);
      font-weight: 500;
      padding-left: 8px;
      border-left: 1px solid var(--border);
    }
    .live-pill {
      display: inline-flex;
      align-items: center;
      gap: 8px;
      padding: 6px 12px;
      border-radius: 999px;
      background: var(--ok-soft);
      border: 1px solid rgba(16, 185, 129, 0.32);
      color: #34d399;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11.5px;
      font-weight: 600;
      letter-spacing: 0.03em;
    }
    .dot {
      width: 7px;
      height: 7px;
      border-radius: 50%%;
      background: var(--ok);
      box-shadow: 0 0 0 0 rgba(16, 185, 129, 0.7);
      animation: pulse 2s infinite;
    }
    @keyframes pulse {
      0%% { box-shadow: 0 0 0 0 rgba(16, 185, 129, 0.65); }
      70%% { box-shadow: 0 0 0 7px rgba(16, 185, 129, 0); }
      100%% { box-shadow: 0 0 0 0 rgba(16, 185, 129, 0); }
    }
    .hero {
      background: var(--surface);
      backdrop-filter: blur(14px);
      -webkit-backdrop-filter: blur(14px);
      border: 1px solid var(--border);
      border-radius: 16px;
      padding: 34px 32px 28px;
      box-shadow: 0 24px 64px rgba(0, 0, 0, 0.45), inset 0 1px 0 rgba(255, 255, 255, 0.04);
      position: relative;
      overflow: hidden;
    }
    .hero::before {
      content: "";
      position: absolute;
      inset: 0 0 auto 0;
      height: 2px;
      background: linear-gradient(90deg, transparent, var(--accent), var(--spark), transparent);
      opacity: 0.75;
    }
    .kicker {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11.5px;
      text-transform: uppercase;
      letter-spacing: 0.12em;
      color: #38bdf8;
      margin-bottom: 10px;
    }
    h1 {
      margin: 0;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: clamp(22px, 4vw, 34px);
      font-weight: 700;
      letter-spacing: -0.03em;
      line-height: 1.2;
      color: #ffffff;
      word-break: break-word;
    }
    .lead {
      margin: 12px 0 0;
      font-size: 14.5px;
      line-height: 1.65;
      color: var(--muted);
      max-width: 60ch;
    }
    .specs {
      margin-top: 24px;
      display: grid;
      grid-template-columns: repeat(4, minmax(0, 1fr));
      gap: 10px;
    }
    .spec {
      background: var(--elevated);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 12px 13px;
    }
    .spec-label {
      font-size: 11px;
      color: var(--dim);
      margin-bottom: 5px;
      text-transform: uppercase;
      letter-spacing: 0.06em;
    }
    .spec-val {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 13px;
      font-weight: 600;
      color: var(--text);
      font-variant-numeric: tabular-nums;
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .spec-val.ok { color: #34d399; }
    .spec-val.accent { color: #38bdf8; }
    .steps {
      display: grid;
      grid-template-columns: repeat(3, minmax(0, 1fr));
      gap: 12px;
    }
    .step {
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 13px;
      padding: 18px 18px 16px;
      display: flex;
      flex-direction: column;
      gap: 8px;
      transition: border-color 0.2s ease, transform 0.2s ease;
    }
    .step:hover {
      border-color: var(--border-strong);
      transform: translateY(-2px);
    }
    .step-num {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 24px;
      height: 24px;
      border-radius: 6px;
      background: var(--accent-soft);
      border: 1px solid rgba(14, 165, 233, 0.28);
      color: #38bdf8;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11.5px;
      font-weight: 700;
    }
    .step-title {
      font-size: 13.5px;
      font-weight: 600;
      color: var(--text);
    }
    .step-desc {
      font-size: 12.5px;
      line-height: 1.55;
      color: var(--muted);
    }
    code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11.5px;
      padding: 1px 5px;
      border-radius: 5px;
      background: rgba(148, 163, 184, 0.12);
      color: #e2e8f0;
    }
    .footer {
      display: flex;
      align-items: center;
      justify-content: space-between;
      flex-wrap: wrap;
      gap: 10px;
      padding: 6px 4px 0;
      font-size: 12px;
      color: var(--dim);
    }
    .mono {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-variant-numeric: tabular-nums;
    }
    @media (max-width: 700px) {
      .hero { padding: 24px 20px; }
      .specs { grid-template-columns: repeat(2, minmax(0, 1fr)); }
      .steps { grid-template-columns: 1fr; }
    }
  </style>
</head>
<body>
  <div class="shell">
    <header class="topbar">
      <div class="brand">
        <span class="brand-mark" aria-hidden="true">
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none">
            <path d="M4 17.5L10.5 4.5L13.8 11.2L20 6.5L15.2 19.5H4Z" stroke="#38bdf8" stroke-width="1.9" stroke-linejoin="round"/>
            <path d="M9.5 14.5L14.5 11.5" stroke="#f59e0b" stroke-width="1.9" stroke-linecap="round"/>
          </svg>
        </span>
        <span>` + safeBrand + `</span>
        <span class="brand-tag">HOSTING CONTROL LAYER</span>
      </div>
      <span class="live-pill"><span class="dot"></span> YAYINDA · HTTP 200</span>
    </header>

    <main class="hero">
      <div class="kicker">Alan Adı Altyapısı Hazır</div>
      <h1>%s</h1>
      <p class="lead">
        Bu alan adı <strong>TulparOS</strong> üzerinde izole dizin, otomatik yönlendirme ve yüksek performanslı web katmanı ile başarıyla yapılandırıldı. Uygulamanı yüklediğin anda canlıya geçmeye hazır.
      </p>

      <div class="specs">
        <div class="spec">
          <div class="spec-label">Durum</div>
          <div class="spec-val ok">Aktif &amp; Hazır</div>
        </div>
        <div class="spec">
          <div class="spec-label">Çalışma Zamanı</div>
          <div class="spec-val accent">%s</div>
        </div>
        <div class="spec">
          <div class="spec-label">Güvenlik</div>
          <div class="spec-val">%s</div>
        </div>
        <div class="spec">
          <div class="spec-label">Kök Dizin</div>
          <div class="spec-val">/public_html</div>
        </div>
      </div>
    </main>

    <section class="steps" aria-label="Hızlı Başlangıç">
      <article class="step">
        <span class="step-num">01</span>
        <div class="step-title">Dosyalarını Yükle</div>
        <div class="step-desc">
          TulparOS <strong>Dosya Yöneticisi</strong>’ne sürükle-bırak yaparak veya <strong>SFTP</strong> ile dosyalarını <code>public_html</code> içine aktar.
        </div>
      </article>
      <article class="step">
        <span class="step-num">02</span>
        <div class="step-title">Tek Tıkla Uygulama veya Git</div>
        <div class="step-desc">
          <strong>WordPress Toolkit</strong> ile tek tıkla site kur veya <strong>Git Auto-Deploy</strong> bağlayarak her commit’te otomatik yayınla.
        </div>
      </article>
      <article class="step">
        <span class="step-num">03</span>
        <div class="step-title">Anında Canlıya Geç</div>
        <div class="step-desc">
          Varsayılan <code>index.html</code> dosyasını kendi projenle değiştirdiğinde bu karşılama ekranı otomatik olarak kaybolur.
        </div>
      </article>
    </section>

    <footer class="footer">
      <span>Powered by <strong>TulparOS</strong> · Open-Source Cross-Platform Hosting Panel</span>
      <span class="mono" id="proto-info"></span>
    </footer>
  </div>
  <script>
    (function () {
      var el = document.getElementById('proto-info');
      if (el) el.textContent = location.protocol.replace(':', '').toUpperCase() + ' · ' + location.host;
    })();
  </script>
</body>
</html>
`, safeDomain, safeDomain, safeRT, sslLabel)
}

// RenderUnmappedHostPage renders a polished, zero-leakage landing page when DNS points to this server
// but no matching domain or subdomain is configured in TulparOS yet.
func RenderUnmappedHostPage(host string, brandOverride ...string) string {
	brandName := "TulparOS"
	if len(brandOverride) > 0 && strings.TrimSpace(brandOverride[0]) != "" {
		brandName = strings.TrimSpace(brandOverride[0])
	}
	safeBrand := html.EscapeString(brandName)
	cleanHost := strings.TrimSpace(host)
	if cleanHost == "" {
		cleanHost = "unknown-host"
	}
	safeHost := html.EscapeString(cleanHost)

	return fmt.Sprintf(`<!doctype html>
<html lang="tr">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>%s — Alan Adı Yapılandırılmadı · TulparOS</title>
  <style>
    :root {
      --bg: #070a10;
      --surface: rgba(15, 20, 30, 0.86);
      --elevated: rgba(22, 29, 43, 0.74);
      --border: rgba(148, 163, 184, 0.14);
      --border-warn: rgba(245, 158, 11, 0.34);
      --text: #f1f5f9;
      --muted: #94a3b8;
      --dim: #64748b;
      --accent: #0ea5e9;
      --ok: #10b981;
      --spark: #f59e0b;
      --spark-soft: rgba(245, 158, 11, 0.13);
    }
    * { box-sizing: border-box; }
    html, body {
      margin: 0;
      min-height: 100%%;
      background-color: var(--bg);
      color: var(--text);
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Inter, Roboto, Helvetica, Arial, sans-serif;
      -webkit-font-smoothing: antialiased;
    }
    body {
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      padding: 32px 18px;
      background-image:
        radial-gradient(60rem 32rem at 50%% -12%%, rgba(245, 158, 11, 0.14), transparent 62%%),
        radial-gradient(40rem 22rem at 15%% 108%%, rgba(14, 165, 233, 0.10), transparent 60%%),
        linear-gradient(rgba(148, 163, 184, 0.04) 1px, transparent 1px),
        linear-gradient(90deg, rgba(148, 163, 184, 0.04) 1px, transparent 1px);
      background-size: auto, auto, 38px 38px, 38px 38px;
    }
    .shell {
      width: 100%%;
      max-width: 760px;
      display: flex;
      flex-direction: column;
      gap: 16px;
      animation: fadeUp 0.45s cubic-bezier(0.16, 1, 0.3, 1) both;
    }
    @keyframes fadeUp {
      from { opacity: 0; transform: translateY(10px); }
      to { opacity: 1; transform: translateY(0); }
    }
    .topbar {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 12px;
      flex-wrap: wrap;
      padding: 0 4px;
    }
    .brand {
      display: inline-flex;
      align-items: center;
      gap: 10px;
      font-weight: 700;
      font-size: 15px;
      letter-spacing: -0.02em;
    }
    .brand-mark {
      width: 30px;
      height: 30px;
      border-radius: 8px;
      display: grid;
      place-items: center;
      background: linear-gradient(135deg, rgba(245, 158, 11, 0.20), rgba(14, 165, 233, 0.08));
      border: 1px solid var(--border-warn);
    }
    .brand-tag {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11px;
      color: var(--dim);
      font-weight: 500;
      padding-left: 8px;
      border-left: 1px solid var(--border);
    }
    .warn-pill {
      display: inline-flex;
      align-items: center;
      gap: 8px;
      padding: 6px 12px;
      border-radius: 999px;
      background: var(--spark-soft);
      border: 1px solid var(--border-warn);
      color: #fbbf24;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11.5px;
      font-weight: 600;
      letter-spacing: 0.03em;
    }
    .dot {
      width: 7px;
      height: 7px;
      border-radius: 50%%;
      background: var(--spark);
      box-shadow: 0 0 0 4px rgba(245, 158, 11, 0.22);
    }
    .hero {
      background: var(--surface);
      backdrop-filter: blur(14px);
      -webkit-backdrop-filter: blur(14px);
      border: 1px solid var(--border);
      border-radius: 16px;
      padding: 32px 30px 26px;
      box-shadow: 0 24px 64px rgba(0, 0, 0, 0.45), inset 0 1px 0 rgba(255, 255, 255, 0.04);
      position: relative;
      overflow: hidden;
    }
    .hero::before {
      content: "";
      position: absolute;
      inset: 0 0 auto 0;
      height: 2px;
      background: linear-gradient(90deg, transparent, var(--spark), var(--accent), transparent);
      opacity: 0.8;
    }
    .kicker {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11.5px;
      text-transform: uppercase;
      letter-spacing: 0.12em;
      color: #fbbf24;
      margin-bottom: 10px;
    }
    h1 {
      margin: 0;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: clamp(20px, 3.8vw, 30px);
      font-weight: 700;
      letter-spacing: -0.025em;
      color: #ffffff;
      word-break: break-word;
    }
    .lead {
      margin: 12px 0 0;
      font-size: 14.5px;
      line-height: 1.65;
      color: var(--muted);
      max-width: 62ch;
    }
    .specs {
      margin-top: 22px;
      display: grid;
      grid-template-columns: repeat(4, minmax(0, 1fr));
      gap: 10px;
    }
    .spec {
      background: var(--elevated);
      border: 1px solid var(--border);
      border-radius: 10px;
      padding: 12px 13px;
    }
    .spec-label {
      font-size: 11px;
      color: var(--dim);
      margin-bottom: 5px;
      text-transform: uppercase;
      letter-spacing: 0.06em;
    }
    .spec-val {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 12.5px;
      font-weight: 600;
      color: var(--text);
      white-space: nowrap;
      overflow: hidden;
      text-overflow: ellipsis;
    }
    .spec-val.ok { color: #34d399; }
    .spec-val.warn { color: #fbbf24; }
    .steps {
      display: grid;
      grid-template-columns: repeat(3, minmax(0, 1fr));
      gap: 12px;
    }
    .step {
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 13px;
      padding: 17px 17px 15px;
      display: flex;
      flex-direction: column;
      gap: 7px;
    }
    .step-num {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 24px;
      height: 24px;
      border-radius: 6px;
      background: var(--spark-soft);
      border: 1px solid var(--border-warn);
      color: #fbbf24;
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11.5px;
      font-weight: 700;
    }
    .step-title { font-size: 13.5px; font-weight: 600; color: var(--text); }
    .step-desc { font-size: 12.5px; line-height: 1.55; color: var(--muted); }
    code {
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
      font-size: 11.5px;
      padding: 1px 5px;
      border-radius: 5px;
      background: rgba(148, 163, 184, 0.12);
      color: #e2e8f0;
    }
    .footer {
      display: flex;
      align-items: center;
      justify-content: space-between;
      flex-wrap: wrap;
      gap: 10px;
      padding: 6px 4px 0;
      font-size: 12px;
      color: var(--dim);
    }
    .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
    @media (max-width: 700px) {
      .hero { padding: 24px 20px; }
      .specs { grid-template-columns: repeat(2, minmax(0, 1fr)); }
      .steps { grid-template-columns: 1fr; }
    }
  </style>
</head>
<body>
  <div class="shell">
    <header class="topbar">
      <div class="brand">
        <span class="brand-mark" aria-hidden="true">
          <svg width="17" height="17" viewBox="0 0 24 24" fill="none">
            <path d="M4 17.5L10.5 4.5L13.8 11.2L20 6.5L15.2 19.5H4Z" stroke="#38bdf8" stroke-width="1.9" stroke-linejoin="round"/>
            <path d="M9.5 14.5L14.5 11.5" stroke="#f59e0b" stroke-width="1.9" stroke-linecap="round"/>
          </svg>
        </span>
        <span>` + safeBrand + `</span>
        <span class="brand-tag">HOSTING CONTROL LAYER</span>
      </div>
      <span class="warn-pill"><span class="dot"></span> EŞLEŞME BULUNAMADI · HTTP 404</span>
    </header>

    <main class="hero">
      <div class="kicker">Alan Adı Henüz Yapılandırılmadı</div>
      <h1>%s</h1>
      <p class="lead">
        Bu alan adının DNS yönlendirmesi sunucumuza başarıyla ulaşıyor; ancak <strong>TulparOS</strong> üzerinde bu adresle eşleşen aktif bir hosting hesabı veya web sitesi henüz tanımlı değil.
      </p>

      <div class="specs">
        <div class="spec">
          <div class="spec-label">DNS Yönlendirmesi</div>
          <div class="spec-val ok">Sunucuya Ulaştı</div>
        </div>
        <div class="spec">
          <div class="spec-label">Site Eşleşmesi</div>
          <div class="spec-val warn">Tanımlı Değil</div>
        </div>
        <div class="spec">
          <div class="spec-label">HTTP Durumu</div>
          <div class="spec-val">404 · Unmapped</div>
        </div>
        <div class="spec">
          <div class="spec-label">Sunucu Katmanı</div>
          <div class="spec-val">TulparOS Edge</div>
        </div>
      </div>
    </main>

    <section class="steps" aria-label="Çözüm Adımları">
      <article class="step">
        <span class="step-num">01</span>
        <div class="step-title">Domaini Panele Ekle</div>
        <div class="step-desc">
          Alan adı sahibiysen TulparOS kontrol panelinde <strong>Domainler → Yeni Domain</strong> üzerinden <code>%s</code> kaydını oluştur.
        </div>
      </article>
      <article class="step">
        <span class="step-num">02</span>
        <div class="step-title">Alt Domain veya Takma Ad</div>
        <div class="step-desc">
          Bu adres bir alt domain ise ana domainin <strong>Domain Hub → Alt Domainler</strong> sekmesinden tek tıkla ekleyip yayına alabilirsin.
        </div>
      </article>
      <article class="step">
        <span class="step-num">03</span>
        <div class="step-title">Kısa Süre İçinde Yenile</div>
        <div class="step-desc">
          Alan adını az önce eklediysen veya DNS değiştirdiysen birkaç saniye bekleyip sayfayı yenilemen yeterlidir.
        </div>
      </article>
    </section>

    <footer class="footer">
      <span>Powered by <strong>TulparOS</strong> · Open-Source Hosting Control Layer</span>
      <span class="mono">DNS OK · HOST UNMAPPED</span>
    </footer>
  </div>
</body>
</html>
`, safeHost, safeHost, safeHost)
}
