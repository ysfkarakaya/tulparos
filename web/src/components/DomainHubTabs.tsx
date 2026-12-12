import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive,
  ArrowRightLeft,
  Check,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Clock,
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
  Save,
  ShieldCheck,
  Sliders,
  Terminal,
  Trash2,
  Wand2,
  Zap,
} from 'lucide-react';
import { api } from '../api';
import type { DomainItem, DomainPHPSettings, DomainRedirectItem } from '../types';
import { DomainSecurityAndLogs } from './DomainSecurityAndLogs';
import { BackupPoliciesCard, DomainAppsAndProcesses, SQLExplorerModal } from './EnterpriseModalsAndCards';
import { ConfirmModal, FieldLabel, Modal, PasswordInput, Select, ToggleSwitch } from './UI';

export type DomainHubTabId =
  | 'overview'
  | 'subdomains'
  | 'files'
  | 'web'
  | 'dns'
  | 'databases'
  | 'mail'
  | 'apps'
  | 'backups';

interface CronItem {
  id: string;
  domain_id: string;
  name: string;
  schedule: string;
  command: string;
  enabled: boolean;
  last_run_at?: string;
  last_status?: string;
}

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
  domain_id?: string;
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
  live_connector?: boolean;
}

export interface DomainHubCounts {
  subdomains: number;
  dns: number;
  mail: number;
  databases: number;
  tunnels: number;
  backups: number;
  sftp: number;
  wp: number;
  git: number;
  redirects: number;
  crons: number;
}

interface Props {
  domain: DomainItem;
  tab: DomainHubTabId;
  filesCount: number;
  sshCount: number;
  pluginSlotsCount: number;
  renderFilesSlot: () => ReactNode;
  renderSshSlot: () => ReactNode;
  renderWebSlot: () => ReactNode;
  renderPluginsSlot?: () => ReactNode;
  onChangeTab: (tab: DomainHubTabId) => void;
  onPatchDomain: (patch: Partial<DomainItem>) => Promise<void>;
  onOpenDomain?: (dom: DomainItem) => void;
  onReloadDomains?: () => Promise<void>;
  onToast: (msg: string) => void;
  onCountsChange?: (counts: DomainHubCounts) => void;
}

