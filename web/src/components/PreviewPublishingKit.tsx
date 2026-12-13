import { useTranslation } from 'react-i18next';
import { useCallback, useEffect, useState } from 'react';
import {
  ArrowRightLeft,
  Cloud,
  Copy,
  ExternalLink,
  Globe,
  Link2,
  Loader2,
  Lock,
  Power,
  Rocket,
  Settings2,
  Sparkles,
} from 'lucide-react';
import type { DomainItem, PreviewConfig, SitePreviewTunnelState } from '../types';
import { FieldLabel, Modal, Select, ToggleSwitch } from './UI';

export function PreviewSettingsModal({
  open,
  onClose,
  onToast,
  onSaved,
}: {
  open: boolean;
  onClose: () => void;
  onToast: (msg: string) => void;
  onSaved?: (cfg: PreviewConfig) => void;
}) {
  const [cfg, setCfg] = useState<PreviewConfig>({
    enabled: true,
    base_domain: '',
    naming_mode: 'subdomain',
    auto_noindex: true,
    wildcard_tunnel_synced: false,
    public_ip: '',
    sslip_enabled: true,
    default_demo_ttl_min: 30,
  });
  const [cfConnected, setCfConnected] = useState(false);
  const [saving, setSaving] = useState(false);
  const [syncing, setSyncing] = useState(false);

  const load = useCallback(async () => {
    const res = await fetch('/api/v1/preview/config');
    if (res.ok) {
      const data = (await res.json()) as {
        config: PreviewConfig;
        cloudflare_connected: boolean;
      };
      if (data.config) setCfg(data.config);
      setCfConnected(Boolean(data.cloudflare_connected));
    }
  }, []);

  useEffect(() => {
    if (open) void load();
  }, [open, load]);

  const handleSave = async (e?: React.FormEvent) => {
    e?.preventDefault();
    setSaving(true);
    try {
      const res = await fetch('/api/v1/preview/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(cfg),
      });
      const data = (await res.json()) as { config?: PreviewConfig; error?: string };
      if (!res.ok) {
        onToast(data.error || 'Önizleme ayarları kaydedilemedi');
        return;
      }
      if (data.config) {
        setCfg(data.config);
        onSaved?.(data.config);
      }
      onToast('Önizleme yayınlama ayarları kaydedildi.');
      onClose();
    } finally {
      setSaving(false);
    }
  };

  const handleWildcardSync = async () => {
    setSyncing(true);
    try {
      // Save base domain first so sync uses latest value
      const saveRes = await fetch('/api/v1/preview/config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(cfg),
      });
      if (!saveRes.ok) {
        const d = (await saveRes.json()) as { error?: string };
        onToast(d.error || 'Önce geçerli bir önizleme domaini kaydedin');
        return;
      }
      const res = await fetch('/api/v1/preview/wildcard-sync', { method: 'POST' });
      const data = (await res.json()) as { config?: PreviewConfig; error?: string };
      if (!res.ok) {
        onToast(data.error || 'Wildcard tünel eşitlemesi başarısız');
        return;
      }
      if (data.config) {
        setCfg(data.config);
        onSaved?.(data.config);
      }
      onToast(`*.${cfg.base_domain} Cloudflare Tüneli ile bağlandı!`);
    } finally {
      setSyncing(false);
    }
  };

  const sampleHost = cfg.base_domain
    ? cfg.naming_mode === 'dashed'
      ? `proje-preview.${cfg.base_domain}`
      : `proje.${cfg.base_domain}`
    : cfg.public_ip && cfg.sslip_enabled
      ? `proje.${cfg.public_ip.replace(/\./g, '-')}.sslip.io`
      : 'proje.preview.local (+ *.trycloudflare.com)';

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="Varsayılan Önizleme Domaini & Yayınlama Ayarları"
      subtitle="Domaini hazır olmayan siteler için kalıcı alt domain, sslip.io yedeği ve geçici demo tünellerini yapılandırın."
      icon={<Settings2 size={16} />}
      size="md"
      footer={
        <>
          <button type="button" className="btn" disabled={saving || syncing} onClick={onClose}>
            İptal
          </button>
          <button type="button" className="btn btn-primary" disabled={saving || syncing} onClick={() => void handleSave()}>
            {saving ? <Loader2 size={13} className="t-spin" /> : <Settings2 size={13} />}
            <span>Ayarları Kaydet</span>
          </button>
        </>
      }
    >
      <form className="form-stack" onSubmit={handleSave}>
        <div
          style={{
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            padding: '10px 12px',
            borderRadius: 8,
            border: '1px solid var(--border-subtle)',
            background: 'var(--bg-canvas)',
          }}
        >
          <FieldLabel label="Domain Olmadan Site Oluşturmayı Aktif Et" />
          <ToggleSwitch checked={cfg.enabled} onChange={(v) => setCfg({ ...cfg, enabled: v })} />
        </div>

        <label className="field">
          <FieldLabel label="Varsayılan Önizleme Kök Domaini (Katman 1 — Önerilen)" />
          <input
            className="input mono"
            placeholder="tulpardemo.com"
            value={cfg.base_domain}
            onChange={(e) => setCfg({ ...cfg, base_domain: e.target.value })}
          />
          <div className="field-hint">
            Örnek çıktı: <code className="mono">{sampleHost}</code>
          </div>
        </label>

        <div className="form-grid-2">
          <div className="field">
            <FieldLabel label="Alt Domain Deseni" />
            <Select
              value={cfg.naming_mode}
              onChange={(v) => setCfg({ ...cfg, naming_mode: v as 'subdomain' | 'dashed' })}
              options={[
                { value: 'subdomain', label: 'proje.domain.com', description: 'Ayrı önizleme kök domaini için ideal' },
                { value: 'dashed', label: 'proje-preview.domain.com', description: 'Cloudflare Ücretsiz SSL uyumlu tek seviye' },
              ]}
            />
          </div>

          <label className="field">
            <FieldLabel label="Geçici Demo Tünel Süresi (dk)" />
            <input
              type="number"
              min={5}
              max={120}
              className="input mono"
              value={cfg.default_demo_ttl_min}
              onChange={(e) => setCfg({ ...cfg, default_demo_ttl_min: Number(e.target.value) || 30 })}
            />
          </label>
        </div>

        {cfConnected && cfg.base_domain.trim() !== '' && (
          <div
            style={{
              display: 'flex',
              justifyContent: 'space-between',
              alignItems: 'center',
              gap: 10,
              padding: '10px 12px',
              borderRadius: 8,
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
            }}
          >
            <div>
              <div style={{ fontSize: 12.5, fontWeight: 600 }}>
                Wildcard Cloudflare Tüneli (<code>*.{cfg.base_domain.trim()}</code>)
              </div>
              <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                {cfg.wildcard_tunnel_synced
                  ? 'Eşitlendi — yeni açılan tüm önizleme siteleri anında HTTPS ile yayınlanır.'
                  : 'Tek tıkla wildcard CNAME + SiteRouter ingress kuralı oluşturur.'}
              </div>
            </div>
            <button type="button" className="btn btn-primary" disabled={syncing} onClick={() => void handleWildcardSync()}>
              {syncing ? <Loader2 size={13} className="t-spin" /> : <Cloud size={13} />}
              <span>{cfg.wildcard_tunnel_synced ? 'Yeniden Eşitle' : 'Wildcard Bağla'}</span>
            </button>
          </div>
        )}

        <div
          style={{
            display: 'flex',
            flexDirection: 'column',
            gap: 10,
            padding: '10px 12px',
            borderRadius: 8,
            border: '1px solid var(--border-subtle)',
            background: 'var(--bg-canvas)',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <FieldLabel label="Otomatik Arama Motoru Engeli (X-Robots-Tag: noindex)" />
            <ToggleSwitch checked={cfg.auto_noindex} onChange={(v) => setCfg({ ...cfg, auto_noindex: v })} />
          </div>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <FieldLabel label="Domain yoksa sslip.io Magic DNS yedeğini kullan" />
            <ToggleSwitch checked={cfg.sslip_enabled} onChange={(v) => setCfg({ ...cfg, sslip_enabled: v })} />
          </div>
          {cfg.sslip_enabled && (
            <label className="field" style={{ marginTop: 2 }}>
              <FieldLabel label="Sunucu Public IPv4 (Opsiyonel — sslip.io için)" />
              <input
                className="input mono"
                placeholder="203.0.113.10"
                value={cfg.public_ip}
                onChange={(e) => setCfg({ ...cfg, public_ip: e.target.value })}
              />
            </label>
          )}
        </div>
      </form>
    </Modal>
  );
}

