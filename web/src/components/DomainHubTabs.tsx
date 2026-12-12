import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive,
  Check,
  CheckCircle2,
  Cloud,
  Code2,
  Copy,
  Database,
  ExternalLink,
  FolderOpen,
  GitBranch,
  Globe,
  HardDrive,
  Loader2,
  Lock,
  Mail,
  Network,
  Pencil,
  Play,
  Plus,
  Power,
  RefreshCw,
  Rocket,
  ShieldCheck,
  Trash2,
  Wand2,
  Zap,
} from 'lucide-react';
import { api } from '../api';
import type { DomainItem } from '../types';
import { ConfirmModal, FieldLabel, InfoTip, Modal, PasswordInput, Select, ToggleSwitch } from './UI';

export type DomainHubTabId =
  | 'overview'
  | 'web'
  | 'dns'
  | 'mail'
  | 'databases'
  | 'files'
  | 'deploy'
  | 'backups'
  | 'ssh'
  | 'plugins';

interface DNSRecord {
  id: string;
  record_type: string;
  name: string;
  value: string;
  ttl: number;
  priority: number;
  proxied: boolean;
}

interface MailboxItem {
  id: string;
  address: string;
  quota_mb: number;
  used_mb: number;
  forward_to: string;
  hourly_limit: number;
  status: string;
}

interface DBItem {
  id: string;
  engine: 'mariadb' | 'postgresql' | 'valkey';
  db_name: string;
  db_user: string;
  host: string;
  port: number;
  remote_access: boolean;
  size_mb: number;
}

interface BackupItem {
  id: string;
  domain_id: string;
  target: string;
  scope: string;
  snapshot_id: string;
  size_mb: number;
  status: string;
  created_at: string;
}

interface SFTPItem {
  id: string;
  domain_id: string;
  username: string;
  home_dir: string;
  quota_mb: number;
  read_only: boolean;
  status: string;
}

interface TunnelItem {
  id: string;
  domain_id: string;
  provider: string;
  name: string;
  public_hostname: string;
  local_target: string;
  status: 'running' | 'stopped';
  cf_tunnel_id?: string;
  connector_status?: string;
}

