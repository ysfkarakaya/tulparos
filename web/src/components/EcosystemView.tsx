import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Activity,
  Bell,
  Boxes,
  CheckCircle2,
  Cloud,
  Copy,
  GitBranch,
  Layers,
  Loader2,
  Pencil,
  Play,
  Plus,
  Power,
  RefreshCw,
  Rocket,
  Server,
  ShieldAlert,
  ShieldCheck,
  Sliders,
  Trash2,
  Upload,
  Wand2,
} from 'lucide-react';
import { api } from '../api';
import type { DomainItem, User } from '../types';
import { CloudflarePanel } from './CloudflarePanel';
import { FieldLabel, InfoTip, Modal, PasswordInput, Select, ToggleSwitch } from './UI';

export type EcosystemPage = 'tunnels' | 'wordpress' | 'security' | 'nodes';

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
  last_deployed_at?: string;
}

interface WordPressSite {
  id: string;
  domain_id: string;
  site_title: string;
  site_url: string;
  admin_user: string;
  admin_email: string;
  wp_version: string;
  db_name: string;
  is_staging: boolean;
  debug_mode: boolean;
  auto_update: boolean;
}

interface MigrationJob {
  id: string;
  source_panel: 'cpanel' | 'plesk';
  archive_name: string;
  target_domain: string;
  status: string;
  files_count: number;
  dbs_count: number;
  dns_count: number;
  log_text: string;
  created_at: string;
}

interface AdvisorCheck {
  id: string;
  title: string;
  description: string;
  severity: string;
  weight: number;
  passed: boolean;
  fixable: boolean;
  fixed_at?: string;
}

interface AdvisorReport {
  score: number;
  grade: string;
  checks: AdvisorCheck[];
}

interface AlertChannel {
  id: string;
  provider: string;
  name: string;
  target: string;
  events: string;
  enabled: boolean;
  last_sent?: string;
}

interface RemoteNode {
  id: string;
  name: string;
  host: string;
  port: number;
  os_type: 'windows' | 'linux';
  arch: string;
  status: string;
  cpu_pct: number;
  mem_pct: number;
  disk_pct: number;
  domains_count: number;
  is_local: boolean;
  last_seen_at: string;
}

interface ResourceLimitRec {
  user_id: string;
  username: string;
  engine: string;
  cpu_quota_pct: number;
  ram_limit_mb: number;
  io_weight: number;
  max_procs: number;
  enforced: boolean;
}

interface Props {
  page: EcosystemPage;
  currentUser: User;
  routeTab?: string;
  onTabChange?: (tab?: string) => void;
  onToast: (msg: string) => void;
}