export function DomainHubTabs({
  domain,
  tab,
  filesCount,
  sshCount,
  pluginSlotsCount,
  renderFilesSlot,
  renderSshSlot,
  renderWebSlot,
  renderPluginsSlot,
  onChangeTab,
  onPatchDomain,
  onOpenDomain,
  onReloadDomains,
  onToast,
  onCountsChange,
}: Props) {
  const { t } = useTranslation();

  // Sub-tab pills per section (keeps each view super focused & calm)
  const [filesSub, setFilesSub] = useState<'files' | 'sftp' | 'ssh'>('files');
  const [dnsSub, setDnsSub] = useState<'tunnel' | 'records'>('tunnel');
  const [appsSub, setAppsSub] = useState<'wp' | 'git'>('wp');
  const [bkSub, setBkSub] = useState<'backups' | 'crons' | 'plugins'>('backups');
  const [showClassicDNS, setShowClassicDNS] = useState(false);

  // Domain-scoped live data
  const [serverIP, setServerIP] = useState('127.0.0.1');
  const [cfStatus, setCfStatus] = useState<CFStatus | null>(null);
  const [cfZones, setCfZones] = useState<CFZone[]>([]);
  const [subdomains, setSubdomains] = useState<DomainItem[]>([]);
  const [redirects, setRedirects] = useState<DomainRedirectItem[]>([]);
  const [crons, setCrons] = useState<CronItem[]>([]);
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

  // Per-domain PHP.ini state
  const [phpIni, setPhpIni] = useState<DomainPHPSettings>(() => ({
    memory_limit: domain.php_settings?.memory_limit || '256M',
    upload_max_filesize: domain.php_settings?.upload_max_filesize || '64M',
    post_max_size: domain.php_settings?.post_max_size || '64M',
    max_execution_time: domain.php_settings?.max_execution_time || 60,
    max_input_vars: domain.php_settings?.max_input_vars || 3000,
    display_errors: Boolean(domain.php_settings?.display_errors),
    timezone: domain.php_settings?.timezone || 'Europe/Istanbul',
    custom_directives: domain.php_settings?.custom_directives || '',
  }));

  useEffect(() => {
    setPhpIni({
      memory_limit: domain.php_settings?.memory_limit || '256M',
      upload_max_filesize: domain.php_settings?.upload_max_filesize || '64M',
      post_max_size: domain.php_settings?.post_max_size || '64M',
      max_execution_time: domain.php_settings?.max_execution_time || 60,
      max_input_vars: domain.php_settings?.max_input_vars || 3000,
      display_errors: Boolean(domain.php_settings?.display_errors),
      timezone: domain.php_settings?.timezone || 'Europe/Istanbul',
      custom_directives: domain.php_settings?.custom_directives || '',
    });
  }, [domain.id, domain.php_settings]);

  // Subdomain / Redirect / Cron Modals
  const [subModal, setSubModal] = useState(false);
  const [subPrefix, setSubPrefix] = useState('');
  const [subType, setSubType] = useState<'subdomain' | 'alias'>('subdomain');
  const [subRuntime, setSubRuntime] = useState<'php' | 'static' | 'node' | 'python' | 'proxy'>('php');
  const [subProxy, setSubProxy] = useState('http://127.0.0.1:3000');
  const [subAutoDns, setSubAutoDns] = useState(true);
  const [subAutoTunnel, setSubAutoTunnel] = useState(false);

  const [redirModal, setRedirModal] = useState(false);
  const [redirSource, setRedirSource] = useState('/eski');
  const [redirTarget, setRedirTarget] = useState('/yeni');
  const [redirCode, setRedirCode] = useState(301);

  const [cronModal, setCronModal] = useState(false);
  const [cronName, setCronName] = useState('');
  const [cronSched, setCronSched] = useState('0 * * * *');
  const [cronCmd, setCronCmd] = useState('');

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
  const [sqlDb, setSqlDb] = useState<DBItem | null>(null);
  const [webmailURL, setWebmailURL] = useState('');
  const [testMailOpen, setTestMailOpen] = useState(false);
  const [testMailTo, setTestMailTo] = useState('');

  const [wpModal, setWpModal] = useState(false);
  const [wpTitle, setWpTitle] = useState('');
  const [wpUser, setWpUser] = useState('wpadmin');
  const [wpEmail, setWpEmail] = useState('');

  const [gitModal, setGitModal] = useState(false);
  const [gitRepo, setGitRepo] = useState('');
  const [gitBranch, setGitBranch] = useState('main');
  const [gitBuild, setGitBuild] = useState('');
  const [logModal, setLogModal] = useState<{ title: string; text: string; reload?: () => Promise<void> } | null>(null);

  const [tunModal, setTunModal] = useState(false);
  const [tunTarget, setTunTarget] = useState('http://127.0.0.1:8088');
  const [editTun, setEditTun] = useState<TunnelItem | null>(null);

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
        mRes,
        cfRes,
        subRes,
        rdRes,
        cronRes,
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
        fetch(`/api/v1/domains/${domain.id}/subdomains`).then((r) => (r.ok ? r.json() : null)),
        fetch(`/api/v1/domains/${domain.id}/redirects`).then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/crons').then((r) => (r.ok ? r.json() : null)),
        fetch(`/api/v1/domains/${domain.id}/dns`).then((r) => (r.ok ? r.json() : null)),
        fetch(`/api/v1/domains/${domain.id}/mailboxes`).then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/databases').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/backups').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/sftp').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/tunnels').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/wordpress').then((r) => (r.ok ? r.json() : null)),
        fetch('/api/v1/git-deploys').then((r) => (r.ok ? r.json() : null)),
      ]);

      const ip = (mRes as { local_ip?: string } | null)?.local_ip;
      if (ip) setServerIP(ip);

      const cf = (cfRes as { cloudflare?: CFStatus } | null)?.cloudflare || null;
      setCfStatus(cf);
      if (cf?.connected) {
        const zRes = await fetch('/api/v1/cloudflare/zones').then((r) => (r.ok ? r.json() : null));
        setCfZones(((zRes as { zones?: CFZone[] } | null)?.zones) || []);
      } else {
        setCfZones([]);
      }

      const subs = ((subRes as { subdomains?: DomainItem[] } | null)?.subdomains) || [];
      const rds = ((rdRes as { redirects?: DomainRedirectItem[] } | null)?.redirects) || [];
      const allCrons = ((cronRes as { crons?: CronItem[]; jobs?: CronItem[] } | null)?.crons) || ((cronRes as { jobs?: CronItem[] } | null)?.jobs) || [];
      const domCrons = allCrons.filter((c) => !c.domain_id || c.domain_id === domain.id);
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

      setSubdomains(subs);
      setRedirects(rds);
      setCrons(domCrons);
      setDnsRecords(dRecs);
      setMailboxes(mbs);
      setDatabases(dbs.filter((db) => db.domain_id === domain.id));
      setBackups(domBks);
      setSftpUsers(domSftp);
      setTunnels(domTuns);
      setWpSites(domWp);
      setGitDeploys(domGit);

      onCountsChange?.({
        subdomains: subs.length,
        dns: dRecs.length,
        mail: mbs.length,
        databases: dbs.length,
        tunnels: domTuns.length,
        backups: domBks.length,
        sftp: domSftp.length,
        wp: domWp.length,
        git: domGit.length,
        redirects: rds.length,
        crons: domCrons.length,
      });
    } catch {
      // ignore
    }
  }, [domain.id, domain.name, onCountsChange]);

  useEffect(() => {
    void loadAll();
    void fetch('/api/v1/mail/webmail')
      .then((r) => (r.ok ? r.json() : null))
      .then((d: { webmail?: { enabled?: boolean; url?: string } } | null) => {
        if (d?.webmail?.enabled && d.webmail.url) setWebmailURL(d.webmail.url);
      })
      .catch(() => {});
  }, [loadAll]);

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

  const publishOneClickTunnel = (target = 'http://127.0.0.1:8088') =>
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

  const openTunnelLogs = async (tu: TunnelItem) => {
    const res = await api<{ logs: string[] }>(`/api/v1/tunnels/${tu.id}/logs`);
    setLogModal({
      title: `cloudflared — ${tu.public_hostname}`,
      text: (res.logs || []).join('\n'),
      reload: async () => {
        const fresh = await api<{ logs: string[] }>(`/api/v1/tunnels/${tu.id}/logs`);
        setLogModal((prev) => (prev ? { ...prev, text: (fresh.logs || []).join('\n') } : null));
      },
    });
  };

  const safeSlug = domain.name.replace(/[^a-z0-9]/gi, '_').toLowerCase().slice(0, 14) || 'site';

  return (
    <>
      {/* ================================================================= */}
      {/* 1. OVERVIEW TAB — CALM, SCANNABLE COCKPIT                         */}
      {/* ================================================================= */}
      {tab === 'overview' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          {/* 4 Clean Clickable Summary Tiles */}
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(210px, 1fr))', gap: 10 }}>
            <button
              type="button"
              className="card"
              onClick={() => onChangeTab('dns')}
              style={{ textAlign: 'left', cursor: 'pointer', display: 'flex', flexDirection: 'column', gap: 6, padding: '14px 16px' }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 12, color: 'var(--text-muted)' }}>
                <span>{t('hub.tabDns')}</span>
                <Zap size={14} color={activeTunnel ? 'var(--status-ok)' : '#f59e0b'} />
              </div>
              <div style={{ fontWeight: 600, fontSize: 14 }}>
                {activeTunnel
                  ? activeTunnel.connector_status === 'connected'
                    ? t('cf.stateLive')
                    : t('cf.stateSim')
                  : matchedZone
                    ? `Cloudflare (${matchedZone.status})`
                    : `${dnsRecords.length} DNS`}
              </div>
              <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                {activeTunnel ? activeTunnel.local_target : `${dnsRecords.length} kayıt · ${tunnels.length} tünel`}
              </div>
            </button>

            <button
              type="button"
              className="card"
              onClick={() => onChangeTab('web')}
              style={{ textAlign: 'left', cursor: 'pointer', display: 'flex', flexDirection: 'column', gap: 6, padding: '14px 16px' }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 12, color: 'var(--text-muted)' }}>
                <span>{t('hub.tabWebPhp')}</span>
                <Lock size={14} color={domain.ssl_enabled ? 'var(--status-ok)' : 'var(--text-muted)'} />
              </div>
              <div className="mono" style={{ fontWeight: 600, fontSize: 14 }}>
                {domain.runtime_type.toUpperCase()} {domain.runtime_version || ''}
              </div>
              <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                RAM {phpIni.memory_limit} · Upload {phpIni.upload_max_filesize} · {redirects.length} Yönlendirme
              </div>
            </button>

            <button
              type="button"
              className="card"
              onClick={() => onChangeTab('subdomains')}
              style={{ textAlign: 'left', cursor: 'pointer', display: 'flex', flexDirection: 'column', gap: 6, padding: '14px 16px' }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 12, color: 'var(--text-muted)' }}>
                <span>{t('hub.tabSubdomains')}</span>
                <Globe size={14} color="var(--accent-primary)" />
              </div>
              <div className="mono tabular" style={{ fontWeight: 600, fontSize: 14 }}>
                {subdomains.length} Alt Domain
              </div>
              <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                *.{domain.name}
              </div>
            </button>

            <button
              type="button"
              className="card"
              onClick={() => onChangeTab('databases')}
              style={{ textAlign: 'left', cursor: 'pointer', display: 'flex', flexDirection: 'column', gap: 6, padding: '14px 16px' }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 12, color: 'var(--text-muted)' }}>
                <span>{t('hub.tabDb')}</span>
                <Database size={14} color="var(--accent-primary)" />
              </div>
              <div className="mono tabular" style={{ fontWeight: 600, fontSize: 14 }}>
                {databases.length} Veritabanı
              </div>
              <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                MariaDB · PostgreSQL · Valkey
              </div>
            </button>

            <button
              type="button"
              className="card"
              onClick={() => onChangeTab('mail')}
              style={{ textAlign: 'left', cursor: 'pointer', display: 'flex', flexDirection: 'column', gap: 6, padding: '14px 16px' }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 12, color: 'var(--text-muted)' }}>
                <span>{t('hub.tabMail')}</span>
                <Mail size={14} color="var(--accent-primary)" />
              </div>
              <div className="mono tabular" style={{ fontWeight: 600, fontSize: 14 }}>
                {mailboxes.length} Posta Kutusu
              </div>
              <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                SPF/DKIM: {hasSPF && hasDKIM ? 'Hazır ✓' : 'Yapılandırılabilir'}
              </div>
            </button>

            <button
              type="button"
              className="card"
              onClick={() => onChangeTab('files')}
              style={{ textAlign: 'left', cursor: 'pointer', display: 'flex', flexDirection: 'column', gap: 6, padding: '14px 16px' }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', fontSize: 12, color: 'var(--text-muted)' }}>
                <span>{t('hub.tabFilesSftp')}</span>
                <FolderOpen size={14} color="var(--accent-primary)" />
              </div>
              <div className="mono tabular" style={{ fontWeight: 600, fontSize: 14 }}>
                {filesCount} Dosya · {backups.length} Yedek
              </div>
              <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                {sftpUsers.length} SFTP · {sshCount} SSH Key
              </div>
            </button>
          </div>

          {/* Smart, Calm Domain Setup & DNS Direction Card */}
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                <Rocket size={15} color="var(--accent-primary)" />
                <h3 className="section-title" style={{ margin: 0 }}>{t('hub.guideTitle')}</h3>
                <span className={`badge ${activeTunnel || (matchedZone?.status === 'active' && hasWebDNS) ? 'badge-ok' : 'badge-spark'}`}>
                  {activeTunnel || (matchedZone?.status === 'active' && hasWebDNS) ? t('hub.readyBadge') : t('hub.actionBadge')}
                </span>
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
                <button
                  type="button"
                  className="btn"
                  onClick={() => setShowClassicDNS((v) => !v)}
                >
                  {showClassicDNS ? <ChevronUp size={12} /> : <ChevronDown size={12} />}
                  {showClassicDNS ? t('hub.hideDnsRecords') : t('hub.showDnsRecords')}
                </button>
              </div>
            </div>

            {/* 3-Step Visual Progress Chips */}
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              <span className={`badge ${activeTunnel || hasWebDNS ? 'badge-ok' : 'badge-spark'}`}>
                1. DNS & Yayın {activeTunnel || hasWebDNS ? '✓' : ''}
              </span>
              <span className={`badge ${filesCount > 0 || wpSites.length > 0 ? 'badge-ok' : ''}`}>
                2. İçerik / Uygulama {filesCount > 0 || wpSites.length > 0 ? '✓' : ''}
              </span>
              <span className={`badge ${domain.ssl_enabled ? 'badge-ok' : 'badge-spark'}`}>
                3. SSL & HTTPS {domain.ssl_enabled ? '✓' : ''}
              </span>
            </div>

            {/* Active Tunnel Crisp Strip */}
            {activeTunnel ? (
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  flexWrap: 'wrap',
                  gap: 10,
                  padding: '10px 14px',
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
                    style={{ fontWeight: 600, color: 'var(--accent-primary)', textDecoration: 'none' }}
                  >
                    https://{activeTunnel.public_hostname} ↗
                  </a>
                </div>
                <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                  <span className="badge mono">{activeTunnel.local_target}</span>
                  <button type="button" className="btn" onClick={() => void openTunnelLogs(activeTunnel)}>
                    <Terminal size={12} /> {t('cf.tunnelLogsBtn')}
                  </button>
                </div>
              </div>
            ) : (
              <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', lineHeight: 1.5 }}>
                {cfStatus?.connected ? t('hub.dnsHintCF') : t('hub.dnsHintClassic')}
              </div>
            )}

            {/* Collapsible DNS / NS Guide Table (Auto-expanded if no tunnel, collapsed if Tunnel is already active!) */}
            {(showClassicDNS || !activeTunnel) && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                {matchedZone && (
                  <div
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'space-between',
                      flexWrap: 'wrap',
                      gap: 8,
                      padding: '8px 12px',
                      borderRadius: 8,
                      border: '1px solid var(--border-subtle)',
                      background: 'var(--bg-canvas)',
                      fontSize: 12,
                    }}
                  >
                    <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                      <Cloud size={13} color="#f59e0b" />
                      <strong>Cloudflare NS1/NS2 ({matchedZone.name}):</strong>
                      <span className={`badge mono ${matchedZone.status === 'active' ? 'badge-ok' : 'badge-spark'}`}>
                        {matchedZone.status}
                      </span>
                    </span>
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

                <div className="table-wrap">
                  <table className="table">
                    <thead>
                      <tr>
                        <th>Type</th>
                        <th>Host</th>
                        <th>Value</th>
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
                        <td><span className="badge mono">MX</span></td>
                        <td className="mono">@ (10)</td>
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

            {/* Quick Action Bar */}
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                flexWrap: 'wrap',
                gap: 8,
                paddingTop: 10,
                borderTop: '1px solid var(--border-subtle)',
              }}
            >
              <span style={{ fontSize: 12, color: 'var(--text-muted)', fontWeight: 500 }}>{t('hub.quickActions')}</span>
              <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                <button type="button" className="btn" onClick={() => { setFilesSub('files'); onChangeTab('files'); }}>
                  <FolderOpen size={12} /> {t('hub.subFiles')}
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
                <button type="button" className="btn" onClick={() => { setAppsSub('git'); onChangeTab('apps'); }}>
                  <GitBranch size={12} /> {t('eco.tabGit')}
                </button>
                <button
                  type="button"
                  className="btn"
                  disabled={actionBusy !== null}
                  onClick={() =>
                    void runAction('bk-quick', async () => {
                      await api('/api/v1/backups', {
                        method: 'POST',
                        body: JSON.stringify({ domain_id: domain.id, target: 'local', scope: 'full' }),
                      });
                      onToast(t('modules.backupCreated'));
                      await loadAll();
                    })
                  }
                >
                  {actionBusy === 'bk-quick' ? <Loader2 size={12} className="t-spin" /> : <Archive size={12} />}
                  {t('modules.createBackup')}
                </button>
                {!domain.ssl_enabled && (
                  <button
                    type="button"
                    className="btn btn-primary"
                    onClick={() => void onPatchDomain({ ssl_enabled: true, force_https: true })}
                  >
                    <ShieldCheck size={12} /> {t('hub.enableSSLBtn')}
                  </button>
                )}
              </div>
            </div>
          </section>
        </div>
      )}

      {/* ================================================================= */}
      {/* 2. FILES & SFTP TAB (Sub-pills: File Manager | SFTP | SSH Keys)   */}
      {/* ================================================================= */}
      {tab === 'files' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 8 }}>
            <div className="tabs">
              <button type="button" className={`tab-btn ${filesSub === 'files' ? 'active' : ''}`} onClick={() => setFilesSub('files')}>
                {t('hub.subFiles')} ({filesCount})
              </button>
              <button type="button" className={`tab-btn ${filesSub === 'sftp' ? 'active' : ''}`} onClick={() => setFilesSub('sftp')}>
                {t('hub.subSftp')} ({sftpUsers.length})
              </button>
              <button type="button" className={`tab-btn ${filesSub === 'ssh' ? 'active' : ''}`} onClick={() => setFilesSub('ssh')}>
                {t('hub.subSsh')} ({sshCount})
              </button>
            </div>
            {filesSub === 'sftp' && (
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
            )}
          </div>

          {filesSub === 'files' && renderFilesSlot()}
          {filesSub === 'ssh' && renderSshSlot()}
          {filesSub === 'sftp' && (
            <section className="card">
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
                        <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                          Henüz Chroot SFTP hesabı oluşturulmamış.
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </section>
          )}
        </div>
      )}

      {/* ================================================================= */}
      {/* 3. DNS & PUBLISHING TAB (Sub-pills: Tunnel & CF | DNS Records)    */}
      {/* ================================================================= */}
      {tab === 'dns' && (
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div className="tabs">
              <button type="button" className={`tab-btn ${dnsSub === 'tunnel' ? 'active' : ''}`} onClick={() => setDnsSub('tunnel')}>
                {t('hub.subTunnels')} ({tunnels.length})
              </button>
              <button type="button" className={`tab-btn ${dnsSub === 'records' ? 'active' : ''}`} onClick={() => setDnsSub('records')}>
                {t('hub.subDnsRecords')} ({dnsRecords.length})
              </button>
            </div>

            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              {dnsSub === 'tunnel' ? (
                cfStatus?.connected && (
                  <button type="button" className="btn btn-primary" onClick={() => { setTunTarget('http://127.0.0.1:8088'); setTunModal(true); }}>
                    <Zap size={12} /> {t('cf.oneClickTunnel')}
                  </button>
                )
              ) : (
                <>
                  <button type="button" className="btn btn-primary" onClick={() => { setDnsType('A'); setDnsName('@'); setDnsVal(serverIP); setDnsTTL(300); setDnsPrio(10); setDnsModal(true); }}>
                    <Plus size={12} /> Kayıt Ekle
                  </button>
                  <button type="button" className="btn" disabled={actionBusy !== null} onClick={() => void applyDNSTemplate()}>
                    <Wand2 size={12} /> Şablon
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
                </>
              )}
            </div>
          </div>

          {dnsSub === 'tunnel' ? (
            <>
              {matchedZone && (
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8, padding: '8px 12px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-canvas)', fontSize: 12 }}>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                    <Cloud size={13} color="#f59e0b" />
                    <strong>{matchedZone.name}</strong>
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
                      <th>Public HTTPS</th>
                      <th>Local Target</th>
                      <th>Durum</th>
                      <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {tunnels.map((tu) => (
                      <tr key={tu.id}>
                        <td className="mono">
                          <a href={`https://${tu.public_hostname}`} target="_blank" rel="noreferrer" style={{ fontWeight: 600, color: 'var(--accent-primary)', textDecoration: 'none' }}>
                            https://{tu.public_hostname} <ExternalLink size={10} />
                          </a>
                        </td>
                        <td className="mono" style={{ color: 'var(--text-secondary)' }}>{tu.local_target}</td>
                        <td>
                          <span className={`badge ${tu.connector_status === 'connected' ? 'badge-ok' : tu.status === 'running' ? 'badge-accent' : ''}`}>
                            <span className={`dot ${tu.status === 'running' ? 'dot-ok dot-pulse' : 'dot-stopped'}`} />
                            {tu.connector_status === 'connected'
                              ? t('cf.stateLive')
                              : tu.status === 'running'
                                ? t('cf.stateSim')
                                : t('cf.stateStopped')}
                          </span>
                        </td>
                        <td style={{ textAlign: 'right' }}>
                          <div style={{ display: 'inline-flex', gap: 6 }}>
                            <button type="button" className="btn" onClick={() => void openTunnelLogs(tu)}>
                              <Terminal size={12} /> {t('cf.tunnelLogsBtn')}
                            </button>
                            <button type="button" className="btn" onClick={() => setEditTun(tu)} title={t('common.edit')}>
                              <Pencil size={12} />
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
                        <td colSpan={4} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                          Bu domain için aktif tünel yok.
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </>
          ) : (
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
                      <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                        {t('hub.emptyDns')}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}

      {/* ================================================================= */}
      {/* 4. APPS TAB (Sub-pills: WordPress Toolkit | Git Auto-Deploy)      */}
      {/* ================================================================= */}
      {tab === 'apps' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div className="tabs">
              <button type="button" className={`tab-btn ${appsSub === 'wp' ? 'active' : ''}`} onClick={() => setAppsSub('wp')}>
                WordPress ({wpSites.length})
              </button>
              <button type="button" className={`tab-btn ${appsSub === 'git' ? 'active' : ''}`} onClick={() => setAppsSub('git')}>
                Git Auto-Deploy ({gitDeploys.length})
              </button>
            </div>
            {appsSub === 'wp' ? (
              <button type="button" className="btn btn-primary" onClick={() => { setWpTitle(domain.name); setWpEmail(`admin@${domain.name}`); setWpModal(true); }}>
                <Plus size={12} /> {t('eco.installWp')}
              </button>
            ) : (
              <button type="button" className="btn btn-primary" onClick={() => { setGitRepo(''); setGitBranch('main'); setGitBuild(''); setGitModal(true); }}>
                <Plus size={12} /> {t('eco.newGit')}
              </button>
            )}
          </div>

          {appsSub === 'wp' ? (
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
                      <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                        Bu domainde WordPress kurulu değil — tek tıkla kurup Staging klonlayabilirsin.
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
                            <button type="button" className="btn" onClick={() => setLogModal({ title: g.repo_url, text: g.last_log })}>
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
                      <td colSpan={4} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                        Henüz bağlı Git deposu yok.
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          )}
        </section>
        <DomainAppsAndProcesses
          domain={domain}
          onToast={onToast}
          onReloadDomains={async () => {
            onReloadDomains?.();
            await loadAll();
          }}
        />
        </div>
      )}

      {/* ================================================================= */}
      {/* 2. SUBDOMAINS & ALIASES TAB                                       */}
      {/* ================================================================= */}
      {tab === 'subdomains' && (
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
                <Globe size={15} color="var(--accent-primary)" />
                <span>{t('hub.subdomainsTitle')}</span>
              </h3>
              <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}>
                *.{domain.name} — her alt domain kendi kök dizinine, PHP/Proxy ayarına ve SSL sertifikasına sahiptir.
              </div>
            </div>
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                setSubPrefix('');
                setSubType('subdomain');
                setSubRuntime('php');
                setSubProxy('http://127.0.0.1:3000');
                setSubAutoDns(true);
                setSubAutoTunnel(Boolean(cfStatus?.connected));
                setSubModal(true);
              }}
            >
              <Plus size={12} /> {t('hub.addSubdomain')}
            </button>
          </div>

          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Alt Domain</th>
                  <th>Tür</th>
                  <th>Runtime</th>
                  <th>Kök Dizin</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {subdomains.map((sub) => (
                  <tr key={sub.id}>
                    <td>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                        <strong className="mono">{sub.name}</strong>
                        <a href={`https://${sub.name}`} target="_blank" rel="noreferrer" style={{ color: 'var(--text-muted)' }}>
                          <ExternalLink size={11} />
                        </a>
                      </div>
                    </td>
                    <td><span className="badge mono">{sub.type}</span></td>
                    <td><span className="badge badge-accent mono">{sub.runtime_type.toUpperCase()} {sub.runtime_version}</span></td>
                    <td className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{sub.document_root}</td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 6 }}>
                        {cfStatus?.connected && (
                          <button
                            type="button"
                            className="btn"
                            disabled={actionBusy !== null}
                            title="Cloudflare DNS CNAME + Aktif Tünel Ingress ekle"
                            onClick={() =>
                              void runAction(`pub-sub-${sub.id}`, async () => {
                                const res = await api<{ publish: { steps?: string[]; public_url?: string } }>(
                                  `/api/v1/domains/${sub.id}/publish-live`,
                                  { method: 'POST' },
                                );
                                const msg = res.publish?.steps?.length
                                  ? `${sub.name}: ${res.publish.steps.join(' · ')}`
                                  : `${sub.name} Cloudflare'de yayınlandı!`;
                                onToast(msg);
                                await loadAll();
                              })
                            }
                          >
                            {actionBusy === `pub-sub-${sub.id}` ? <Loader2 size={11} className="t-spin" /> : <Zap size={11} />}
                            <span>Yayınla</span>
                          </button>
                        )}
                        {onOpenDomain && (
                          <button type="button" className="btn" onClick={() => onOpenDomain(sub)}>
                            {t('domains.openHub')}
                          </button>
                        )}
                        <button
                          type="button"
                          className="btn btn-icon btn-danger-ghost"
                          onClick={() =>
                            setConfirmDel({
                              label: sub.name,
                              run: async () => {
                                await api(`/api/v1/domains/${sub.id}`, { method: 'DELETE' });
                                onToast(t('common.deletedOk'));
                                await loadAll();
                                await onReloadDomains?.();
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
                {subdomains.length === 0 && (
                  <tr>
                    <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 22 }}>
                      {t('hub.subdomainsEmpty', { domain: domain.name })}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* ================================================================= */}
      {/* 4. PHP & WEB TAB (Runtime/Web + Per-Domain php.ini + Redirects)   */}
      {/* ================================================================= */}
      {tab === 'web' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          {/* 1-Click Framework Presets (Laravel / WordPress / SPA) */}
          <section className="card" style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10, padding: '12px 16px' }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
              <Wand2 size={15} color="var(--accent-primary)" />
              <div>
                <div style={{ fontWeight: 600, fontSize: 13 }}>1-Tık Hazır Çerçeve Reçeteleri</div>
                <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>Docroot, PHP.ini, eklentiler ve güvenlik başlıklarını tek tıkla uygula.</div>
              </div>
            </div>
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              <button
                type="button"
                className="btn"
                disabled={actionBusy !== null}
                onClick={() =>
                  void runAction('preset-laravel', async () => {
                    await onPatchDomain({
                      runtime_type: 'php',
                      custom_root_subpath: 'public',
                      security_headers: true,
                      php_extensions: ['opcache', 'mbstring', 'zip', 'pdo_mysql', 'redis', 'curl', 'intl'],
                    });
                    const nextIni: DomainPHPSettings = {
                      ...phpIni, memory_limit: '512M', upload_max_filesize: '128M', post_max_size: '128M', max_execution_time: 120,
                    };
                    await api(`/api/v1/domains/${domain.id}/php-settings`, { method: 'PUT', body: JSON.stringify(nextIni) });
                    setPhpIni(nextIni);
                    onToast('Laravel / Symfony profili uygulandı (docroot: public, PHP 512M, .user.ini hazır).');
                    await onReloadDomains?.();
                  })
                }
              >
                {actionBusy === 'preset-laravel' ? <Loader2 size={11} className="t-spin" /> : <Rocket size={11} />}
                Laravel / Symfony
              </button>
              <button
                type="button"
                className="btn"
                disabled={actionBusy !== null}
                onClick={() =>
                  void runAction('preset-wp', async () => {
                    await onPatchDomain({
                      runtime_type: 'php',
                      custom_root_subpath: '',
                      security_headers: true,
                      php_extensions: ['opcache', 'mbstring', 'zip', 'gd', 'imagick', 'pdo_mysql', 'curl', 'intl'],
                    });
                    const nextIni: DomainPHPSettings = {
                      ...phpIni, memory_limit: '512M', upload_max_filesize: '128M', post_max_size: '128M', max_execution_time: 300, max_input_vars: 5000,
                    };
                    await api(`/api/v1/domains/${domain.id}/php-settings`, { method: 'PUT', body: JSON.stringify(nextIni) });
                    setPhpIni(nextIni);
                    onToast('WordPress optimize profili uygulandı (PHP 512M, 128M upload, 300s).');
                    await onReloadDomains?.();
                  })
                }
              >
                {actionBusy === 'preset-wp' ? <Loader2 size={11} className="t-spin" /> : <Zap size={11} />}
                WordPress Optimize
              </button>
              <button
                type="button"
                className="btn"
                disabled={actionBusy !== null}
                onClick={() =>
                  void runAction('preset-spa', async () => {
                    await onPatchDomain({ runtime_type: 'static', custom_root_subpath: '', security_headers: true });
                    onToast('Static / SPA (React/Vue) profili uygulandı.');
                    await onReloadDomains?.();
                  })
                }
              >
                Static / SPA
              </button>
            </div>
          </section>

          {renderWebSlot()}

          {/* Per-Domain PHP.ini (.user.ini) Editor */}
          {domain.runtime_type === 'php' && (
            <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div className="section-head" style={{ marginBottom: 0 }}>
                <div>
                  <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
                    <Sliders size={15} color="var(--accent-primary)" />
                    <span>{t('hub.phpIniTitle')}</span>
                  </h3>
                  <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}>
                    {t('hub.phpIniDesc')}
                  </div>
                </div>
                <button
                  type="button"
                  className="btn btn-primary"
                  disabled={actionBusy !== null}
                  onClick={() =>
                    void runAction('save-php-ini', async () => {
                      await api(`/api/v1/domains/${domain.id}/php-settings`, {
                        method: 'PUT',
                        body: JSON.stringify(phpIni),
                      });
                      onToast(t('hub.phpIniSaved'));
                      await onReloadDomains?.();
                    })
                  }
                >
                  {actionBusy === 'save-php-ini' ? <Loader2 size={12} className="t-spin" /> : <Save size={12} />}
                  {t('common.save')}
                </button>
              </div>

              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(190px, 1fr))', gap: 10 }}>
                <div className="field">
                  <FieldLabel label="memory_limit" />
                  <Select
                    mono
                    value={phpIni.memory_limit}
                    onChange={(v) => setPhpIni((p) => ({ ...p, memory_limit: v }))}
                    options={['128M', '256M', '512M', '1024M', '2048M'].map((v) => ({ value: v, label: v }))}
                  />
                </div>
                <div className="field">
                  <FieldLabel label="upload_max_filesize" />
                  <Select
                    mono
                    value={phpIni.upload_max_filesize}
                    onChange={(v) => setPhpIni((p) => ({ ...p, upload_max_filesize: v }))}
                    options={['16M', '32M', '64M', '128M', '256M', '512M', '1G'].map((v) => ({ value: v, label: v }))}
                  />
                </div>
                <div className="field">
                  <FieldLabel label="post_max_size" />
                  <Select
                    mono
                    value={phpIni.post_max_size}
                    onChange={(v) => setPhpIni((p) => ({ ...p, post_max_size: v }))}
                    options={['16M', '32M', '64M', '128M', '256M', '512M', '1G'].map((v) => ({ value: v, label: v }))}
                  />
                </div>
                <label className="field">
                  <FieldLabel label="max_execution_time (s)" />
                  <input
                    className="input mono"
                    type="number"
                    min={10}
                    max={3600}
                    value={phpIni.max_execution_time}
                    onChange={(e) => setPhpIni((p) => ({ ...p, max_execution_time: Number(e.target.value) || 60 }))}
                  />
                </label>
                <label className="field">
                  <FieldLabel label="max_input_vars" />
                  <input
                    className="input mono"
                    type="number"
                    min={1000}
                    max={50000}
                    value={phpIni.max_input_vars}
                    onChange={(e) => setPhpIni((p) => ({ ...p, max_input_vars: Number(e.target.value) || 3000 }))}
                  />
                </label>
                <div className="field">
                  <FieldLabel label="date.timezone" />
                  <Select
                    mono
                    value={phpIni.timezone}
                    onChange={(v) => setPhpIni((p) => ({ ...p, timezone: v }))}
                    options={['Europe/Istanbul', 'UTC', 'Europe/London', 'Europe/Berlin', 'America/New_York'].map((v) => ({ value: v, label: v }))}
                  />
                </div>
              </div>

              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10 }}>
                <label className="check-box">
                  <input
                    type="checkbox"
                    checked={phpIni.display_errors}
                    onChange={(e) => setPhpIni((p) => ({ ...p, display_errors: e.target.checked }))}
                  />
                  <span className="mono">display_errors = {phpIni.display_errors ? 'On' : 'Off'}</span>
                </label>
                <span className="badge mono">.user.ini → {domain.document_root}</span>
              </div>
            </section>
          )}

          {/* URL Redirects (301/302) */}
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
                <ArrowRightLeft size={15} color="var(--accent-primary)" />
                <span>{t('hub.redirectsTitle')} ({redirects.length})</span>
              </h3>
              <button
                type="button"
                className="btn btn-primary"
                onClick={() => {
                  setRedirSource('/eski');
                  setRedirTarget('/yeni');
                  setRedirCode(301);
                  setRedirModal(true);
                }}
              >
                <Plus size={12} /> {t('hub.addRedirect')}
              </button>
            </div>
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Kaynak Yol</th>
                    <th>Hedef URL</th>
                    <th>Kod</th>
                    <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {redirects.map((rd) => (
                    <tr key={rd.id}>
                      <td className="mono"><strong>{rd.source_path}</strong></td>
                      <td className="mono">{rd.target_url}</td>
                      <td><span className="badge badge-accent mono">{rd.status_code}</span></td>
                      <td style={{ textAlign: 'right' }}>
                        <button
                          type="button"
                          className="btn btn-icon btn-danger-ghost"
                          onClick={() =>
                            setConfirmDel({
                              label: `${rd.source_path} → ${rd.target_url}`,
                              run: async () => {
                                await api(`/api/v1/domains/${domain.id}/redirects/${rd.id}`, { method: 'DELETE' });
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
                  {redirects.length === 0 && (
                    <tr>
                      <td colSpan={4} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 18 }}>
                        {t('hub.redirectEmpty')}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </section>

          <DomainSecurityAndLogs domain={domain} onPatchDomain={onPatchDomain} onToast={onToast} />
        </div>
      )}

      {/* ================================================================= */}
      {/* 5. DEDICATED EMAIL TAB                                            */}
      {/* ================================================================= */}
      {tab === 'mail' && (
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
              <Mail size={15} color="var(--accent-primary)" />
              <span>{t('hub.tabMail')} ({mailboxes.length}) — @{domain.name}</span>
            </h3>
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
              {webmailURL && (
                <a href={webmailURL} target="_blank" rel="noreferrer" className="btn" style={{ textDecoration: 'none' }}>
                  Webmail <ExternalLink size={11} />
                </a>
              )}
              <button type="button" className="btn" onClick={() => setTestMailOpen(true)}>
                <Play size={11} /> Test Mail Gönder
              </button>
              <button type="button" className="btn btn-primary" onClick={() => { setMbLocal('info'); setMbPass(''); setMbQuota(1024); setMbForward(''); setMbModal(true); }}>
                <Plus size={12} /> {t('modules.addMailbox')}
              </button>
            </div>
          </div>

          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              flexWrap: 'wrap',
              gap: 10,
              padding: '8px 12px',
              borderRadius: 8,
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
              fontSize: 12,
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
              <button type="button" className="copy-chip mono" onClick={() => copy('mailhost', `mail.${domain.name}`)}>
                <span>mail.{domain.name}</span>
                <Copy size={10} />
              </button>
              <span className="mono" style={{ color: 'var(--text-muted)' }}>IMAP 993 · SMTP 587/465</span>
            </div>
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', alignItems: 'center' }}>
              <span className={`badge mono ${hasSPF ? 'badge-ok' : 'badge-spark'}`}>SPF</span>
              <span className={`badge mono ${hasDKIM ? 'badge-ok' : 'badge-spark'}`}>DKIM</span>
              <span className={`badge mono ${hasDMARC ? 'badge-ok' : 'badge-spark'}`}>DMARC</span>
              {(!hasSPF || !hasDKIM || !hasDMARC) && (
                <button
                  type="button"
                  className="btn"
                  style={{ padding: '3px 9px', fontSize: 11.5 }}
                  disabled={actionBusy !== null}
                  onClick={() =>
                    void runAction('mail-dns-setup', async () => {
                      const res = await api<{ cloudflare_synced?: number }>(
                        `/api/v1/domains/${domain.id}/dns/apply-template`,
                        { method: 'POST' },
                      );
                      onToast(
                        res.cloudflare_synced
                          ? `MX/SPF/DKIM/DMARC eklendi ve Cloudflare'e (${res.cloudflare_synced} kayıt) senkronlandı!`
                          : 'MX/SPF/DKIM/DMARC DNS şablonu eklendi.',
                      );
                      await loadAll();
                    })
                  }
                >
                  {actionBusy === 'mail-dns-setup' ? <Loader2 size={11} className="t-spin" /> : <Wand2 size={11} />}
                  <span>1-Tık Mail DNS Kur</span>
                </button>
              )}
            </div>
          </div>

          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>E-Posta</th>
                  <th>Kota</th>
                  <th>Saatlik Limit</th>
                  <th>Yönlendirme</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {mailboxes.map((mb) => (
                  <tr key={mb.id}>
                    <td className="mono"><strong>{mb.address}</strong></td>
                    <td className="mono tabular">{mb.used_mb} / {mb.quota_mb} MB</td>
                    <td className="mono tabular">{mb.hourly_limit || 100}/saat</td>
                    <td className="mono" style={{ color: 'var(--text-muted)' }}>{mb.forward_to || '—'}</td>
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
                    <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                      Henüz e-posta kutusu yok (örn. info@{domain.name}).
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {/* ================================================================= */}
      {/* 6. DEDICATED DATABASES TAB                                        */}
      {/* ================================================================= */}
      {tab === 'databases' && (
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
              <Database size={15} color="var(--accent-primary)" />
              <span>{t('hub.tabDb')} ({databases.length})</span>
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
                  <th>Uzak Erişim</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {databases.map((d) => (
                  <tr key={d.id}>
                    <td><span className="badge badge-accent mono">{d.engine}</span></td>
                    <td className="mono"><strong>{d.db_name}</strong></td>
                    <td className="mono">{d.db_user}</td>
                    <td className="mono">
                      <button type="button" className="copy-chip mono" onClick={() => copy(`db-${d.id}`, `${d.host}:${d.port}/${d.db_name}`)}>
                        <span>{d.host}:{d.port}</span>
                        <Copy size={10} />
                      </button>
                    </td>
                    <td><span className={`badge ${d.remote_access ? 'badge-ok' : ''}`}>{d.remote_access ? 'Açık' : 'Lokal'}</span></td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 5 }}>
                        <button type="button" className="btn" onClick={() => setSqlDb(d)} title="Dahili SQL Gezgini">
                          <Terminal size={11} /> SQL Gezgini
                        </button>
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
                      </div>
                    </td>
                  </tr>
                ))}
                {databases.length === 0 && (
                  <tr>
                    <td colSpan={6} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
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
      {/* 9. BACKUPS, CRON & PLUGINS TAB                                    */}
      {/* ================================================================= */}
      {tab === 'backups' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', flexWrap: 'wrap', gap: 8 }}>
            <div className="tabs">
              <button type="button" className={`tab-btn ${bkSub === 'backups' ? 'active' : ''}`} onClick={() => setBkSub('backups')}>
                {t('hub.subBackups')} ({backups.length})
              </button>
              <button type="button" className={`tab-btn ${bkSub === 'crons' ? 'active' : ''}`} onClick={() => setBkSub('crons')}>
                Cron ({crons.length})
              </button>
              {pluginSlotsCount > 0 && (
                <button type="button" className={`tab-btn ${bkSub === 'plugins' ? 'active' : ''}`} onClick={() => setBkSub('plugins')}>
                  {t('nav.plugins')} ({pluginSlotsCount})
                </button>
              )}
            </div>
            {bkSub === 'backups' && (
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
            )}
            {bkSub === 'crons' && (
              <button
                type="button"
                className="btn btn-primary"
                onClick={() => {
                  setCronName(`${domain.name} task`);
                  setCronSched('0 * * * *');
                  setCronCmd(`php ${domain.document_root}/artisan schedule:run`);
                  setCronModal(true);
                }}
              >
                <Plus size={12} /> {t('hub.addCron')}
              </button>
            )}
          </div>

          {bkSub === 'plugins' && renderPluginsSlot?.()}
          {bkSub === 'crons' && (
            <section className="card">
              <div className="table-wrap">
                <table className="table">
                  <thead>
                    <tr>
                      <th>Görev</th>
                      <th>Zamanlama</th>
                      <th>Komut</th>
                      <th>Durum</th>
                      <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {crons.map((c) => (
                      <tr key={c.id}>
                        <td><strong>{c.name}</strong></td>
                        <td className="mono">{c.schedule}</td>
                        <td className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{c.command}</td>
                        <td><span className={`badge ${c.enabled ? 'badge-ok' : ''}`}>{c.last_status || (c.enabled ? 'active' : 'paused')}</span></td>
                        <td style={{ textAlign: 'right' }}>
                          <div style={{ display: 'inline-flex', gap: 5 }}>
                            <button
                              type="button"
                              className="btn"
                              title="Şimdi Çalıştır"
                              onClick={() =>
                                void runAction(`cron-run-${c.id}`, async () => {
                                  await api(`/api/v1/crons/${c.id}/run`, { method: 'POST' });
                                  onToast('Cron görevi çalıştırıldı.');
                                  await loadAll();
                                })
                              }
                            >
                              <Play size={11} />
                            </button>
                            <button
                              type="button"
                              className="btn btn-icon btn-danger-ghost"
                              onClick={() =>
                                setConfirmDel({
                                  label: c.name,
                                  run: async () => {
                                    await api(`/api/v1/crons/${c.id}`, { method: 'DELETE' });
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
                    {crons.length === 0 && (
                      <tr>
                        <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                          {t('hub.cronEmpty')}
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </section>
          )}
          {bkSub === 'backups' && (
            <section className="card">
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
                          <div style={{ display: 'inline-flex', gap: 5 }}>
                            <button
                              type="button"
                              className="btn"
                              disabled={actionBusy !== null}
                              onClick={() =>
                                setConfirmDel({
                                  label: `${b.snapshot_id} yedeğini ${domain.name} üzerine GERİ YÜKLE (öncesinde otomatik güvenlik yedeği alınır)`,
                                  run: async () => {
                                    const res = await api<{ restore: { restored_files: number; pending_sql: string[] } }>(`/api/v1/backups/${b.id}/restore`, {
                                      method: 'POST',
                                      body: JSON.stringify({ domain_id: domain.id }),
                                    });
                                    onToast(`Yedek geri yüklendi (${res.restore.restored_files} dosya)!`);
                                    await loadAll();
                                  },
                                })
                              }
                            >
                              <RefreshCw size={11} /> Geri Yükle
                            </button>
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
                          </div>
                        </td>
                      </tr>
                    ))}
                    {backups.length === 0 && (
                      <tr>
                        <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                          Henüz yedek/snapshot alınmamış.
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </section>
          )}
          {bkSub === 'backups' && <BackupPoliciesCard domain={domain} onToast={onToast} />}
        </div>
      )}

      {/* Built-in SQL Explorer Modal */}
      <SQLExplorerModal db={sqlDb} onClose={() => setSqlDb(null)} onToast={onToast} />

      {/* Test Email Sender Modal */}
      <Modal
        open={testMailOpen}
        onClose={() => setTestMailOpen(false)}
        title={`Test E-Postası Gönder — @${domain.name}`}
        subtitle="SMTP Relay bağlıysa anlık gerçek teslimat yapar, bağlı değilse kuyruğa ekler."
        icon={<Mail size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setTestMailOpen(false)}>{t('common.cancel')}</button>
            <button
              type="button"
              className="btn btn-primary"
              disabled={!testMailTo.includes('@')}
              onClick={async () => {
                try {
                  const res = await api<{ status: string; detail: string }>('/api/v1/mail/send-test', {
                    method: 'POST',
                    body: JSON.stringify({ from: `noreply@${domain.name}`, to: testMailTo }),
                  });
                  onToast(res.detail || `Test maili: ${res.status}`);
                  setTestMailOpen(false);
                } catch (err) {
                  onToast(err instanceof Error ? err.message : 'Gönderim hatası');
                }
              }}
            >
              Gönder
            </button>
          </>
        }
      >
        <label className="field">
          <FieldLabel label="Alıcı E-Posta Adresi" />
          <input
            autoFocus
            type="email"
            className="input mono"
            placeholder="ornek@gmail.com"
            value={testMailTo}
            onChange={(e) => setTestMailTo(e.target.value)}
          />
        </label>
      </Modal>

      {/* ==================== MODALS ==================== */}

      {/* Add DNS Record */}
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
              <Select mono value={dnsType} onChange={setDnsType} options={['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'SRV', 'CAA'].map((v) => ({ value: v, label: v }))} />
            </div>
            <label className="field">
              <FieldLabel label="Name" />
              <input className="input mono" placeholder="@ veya www" value={dnsName} onChange={(e) => setDnsName(e.target.value)} required />
            </label>
          </div>
          <label className="field">
            <FieldLabel label="Value" />
            <input className="input mono" placeholder={serverIP} value={dnsVal} onChange={(e) => setDnsVal(e.target.value)} required />
          </label>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="TTL" />
              <input className="input mono" type="number" value={dnsTTL} onChange={(e) => setDnsTTL(Number(e.target.value))} />
            </label>
            <label className="field">
              <FieldLabel label="Priority" />
              <input className="input mono" type="number" value={dnsPrio} onChange={(e) => setDnsPrio(Number(e.target.value))} />
            </label>
          </div>
        </form>
      </Modal>

      {/* Edit DNS */}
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
                <Select mono value={editDns.record_type} onChange={(v) => setEditDns({ ...editDns, record_type: v })} options={['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'SRV', 'CAA'].map((v) => ({ value: v, label: v }))} />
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
          </form>
        )}
      </Modal>

      {/* Edit Tunnel */}
      <Modal
        open={Boolean(editTun)}
        onClose={() => setEditTun(null)}
        title={t('common.edit')}
        icon={<Pencil size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setEditTun(null)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-edit-tun" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        {editTun && (
          <form
            id="hub-edit-tun"
            className="form-stack"
            onSubmit={(e) => {
              e.preventDefault();
              void runAction('edit-tun', async () => {
                await api(`/api/v1/tunnels/${editTun.id}`, {
                  method: 'PATCH',
                  body: JSON.stringify({ name: editTun.name, public_hostname: editTun.public_hostname, local_target: editTun.local_target }),
                });
                setEditTun(null);
                onToast(t('common.updatedOk'));
                await loadAll();
              });
            }}
          >
            <label className="field">
              <FieldLabel label="Public Hostname" />
              <input className="input mono" value={editTun.public_hostname} onChange={(e) => setEditTun({ ...editTun, public_hostname: e.target.value })} required />
            </label>
            <label className="field">
              <FieldLabel label="Local Target" />
              <input className="input mono" value={editTun.local_target} onChange={(e) => setEditTun({ ...editTun, local_target: e.target.value })} required />
            </label>
          </form>
        )}
      </Modal>

      {/* BIND Export */}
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

      {/* Add Mailbox */}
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

      {/* Add Database */}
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
                body: JSON.stringify({ domain_id: domain.id, engine: dbEngine, db_name: dbName, db_user: dbUser, password: dbPass, remote_access: dbRemote }),
              });
              setDbModal(false);
              onToast(t('modules.dbCreated'));
              await loadAll();
            });
          }}
        >
          <div className="field">
            <FieldLabel label="Motor" />
            <Select
              value={dbEngine}
              onChange={(v) => setDbEngine(v as 'mariadb' | 'postgresql' | 'valkey')}
              options={[
                { value: 'mariadb', label: 'MariaDB / MySQL', description: 'WordPress, Laravel, PHP' },
                { value: 'postgresql', label: 'PostgreSQL', description: 'Modern SQL / JSONB' },
                { value: 'valkey', label: 'Valkey (Redis)', description: 'Cache / Queue' },
              ]}
            />
          </div>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Veritabanı Adı" />
              <input className="input mono" value={dbName} onChange={(e) => setDbName(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Kullanıcı" />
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

      {/* 1-Click Tunnel */}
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
            <FieldLabel label="Local Target" />
            <input className="input mono" value={tunTarget} onChange={(e) => setTunTarget(e.target.value)} required />
          </label>
        </form>
      </Modal>

      {/* Install WordPress */}
      <Modal
        open={wpModal}
        onClose={() => setWpModal(false)}
        title={`${t('eco.installWp')} — ${domain.name}`}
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

      {/* Connect Git */}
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
            <FieldLabel label="Repository URL" />
            <input className="input mono" placeholder="https://github.com/org/repo.git" value={gitRepo} onChange={(e) => setGitRepo(e.target.value)} required />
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

      {/* Add SFTP */}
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
            <FieldLabel label="Read-Only" />
            <ToggleSwitch checked={sftpReadOnly} onChange={setSftpReadOnly} />
          </div>
        </form>
      </Modal>

      {/* Live Log Viewer */}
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
        <pre className="log-box mono" style={{ margin: 0, maxHeight: 360 }}>{logModal?.text}</pre>
      </Modal>

      {/* Add Subdomain / Alias */}
      <Modal
        open={subModal}
        onClose={() => setSubModal(false)}
        title={`${t('hub.addSubdomain')} — ${domain.name}`}
        icon={<Globe size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setSubModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-sub-form" className="btn btn-primary">{t('hub.addSubdomain')}</button>
          </>
        }
      >
        <form
          id="hub-sub-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void runAction('add-sub', async () => {
              const res = await api<{
                cloudflare_dns_synced?: boolean;
                cloudflare_tunnel?: boolean;
                publish?: { steps?: string[] };
              }>(`/api/v1/domains/${domain.id}/subdomains`, {
                method: 'POST',
                body: JSON.stringify({
                  prefix: subPrefix,
                  type: subType,
                  runtime_type: subRuntime,
                  proxy_target: subProxy,
                  auto_dns: subAutoDns,
                  auto_cloudflare_tunnel: subAutoTunnel,
                }),
              });
              setSubModal(false);
              if (res.publish?.steps && res.publish.steps.length > 0) {
                onToast(`${t('hub.subCreated')} ${res.publish.steps.join(' · ')}`);
              } else {
                onToast(t('hub.subCreated'));
              }
              await loadAll();
              await onReloadDomains?.();
            });
          }}
        >
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label={subType === 'subdomain' ? `${t('hub.subPrefix')} (.${domain.name})` : 'Alias Domain'} />
              <input
                className="input mono"
                placeholder={subType === 'subdomain' ? 'blog veya api' : 'alias-site.com'}
                value={subPrefix}
                onChange={(e) => setSubPrefix(e.target.value)}
                required
              />
            </label>
            <div className="field">
              <FieldLabel label="Tür" />
              <Select
                value={subType}
                onChange={(v) => setSubType(v as 'subdomain' | 'alias')}
                options={[
                  { value: 'subdomain', label: `Subdomain (*.${domain.name})` },
                  { value: 'alias', label: 'Alias / Parked Domain' },
                ]}
              />
            </div>
          </div>
          <div className="form-grid-2">
            <div className="field">
              <FieldLabel label="Runtime" />
              <Select
                value={subRuntime}
                onChange={(v) => setSubRuntime(v as typeof subRuntime)}
                options={[
                  { value: 'php', label: 'PHP' },
                  { value: 'static', label: 'Static HTML/SPA' },
                  { value: 'node', label: 'Node.js (Proxy)' },
                  { value: 'python', label: 'Python (Proxy)' },
                  { value: 'proxy', label: 'Reverse Proxy' },
                ]}
              />
            </div>
            {(subRuntime === 'proxy' || subRuntime === 'node' || subRuntime === 'python') && (
              <label className="field">
                <FieldLabel label="Proxy Hedefi" />
                <input className="input mono" value={subProxy} onChange={(e) => setSubProxy(e.target.value)} />
              </label>
            )}
          </div>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <FieldLabel label={t('hub.subAutoDns')} />
              <ToggleSwitch checked={subAutoDns} onChange={setSubAutoDns} />
            </div>
            {cfStatus?.connected && (
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
                <FieldLabel label={t('hub.subAutoTunnel')} />
                <ToggleSwitch checked={subAutoTunnel} onChange={setSubAutoTunnel} />
              </div>
            )}
          </div>
        </form>
      </Modal>

      {/* Add URL Redirect */}
      <Modal
        open={redirModal}
        onClose={() => setRedirModal(false)}
        title={`${t('hub.addRedirect')} — ${domain.name}`}
        icon={<ArrowRightLeft size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setRedirModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-redir-form" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        <form
          id="hub-redir-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void runAction('add-redir', async () => {
              await api(`/api/v1/domains/${domain.id}/redirects`, {
                method: 'POST',
                body: JSON.stringify({ source_path: redirSource, target_url: redirTarget, status_code: redirCode }),
              });
              setRedirModal(false);
              onToast(t('hub.redirectAdded'));
              await loadAll();
            });
          }}
        >
          <label className="field">
            <FieldLabel label="Kaynak Yol (örn. /eski veya /*)" />
            <input className="input mono" value={redirSource} onChange={(e) => setRedirSource(e.target.value)} required />
          </label>
          <label className="field">
            <FieldLabel label="Hedef URL (örn. /yeni veya https://...)" />
            <input className="input mono" value={redirTarget} onChange={(e) => setRedirTarget(e.target.value)} required />
          </label>
          <div className="field">
            <FieldLabel label="HTTP Durum Kodu" />
            <Select
              mono
              value={String(redirCode)}
              onChange={(v) => setRedirCode(Number(v))}
              options={[
                { value: '301', label: '301 — Kalıcı Yönlendirme (SEO)' },
                { value: '302', label: '302 — Geçici Yönlendirme' },
                { value: '307', label: '307 — Geçici (Method Korur)' },
                { value: '308', label: '308 — Kalıcı (Method Korur)' },
              ]}
            />
          </div>
        </form>
      </Modal>

      {/* Add Domain Cron Job */}
      <Modal
        open={cronModal}
        onClose={() => setCronModal(false)}
        title={`${t('hub.addCron')} — ${domain.name}`}
        icon={<Clock size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setCronModal(false)}>{t('common.cancel')}</button>
            <button type="submit" form="hub-cron-form" className="btn btn-primary">{t('common.save')}</button>
          </>
        }
      >
        <form
          id="hub-cron-form"
          className="form-stack"
          onSubmit={(e) => {
            e.preventDefault();
            void runAction('add-cron', async () => {
              await api('/api/v1/crons', {
                method: 'POST',
                body: JSON.stringify({ domain_id: domain.id, name: cronName, schedule: cronSched, command: cronCmd }),
              });
              setCronModal(false);
              onToast('Cron görevi eklendi.');
              await loadAll();
            });
          }}
        >
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Görev Adı" />
              <input className="input" value={cronName} onChange={(e) => setCronName(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Cron İfadesi (5 alan)" />
              <input className="input mono" placeholder="*/5 * * * *" value={cronSched} onChange={(e) => setCronSched(e.target.value)} required />
            </label>
          </div>
          <label className="field">
            <FieldLabel label="Komut" />
            <input className="input mono" value={cronCmd} onChange={(e) => setCronCmd(e.target.value)} required />
          </label>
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
