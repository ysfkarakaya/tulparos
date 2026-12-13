import { GitRollback } from './GitRollback';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  AlertTriangle,
  BookOpen,
  CheckCircle2,
  Cloud,
  Copy,
  Download,
  ExternalLink,
  GitBranch,
  Globe,
  Loader2,
  Pencil,
  Play,
  Plus,
  Power,
  Radio,
  RefreshCw,
  Search,
  Settings2,
  ShieldCheck,
  Terminal,
  Trash2,
  Unlink,
  Zap,
} from 'lucide-react';
import { api } from '../api';
import type { DomainItem, User } from '../types';
import type { SiteRouterStatus } from './SiteRouterControl';
import { ConfirmModal, FieldLabel, InfoTip, Modal, PasswordInput, Select, ToggleSwitch } from './UI';

export type TunnelsTabId = 'tunnels' | 'zones' | 'git' | 'settings';

interface CloudflareStatus {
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

interface CloudflareZone {
  id: string;
  name: string;
  status: string;
  name_servers: string[];
  plan: string;
}

interface TunnelItem {
  id: string;
  provider: 'cloudflare' | 'tailscale';
  name: string;
  public_hostname: string;
  local_target: string;
  status: 'running' | 'stopped';
  has_token: boolean;
  cf_tunnel_id?: string;
  connector_status?: string;
  created_at: string;
}

interface GitDeployItem {
  id: string;
  domain_id: string;
  domain_name: string;
  repo_url: string;
  branch: string;
  build_cmd: string;
  webhook_url: string;
  last_commit: string;
  last_status: string;
  last_log: string;
  rollback_version?: string;
  last_deployed_at?: string;
}

interface AutoTunnelResult {
  public_url: string;
  cname_target: string;
  connector_status: string;
  steps: string[];
}

interface Props {
  currentUser: User;
  domains: DomainItem[];
  routeTab?: string;
  onTabChange?: (tab?: string) => void;
  onToast: (msg: string) => void;
}

const VALID_TABS: TunnelsTabId[] = ['tunnels', 'zones', 'git', 'settings'];

export function TunnelsWorkspace({ currentUser, domains, routeTab, onTabChange, onToast }: Props) {
  const { t } = useTranslation();
  const isAdmin = currentUser.role === 'admin';

  const [tab, setTab] = useState<TunnelsTabId>(() =>
    routeTab && VALID_TABS.includes(routeTab as TunnelsTabId) ? (routeTab as TunnelsTabId) : 'tunnels',
  );

  useEffect(() => {
    if (routeTab && VALID_TABS.includes(routeTab as TunnelsTabId)) {
      setTab(routeTab as TunnelsTabId);
    } else if (!routeTab) {
      setTab('tunnels');
    }
  }, [routeTab]);

  const switchTab = (next: TunnelsTabId) => {
    setTab(next);
    onTabChange?.(next === 'tunnels' ? undefined : next);
  };

  // Core live state
  const [cf, setCf] = useState<CloudflareStatus | null>(null);
  const [zones, setZones] = useState<CloudflareZone[]>([]);
  const [router, setRouter] = useState<SiteRouterStatus | null>(null);
  const [routerPort, setRouterPort] = useState(8088);
  const [tunnels, setTunnels] = useState<TunnelItem[]>([]);
  const [gitDeploys, setGitDeploys] = useState<GitDeployItem[]>([]);
  const [zoneQuery, setZoneQuery] = useState('');

  // Inline states
  const [tokenInput, setTokenInput] = useState('');
  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [lastAutoResult, setLastAutoResult] = useState<AutoTunnelResult | null>(null);
  const [addedZoneNS, setAddedZoneNS] = useState<CloudflareZone | null>(null);
  const [gitSecretBanner, setGitSecretBanner] = useState<string | null>(null);

  // Modals
  const [guideOpen, setGuideOpen] = useState(false);
  const [zoneModal, setZoneModal] = useState(false);
  const [zoneDomain, setZoneDomain] = useState('');

  const [publishModal, setPublishModal] = useState(false);
  const [pubManual, setPubManual] = useState(false);
  const [pubProvider, setPubProvider] = useState<'cloudflare' | 'tailscale'>('cloudflare');
  const [pubDomainId, setPubDomainId] = useState('');
  const [pubName, setPubName] = useState('');
  const [pubHost, setPubHost] = useState('');
  const [pubTarget, setPubTarget] = useState('http://127.0.0.1:8088');
  const [pubToken, setPubToken] = useState('');

  const [editTun, setEditTun] = useState<(TunnelItem & { token: string }) | null>(null);
  const [logModal, setLogModal] = useState<{ title: string; text: string; reload?: () => Promise<void> } | null>(null);

  const [gitModal, setGitModal] = useState(false);
  const [gitDomain, setGitDomain] = useState('');
  const [gitRepo, setGitRepo] = useState('');
  const [gitBranch, setGitBranch] = useState('main');
  const [gitBuild, setGitBuild] = useState('');
  const [editGit, setEditGit] = useState<GitDeployItem | null>(null);

  const [confirmDel, setConfirmDel] = useState<{ label: string; run: () => Promise<void> } | null>(null);

  const loadAll = useCallback(async () => {
    try {
      const [cfRes, rtRes, tunRes, gitRes] = await Promise.all([
        api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/status').catch(() => ({ cloudflare: null as unknown as CloudflareStatus })),
        api<{ router: SiteRouterStatus }>('/api/v1/webstack/router/status').catch(() => ({ router: null as unknown as SiteRouterStatus })),
        api<{ tunnels: TunnelItem[] }>('/api/v1/tunnels').catch(() => ({ tunnels: [] })),
        api<{ deploys: GitDeployItem[] }>('/api/v1/git-deploys').catch(() => ({ deploys: [] })),
      ]);
      if (cfRes.cloudflare) setCf(cfRes.cloudflare);
      if (rtRes.router) {
        setRouter(rtRes.router);
        if (rtRes.router.listen_port > 0) setRouterPort(rtRes.router.listen_port);
      }
      setTunnels(tunRes.tunnels || []);
      setGitDeploys(gitRes.deploys || []);
      if (cfRes.cloudflare?.connected) {
        const z = await api<{ zones: CloudflareZone[] }>('/api/v1/cloudflare/zones').catch(() => ({ zones: [] }));
        setZones(z.zones || []);
      } else {
        setZones([]);
      }
    } catch {
      // ignore transient errors
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  useEffect(() => {
    if (domains.length > 0 && !gitDomain) {
      setGitDomain(domains[0].id);
    }
  }, [domains, gitDomain]);

  const copy = (txt: string) => {
    void navigator.clipboard?.writeText(txt);
    onToast(t('topbar.copied'));
  };

  const run = async (key: string, fn: () => Promise<void>) => {
    if (busyKey) return;
    setBusyKey(key);
    try {
      await fn();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setBusyKey(null);
    }
  };

  const defaultTarget = router?.running && router.target_url ? router.target_url : 'http://127.0.0.1:8088';

  const openPublishModal = (presetHost = '', manual = false) => {
    const domMatch = presetHost
      ? domains.find((d) => d.name.toLowerCase() === presetHost.toLowerCase())
      : domains[0];
    setPubProvider('cloudflare');
    setPubManual(manual || !cf?.connected);
    setPubDomainId(domMatch ? domMatch.id : '');
    setPubHost(presetHost || domMatch?.name || '');
    setPubName('');
    setPubTarget(defaultTarget);
    setPubToken('');
    setPublishModal(true);
  };

  const connectCF = (rawToken: string) =>
    run('cf-connect', async () => {
      await api('/api/v1/cloudflare/connect', {
        method: 'POST',
        body: JSON.stringify({ api_token: rawToken, auto_dns_sync: true, default_proxied: true }),
      });
      setTokenInput('');
      onToast(t('cf.connectedOk'));
      await loadAll();
    });

  const toggleLiveCloudflared = (enable: boolean) =>
    run('cf-live', async () => {
      const res = await api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/connector/mode', {
        method: 'POST',
        body: JSON.stringify({ live: enable, auto_install: enable }),
      });
      setCf(res.cloudflare);
      onToast(enable ? t('cf.liveSwitchedOn') : t('cf.liveSwitchedOff'));
      await loadAll();
    });

  const toggleSiteRouter = (enable: boolean) =>
    run('router-toggle', async () => {
      const res = await api<{ router: SiteRouterStatus; synced_tunnels: number }>('/api/v1/webstack/router/toggle', {
        method: 'POST',
        body: JSON.stringify({ enabled: enable, port: routerPort, sync_tunnels: true }),
      });
      setRouter(res.router);
      onToast(
        enable
          ? t('cf.routerStartedOk', { addr: res.router.listen_addr, synced: res.synced_tunnels })
          : t('cf.routerStoppedOk'),
      );
      await loadAll();
    });

  const openRouterLogs = async () => {
    const res = await api<{ logs: string[] }>('/api/v1/webstack/router/logs');
    setLogModal({
      title: `${t('cf.routerTitle')} (${router?.listen_addr || '127.0.0.1:8088'})`,
      text: (res.logs || []).join('\n'),
      reload: async () => {
        const fresh = await api<{ logs: string[] }>('/api/v1/webstack/router/logs');
        setLogModal((prev) => (prev ? { ...prev, text: (fresh.logs || []).join('\n') } : null));
      },
    });
  };

  const openTunnelLogs = async (item: TunnelItem) => {
    const res = await api<{ logs: string[] }>(`/api/v1/tunnels/${item.id}/logs`);
    setLogModal({
      title: `cloudflared — ${item.public_hostname}`,
      text: (res.logs || []).join('\n'),
      reload: async () => {
        const fresh = await api<{ logs: string[] }>(`/api/v1/tunnels/${item.id}/logs`);
        setLogModal((prev) => (prev ? { ...prev, text: (fresh.logs || []).join('\n') } : null));
      },
    });
  };

  const filteredZones = useMemo(() => {
    const q = zoneQuery.trim().toLowerCase();
    if (!q) return zones;
    return zones.filter((z) => z.name.toLowerCase().includes(q));
  }, [zones, zoneQuery]);

  const useAutoCF = pubProvider === 'cloudflare' && Boolean(cf?.connected) && !pubManual;

  const renderTunnelBadge = (item: TunnelItem) => {
    if (item.status !== 'running') {
      return (
        <span className="badge">
          <span className="dot dot-stopped" />
          {t('cf.stateStopped')}
        </span>
      );
    }
    if (item.connector_status === 'connected') {
      return (
        <span className="badge badge-ok">
          <span className="dot dot-ok dot-pulse" />
          {t('cf.stateLive')}
        </span>
      );
    }
    if (item.connector_status === 'binary_missing') {
      return (
        <span className="badge badge-spark">
          <span className="dot dot-warn" />
          {t('cf.stateMissing')}
        </span>
      );
    }
    return (
      <span className="badge badge-accent">
        <span className="dot dot-ok" />
        {t('cf.stateSim')}
      </span>
    );
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      {/* ================================================================= */}
      {/* 1. COMPACT TOP ENGINE & STATUS STRIP (Calm, 1 clean bar)          */}
      {/* ================================================================= */}
      <section
        className="card"
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          flexWrap: 'wrap',
          gap: 12,
          padding: '12px 16px',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
          <Cloud size={18} color="#f59e0b" />
          <div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 7, flexWrap: 'wrap' }}>
              <h2 className="section-title" style={{ margin: 0 }}>{t('eco.tunnelsTitle')}</h2>
              <InfoTip text={t('tips.tunnel')} />
              {cf?.connected ? (
                <span className="badge badge-ok" style={{ fontSize: 11 }}>
                  <CheckCircle2 size={11} />
                  {cf.account_name ? cf.account_name.split("'")[0] : t('cf.connected')}
                  {cf.demo_mode ? ' (Demo)' : ''}
                </span>
              ) : (
                <span className="badge" style={{ fontSize: 11 }}>{t('cf.disconnected')}</span>
              )}
            </div>
          </div>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
          {/* Compact cloudflared Live/Sim Pill */}
          {cf?.connected && (
            <div
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: 8,
                padding: '5px 10px',
                borderRadius: 999,
                border: `1px solid ${cf.live_connector ? 'rgba(16,185,129,0.4)' : 'var(--border-subtle)'}`,
                background: cf.live_connector ? 'var(--status-ok-soft)' : 'var(--bg-canvas)',
                fontSize: 12,
              }}
            >
              {busyKey === 'cf-live' ? (
                <Loader2 size={13} className="t-spin" color="var(--accent-primary)" />
              ) : (
                <Radio size={13} color={cf.live_connector ? 'var(--status-ok)' : '#f59e0b'} />
              )}
              <span className="mono" style={{ fontWeight: 600 }}>cloudflared</span>
              <span style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                {cf.live_connector ? t('cf.liveBadge') : t('cf.simBadge')}
              </span>
              <ToggleSwitch
                checked={Boolean(cf.live_connector)}
                disabled={!isAdmin || busyKey !== null}
                onChange={(v) => void toggleLiveCloudflared(v)}
                ariaLabel="Toggle Live cloudflared"
              />
            </div>
          )}

          {/* Compact Site Router Pill */}
          <div
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              gap: 8,
              padding: '5px 10px',
              borderRadius: 999,
              border: `1px solid ${router?.running ? 'rgba(16,185,129,0.4)' : 'var(--border-subtle)'}`,
              background: router?.running ? 'var(--status-ok-soft)' : 'var(--bg-canvas)',
              fontSize: 12,
            }}
          >
            {busyKey === 'router-toggle' ? (
              <Loader2 size={13} className="t-spin" color="var(--accent-primary)" />
            ) : (
              <Globe size={13} color={router?.running ? 'var(--status-ok)' : 'var(--text-muted)'} />
            )}
            <span className="mono" style={{ fontWeight: 600 }}>Web :{router?.listen_port || routerPort}</span>
            {router?.running && (
              <button
                type="button"
                className="link-btn mono"
                style={{ fontSize: 11 }}
                onClick={() => void openRouterLogs()}
                title={t('cf.routerLogsBtn')}
              >
                {router.requests_served} hit
              </button>
            )}
            <ToggleSwitch
              checked={Boolean(router?.running)}
              disabled={!isAdmin || busyKey !== null}
              onChange={(v) => void toggleSiteRouter(v)}
              ariaLabel="Toggle Site Router"
            />
          </div>

          {/* Primary CTA */}
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => openPublishModal('', false)}
          >
            <Zap size={13} />
            {cf?.connected ? t('cf.publishNow') : t('eco.newTunnel')}
          </button>
        </div>
      </section>

      {/* ================================================================= */}
      {/* 2. COMPACT CLOUDFLARE CONNECT BANNER (Only if NOT connected)      */}
      {/* ================================================================= */}
      {cf && !cf.connected && (
        <section
          className="card"
          style={{ display: 'flex', flexDirection: 'column', gap: 10, padding: '14px 16px' }}
        >
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 8 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 12.5 }}>
              <Cloud size={15} color="#f59e0b" />
              <strong>{t('cf.title')}</strong>
              <span style={{ color: 'var(--text-muted)' }}>— {t('cf.tokenHelp')}</span>
            </div>
            <div style={{ display: 'flex', alignItems: 'center', gap: 12 }}>
              <button type="button" className="link-btn" onClick={() => setGuideOpen(true)}>
                <BookOpen size={12} /> {t('cf.guideBtn')}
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
              void connectCF(tokenInput);
            }}
          >
            <PasswordInput
              style={{ flex: 1, minWidth: 260 }}
              placeholder="Cloudflare API Token..."
              value={tokenInput}
              onChange={(e) => setTokenInput(e.target.value)}
              disabled={!isAdmin || busyKey !== null}
              required
            />
            <button type="submit" className="btn btn-primary" disabled={!isAdmin || busyKey !== null || !tokenInput.trim()}>
              {busyKey === 'cf-connect' ? <Loader2 size={13} className="t-spin" /> : <Cloud size={13} />}
              {busyKey === 'cf-connect' ? t('common.cfVerifying') : t('cf.connectBtn')}
            </button>
            {isAdmin && (
              <button
                type="button"
                className="btn"
                disabled={busyKey !== null}
                onClick={() => void connectCF('cf_demo_sandbox_token')}
              >
                <Zap size={12} /> {t('cf.demoBtn')}
              </button>
            )}
          </form>
        </section>
      )}

      {/* ================================================================= */}
      {/* 3. FOCUSED 4-TAB WORKSPACE CARD (One clear view at a time!)       */}
      {/* ================================================================= */}
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div className="tabs" style={{ flexWrap: 'wrap' }}>
            <button
              type="button"
              className={`tab-btn ${tab === 'tunnels' ? 'active' : ''}`}
              onClick={() => switchTab('tunnels')}
            >
              {t('eco.tabTunnels')} ({tunnels.length})
            </button>
            {cf?.connected && (
              <button
                type="button"
                className={`tab-btn ${tab === 'zones' ? 'active' : ''}`}
                onClick={() => switchTab('zones')}
              >
                {t('cf.tabZones')} ({zones.length})
              </button>
            )}
            <button
              type="button"
              className={`tab-btn ${tab === 'git' ? 'active' : ''}`}
              onClick={() => switchTab('git')}
            >
              {t('eco.tabGit')} ({gitDeploys.length})
            </button>
            <button
              type="button"
              className={`tab-btn ${tab === 'settings' ? 'active' : ''}`}
              onClick={() => switchTab('settings')}
            >
              <Settings2 size={12} style={{ marginRight: 4, verticalAlign: '-1px' }} />
              {t('cf.tabSettings')}
            </button>
          </div>

          {/* Contextual Secondary Action per Active Tab */}
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', alignItems: 'center' }}>
            {tab === 'tunnels' && (
              <>
                {cf?.connected && (
                  <button
                    type="button"
                    className="btn"
                    disabled={busyKey !== null}
                    onClick={() =>
                      void run('cf-sync', async () => {
                        const res = await api<{ imported: number }>('/api/v1/cloudflare/tunnels/sync', { method: 'POST' });
                        onToast(t('cf.tunnelsSyncedOk', { count: res.imported }));
                        await loadAll();
                      })
                    }
                  >
                    <RefreshCw size={12} className={busyKey === 'cf-sync' ? 't-spin' : ''} />
                    {t('cf.syncTunnels')}
                  </button>
                )}
                <button type="button" className="btn" onClick={() => openPublishModal('', true)}>
                  <Plus size={12} /> {t('cf.manualTunnelBtn')}
                </button>
              </>
            )}

            {tab === 'zones' && (
              <>
                <div className="t-input-wrap has-prefix" style={{ width: 200 }}>
                  <span className="t-input-prefix"><Search size={13} /></span>
                  <input
                    className="input input-sm"
                    placeholder={t('cf.searchZones')}
                    value={zoneQuery}
                    onChange={(e) => setZoneQuery(e.target.value)}
                  />
                </div>
                <button type="button" className="btn btn-primary" onClick={() => setZoneModal(true)}>
                  <Plus size={12} /> {t('cf.addZone')}
                </button>
              </>
            )}

            {tab === 'git' && (
              <button
                type="button"
                className="btn btn-primary"
                disabled={domains.length === 0}
                onClick={() => setGitModal(true)}
              >
                <GitBranch size={12} /> {t('eco.newGit')}
              </button>
            )}

            {tab === 'settings' && (
              <button type="button" className="btn" onClick={() => setGuideOpen(true)}>
                <BookOpen size={12} /> {t('cf.guideBtn')}
              </button>
            )}
          </div>
        </div>

        {/* Success Summary Banner after 1-Click Publish */}
        {lastAutoResult && tab === 'tunnels' && (
          <div
            style={{
              display: 'flex',
              flexDirection: 'column',
              gap: 6,
              padding: '10px 14px',
              borderRadius: 8,
              border: '1px solid rgba(16,185,129,0.35)',
              background: 'var(--status-ok-soft)',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: 7, fontWeight: 600, fontSize: 13 }}>
                <CheckCircle2 size={15} color="var(--status-ok)" />
                <a
                  href={lastAutoResult.public_url}
                  target="_blank"
                  rel="noreferrer"
                  className="mono"
                  style={{ color: 'var(--accent-primary)', textDecoration: 'none' }}
                >
                  {lastAutoResult.public_url} ↗
                </a>
              </div>
              <button type="button" className="btn" style={{ padding: '2px 8px', fontSize: 11 }} onClick={() => setLastAutoResult(null)}>
                {t('drawer.close')}
              </button>
            </div>
            <div style={{ display: 'flex', flexWrap: 'wrap', gap: '4px 14px' }}>
              {(lastAutoResult.steps || []).map((st, idx) => (
                <span key={idx} className="mono" style={{ fontSize: 11.5, color: 'var(--text-secondary)' }}>
                  ✓ {st}
                </span>
              ))}
            </div>
          </div>
        )}

        {/* TAB 1: ACTIVE TUNNELS */}
        {tab === 'tunnels' && (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Public HTTPS</th>
                  <th>Local Target</th>
                  <th>Durum</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {tunnels.map((item) => (
                  <tr key={item.id}>
                    <td>
                      <div style={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
                        <a
                          href={`https://${item.public_hostname}`}
                          target="_blank"
                          rel="noreferrer"
                          className="mono"
                          style={{ fontWeight: 600, color: 'var(--accent-primary)', textDecoration: 'none' }}
                        >
                          https://{item.public_hostname} <ExternalLink size={10} />
                        </a>
                        <div style={{ display: 'flex', gap: 6, alignItems: 'center', fontSize: 11, color: 'var(--text-muted)' }}>
                          <span>{item.name}</span>
                          <span>·</span>
                          <span className="mono">{item.provider}{item.cf_tunnel_id ? ' API' : ''}</span>
                        </div>
                      </div>
                    </td>
                    <td className="mono" style={{ color: 'var(--text-secondary)' }}>{item.local_target}</td>
                    <td>{renderTunnelBadge(item)}</td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 6 }}>
                        <button type="button" className="btn" onClick={() => void openTunnelLogs(item)}>
                          <Terminal size={12} /> {t('cf.tunnelLogsBtn')}
                        </button>
                        <button
                          type="button"
                          className="btn"
                          title={t('common.edit')}
                          onClick={() => setEditTun({ ...item, token: '' })}
                        >
                          <Pencil size={12} />
                        </button>
                        <button
                          type="button"
                          className="btn"
                          title="Start / Stop"
                          onClick={() =>
                            void run(`tog-${item.id}`, async () => {
                              await api(`/api/v1/tunnels/${item.id}/toggle`, { method: 'POST' });
                              await loadAll();
                            })
                          }
                        >
                          <Power size={12} />
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon btn-danger-ghost"
                          title={t('common.delete')}
                          onClick={() =>
                            setConfirmDel({
                              label: item.public_hostname,
                              run: async () => {
                                await api(`/api/v1/tunnels/${item.id}`, { method: 'DELETE' });
                                onToast(t('common.deletedOk'));
                                await loadAll();
                              },
                            })
                          }
                        >
                          <Trash2 size={12} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
                {tunnels.length === 0 && (
                  <tr>
                    <td colSpan={4} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 28 }}>
                      <div>Henüz aktif tünel yok.</div>
                      <button
                        type="button"
                        className="btn btn-primary"
                        style={{ marginTop: 10 }}
                        onClick={() => openPublishModal('', false)}
                      >
                        <Zap size={13} /> {cf?.connected ? t('cf.publishNow') : t('eco.newTunnel')}
                      </button>
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        )}

        {/* TAB 2: CLOUDFLARE ZONES */}
        {tab === 'zones' && (
          <>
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
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>{t('cf.zonesTitle')}</th>
                    <th>Status</th>
                    <th>Nameservers</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredZones.map((z) => {
                    const hasTunnel = tunnels.some((tu) => tu.public_hostname.toLowerCase() === z.name.toLowerCase());
                    return (
                      <tr key={z.id}>
                        <td>
                          <strong className="mono">{z.name}</strong>
                          <span className="mono" style={{ marginLeft: 8, fontSize: 11, color: 'var(--text-muted)' }}>
                            {z.plan || 'Free'}
                          </span>
                        </td>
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
                        <td style={{ textAlign: 'right' }}>
                          {hasTunnel ? (
                            <button type="button" className="btn" onClick={() => switchTab('tunnels')}>
                              <CheckCircle2 size={12} color="var(--status-ok)" /> Tünelde Aktif
                            </button>
                          ) : (
                            <button
                              type="button"
                              className="btn btn-primary"
                              style={{ padding: '4px 10px', fontSize: 12 }}
                              onClick={() => openPublishModal(z.name, false)}
                            >
                              <Zap size={11} /> {t('cf.publishZone')}
                            </button>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                  {filteredZones.length === 0 && (
                    <tr>
                      <td colSpan={4} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                        Eşleşen Cloudflare alan adı bulunamadı.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </>
        )}

        {/* TAB 3: GIT AUTO-DEPLOY */}
        {tab === 'git' && (
          <>
            {gitSecretBanner && (
              <div className="secret-banner mono">
                <span>Webhook HMAC Secret: <strong>{gitSecretBanner}</strong></span>
                <button type="button" className="btn" onClick={() => copy(gitSecretBanner)}>
                  <Copy size={12} /> {t('topbar.copy')}
                </button>
              </div>
            )}
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Domain</th>
                    <th>Repository / Branch</th>
                    <th>Status</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {gitDeploys.map((g) => (
                    <tr key={g.id}>
                      <td className="mono"><strong>{g.domain_name}</strong></td>
                      <td className="mono" style={{ fontSize: 12 }}>
                        {g.repo_url} <span className="badge mono" style={{ marginLeft: 4 }}>{g.branch}</span>
                      </td>
                      <td>
                        <span className={`badge ${['success','completed','rolled_back'].includes(g.last_status) ? 'badge-ok' : ''}`}>{g.last_status || 'ready'}</span>
                      </td>
                      <td style={{ textAlign: 'right' }}>
                        <div style={{ display: 'inline-flex', gap: 6 }}>
                          <button
                            type="button"
                            className="btn btn-primary"
                            onClick={() =>
                              void run(`git-run-${g.id}`, async () => {
                                await api(`/api/v1/git-deploys/${g.id}/trigger`, { method: 'POST' });
                                onToast(t('eco.gitDeployed'));
                                await loadAll();
                              })
                            }
                          >
                            <Play size={11} /> {t('eco.deployNow')}
                          </button>
                          {g.rollback_version && (
                            <GitRollback id={g.id} version={g.rollback_version} refresh={loadAll} notify={onToast} />
                          )}
                          {g.last_log && (
                            <button
                              type="button"
                              className="btn"
                              onClick={() => setLogModal({ title: `Git Log — ${g.domain_name}`, text: g.last_log })}
                            >
                              Log
                            </button>
                          )}
                          <button type="button" className="btn" onClick={() => setEditGit(g)} title={t('common.edit')}>
                            <Pencil size={12} />
                          </button>
                          <button
                            type="button"
                            className="btn btn-icon btn-danger-ghost"
                            onClick={() =>
                              setConfirmDel({
                                label: g.repo_url,
                                run: async () => {
                                  await api(`/api/v1/git-deploys/${g.id}`, { method: 'DELETE' });
                                  onToast(t('common.deletedOk'));
                                  await loadAll();
                                },
                              })
                            }
                          >
                            <Trash2 size={12} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                  {gitDeploys.length === 0 && (
                    <tr>
                      <td colSpan={4} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 24 }}>
                        Henüz Git Auto-Deploy deposu bağlanmamış.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </>
        )}

        {/* TAB 4: SETTINGS & AUTOMATION (Secondary controls cleanly tucked away!) */}
        {tab === 'settings' && (
          <div className="form-grid-2">
            {/* Left: Cloudflare Automation Preferences */}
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
              <strong style={{ fontSize: 13 }}>{t('cf.automationCard')}</strong>
              {cf?.connected ? (
                <>
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
                    <FieldLabel label={t('cf.autoDnsSync')} />
                    <ToggleSwitch
                      checked={cf.auto_dns_sync}
                      disabled={!isAdmin}
                      onChange={(v) =>
                        void run('cf-prefs', async () => {
                          const res = await api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/prefs', {
                            method: 'PATCH',
                            body: JSON.stringify({ auto_dns_sync: v, default_proxied: cf.default_proxied, auto_tunnel: cf.auto_tunnel }),
                          });
                          setCf(res.cloudflare);
                          onToast(t('common.updatedOk'));
                        })
                      }
                    />
                  </div>
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
                    <FieldLabel label={t('cf.defaultProxied')} />
                    <ToggleSwitch
                      checked={cf.default_proxied}
                      disabled={!isAdmin}
                      onChange={(v) =>
                        void run('cf-prefs', async () => {
                          const res = await api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/prefs', {
                            method: 'PATCH',
                            body: JSON.stringify({ auto_dns_sync: cf.auto_dns_sync, default_proxied: v, auto_tunnel: cf.auto_tunnel }),
                          });
                          setCf(res.cloudflare);
                          onToast(t('common.updatedOk'));
                        })
                      }
                    />
                  </div>
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
                    <FieldLabel label={t('cf.autoTunnel')} />
                    <ToggleSwitch
                      checked={cf.auto_tunnel}
                      disabled={!isAdmin}
                      onChange={(v) =>
                        void run('cf-prefs', async () => {
                          const res = await api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/prefs', {
                            method: 'PATCH',
                            body: JSON.stringify({ auto_dns_sync: cf.auto_dns_sync, default_proxied: cf.default_proxied, auto_tunnel: v }),
                          });
                          setCf(res.cloudflare);
                          onToast(t('common.updatedOk'));
                        })
                      }
                    />
                  </div>
                  <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', paddingTop: 6, borderTop: '1px solid var(--border-subtle)' }}>
                    {isAdmin && (
                      <button
                        type="button"
                        className="btn btn-danger-ghost"
                        onClick={() =>
                          setConfirmDel({
                            label: cf.account_name || 'Cloudflare',
                            run: async () => {
                              await api('/api/v1/cloudflare/disconnect', { method: 'DELETE' });
                              onToast(t('cf.disconnectedOk'));
                              await loadAll();
                            },
                          })
                        }
                      >
                        <Unlink size={12} /> {t('cf.disconnectBtn')}
                      </button>
                    )}
                  </div>
                </>
              ) : (
                <div style={{ fontSize: 12.5, color: 'var(--text-muted)' }}>
                  Önce yukarıdan Cloudflare API Token bağlantısı yapın.
                </div>
              )}
            </div>

            {/* Right: Local Publishing Engines (cloudflared + Site Router) */}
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
              <strong style={{ fontSize: 13 }}>{t('cf.enginesCard')}</strong>

              <div className="kv-row">
                <span>cloudflared Binary</span>
                <span className="mono" style={{ fontSize: 11.5 }}>
                  {cf?.connector?.binary_available ? `✓ ${cf.connector.binary_path}` : t('cf.connectorMissing')}
                </span>
              </div>
              {isAdmin && !cf?.connector?.binary_available && (
                <button
                  type="button"
                  className="btn"
                  style={{ alignSelf: 'flex-start' }}
                  disabled={busyKey !== null}
                  onClick={() =>
                    void run('cf-inst', async () => {
                      const res = await api<{ cloudflare: CloudflareStatus }>('/api/v1/cloudflare/connector/install', { method: 'POST' });
                      setCf(res.cloudflare);
                      onToast(t('cf.binInstalledOk'));
                    })
                  }
                >
                  {busyKey === 'cf-inst' ? <Loader2 size={12} className="t-spin" /> : <Download size={12} />}
                  {busyKey === 'cf-inst' ? t('cf.installingBin') : t('cf.installBinBtn')}
                </button>
              )}

              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10, paddingTop: 6, borderTop: '1px solid var(--border-subtle)' }}>
                <FieldLabel label={`${t('cf.routerTitle')} (${t('cf.routerPort')})`} />
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                  <input
                    type="number"
                    className="input input-sm mono"
                    style={{ width: 84 }}
                    value={routerPort}
                    disabled={!isAdmin || Boolean(router?.running)}
                    onChange={(e) => setRouterPort(Number(e.target.value))}
                  />
                  <button type="button" className="btn" onClick={() => void openRouterLogs()}>
                    <Terminal size={12} /> {t('cf.routerLogsBtn')}
                  </button>
                </div>
              </div>
              <div style={{ fontSize: 11.5, color: 'var(--text-muted)', lineHeight: 1.5 }}>
                {t('cf.liveBoxSub')}
              </div>
            </div>
          </div>
        )}
      </section>

      {/* ==================== MODALS ==================== */}

      {/* 1-Click Publish / New Tunnel Modal */}
      <Modal
        open={publishModal}
        onClose={() => setPublishModal(false)}
        title={useAutoCF ? t('cf.oneClickTunnel') : t('eco.newTunnel')}
        subtitle={useAutoCF ? t('cf.oneClickSub') : t('tips.tunnel')}
        icon={useAutoCF ? <Zap size={16} /> : <Cloud size={16} />}
        footer={
          <>
            <button type="button" className="btn" disabled={busyKey !== null} onClick={() => setPublishModal(false)}>
              {t('common.cancel')}
            </button>
            <button type="submit" form="tw-pub-form" className="btn btn-primary" disabled={busyKey !== null}>
              {busyKey === 'tw-pub' ? <Loader2 size={13} className="t-spin" /> : <Zap size={13} />}
              {busyKey === 'tw-pub'
                ? useAutoCF
                  ? t('common.cfWorking')
                  : t('common.creating')
                : useAutoCF
                  ? t('cf.publishNow')
                  : t('eco.newTunnel')}
            </button>
          </>
        }
      >
        <form
          id="tw-pub-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void run('tw-pub', async () => {
              if (useAutoCF) {
                const res = await api<AutoTunnelResult>('/api/v1/cloudflare/tunnels/one-click', {
                  method: 'POST',
                  body: JSON.stringify({
                    domain_id: pubDomainId,
                    hostname: pubHost.trim(),
                    local_target: pubTarget.trim(),
                  }),
                });
                setLastAutoResult(res);
                onToast(t('cf.tunnel1ClickOk'));
              } else {
                await api('/api/v1/tunnels', {
                  method: 'POST',
                  body: JSON.stringify({
                    provider: pubProvider,
                    name: pubName.trim() || `tun-${pubHost.trim()}`,
                    public_hostname: pubHost.trim(),
                    local_target: pubTarget.trim(),
                    token: pubToken,
                  }),
                });
                onToast(t('eco.tunnelCreated'));
              }
              setPublishModal(false);
              switchTab('tunnels');
              await loadAll();
            });
          }}
        >
          {pubManual && (
            <div className="form-grid-2">
              <div className="field">
                <FieldLabel label="Provider" />
                <Select
                  value={pubProvider}
                  onChange={(v) => setPubProvider(v as 'cloudflare' | 'tailscale')}
                  options={[
                    { value: 'cloudflare', label: 'Cloudflare Tunnel', description: 'Zero-port cloudflared HTTPS' },
                    { value: 'tailscale', label: 'Tailscale Funnel', description: 'Private mesh + public funnel' },
                  ]}
                />
              </div>
              <label className="field">
                <FieldLabel label="Tunnel Name" />
                <input className="input" placeholder="office-web" value={pubName} onChange={(e) => setPubName(e.target.value)} required />
              </label>
            </div>
          )}

          {domains.length > 0 && (
            <div className="field">
              <FieldLabel label="TulparOS Domain (opsiyonel)" />
              <Select
                mono
                value={pubDomainId}
                onChange={(val) => {
                  setPubDomainId(val);
                  const found = domains.find((d) => d.id === val);
                  if (found) setPubHost(found.name);
                }}
                options={[
                  { value: '', label: 'Özel Hostname' },
                  ...domains.map((d) => ({ value: d.id, label: d.name, badge: d.runtime_type })),
                ]}
              />
            </div>
          )}

          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Public HTTPS Hostname" />
              <input className="input mono" placeholder="app.example.com" value={pubHost} onChange={(e) => setPubHost(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Local Target" />
              <input className="input mono" value={pubTarget} onChange={(e) => setPubTarget(e.target.value)} required />
            </label>
          </div>

          {pubManual && (
            <label className="field">
              <FieldLabel label="Tunnel Token / Auth Key (AES-256-GCM)" />
              <PasswordInput placeholder="eyJhIjoi..." value={pubToken} onChange={(e) => setPubToken(e.target.value)} />
            </label>
          )}
        </form>
      </Modal>

      {/* Edit Tunnel Modal */}
      <Modal
        open={Boolean(editTun)}
        onClose={() => setEditTun(null)}
        title={t('common.edit')}
        icon={<Pencil size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setEditTun(null)}>{t('common.cancel')}</button>
            <button type="submit" form="tw-edit-tun" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        {editTun && (
          <form
            id="tw-edit-tun"
            className="form-stack"
            onSubmit={(e) => {
              e.preventDefault();
              void run('edit-tun', async () => {
                await api(`/api/v1/tunnels/${editTun.id}`, {
                  method: 'PATCH',
                  body: JSON.stringify({
                    name: editTun.name,
                    public_hostname: editTun.public_hostname,
                    local_target: editTun.local_target,
                    token: editTun.token,
                  }),
                });
                setEditTun(null);
                onToast(t('common.updatedOk'));
                await loadAll();
              });
            }}
          >
            <label className="field">
              <FieldLabel label="Tunnel Name" />
              <input className="input" value={editTun.name} onChange={(e) => setEditTun({ ...editTun, name: e.target.value })} required />
            </label>
            <div className="form-grid-2">
              <label className="field">
                <FieldLabel label="Public Hostname" />
                <input className="input mono" value={editTun.public_hostname} onChange={(e) => setEditTun({ ...editTun, public_hostname: e.target.value })} required />
              </label>
              <label className="field">
                <FieldLabel label="Local Target" />
                <input className="input mono" value={editTun.local_target} onChange={(e) => setEditTun({ ...editTun, local_target: e.target.value })} required />
              </label>
            </div>
          </form>
        )}
      </Modal>

      {/* Add Cloudflare Zone Modal */}
      <Modal
        open={zoneModal}
        onClose={() => setZoneModal(false)}
        title={t('cf.addZone')}
        icon={<Globe size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setZoneModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="tw-zone-form" className="btn btn-primary" disabled={busyKey !== null}>
              {busyKey === 'add-zone' && <Loader2 size={13} className="t-spin" />}
              {t('cf.addZone')}
            </button>
          </>
        }
      >
        <form
          id="tw-zone-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void run('add-zone', async () => {
              const res = await api<{ zone: CloudflareZone }>('/api/v1/cloudflare/zones', {
                method: 'POST',
                body: JSON.stringify({ domain: zoneDomain }),
              });
              setZoneModal(false);
              setZoneDomain('');
              setAddedZoneNS(res.zone);
              onToast(t('cf.zoneAddedOk'));
              await loadAll();
            });
          }}
        >
          <label className="field">
            <FieldLabel label={t('domains.domainName')} />
            <input className="input mono" placeholder="example.com" value={zoneDomain} onChange={(e) => setZoneDomain(e.target.value)} autoFocus required />
          </label>
        </form>
      </Modal>

      {/* New Git Deploy Modal */}
      <Modal
        open={gitModal}
        onClose={() => setGitModal(false)}
        title={t('eco.newGit')}
        icon={<GitBranch size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setGitModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="tw-git-form" className="btn btn-primary">{t('eco.newGit')}</button>
          </>
        }
      >
        <form
          id="tw-git-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void run('add-git', async () => {
              const res = await api<{ webhook_secret: string }>('/api/v1/git-deploys', {
                method: 'POST',
                body: JSON.stringify({ domain_id: gitDomain, repo_url: gitRepo, branch: gitBranch, build_cmd: gitBuild }),
              });
              setGitModal(false);
              setGitRepo('');
              setGitBuild('');
              setGitSecretBanner(res.webhook_secret);
              onToast(t('eco.gitCreated'));
              await loadAll();
            });
          }}
        >
          <div className="field">
            <FieldLabel label="Target Domain" />
            <Select mono value={gitDomain} onChange={setGitDomain} options={domains.map((d) => ({ value: d.id, label: d.name, badge: d.runtime_type }))} />
          </div>
          <label className="field">
            <FieldLabel label="Git Repository URL" />
            <input className="input mono" placeholder="https://github.com/org/site.git" value={gitRepo} onChange={(e) => setGitRepo(e.target.value)} required />
          </label>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Branch" />
              <input className="input mono" value={gitBranch} onChange={(e) => setGitBranch(e.target.value)} />
            </label>
            <label className="field">
              <FieldLabel label="Build Command" />
              <input className="input mono" placeholder="npm run build" value={gitBuild} onChange={(e) => setGitBuild(e.target.value)} />
            </label>
          </div>
        </form>
      </Modal>

      {/* Edit Git Deploy Modal */}
      <Modal
        open={Boolean(editGit)}
        onClose={() => setEditGit(null)}
        title={t('common.edit')}
        icon={<Pencil size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setEditGit(null)}>{t('common.cancel')}</button>
            <button type="submit" form="tw-edit-git" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        {editGit && (
          <form
            id="tw-edit-git"
            className="form-stack"
            onSubmit={(e) => {
              e.preventDefault();
              void run('edit-git', async () => {
                await api(`/api/v1/git-deploys/${editGit.id}`, {
                  method: 'PATCH',
                  body: JSON.stringify({ repo_url: editGit.repo_url, branch: editGit.branch, build_cmd: editGit.build_cmd }),
                });
                setEditGit(null);
                onToast(t('common.updatedOk'));
                await loadAll();
              });
            }}
          >
            <label className="field">
              <FieldLabel label="Repository URL" />
              <input className="input mono" value={editGit.repo_url} onChange={(e) => setEditGit({ ...editGit, repo_url: e.target.value })} required />
            </label>
            <div className="form-grid-2">
              <label className="field">
                <FieldLabel label="Branch" />
                <input className="input mono" value={editGit.branch} onChange={(e) => setEditGit({ ...editGit, branch: e.target.value })} />
              </label>
              <label className="field">
                <FieldLabel label="Build Command" />
                <input className="input mono" value={editGit.build_cmd} onChange={(e) => setEditGit({ ...editGit, build_cmd: e.target.value })} />
              </label>
            </div>
          </form>
        )}
      </Modal>

      {/* Live Log Viewer Modal */}
      <Modal
        open={Boolean(logModal)}
        onClose={() => setLogModal(null)}
        size="lg"
        title={logModal?.title || 'Log'}
        icon={<Terminal size={16} />}
        footer={
          <>
            {logModal?.reload && (
              <button type="button" className="btn" onClick={() => void logModal.reload?.()}>
                <RefreshCw size={12} /> {t('topbar.refresh')}
              </button>
            )}
            <button type="button" className="btn btn-primary" onClick={() => setLogModal(null)}>
              {t('drawer.close')}
            </button>
          </>
        }
      >
        <pre className="log-box mono" style={{ margin: 0, maxHeight: 380 }}>
          {logModal?.text}
        </pre>
      </Modal>

      {/* 4-Step Cloudflare API Token Setup Guide Modal */}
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
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          {[
            { n: 1, title: t('cf.guideStep1Title'), desc: t('cf.guideStep1Desc'), badges: [] as string[] },
            {
              n: 2,
              title: t('cf.guideStep2Title'),
              desc: t('cf.guideStep2Desc'),
              badges: ['Include: All accounts', 'Cloudflare Tunnel: Read + Edit', 'Account Settings: Read'],
              warn: t('cf.guideDenyWarn'),
            },
            {
              n: 3,
              title: t('cf.guideStep3Title'),
              desc: t('cf.guideStep3Desc'),
              badges: ['Include: All zones', 'Zone: Read + Edit', 'DNS: Read + Edit'],
            },
            { n: 4, title: t('cf.guideStep4Title'), desc: t('cf.guideStep4Desc'), badges: [] as string[] },
          ].map((st) => (
            <div
              key={st.n}
              style={{
                display: 'flex',
                gap: 12,
                padding: 12,
                borderRadius: 9,
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-canvas)',
              }}
            >
              <span className="badge badge-accent mono" style={{ height: 24, width: 24, justifyContent: 'center', flexShrink: 0 }}>
                {st.n}
              </span>
              <div style={{ display: 'flex', flexDirection: 'column', gap: 6, flex: 1 }}>
                <strong style={{ fontSize: 13 }}>{st.title}</strong>
                <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', lineHeight: 1.5 }}>{st.desc}</div>
                {st.badges.length > 0 && (
                  <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                    {st.badges.map((b) => (
                      <span key={b} className="badge mono">{b}</span>
                    ))}
                  </div>
                )}
                {st.warn && (
                  <div style={{ display: 'flex', gap: 8, padding: '7px 10px', borderRadius: 7, border: '1px solid rgba(239,68,68,0.35)', background: 'rgba(239,68,68,0.08)', fontSize: 12 }}>
                    <AlertTriangle size={14} color="#ef4444" style={{ flexShrink: 0, marginTop: 2 }} />
                    <span>{st.warn}</span>
                  </div>
                )}
              </div>
            </div>
          ))}
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 12, color: 'var(--text-secondary)' }}>
            <ShieldCheck size={14} color="#22c55e" />
            <span>{t('cf.guideSecurityNote')}</span>
          </div>
        </div>
      </Modal>

      <ConfirmModal
        open={Boolean(confirmDel)}
        message={confirmDel ? t('common.confirmDeleteMsg', { name: confirmDel.label }) : ''}
        onCancel={() => setConfirmDel(null)}
        onConfirm={() => {
          const fn = confirmDel?.run;
          setConfirmDel(null);
          if (fn) void run('del', fn);
        }}
      />
    </div>
  );
}