export function CreatePreviewSiteModal({
  open,
  onClose,
  previewConfig,
  onCreated,
  onToast,
}: {
  open: boolean;
  onClose: () => void;
  previewConfig: PreviewConfig | null;
  onCreated: (dom: DomainItem, demoUrl?: string) => void;
  onToast: (msg: string) => void;
}) {
  const [projectName, setProjectName] = useState('');
  const [runtimeType, setRuntimeType] = useState<'static' | 'php' | 'node' | 'python'>('static');
  const [blueprint, setBlueprint] = useState<'static_spa' | 'coming_soon' | 'laravel' | 'blank'>('static_spa');
  const [protectOn, setProtectOn] = useState(false);
  const [protectUser, setProtectUser] = useState('demo');
  const [protectPass, setProtectPass] = useState('');
  const [openDemoTunnel, setOpenDemoTunnel] = useState(true);
  const [demoTTL, setDemoTTL] = useState(30);
  const [creating, setCreating] = useState(false);

  const slugPreview = (projectName || 'yeni-proje')
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '') || 'yeni-proje';

  const hostPreview = previewConfig?.base_domain
    ? previewConfig.naming_mode === 'dashed'
      ? `${slugPreview}-preview.${previewConfig.base_domain}`
      : `${slugPreview}.${previewConfig.base_domain}`
    : previewConfig?.sslip_enabled && previewConfig.public_ip
      ? `${slugPreview}.${previewConfig.public_ip.replace(/\./g, '-')}.sslip.io`
      : `${slugPreview}.preview.local`;

  const handleSubmit = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!projectName.trim()) return;
    setCreating(true);
    try {
      const res = await fetch('/api/v1/domains/preview', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          project_name: projectName.trim(),
          runtime_type: runtimeType,
          blueprint,
          protect_username: protectOn ? protectUser.trim() : '',
          protect_password: protectOn ? protectPass : '',
          open_demo_tunnel: openDemoTunnel,
          demo_ttl_minutes: demoTTL,
        }),
      });
      const data = (await res.json()) as {
        domain?: DomainItem;
        preview_url?: string;
        demo_tunnel?: SitePreviewTunnelState;
        error?: string;
      };
      if (!res.ok || !data.domain) {
        onToast(data.error || 'Önizleme sitesi oluşturulamadı');
        return;
      }
      setProjectName('');
      setProtectPass('');
      onCreated(data.domain, data.demo_tunnel?.public_url || data.preview_url);
      onClose();
    } finally {
      setCreating(false);
    }
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="Domain Olmadan Site Oluştur (Önizleme)"
      subtitle="Henüz domain satın almadan sitenizi kurun, şifreli veya anlık HTTPS demo linkiyle müşterinize gösterin; hazır olunca tek tıkla gerçek domaine geçirin."
      icon={<Sparkles size={16} />}
      size="md"
      footer={
        <>
          <button type="button" className="btn" disabled={creating} onClick={onClose}>
            İptal
          </button>
          <button type="button" className="btn btn-primary" disabled={creating || !projectName.trim()} onClick={() => void handleSubmit()}>
            {creating ? <Loader2 size={13} className="t-spin" /> : <Rocket size={13} />}
            <span>{creating ? 'Hazırlanıyor...' : 'Önizleme Sitesi Oluştur'}</span>
          </button>
        </>
      }
    >
      <form className="form-stack" onSubmit={handleSubmit}>
        <label className="field">
          <FieldLabel label="Proje Adı / Kısa Ad (Slug)" />
          <input
            autoFocus
            className="input mono"
            placeholder="mustafa-mobilya"
            value={projectName}
            onChange={(e) => setProjectName(e.target.value)}
            required
          />
          <div className="field-hint">
            Üretilecek önizleme adresi: <code className="mono">{hostPreview}</code>{' '}
            <span className="badge" style={{ fontSize: 10 }}>noindex</span>
          </div>
        </label>

        <div className="form-grid-2">
          <div className="field">
            <FieldLabel label="Çalışma Motoru" />
            <Select
              value={runtimeType}
              onChange={(v) => setRuntimeType(v as typeof runtimeType)}
              options={[
                { value: 'static', label: 'Static HTML / SPA', description: 'React, Vue, HTML' },
                { value: 'php', label: 'PHP', description: 'WordPress, Laravel' },
                { value: 'node', label: 'Node.js', description: 'Next.js, Express' },
                { value: 'python', label: 'Python', description: 'FastAPI, Django' },
              ]}
            />
          </div>
          <div className="field">
            <FieldLabel label="Başlangıç Şablonu" />
            <Select
              value={blueprint}
              onChange={(v) => setBlueprint(v as typeof blueprint)}
              options={[
                { value: 'static_spa', label: 'Statik SPA', description: 'Hazır index.html' },
                { value: 'coming_soon', label: 'Yakında Yayında', description: 'Karanlık tema bekleme sayfası' },
                { value: 'laravel', label: 'Laravel / PHP', description: 'public/ alt dizini hazır' },
                { value: 'blank', label: 'Boş Site', description: 'Varsayılan karşılama sayfası' },
              ]}
            />
          </div>
        </div>

        <div
          style={{
            display: 'flex',
            flexDirection: 'column',
            gap: 10,
            padding: '10px 12px',
            borderRadius: 8,
            border: '1px solid var(--border-subtle)',
            background: 'var(--bg-canvas)',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <div>
              <div style={{ fontSize: 12.5, fontWeight: 600 }}>Anlık HTTPS Demo Linki Aç (*.trycloudflare.com)</div>
              <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                Cloudflare hesabı veya DNS gerekmeden müşteriye gönderebileceğiniz geçici HTTPS linki açar.
              </div>
            </div>
            <ToggleSwitch checked={openDemoTunnel} onChange={setOpenDemoTunnel} />
          </div>
          {openDemoTunnel && (
            <label className="field">
              <FieldLabel label="Demo Linki Geçerlilik Süresi (dk)" />
              <input
                type="number"
                min={5}
                max={120}
                className="input mono"
                value={demoTTL}
                onChange={(e) => setDemoTTL(Number(e.target.value) || 30)}
              />
            </label>
          )}
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
            <FieldLabel label="Önizleme Sitesini Şifreyle Koru (HTTP Basic Auth)" />
            <ToggleSwitch checked={protectOn} onChange={setProtectOn} />
          </div>
          {protectOn && (
            <div className="form-grid-2">
              <input
                className="input mono"
                placeholder="Kullanıcı adı (demo)"
                value={protectUser}
                onChange={(e) => setProtectUser(e.target.value)}
              />
              <input
                type="password"
                className="input mono"
                placeholder="Şifre (min 4 karakter)"
                value={protectPass}
                onChange={(e) => setProtectPass(e.target.value)}
              />
            </div>
          )}
        </div>
      </form>
    </Modal>
  );
}

