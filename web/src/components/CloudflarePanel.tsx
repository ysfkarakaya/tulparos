import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  AlertTriangle,
  BookOpen,
  CheckCircle2,
  Cloud,
  Copy,
  Download,
  ExternalLink,
  Globe,
  Loader2,
  Plus,
  Radio,
  RefreshCw,
  ShieldCheck,
  Unlink,
  Zap,
} from 'lucide-react';
import { api } from '../api';
import type { DomainItem, User } from '../types';
import { SiteRouterControl } from './SiteRouterControl';
import { FieldLabel, InfoTip, Modal, PasswordInput, Select, ToggleSwitch } from './UI';

export interface CloudflareStatus {
  connected: boolean;
  demo_mode: boolean;
  account_id: string;
  account_name: string;
  auto_dns_sync: boolean;
  default_proxied: boolean;
  auto_tunnel: boolean;
  live_connector: boolean;
  verified_at: string;
  connector?: {
    mode: string;
    global_sandbox: boolean;
    live_override: boolean;
    binary_available: boolean;
    binary_path: string;
    active_count: number;
  };
}

interface AutoTunnelResult {
  public_url: string;
  cname_target: string;
  connector_status: string;
  steps: string[];
}

interface CloudflareZone {
  id: string;
  name: string;
  status: string;
  name_servers: string[];
  plan: string;
}

interface Props {
  currentUser: User;
  domains: DomainItem[];
  onToast: (msg: string) => void;
  onTunnelCreated: () => void;
  onStatusChange?: (connected: boolean) => void;
}

