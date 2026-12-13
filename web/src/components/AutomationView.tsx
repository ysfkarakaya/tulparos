import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Copy, ExternalLink, KeyRound, Pencil, Plus, ShieldCheck, Trash2, Webhook as WebhookIcon } from 'lucide-react';
import type { APIKeyItem, Branding, TemplateItem, User, WebhookItem } from '../types';
import { AccessShieldPanel } from './AccessShieldPanel';
import { FieldLabel, InfoTip, Modal, ToggleSwitch } from './UI';

interface AutomationViewProps {
  currentUser: User;
  onRefreshMe: () => void;
  onToast: (msg: string) => void;
  routeTab?: string;
  onTabChange?: (tab?: string) => void;
}

const VALID_AUTO_TABS = new Set(['apikeys', 'webhooks', '2fa', 'shield', 'templates', 'branding']);

export function AutomationView({ currentUser, onRefreshMe, onToast, routeTab, onTabChange }: AutomationViewProps) {
  const { t } = useTranslation();
  const isAdmin = currentUser.role === 'admin';
  const [tab, setTab] = useState<'apikeys' | 'webhooks' | '2fa' | 'shield' | 'templates' | 'branding'>(() =>
    routeTab && VALID_AUTO_TABS.has(routeTab)
      ? (routeTab as 'apikeys' | 'webhooks' | '2fa' | 'shield' | 'templates' | 'branding')
      : 'apikeys',
  );

  useEffect(() => {
    if (routeTab && VALID_AUTO_TABS.has(routeTab)) {
      setTab(routeTab as 'apikeys' | 'webhooks' | '2fa' | 'shield' | 'templates' | 'branding');
    } else if (!routeTab) {
      setTab('apikeys');
    }
  }, [routeTab]);

  const switchTab = (next: 'apikeys' | 'webhooks' | '2fa' | 'shield' | 'templates' | 'branding') => {
    setTab(next);
    onTabChange?.(next === 'apikeys' ? undefined : next);
  };

  const [keys, setKeys] = useState<APIKeyItem[]>([]);
  const [keyName, setKeyName] = useState('');
  const [newKeySecret, setNewKeySecret] = useState<string | null>(null);

  const [webhooks, setWebhooks] = useState<WebhookItem[]>([]);
  const [whName, setWhName] = useState('');
  const [whURL, setWhURL] = useState('');
  const [newWhSecret, setNewWhSecret] = useState<string | null>(null);
  const [editWh, setEditWh] = useState<WebhookItem | null>(null);

  const [totpSecret, setTotpSecret] = useState<string | null>(null);
  const [totpURL, setTotpURL] = useState<string | null>(null);
  const [totpCode, setTotpCode] = useState('');

  const [templates, setTemplates] = useState<TemplateItem[]>([]);
  const [editingTpl, setEditingTpl] = useState<TemplateItem | null>(null);
  const [branding, setBranding] = useState<Branding>(currentUser.branding || {});

  useEffect(() => {
    setBranding(currentUser.branding || {});
  }, [currentUser]);

  const loadData = useCallback(async () => {
    const [kRes, wRes, tRes] = await Promise.all([
      fetch('/api/v1/api-keys'),
      fetch('/api/v1/webhooks'),
      fetch('/api/v1/templates'),
    ]);
    if (kRes.ok) setKeys(((await kRes.json()) as { api_keys: APIKeyItem[] }).api_keys || []);
    if (wRes.ok) setWebhooks(((await wRes.json()) as { webhooks: WebhookItem[] }).webhooks || []);
    if (tRes.ok) setTemplates(((await tRes.json()) as { templates: TemplateItem[] }).templates || []);
  }, []);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const createKey = async (e: React.FormEvent) => {
    e.preventDefault();
    const res = await fetch('/api/v1/api-keys', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: keyName, scopes: ['read', 'write'] }),
    });
    if (res.ok) {
      const data = (await res.json()) as { secret: string };
      setNewKeySecret(data.secret);
      setKeyName('');
      void loadData();
      onToast(t('automation.keyCreated'));
    }
  };

  const deleteKey = async (id: string) => {
    if ((await fetch(`/api/v1/api-keys/${id}`, { method: 'DELETE' })).ok) {
      void loadData();
    }
  };

  const createWebhook = async (e: React.FormEvent) => {
    e.preventDefault();
    const res = await fetch('/api/v1/webhooks', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: whName, url: whURL, events: ['user.*', 'service.*'] }),
    });
    if (res.ok) {
      const data = (await res.json()) as { secret: string };
      setNewWhSecret(data.secret);
      setWhName('');
      setWhURL('');
      void loadData();
      onToast(t('automation.webhookCreated'));
    }
  };

  const deleteWebhook = async (id: string) => {
    if ((await fetch(`/api/v1/webhooks/${id}`, { method: 'DELETE' })).ok) {
      onToast(t('common.deletedOk'));
      void loadData();
    }
  };

  const saveWebhookEdit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editWh) return;
    const res = await fetch(`/api/v1/webhooks/${editWh.id}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: editWh.name, url: editWh.url, enabled: editWh.enabled }),
    });
    if (res.ok) {
      setEditWh(null);
      onToast(t('common.updatedOk'));
      void loadData();
    }
  };

  const start2FA = async () => {
    const res = await fetch('/api/v1/auth/2fa/setup', { method: 'POST' });
    if (res.ok) {
      const data = (await res.json()) as { secret: string; otpauth_url: string };
      setTotpSecret(data.secret);
      setTotpURL(data.otpauth_url);
    }
  };

  const confirm2FA = async (e: React.FormEvent) => {
    e.preventDefault();
    const res = await fetch('/api/v1/auth/2fa/confirm', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ code: totpCode }),
    });
    if (res.ok) {
      setTotpSecret(null);
      setTotpCode('');
      onRefreshMe();
      onToast(t('automation.totpEnabled'));
    } else {
      onToast(t('automation.totpInvalid'));
    }
  };

  const [disable2FAInput, setDisable2FAInput] = useState('');
  const disable2FA = async (e: React.FormEvent) => {
    e.preventDefault();
    const val = disable2FAInput.trim();
    if (!val) {
      onToast('2FA kapatmak için mevcut şifrenizi veya 6 haneli doğrulama kodunu girin.');
      return;
    }
    const payload = /^\d{6}$/.test(val) ? { totp_code: val } : { password: val };
    const res = await fetch('/api/v1/auth/2fa/disable', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    if (res.ok) {
      setDisable2FAInput('');
      onRefreshMe();
      onToast(t('automation.totpDisabled'));
    } else {
      const errBody = (await res.json().catch(() => ({}))) as { error?: string };
      onToast(errBody.error || t('automation.totpInvalid'));
    }
  };

  const saveBranding = async (e: React.FormEvent) => {
    e.preventDefault();
    const res = await fetch('/api/v1/branding', {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(branding),
    });
    if (res.ok) {
      onRefreshMe();
      onToast(t('automation.brandingSaved'));
    } else {
      const errBody = (await res.json().catch(() => ({}))) as { error?: string };
      onToast(errBody.error || 'Failed to save branding');
    }
  };

  const saveTemplate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingTpl) return;
    const res = await fetch('/api/v1/templates', {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(editingTpl),
    });
    if (res.ok) {
      setEditingTpl(null);
      void loadData();
      onToast(t('packages.save'));
    }
  };

  const copySecret = (val: string) => {
    void navigator.clipboard?.writeText(val);
    onToast(t('topbar.copied'));
  };

  return (
    <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
      <div className="section-head" style={{ marginBottom: 0 }}>
        <div>
          <h2 className="section-title">{t('automation.title')}</h2>
          <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('automation.subtitle')}</div>
        </div>
        <a className="btn" href="/api/v1/docs" target="_blank" rel="noreferrer" style={{ textDecoration: 'none' }}>
          <ExternalLink size={13} />
          OpenAPI 3.1
        </a>
      </div>

      <div className="tabs" style={{ alignSelf: 'flex-start', flexWrap: 'wrap' }}>
        {(['apikeys', 'webhooks', '2fa', ...(isAdmin ? (['shield'] as const) : []), 'templates', 'branding'] as const).map((k) => (
          <button key={k} type="button" className={`tab-btn ${tab === k ? 'active' : ''}`} onClick={() => switchTab(k)}>
            {t(`automation.tab_${k}`)}
          </button>
        ))}
      </div>

      {tab === 'shield' && isAdmin && <AccessShieldPanel onToast={onToast} />}

      {tab === 'apikeys' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }} onSubmit={createKey}>
            <input
              className="input"
              style={{ maxWidth: 300 }}
              placeholder="WHMCS / WISECP / FOSSBilling"
              value={keyName}
              onChange={(e) => setKeyName(e.target.value)}
              required
            />
            <button type="submit" className="btn btn-primary">
              <Plus size={14} />
              {t('automation.createKey')}
            </button>
          </form>

          {newKeySecret && (
            <div className="secret-banner mono">
              <span>{newKeySecret}</span>
              <button type="button" className="btn" onClick={() => copySecret(newKeySecret)}>
                <Copy size={12} /> {t('topbar.copy')}
              </button>
            </div>
          )}

          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Prefix</th>
                  <th>Scopes</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {keys.map((k) => (
                  <tr key={k.id}>
                    <td><strong>{k.name}</strong></td>
                    <td className="mono">{k.key_prefix}••••••••</td>
                    <td className="mono">{k.scopes.join(', ')}</td>
                    <td style={{ textAlign: 'right' }}>
                      <button type="button" className="btn" onClick={() => void deleteKey(k.id)}>
                        <Trash2 size={12} />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {tab === 'webhooks' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 6, fontSize: 12, color: 'var(--text-secondary)' }}>
            <span>HMAC-SHA256 Webhooks</span>
            <InfoTip text={t('tips.hmacWebhook')} />
          </div>
          <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }} onSubmit={createWebhook}>
            <input className="input" style={{ maxWidth: 200 }} placeholder="Name" value={whName} onChange={(e) => setWhName(e.target.value)} required />
            <input className="input" style={{ maxWidth: 320 }} placeholder="https://hooks.example.com/tulpar" value={whURL} onChange={(e) => setWhURL(e.target.value)} required />
            <button type="submit" className="btn btn-primary">
              <WebhookIcon size={14} />
              {t('automation.createWebhook')}
            </button>
          </form>

          {newWhSecret && (
            <div className="secret-banner mono">
              <span>HMAC Secret: {newWhSecret}</span>
              <button type="button" className="btn" onClick={() => copySecret(newWhSecret)}>
                <Copy size={12} />
              </button>
            </div>
          )}

          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Name</th>
                  <th>Endpoint</th>
                  <th>Events</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {webhooks.map((w) => (
                  <tr key={w.id}>
                    <td><strong>{w.name}</strong></td>
                    <td className="mono">{w.url}</td>
                    <td className="mono">{w.events.join(', ')}</td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 5 }}>
                        <button type="button" className="btn" onClick={() => setEditWh({ ...w })} title={t('common.edit')}>
                          <Pencil size={12} />
                        </button>
                        <button type="button" className="btn btn-icon btn-danger-ghost" onClick={() => void deleteWebhook(w.id)} title={t('common.delete')}>
                          <Trash2 size={12} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {tab === '2fa' && (
        <div style={{ maxWidth: 460, display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
            <ShieldCheck size={18} color={currentUser.totp_enabled ? 'var(--status-ok)' : 'var(--text-muted)'} />
            <strong>
              {currentUser.totp_enabled ? t('automation.totpActive') : t('automation.totpInactive')}
            </strong>
            <InfoTip text={t('tips.totp2fa')} />
          </div>

          {currentUser.totp_enabled ? (
            <form className="form-stack" onSubmit={disable2FA} style={{ maxWidth: 340 }}>
              <label className="field">
                <span>Mevcut Şifre veya 6 Haneli 2FA Kodu</span>
                <input
                  className="input"
                  type="password"
                  placeholder="Şifreniz veya 123456"
                  value={disable2FAInput}
                  onChange={(e) => setDisable2FAInput(e.target.value)}
                  required
                />
              </label>
              <button type="submit" className="btn" style={{ alignSelf: 'flex-start' }}>
                {t('automation.disable2fa')}
              </button>
            </form>
          ) : !totpSecret ? (
            <button type="button" className="btn btn-primary" onClick={() => void start2FA()} style={{ alignSelf: 'flex-start' }}>
              <KeyRound size={14} />
              {t('automation.setup2fa')}
            </button>
          ) : (
            <form className="form-stack" onSubmit={confirm2FA}>
              <div className="secret-banner mono" style={{ flexDirection: 'column', alignItems: 'flex-start', gap: 6 }}>
                <div>Secret: <strong>{totpSecret}</strong></div>
                <div style={{ fontSize: 11, wordBreak: 'break-all', color: 'var(--text-muted)' }}>{totpURL}</div>
              </div>
              <label className="field">
                <span>{t('auth.totpCode')}</span>
                <input className="input mono" maxLength={6} placeholder="123456" value={totpCode} onChange={(e) => setTotpCode(e.target.value)} required />
              </label>
              <button type="submit" className="btn btn-primary">{t('automation.confirm2fa')}</button>
            </form>
          )}
        </div>
      )}

      {tab === 'templates' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
          {templates.map((tpl) =>
            editingTpl?.id === tpl.id ? (
              <form key={tpl.id} className="card form-stack" style={{ background: 'var(--bg-elevated)' }} onSubmit={saveTemplate}>
                <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span className="badge badge-accent mono">{tpl.event_key} ({tpl.locale.toUpperCase()})</span>
                </div>
                <input
                  className="input"
                  value={editingTpl.subject}
                  onChange={(e) => setEditingTpl({ ...editingTpl, subject: e.target.value })}
                  required
                />
                <textarea
                  className="input mono"
                  rows={3}
                  value={editingTpl.body}
                  onChange={(e) => setEditingTpl({ ...editingTpl, body: e.target.value })}
                  required
                />
                <div style={{ display: 'flex', gap: 8 }}>
                  <button type="submit" className="btn btn-primary">{t('packages.save')}</button>
                  <button type="button" className="btn" onClick={() => setEditingTpl(null)}>{t('drawer.close')}</button>
                </div>
              </form>
            ) : (
              <div key={tpl.id} className="card" style={{ background: 'var(--bg-elevated)' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 6 }}>
                  <div style={{ display: 'flex', gap: 6 }}>
                    <span className="badge badge-accent mono">{tpl.event_key}</span>
                    <span className="badge mono">{tpl.locale.toUpperCase()}</span>
                  </div>
                  <button type="button" className="btn" onClick={() => setEditingTpl(tpl)}>
                    Edit
                  </button>
                </div>
                <div style={{ fontWeight: 600, marginBottom: 4 }}>{tpl.subject}</div>
                <div className="mono" style={{ fontSize: 12, color: 'var(--text-secondary)' }}>{tpl.body}</div>
              </div>
            )
          )}
        </div>
      )}

      {tab === 'branding' && (
        <form className="form-stack" style={{ maxWidth: 460 }} onSubmit={saveBranding}>
          <label className="field">
            <FieldLabel label="Brand Name (White-Label)" tip={t('tips.whiteLabel')} />
            <input
              className="input"
              placeholder="TulparOS / AnadoluCloud"
              value={branding.brand_name || ''}
              onChange={(e) => setBranding({ ...branding, brand_name: e.target.value })}
            />
          </label>
          <label className="field">
            <span>Accent Color</span>
            <input
              className="input mono"
              placeholder="#0ea5e9"
              value={branding.accent_color || ''}
              onChange={(e) => setBranding({ ...branding, accent_color: e.target.value })}
            />
          </label>
          <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
            <label className="field">
              <span>NS1</span>
              <input className="input mono" placeholder="ns1.domain.com" value={branding.ns1 || ''} onChange={(e) => setBranding({ ...branding, ns1: e.target.value })} />
            </label>
            <label className="field">
              <span>NS2</span>
              <input className="input mono" placeholder="ns2.domain.com" value={branding.ns2 || ''} onChange={(e) => setBranding({ ...branding, ns2: e.target.value })} />
            </label>
          </div>
          <button type="submit" className="btn btn-primary" style={{ alignSelf: 'flex-start' }}>
            {t('packages.save')}
          </button>
        </form>
      )}

      <Modal
        open={Boolean(editWh)}
        onClose={() => setEditWh(null)}
        title={editWh ? `${t('common.edit')}: ${editWh.name}` : ''}
        icon={<WebhookIcon size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setEditWh(null)}>{t('common.cancel')}</button>
            <button type="submit" form="edit-wh-form" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        {editWh && (
          <form id="edit-wh-form" className="form-stack" onSubmit={saveWebhookEdit}>
            <label className="field">
              <FieldLabel label="Name" />
              <input className="input" value={editWh.name} onChange={(e) => setEditWh({ ...editWh, name: e.target.value })} required />
            </label>
            <label className="field">
              <FieldLabel label="Endpoint URL" />
              <input className="input mono" value={editWh.url} onChange={(e) => setEditWh({ ...editWh, url: e.target.value })} required />
            </label>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', padding: '10px 12px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-canvas)' }}>
              <FieldLabel label="Active / Enabled" />
              <ToggleSwitch checked={editWh.enabled} onChange={(v) => setEditWh({ ...editWh, enabled: v })} />
            </div>
          </form>
        )}
      </Modal>
    </section>
  );
}
