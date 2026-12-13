import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import {
  CheckCircle2,
  Download,
  ExternalLink,
  Globe,
  Loader2,
  Mail,
  Server,
  Settings2,
  ShieldCheck,
  Sparkles,
  Trash2,
} from 'lucide-react';
import { api } from '../api';
import { ConfirmModal, Modal, Select, ToggleSwitch } from './UI';

export interface WebmailEngine {
  id: string;
  name: string;
  version: string;
  license: string;
  kind: string;
  download_url?: string;
  homepage: string;
  installed: boolean;
  active: boolean;
  install_dir?: string;
  sha256?: string;
  installed_at?: string;
  php_required: boolean;
}

export interface WebmailServerConfig {
  enabled: boolean;
  provider: string;
  url: string;
  transport: string;
  imap_host: string;
  imap_port: number;
  imap_tls: boolean;
  smtp_host: string;
  smtp_port: number;
  smtp_tls: boolean;
  jmap_origin: string;
  auto_subdomain: boolean;
}

interface Props {
  open: boolean;
  admin: boolean;
  onClose: () => void;
  onToast: (msg: string) => void;
}

export function WebmailEngineModal({ open, admin, onClose, onToast }: Props) {
  const { t } = useTranslation();
  const [tab, setTab] = useState<'engines' | 'connection'>('engines');
  const [engines, setEngines] = useState<WebmailEngine[]>([]);
  const [cfg, setCfg] = useState<WebmailServerConfig>({
    enabled: true,
    provider: 'builtin',
    url: '',
    transport: 'auto',
    imap_host: '',
    imap_port: 993,
    imap_tls: true,
    smtp_host: '',
    smtp_port: 465,
    smtp_tls: true,
    jmap_origin: '',
    auto_subdomain: false,
  });
  const [activeTransport, setActiveTransport] = useState('local');
  const [loading, setLoading] = useState(true);
  const [busyId, setBusyId] = useState('');
  const [saving, setSaving] = useState(false);
  const [confirmRemove, setConfirmRemove] = useState<WebmailEngine | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const d = await api<{
        engines: WebmailEngine[];
        config: WebmailServerConfig;
        active_transport: string;
      }>('/api/v1/mail/webmail/engines');
      setEngines(d.engines || []);
      if (d.config) setCfg((prev) => ({ ...prev, ...d.config }));
      setActiveTransport(d.active_transport || 'local');
    } catch {
      onToast(t('wm.loadFailed'));
    } finally {
      setLoading(false);
    }
  }, [onToast, t]);

  useEffect(() => {
    if (open) void load();
  }, [open, load]);

  const installEngine = async (engineId: string) => {
    setBusyId(engineId);
    try {
      const d = await api<{ engines: WebmailEngine[]; config: WebmailServerConfig }>(
        `/api/v1/mail/webmail/engines/${engineId}/install`,
        { method: 'POST', body: JSON.stringify({ activate: false }) },
      );
      setEngines(d.engines || []);
      if (d.config) setCfg((prev) => ({ ...prev, ...d.config }));
      onToast(t('wm.engineInstalled', { name: engineId }));
    } catch (e) {
      onToast(e instanceof Error ? e.message : t('wm.engineInstallFailed'));
    } finally {
      setBusyId('');
    }
  };

  const activateEngine = async (engineId: string) => {
    setBusyId(engineId);
    try {
      const d = await api<{ engines: WebmailEngine[]; config: WebmailServerConfig }>(
        `/api/v1/mail/webmail/engines/${engineId}/activate`,
        { method: 'POST' },
      );
      setEngines(d.engines || []);
      if (d.config) setCfg((prev) => ({ ...prev, ...d.config }));
      onToast(t('wm.engineActivated'));
    } catch (e) {
      onToast(e instanceof Error ? e.message : t('wm.unavailable'));
    } finally {
      setBusyId('');
    }
  };

  const uninstallEngine = async (engineId: string) => {
    setBusyId(engineId);
    try {
      const d = await api<{ engines: WebmailEngine[]; config: WebmailServerConfig }>(
        `/api/v1/mail/webmail/engines/${engineId}`,
        { method: 'DELETE' },
      );
      setEngines(d.engines || []);
      if (d.config) setCfg((prev) => ({ ...prev, ...d.config }));
      setConfirmRemove(null);
      onToast(t('common.deletedOk'));
    } catch (e) {
      onToast(e instanceof Error ? e.message : t('wm.unavailable'));
    } finally {
      setBusyId('');
    }
  };

  const saveConfig = async (e: FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      await api('/api/v1/mail/webmail', { method: 'PUT', body: JSON.stringify(cfg) });
      onToast(t('common.updatedOk'));
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : t('wm.unavailable'));
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <Modal
        open={open}
        size="lg"
        onClose={() => {
          if (!busyId && !saving) onClose();
        }}
        title={t('wm.engineCenterTitle')}
        subtitle={t('wm.engineCenterSub')}
        icon={<Mail size={18} />}
      >
        <div className="wm-eng-head">
          <div className="tabs">
            <button
              type="button"
              className={'tab-btn' + (tab === 'engines' ? ' active' : '')}
              onClick={() => setTab('engines')}
            >
              <Sparkles size={13} /> {t('wm.tabEngines')}
            </button>
            <button
              type="button"
              className={'tab-btn' + (tab === 'connection' ? ' active' : '')}
              onClick={() => setTab('connection')}
            >
              <Settings2 size={13} /> {t('wm.tabConnection')}
            </button>
          </div>
          <span className="badge mono badge-ok">
            <Server size={11} /> {t('wm.activeTransport')}: {activeTransport.toUpperCase()}
          </span>
        </div>

        {loading ? (
          <div className="wm-empty" style={{ padding: 36 }}>
            <Loader2 size={20} className="t-spin" />
            <span>{t('common.loading')}</span>
          </div>
        ) : tab === 'engines' ? (
          <div className="wm-engine-grid">
            {engines.map((eng) => {
              const isBusy = busyId === eng.id;
              return (
                <article className={'wm-engine-card' + (eng.active ? ' active' : '')} key={eng.id}>
                  <div className="wm-engine-top">
                    <div>
                      <div className="wm-engine-name">
                        <strong>{eng.name}</strong>
                        <span className="badge mono">v{eng.version}</span>
                        <span className="badge mono">{eng.license}</span>
                      </div>
                      <p className="wm-engine-desc">{t(`wm.engineDesc_${eng.id}`)}</p>
                    </div>
                    {eng.active && (
                      <span className="badge badge-ok">
                        <CheckCircle2 size={11} /> {t('wm.activeDefault')}
                      </span>
                    )}
                  </div>

                  <div className="wm-engine-meta">
                    {eng.php_required ? (
                      <span className="wm-meta-tag">PHP 8.1+ · SQLite/Zero-DB</span>
                    ) : (
                      <span className="wm-meta-tag">
                        <ShieldCheck size={12} /> Go + React · {t('wm.zeroInstall')}
                      </span>
                    )}
                    {eng.installed && eng.sha256 && (
                      <span className="wm-meta-tag mono">SHA256: {eng.sha256.slice(0, 12)}</span>
                    )}
                    <a
                      href={eng.homepage}
                      target="_blank"
                      rel="noopener noreferrer"
                      className="wm-meta-link"
                    >
                      {t('wm.projectSite')} <ExternalLink size={11} />
                    </a>
                  </div>

                  {admin && (
                    <div className="wm-engine-actions">
                      {!eng.installed ? (
                        <button
                          type="button"
                          className="btn btn-primary"
                          disabled={Boolean(busyId)}
                          onClick={() => void installEngine(eng.id)}
                        >
                          {isBusy ? <Loader2 size={14} className="t-spin" /> : <Download size={14} />}
                          {isBusy ? t('wm.installing') : t('wm.installOneClick')}
                        </button>
                      ) : (
                        <>
                          {!eng.active && (
                            <button
                              type="button"
                              className="btn btn-primary"
                              disabled={Boolean(busyId)}
                              onClick={() => void activateEngine(eng.id)}
                            >
                              {isBusy ? <Loader2 size={14} className="t-spin" /> : <CheckCircle2 size={14} />}
                              {t('wm.setActive')}
                            </button>
                          )}
                          {eng.id !== 'builtin' && (
                            <button
                              type="button"
                              className="btn btn-danger-ghost"
                              disabled={Boolean(busyId)}
                              onClick={() => setConfirmRemove(eng)}
                            >
                              <Trash2 size={14} /> {t('wm.uninstall')}
                            </button>
                          )}
                        </>
                      )}
                    </div>
                  )}
                </article>
              );
            })}
          </div>
        ) : (
          <form className="form-stack" onSubmit={saveConfig}>
            <div className="form-grid-2">
              <div className="field">
                {t('wm.transportMode')}
                <Select
                  disabled={!admin}
                  value={cfg.transport || 'auto'}
                  onChange={(v) => setCfg({ ...cfg, transport: v })}
                  options={[
                    { value: 'auto', label: t('wm.transportAuto') },
                    { value: 'local', label: t('wm.transportLocal') },
                    { value: 'imap', label: t('wm.transportIMAP') },
                    { value: 'jmap', label: t('wm.transportJMAP') },
                  ]}
                />
              </div>
              <label className="field">
                {t('wm.externalUrl')}
                <input
                  className="input mono"
                  type="url"
                  disabled={!admin}
                  placeholder="https://webmail.example.com"
                  value={cfg.url}
                  onChange={(e) => setCfg({ ...cfg, url: e.target.value })}
                />
              </label>
            </div>

            <div className="form-grid-2">
              <label className="field">
                IMAP Host
                <input
                  className="input mono"
                  disabled={!admin}
                  placeholder="mail.example.com"
                  value={cfg.imap_host}
                  onChange={(e) => setCfg({ ...cfg, imap_host: e.target.value })}
                />
              </label>
              <div className="form-grid-2">
                <label className="field">
                  IMAP Port
                  <input
                    className="input mono"
                    type="number"
                    disabled={!admin}
                    value={cfg.imap_port}
                    onChange={(e) => setCfg({ ...cfg, imap_port: Number(e.target.value) })}
                  />
                </label>
                <div className="field">
                  IMAP SSL/TLS
                  <div style={{ paddingTop: 6 }}>
                    <ToggleSwitch
                      disabled={!admin}
                      checked={cfg.imap_tls}
                      onChange={(v) => setCfg({ ...cfg, imap_tls: v })}
                    />
                  </div>
                </div>
              </div>
            </div>

            <div className="form-grid-2">
              <label className="field">
                SMTP Host
                <input
                  className="input mono"
                  disabled={!admin}
                  placeholder="mail.example.com"
                  value={cfg.smtp_host}
                  onChange={(e) => setCfg({ ...cfg, smtp_host: e.target.value })}
                />
              </label>
              <div className="form-grid-2">
                <label className="field">
                  SMTP Port
                  <input
                    className="input mono"
                    type="number"
                    disabled={!admin}
                    value={cfg.smtp_port}
                    onChange={(e) => setCfg({ ...cfg, smtp_port: Number(e.target.value) })}
                  />
                </label>
                <div className="field">
                  SMTP SSL/TLS
                  <div style={{ paddingTop: 6 }}>
                    <ToggleSwitch
                      disabled={!admin}
                      checked={cfg.smtp_tls}
                      onChange={(v) => setCfg({ ...cfg, smtp_tls: v })}
                    />
                  </div>
                </div>
              </div>
            </div>

            <label className="field">
              JMAP Origin (Stalwart — {t('common.optional')})
              <input
                className="input mono"
                type="url"
                disabled={!admin}
                placeholder="https://jmap.example.com"
                value={cfg.jmap_origin}
                onChange={(e) => setCfg({ ...cfg, jmap_origin: e.target.value })}
              />
            </label>

            <div className="wm-toggle-row">
              <div>
                <div style={{ fontWeight: 600, fontSize: 13, display: 'flex', alignItems: 'center', gap: 6 }}>
                  <Globe size={14} /> {t('wm.autoSubdomain')}
                </div>
                <small style={{ color: 'var(--text-muted)', fontSize: 12 }}>{t('wm.autoSubdomainHint')}</small>
              </div>
              <ToggleSwitch
                disabled={!admin}
                checked={cfg.auto_subdomain}
                onChange={(v) => setCfg({ ...cfg, auto_subdomain: v })}
              />
            </div>

            {admin && (
              <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                <button type="button" className="btn" onClick={onClose}>
                  {t('common.cancel')}
                </button>
                <button type="submit" className="btn btn-primary" disabled={saving}>
                  {saving ? <Loader2 size={14} className="t-spin" /> : null}
                  {t('common.save')}
                </button>
              </div>
            )}
          </form>
        )}
      </Modal>

      <ConfirmModal
        open={Boolean(confirmRemove)}
        title={t('wm.uninstall')}
        message={confirmRemove ? t('wm.uninstallConfirm', { name: confirmRemove.name }) : ''}
        confirmLabel={t('wm.uninstall')}
        busy={Boolean(busyId)}
        onCancel={() => setConfirmRemove(null)}
        onConfirm={() => {
          if (confirmRemove) void uninstallEngine(confirmRemove.id);
        }}
      />
    </>
  );
}