export function CloudflarePanel({ currentUser, domains, onToast, onTunnelCreated, onStatusChange }: Props) {
  const { t } = useTranslation();
  const isAdmin = currentUser.role === 'admin';

  const [status, setStatus] = useState<CloudflareStatus | null>(null);
  const [zones, setZones] = useState<CloudflareZone[]>([]);
  const [token, setToken] = useState('');
  const [busy, setBusy] = useState(false);
  const [connBusy, setConnBusy] = useState<'toggle' | 'install' | null>(null);

  // Add Zone Modal
  const [zoneModal, setZoneModal] = useState(false);
  const [zoneDomain, setZoneDomain] = useState('');
  const [addedZoneNS, setAddedZoneNS] = useState<CloudflareZone | null>(null);

  // 1-Click Tunnel Modal
  const [oneClickOpen, setOneClickOpen] = useState(false);
  const [ocDomainId, setOcDomainId] = useState('');
  const [ocHostname, setOcHostname] = useState('');
  const [ocTarget, setOcTarget] = useState('http://127.0.0.1:80');

  // Token Setup Guide Modal
  const [guideOpen, setGuideOpen] = useState(false);

  // Last 1-click automation summary banner
  const [lastAutoResult, setLastAutoResult] = useState<AutoTunnelResult | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/status');
      setStatus(res.cloudflare);
      onStatusChange?.(Boolean(res.cloudflare.connected));
      if (res.cloudflare.connected) {
        const z = await api<{ zones: CloudflareZone[] }>('/api/v1/cloudflare/zones');
        setZones(z.zones || []);
      } else {
        setZones([]);
      }
    } catch {
      // ignore
    }
  }, [onStatusChange]);

  useEffect(() => {
    void load();
  }, [load]);

  const connect = async (rawToken: string) => {
    setBusy(true);
    try {
      const res = await api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/connect', {
        method: 'POST',
        body: JSON.stringify({
          api_token: rawToken,
          auto_dns_sync: true,
          default_proxied: true,
        }),
      });
      setStatus(res.cloudflare);
      setToken('');
      onToast(t('cf.connectedOk'));
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Cloudflare connect failed');
    } finally {
      setBusy(false);
    }
  };

  const disconnect = async () => {
    setBusy(true);
    try {
      await api('/api/v1/cloudflare/disconnect', { method: 'DELETE' });
      onToast(t('cf.disconnectedOk'));
      await load();
    } finally {
      setBusy(false);
    }
  };

  const updatePrefs = async (autoDns: boolean, defaultProx: boolean, autoTun: boolean) => {
    try {
      const res = await api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/prefs', {
        method: 'PATCH',
        body: JSON.stringify({ auto_dns_sync: autoDns, default_proxied: defaultProx, auto_tunnel: autoTun }),
      });
      setStatus(res.cloudflare);
      onToast(t('common.updatedOk'));
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    }
  };

  const syncTunnels = async () => {
    setBusy(true);
    try {
      const res = await api<{ imported: number }>('/api/v1/cloudflare/tunnels/sync', { method: 'POST' });
      onToast(t('cf.tunnelsSyncedOk', { count: res.imported }));
      onTunnelCreated();
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setBusy(false);
    }
  };

  const toggleLiveConnector = async (enable: boolean) => {
    setConnBusy('toggle');
    try {
      const res = await api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/connector/mode', {
        method: 'POST',
        body: JSON.stringify({ live: enable, auto_install: enable }),
      });
      setStatus(res.cloudflare);
      onToast(enable ? t('cf.liveSwitchedOn') : t('cf.liveSwitchedOff'));
      onTunnelCreated();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setConnBusy(null);
    }
  };

  const installCloudflared = async () => {
    setConnBusy('install');
    try {
      const res = await api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/connector/install', {
        method: 'POST',
      });
      setStatus(res.cloudflare);
      onToast(t('cf.binInstalledOk'));
      onTunnelCreated();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setConnBusy(null);
    }
  };

  const handleAddZone = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const res = await api<{ zone: CloudflareZone }>('/api/v1/cloudflare/zones', {
        method: 'POST',
        body: JSON.stringify({ domain: zoneDomain }),
      });
      setZoneModal(false);
      setZoneDomain('');
      setAddedZoneNS(res.zone);
      onToast(t('cf.zoneAddedOk'));
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setBusy(false);
    }
  };

  const handleOneClickTunnel = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const res = await api<AutoTunnelResult>('/api/v1/cloudflare/tunnels/one-click', {
        method: 'POST',
        body: JSON.stringify({
          domain_id: ocDomainId,
          hostname: ocHostname,
          local_target: ocTarget,
        }),
      });
      setOneClickOpen(false);
      setOcHostname('');
      setLastAutoResult(res);
      onToast(t('cf.tunnel1ClickOk'));
      onTunnelCreated();
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setBusy(false);
    }
  };

  const openQuickPublishForZone = (zoneName: string) => {
    const match = domains.find((d) => d.name.toLowerCase() === zoneName.toLowerCase());
    setOcDomainId(match ? match.id : '');
    setOcHostname(zoneName);
    setOcTarget('http://127.0.0.1:80');
    setOneClickOpen(true);
  };

  const copy = (txt: string) => {
    void navigator.clipboard?.writeText(txt);
    onToast(t('topbar.copied'));
  };

  return (
    <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div className="section-head" style={{ marginBottom: 0 }}>
        <div>
          <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
            <Cloud size={16} color="#f59e0b" />
            <span>{t('cf.title')}</span>
            <InfoTip text={t('cf.tip')} />
            {status?.connected ? (
              <>
                <span className="badge badge-ok" style={{ fontSize: 11 }}>
                  <CheckCircle2 size={11} /> {t('cf.connected')}
                  {status.demo_mode ? ' (Demo)' : ''}
                </span>
                {status.connector && (
                  <span
                    className={`badge mono ${
                      status.connector.mode === 'live'
                        ? status.connector.binary_available
                          ? 'badge-ok'
                          : 'badge-spark'
                        : 'badge-accent'
                    }`}
                    style={{ fontSize: 10.5 }}
                  >
                    {status.connector.mode === 'live'
                      ? status.connector.binary_available
                        ? `${t('cf.connectorLive')} (${status.connector.active_count})`
                        : t('cf.connectorMissing')
                      : t('cf.connectorSandbox')}
                  </span>
                )}
              </>
            ) : (
              <span className="badge" style={{ fontSize: 11 }}>{t('cf.disconnected')}</span>
            )}
          </h2>
          <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('cf.subtitle')}</div>
        </div>

        {status?.connected ? (
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                if (domains.length > 0 && !ocDomainId) {
                  setOcDomainId(domains[0].id);
                  setOcHostname(domains[0].name);
                }
                setOneClickOpen(true);
              }}
            >
              <Zap size={13} /> {t('cf.oneClickTunnel')}
            </button>
            <button type="button" className="btn" onClick={() => setZoneModal(true)}>
              <Plus size={13} /> {t('cf.addZone')}
            </button>
            <button type="button" className="btn" onClick={() => void syncTunnels()} disabled={busy}>
              <RefreshCw size={12} className={busy ? 't-spin' : ''} /> {t('cf.syncTunnels')}
            </button>
            <button type="button" className="btn" onClick={() => setGuideOpen(true)}>
              <BookOpen size={12} /> {t('cf.guideBtn')}
            </button>
            <button type="button" className="btn" onClick={() => void load()} title={t('topbar.refresh')}>
              <RefreshCw size={12} />
            </button>
            {isAdmin && (
              <button type="button" className="btn btn-danger-ghost" onClick={() => void disconnect()} disabled={busy}>
                <Unlink size={12} /> {t('cf.disconnectBtn')}
              </button>
            )}
          </div>
        ) : (
          <button type="button" className="btn" onClick={() => setGuideOpen(true)}>
            <BookOpen size={13} /> {t('cf.guideBtn')}
          </button>
        )}
      </div>

      {!status?.connected ? (
        <div
          style={{
            display: 'flex',
            flexDirection: 'column',
            gap: 12,
            padding: 14,
            borderRadius: 9,
            border: '1px solid var(--border-subtle)',
            background: 'var(--bg-canvas)',
          }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 8 }}>
            <span style={{ fontSize: 12.5, color: 'var(--text-secondary)' }}>{t('cf.tokenHelp')}</span>
            <div style={{ display: 'flex', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
              <button type="button" className="link-btn" onClick={() => setGuideOpen(true)}>
                <BookOpen size={12} />
                <span>{t('cf.guideBtn')}</span>
              </button>
              <a
                href="https://dash.cloudflare.com/profile/api-tokens"
                target="_blank"
                rel="noreferrer"
                className="link-btn"
                style={{ textDecoration: 'none' }}
              >
                <span>{t('cf.getTokenLink')}</span>
                <ExternalLink size={11} />
              </a>
            </div>
          </div>

          <form
            style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}
            onSubmit={(e) => {
              e.preventDefault();
              void connect(token);
            }}
          >
            <PasswordInput
              style={{ flex: 1, minWidth: 260 }}
              placeholder="Cloudflare API Token..."
              value={token}
              onChange={(e) => setToken(e.target.value)}
              disabled={!isAdmin || busy}
              required
            />
            <button type="submit" className="btn btn-primary" disabled={!isAdmin || busy || !token.trim()}>
              {busy ? <Loader2 size={13} className="t-spin" /> : <Cloud size={13} />}
              {busy ? t('common.cfVerifying') : t('cf.connectBtn')}
            </button>
            {isAdmin && (
              <button
                type="button"
                className="btn"
                disabled={busy}
                onClick={() => void connect('cf_demo_sandbox_token')}
              >
                <Zap size={12} /> {t('cf.demoBtn')}
              </button>
            )}
          </form>
        </div>
      ) : (
        <>
          {/* Live vs Simulation cloudflared Connector Control Box */}
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              flexWrap: 'wrap',
              gap: 12,
              padding: '12px 14px',
              borderRadius: 9,
              border: `1px solid ${status.live_connector ? 'rgba(16,185,129,0.4)' : 'var(--border-subtle)'}`,
              background: status.live_connector ? 'var(--status-ok-soft)' : 'var(--bg-canvas)',
            }}
          >
            <div style={{ display: 'flex', flexDirection: 'column', gap: 4, flex: 1, minWidth: 240 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                <Radio size={14} color={status.live_connector ? 'var(--status-ok)' : '#f59e0b'} />
                <strong style={{ fontSize: 13 }}>{t('cf.liveBoxTitle')}</strong>
                <span className={`badge mono ${status.live_connector ? 'badge-ok' : 'badge-spark'}`} style={{ fontSize: 10.5 }}>
                  {status.live_connector ? t('cf.liveBadge') : t('cf.simBadge')}
                </span>
                {status.connector?.binary_available && (
                  <span className="badge mono" style={{ fontSize: 10.5 }}>
                    ✓ {t('cf.binReady')}
                  </span>
                )}
              </div>
              <div style={{ fontSize: 11.5, color: 'var(--text-secondary)', lineHeight: 1.45 }}>
                {t('cf.liveBoxSub')}
              </div>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
              {isAdmin && !status.connector?.binary_available && (
                <button
                  type="button"
                  className="btn"
                  disabled={connBusy !== null}
                  onClick={() => void installCloudflared()}
                >
                  {connBusy === 'install' ? <Loader2 size={12} className="t-spin" /> : <Download size={12} />}
                  {connBusy === 'install' ? t('cf.installingBin') : t('cf.installBinBtn')}
                </button>
              )}
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                {connBusy === 'toggle' && <Loader2 size={13} className="t-spin" color="var(--accent-primary)" />}
                <span style={{ fontSize: 12.5, fontWeight: 500 }}>{t('cf.liveToggleLabel')}</span>
                <ToggleSwitch
                  checked={Boolean(status.live_connector)}
                  disabled={!isAdmin || connBusy !== null}
                  onChange={(v) => void toggleLiveConnector(v)}
                  ariaLabel="Toggle Live cloudflared Connector"
                />
              </div>
            </div>
          </div>

          {/* Built-in Toggleable TulparOS Live Web Server (Site Router) */}
          <SiteRouterControl isAdmin={isAdmin} onToast={onToast} onChanged={onTunnelCreated} />

          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(260px, 1fr))', gap: 10 }}>
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 10,
                padding: '10px 12px',
                borderRadius: 8,
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-canvas)',
              }}
            >
              <FieldLabel label={t('cf.autoDnsSync')} />
              <ToggleSwitch
                checked={status.auto_dns_sync}
                disabled={!isAdmin}
                onChange={(v) => void updatePrefs(v, status.default_proxied, status.auto_tunnel)}
              />
            </div>
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 10,
                padding: '10px 12px',
                borderRadius: 8,
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-canvas)',
              }}
            >
              <FieldLabel label={t('cf.defaultProxied')} />
              <ToggleSwitch
                checked={status.default_proxied}
                disabled={!isAdmin}
                onChange={(v) => void updatePrefs(status.auto_dns_sync, v, status.auto_tunnel)}
              />
            </div>
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 10,
                padding: '10px 12px',
                borderRadius: 8,
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-canvas)',
              }}
            >
              <FieldLabel label={t('cf.autoTunnel')} />
              <ToggleSwitch
                checked={status.auto_tunnel}
                disabled={!isAdmin}
                onChange={(v) => void updatePrefs(status.auto_dns_sync, status.default_proxied, v)}
              />
            </div>
          </div>

          {lastAutoResult && (
            <div
              style={{
                display: 'flex',
                flexDirection: 'column',
                gap: 8,
                padding: '12px 14px',
                borderRadius: 9,
                border: '1px solid rgba(34,197,94,0.35)',
                background: 'rgba(34,197,94,0.08)',
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10, flexWrap: 'wrap' }}>
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: 7, fontWeight: 600, fontSize: 13 }}>
                  <CheckCircle2 size={15} color="#22c55e" />
                  <a
                    href={lastAutoResult.public_url}
                    target="_blank"
                    rel="noreferrer"
                    className="mono"
                    style={{ color: 'var(--accent)', textDecoration: 'none' }}
                  >
                    {lastAutoResult.public_url} ↗
                  </a>
                </div>
                <button type="button" className="btn" style={{ padding: '3px 8px', fontSize: 11 }} onClick={() => setLastAutoResult(null)}>
                  {t('drawer.close')}
                </button>
              </div>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
                {(lastAutoResult.steps || []).map((st, idx) => (
                  <div key={idx} className="mono" style={{ fontSize: 11.5, color: 'var(--text-secondary)' }}>
                    ✓ {st}
                  </div>
                ))}
              </div>
            </div>
          )}

          {addedZoneNS && (
            <div className="secret-banner mono" style={{ flexDirection: 'column', alignItems: 'flex-start', gap: 6 }}>
              <strong>{addedZoneNS.name} — Nameservers (NS1 / NS2):</strong>
              <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                {addedZoneNS.name_servers.map((ns) => (
                  <button key={ns} type="button" className="copy-chip mono" onClick={() => copy(ns)}>
                    <span>{ns}</span>
                    <Copy size={11} />
                  </button>
                ))}
              </div>
            </div>
          )}

          {zones.length > 0 && (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>{t('cf.zonesTitle')}</th>
                    <th>Status</th>
                    <th>Nameservers (NS1 / NS2)</th>
                    <th>Plan</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {zones.map((z) => (
                    <tr key={z.id}>
                      <td className="mono"><strong>{z.name}</strong></td>
                      <td>
                        <span className={`badge mono ${z.status === 'active' ? 'badge-ok' : 'badge-spark'}`}>{z.status}</span>
                      </td>
                      <td>
                        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                          {(z.name_servers || []).map((ns) => (
                            <button key={ns} type="button" className="copy-chip mono" onClick={() => copy(ns)}>
                              <span>{ns}</span>
                              <Copy size={10} />
                            </button>
                          ))}
                        </div>
                      </td>
                      <td className="mono" style={{ color: 'var(--text-muted)' }}>{z.plan || 'Free'}</td>
                      <td style={{ textAlign: 'right' }}>
                        <button
                          type="button"
                          className="btn btn-primary"
                          style={{ padding: '4px 10px', fontSize: 12 }}
                          onClick={() => openQuickPublishForZone(z.name)}
                        >
                          <Zap size={11} /> {t('cf.publishZone')}
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}

      {/* Add Zone Modal */}
      <Modal
        open={zoneModal}
        onClose={() => setZoneModal(false)}
        title={t('cf.addZone')}
        subtitle={t('cf.subtitle')}
        icon={<Globe size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setZoneModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="cf-zone-form" className="btn btn-primary" disabled={busy}>
              {busy && <Loader2 size={13} className="t-spin" />}
              {busy ? t('common.processing') : t('cf.addZone')}
            </button>
          </>
        }
      >
        <form id="cf-zone-form" className="form-stack" onSubmit={handleAddZone}>
          <label className="field">
            <FieldLabel label={t('domains.domainName')} />
            <input
              className="input mono"
              placeholder="example.com"
              value={zoneDomain}
              onChange={(e) => setZoneDomain(e.target.value)}
              autoFocus
              required
            />
          </label>
        </form>
      </Modal>

      {/* 1-Click Cloudflare Tunnel Modal */}
      <Modal
        open={oneClickOpen}
        onClose={() => setOneClickOpen(false)}
        title={t('cf.oneClickTunnel')}
        subtitle={t('cf.oneClickSub')}
        icon={<Zap size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setOneClickOpen(false)}>{t('common.cancel')}</button>
            <button type="submit" form="cf-1click-form" className="btn btn-primary" disabled={busy}>
              {busy ? <Loader2 size={13} className="t-spin" /> : <Zap size={13} />}
              {busy ? t('common.cfWorking') : t('cf.publishNow')}
            </button>
          </>
        }
      >
        <form id="cf-1click-form" className="form-stack" onSubmit={handleOneClickTunnel}>
          {domains.length > 0 && (
            <div className="field">
              <FieldLabel label="TulparOS Domain (optional)" />
              <Select
                mono
                value={ocDomainId}
                onChange={(val) => {
                  setOcDomainId(val);
                  const found = domains.find((d) => d.id === val);
                  if (found) setOcHostname(found.name);
                }}
                options={[
                  { value: '', label: 'Custom Hostname' },
                  ...domains.map((d) => ({ value: d.id, label: d.name, badge: d.runtime_type })),
                ]}
              />
            </div>
          )}
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Public HTTPS Hostname" />
              <input
                className="input mono"
                placeholder="app.example.com"
                value={ocHostname}
                onChange={(e) => setOcHostname(e.target.value)}
                required
              />
            </label>
            <label className="field">
              <FieldLabel label="Local Target" />
              <input
                className="input mono"
                value={ocTarget}
                onChange={(e) => setOcTarget(e.target.value)}
                required
              />
            </label>
          </div>
        </form>
      </Modal>
      {/* Cloudflare API Token Setup Guide Modal */}
      <Modal
        open={guideOpen}
        onClose={() => setGuideOpen(false)}
        size="lg"
        title={t('cf.guideTitle')}
        subtitle={t('cf.guideSub')}
        icon={<BookOpen size={16} />}
        footer={
          <>
            <a
              href="https://dash.cloudflare.com/profile/api-tokens"
              target="_blank"
              rel="noreferrer"
              className="btn btn-primary"
              style={{ textDecoration: 'none' }}
            >
              <span>{t('cf.guideOpenCf')}</span>
              <ExternalLink size={13} />
            </a>
            <button type="button" className="btn" onClick={() => setGuideOpen(false)}>
              {t('drawer.close')}
            </button>
          </>
        }
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          {/* Step 1 */}
          <div
            style={{
              display: 'flex',
              gap: 12,
              padding: 12,
              borderRadius: 9,
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
            }}
          >
            <div
              className="mono"
              style={{
                width: 24,
                height: 24,
                borderRadius: 999,
                background: 'var(--accent-soft, rgba(56,189,248,0.14))',
                color: 'var(--accent)',
                display: 'grid',
                placeItems: 'center',
                fontWeight: 700,
                fontSize: 12,
                flexShrink: 0,
              }}
            >
              1
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6, minWidth: 0 }}>
              <div style={{ fontWeight: 600, fontSize: 13 }}>{t('cf.guideStep1Title')}</div>
              <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', lineHeight: 1.55 }}>
                {t('cf.guideStep1Desc')}
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                <button type="button" className="copy-chip mono" onClick={() => copy('TulparOS')}>
                  <span>TulparOS</span>
                  <Copy size={11} />
                </button>
                <a
                  href="https://dash.cloudflare.com/profile/api-tokens"
                  target="_blank"
                  rel="noreferrer"
                  className="link-btn"
                  style={{ textDecoration: 'none', fontSize: 12 }}
                >
                  <span>dash.cloudflare.com/profile/api-tokens</span>
                  <ExternalLink size={11} />
                </a>
              </div>
            </div>
          </div>

          {/* Step 2 */}
          <div
            style={{
              display: 'flex',
              gap: 12,
              padding: 12,
              borderRadius: 9,
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
            }}
          >
            <div
              className="mono"
              style={{
                width: 24,
                height: 24,
                borderRadius: 999,
                background: 'var(--accent-soft, rgba(56,189,248,0.14))',
                color: 'var(--accent)',
                display: 'grid',
                placeItems: 'center',
                fontWeight: 700,
                fontSize: 12,
                flexShrink: 0,
              }}
            >
              2
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8, minWidth: 0, flex: 1 }}>
              <div style={{ fontWeight: 600, fontSize: 13 }}>{t('cf.guideStep2Title')}</div>
              <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', lineHeight: 1.55 }}>
                {t('cf.guideStep2Desc')}
              </div>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                <span className="badge mono badge-ok">Include: All accounts</span>
                <span className="badge mono">Cloudflare Tunnel: Read + Edit</span>
                <span className="badge mono">Account Settings: Read</span>
              </div>
              <div
                style={{
                  display: 'flex',
                  alignItems: 'flex-start',
                  gap: 8,
                  padding: '8px 10px',
                  borderRadius: 7,
                  border: '1px solid rgba(239,68,68,0.35)',
                  background: 'rgba(239,68,68,0.08)',
                  fontSize: 12,
                  color: 'var(--text-primary)',
                  lineHeight: 1.5,
                }}
              >
                <AlertTriangle size={14} color="#ef4444" style={{ flexShrink: 0, marginTop: 2 }} />
                <span>{t('cf.guideDenyWarn')}</span>
              </div>
            </div>
          </div>

          {/* Step 3 */}
          <div
            style={{
              display: 'flex',
              gap: 12,
              padding: 12,
              borderRadius: 9,
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
            }}
          >
            <div
              className="mono"
              style={{
                width: 24,
                height: 24,
                borderRadius: 999,
                background: 'var(--accent-soft, rgba(56,189,248,0.14))',
                color: 'var(--accent)',
                display: 'grid',
                placeItems: 'center',
                fontWeight: 700,
                fontSize: 12,
                flexShrink: 0,
              }}
            >
              3
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 8, minWidth: 0 }}>
              <div style={{ fontWeight: 600, fontSize: 13 }}>{t('cf.guideStep3Title')}</div>
              <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', lineHeight: 1.55 }}>
                {t('cf.guideStep3Desc')}
              </div>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                <span className="badge mono badge-ok">Include: All zones</span>
                <span className="badge mono">Zone: Read + Edit</span>
                <span className="badge mono">DNS: Read + Edit</span>
              </div>
            </div>
          </div>

          {/* Step 4 */}
          <div
            style={{
              display: 'flex',
              gap: 12,
              padding: 12,
              borderRadius: 9,
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
            }}
          >
            <div
              className="mono"
              style={{
                width: 24,
                height: 24,
                borderRadius: 999,
                background: 'var(--accent-soft, rgba(56,189,248,0.14))',
                color: 'var(--accent)',
                display: 'grid',
                placeItems: 'center',
                fontWeight: 700,
                fontSize: 12,
                flexShrink: 0,
              }}
            >
              4
            </div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6, minWidth: 0 }}>
              <div style={{ fontWeight: 600, fontSize: 13 }}>{t('cf.guideStep4Title')}</div>
              <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', lineHeight: 1.55 }}>
                {t('cf.guideStep4Desc')}
              </div>
            </div>
          </div>

          {/* Summary Table */}
          <div>
            <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--text-muted)', marginBottom: 6 }}>
              {t('cf.guideTableTitle')}
            </div>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>{t('cf.guideColPolicy')}</th>
                    <th>{t('cf.guideColPerm')}</th>
                    <th>{t('cf.guideColLevel')}</th>
                    <th>{t('cf.guideColPurpose')}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    <td className="mono">Account</td>
                    <td className="mono"><strong>Cloudflare Tunnel</strong></td>
                    <td><span className="badge mono badge-ok">Read + Edit</span></td>
                    <td style={{ fontSize: 12 }}>{t('cf.guidePurpTunnel')}</td>
                  </tr>
                  <tr>
                    <td className="mono">Account</td>
                    <td className="mono"><strong>Account Settings</strong></td>
                    <td><span className="badge mono">Read</span></td>
                    <td style={{ fontSize: 12 }}>{t('cf.guidePurpAccount')}</td>
                  </tr>
                  <tr>
                    <td className="mono">Zone</td>
                    <td className="mono"><strong>Zone</strong></td>
                    <td><span className="badge mono badge-ok">Read + Edit</span></td>
                    <td style={{ fontSize: 12 }}>{t('cf.guidePurpZone')}</td>
                  </tr>
                  <tr>
                    <td className="mono">Zone</td>
                    <td className="mono"><strong>DNS</strong></td>
                    <td><span className="badge mono badge-ok">Read + Edit</span></td>
                    <td style={{ fontSize: 12 }}>{t('cf.guidePurpDns')}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>

          {/* Security Note */}
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 8,
              padding: '9px 12px',
              borderRadius: 8,
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
              fontSize: 12,
              color: 'var(--text-secondary)',
            }}
          >
            <ShieldCheck size={15} color="#22c55e" style={{ flexShrink: 0 }} />
            <span>{t('cf.guideSecurityNote')}</span>
          </div>
        </div>
      </Modal>
    </section>
  );
}
