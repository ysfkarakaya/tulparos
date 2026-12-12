import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CheckCircle2, Download, Power, Puzzle, Settings, ShieldAlert, Trash2, Upload, X } from 'lucide-react';
import type { MarketplaceItem, PluginRecord, User } from '../types';

interface PluginsViewProps {
  currentUser: User;
  onSlotsChanged: () => void;
  onToast: (msg: string) => void;
}

export function PluginsView({ currentUser, onSlotsChanged, onToast }: PluginsViewProps) {
  const { t } = useTranslation();
  const [tab, setTab] = useState<'installed' | 'marketplace'>('installed');
  const [installed, setInstalled] = useState<PluginRecord[]>([]);
  const [marketplace, setMarketplace] = useState<MarketplaceItem[]>([]);
  const [pendingInstall, setPendingInstall] = useState<MarketplaceItem | null>(null);
  const [settingsPlugin, setSettingsPlugin] = useState<PluginRecord | null>(null);
  const [draftConfig, setDraftConfig] = useState<Record<string, unknown>>({});
  const [busyId, setBusyId] = useState<string | null>(null);

  const loadAll = useCallback(async () => {
    const [iRes, mRes] = await Promise.all([fetch('/api/v1/plugins'), fetch('/api/v1/plugins/marketplace')]);
    if (iRes.ok) setInstalled(((await iRes.json()) as { plugins: PluginRecord[] }).plugins || []);
    if (mRes.ok) setMarketplace(((await mRes.json()) as { items: MarketplaceItem[] }).items || []);
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const confirmInstall = async (autoActive: boolean) => {
    if (!pendingInstall) return;
    setBusyId(pendingInstall.manifest.id);
    try {
      const res = await fetch('/api/v1/plugins/install', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          plugin_id: pendingInstall.manifest.id,
          permissions: pendingInstall.manifest.permissions,
          auto_activate: autoActive,
        }),
      });
      const data = (await res.json()) as { error?: string };
      if (!res.ok) {
        onToast(data.error || 'Install failed');
        return;
      }
      onToast(t('plugins.installedOk', { name: pendingInstall.manifest.name }));
      setPendingInstall(null);
      setTab('installed');
      await loadAll();
      onSlotsChanged();
    } finally {
      setBusyId(null);
    }
  };

  const toggleActive = async (p: PluginRecord) => {
    setBusyId(p.id);
    try {
      const action = p.status === 'active' ? 'deactivate' : 'activate';
      const res = await fetch(`/api/v1/plugins/${encodeURIComponent(p.id)}/${action}`, { method: 'POST' });
      const data = (await res.json()) as { error?: string };
      if (!res.ok) {
        onToast(data.error || 'Toggle failed');
        return;
      }
      onToast(p.status === 'active' ? t('plugins.deactivatedOk') : t('plugins.activatedOk'));
      await loadAll();
      onSlotsChanged();
    } finally {
      setBusyId(null);
    }
  };

  const uninstallPlugin = async (p: PluginRecord) => {
    setBusyId(p.id);
    try {
      const res = await fetch(`/api/v1/plugins/${encodeURIComponent(p.id)}`, { method: 'DELETE' });
      if (res.ok) {
        onToast(t('plugins.uninstalledOk'));
        await loadAll();
        onSlotsChanged();
      }
    } finally {
      setBusyId(null);
    }
  };

  const handleZipUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    const fd = new FormData();
    fd.append('file', file);
    const res = await fetch('/api/v1/plugins/upload', { method: 'POST', body: fd });
    const data = (await res.json()) as { error?: string };
    if (res.ok) {
      onToast(t('plugins.zipUploaded'));
      await loadAll();
      onSlotsChanged();
    } else {
      onToast(data.error || 'Zip upload failed');
    }
    e.target.value = '';
  };

  const saveConfig = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!settingsPlugin) return;
    const res = await fetch(`/api/v1/plugins/${encodeURIComponent(settingsPlugin.id)}/config`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(draftConfig),
    });
    if (res.ok) {
      onToast(t('packages.save'));
      setSettingsPlugin(null);
      await loadAll();
      onSlotsChanged();
    }
  };

  const isAdmin = currentUser.role === 'admin';

  return (
    <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <div className="section-head" style={{ marginBottom: 0 }}>
        <div>
          <h2 className="section-title">{t('plugins.title')}</h2>
          <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('plugins.subtitle')}</div>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
          <div className="tabs">
            <button type="button" className={`tab-btn ${tab === 'installed' ? 'active' : ''}`} onClick={() => setTab('installed')}>
              {t('plugins.tabInstalled')} ({installed.length})
            </button>
            <button type="button" className={`tab-btn ${tab === 'marketplace' ? 'active' : ''}`} onClick={() => setTab('marketplace')}>
              {t('plugins.tabMarketplace')} ({marketplace.length})
            </button>
          </div>
          {isAdmin && (
            <label className="btn" style={{ cursor: 'pointer' }}>
              <Upload size={13} />
              {t('plugins.uploadZip')}
              <input type="file" accept=".zip" hidden onChange={handleZipUpload} />
            </label>
          )}
        </div>
      </div>

      {tab === 'installed' && (
        installed.length === 0 ? (
          <div className="card" style={{ background: 'var(--bg-elevated)', textAlign: 'center', padding: 28 }}>
            <Puzzle size={22} color="var(--text-muted)" />
            <div style={{ marginTop: 8, fontWeight: 500 }}>{t('plugins.emptyInstalled')}</div>
            <button type="button" className="btn btn-primary" style={{ marginTop: 12 }} onClick={() => setTab('marketplace')}>
              {t('plugins.browseMarketplace')}
            </button>
          </div>
        ) : (
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(310px, 1fr))', gap: 12 }}>
            {installed.map((p) => {
              const active = p.status === 'active';
              return (
                <div key={p.id} className="card" style={{ background: 'var(--bg-elevated)', display: 'flex', flexDirection: 'column', gap: 10 }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 8 }}>
                    <div>
                      <div style={{ fontWeight: 600 }}>{p.name}</div>
                      <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                        {p.id} · v{p.version} · {p.runtime}
                      </div>
                    </div>
                    <span className={`badge ${active ? 'badge-ok' : ''}`}>
                      <span className={`dot ${active ? 'dot-ok dot-pulse' : 'dot-stopped'}`} />
                      {p.status}
                    </span>
                  </div>

                  <div style={{ fontSize: 12.5, color: 'var(--text-secondary)' }}>{p.manifest.description}</div>

                  {p.last_error && <div className="auth-error">{p.last_error}</div>}

                  {isAdmin && (
                    <div style={{ display: 'flex', gap: 6, marginTop: 'auto', flexWrap: 'wrap' }}>
                      <button
                        type="button"
                        className={`btn ${active ? '' : 'btn-primary'}`}
                        disabled={busyId === p.id}
                        onClick={() => void toggleActive(p)}
                      >
                        <Power size={12} />
                        {active ? t('plugins.deactivate') : t('plugins.activate')}
                      </button>
                      <button
                        type="button"
                        className="btn"
                        onClick={() => {
                          setSettingsPlugin(p);
                          setDraftConfig(p.config || {});
                        }}
                      >
                        <Settings size={12} />
                        {t('plugins.settings')}
                      </button>
                      <button type="button" className="btn" disabled={busyId === p.id} onClick={() => void uninstallPlugin(p)}>
                        <Trash2 size={12} />
                      </button>
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )
      )}

      {tab === 'marketplace' && (
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(310px, 1fr))', gap: 12 }}>
          {marketplace.map((item) => (
            <div key={item.manifest.id} className="card" style={{ background: 'var(--bg-elevated)', display: 'flex', flexDirection: 'column', gap: 10 }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 8 }}>
                <div>
                  <div style={{ fontWeight: 600 }}>{item.manifest.name}</div>
                  <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                    {item.manifest.author} · v{item.manifest.version} · {item.manifest.runtime}
                  </div>
                </div>
                {item.official && <span className="badge badge-accent">Official</span>}
              </div>

              <div style={{ fontSize: 12.5, color: 'var(--text-secondary)' }}>{item.manifest.description}</div>

              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 4 }}>
                {item.manifest.permissions.map((perm) => (
                  <span key={perm} className="badge mono" style={{ fontSize: 10.5 }}>{perm}</span>
                ))}
              </div>

              <div style={{ marginTop: 'auto' }}>
                {item.installed ? (
                  <span className="badge badge-ok">
                    <CheckCircle2 size={12} /> {t('plugins.alreadyInstalled')}
                  </span>
                ) : (
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={!isAdmin}
                    onClick={() => setPendingInstall(item)}
                  >
                    <Download size={13} />
                    {t('plugins.install')}
                  </button>
                )}
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Permission Approval Modal (plan.md §7.5 & design-system.md §5) */}
      {pendingInstall && (
        <div className="modal-backdrop" onClick={() => setPendingInstall(null)}>
          <div className="cmd-modal" style={{ padding: 20 }} onClick={(e) => e.stopPropagation()}>
            <div className="section-head">
              <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                <ShieldAlert size={17} color="var(--brand-spark)" />
                <h3 className="section-title">{t('plugins.permTitle')}</h3>
              </div>
              <button type="button" className="btn btn-icon" onClick={() => setPendingInstall(null)}>
                <X size={14} />
              </button>
            </div>
            <p style={{ fontSize: 13, color: 'var(--text-secondary)', marginTop: 0 }}>
              <strong>{pendingInstall.manifest.name}</strong> ({pendingInstall.manifest.runtime}) {t('plugins.permDesc')}
            </p>
            <div className="card" style={{ background: 'var(--bg-elevated)', display: 'flex', flexDirection: 'column', gap: 6, marginBottom: 14 }}>
              {pendingInstall.manifest.permissions.map((perm) => (
                <div key={perm} className="mono" style={{ fontSize: 12 }}>
                  • {perm}
                </div>
              ))}
            </div>
            <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
              <button type="button" className="btn" onClick={() => setPendingInstall(null)}>{t('drawer.close')}</button>
              <button type="button" className="btn btn-primary" disabled={!!busyId} onClick={() => void confirmInstall(true)}>
                {t('plugins.approveAndActivate')}
              </button>
            </div>
          </div>
        </div>
      )}

      {/* Declarative Schema Settings Slide-Over Drawer */}
      {settingsPlugin && (
        <div className="backdrop" onClick={() => setSettingsPlugin(null)}>
          <div className="drawer" onClick={(e) => e.stopPropagation()}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <div>
                <h3 style={{ margin: 0 }}>{settingsPlugin.name}</h3>
                <div className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{settingsPlugin.id}</div>
              </div>
              <button type="button" className="btn btn-icon" onClick={() => setSettingsPlugin(null)}>
                <X size={14} />
              </button>
            </div>

            <form className="form-stack" onSubmit={saveConfig}>
              {(settingsPlugin.manifest.settings_schema || []).map((field) => (
                <label key={field.key} className="field">
                  <span>{field.label}</span>
                  {field.type === 'boolean' ? (
                    <label className="check-box">
                      <input
                        type="checkbox"
                        checked={Boolean(draftConfig[field.key])}
                        onChange={(e) => setDraftConfig({ ...draftConfig, [field.key]: e.target.checked })}
                      />
                      <span>{field.key}</span>
                    </label>
                  ) : (
                    <input
                      className="input mono"
                      type={field.type === 'password' ? 'password' : field.type === 'number' ? 'number' : 'text'}
                      placeholder={field.placeholder || ''}
                      value={String(draftConfig[field.key] ?? '')}
                      onChange={(e) =>
                        setDraftConfig({
                          ...draftConfig,
                          [field.key]: field.type === 'number' ? Number(e.target.value) : e.target.value,
                        })
                      }
                    />
                  )}
                </label>
              ))}
              <button type="submit" className="btn btn-primary">{t('packages.save')}</button>
            </form>

            {settingsPlugin.logs && settingsPlugin.logs.length > 0 && (
              <div>
                <div className="section-title" style={{ marginBottom: 6 }}>Plugin Sandbox Logs</div>
                <div className="log-box mono">
                  {settingsPlugin.logs.map((l, i) => (
                    <div key={i}>{l}</div>
                  ))}
                </div>
              </div>
            )}
          </div>
        </div>
      )}
    </section>
  );
}
