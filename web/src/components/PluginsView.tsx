import { DriveSettings } from './DriveSettings';
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { CheckCircle2, Download, Power, Puzzle, Settings, ShieldAlert, Trash2, Upload } from 'lucide-react';
import type { MarketplaceItem, PluginRecord, User } from '../types';
import { InfoTip, Modal } from './UI';

interface PluginsViewProps {
  currentUser: User;
  onSlotsChanged: () => void;
  onToast: (msg: string) => void;
  routeTab?: string;
  onTabChange?: (tab?: string) => void;
}

export function PluginsView({ currentUser, onSlotsChanged, onToast, routeTab, onTabChange }: PluginsViewProps) {
  const { t } = useTranslation();
  const [tab, setTab] = useState<'installed' | 'marketplace'>(() =>
    routeTab === 'marketplace' ? 'marketplace' : 'installed',
  );

  useEffect(() => {
    setTab(routeTab === 'marketplace' ? 'marketplace' : 'installed');
  }, [routeTab]);

  const switchTab = (next: 'installed' | 'marketplace') => {
    setTab(next);
    onTabChange?.(next === 'installed' ? undefined : next);
  };
  const [driveOpen,setDriveOpen] = useState(() => new URLSearchParams(location.search).has('drive'));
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
      onToast(t('plugins.installedOk', { name: pluginName(pendingInstall.manifest.id, pendingInstall.manifest.name) }));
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
  const pluginName = (id: string, fallback?: string) => t(`plugins.catalog.${id}.name`, { defaultValue: fallback || id });
  const pluginDesc = (id: string, fallback?: string) => t(`plugins.catalog.${id}.description`, { defaultValue: fallback || '' });
  const pluginSettingLabel = (id: string, key: string, fallback?: string) =>
    t(`plugins.catalog.${id}.settings.${key}`, { defaultValue: fallback || key });
  const statusLabel = (st: string) => {
    if (st === 'active') return t('plugins.statusActive');
    if (st === 'error') return t('plugins.statusError');
    return t('plugins.statusDisabled');
  };

  return (
    <section className="plugin-catalog">
      <div className="section-head page-heading">
        <div>
          <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
            <span>{t('plugins.title')}</span>
            <InfoTip text={t('tips.pluginPermissions')} />
          </h2>
          <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('plugins.subtitle')}</div>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
          <div className="tabs">
            <button type="button" className={`tab-btn ${tab === 'installed' ? 'active' : ''}`} onClick={() => switchTab('installed')}>
              {t('plugins.tabInstalled')} ({installed.length})
            </button>
            <button type="button" className={`tab-btn ${tab === 'marketplace' ? 'active' : ''}`} onClick={() => switchTab('marketplace')}>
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
          <div className="card" style={{ textAlign: 'center', padding: 28 }}>
            <Puzzle size={22} color="var(--text-muted)" />
            <div style={{ marginTop: 8, fontWeight: 500 }}>{t('plugins.emptyInstalled')}</div>
            <button type="button" className="btn btn-primary" style={{ marginTop: 12 }} onClick={() => switchTab('marketplace')}>
              {t('plugins.browseMarketplace')}
            </button>
          </div>
        ) : (
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(310px, 100%), 1fr))', gap: 12 }}>
            {installed.map((p) => {
              const active = p.status === 'active';
              return (
                <div key={p.id} className="card" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 8 }}>
                    <div>
                      <div style={{ fontWeight: 600 }}>{pluginName(p.id, p.name)}</div>
                      <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                        {p.id} · v{p.version} · {p.runtime}
                      </div>
                    </div>
                    <span className={`badge ${active ? 'badge-ok' : ''}`}>
                      <span className={`dot ${active ? 'dot-ok dot-pulse' : 'dot-stopped'}`} />
                      {statusLabel(p.status)}
                    </span>
                  </div>

                  <div style={{ fontSize: 12.5, color: 'var(--text-secondary)' }}>{pluginDesc(p.id, p.manifest.description)}</div>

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
                          if (p.id === 'tulpar-google-drive') {
                            if (active) setDriveOpen(true);
                            else onToast(t('drive.errors.inactive'));
                            return;
                          }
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
        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(min(310px, 100%), 1fr))', gap: 12 }}>
          {marketplace.map((item) => (
            <div key={item.manifest.id} className="card" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', gap: 8 }}>
                <div>
                  <div style={{ fontWeight: 600 }}>{pluginName(item.manifest.id, item.manifest.name)}</div>
                  <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                    {item.manifest.author} · v{item.manifest.version} · {item.manifest.runtime}
                  </div>
                </div>
                {item.official && <span className="badge badge-accent">{t('plugins.official')}</span>}
              </div>

              <div style={{ fontSize: 12.5, color: 'var(--text-secondary)' }}>{pluginDesc(item.manifest.id, item.manifest.description)}</div>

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

      {driveOpen && isAdmin && installed.some(p => p.id === 'tulpar-google-drive' && p.status === 'active') && (
        <DriveSettings close={() => {
          setDriveOpen(false);
          const url = new URL(location.href);
          url.searchParams.delete('drive');
          history.replaceState(history.state, '', url);
        }} />
      )}

      {/* Permission Approval Modal */}
      <Modal
        open={Boolean(pendingInstall)}
        onClose={() => setPendingInstall(null)}
        title={t('plugins.permTitle')}
        subtitle={
          pendingInstall
            ? `${pluginName(pendingInstall.manifest.id, pendingInstall.manifest.name)} (${pendingInstall.manifest.runtime}) ${t('plugins.permDesc')}`
            : undefined
        }
        icon={<ShieldAlert size={16} />}
        size="md"
        footer={
          <>
            <button type="button" className="btn" onClick={() => setPendingInstall(null)}>
              {t('common.cancel')}
            </button>
            <button type="button" className="btn btn-primary" disabled={!!busyId} onClick={() => void confirmInstall(true)}>
              {t('plugins.approveAndActivate')}
            </button>
          </>
        }
      >
        {pendingInstall && (
          <div className="card" style={{ background: 'var(--bg-canvas)', display: 'flex', flexDirection: 'column', gap: 6 }}>
            {pendingInstall.manifest.permissions.map((perm) => (
              <div key={perm} className="mono" style={{ fontSize: 12 }}>
                • {perm}
              </div>
            ))}
          </div>
        )}
      </Modal>

      {/* Declarative Schema Settings Modal */}
      <Modal
        open={Boolean(settingsPlugin)}
        onClose={() => setSettingsPlugin(null)}
        title={settingsPlugin ? pluginName(settingsPlugin.id, settingsPlugin.name) : ''}
        subtitle={settingsPlugin ? `${settingsPlugin.id} · v${settingsPlugin.version}` : undefined}
        icon={<Settings size={16} />}
        size="md"
        footer={
          <>
            <button type="button" className="btn" onClick={() => setSettingsPlugin(null)}>
              {t('common.cancel')}
            </button>
            <button type="submit" form="plugin-settings-form" className="btn btn-primary">
              {t('packages.save')}
            </button>
          </>
        }
      >
        {settingsPlugin && (
          <>
            <form id="plugin-settings-form" className="form-stack" onSubmit={saveConfig}>
              {(settingsPlugin.manifest.settings_schema || []).map((field) => (
                <label key={field.key} className="field">
                  <span>{pluginSettingLabel(settingsPlugin.id, field.key, field.label)}</span>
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
            </form>

            {settingsPlugin.logs && settingsPlugin.logs.length > 0 && (
              <div>
                <div className="section-title" style={{ marginBottom: 6 }}>{t('plugins.sandboxLogs')}</div>
                <div className="log-box mono">
                  {settingsPlugin.logs.map((l, i) => (
                    <div key={i}>{l}</div>
                  ))}
                </div>
              </div>
            )}
          </>
        )}
      </Modal>
    </section>
  );
}
