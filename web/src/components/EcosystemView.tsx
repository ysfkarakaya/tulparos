import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Activity,
  Bell,
  Boxes,
  CheckCircle2,
  Copy,
  Flame,
  KeyRound,
  Layers,
  Pencil,
  Play,
  Plus,
  RefreshCw,
  Rocket,
  Server,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Sliders,
  Trash2,
  Upload,
  Wand2,
} from 'lucide-react';
import { api } from '../api';
import type { DomainItem, User } from '../types';
import { AccessShieldPanel, ActiveSessionsCard } from './AccessShieldPanel';
import { HostingModulesView } from './HostingModulesView';
import { TunnelsWorkspace } from './TunnelsWorkspace';
import { FieldLabel, InfoTip, Modal, PasswordInput, Select, ToggleSwitch } from './UI';

export type EcosystemPage = 'tunnels' | 'wordpress' | 'security' | 'nodes';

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

  // 3. Unified Security Center (Advisor + Access Shield & Telegram + Firewall + Alerts & Sessions)
  const [secTab, setSecTab] = useState<'advisor' | 'shield' | 'firewall' | 'alerts'>(() =>
    routeTab === 'shield' || routeTab === 'firewall' || routeTab === 'alerts' ? routeTab : 'advisor',
  );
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
    if (page === 'wordpress') setWpTab(routeTab === 'migration' ? 'migration' : 'wp');
    if (page === 'nodes') setNodeTab(routeTab === 'limits' ? 'limits' : 'nodes');
    if (page === 'security') {
      const next = routeTab === 'shield' || routeTab === 'firewall' || routeTab === 'alerts' ? routeTab : 'advisor';
      setSecTab(!isAdmin && (next === 'shield' || next === 'firewall') ? 'advisor' : next);
    }
  }, [page, routeTab, isAdmin]);

  const loadDomains = useCallback(async () => {
    const r = await fetch('/api/v1/domains');
    if (r.ok) {
      const list = ((await r.json()) as { domains: DomainItem[] }).domains || [];
      setDomains(list);
      if (list.length > 0) {
        setWpDomain((p) => p || list[0].id);
      }
    }
  }, []);

  const loadData = useCallback(async () => {
    try {
      if (page === 'wordpress') {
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
  // 1. TUNNELS & GIT AUTO-DEPLOY (Unified Clean Workspace)
  // =========================================================================
  if (page === 'tunnels') {
    return (
      <TunnelsWorkspace
        currentUser={currentUser}
        domains={domains}
        routeTab={routeTab}
        onTabChange={onTabChange}
        onToast={onToast}
      />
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
        let result: { migration: MigrationJob };
        if (migFile) {
          const fd = new FormData();
          fd.append('source_panel', migPanel);
          fd.append('target_domain', migDomain);
          fd.append('archive', migFile);
          const res = await fetch('/api/v1/migrations', { method: 'POST', body: fd });
          if (!res.ok) throw new Error(((await res.json()) as { error?: string }).error || 'Migration failed');
          result = await res.json();
        } else {
          result = await api<{ migration: MigrationJob }>('/api/v1/migrations', {
            method: 'POST',
            body: JSON.stringify({ source_panel: migPanel, target_domain: migDomain }),
          });
        }
        setMigDomain('');
        setMigFile(null);
        onToast(t(result.migration.status === 'completed' ? 'eco.migDone' : result.migration.status === 'pending_import' ? 'eco.migPending' : 'eco.migSimulation'));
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
                        <td><span className={m.status === 'completed' ? 'badge badge-ok' : 'badge badge-spark'}>{m.status === 'pending_import' ? t('eco.migPending') : m.status}</span></td>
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

    const setSecurityTab = (next: 'advisor' | 'shield' | 'firewall' | 'alerts') => {
      setSecTab(next);
      onTabChange?.(next === 'advisor' ? undefined : next);
    };

    return (
      <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        {/* Unified Security Center Header & Tabs */}
        <section className="card" style={{ padding: '12px 16px', display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <ShieldCheck size={18} color="var(--status-ok)" />
            <div>
              <div style={{ fontWeight: 700, fontSize: 14.5 }}>{t('eco.secTitle')}</div>
              <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                {isAdmin
                  ? 'Güvenlik Skoru, Giriş Kalkanı & Telegram Bot, Güvenlik Duvarı, Uyarılar ve Aktif Oturumlar tek merkezde.'
                  : t('eco.secSub')}
              </div>
            </div>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
            <div className="tabs">
              <button type="button" className={`tab ${secTab === 'advisor' ? 'active' : ''}`} onClick={() => setSecurityTab('advisor')}>
                <ShieldCheck size={12} /> Skor &amp; Öneriler
              </button>
              {isAdmin && (
                <button type="button" className={`tab ${secTab === 'shield' ? 'active' : ''}`} onClick={() => setSecurityTab('shield')}>
                  <KeyRound size={12} /> Giriş Kalkanı &amp; Telegram
                </button>
              )}
              {isAdmin && (
                <button type="button" className={`tab ${secTab === 'firewall' ? 'active' : ''}`} onClick={() => setSecurityTab('firewall')}>
                  <Flame size={12} /> Güvenlik Duvarı
                </button>
              )}
              <button type="button" className={`tab ${secTab === 'alerts' ? 'active' : ''}`} onClick={() => setSecurityTab('alerts')}>
                <Bell size={12} /> Uyarılar &amp; Oturumlar
              </button>
            </div>
            {advisor && (
              <span className="badge badge-ok mono tabular" style={{ fontSize: 12.5, padding: '4px 9px' }}>
                {advisor.score} / 100 · {advisor.grade}
              </span>
            )}
          </div>
        </section>

        {secTab === 'shield' && isAdmin && <AccessShieldPanel onToast={onToast} />}

        {secTab === 'firewall' && isAdmin && (
          <HostingModulesView page="firewall" currentUser={currentUser} onToast={onToast} />
        )}

        {secTab === 'advisor' && (
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <div>
                <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                  <Shield size={15} color="var(--accent-primary)" />
                  <span>Güvenlik Denetimi &amp; Tek Tıkla Düzeltme</span>
                  <InfoTip text={t('tips.securityAdvisor')} />
                </h2>
              </div>
              {isAdmin && (
                <button type="button" className="btn" onClick={() => setSecurityTab('shield')}>
                  <KeyRound size={12} /> Giriş Kalkanı &amp; Telegram Ayarları →
                </button>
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
        )}

        {secTab === 'alerts' && (
          <>
            <ActiveSessionsCard onToast={onToast} />
            <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div className="section-head" style={{ marginBottom: 0 }}>
                <div>
                  <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                    <Bell size={15} color="var(--accent-primary)" />
                    <span>Uptime &amp; Security Alert Channels (Telegram / Discord / Webhook)</span>
                    <InfoTip text={t('tips.alertChannels')} />
                  </h3>
                  {isAdmin && (
                    <div style={{ fontSize: 11.5, color: 'var(--text-muted)', marginTop: 2 }}>
                      İpucu: <strong>Giriş Kalkanı &amp; Telegram</strong> sekmesinde Telegram botunu bağladığında kritik sistem uyarıları da oraya otomatik iletilir.
                    </div>
                  )}
                </div>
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
          </>
        )}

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