export function DomainPreviewBanner({
  compact = false,
  domain,
  cfConnected,
  isAdmin,
  onToast,
  onSwapped,
}: {
  domain: DomainItem;
  cfConnected: boolean;
  isAdmin: boolean;
  onToast: (msg: string) => void;
  compact?: boolean;
  onSwapped: (updated: DomainItem) => void;
}) {
  const { t } = useTranslation();
  const [tunnel, setTunnel] = useState<SitePreviewTunnelState | null>(null);
  const [busyTunnel, setBusyTunnel] = useState(false);
  const [swapOpen, setSwapOpen] = useState(false);
  const [newDomain, setNewDomain] = useState('');
  const [autoPub, setAutoPub] = useState(cfConnected && isAdmin);
  const [swapping, setSwapping] = useState(false);

  const loadTunnel = useCallback(async () => {
    const res = await fetch(`/api/v1/domains/${domain.id}/preview-tunnel`);
    if (res.ok) {
      const data = (await res.json()) as { tunnel?: SitePreviewTunnelState };
      setTunnel(data.tunnel || null);
    }
  }, [domain.id]);

  useEffect(() => {
    void loadTunnel();
  }, [loadTunnel]);

  const openDemo = async () => {
    setBusyTunnel(true);
    try {
      const res = await fetch(`/api/v1/domains/${domain.id}/preview-tunnel`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ttl_minutes: 30 }),
      });
      const data = (await res.json()) as { tunnel?: SitePreviewTunnelState; error?: string };
      if (!res.ok || !data.tunnel) {
        onToast(data.error || 'Demo tüneli açılamadı');
        return;
      }
      setTunnel(data.tunnel);
      onToast(
        data.tunnel.simulated
          ? `Simüle demo linki açıldı: ${data.tunnel.public_url}`
          : `Canlı HTTPS demo linki hazır: ${data.tunnel.public_url}`,
      );
    } finally {
      setBusyTunnel(false);
    }
  };

  const closeDemo = async () => {
    setBusyTunnel(true);
    try {
      const res = await fetch(`/api/v1/domains/${domain.id}/preview-tunnel`, { method: 'DELETE' });
      if (res.ok) {
        const data = (await res.json()) as { tunnel?: SitePreviewTunnelState };
        setTunnel(data.tunnel || null);
        onToast('Geçici demo linki kapatıldı.');
      }
    } finally {
      setBusyTunnel(false);
    }
  };

  const handleSwap = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!newDomain.trim()) return;
    setSwapping(true);
    try {
      const res = await fetch(`/api/v1/domains/${domain.id}/swap-domain`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ new_domain: newDomain.trim(), auto_publish: autoPub }),
      });
      const data = (await res.json()) as { domain?: DomainItem; error?: string };
      if (!res.ok || !data.domain) {
        onToast(data.error || 'Domain geçişi başarısız');
        return;
      }
      setSwapOpen(false);
      setNewDomain('');
      onToast(`Site başarıyla ${data.domain.name} canlı domainine geçirildi!`);
      onSwapped(data.domain);
    } finally {
      setSwapping(false);
    }
  };

  if (compact && !domain.is_preview && !tunnel?.active && !busyTunnel) return null;

  return (
    <>
      <section
        className="card"
        style={{
          padding: '10px 14px',
          display: 'flex',
          flexWrap: 'wrap',
          alignItems: 'center',
          justifyContent: 'space-between',
          gap: 10,
          borderLeft: domain.is_preview ? '3px solid var(--accent-primary)' : undefined,
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
          {domain.is_preview ? (
            <>
              <span className="badge badge-accent" style={{ fontSize: 11 }}>
                <Sparkles size={11} /> Önizleme Modu (noindex)
              </span>
              <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                Arama motorları engellidir. Hazır olduğunda tek tıkla gerçek domaine geçirebilirsiniz.
              </span>
            </>
          ) : (
            <span style={{ fontSize: 12, color: 'var(--text-muted)', display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <Link2 size={13} color="var(--accent-primary)" />
              <span>{t('workspace.demo')}</span>
            </span>
          )}
          {tunnel?.active && tunnel.public_url && (
            <div style={{ display: 'inline-flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
              <a
                href={tunnel.public_url}
                target="_blank"
                rel="noreferrer"
                className="badge badge-ok mono"
                style={{ textDecoration: 'none', padding: '4px 9px' }}
              >
                <Lock size={10} /> {tunnel.public_url} <ExternalLink size={10} />
              </a>
              {tunnel.simulated && <span className="badge" style={{ fontSize: 10 }}>SANDBOX</span>}
              <button
                type="button"
                className="btn btn-icon"
                title="Demo linkini kopyala"
                onClick={() => {
                  void navigator.clipboard?.writeText(tunnel.public_url || '');
                  onToast('Demo linki kopyalandı.');
                }}
              >
                <Copy size={12} />
              </button>
            </div>
          )}
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
          {tunnel?.active ? (
            <button type="button" className="btn" disabled={busyTunnel} onClick={() => void closeDemo()}>
              {busyTunnel ? <Loader2 size={12} className="t-spin" /> : <Power size={12} />}
              <span>{t('workspace.closeDemo')}</span>
            </button>
          ) : (
            <button type="button" className="btn" disabled={busyTunnel} onClick={() => void openDemo()}>
              {busyTunnel ? <Loader2 size={12} className="t-spin" /> : <Link2 size={12} />}
              <span>{t('workspace.openDemo')}</span>
            </button>
          )}

          {domain.is_preview && (
            <button type="button" className="btn btn-primary" onClick={() => setSwapOpen(true)}>
              <ArrowRightLeft size={12} />
              <span>Canlı Domaine Geçir</span>
            </button>
          )}
        </div>
      </section>

      <Modal
        open={swapOpen}
        onClose={() => setSwapOpen(false)}
        title="Önizleme Sitesini Canlı Domaine Geçir"
        subtitle={`${domain.name} sitesinin tüm dosyaları korunur; Caddyfile, WordPress URL ve DNS kayıtları yeni canlı domaine güncellenir.`}
        icon={<Globe size={16} />}
        footer={
          <>
            <button type="button" className="btn" disabled={swapping} onClick={() => setSwapOpen(false)}>
              İptal
            </button>
            <button type="button" className="btn btn-primary" disabled={swapping || !newDomain.trim()} onClick={() => void handleSwap()}>
              {swapping ? <Loader2 size={13} className="t-spin" /> : <ArrowRightLeft size={13} />}
              <span>{swapping ? 'Geçiriliyor...' : 'Canlı Domaine Geçir'}</span>
            </button>
          </>
        }
      >
        <form className="form-stack" onSubmit={handleSwap}>
          <label className="field">
            <FieldLabel label="Yeni Gerçek Domain Adı" />
            <input
              autoFocus
              className="input mono"
              placeholder="ornekdomain.com"
              value={newDomain}
              onChange={(e) => setNewDomain(e.target.value)}
              required
            />
            <div className="field-hint">
              Geçiş sonrası <code>X-Robots-Tag: noindex</code> kaldırılır ve site canlı domain olarak işaretlenir.
            </div>
          </label>
          {cfConnected && isAdmin && (
            <div
              style={{
                display: 'flex',
                justifyContent: 'space-between',
                alignItems: 'center',
                padding: '10px 12px',
                borderRadius: 8,
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-canvas)',
              }}
            >
              <FieldLabel label="Yeni domaini otomatik Cloudflare Tüneli ile yayınla" />
              <ToggleSwitch checked={autoPub} onChange={setAutoPub} />
            </div>
          )}
        </form>
      </Modal>
    </>
  );
}