export function EcosystemView({ page, currentUser, routeTab, onTabChange, onToast }: Props) {
  const { t } = useTranslation();
  const isAdmin = currentUser.role === 'admin';

  const [domains, setDomains] = useState<DomainItem[]>([]);

  // 1. Tunnels & Git
  const [tunTab, setTunTab] = useState<'tunnels' | 'git'>(() => (routeTab === 'git' ? 'git' : 'tunnels'));
  const [tunnels, setTunnels] = useState<TunnelItem[]>([]);
  const [cfConnected, setCfConnected] = useState(false);
  const [tunManualMode, setTunManualMode] = useState(false);
  const [tunBusy, setTunBusy] = useState(false);
  const [tunModal, setTunModal] = useState(false);
  const [tunProvider, setTunProvider] = useState<'cloudflare' | 'tailscale'>('cloudflare');
  const [tunName, setTunName] = useState('');
  const [tunHost, setTunHost] = useState('');
  const [tunTarget, setTunTarget] = useState('http://127.0.0.1:80');
  const [tunToken, setTunToken] = useState('');
  const [editTun, setEditTun] = useState<(TunnelItem & { token: string }) | null>(null);

  const [gitDeploys, setGitDeploys] = useState<GitDeployItem[]>([]);
  const [gitModal, setGitModal] = useState(false);
  const [gitDomain, setGitDomain] = useState('');
  const [gitRepo, setGitRepo] = useState('');
  const [gitBranch, setGitBranch] = useState('main');
  const [gitBuild, setGitBuild] = useState('');
  const [editGit, setEditGit] = useState<GitDeployItem | null>(null);
  const [gitSecretBanner, setGitSecretBanner] = useState<string | null>(null);
  const [logModal, setLogModal] = useState<{ title: string; text: string } | null>(null);

  // 2. WordPress & Migration
  const [wpTab, setWpTab] = useState<'wp' | 'migration'>(() => (routeTab === 'migration' ? 'migration' : 'wp'));
  const [wpSites, setWpSites] = useState<WordPressSite[]>([]);
  const [wpModal, setWpModal] = useState(false);
  const [wpDomain, setWpDomain] = useState('');
  const [wpTitle, setWpTitle] = useState('');
  const [wpAdminUser, setWpAdminUser] = useState('wpadmin');
  const [wpAdminEmail, setWpAdminEmail] = useState('');

  const [migrations, setMigrations] = useState<MigrationJob[]>([]);
  const [migPanel, setMigPanel] = useState<'cpanel' | 'plesk'>('cpanel');
  const [migDomain, setMigDomain] = useState('');
  const [migFile, setMigFile] = useState<File | null>(null);

  // 3. Security Advisor & Alerts
  const [advisor, setAdvisor] = useState<AdvisorReport | null>(null);
  const [alerts, setAlerts] = useState<AlertChannel[]>([]);
  const [alertModal, setAlertModal] = useState(false);
  const [alProvider, setAlProvider] = useState('telegram');
  const [alName, setAlName] = useState('');
  const [alTarget, setAlTarget] = useState('');
  const [alSecret, setAlSecret] = useState('');
  const [editAlert, setEditAlert] = useState<(AlertChannel & { secret: string }) | null>(null);

  // 4. Multi-Server Nodes & Resource Limits
  const [nodeTab, setNodeTab] = useState<'nodes' | 'limits'>(() => (routeTab === 'limits' ? 'limits' : 'nodes'));
  const [nodes, setNodes] = useState<RemoteNode[]>([]);
  const [limits, setLimits] = useState<ResourceLimitRec[]>([]);
  const [nodeModal, setNodeModal] = useState(false);
  const [nodeName, setNodeName] = useState('');
  const [nodeHost, setNodeHost] = useState('');
  const [nodePort, setNodePort] = useState(8443);
  const [nodeOS, setNodeOS] = useState<'linux' | 'windows'>('linux');
  const [editNode, setEditNode] = useState<RemoteNode | null>(null);
  const [agentCmdBanner, setAgentCmdBanner] = useState<string | null>(null);

  const [limitEditing, setLimitEditing] = useState<ResourceLimitRec | null>(null);

  useEffect(() => {
    if (page === 'tunnels') setTunTab(routeTab === 'git' ? 'git' : 'tunnels');
    if (page === 'wordpress') setWpTab(routeTab === 'migration' ? 'migration' : 'wp');
    if (page === 'nodes') setNodeTab(routeTab === 'limits' ? 'limits' : 'nodes');
  }, [page, routeTab]);

  const loadDomains = useCallback(async () => {
    const r = await fetch('/api/v1/domains');
    if (r.ok) {
      const list = ((await r.json()) as { domains: DomainItem[] }).domains || [];
      setDomains(list);
      if (list.length > 0) {
        setGitDomain((p) => p || list[0].id);
        setWpDomain((p) => p || list[0].id);
      }
    }
  }, []);

  const loadData = useCallback(async () => {
    try {
      if (page === 'tunnels') {
        const [tRes, gRes] = await Promise.all([
          api<{ tunnels: TunnelItem[] }>('/api/v1/tunnels'),
          api<{ deploys: GitDeployItem[] }>('/api/v1/git-deploys'),
        ]);
        setTunnels(tRes.tunnels || []);
        setGitDeploys(gRes.deploys || []);
      } else if (page === 'wordpress') {
        const [wRes, mRes] = await Promise.all([
          api<{ sites: WordPressSite[] }>('/api/v1/wordpress'),
          api<{ migrations: MigrationJob[] }>('/api/v1/migrations'),
        ]);
        setWpSites(wRes.sites || []);
        setMigrations(mRes.migrations || []);
      } else if (page === 'security') {
        const res = await api<{ advisor: AdvisorReport; channels: AlertChannel[] }>('/api/v1/security/advisor');
        setAdvisor(res.advisor);
        setAlerts(res.channels || []);
      } else if (page === 'nodes') {
        const res = await api<{ nodes: RemoteNode[]; limits: ResourceLimitRec[] }>('/api/v1/nodes');
        setNodes(res.nodes || []);
        setLimits(res.limits || []);
      }
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Failed to load data');
    }
  }, [page, onToast]);

  useEffect(() => {
    void loadDomains();
    void loadData();
  }, [loadDomains, loadData]);

  const copy = (text: string) => {
    void navigator.clipboard?.writeText(text);
    onToast(t('topbar.copied'));
  };

  // =========================================================================
  // 1. TUNNELS & GIT AUTO-DEPLOY
  // =========================================================================
  if (page === 'tunnels') {
    const useAutoCF = tunProvider === 'cloudflare' && cfConnected && !tunManualMode;

    const createTunnel = async (e: React.FormEvent) => {
      e.preventDefault();
      if (tunBusy) return;
      setTunBusy(true);
      try {
        if (useAutoCF) {
          const domMatch = domains.find((d) => d.name.toLowerCase() === tunHost.trim().toLowerCase());
          await api('/api/v1/cloudflare/tunnels/one-click', {
            method: 'POST',
            body: JSON.stringify({
              domain_id: domMatch ? domMatch.id : '',
              hostname: tunHost.trim(),
              local_target: tunTarget.trim(),
            }),
          });
          onToast(t('cf.tunnel1ClickOk'));
        } else {
          await api('/api/v1/tunnels', {
            method: 'POST',
            body: JSON.stringify({
              provider: tunProvider,
              name: tunName,
              public_hostname: tunHost,
              local_target: tunTarget,
              token: tunToken,
            }),
          });
          onToast(t('eco.tunnelCreated'));
        }
        setTunModal(false);
        setTunName('');
        setTunHost('');
        setTunToken('');
        void loadData();
      } catch (err) {
        onToast(err instanceof Error ? err.message : 'Error');
      } finally {
        setTunBusy(false);
      }
    };

    const createGit = async (e: React.FormEvent) => {
      e.preventDefault();
      try {
        const res = await api<{ webhook_secret: string }>('/api/v1/git-deploys', {
          method: 'POST',
          body: JSON.stringify({
            domain_id: gitDomain,
            repo_url: gitRepo,
            branch: gitBranch,
            build_cmd: gitBuild,
          }),
        });
        setGitModal(false);
        setGitRepo('');
        setGitBuild('');
        setGitSecretBanner(res.webhook_secret);
        onToast(t('eco.gitCreated'));
        void loadData();
      } catch (err) {
        onToast(err instanceof Error ? err.message : 'Error');
      }
    };

    return (
      <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <CloudflarePanel
          currentUser={currentUser}
          domains={domains}
          onToast={onToast}
          onTunnelCreated={() => void loadData()}
          onStatusChange={setCfConnected}
        />

        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div>
              <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <Cloud size={16} color="var(--accent-primary)" />
                <span>{t('eco.tunnelsTitle')}</span>
                <InfoTip text={tunTab === 'tunnels' ? t('tips.tunnel') : t('tips.gitDeploy')} />
              </h2>
              <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('eco.tunnelsSub')}</div>
            </div>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
              <div className="tabs">
                <button
                  type="button"
                  className={`tab-btn ${tunTab === 'tunnels' ? 'active' : ''}`}
                  onClick={() => { setTunTab('tunnels'); onTabChange?.(undefined); }}
                >
                  {t('eco.tabTunnels')} ({tunnels.length})
                </button>
                <button
                  type="button"
                  className={`tab-btn ${tunTab === 'git' ? 'active' : ''}`}
                  onClick={() => { setTunTab('git'); onTabChange?.('git'); }}
                >
                  {t('eco.tabGit')} ({gitDeploys.length})
                </button>
              </div>
              {tunTab === 'tunnels' ? (
                <button type="button" className="btn btn-primary" onClick={() => setTunModal(true)}>
                  <Plus size={13} /> {t('eco.newTunnel')}
                </button>
              ) : (
                <button type="button" className="btn btn-primary" disabled={domains.length === 0} onClick={() => setGitModal(true)}>
                  <GitBranch size={13} /> {t('eco.newGit')}
                </button>
              )}
            </div>
          </div>

          {gitSecretBanner && tunTab === 'git' && (
            <div className="secret-banner mono">
              <span>Webhook HMAC Secret (shown once): <strong>{gitSecretBanner}</strong></span>
              <button type="button" className="btn" onClick={() => copy(gitSecretBanner)}>
                <Copy size={12} /> {t('topbar.copy')}
              </button>
            </div>
          )}

          {tunTab === 'tunnels' ? (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Provider</th>
                    <th>Name</th>
                    <th>Public HTTPS Hostname</th>
                    <th>Local Target</th>
                    <th>Status</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {tunnels.map((item) => (
                    <tr key={item.id}>
                      <td>
                        <div style={{ display: 'flex', gap: 5, flexWrap: 'wrap', alignItems: 'center' }}>
                          <span className="badge badge-accent mono">{item.provider}</span>
                          {item.cf_tunnel_id && (
                            <span className="badge badge-ok" style={{ fontSize: 10 }}>API</span>
                          )}
                        </div>
                      </td>
                      <td><strong>{item.name}</strong></td>
                      <td className="mono">
                        <a
                          href={`https://${item.public_hostname}`}
                          target="_blank"
                          rel="noreferrer"
                          style={{ color: 'var(--accent)', textDecoration: 'none' }}
                        >
                          https://{item.public_hostname}
                        </a>
                      </td>
                      <td className="mono" style={{ color: 'var(--text-muted)' }}>{item.local_target}</td>
                      <td>
                        <div style={{ display: 'flex', gap: 5, flexWrap: 'wrap', alignItems: 'center' }}>
                          <span className={`badge ${item.status === 'running' ? 'badge-ok' : ''}`}>
                            <span className={`dot ${item.status === 'running' ? 'dot-ok dot-pulse' : 'dot-stopped'}`} />
                            {item.status}
                          </span>
                          {item.connector_status && item.connector_status !== 'idle' && (
                            <span className="badge mono" style={{ fontSize: 10 }}>{item.connector_status}</span>
                          )}
                        </div>
                      </td>
                      <td style={{ textAlign: 'right' }}>
                        <div style={{ display: 'inline-flex', gap: 6 }}>
                          <button
                            type="button"
                            className="btn"
                            title={t('cf.tunnelLogsBtn')}
                            onClick={async () => {
                              const res = await api<{ logs: string[] }>(`/api/v1/tunnels/${item.id}/logs`);
                              setLogModal({
                                title: `cloudflared Log — ${item.public_hostname}`,
                                text: (res.logs || []).join('\n'),
                              });
                            }}
                          >
                            {t('cf.tunnelLogsBtn')}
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
                            onClick={async () => {
                              await api(`/api/v1/tunnels/${item.id}/toggle`, { method: 'POST' });
                              void loadData();
                            }}
                          >
                            <Power size={12} />
                          </button>
                          <button
                            type="button"
                            className="btn btn-icon btn-danger-ghost"
                            onClick={async () => {
                              await api(`/api/v1/tunnels/${item.id}`, { method: 'DELETE' });
                              onToast(t('common.deletedOk'));
                              void loadData();
                            }}
                          >
                            <Trash2 size={12} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                  {tunnels.length === 0 && (
                    <tr>
                      <td colSpan={6} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 24 }}>
                        Cloudflare Tunnel veya Tailscale ekleyerek port açmadan HTTPS yayın başlat.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          ) : (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Domain</th>
                    <th>Repository & Branch</th>
                    <th>Webhook Endpoint</th>
                    <th>Last Deploy</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {gitDeploys.map((g) => (
                    <tr key={g.id}>
                      <td className="mono"><strong>{g.domain_name}</strong></td>
                      <td>
                        <div className="mono" style={{ fontSize: 12 }}>{g.repo_url}</div>
                        <span className="badge badge-accent mono">{g.branch}</span>
                      </td>
                      <td>
                        <button type="button" className="copy-chip mono" onClick={() => copy(window.location.origin + g.webhook_url)}>
                          <span>{g.webhook_url.slice(0, 30)}…</span>
                          <Copy size={11} />
                        </button>
                      </td>
                      <td className="mono" style={{ fontSize: 11.5 }}>
                        <span className={`badge ${g.last_status === 'success' ? 'badge-ok' : ''}`}>
                          {g.last_commit ? `#${g.last_commit}` : g.last_status}
                        </span>
                      </td>
                      <td style={{ textAlign: 'right' }}>
                        <div style={{ display: 'inline-flex', gap: 6 }}>
                          <button
                            type="button"
                            className="btn btn-primary"
                            onClick={async () => {
                              await api(`/api/v1/git-deploys/${g.id}/trigger`, { method: 'POST' });
                              onToast(t('eco.gitDeployed'));
                              void loadData();
                            }}
                          >
                            <Rocket size={12} /> {t('eco.deployNow')}
                          </button>
                          {g.last_log && (
                            <button
                              type="button"
                              className="btn"
                              onClick={() => setLogModal({ title: `${g.domain_name} (#${g.last_commit})`, text: g.last_log })}
                            >
                              Log
                            </button>
                          )}
                          <button
                            type="button"
                            className="btn"
                            title={t('common.edit')}
                            onClick={() => setEditGit({ ...g })}
                          >
                            <Pencil size={12} />
                          </button>
                          <button
                            type="button"
                            className="btn btn-icon btn-danger-ghost"
                            onClick={async () => {
                              await api(`/api/v1/git-deploys/${g.id}`, { method: 'DELETE' });
                              onToast(t('common.deletedOk'));
                              void loadData();
                            }}
                          >
                            <Trash2 size={12} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                  {gitDeploys.length === 0 && (
                    <tr>
                      <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 24 }}>
                        {domains.length === 0 ? t('modules.needDomain') : 'Henüz Git deposu bağlanmadı.'}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          )}
        </section>

        {/* New Tunnel Modal */}
        <Modal
          open={tunModal}
          onClose={() => setTunModal(false)}
          title={t('eco.newTunnel')}
          subtitle={t('tips.tunnel')}
          icon={<Cloud size={16} />}
          footer={
            <>
              <button type="button" className="btn" disabled={tunBusy} onClick={() => setTunModal(false)}>{t('common.cancel')}</button>
              <button type="submit" form="tunnel-form" className="btn btn-primary" disabled={tunBusy}>
                {tunBusy && <Loader2 size={13} className="t-spin" />}
                {tunBusy ? (useAutoCF ? t('common.cfWorking') : t('common.creating')) : t('eco.newTunnel')}
              </button>
            </>
          }
        >
          <form id="tunnel-form" className="form-stack" onSubmit={createTunnel}>
            <div className="form-grid-2">
              <div className="field">
                <FieldLabel label="Provider" tip={t('tips.tunnel')} />
                <Select
                  value={tunProvider}
                  onChange={(v) => setTunProvider(v as 'cloudflare' | 'tailscale')}
                  options={[
                    {
                      value: 'cloudflare',
                      label: 'Cloudflare Tunnel',
                      description: cfConnected ? t('cf.autoApiBadge') : 'Zero-port cloudflared HTTPS',
                    },
                    { value: 'tailscale', label: 'Tailscale Funnel', description: 'Private mesh + public funnel' },
                  ]}
                />
              </div>
              {!useAutoCF && (
                <label className="field">
                  <FieldLabel label="Tunnel Name" />
                  <input className="input" placeholder="office-web" value={tunName} onChange={(e) => setTunName(e.target.value)} required />
                </label>
              )}
              {useAutoCF && domains.length > 0 && (
                <div className="field">
                  <FieldLabel label="TulparOS Domain (optional)" />
                  <Select
                    mono
                    value={domains.find((d) => d.name.toLowerCase() === tunHost.toLowerCase())?.id || ''}
                    onChange={(val) => {
                      const found = domains.find((d) => d.id === val);
                      if (found) setTunHost(found.name);
                    }}
                    options={[
                      { value: '', label: 'Custom Hostname' },
                      ...domains.map((d) => ({ value: d.id, label: d.name, badge: d.runtime_type })),
                    ]}
                  />
                </div>
              )}
            </div>

            {tunProvider === 'cloudflare' && cfConnected && (
              <div
                style={{
                  display: 'flex',
                  alignItems: 'flex-start',
                  gap: 8,
                  padding: '9px 11px',
                  borderRadius: 8,
                  border: '1px solid rgba(34,197,94,0.35)',
                  background: 'rgba(34,197,94,0.08)',
                  fontSize: 12,
                  color: 'var(--text-primary)',
                  lineHeight: 1.5,
                }}
              >
                <CheckCircle2 size={14} color="#22c55e" style={{ flexShrink: 0, marginTop: 2 }} />
                <span>{t('cf.autoModeNote')}</span>
              </div>
            )}

            <div className="form-grid-2">
              <label className="field">
                <FieldLabel label="Public Hostname" />
                <input className="input mono" placeholder="app.example.com" value={tunHost} onChange={(e) => setTunHost(e.target.value)} required />
              </label>
              <label className="field">
                <FieldLabel label="Local Target" />
                <input className="input mono" value={tunTarget} onChange={(e) => setTunTarget(e.target.value)} required />
              </label>
            </div>

            {tunProvider === 'cloudflare' && cfConnected && (
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
                <FieldLabel label={t('cf.manualTokenToggle')} />
                <ToggleSwitch checked={tunManualMode} onChange={setTunManualMode} />
              </div>
            )}

            {!useAutoCF && (
              <label className="field">
                <FieldLabel label="Tunnel Token / Auth Key (AES-256-GCM)" />
                <PasswordInput placeholder="eyJhIjoi..." value={tunToken} onChange={(e) => setTunToken(e.target.value)} />
              </label>
            )}
          </form>
        </Modal>

        {/* New Git Deploy Modal */}
        <Modal
          open={gitModal}
          onClose={() => setGitModal(false)}
          title={t('eco.newGit')}
          subtitle={t('tips.gitDeploy')}
          icon={<GitBranch size={16} />}
          footer={
            <>
              <button type="button" className="btn" onClick={() => setGitModal(false)}>{t('common.cancel')}</button>
              <button type="submit" form="git-form" className="btn btn-primary">{t('eco.newGit')}</button>
            </>
          }
        >
          <form id="git-form" className="form-stack" onSubmit={createGit}>
            <div className="field">
              <FieldLabel label="Target Domain" />
              <Select
                mono
                value={gitDomain}
                onChange={setGitDomain}
                options={domains.map((d) => ({ value: d.id, label: d.name, badge: d.runtime_type }))}
              />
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
                <FieldLabel label="Build Command (optional)" />
                <input className="input mono" placeholder="npm run build" value={gitBuild} onChange={(e) => setGitBuild(e.target.value)} />
              </label>
            </div>
          </form>
        </Modal>

        <Modal
          open={Boolean(editTun)}
          onClose={() => setEditTun(null)}
          title={editTun ? `${t('common.edit')}: ${editTun.name}` : ''}
          icon={<Cloud size={16} />}
          footer={
            <>
              <button type="button" className="btn" onClick={() => setEditTun(null)}>{t('common.cancel')}</button>
              <button type="submit" form="edit-tun-form" className="btn btn-primary">{t('common.save')}</button>
            </>
          }
        >
          {editTun && (
            <form
              id="edit-tun-form"
              className="form-stack"
              onSubmit={async (e) => {
                e.preventDefault();
                await api(`/api/v1/tunnels/${editTun.id}`, { method: 'PATCH', body: JSON.stringify(editTun) });
                setEditTun(null);
                onToast(t('common.updatedOk'));
                void loadData();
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
              <label className="field">
                <FieldLabel label="New Token (optional)" />
                <PasswordInput placeholder="Boş bırakırsanız değişmez" value={editTun.token} onChange={(e) => setEditTun({ ...editTun, token: e.target.value })} />
              </label>
            </form>
          )}
        </Modal>

        <Modal
          open={Boolean(editGit)}
          onClose={() => setEditGit(null)}
          title={editGit ? `${t('common.edit')} Git: ${editGit.domain_name}` : ''}
          icon={<GitBranch size={16} />}
          footer={
            <>
              <button type="button" className="btn" onClick={() => setEditGit(null)}>{t('common.cancel')}</button>
              <button type="submit" form="edit-git-form" className="btn btn-primary">{t('common.save')}</button>
            </>
          }
        >
          {editGit && (
            <form
              id="edit-git-form"
              className="form-stack"
              onSubmit={async (e) => {
                e.preventDefault();
                await api(`/api/v1/git-deploys/${editGit.id}`, {
                  method: 'PATCH',
                  body: JSON.stringify({ repo_url: editGit.repo_url, branch: editGit.branch, build_cmd: editGit.build_cmd }),
                });
                setEditGit(null);
                onToast(t('common.updatedOk'));
                void loadData();
              }}
            >
              <label className="field">
                <FieldLabel label="Repository URL" />
                <input className="input mono" value={editGit.repo_url} onChange={(e) => setEditGit({ ...editGit, repo_url: e.target.value })} required />
              </label>
              <div className="form-grid-2">
                <label className="field">
                  <FieldLabel label="Branch" />
                  <input className="input mono" value={editGit.branch} onChange={(e) => setEditGit({ ...editGit, branch: e.target.value })} required />
                </label>
                <label className="field">
                  <FieldLabel label="Build Command" />
                  <input className="input mono" value={editGit.build_cmd} onChange={(e) => setEditGit({ ...editGit, build_cmd: e.target.value })} />
                </label>
              </div>
            </form>
          )}
        </Modal>

        <Modal open={Boolean(logModal)} onClose={() => setLogModal(null)} title={logModal?.title || ''} size="lg">
          <pre className="log-box mono" style={{ margin: 0, whiteSpace: 'pre-wrap' }}>{logModal?.text}</pre>
        </Modal>
      </div>
    );
  }

  // =========================================================================
  // 2. WORDPRESS TOOLKIT & CPANEL/PLESK MIGRATION
  // =========================================================================
  if (page === 'wordpress') {
    const installWP = async (e: React.FormEvent) => {
      e.preventDefault();
      try {
        await api('/api/v1/wordpress', {
          method: 'POST',
          body: JSON.stringify({
            domain_id: wpDomain,
            site_title: wpTitle,
            admin_user: wpAdminUser,
            admin_email: wpAdminEmail,
          }),
        });
        setWpModal(false);
        setWpTitle('');
        onToast(t('eco.wpInstalled'));
        void loadData();
      } catch (err) {
        onToast(err instanceof Error ? err.message : 'Error');
      }
    };

    const runMigration = async (e: React.FormEvent) => {
      e.preventDefault();
      try {
        if (migFile) {
          const fd = new FormData();
          fd.append('source_panel', migPanel);
          fd.append('target_domain', migDomain);
          fd.append('archive', migFile);
          const res = await fetch('/api/v1/migrations', { method: 'POST', body: fd });
          if (!res.ok) throw new Error(((await res.json()) as { error?: string }).error || 'Migration failed');
        } else {
          await api('/api/v1/migrations', {
            method: 'POST',
            body: JSON.stringify({ source_panel: migPanel, target_domain: migDomain }),
          });
        }
        setMigDomain('');
        setMigFile(null);
        onToast(t('eco.migDone'));
        void loadData();
      } catch (err) {
        onToast(err instanceof Error ? err.message : 'Error');
      }
    };

    return (
      <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div>
              <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <Layers size={16} color="var(--accent-primary)" />
                <span>{t('eco.wpTitle')}</span>
                <InfoTip text={wpTab === 'wp' ? t('tips.wpToolkit') : t('tips.migration')} />
              </h2>
              <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('eco.wpSub')}</div>
            </div>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
              <div className="tabs">
                <button type="button" className={`tab-btn ${wpTab === 'wp' ? 'active' : ''}`} onClick={() => { setWpTab('wp'); onTabChange?.(undefined); }}>
                  {t('eco.tabWp')} ({wpSites.length})
                </button>
                <button type="button" className={`tab-btn ${wpTab === 'migration' ? 'active' : ''}`} onClick={() => { setWpTab('migration'); onTabChange?.('migration'); }}>
                  {t('eco.tabMigration')} ({migrations.length})
                </button>
              </div>
              {wpTab === 'wp' && (
                <button type="button" className="btn btn-primary" disabled={domains.length === 0} onClick={() => setWpModal(true)}>
                  <Plus size={13} /> {t('eco.installWp')}
                </button>
              )}
            </div>
          </div>

          {wpTab === 'wp' ? (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Site & URL</th>
                    <th>Version & DB</th>
                    <th>WP_DEBUG</th>
                    <th>Auto-Update</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {wpSites.map((w) => (
                    <tr key={w.id}>
                      <td>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 7 }}>
                          <strong>{w.site_title}</strong>
                          {w.is_staging && <span className="badge badge-spark">STAGING</span>}
                        </div>
                        <div className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{w.site_url}</div>
                      </td>
                      <td className="mono" style={{ fontSize: 12 }}>
                        <div>WP {w.wp_version}</div>
                        <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>{w.db_name}</div>
                      </td>
                      <td>
                        <ToggleSwitch
                          checked={w.debug_mode}
                          onChange={async (next) => {
                            await api(`/api/v1/wordpress/${w.id}`, { method: 'PATCH', body: JSON.stringify({ debug_mode: next, auto_update: w.auto_update }) });
                            void loadData();
                          }}
                        />
                      </td>
                      <td>
                        <ToggleSwitch
                          checked={w.auto_update}
                          onChange={async (next) => {
                            await api(`/api/v1/wordpress/${w.id}`, { method: 'PATCH', body: JSON.stringify({ debug_mode: w.debug_mode, auto_update: next }) });
                            void loadData();
                          }}
                        />
                      </td>
                      <td style={{ textAlign: 'right' }}>
                        <div style={{ display: 'inline-flex', gap: 6 }}>
                          {!w.is_staging ? (
                            <button
                              type="button"
                              className="btn"
                              onClick={async () => {
                                await api(`/api/v1/wordpress/${w.id}/clone-staging`, { method: 'POST' });
                                onToast(t('eco.wpCloned'));
                                void loadData();
                              }}
                            >
                              <Boxes size={12} /> {t('eco.cloneStaging')}
                            </button>
                          ) : (
                            <button
                              type="button"
                              className="btn btn-primary"
                              onClick={async () => {
                                await api(`/api/v1/wordpress/${w.id}/push-live`, { method: 'POST' });
                                onToast(t('eco.wpPushed'));
                                void loadData();
                              }}
                            >
                              <Rocket size={12} /> {t('eco.pushLive')}
                            </button>
                          )}
                          <button
                            type="button"
                            className="btn btn-icon"
                            onClick={async () => {
                              await api(`/api/v1/wordpress/${w.id}`, { method: 'DELETE' });
                              void loadData();
                            }}
                          >
                            <Trash2 size={12} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                  {wpSites.length === 0 && (
                    <tr>
                      <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 24 }}>
                        {domains.length === 0 ? t('modules.needDomain') : 'Tek tıkla WordPress kur ve Staging klonlama akışını dene.'}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          ) : (
            <>
              <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }} onSubmit={runMigration}>
                <Select
                  size="sm"
                  width={150}
                  value={migPanel}
                  onChange={(v) => setMigPanel(v as 'cpanel' | 'plesk')}
                  options={[
                    { value: 'cpanel', label: 'cPanel', description: 'cpmove / full backup' },
                    { value: 'plesk', label: 'Plesk', description: 'Plesk domain archive' },
                  ]}
                />
                <input
                  className="input mono"
                  style={{ width: 210 }}
                  placeholder="imported-site.com"
                  value={migDomain}
                  onChange={(e) => setMigDomain(e.target.value)}
                  required
                />
                <label className="btn" style={{ cursor: 'pointer' }}>
                  <Upload size={13} /> {migFile ? migFile.name : 'Archive (.zip optional)'}
                  <input type="file" accept=".zip" hidden onChange={(e) => setMigFile(e.target.files?.[0] || null)} />
                </label>
                <button type="submit" className="btn btn-primary">
                  <Wand2 size={13} /> {t('eco.startMigration')}
                </button>
              </form>

              <div className="table-wrap">
                <table className="table">
                  <thead>
                    <tr>
                      <th>Source</th>
                      <th>Domain & Archive</th>
                      <th>Files / DB / DNS</th>
                      <th>Status</th>
                      <th style={{ textAlign: 'right' }}>Log</th>
                    </tr>
                  </thead>
                  <tbody>
                    {migrations.map((m) => (
                      <tr key={m.id}>
                        <td><span className="badge badge-accent mono">{m.source_panel}</span></td>
                        <td>
                          <strong className="mono">{m.target_domain}</strong>
                          <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>{m.archive_name}</div>
                        </td>
                        <td className="mono tabular">{m.files_count} files · {m.dbs_count} DB · {m.dns_count} DNS</td>
                        <td><span className="badge badge-ok">{m.status}</span></td>
                        <td style={{ textAlign: 'right' }}>
                          <div style={{ display: 'inline-flex', gap: 5 }}>
                            <button type="button" className="btn" onClick={() => setLogModal({ title: m.archive_name, text: m.log_text })}>
                              Log
                            </button>
                            <button
                              type="button"
                              className="btn btn-icon btn-danger-ghost"
                              title={t('common.delete')}
                              onClick={async () => {
                                await api(`/api/v1/migrations/${m.id}`, { method: 'DELETE' });
                                onToast(t('common.deletedOk'));
                                void loadData();
                              }}
                            >
                              <Trash2 size={12} />
                            </button>
                          </div>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </>
          )}
        </section>

        <Modal
          open={wpModal}
          onClose={() => setWpModal(false)}
          title={t('eco.installWp')}
          subtitle={t('tips.wpToolkit')}
          icon={<Layers size={16} />}
          footer={
            <>
              <button type="button" className="btn" onClick={() => setWpModal(false)}>{t('common.cancel')}</button>
              <button type="submit" form="wp-form" className="btn btn-primary">{t('eco.installWp')}</button>
            </>
          }
        >
          <form id="wp-form" className="form-stack" onSubmit={installWP}>
            <div className="field">
              <FieldLabel label="Target Domain" />
              <Select
                mono
                value={wpDomain}
                onChange={setWpDomain}
                options={domains.map((d) => ({ value: d.id, label: d.name, badge: `${d.runtime_type} ${d.runtime_version}` }))}
              />
            </div>
            <label className="field">
              <FieldLabel label="Site Title" />
              <input className="input" placeholder="My WordPress Site" value={wpTitle} onChange={(e) => setWpTitle(e.target.value)} required />
            </label>
            <div className="form-grid-2">
              <label className="field">
                <FieldLabel label="Admin Username" />
                <input className="input mono" value={wpAdminUser} onChange={(e) => setWpAdminUser(e.target.value)} required />
              </label>
              <label className="field">
                <FieldLabel label="Admin Email" />
                <input className="input" type="email" placeholder="admin@example.com" value={wpAdminEmail} onChange={(e) => setWpAdminEmail(e.target.value)} />
              </label>
            </div>
          </form>
        </Modal>

        <Modal open={Boolean(logModal)} onClose={() => setLogModal(null)} title={logModal?.title || ''} size="lg">
          <pre className="log-box mono" style={{ margin: 0, whiteSpace: 'pre-wrap' }}>{logModal?.text}</pre>
        </Modal>
      </div>
    );
  }

  // =========================================================================
  // 3. SECURITY ADVISOR & UPTIME ALERTS
  // =========================================================================
  if (page === 'security') {
    const createAlert = async (e: React.FormEvent) => {
      e.preventDefault();
      try {
        await api('/api/v1/alerts/channels', {
          method: 'POST',
          body: JSON.stringify({ provider: alProvider, name: alName, target: alTarget, secret: alSecret }),
        });
        setAlertModal(false);
        setAlName('');
        setAlTarget('');
        setAlSecret('');
        onToast(t('eco.alertAdded'));
        void loadData();
      } catch (err) {
        onToast(err instanceof Error ? err.message : 'Error');
      }
    };

    return (
      <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div>
              <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <ShieldCheck size={16} color="var(--status-ok)" />
                <span>{t('eco.secTitle')}</span>
                <InfoTip text={t('tips.securityAdvisor')} />
              </h2>
              <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('eco.secSub')}</div>
            </div>
            {advisor && (
              <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
                <span className="badge badge-ok mono tabular" style={{ fontSize: 13, padding: '5px 10px' }}>
                  {advisor.score} / 100 · {advisor.grade}
                </span>
              </div>
            )}
          </div>

          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Security Check</th>
                  <th>Severity</th>
                  <th>Weight</th>
                  <th>Status</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {(advisor?.checks || []).map((c) => (
                  <tr key={c.id}>
                    <td>
                      <div style={{ fontWeight: 500 }}>{c.title}</div>
                      <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{c.description}</div>
                    </td>
                    <td><span className={`badge mono ${c.severity === 'high' ? 'badge-spark' : ''}`}>{c.severity}</span></td>
                    <td className="mono tabular">+{c.weight}</td>
                    <td>
                      {c.passed ? (
                        <span className="badge badge-ok"><CheckCircle2 size={11} /> {t('eco.passed')}</span>
                      ) : (
                        <span className="badge badge-spark"><ShieldAlert size={11} /> {t('eco.actionNeeded')}</span>
                      )}
                    </td>
                    <td style={{ textAlign: 'right' }}>
                      {!c.passed && c.fixable && isAdmin ? (
                        <button
                          type="button"
                          className="btn btn-primary"
                          onClick={async () => {
                            await api(`/api/v1/security/fix/${c.id}`, { method: 'POST' });
                            onToast(t('eco.secFixed'));
                            void loadData();
                          }}
                        >
                          <Wand2 size={12} /> {t('eco.fixNow')}
                        </button>
                      ) : (
                        <span className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                          {c.passed ? 'OK' : 'Manual'}
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <Bell size={15} color="var(--accent-primary)" />
              <span>Uptime & Security Alert Channels (Telegram / Discord / Webhook)</span>
              <InfoTip text={t('tips.alertChannels')} />
            </h3>
            <button type="button" className="btn btn-primary" onClick={() => setAlertModal(true)}>
              <Plus size={13} /> {t('eco.addAlert')}
            </button>
          </div>
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Provider</th>
                  <th>Name</th>
                  <th>Target</th>
                  <th>Last Sent</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {alerts.map((a) => (
                  <tr key={a.id}>
                    <td><span className="badge badge-accent mono">{a.provider}</span></td>
                    <td><strong>{a.name}</strong></td>
                    <td className="mono" style={{ fontSize: 12 }}>{a.target}</td>
                    <td className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{a.last_sent || '—'}</td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 6 }}>
                        <button
                          type="button"
                          className="btn"
                          onClick={async () => {
                            await api(`/api/v1/alerts/channels/${a.id}/test`, { method: 'POST' });
                            onToast(t('eco.alertTested'));
                            void loadData();
                          }}
                        >
                          <Play size={12} /> {t('eco.sendTest')}
                        </button>
                        <button
                          type="button"
                          className="btn"
                          title={t('common.edit')}
                          onClick={() => setEditAlert({ ...a, secret: '' })}
                        >
                          <Pencil size={12} />
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon btn-danger-ghost"
                          onClick={async () => {
                            await api(`/api/v1/alerts/channels/${a.id}`, { method: 'DELETE' });
                            onToast(t('common.deletedOk'));
                            void loadData();
                          }}
                        >
                          <Trash2 size={12} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <Modal
          open={alertModal}
          onClose={() => setAlertModal(false)}
          title={t('eco.addAlert')}
          subtitle={t('tips.alertChannels')}
          icon={<Bell size={16} />}
          footer={
            <>
              <button type="button" className="btn" onClick={() => setAlertModal(false)}>{t('common.cancel')}</button>
              <button type="submit" form="alert-form" className="btn btn-primary">{t('eco.addAlert')}</button>
            </>
          }
        >
          <form id="alert-form" className="form-stack" onSubmit={createAlert}>
            <div className="form-grid-2">
              <div className="field">
                <FieldLabel label="Provider" />
                <Select
                  value={alProvider}
                  onChange={setAlProvider}
                  options={[
                    { value: 'telegram', label: 'Telegram Bot' },
                    { value: 'discord', label: 'Discord Webhook' },
                    { value: 'webhook', label: 'Custom JSON Webhook' },
                    { value: 'email', label: 'Email' },
                  ]}
                />
              </div>
              <label className="field">
                <FieldLabel label="Channel Name" />
                <input className="input" placeholder="Ops Alerts" value={alName} onChange={(e) => setAlName(e.target.value)} required />
              </label>
            </div>
            <label className="field">
              <FieldLabel label="Target (Chat ID / Webhook URL / Email)" />
              <input className="input mono" placeholder="-1001234567890" value={alTarget} onChange={(e) => setAlTarget(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Bot Token / Secret (AES-256-GCM Encrypted)" />
              <PasswordInput value={alSecret} onChange={(e) => setAlSecret(e.target.value)} />
            </label>
          </form>
        </Modal>
        <Modal
          open={Boolean(editAlert)}
          onClose={() => setEditAlert(null)}
          title={editAlert ? `${t('common.edit')}: ${editAlert.name}` : ''}
          icon={<Bell size={16} />}
          footer={
            <>
              <button type="button" className="btn" onClick={() => setEditAlert(null)}>{t('common.cancel')}</button>
              <button type="submit" form="edit-alert-form" className="btn btn-primary">{t('common.save')}</button>
            </>
          }
        >
          {editAlert && (
            <form
              id="edit-alert-form"
              className="form-stack"
              onSubmit={async (e) => {
                e.preventDefault();
                await api(`/api/v1/alerts/channels/${editAlert.id}`, { method: 'PATCH', body: JSON.stringify(editAlert) });
                setEditAlert(null);
                onToast(t('common.updatedOk'));
                void loadData();
              }}
            >
              <label className="field">
                <FieldLabel label="Channel Name" />
                <input className="input" value={editAlert.name} onChange={(e) => setEditAlert({ ...editAlert, name: e.target.value })} required />
              </label>
              <label className="field">
                <FieldLabel label="Target (Chat ID / Webhook URL / Email)" />
                <input className="input mono" value={editAlert.target} onChange={(e) => setEditAlert({ ...editAlert, target: e.target.value })} required />
              </label>
              <label className="field">
                <FieldLabel label="New Secret / Token (optional)" />
                <PasswordInput placeholder="Boş bırakırsanız değişmez" value={editAlert.secret} onChange={(e) => setEditAlert({ ...editAlert, secret: e.target.value })} />
              </label>
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', padding: '10px 12px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-canvas)' }}>
                <FieldLabel label="Enabled" />
                <ToggleSwitch checked={editAlert.enabled} onChange={(v) => setEditAlert({ ...editAlert, enabled: v })} />
              </div>
            </form>
          )}
        </Modal>
      </div>
    );
  }

  // =========================================================================
  // 4. MULTI-SERVER REMOTE AGENT & RESOURCE ISOLATION
  // =========================================================================
  const addNode = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const res = await api<{ agent_command: string }>('/api/v1/nodes', {
        method: 'POST',
        body: JSON.stringify({ name: nodeName, host: nodeHost, port: nodePort, os_type: nodeOS, arch: 'amd64' }),
      });
      setNodeModal(false);
      setNodeName('');
      setNodeHost('');
      setAgentCmdBanner(res.agent_command);
      onToast(t('eco.nodeAdded'));
      void loadData();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    }
  };

  const saveLimit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!limitEditing) return;
    try {
      await api('/api/v1/resources/limits', {
        method: 'POST',
        body: JSON.stringify(limitEditing),
      });
      setLimitEditing(null);
      onToast(t('eco.limitApplied'));
      void loadData();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div>
            <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <Server size={16} color="var(--accent-primary)" />
              <span>{t('eco.nodesTitle')}</span>
              <InfoTip text={nodeTab === 'nodes' ? t('tips.multiServer') : t('tips.resourceLimits')} />
            </h2>
            <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('eco.nodesSub')}</div>
          </div>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
            <div className="tabs">
              <button type="button" className={`tab-btn ${nodeTab === 'nodes' ? 'active' : ''}`} onClick={() => { setNodeTab('nodes'); onTabChange?.(undefined); }}>
                {t('eco.tabNodes')} ({nodes.length})
              </button>
              <button type="button" className={`tab-btn ${nodeTab === 'limits' ? 'active' : ''}`} onClick={() => { setNodeTab('limits'); onTabChange?.('limits'); }}>
                {t('eco.tabLimits')} ({limits.length})
              </button>
            </div>
            {nodeTab === 'nodes' && isAdmin && (
              <button type="button" className="btn btn-primary" onClick={() => setNodeModal(true)}>
                <Plus size={13} /> {t('eco.addNode')}
              </button>
            )}
          </div>
        </div>

        {agentCmdBanner && nodeTab === 'nodes' && (
          <div className="secret-banner mono">
            <span>RemoteAgent Command: <strong>{agentCmdBanner}</strong></span>
            <button type="button" className="btn" onClick={() => copy(agentCmdBanner)}>
              <Copy size={12} /> {t('topbar.copy')}
            </button>
          </div>
        )}

        {nodeTab === 'nodes' ? (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Node</th>
                  <th>OS / Arch</th>
                  <th>CPU / RAM / Disk</th>
                  <th>Status</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {nodes.map((n) => (
                  <tr key={n.id}>
                    <td>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 7 }}>
                        <strong>{n.name}</strong>
                        {n.is_local && <span className="badge badge-ok">Controller</span>}
                      </div>
                      <div className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{n.host}:{n.port}</div>
                    </td>
                    <td><span className="badge badge-accent mono">{n.os_type}/{n.arch}</span></td>
                    <td className="mono tabular" style={{ fontSize: 12 }}>
                      CPU {n.cpu_pct.toFixed(1)}% · RAM {n.mem_pct.toFixed(1)}% · DSK {n.disk_pct.toFixed(0)}%
                    </td>
                    <td>
                      <span className={`badge ${n.status === 'online' ? 'badge-ok' : 'badge-spark'}`}>
                        <Activity size={11} /> {n.status}
                      </span>
                    </td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 6 }}>
                        <button
                          type="button"
                          className="btn"
                          onClick={async () => {
                            await api(`/api/v1/nodes/${n.id}/ping`, { method: 'POST', body: JSON.stringify({}) });
                            void loadData();
                          }}
                        >
                          <RefreshCw size={12} /> Ping
                        </button>
                        {!n.is_local && isAdmin && (
                          <>
                            <button
                              type="button"
                              className="btn"
                              title={t('common.edit')}
                              onClick={() => setEditNode({ ...n })}
                            >
                              <Pencil size={12} />
                            </button>
                            <button
                              type="button"
                              className="btn btn-icon btn-danger-ghost"
                              onClick={async () => {
                                await api(`/api/v1/nodes/${n.id}`, { method: 'DELETE' });
                                onToast(t('common.deletedOk'));
                                void loadData();
                              }}
                            >
                              <Trash2 size={12} />
                            </button>
                          </>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ) : (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Account</th>
                  <th>Isolation Engine</th>
                  <th>CPU Quota</th>
                  <th>RAM Limit</th>
                  <th>IO / Procs</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {limits.map((l) => (
                  <tr key={l.user_id}>
                    <td><strong>{l.username}</strong></td>
                    <td>
                      <span className={`badge mono ${l.enforced ? 'badge-ok' : ''}`}>{l.engine}</span>
                    </td>
                    <td className="mono tabular">{l.cpu_quota_pct}%</td>
                    <td className="mono tabular">{l.ram_limit_mb} MB</td>
                    <td className="mono tabular">IO {l.io_weight} · {l.max_procs} procs</td>
                    <td style={{ textAlign: 'right' }}>
                      {isAdmin && (
                        <button type="button" className="btn" onClick={() => setLimitEditing({ ...l })}>
                          <Sliders size={12} /> {t('eco.editLimits')}
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      <Modal
        open={nodeModal}
        onClose={() => setNodeModal(false)}
        title={t('eco.addNode')}
        subtitle={t('tips.multiServer')}
        icon={<Server size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setNodeModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="node-form" className="btn btn-primary">{t('eco.addNode')}</button>
          </>
        }
      >
        <form id="node-form" className="form-stack" onSubmit={addNode}>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Node Name" />
              <input className="input mono" placeholder="ubuntu-eu-01" value={nodeName} onChange={(e) => setNodeName(e.target.value)} required />
            </label>
            <div className="field">
              <FieldLabel label="Operating System" />
              <Select
                value={nodeOS}
                onChange={(v) => setNodeOS(v as 'linux' | 'windows')}
                options={[
                  { value: 'linux', label: 'Ubuntu / Linux', description: 'systemd + cgroups v2' },
                  { value: 'windows', label: 'Windows Server / Pro', description: 'SCM + Job Objects' },
                ]}
              />
            </div>
          </div>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Host / IP" />
              <input className="input mono" placeholder="192.168.1.50" value={nodeHost} onChange={(e) => setNodeHost(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Agent Port" />
              <input className="input mono" type="number" value={nodePort} onChange={(e) => setNodePort(Number(e.target.value))} />
            </label>
          </div>
        </form>
      </Modal>

      <Modal
        open={Boolean(editNode)}
        onClose={() => setEditNode(null)}
        title={editNode ? `${t('common.edit')}: ${editNode.name}` : ''}
        icon={<Server size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setEditNode(null)}>{t('common.cancel')}</button>
            <button type="submit" form="edit-node-form" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        {editNode && (
          <form
            id="edit-node-form"
            className="form-stack"
            onSubmit={async (e) => {
              e.preventDefault();
              await api(`/api/v1/nodes/${editNode.id}`, {
                method: 'PATCH',
                body: JSON.stringify({ name: editNode.name, host: editNode.host, port: editNode.port }),
              });
              setEditNode(null);
              onToast(t('common.updatedOk'));
              void loadData();
            }}
          >
            <label className="field">
              <FieldLabel label="Node Name" />
              <input className="input mono" value={editNode.name} onChange={(e) => setEditNode({ ...editNode, name: e.target.value })} required />
            </label>
            <div className="form-grid-2">
              <label className="field">
                <FieldLabel label="Host / IP" />
                <input className="input mono" value={editNode.host} onChange={(e) => setEditNode({ ...editNode, host: e.target.value })} required />
              </label>
              <label className="field">
                <FieldLabel label="Agent Port" />
                <input className="input mono" type="number" value={editNode.port} onChange={(e) => setEditNode({ ...editNode, port: Number(e.target.value) })} />
              </label>
            </div>
          </form>
        )}
      </Modal>

      <Modal
        open={Boolean(limitEditing)}
        onClose={() => setLimitEditing(null)}
        title={limitEditing ? `${t('eco.editLimits')} — ${limitEditing.username}` : ''}
        subtitle={t('tips.resourceLimits')}
        icon={<Sliders size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setLimitEditing(null)}>{t('common.cancel')}</button>
            <button type="submit" form="limit-form" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        {limitEditing && (
          <form id="limit-form" className="form-stack" onSubmit={saveLimit}>
            <div className="form-grid-2">
              <label className="field">
                <FieldLabel label="CPU Quota (%)" />
                <input
                  className="input mono"
                  type="number"
                  min={10}
                  max={800}
                  value={limitEditing.cpu_quota_pct}
                  onChange={(e) => setLimitEditing({ ...limitEditing, cpu_quota_pct: Number(e.target.value) })}
                />
              </label>
              <label className="field">
                <FieldLabel label="RAM Ceiling (MB)" />
                <input
                  className="input mono"
                  type="number"
                  min={128}
                  max={65536}
                  value={limitEditing.ram_limit_mb}
                  onChange={(e) => setLimitEditing({ ...limitEditing, ram_limit_mb: Number(e.target.value) })}
                />
              </label>
              <label className="field">
                <FieldLabel label="IO Weight (10–1000)" />
                <input
                  className="input mono"
                  type="number"
                  min={10}
                  max={1000}
                  value={limitEditing.io_weight}
                  onChange={(e) => setLimitEditing({ ...limitEditing, io_weight: Number(e.target.value) })}
                />
              </label>
              <label className="field">
                <FieldLabel label="Max Processes" />
                <input
                  className="input mono"
                  type="number"
                  min={8}
                  max={2048}
                  value={limitEditing.max_procs}
                  onChange={(e) => setLimitEditing({ ...limitEditing, max_procs: Number(e.target.value) })}
                />
              </label>
            </div>
          </form>
        )}
      </Modal>
    </div>
  );
}