interface WPSite {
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

interface GitItem {
  id: string;
  domain_id: string;
  repo_url: string;
  branch: string;
  build_cmd: string;
  webhook_url: string;
  last_status: string;
  last_log: string;
  last_deployed_at?: string;
}

interface CFZone {
  id: string;
  name: string;
  status: string;
  name_servers: string[];
  plan: string;
}

interface CFStatus {
  connected: boolean;
  demo_mode: boolean;
  account_name: string;
  auto_dns_sync: boolean;
  auto_tunnel: boolean;
}

export interface DomainHubCounts {
  dns: number;
  mail: number;
  databases: number;
  tunnels: number;
  backups: number;
  sftp: number;
  wp: number;
  git: number;
}

interface Props {
  domain: DomainItem;
  tab: DomainHubTabId;
  onChangeTab: (tab: DomainHubTabId) => void;
  onPatchDomain: (patch: Partial<DomainItem>) => Promise<void>;
  onToast: (msg: string) => void;
  onCountsChange?: (counts: DomainHubCounts) => void;
}

export function DomainHubTabs({
  domain,
  tab,
  onChangeTab,
  onPatchDomain,
  onToast,
  onCountsChange,
}: Props) {
  const { t } = useTranslation();

  // Live domain-scoped state
  const [serverIP, setServerIP] = useState('127.0.0.1');
  const [cfStatus, setCfStatus] = useState<CFStatus | null>(null);
  const [cfZones, setCfZones] = useState<CFZone[]>([]);
  const [dnsRecords, setDnsRecords] = useState<DNSRecord[]>([]);
  const [mailboxes, setMailboxes] = useState<MailboxItem[]>([]);
  const [databases, setDatabases] = useState<DBItem[]>([]);
  const [backups, setBackups] = useState<BackupItem[]>([]);
  const [sftpUsers, setSftpUsers] = useState<SFTPItem[]>([]);
  const [tunnels, setTunnels] = useState<TunnelItem[]>([]);
  const [wpSites, setWpSites] = useState<WPSite[]>([]);
  const [gitDeploys, setGitDeploys] = useState<GitItem[]>([]);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [actionBusy, setActionBusy] = useState<string | null>(null);

  // Modals
  const [dnsModal, setDnsModal] = useState(false);
  const [editDns, setEditDns] = useState<DNSRecord | null>(null);
  const [dnsType, setDnsType] = useState('A');
  const [dnsName, setDnsName] = useState('@');
  const [dnsVal, setDnsVal] = useState('');
  const [dnsTTL, setDnsTTL] = useState(300);
  const [dnsPrio, setDnsPrio] = useState(10);
  const [bindPreview, setBindPreview] = useState<string | null>(null);

  const [mbModal, setMbModal] = useState(false);
  const [mbLocal, setMbLocal] = useState('info');
  const [mbPass, setMbPass] = useState('');
  const [mbQuota, setMbQuota] = useState(1024);
  const [mbForward, setMbForward] = useState('');

  const [dbModal, setDbModal] = useState(false);
  const [dbEngine, setDbEngine] = useState<'mariadb' | 'postgresql' | 'valkey'>('mariadb');
  const [dbName, setDbName] = useState('');
  const [dbUser, setDbUser] = useState('');
  const [dbPass, setDbPass] = useState('');
  const [dbRemote, setDbRemote] = useState(false);

  const [wpModal, setWpModal] = useState(false);
  const [wpTitle, setWpTitle] = useState('');
  const [wpUser, setWpUser] = useState('wpadmin');
  const [wpEmail, setWpEmail] = useState('');

  const [gitModal, setGitModal] = useState(false);
  const [gitRepo, setGitRepo] = useState('');
  const [gitBranch, setGitBranch] = useState('main');
  const [gitBuild, setGitBuild] = useState('');
  const [gitLogModal, setGitLogModal] = useState<{ title: string; text: string } | null>(null);

  const [tunModal, setTunModal] = useState(false);
  const [tunTarget, setTunTarget] = useState('http://127.0.0.1:80');

  const [sftpModal, setSftpModal] = useState(false);
  const [sftpUser, setSftpUser] = useState('');
  const [sftpPass, setSftpPass] = useState('');
  const [sftpReadOnly, setSftpReadOnly] = useState(false);

  const [confirmDel, setConfirmDel] = useState<{ label: string; run: () => Promise<void> } | null>(null);

  const copy = (key: string, val: string) => {
    void navigator.clipboard?.writeText(val);
    setCopiedKey(key);
    onToast(t('topbar.copied'));
    window.setTimeout(() => setCopiedKey(null), 1400);
  };

  const loadAll = useCallback(async () => {
    try {
      const [
        ovRes,
        cfRes,
        dnsRes,
        mbRes,
        dbRes,
        bkRes,
        sftpRes,
        tunRes,
        wpRes,
        gitRes,
      ] = await Promise.all([
        fetch('/api/v1/system/metrics').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/cloudflare/status').then((r) => (r.ok ? r.json() : null)),
        fetch(`/api/v1/domains/${domain.id}/dns`).then((r) => (r.ok ? r.json() : null)),
        fetch(`/api/v1/domains/${domain.id}/mailboxes`).then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/databases').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/backups').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/sftp').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/tunnels').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/wordpress').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/git-deploys').then((r) => (r.ok ? r.json() : null)),
      ]);

      const ip = (ovRes as { local_ip?: string } | null)?.local_ip;
      if (ip) setServerIP(ip);

      const cf = (cfRes as { cloudflare?: CFStatus } | null)?.cloudflare || null;
      setCfStatus(cf);
      if (cf?.connected) {
        const zRes = await fetch('/api/v1/cloudflare/zones').then((r) => (r.ok ? r.json() : null));
        setCfZones(((zRes as { zones?: CFZone[] } | null)?.zones) || []);
      } else {
        setCfZones([]);
      }

      const dRecs = ((dnsRes as { records?: DNSRecord[] } | null)?.records) || [];
      const mbs = ((mbRes as { mailboxes?: MailboxItem[] } | null)?.mailboxes) || [];
      const dbs = ((dbRes as { databases?: DBItem[] } | null)?.databases) || [];
      const allBks = ((bkRes as { backups?: BackupItem[] } | null)?.backups) || [];
      const domBks = allBks.filter((b) => !b.domain_id || b.domain_id === domain.id);
      const allSftp = ((sftpRes as { accounts?: SFTPItem[] } | null)?.accounts) || [];
      const domSftp = allSftp.filter((s) => !s.domain_id || s.domain_id === domain.id);
      const allTuns = ((tunRes as { tunnels?: TunnelItem[] } | null)?.tunnels) || [];
      const domTuns = allTuns.filter(
        (tu) =>
          tu.domain_id === domain.id ||
          tu.public_hostname.toLowerCase() === domain.name.toLowerCase(),
      );
      const allWp = ((wpRes as { sites?: WPSite[] } | null)?.sites) || [];
      const domWp = allWp.filter((w) => w.domain_id === domain.id);
      const allGit = ((gitRes as { deploys?: GitItem[] } | null)?.deploys) || [];
      const domGit = allGit.filter((g) => g.domain_id === domain.id);

      setDnsRecords(dRecs);
      setMailboxes(mbs);
      setDatabases(dbs);
      setBackups(domBks);
      setSftpUsers(domSftp);
      setTunnels(domTuns);
      setWpSites(domWp);
      setGitDeploys(domGit);

      onCountsChange?.({
        dns: dRecs.length,
        mail: mbs.length,
        databases: dbs.length,
        tunnels: domTuns.length,
        backups: domBks.length,
        sftp: domSftp.length,
        wp: domWp.length,
        git: domGit.length,
      });
    } catch {
      // ignore transient poll errors
    }
  }, [domain.id, domain.name, onCountsChange]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  // Match the longest Cloudflare zone for this domain (supports .com.tr & subdomains)
  const matchedZone = useMemo(() => {
    const host = domain.name.toLowerCase();
    let best: CFZone | null = null;
    for (const z of cfZones) {
      const zn = z.name.toLowerCase();
      if (host === zn || host.endsWith(`.${zn}`)) {
        if (!best || zn.length > best.name.length) best = z;
      }
    }
    return best;
  }, [cfZones, domain.name]);

  const activeTunnel = tunnels.find((tu) => tu.status === 'running') || tunnels[0] || null;
  const hasSPF = dnsRecords.some((r) => r.record_type === 'TXT' && r.value.toLowerCase().includes('v=spf1'));
  const hasDKIM = dnsRecords.some((r) => r.record_type === 'TXT' && r.name.toLowerCase().includes('domainkey'));
  const hasDMARC = dnsRecords.some((r) => r.record_type === 'TXT' && r.name.toLowerCase().includes('_dmarc'));
  const hasWebDNS = dnsRecords.some((r) => r.record_type === 'A' || r.record_type === 'AAAA' || r.record_type === 'CNAME');

  const runAction = async (key: string, fn: () => Promise<void>) => {
    if (actionBusy) return;
    setActionBusy(key);
    try {
      await fn();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setActionBusy(null);
    }
  };

  const applyDNSTemplate = () =>
    runAction('dns-tpl', async () => {
      await api(`/api/v1/domains/${domain.id}/dns/apply-template`, {
        method: 'POST',
        body: JSON.stringify({ ip_address: serverIP }),
      });
      onToast(t('modules.dnsTemplateOk'));
      await loadAll();
    });

  const pushCF = () =>
    runAction('cf-push', async () => {
      const res = await api<{ pushed: number }>(`/api/v1/cloudflare/domains/${domain.id}/sync-dns`, {
        method: 'POST',
        body: '{}',
      });
      onToast(`Cloudflare: ${res.pushed} kayıt senkronlandı`);
      await loadAll();
    });

  const pullCF = () =>
    runAction('cf-pull', async () => {
      const res = await api<{ imported: number }>(`/api/v1/cloudflare/domains/${domain.id}/pull-dns`, {
        method: 'POST',
      });
      onToast(`Cloudflare: ${res.imported} kayıt içe aktarıldı`);
      await loadAll();
    });

  const publishOneClickTunnel = (target = 'http://127.0.0.1:80') =>
    runAction('cf-tunnel', async () => {
      await api('/api/v1/cloudflare/tunnels/one-click', {
        method: 'POST',
        body: JSON.stringify({
          domain_id: domain.id,
          hostname: domain.name,
          local_target: target,
        }),
      });
      setTunModal(false);
      onToast(t('cf.tunnel1ClickOk'));
      await loadAll();
    });

  const addZoneToCF = () =>
    runAction('cf-zone', async () => {
      await api('/api/v1/cloudflare/zones', {
        method: 'POST',
        body: JSON.stringify({ domain: domain.name }),
      });
      onToast(t('cf.zoneAddedOk'));
      await loadAll();
    });

  const safeSlug = domain.name.replace(/[^a-z0-9]/gi, '_').toLowerCase().slice(0, 14) || 'site';

  return (
    <>
      {/* ================================================================= */}
      {/* TAB: OVERVIEW — SMART SETUP CHECKLIST & DNS DIRECTION GUIDE        */}
      {/* ================================================================= */}
      {tab === 'overview' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          {/* Smart Next-Steps & DNS Guidance Card */}
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <div>
                <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
                  <Rocket size={16} color="var(--accent-primary)" />
                  <span>{t('hub.guideTitle')}</span>
                  {activeTunnel || (matchedZone?.status === 'active' && hasWebDNS) ? (
                    <span className="badge badge-ok">{t('hub.readyBadge')}</span>
                  ) : (
                    <span className="badge badge-spark">{t('hub.actionBadge')}</span>
                  )}
                </h2>
                <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  {t('hub.guideSub', { domain: domain.name })}
                </div>
              </div>
              <button type="button" className="btn" onClick={() => void loadAll()}>
                <RefreshCw size={12} /> {t('topbar.refresh')}
              </button>
            </div>

            {/* STEP 1: DNS & NAMESERVER DIRECTION */}
            <div
              style={{
                display: 'flex',
                flexDirection: 'column',
                gap: 10,
                padding: 14,
                borderRadius: 9,
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-canvas)',
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8 }}>
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8, fontWeight: 600, fontSize: 13 }}>
                  <span className={`badge mono ${activeTunnel || hasWebDNS ? 'badge-ok' : 'badge-accent'}`}>1</span>
                  <span>{t('hub.step1Title')}</span>
                </div>
                <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                  {cfStatus?.connected && !activeTunnel && (
                    <button
                      type="button"
                      className="btn btn-primary"
                      disabled={actionBusy !== null}
                      onClick={() => void publishOneClickTunnel()}
                    >
                      {actionBusy === 'cf-tunnel' ? <Loader2 size={12} className="t-spin" /> : <Zap size={12} />}
                      {actionBusy === 'cf-tunnel' ? t('common.cfWorking') : t('hub.publishViaTunnel')}
                    </button>
                  )}
                  {cfStatus?.connected && !matchedZone && (
                    <button
                      type="button"
                      className="btn"
                      disabled={actionBusy !== null}
                      onClick={() => void addZoneToCF()}
                    >
                      {actionBusy === 'cf-zone' ? <Loader2 size={12} className="t-spin" /> : <Cloud size={12} color="#f59e0b" />}
                      {t('cf.addZone')}
                    </button>
                  )}
                  {dnsRecords.length === 0 && (
                    <button
                      type="button"
                      className="btn"
                      disabled={actionBusy !== null}
                      onClick={() => void applyDNSTemplate()}
                    >
                      {actionBusy === 'dns-tpl' ? <Loader2 size={12} className="t-spin" /> : <Wand2 size={12} />}
                      {t('modules.applyTemplate')}
                    </button>
                  )}
                  {cfStatus?.connected && dnsRecords.length > 0 && (
                    <button
                      type="button"
                      className="btn"
                      disabled={actionBusy !== null}
                      onClick={() => void pushCF()}
                    >
                      {actionBusy === 'cf-push' ? <Loader2 size={12} className="t-spin" /> : <Cloud size={12} color="#f59e0b" />}
                      {t('cf.pushDns')}
                    </button>
                  )}
                </div>
              </div>

              {/* Scenario A: Cloudflare Tunnel Active */}
              {activeTunnel ? (
                <div
                  style={{
                    display: 'flex',
                    flexDirection: 'column',
                    gap: 8,
                    padding: '10px 12px',
                    borderRadius: 8,
                    border: '1px solid rgba(16,185,129,0.35)',
                    background: 'var(--status-ok-soft)',
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap', fontSize: 12.5 }}>
                    <CheckCircle2 size={15} color="var(--status-ok)" />
                    <span>{t('hub.tunnelActiveDesc')}</span>
                    <a
                      href={`https://${activeTunnel.public_hostname}`}
                      target="_blank"
                      rel="noreferrer"
                      className="mono"
                      style={{ color: 'var(--accent-primary)', fontWeight: 600, textDecoration: 'none' }}
                    >
                      https://{activeTunnel.public_hostname} ↗
                    </a>
                  </div>
                  {activeTunnel.cf_tunnel_id && (
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap', fontSize: 12 }}>
                      <span style={{ color: 'var(--text-muted)' }}>CNAME:</span>
                      <button
                        type="button"
                        className="copy-chip mono"
                        onClick={() => copy('cname', `${activeTunnel.cf_tunnel_id}.cfargotunnel.com`)}
                      >
                        <span>{activeTunnel.cf_tunnel_id}.cfargotunnel.com</span>
                        {copiedKey === 'cname' ? <Check size={11} /> : <Copy size={11} />}
                      </button>
                      <span className="badge mono">{activeTunnel.connector_status || 'running'}</span>
                    </div>
                  )}
                </div>
              ) : null}

              {/* Matched Cloudflare Zone Nameservers */}
              {matchedZone && (
                <div
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    flexWrap: 'wrap',
                    gap: 10,
                    padding: '9px 12px',
                    borderRadius: 8,
                    border: '1px solid var(--border-subtle)',
                    background: 'var(--bg-surface)',
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap', fontSize: 12.5 }}>
                    <Cloud size={14} color="#f59e0b" />
                    <span>
                      <strong>{matchedZone.name}</strong> ({t('hub.cfZoneLabel')})
                    </span>
                    <span className={`badge mono ${matchedZone.status === 'active' ? 'badge-ok' : 'badge-spark'}`}>
                      {matchedZone.status}
                    </span>
                    {matchedZone.status !== 'active' && (
                      <span style={{ fontSize: 12, color: 'var(--text-secondary)' }}>
                        — {t('hub.setNameserversHint')}
                      </span>
                    )}
                  </div>
                  <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                    {(matchedZone.name_servers || []).map((ns) => (
                      <button key={ns} type="button" className="copy-chip mono" onClick={() => copy(ns, ns)}>
                        <span>{ns}</span>
                        {copiedKey === ns ? <Check size={10} /> : <Copy size={10} />}
                      </button>
                    ))}
                  </div>
                </div>
              )}

              {/* Registrar / Classic DNS Table (always visible if no active tunnel, so user knows EXACT records to add!) */}
              {!activeTunnel && (
                <div>
                  <div style={{ fontSize: 12, color: 'var(--text-secondary)', marginBottom: 8, lineHeight: 1.5 }}>
                    {cfStatus?.connected ? t('hub.dnsHintCF') : t('hub.dnsHintClassic')}
                  </div>
                  <div className="table-wrap">
                    <table className="table">
                      <thead>
                        <tr>
                          <th>Type</th>
                          <th>Host / Name</th>
                          <th>Value / Target</th>
                          <th>{t('hub.purposeCol')}</th>
                        </tr>
                      </thead>
                      <tbody>
                        <tr>
                          <td><span className="badge badge-accent mono">A</span></td>
                          <td className="mono">@</td>
                          <td>
                            <button type="button" className="copy-chip mono" onClick={() => copy('ip-a', serverIP)}>
                              <span>{serverIP}</span>
                              {copiedKey === 'ip-a' ? <Check size={10} /> : <Copy size={10} />}
                            </button>
                          </td>
                          <td style={{ fontSize: 12, color: 'var(--text-secondary)' }}>{t('hub.dnsRootPurpose')}</td>
                        </tr>
                        <tr>
                          <td><span className="badge badge-accent mono">CNAME</span></td>
                          <td className="mono">www</td>
                          <td>
                            <button type="button" className="copy-chip mono" onClick={() => copy('www', domain.name)}>
                              <span>{domain.name}</span>
                              {copiedKey === 'www' ? <Check size={10} /> : <Copy size={10} />}
                            </button>
                          </td>
                          <td style={{ fontSize: 12, color: 'var(--text-secondary)' }}>{t('hub.dnsWwwPurpose')}</td>
                        </tr>
                        <tr>
                          <td><span className="badge mono">A</span></td>
                          <td className="mono">mail</td>
                          <td>
                            <button type="button" className="copy-chip mono" onClick={() => copy('ip-mail', serverIP)}>
                              <span>{serverIP}</span>
                              {copiedKey === 'ip-mail' ? <Check size={10} /> : <Copy size={10} />}
                            </button>
                          </td>
                          <td style={{ fontSize: 12, color: 'var(--text-secondary)' }}>{t('hub.dnsMailHostPurpose')}</td>
                        </tr>
                        <tr>
                          <td><span className="badge mono">MX</span></td>
                          <td className="mono">@ (Priority: 10)</td>
                          <td>
                            <button type="button" className="copy-chip mono" onClick={() => copy('mx', `mail.${domain.name}`)}>
                              <span>mail.{domain.name}</span>
                              {copiedKey === 'mx' ? <Check size={10} /> : <Copy size={10} />}
                            </button>
                          </td>
                          <td style={{ fontSize: 12, color: 'var(--text-secondary)' }}>{t('hub.dnsMxPurpose')}</td>
                        </tr>
                      </tbody>
                    </table>
                  </div>
                </div>
              )}
            </div>

            {/* STEP 2 & STEP 3 Side by Side */}
            <div className="form-grid-2">
              <div
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 10,
                  padding: 14,
                  borderRadius: 9,
                  border: '1px solid var(--border-subtle)',
                  background: 'var(--bg-canvas)',
                }}
              >
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8, fontWeight: 600, fontSize: 13 }}>
                  <span className="badge mono badge-accent">2</span>
                  <span>{t('hub.step2Title')}</span>
                </div>
                <div style={{ fontSize: 12, color: 'var(--text-secondary)', lineHeight: 1.5 }}>
                  {t('hub.step2Desc')}
                </div>
                <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                  <button type="button" className="btn" onClick={() => onChangeTab('files')}>
                    <FolderOpen size={12} /> {t('domains.tabFiles')}
                  </button>
                  <button
                    type="button"
                    className="btn"
                    onClick={() => {
                      setWpTitle(domain.name);
                      setWpEmail(`admin@${domain.name}`);
                      setWpModal(true);
                    }}
                  >
                    <Globe size={12} /> {t('eco.installWp')}
                  </button>
                  <button type="button" className="btn" onClick={() => onChangeTab('deploy')}>
                    <GitBranch size={12} /> {t('eco.tabGit')}
                  </button>
                </div>
              </div>

              <div
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 10,
                  padding: 14,
                  borderRadius: 9,
                  border: '1px solid var(--border-subtle)',
                  background: 'var(--bg-canvas)',
                }}
              >
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8, fontWeight: 600, fontSize: 13 }}>
                  <span className={`badge mono ${domain.ssl_enabled ? 'badge-ok' : 'badge-spark'}`}>3</span>
                  <span>{t('hub.step3Title')}</span>
                </div>
                <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
                  <span className={`badge ${domain.ssl_enabled ? 'badge-ok' : 'badge-spark'}`}>
                    <Lock size={11} /> SSL: {domain.ssl_enabled ? 'Aktif' : 'Kapalı'}
                  </span>
                  <span className={`badge ${domain.force_https ? 'badge-ok' : ''}`}>
                    HTTPS 301: {domain.force_https ? 'Aktif' : 'Kapalı'}
                  </span>
                  <span className={`badge ${hasSPF && hasDKIM ? 'badge-ok' : ''}`}>
                    SPF/DKIM: {hasSPF && hasDKIM ? 'Hazır' : 'Eksik'}
                  </span>
                </div>
                <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                  {!domain.ssl_enabled && (
                    <button
                      type="button"
                      className="btn btn-primary"
                      onClick={() => void onPatchDomain({ ssl_enabled: true, force_https: true })}
                    >
                      <ShieldCheck size={12} /> {t('hub.enableSSLBtn')}
                    </button>
                  )}
                  <button type="button" className="btn" onClick={() => onChangeTab('web')}>
                    <Code2 size={12} /> {t('domains.tabWeb')}
                  </button>
                  <button type="button" className="btn" onClick={() => onChangeTab('backups')}>
                    <Archive size={12} /> {t('hub.tabBackups')}
                  </button>
                </div>
              </div>
            </div>
          </section>

          {/* 6 Clickable Domain Resource Summary KPI Cards */}
          <section style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(170px, 1fr))', gap: 10 }}>
            {[
              { tab: 'dns' as DomainHubTabId, icon: <Network size={15} />, label: t('hub.tabDns'), val: dnsRecords.length },
              { tab: 'mail' as DomainHubTabId, icon: <Mail size={15} />, label: t('hub.tabMail'), val: mailboxes.length },
              { tab: 'databases' as DomainHubTabId, icon: <Database size={15} />, label: t('hub.tabDb'), val: databases.length },
              { tab: 'deploy' as DomainHubTabId, icon: <Zap size={15} />, label: t('hub.tabDeploy'), val: tunnels.length + wpSites.length + gitDeploys.length },
              { tab: 'backups' as DomainHubTabId, icon: <Archive size={15} />, label: t('hub.tabBackups'), val: backups.length },
              { tab: 'backups' as DomainHubTabId, icon: <HardDrive size={15} />, label: 'SFTP', val: sftpUsers.length },
            ].map((item, i) => (
              <button
                key={i}
                type="button"
                className="card"
                onClick={() => onChangeTab(item.tab)}
                style={{
                  textAlign: 'left',
                  cursor: 'pointer',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  padding: '12px 14px',
                }}
              >
                <div>
                  <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{item.label}</div>
                  <div className="mono tabular" style={{ fontSize: 20, fontWeight: 700, marginTop: 2 }}>{item.val}</div>
                </div>
                <div style={{ color: 'var(--accent-primary)' }}>{item.icon}</div>
              </button>
            ))}
          </section>
        </div>
      )}

      {/* ================================================================= */}
      {/* TAB: DNS & CLOUDFLARE                                             */}
      {/* ================================================================= */}
      {tab === 'dns' && (
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <Network size={15} color="var(--accent-primary)" />
                <span>{t('modules.dnsTitle')} — {domain.name}</span>
                <InfoTip text={t('tips.dnsTemplate')} />
              </h3>
            </div>
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              <button type="button" className="btn btn-primary" onClick={() => { setDnsType('A'); setDnsName('@'); setDnsVal(serverIP); setDnsTTL(300); setDnsPrio(10); setDnsModal(true); }}>
                <Plus size={12} /> Kayıt Ekle
              </button>
              <button type="button" className="btn" disabled={actionBusy !== null} onClick={() => void applyDNSTemplate()}>
                {actionBusy === 'dns-tpl' ? <Loader2 size={12} className="t-spin" /> : <Wand2 size={12} />}
                {t('modules.applyTemplate')}
              </button>
              {cfStatus?.connected && (
                <>
                  <button type="button" className="btn" disabled={actionBusy !== null} onClick={() => void pushCF()}>
                    {actionBusy === 'cf-push' ? <Loader2 size={12} className="t-spin" color="#f59e0b" /> : <Cloud size={12} color="#f59e0b" />}
                    {t('cf.pushDns')}
                  </button>
                  <button type="button" className="btn" disabled={actionBusy !== null} onClick={() => void pullCF()}>
                    {actionBusy === 'cf-pull' ? <Loader2 size={12} className="t-spin" /> : <Cloud size={12} />}
                    {t('cf.pullDns')}
                  </button>
                </>
              )}
              <button
                type="button"
                className="btn"
                onClick={async () => {
                  const res = await fetch(`/api/v1/domains/${domain.id}/dns/bind`);
                  if (res.ok) setBindPreview(await res.text());
                }}
              >
                <Code2 size={12} /> BIND
              </button>
            </div>
          </div>

          {matchedZone && (
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8, padding: '8px 12px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-canvas)', fontSize: 12 }}>
              <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <Cloud size={13} color="#f59e0b" />
                <strong>Cloudflare Zone:</strong> {matchedZone.name}
                <span className={`badge mono ${matchedZone.status === 'active' ? 'badge-ok' : 'badge-spark'}`}>{matchedZone.status}</span>
              </span>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                {(matchedZone.name_servers || []).map((ns) => (
                  <button key={ns} type="button" className="copy-chip mono" onClick={() => copy(ns, ns)}>
                    <span>{ns}</span>
                    <Copy size={10} />
                  </button>
                ))}
              </div>
            </div>
          )}

          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Type</th>
                  <th>Name</th>
                  <th>Value</th>
                  <th>TTL</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {dnsRecords.map((r) => (
                  <tr key={r.id}>
                    <td><span className="badge badge-accent mono">{r.record_type}</span></td>
                    <td className="mono">{r.name}</td>
                    <td className="mono" style={{ maxWidth: 340, wordBreak: 'break-all' }}>{r.value}</td>
                    <td className="mono tabular" style={{ color: 'var(--text-muted)' }}>{r.ttl}s</td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 6 }}>
                        <button type="button" className="btn" onClick={() => setEditDns(r)} title={t('common.edit')}>
                          <Pencil size={12} />
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon btn-danger-ghost"
                          onClick={() =>
                            setConfirmDel({
                              label: `${r.record_type} ${r.name}`,
                              run: async () => {
                                await api(`/api/v1/dns/${r.id}`, { method: 'DELETE' });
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
                {dnsRecords.length === 0 && (
                  <tr>
                    <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 18 }}>
                      {t('hub.emptyDns')}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* ================================================================= */}
      {/* TAB: MAIL & DELIVERABILITY                                        */}
      {/* ================================================================= */}
      {tab === 'mail' && (
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <Mail size={15} color="var(--accent-primary)" />
                <span>{t('modules.mailTitle')} — {domain.name}</span>
                <InfoTip text={t('tips.mailHealth')} />
              </h3>
            </div>
            <button type="button" className="btn btn-primary" onClick={() => { setMbLocal('info'); setMbPass(''); setMbQuota(1024); setMbForward(''); setMbModal(true); }}>
              <Plus size={12} /> {t('modules.addMailbox')}
            </button>
          </div>

          {/* Connection Details + SPF/DKIM/DMARC Health */}
          <div className="form-grid-2">
            <div style={{ padding: 12, borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-canvas)', display: 'flex', flexDirection: 'column', gap: 6, fontSize: 12 }}>
              <strong>IMAP / SMTP Ayarları</strong>
              <div className="kv-row">
                <span>Sunucu (IMAP/SMTP):</span>
                <button type="button" className="copy-chip mono" onClick={() => copy('mailhost', `mail.${domain.name}`)}>
                  <span>mail.{domain.name}</span>
                  <Copy size={10} />
                </button>
              </div>
              <div className="kv-row"><span>IMAP (SSL/TLS):</span><span className="mono">993</span></div>
              <div className="kv-row"><span>SMTP (STARTTLS / SSL):</span><span className="mono">587 / 465</span></div>
            </div>
            <div style={{ padding: 12, borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-canvas)', display: 'flex', flexDirection: 'column', gap: 8, fontSize: 12 }}>
              <strong>Teslimat Sağlığı (Spam Koruması)</strong>
              <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                <span className={`badge mono ${hasSPF ? 'badge-ok' : 'badge-spark'}`}>SPF: {hasSPF ? 'OK' : 'Eksik'}</span>
                <span className={`badge mono ${hasDKIM ? 'badge-ok' : 'badge-spark'}`}>DKIM: {hasDKIM ? 'OK' : 'Eksik'}</span>
                <span className={`badge mono ${hasDMARC ? 'badge-ok' : 'badge-spark'}`}>DMARC: {hasDMARC ? 'OK' : 'Eksik'}</span>
              </div>
              {(!hasSPF || !hasDKIM || !hasDMARC) && (
                <button type="button" className="btn" style={{ alignSelf: 'flex-start' }} disabled={actionBusy !== null} onClick={() => void applyDNSTemplate()}>
                  <Wand2 size={12} /> {t('modules.applyTemplate')}
                </button>
              )}
            </div>
          </div>

          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>E-Posta Adresi</th>
                  <th>Kota</th>
                  <th>Yönlendirme</th>
                  <th>Saatlik Limit</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {mailboxes.map((mb) => (
                  <tr key={mb.id}>
                    <td className="mono"><strong>{mb.address}</strong></td>
                    <td className="mono tabular">{mb.used_mb} / {mb.quota_mb} MB</td>
                    <td className="mono" style={{ color: 'var(--text-muted)' }}>{mb.forward_to || '—'}</td>
                    <td className="mono tabular">{mb.hourly_limit}/sa</td>
                    <td style={{ textAlign: 'right' }}>
                      <button
                        type="button"
                        className="btn btn-icon btn-danger-ghost"
                        onClick={() =>
                          setConfirmDel({
                            label: mb.address,
                            run: async () => {
                              await api(`/api/v1/mailboxes/${mb.id}`, { method: 'DELETE' });
                              onToast(t('common.deletedOk'));
                              await loadAll();
                            },
                          })
                        }
                      >
                        <Trash2 size={12} />
                      </button>
                    </td>
                  </tr>
                ))}
                {mailboxes.length === 0 && (
                  <tr>
                    <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 18 }}>
                      Henüz e-posta hesabı yok (örn. info@{domain.name}).
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* ================================================================= */}
      {/* TAB: DATABASES                                                    */}
      {/* ================================================================= */}
      {tab === 'databases' && (
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <Database size={15} color="var(--accent-primary)" />
              <span>{t('modules.dbTitle')}</span>
            </h3>
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                setDbEngine('mariadb');
                setDbName(`${safeSlug}_db`);
                setDbUser(`${safeSlug}_usr`);
                setDbPass('');
                setDbRemote(false);
                setDbModal(true);
              }}
            >
              <Plus size={12} /> {t('modules.addDb')}
            </button>
          </div>
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Engine</th>
                  <th>Database</th>
                  <th>User</th>
                  <th>Host : Port</th>
                  <th>Remote</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {databases.map((d) => (
                  <tr key={d.id}>
                    <td><span className="badge badge-accent mono">{d.engine}</span></td>
                    <td className="mono"><strong>{d.db_name}</strong></td>
                    <td className="mono">{d.db_user}</td>
                    <td className="mono">{d.host}:{d.port}</td>
                    <td><span className={`badge ${d.remote_access ? 'badge-spark' : 'badge-ok'}`}>{d.remote_access ? 'Remote' : 'Local'}</span></td>
                    <td style={{ textAlign: 'right' }}>
                      <button
                        type="button"
                        className="btn btn-icon btn-danger-ghost"
                        onClick={() =>
                          setConfirmDel({
                            label: d.db_name,
                            run: async () => {
                              await api(`/api/v1/databases/${d.id}`, { method: 'DELETE' });
                              onToast(t('common.deletedOk'));
                              await loadAll();
                            },
                          })
                        }
                      >
                        <Trash2 size={12} />
                      </button>
                    </td>
                  </tr>
                ))}
                {databases.length === 0 && (
                  <tr>
                    <td colSpan={6} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 18 }}>
                      Henüz veritabanı oluşturulmamış.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* ================================================================= */}
      {/* TAB: DEPLOY (TUNNELS + WORDPRESS TOOLKIT + GIT AUTO-DEPLOY)        */}
      {/* ================================================================= */}
      {tab === 'deploy' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          {/* Tunnels */}
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <Zap size={15} color="#f59e0b" />
                <span>Cloudflare Tunnel — {domain.name}</span>
              </h3>
              {cfStatus?.connected ? (
                <button type="button" className="btn btn-primary" onClick={() => { setTunTarget('http://127.0.0.1:80'); setTunModal(true); }}>
                  <Zap size={12} /> {t('cf.oneClickTunnel')}
                </button>
              ) : (
                <span className="badge">{t('cf.disconnected')}</span>
              )}
            </div>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Name</th>
                    <th>Public HTTPS</th>
                    <th>Local Target</th>
                    <th>Status</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {tunnels.map((tu) => (
                    <tr key={tu.id}>
                      <td><strong>{tu.name}</strong></td>
                      <td className="mono">
                        <a href={`https://${tu.public_hostname}`} target="_blank" rel="noreferrer" style={{ color: 'var(--accent-primary)', textDecoration: 'none' }}>
                          https://{tu.public_hostname} <ExternalLink size={10} />
                        </a>
                      </td>
                      <td className="mono" style={{ color: 'var(--text-muted)' }}>{tu.local_target}</td>
                      <td>
                        <div style={{ display: 'flex', gap: 5, alignItems: 'center' }}>
                          <span className={`badge ${tu.status === 'running' ? 'badge-ok' : ''}`}>{tu.status}</span>
                          {tu.connector_status && tu.connector_status !== 'idle' && (
                            <span className="badge mono" style={{ fontSize: 10 }}>{tu.connector_status}</span>
                          )}
                        </div>
                      </td>
                      <td style={{ textAlign: 'right' }}>
                        <div style={{ display: 'inline-flex', gap: 6 }}>
                          <button
                            type="button"
                            className="btn"
                            onClick={async () => {
                              const res = await api<{ logs: string[] }>(`/api/v1/tunnels/${tu.id}/logs`);
                              setGitLogModal({
                                title: `cloudflared Log — ${tu.public_hostname}`,
                                text: (res.logs || []).join('\n'),
                              });
                            }}
                          >
                            {t('cf.tunnelLogsBtn')}
                          </button>
                          <button type="button" className="btn" onClick={() => void runAction(`tog-${tu.id}`, async () => { await api(`/api/v1/tunnels/${tu.id}/toggle`, { method: 'POST' }); await loadAll(); })}>
                            <Power size={12} />
                          </button>
                          <button
                            type="button"
                            className="btn btn-icon btn-danger-ghost"
                            onClick={() =>
                              setConfirmDel({
                                label: tu.name,
                                run: async () => {
                                  await api(`/api/v1/tunnels/${tu.id}`, { method: 'DELETE' });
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
                      <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 14 }}>
                        Bu domain için henüz aktif tünel yok.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </section>

          {/* WordPress Toolkit */}
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <Globe size={15} color="var(--accent-primary)" />
                <span>WordPress Toolkit</span>
                <InfoTip text={t('tips.wpToolkit')} />
              </h3>
              <button
                type="button"
                className="btn btn-primary"
                onClick={() => {
                  setWpTitle(domain.name);
                  setWpEmail(`admin@${domain.name}`);
                  setWpModal(true);
                }}
              >
                <Plus size={12} /> {t('eco.installWp')}
              </button>
            </div>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Site</th>
                    <th>Version</th>
                    <th>Admin / DB</th>
                    <th>Type</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {wpSites.map((w) => (
                    <tr key={w.id}>
                      <td><strong>{w.site_title}</strong> <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>{w.site_url}</div></td>
                      <td className="mono">v{w.wp_version}</td>
                      <td className="mono" style={{ fontSize: 12 }}>{w.admin_user} · {w.db_name}</td>
                      <td><span className={`badge ${w.is_staging ? 'badge-spark' : 'badge-ok'}`}>{w.is_staging ? 'Staging' : 'Live'}</span></td>
                      <td style={{ textAlign: 'right' }}>
                        <div style={{ display: 'inline-flex', gap: 6 }}>
                          {!w.is_staging ? (
                            <button type="button" className="btn" onClick={() => void runAction(`wp-st-${w.id}`, async () => { await api(`/api/v1/wordpress/${w.id}/clone-staging`, { method: 'POST' }); onToast(t('eco.wpCloned')); await loadAll(); })}>
                              {t('eco.cloneStaging')}
                            </button>
                          ) : (
                            <button type="button" className="btn btn-primary" onClick={() => void runAction(`wp-pl-${w.id}`, async () => { await api(`/api/v1/wordpress/${w.id}/push-live`, { method: 'POST' }); onToast(t('eco.wpPushed')); await loadAll(); })}>
                              {t('eco.pushLive')}
                            </button>
                          )}
                          <button
                            type="button"
                            className="btn btn-icon btn-danger-ghost"
                            onClick={() =>
                              setConfirmDel({
                                label: w.site_title,
                                run: async () => {
                                  await api(`/api/v1/wordpress/${w.id}`, { method: 'DELETE' });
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
                  {wpSites.length === 0 && (
                    <tr>
                      <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 14 }}>
                        Bu domainde WordPress kurulu değil. Tek tıkla kurup Staging klonlayabilirsin.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </section>

          {/* Git Auto-Deploy */}
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <GitBranch size={15} color="var(--accent-primary)" />
                <span>Git Auto-Deploy</span>
                <InfoTip text={t('tips.gitDeploy')} />
              </h3>
              <button type="button" className="btn btn-primary" onClick={() => { setGitRepo(''); setGitBranch('main'); setGitBuild(''); setGitModal(true); }}>
                <Plus size={12} /> {t('eco.newGit')}
              </button>
            </div>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Repository</th>
                    <th>Branch</th>
                    <th>Status</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {gitDeploys.map((g) => (
                    <tr key={g.id}>
                      <td className="mono">{g.repo_url}</td>
                      <td className="mono">{g.branch}</td>
                      <td><span className={`badge ${g.last_status === 'success' ? 'badge-ok' : ''}`}>{g.last_status || 'ready'}</span></td>
                      <td style={{ textAlign: 'right' }}>
                        <div style={{ display: 'inline-flex', gap: 6 }}>
                          <button type="button" className="btn btn-primary" onClick={() => void runAction(`git-${g.id}`, async () => { await api(`/api/v1/git-deploys/${g.id}/trigger`, { method: 'POST' }); onToast(t('eco.gitDeployed')); await loadAll(); })}>
                            <Play size={11} /> {t('eco.deployNow')}
                          </button>
                          {g.last_log && (
                            <button type="button" className="btn" onClick={() => setGitLogModal({ title: g.repo_url, text: g.last_log })}>
                              Log
                            </button>
                          )}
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
                      <td colSpan={4} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 14 }}>
                        Henüz bağlı Git deposu yok.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </section>
        </div>
      )}

      {/* ================================================================= */}
      {/* TAB: BACKUPS & SFTP                                               */}
      {/* ================================================================= */}
      {tab === 'backups' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <Archive size={15} color="var(--accent-primary)" />
                <span>Restic Yedekleme — {domain.name}</span>
                <InfoTip text={t('tips.resticBackup')} />
              </h3>
              <button
                type="button"
                className="btn btn-primary"
                disabled={actionBusy !== null}
                onClick={() =>
                  void runAction('bk-create', async () => {
                    await api('/api/v1/backups', {
                      method: 'POST',
                      body: JSON.stringify({ domain_id: domain.id, target: 'local', scope: 'full' }),
                    });
                    onToast(t('modules.backupCreated'));
                    await loadAll();
                  })
                }
              >
                {actionBusy === 'bk-create' ? <Loader2 size={12} className="t-spin" /> : <Plus size={12} />}
                {t('modules.createBackup')}
              </button>
            </div>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Snapshot</th>
                    <th>Scope / Target</th>
                    <th>Size</th>
                    <th>Date</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {backups.map((b) => (
                    <tr key={b.id}>
                      <td className="mono"><strong>{b.snapshot_id}</strong></td>
                      <td className="mono">{b.scope} · {b.target}</td>
                      <td className="mono tabular">{b.size_mb.toFixed(1)} MB</td>
                      <td className="mono" style={{ color: 'var(--text-muted)' }}>{b.created_at}</td>
                      <td style={{ textAlign: 'right' }}>
                        <button
                          type="button"
                          className="btn btn-icon btn-danger-ghost"
                          onClick={() =>
                            setConfirmDel({
                              label: b.snapshot_id,
                              run: async () => {
                                await api(`/api/v1/backups/${b.id}`, { method: 'DELETE' });
                                onToast(t('common.deletedOk'));
                                await loadAll();
                              },
                            })
                          }
                        >
                          <Trash2 size={12} />
                        </button>
                      </td>
                    </tr>
                  ))}
                  {backups.length === 0 && (
                    <tr>
                      <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 14 }}>
                        Henüz yedek/snapshot alınmamış.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </section>

          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <HardDrive size={15} color="var(--accent-primary)" />
                <span>Chroot SFTP Hesapları — {domain.name}</span>
                <InfoTip text={t('tips.sftpChroot')} />
              </h3>
              <button
                type="button"
                className="btn btn-primary"
                onClick={() => {
                  setSftpUser(`${safeSlug}_sftp`);
                  setSftpPass('');
                  setSftpReadOnly(false);
                  setSftpModal(true);
                }}
              >
                <Plus size={12} /> SFTP Hesabı Aç
              </button>
            </div>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Username</th>
                    <th>Chroot Directory</th>
                    <th>Mode</th>
                    <th>Command</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {sftpUsers.map((s) => (
                    <tr key={s.id}>
                      <td className="mono"><strong>{s.username}</strong></td>
                      <td className="mono" style={{ color: 'var(--text-muted)' }}>{s.home_dir}</td>
                      <td><span className="badge">{s.read_only ? 'Read-Only' : 'Read/Write'}</span></td>
                      <td>
                        <button type="button" className="copy-chip mono" onClick={() => copy(`sftp-${s.id}`, `sftp ${s.username}@${serverIP}`)}>
                          <span>sftp {s.username}@{serverIP}</span>
                          <Copy size={10} />
                        </button>
                      </td>
                      <td style={{ textAlign: 'right' }}>
                        <button
                          type="button"
                          className="btn btn-icon btn-danger-ghost"
                          onClick={() =>
                            setConfirmDel({
                              label: s.username,
                              run: async () => {
                                await api(`/api/v1/sftp/${s.id}`, { method: 'DELETE' });
                                onToast(t('common.deletedOk'));
                                await loadAll();
                              },
                            })
                          }
                        >
                          <Trash2 size={12} />
                        </button>
                      </td>
                    </tr>
                  ))}
                  {sftpUsers.length === 0 && (
                    <tr>
                      <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 14 }}>
                        Henüz Chroot SFTP hesabı yok.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </section>
        </div>
      )}

      {/* ==================== MODALS ==================== */}

      {/* Add DNS Record Modal */}
      <Modal
        open={dnsModal}
        onClose={() => setDnsModal(false)}
        title={`DNS Kaydı Ekle — ${domain.name}`}
        icon={<Network size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setDnsModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-dns-form" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        <form
          id="hub-dns-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void runAction('add-dns', async () => {
              await api(`/api/v1/domains/${domain.id}/dns`, {
                method: 'POST',
                body: JSON.stringify({ record_type: dnsType, name: dnsName, value: dnsVal, ttl: dnsTTL, priority: dnsPrio }),
              });
              setDnsModal(false);
              onToast(t('modules.dnsAdded'));
              await loadAll();
            });
          }}
        >
          <div className="form-grid-2">
            <div className="field">
              <FieldLabel label="Type" />
              <Select
                mono
                value={dnsType}
                onChange={setDnsType}
                options={['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'SRV', 'CAA'].map((v) => ({ value: v, label: v }))}
              />
            </div>
            <label className="field">
              <FieldLabel label="Name (Host)" />
              <input className="input mono" placeholder="@ veya www" value={dnsName} onChange={(e) => setDnsName(e.target.value)} required />
            </label>
          </div>
          <label className="field">
            <FieldLabel label="Value" />
            <input className="input mono" placeholder={serverIP} value={dnsVal} onChange={(e) => setDnsVal(e.target.value)} required />
          </label>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="TTL (sn)" />
              <input className="input mono" type="number" value={dnsTTL} onChange={(e) => setDnsTTL(Number(e.target.value))} />
            </label>
            <label className="field">
              <FieldLabel label="Priority (MX/SRV)" />
              <input className="input mono" type="number" value={dnsPrio} onChange={(e) => setDnsPrio(Number(e.target.value))} />
            </label>
          </div>
        </form>
      </Modal>

      {/* Edit DNS Modal */}
      <Modal
        open={Boolean(editDns)}
        onClose={() => setEditDns(null)}
        title={t('common.edit')}
        icon={<Pencil size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setEditDns(null)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-edit-dns" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        {editDns && (
          <form
            id="hub-edit-dns"
            className="form-stack"
            onSubmit={(e) => {
              e.preventDefault();
              void runAction('edit-dns', async () => {
                await api(`/api/v1/dns/${editDns.id}`, { method: 'PATCH', body: JSON.stringify(editDns) });
                setEditDns(null);
                onToast(t('common.updatedOk'));
                await loadAll();
              });
            }}
          >
            <div className="form-grid-2">
              <div className="field">
                <FieldLabel label="Type" />
                <Select
                  mono
                  value={editDns.record_type}
                  onChange={(v) => setEditDns({ ...editDns, record_type: v })}
                  options={['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'SRV', 'CAA'].map((v) => ({ value: v, label: v }))}
                />
              </div>
              <label className="field">
                <FieldLabel label="Name" />
                <input className="input mono" value={editDns.name} onChange={(e) => setEditDns({ ...editDns, name: e.target.value })} required />
              </label>
            </div>
            <label className="field">
              <FieldLabel label="Value" />
              <input className="input mono" value={editDns.value} onChange={(e) => setEditDns({ ...editDns, value: e.target.value })} required />
            </label>
            <label className="field">
              <FieldLabel label="TTL" />
              <input className="input mono" type="number" value={editDns.ttl} onChange={(e) => setEditDns({ ...editDns, ttl: Number(e.target.value) })} />
            </label>
          </form>
        )}
      </Modal>

      {/* BIND Export Modal */}
      <Modal
        open={bindPreview !== null}
        onClose={() => setBindPreview(null)}
        size="lg"
        title={`BIND Zone — ${domain.name}`}
        icon={<Code2 size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => bindPreview && copy('bind', bindPreview)}>
              <Copy size={12} /> {t('topbar.copy')}
            </button>
            <button type="button" className="btn btn-primary" onClick={() => setBindPreview(null)}>{t('drawer.close')}</button>
          </>
        }
      >
        <pre className="log-box mono" style={{ margin: 0, maxHeight: 360 }}>{bindPreview}</pre>
      </Modal>

      {/* Add Mailbox Modal */}
      <Modal
        open={mbModal}
        onClose={() => setMbModal(false)}
        title={`${t('modules.addMailbox')} — @${domain.name}`}
        icon={<Mail size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setMbModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-mb-form" className="btn btn-primary">{t('modules.addMailbox')}</button>
          </>
        }
      >
        <form
          id="hub-mb-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void runAction('add-mb', async () => {
              await api(`/api/v1/domains/${domain.id}/mailboxes`, {
                method: 'POST',
                body: JSON.stringify({ local_part: mbLocal, password: mbPass, quota_mb: mbQuota, hourly_limit: 100, forward_to: mbForward }),
              });
              setMbModal(false);
              onToast(t('modules.mailCreated'));
              await loadAll();
            });
          }}
        >
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label={`Kullanıcı (@${domain.name})`} />
              <input className="input mono" placeholder="info" value={mbLocal} onChange={(e) => setMbLocal(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Kota (MB)" />
              <input className="input mono" type="number" value={mbQuota} onChange={(e) => setMbQuota(Number(e.target.value))} />
            </label>
          </div>
          <label className="field">
            <FieldLabel label="Şifre" />
            <PasswordInput value={mbPass} onChange={(e) => setMbPass(e.target.value)} required />
          </label>
          <label className="field">
            <FieldLabel label="Yönlendirme (opsiyonel)" />
            <input className="input mono" placeholder="ornek@gmail.com" value={mbForward} onChange={(e) => setMbForward(e.target.value)} />
          </label>
        </form>
      </Modal>

      {/* Add Database Modal */}
      <Modal
        open={dbModal}
        onClose={() => setDbModal(false)}
        title={t('modules.addDb')}
        icon={<Database size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setDbModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-db-form" className="btn btn-primary">{t('modules.addDb')}</button>
          </>
        }
      >
        <form
          id="hub-db-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void runAction('add-db', async () => {
              await api('/api/v1/databases', {
                method: 'POST',
                body: JSON.stringify({ engine: dbEngine, db_name: dbName, db_user: dbUser, password: dbPass, remote_access: dbRemote }),
              });
              setDbModal(false);
              onToast(t('modules.dbCreated'));
              await loadAll();
            });
          }}
        >
          <div className="field">
            <FieldLabel label="Veritabanı Motoru" />
            <Select
              value={dbEngine}
              onChange={(v) => setDbEngine(v as 'mariadb' | 'postgresql' | 'valkey')}
              options={[
                { value: 'mariadb', label: 'MariaDB / MySQL', description: 'WordPress, Laravel, PHP' },
                { value: 'postgresql', label: 'PostgreSQL', description: 'Modern SQL / JSONB' },
                { value: 'valkey', label: 'Valkey (Redis)', description: 'In-memory Cache / Queue' },
              ]}
            />
          </div>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Veritabanı Adı" />
              <input className="input mono" value={dbName} onChange={(e) => setDbName(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Kullanıcı Adı" />
              <input className="input mono" value={dbUser} onChange={(e) => setDbUser(e.target.value)} required />
            </label>
          </div>
          <label className="field">
            <FieldLabel label="Şifre" />
            <PasswordInput value={dbPass} onChange={(e) => setDbPass(e.target.value)} required />
          </label>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <FieldLabel label="Harici Uzak Erişim" tip={t('tips.remoteDb')} />
            <ToggleSwitch checked={dbRemote} onChange={setDbRemote} />
          </div>
        </form>
      </Modal>

      {/* 1-Click Tunnel Modal */}
      <Modal
        open={tunModal}
        onClose={() => setTunModal(false)}
        title={`${t('cf.oneClickTunnel')} — ${domain.name}`}
        subtitle={t('cf.oneClickSub')}
        icon={<Zap size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setTunModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-tun-form" className="btn btn-primary" disabled={actionBusy !== null}>
              {actionBusy === 'cf-tunnel' ? <Loader2 size={13} className="t-spin" /> : <Zap size={13} />}
              {actionBusy === 'cf-tunnel' ? t('common.cfWorking') : t('cf.publishNow')}
            </button>
          </>
        }
      >
        <form
          id="hub-tun-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void publishOneClickTunnel(tunTarget);
          }}
        >
          <label className="field">
            <FieldLabel label="Local Target (Hedef Yerel Adres)" />
            <input className="input mono" value={tunTarget} onChange={(e) => setTunTarget(e.target.value)} required />
          </label>
        </form>
      </Modal>

      {/* Install WordPress Modal */}
      <Modal
        open={wpModal}
        onClose={() => setWpModal(false)}
        title={`${t('eco.installWp')} — ${domain.name}`}
        subtitle={t('tips.wpToolkit')}
        icon={<Globe size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setWpModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-wp-form" className="btn btn-primary">{t('eco.installWp')}</button>
          </>
        }
      >
        <form
          id="hub-wp-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void runAction('wp-inst', async () => {
              await api('/api/v1/wordpress', {
                method: 'POST',
                body: JSON.stringify({ domain_id: domain.id, site_title: wpTitle, admin_user: wpUser, admin_email: wpEmail }),
              });
              setWpModal(false);
              onToast(t('eco.wpInstalled'));
              await loadAll();
            });
          }}
        >
          <label className="field">
            <FieldLabel label="Site Başlığı" />
            <input className="input" value={wpTitle} onChange={(e) => setWpTitle(e.target.value)} required />
          </label>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Admin Kullanıcı" />
              <input className="input mono" value={wpUser} onChange={(e) => setWpUser(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Admin E-Posta" />
              <input className="input mono" type="email" value={wpEmail} onChange={(e) => setWpEmail(e.target.value)} required />
            </label>
          </div>
        </form>
      </Modal>

      {/* Connect Git Modal */}
      <Modal
        open={gitModal}
        onClose={() => setGitModal(false)}
        title={`${t('eco.newGit')} — ${domain.name}`}
        icon={<GitBranch size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setGitModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-git-form" className="btn btn-primary">{t('eco.newGit')}</button>
          </>
        }
      >
        <form
          id="hub-git-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void runAction('git-add', async () => {
              await api('/api/v1/git-deploys', {
                method: 'POST',
                body: JSON.stringify({ domain_id: domain.id, repo_url: gitRepo, branch: gitBranch, build_cmd: gitBuild }),
              });
              setGitModal(false);
              onToast(t('eco.gitCreated'));
              await loadAll();
            });
          }}
        >
          <label className="field">
            <FieldLabel label="Git Repository URL" />
            <input className="input mono" placeholder="https://github.com/org/repo.git" value={gitRepo} onChange={(e) => setGitRepo(e.target.value)} required />
          </label>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Branch" />
              <input className="input mono" value={gitBranch} onChange={(e) => setGitBranch(e.target.value)} />
            </label>
            <label className="field">
              <FieldLabel label="Build Command (opsiyonel)" />
              <input className="input mono" placeholder="npm run build" value={gitBuild} onChange={(e) => setGitBuild(e.target.value)} />
            </label>
          </div>
        </form>
      </Modal>

      {/* Git Log Modal */}
      <Modal open={Boolean(gitLogModal)} onClose={() => setGitLogModal(null)} size="lg" title={gitLogModal?.title || 'Deploy Log'}>
        <pre className="log-box mono" style={{ margin: 0, maxHeight: 360 }}>{gitLogModal?.text}</pre>
      </Modal>

      {/* Add SFTP Modal */}
      <Modal
        open={sftpModal}
        onClose={() => setSftpModal(false)}
        title={`Chroot SFTP — ${domain.name}`}
        icon={<HardDrive size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setSftpModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-sftp-form" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        <form
          id="hub-sftp-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void runAction('sftp-add', async () => {
              await api('/api/v1/sftp', {
                method: 'POST',
                body: JSON.stringify({ domain_id: domain.id, username: sftpUser, password: sftpPass, quota_mb: 2048, read_only: sftpReadOnly }),
              });
              setSftpModal(false);
              onToast(t('modules.sftpCreated'));
              await loadAll();
            });
          }}
        >
          <label className="field">
            <FieldLabel label="Kullanıcı Adı" />
            <input className="input mono" value={sftpUser} onChange={(e) => setSftpUser(e.target.value)} required />
          </label>
          <label className="field">
            <FieldLabel label="Şifre" />
            <PasswordInput value={sftpPass} onChange={(e) => setSftpPass(e.target.value)} required />
          </label>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <FieldLabel label="Sadece Okuma (Read-Only)" />
            <ToggleSwitch checked={sftpReadOnly} onChange={setSftpReadOnly} />
          </div>
        </form>
      </Modal>

      <ConfirmModal
        open={Boolean(confirmDel)}
        message={confirmDel ? t('common.confirmDeleteMsg', { name: confirmDel.label }) : ''}
        onCancel={() => setConfirmDel(null)}
        onConfirm={() => {
          const fn = confirmDel?.run;
          setConfirmDel(null);
          if (fn) void runAction('del', fn);
        }}
      />
    </>
  );
}
