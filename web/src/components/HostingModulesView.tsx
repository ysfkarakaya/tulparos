import { DriveSettings } from './DriveSettings';
import { RestoreBackup } from './RestoreBackup';
import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive,
  CheckCircle2,
  Clock,
  Cloud,
  Code2,
  Database,
  Loader2,
  Mail,
  Network,
  Pencil,
  Play,
  Plus,
  Shield,
  ShieldAlert,
  Trash2,
  Wand2,
} from 'lucide-react';
import type { DomainItem, User } from '../types';
import { FieldLabel, InfoTip, Modal, PasswordInput, Select, ToggleSwitch } from './UI';

export type HostingModulePage = 'dns' | 'mail' | 'databases' | 'backups' | 'firewall';

interface DNSRecord {
  id: string;
  record_type: string;
  name: string;
  value: string;
  ttl: number;
  priority: number;
}

interface Mailbox {
  id: string;
  address: string;
  quota_mb: number;
  used_mb: number;
  forward_to: string;
  hourly_limit: number;
  status: string;
}

interface MailHealth {
  domain: string;
  dkim_selector: string;
  mx_ok: boolean;
  spf_ok: boolean;
  dkim_ok: boolean;
  dmarc_ok: boolean;
  port25_listening: boolean;
  smtp_relay_active: boolean;
  queue_pending: number | null;
  rbl_status: string;
}

interface HostedDB {
  id: string;
  engine: string;
  db_name: string;
  db_user: string;
  remote_access: boolean;
  size_mb: number;
}

interface SFTPAcc {
  id: string;
  username: string;
  home_dir: string;
  quota_mb: number;
  read_only: boolean;
}

interface BackupRec {
  domain_id?: string;
  id: string;
  domain_name: string;
  engine: string;
  target: string;
  scope: string;
  size_mb: number;
  snapshot_id: string;
  created_at: string;
}

interface FWRule {
  name: string;
  port: number;
  protocol: string;
  action: string;
  enabled: boolean;
}

interface CronRec {
  id: string;
  name: string;
  schedule: string;
  command: string;
  last_run_at?: string;
  last_exit_code: number;
  last_duration_ms: number;
  last_output: string;
}

interface Props {
  page: HostingModulePage;
  currentUser: User;
  onToast: (msg: string) => void;
  onGoDomains?: () => void;
  onOpenDomainHub?: (domainName: string, tab?: string) => void;
  routeTab?: string;
  onTabChange?: (tab?: string) => void;
}

export function HostingModulesView({ page, currentUser, onToast, onGoDomains, onOpenDomainHub, routeTab, onTabChange }: Props) {
  const { t } = useTranslation();
  const [domains, setDomains] = useState<DomainItem[]>([]);
  const [domainId, setDomainId] = useState('');

  // DNS
  const [dnsRecords, setDnsRecords] = useState<DNSRecord[]>([]);
  const [cfConnected, setCfConnected] = useState(false);
  const [cfSyncBusy, setCfSyncBusy] = useState<'push' | 'pull' | null>(null);
  const [ddns, setDdns] = useState<{ enabled: boolean; provider: string; last_ip: string; last_checked: string; updated_count: number } | null>(null);
  const [editDns, setEditDns] = useState<DNSRecord | null>(null);
  const [bindModal, setBindModal] = useState<string | null>(null);
  const [dnsType, setDnsType] = useState('A');
  const [dnsName, setDnsName] = useState('');
  const [dnsVal, setDnsVal] = useState('');
  const [dnsPrio, setDnsPrio] = useState(10);

  // Mail
  const [mailTab, setMailTab] = useState<'mailboxes' | 'queue'>('mailboxes');
  const [mailQueue, setMailQueue] = useState<Array<{ id: string; sender: string; recipient: string; subject: string; status: string; attempts: number; created_at: string }>>([]);
  const [mailboxes, setMailboxes] = useState<Mailbox[]>([]);
  const [editMb, setEditMb] = useState<(Mailbox & { password: string }) | null>(null);
  const [dkim, setDkim] = useState({ id: '', state: '' });
  async function checkDKIM() {
    const id = domainId;
    setDkim({ id, state: 'checking' });
    try {
      const res = await fetch(`/api/v1/domains/${id}/mail/check-dkim`, { method: 'POST' });
      if (!res.ok) throw new Error();
      setDkim({ id, state: (await res.json()).state });
    } catch {
      setDkim({ id, state: 'unavailable' });
    }
  }
  const [mailHealth, setMailHealth] = useState<MailHealth | null>(null);
  const [mbPrefix, setMbPrefix] = useState('');
  const [mbPass, setMbPass] = useState('');
  const [mbQuota, setMbQuota] = useState(1024);
  const [mbHourly, setMbHourly] = useState(100);
  const [mbForward, setMbForward] = useState('');
  const [relayOpen, setRelayOpen] = useState(false);
  const [relay, setRelay] = useState({ enabled: false, host: '', port: 587, username: '', password: '' });

  // Databases
  const [dbs, setDbs] = useState<HostedDB[]>([]);
  const [editDb, setEditDb] = useState<(HostedDB & { password: string }) | null>(null);
  const [dbEngine, setDbEngine] = useState<'mariadb' | 'postgresql' | 'valkey'>('mariadb');
  const [dbName, setDbName] = useState('');
  const [dbUser, setDbUser] = useState('');
  const [dbPass, setDbPass] = useState('');

  // Backups & SFTP
  const [driveActive, setDriveActive] = useState(false);
  const [driveOpen, setDriveOpen] = useState(false);
  useEffect(() => {
    if (page !== 'backups' || currentUser.role !== 'admin') return;
    const controller = new AbortController();
    void fetch('/api/v1/plugins', { signal: controller.signal })
      .then(r => r.ok ? r.json() : null)
      .then(data => setDriveActive(!!data?.plugins?.some((p: {id: string; status: string}) =>
        p.id === 'tulpar-google-drive' && p.status === 'active')))
      .catch(() => setDriveActive(false));
    return () => controller.abort();
  }, [page, currentUser.role]);
  const [bkTab, setBkTab] = useState<'backups' | 'sftp'>(() => (routeTab === 'sftp' ? 'sftp' : 'backups'));
  const [backups, setBackups] = useState<BackupRec[]>([]);
  const [bkTarget, setBkTarget] = useState<'local' | 's3' | 'r2' | 'sftp'>('local');
  const [bkScope, setBkScope] = useState<'full' | 'snapshot' | 'files' | 'database'>('snapshot');
  const [sftps, setSftps] = useState<SFTPAcc[]>([]);
  const [editSftp, setEditSftp] = useState<(SFTPAcc & { password: string }) | null>(null);
  const [sftpUser, setSftpUser] = useState('');
  const [sftpPass, setSftpPass] = useState('');

  // Firewall & Cron
  const [fwTab, setFwTab] = useState<'firewall' | 'cron'>(() => (routeTab === 'cron' ? 'cron' : 'firewall'));

  useEffect(() => {
    if (page === 'backups') setBkTab(routeTab === 'sftp' ? 'sftp' : 'backups');
    if (page === 'firewall') setFwTab(routeTab === 'cron' ? 'cron' : 'firewall');
  }, [page, routeTab]);
  const [fwRules, setFwRules] = useState<FWRule[]>([]);
  const [fwName, setFwName] = useState('');
  const [fwPort, setFwPort] = useState(8080);
  const [fwProto, setFwProto] = useState<'tcp' | 'udp'>('tcp');
  const [crons, setCrons] = useState<CronRec[]>([]);
  const [editCron, setEditCron] = useState<(CronRec & { enabled?: boolean }) | null>(null);
  const [cronName, setCronName] = useState('');
  const [cronSched, setCronSched] = useState('*/15 * * * *');
  const [cronCmd, setCronCmd] = useState('');

  const loadDomains = useCallback(async () => {
    const res = await fetch('/api/v1/domains');
    if (res.ok) {
      const list = ((await res.json()) as { domains: DomainItem[] }).domains || [];
      setDomains(list);
      if (list.length > 0 && !domainId) setDomainId(list[0].id);
    }
  }, [domainId]);

  const loadModuleData = useCallback(async () => {
    if (page === 'dns' && domainId) {
      const [r, dRes, cfRes] = await Promise.all([
        fetch(`/api/v1/domains/${domainId}/dns`),
        fetch('/api/v1/dns/ddns'),
        fetch('/api/v1/cloudflare/status'),
      ]);
      if (r.ok) setDnsRecords(((await r.json()) as { records: DNSRecord[] }).records || []);
      if (dRes.ok) setDdns(((await dRes.json()) as { ddns: typeof ddns }).ddns || null);
      if (cfRes.ok) setCfConnected(Boolean(((await cfRes.json()) as { cloudflare?: { connected?: boolean } }).cloudflare?.connected));
    } else if (page === 'mail' && domainId) {
      const reqs: [Promise<Response>, Promise<Response>, Promise<Response>, Promise<Response | null>] = [
        fetch(`/api/v1/domains/${domainId}/mailboxes`),
        fetch(`/api/v1/domains/${domainId}/mail/health`),
        fetch('/api/v1/mail/relay'),
        currentUser.role === 'admin' ? fetch(`/api/v1/mail/queue?domain_id=${domainId}`) : Promise.resolve(null),
      ];
      const [mRes, hRes, rRes, qRes] = await Promise.all(reqs);
      if (mRes.ok) setMailboxes(((await mRes.json()) as { mailboxes: Mailbox[] }).mailboxes || []);
      if (hRes.ok) setMailHealth((await hRes.json()) as MailHealth);
      if (rRes.ok) {
        const rd = (await rRes.json()) as { enabled: boolean; host: string; port: number; username: string };
        setRelay({ ...rd, password: '' });
      }
      if (qRes && qRes.ok) setMailQueue(((await qRes.json()) as { queue: typeof mailQueue }).queue || []);
    } else if (page === 'databases') {
      const r = await fetch('/api/v1/databases');
      if (r.ok) setDbs(((await r.json()) as { databases: HostedDB[] }).databases || []);
    } else if (page === 'backups') {
      const [bRes, sRes] = await Promise.all([fetch('/api/v1/backups'), fetch('/api/v1/sftp')]);
      if (bRes.ok) setBackups(((await bRes.json()) as { backups: BackupRec[] }).backups || []);
      if (sRes.ok) setSftps(((await sRes.json()) as { accounts: SFTPAcc[] }).accounts || []);
    } else if (page === 'firewall') {
      if (currentUser.role !== 'admin') {
        setFwRules([]);
        setCrons([]);
        return;
      }
      const [fRes, cRes] = await Promise.all([fetch('/api/v1/firewall'), fetch('/api/v1/crons')]);
      if (fRes.ok) setFwRules(((await fRes.json()) as { rules: FWRule[] }).rules || []);
      if (cRes.ok) setCrons(((await cRes.json()) as { crons: CronRec[] }).crons || []);
    }
  }, [page, domainId, currentUser.role]);

  useEffect(() => {
    void loadDomains();
  }, [loadDomains]);

  useEffect(() => {
    void loadModuleData();
  }, [loadModuleData]);

  const needDomainBanner = (page === 'dns' || page === 'mail') && domains.length === 0;
  if (needDomainBanner) {
    return (
      <section className="card" style={{ textAlign: 'center', padding: 32 }}>
        <Network size={22} color="var(--text-muted)" />
        <div style={{ marginTop: 8, fontWeight: 500 }}>{t('modules.needDomain')}</div>
        <button type="button" className="btn btn-primary" style={{ marginTop: 12 }} onClick={onGoDomains}>
          {t('domains.newDomain')}
        </button>
      </section>
    );
  }

  // --- DNS VIEW ---
  if (page === 'dns') {
    const addRecord = async (e: React.FormEvent) => {
      e.preventDefault();
      const res = await fetch(`/api/v1/domains/${domainId}/dns`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ record_type: dnsType, name: dnsName, value: dnsVal, ttl: 3600, priority: dnsPrio }),
      });
      if (res.ok) {
        setDnsName('');
        setDnsVal('');
        onToast(t('modules.dnsAdded'));
        void loadModuleData();
      } else {
        onToast(((await res.json()) as { error?: string }).error || 'Error');
      }
    };

    const applyTemplate = async () => {
      const res = await fetch(`/api/v1/domains/${domainId}/dns/apply-template`, { method: 'POST' });
      if (res.ok) {
        onToast(t('modules.dnsTemplateOk'));
        void loadModuleData();
      }
    };

    const openBind = async () => {
      const res = await fetch(`/api/v1/domains/${domainId}/dns/bind`);
      if (res.ok) setBindModal(((await res.json()) as { zone: string }).zone);
    };

    return (
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div>
            <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <span>{t('modules.dnsTitle')}</span>
              <InfoTip text={t('tips.dnsTemplate')} />
            </h2>
            <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>CoreDNS / Technitium / libdns · RFC 1035</div>
          </div>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
            <Select
              mono
              size="sm"
              width={210}
              value={domainId}
              onChange={setDomainId}
              options={domains.map((d) => ({ value: d.id, label: d.name }))}
            />
            <button type="button" className="btn btn-primary" onClick={() => void applyTemplate()}>
              <Wand2 size={13} /> {t('modules.applyTemplate')}
            </button>
            {cfConnected && (
              <>
                <button
                  type="button"
                  className="btn"
                  disabled={cfSyncBusy !== null}
                  onClick={async () => {
                    setCfSyncBusy('push');
                    try {
                      const res = await fetch(`/api/v1/cloudflare/domains/${domainId}/sync-dns`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
                      const data = (await res.json()) as { pushed?: number; error?: string };
                      onToast(res.ok ? `Cloudflare: ${data.pushed ?? 0} kayıt senkronlandı` : data.error || 'Error');
                    } finally {
                      setCfSyncBusy(null);
                    }
                  }}
                >
                  {cfSyncBusy === 'push' ? <Loader2 size={13} className="t-spin" color="#f59e0b" /> : <Cloud size={13} color="#f59e0b" />}
                  {cfSyncBusy === 'push' ? t('common.processing') : t('cf.pushDns')}
                </button>
                <button
                  type="button"
                  className="btn"
                  disabled={cfSyncBusy !== null}
                  onClick={async () => {
                    setCfSyncBusy('pull');
                    try {
                      const res = await fetch(`/api/v1/cloudflare/domains/${domainId}/pull-dns`, { method: 'POST' });
                      const data = (await res.json()) as { imported?: number; error?: string };
                      onToast(res.ok ? `Cloudflare: ${data.imported ?? 0} kayıt içe aktarıldı` : data.error || 'Error');
                      if (res.ok) void loadModuleData();
                    } finally {
                      setCfSyncBusy(null);
                    }
                  }}
                >
                  {cfSyncBusy === 'pull' ? <Loader2 size={13} className="t-spin" /> : <Cloud size={13} />}
                  {cfSyncBusy === 'pull' ? t('common.processing') : t('cf.pullDns')}
                </button>
              </>
            )}
            <button type="button" className="btn" onClick={() => void openBind()}>
              <Code2 size={13} /> BIND Export
            </button>
            {onOpenDomainHub && domains.find((d) => d.id === domainId) && (
              <button
                type="button"
                className="btn"
                onClick={() => {
                  const sel = domains.find((d) => d.id === domainId);
                  if (sel) onOpenDomainHub(sel.name, 'dns');
                }}
              >
                Domain Hub →
              </button>
            )}
          </div>
        </div>

        {/* DDNS Watcher Bar (plan.md §11.3) */}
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
            background: 'var(--bg-canvas)',
            fontSize: 12,
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <strong>DDNS Watcher</strong>
            <span className="mono" style={{ color: 'var(--text-muted)' }}>
              IP: {ddns?.last_ip || 'auto'} · updates: {ddns?.updated_count ?? 0}
            </span>
          </div>
          <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            {currentUser.role === 'admin' && (
              <ToggleSwitch
                checked={Boolean(ddns?.enabled)}
                ariaLabel="DDNS Watcher"
                onChange={async (next) => {
                  await fetch('/api/v1/dns/ddns', {
                    method: 'PUT',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({ enabled: next, provider: ddns?.provider || 'local', interval_sec: 300 }),
                  });
                  onToast(t('common.updatedOk'));
                  void loadModuleData();
                }}
              />
            )}
            <button
              type="button"
              className="btn"
              onClick={async () => {
                const res = await fetch('/api/v1/dns/ddns/sync', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
                if (res.ok) {
                  const data = (await res.json()) as { changed: number };
                  onToast(`DDNS IP synced (${data.changed} record(s))`);
                  void loadModuleData();
                }
              }}
            >
              Sync IP
            </button>
          </div>
        </div>

        <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }} onSubmit={addRecord}>
          <Select
            mono
            size="sm"
            width={108}
            value={dnsType}
            onChange={setDnsType}
            options={['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'SRV', 'CAA', 'NS'].map((rt) => ({ value: rt, label: rt }))}
          />
          <input className="input mono" style={{ width: 150 }} placeholder="@ / www / mail" value={dnsName} onChange={(e) => setDnsName(e.target.value)} required />
          <input className="input mono" style={{ flex: 1, minWidth: 200 }} placeholder="Value (IP, hostname, SPF...)" value={dnsVal} onChange={(e) => setDnsVal(e.target.value)} required />
          {dnsType === 'MX' && (
            <input className="input mono" style={{ width: 76 }} type="number" value={dnsPrio} onChange={(e) => setDnsPrio(Number(e.target.value))} />
          )}
          <button type="submit" className="btn btn-primary"><Plus size={13} /> Add</button>
        </form>

        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr><th>Type</th><th>Name</th><th>Value</th><th>TTL</th><th style={{ textAlign: 'right' }}>{t('services.actions')}</th></tr>
            </thead>
            <tbody>
              {dnsRecords.map((r) => (
                <tr key={r.id}>
                  <td><span className="badge badge-accent mono">{r.record_type}</span></td>
                  <td className="mono">{r.name}</td>
                  <td className="mono" style={{ fontSize: 12, wordBreak: 'break-all' }}>{r.priority ? `${r.priority} ` : ''}{r.value}</td>
                  <td className="mono tabular">{r.ttl}s</td>
                  <td style={{ textAlign: 'right' }}>
                    <div style={{ display: 'inline-flex', gap: 5 }}>
                      <button type="button" className="btn" onClick={() => setEditDns({ ...r })} title={t('common.edit')}>
                        <Pencil size={12} />
                      </button>
                      <button type="button" className="btn btn-icon btn-danger-ghost" onClick={async () => { await fetch(`/api/v1/dns/${r.id}`, { method: 'DELETE' }); onToast(t('common.deletedOk')); void loadModuleData(); }} title={t('common.delete')}>
                        <Trash2 size={12} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <Modal
          open={Boolean(editDns)}
          onClose={() => setEditDns(null)}
          title={editDns ? `${t('common.edit')} DNS: ${editDns.name}` : ''}
          icon={<Network size={16} />}
          footer={
            <>
              <button type="button" className="btn" onClick={() => setEditDns(null)}>{t('common.cancel')}</button>
              <button type="submit" form="edit-dns-form" className="btn btn-primary">{t('common.save')}</button>
            </>
          }
        >
          {editDns && (
            <form
              id="edit-dns-form"
              className="form-stack"
              onSubmit={async (e) => {
                e.preventDefault();
                const res = await fetch(`/api/v1/dns/${editDns.id}`, {
                  method: 'PATCH',
                  headers: { 'Content-Type': 'application/json' },
                  body: JSON.stringify(editDns),
                });
                if (res.ok) {
                  setEditDns(null);
                  onToast(t('common.updatedOk'));
                  void loadModuleData();
                }
              }}
            >
              <div className="form-grid-2">
                <div className="field">
                  <FieldLabel label="Type" />
                  <Select
                    mono
                    value={editDns.record_type}
                    onChange={(v) => setEditDns({ ...editDns, record_type: v })}
                    options={['A', 'AAAA', 'CNAME', 'MX', 'TXT', 'SRV', 'CAA', 'NS'].map((rt) => ({ value: rt, label: rt }))}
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
              <div className="form-grid-2">
                <label className="field">
                  <FieldLabel label="TTL (seconds)" />
                  <input className="input mono" type="number" value={editDns.ttl} onChange={(e) => setEditDns({ ...editDns, ttl: Number(e.target.value) })} />
                </label>
                <label className="field">
                  <FieldLabel label="Priority (MX/SRV)" />
                  <input className="input mono" type="number" value={editDns.priority} onChange={(e) => setEditDns({ ...editDns, priority: Number(e.target.value) })} />
                </label>
              </div>
            </form>
          )}
        </Modal>

        <Modal
          open={Boolean(bindModal)}
          onClose={() => setBindModal(null)}
          title="BIND Zone File (RFC 1035)"
          icon={<Code2 size={16} />}
          size="lg"
          footer={
            <button type="button" className="btn" onClick={() => setBindModal(null)}>
              {t('common.close')}
            </button>
          }
        >
          <pre className="log-box mono" style={{ margin: 0, maxHeight: 380, overflow: 'auto' }}>{bindModal}</pre>
        </Modal>
      </section>
    );
  }

  // --- MAIL VIEW ---
  if (page === 'mail') {
    const activeDom = domains.find((d) => d.id === domainId);
    const createMb = async (e: React.FormEvent) => {
      e.preventDefault();
      const res = await fetch(`/api/v1/domains/${domainId}/mailboxes`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ local_part: mbPrefix, password: mbPass, quota_mb: mbQuota, hourly_limit: mbHourly, forward_to: mbForward }),
      });
      if (res.ok) {
        setMbPrefix('');
        setMbPass('');
        setMbForward('');
        onToast(t('modules.mailCreated'));
        void loadModuleData();
      } else {
        onToast(((await res.json()) as { error?: string }).error || 'Error');
      }
    };

    const saveRelay = async (e: React.FormEvent) => {
      e.preventDefault();
      const res = await fetch('/api/v1/mail/relay', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(relay),
      });
      if (res.ok) {
        setRelayOpen(false);
        onToast(t('modules.relaySaved'));
        void loadModuleData();
      }
    };

    return (
      <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <section className="card">
          <div className="section-head">
            <div>
              <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <span>{t('modules.mailTitle')}</span>
                <InfoTip text={t('tips.mailHealth')} />
              </h2>
              <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>Stalwart Mail · DKIM/SPF/DMARC · Outbound Rate Limit · SMTP Relay</div>
            </div>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
              <div className="tabs">
                <button type="button" className={`tab-btn ${mailTab === 'mailboxes' ? 'active' : ''}`} onClick={() => setMailTab('mailboxes')}>
                  {t('mailDns.boxes')} ({mailboxes.length})
                </button>
                <button type="button" className={`tab-btn ${mailTab === 'queue' ? 'active' : ''}`} onClick={() => setMailTab('queue')}>
                  {t('mailDns.queue')} ({mailQueue.length})
                </button>
              </div>
              <Select
                mono
                size="sm"
                width={210}
                value={domainId}
                onChange={setDomainId}
                options={domains.map((d) => ({ value: d.id, label: d.name }))}
              />
              {currentUser.role === 'admin' && (
                <button type="button" className="btn" onClick={() => setRelayOpen(true)}>
                  <Mail size={13} /> SMTP Relay
                </button>
              )}
              {onOpenDomainHub && activeDom && (
                <button type="button" className="btn" onClick={() => onOpenDomainHub(activeDom.name, 'mail')}>
                  Domain Hub →
                </button>
              )}
            </div>
          </div>

          {mailHealth && mailHealth.domain === activeDom?.name && (
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginBottom: 14 }}>
              {[
                { label: 'MX', ok: mailHealth.mx_ok },
                { label: 'SPF', ok: mailHealth.spf_ok },
                { label: t('mailDns.local'), ok: mailHealth.dkim_ok },
                { label: 'DMARC', ok: mailHealth.dmarc_ok },
                { label: 'SMTP Relay', ok: mailHealth.smtp_relay_active },

              ].map((c) => (
                <span key={c.label} className={`badge mono ${c.ok ? 'badge-ok' : 'badge-spark'}`}>
                  {c.ok ? <CheckCircle2 size={11} /> : <ShieldAlert size={11} />}
                  {c.label}
                </span>
              ))}
            </div>
          )}

          {mailHealth && mailHealth.domain === activeDom?.name && (
            <div style={{ display: 'flex', gap: 10, alignItems: 'center', flexWrap: 'wrap', marginBottom: 16 }}>
              <button className="btn" type="button" onClick={checkDKIM}
                disabled={!mailHealth.dkim_ok || dkim.state === 'checking'}>
                {t('mailDns.check')}
              </button>
              <div style={{ flex: '1 1 220px', fontSize: 12, overflowWrap: 'anywhere' }}>
                {mailHealth.dkim_selector && <div className="mono">{mailHealth.dkim_selector}.{mailHealth.domain}</div>}
                <div role="status">{t('mailDns.' + (dkim.id === domainId ? dkim.state : mailHealth.dkim_ok ? 'hint' : 'invalid'))}</div>
              </div>
            </div>
          )}
          {mailTab === 'queue' ? (
            <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
              <div style={{ display: 'flex', justifyContent: 'flex-end' }}>
                <button
                  type="button"
                  className="btn"
                  onClick={async () => {
                    await fetch('/api/v1/mail/queue', {
                      method: 'POST',
                      headers: { 'Content-Type': 'application/json' },
                      body: JSON.stringify({
                        domain_id: domainId,
                        sender: `noreply@${activeDom?.name || 'example.com'}`,
                        recipient: 'test@example.com',
                        subject: 'TulparOS SMTP Queue Health Check',
                      }),
                    });
                    void loadModuleData();
                  }}
                >
                  <Plus size={12} /> {t('mailDns.test')}
                </button>
              </div>
              <div className="table-wrap">
                <table className="table">
                  <thead>
                    <tr>
                      <th>{t('mailDns.from')}</th>
                      <th>{t('mailDns.subject')}</th>
                      <th>{t('mailDns.status')}</th>
                      <th>{t('mailDns.attempts')}</th>
                      <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                    </tr>
                  </thead>
                  <tbody>
                    {mailQueue.map((q) => (
                      <tr key={q.id}>
                        <td className="mono" style={{ fontSize: 12 }}>{q.sender} → {q.recipient}</td>
                        <td>{q.subject}</td>
                        <td><span className={`badge mono ${q.status === 'sent' ? 'badge-ok' : 'badge-spark'}`}>{q.status}</span></td>
                        <td className="mono tabular">{q.attempts}</td>
                        <td style={{ textAlign: 'right' }}>
                          <div style={{ display: 'inline-flex', gap: 5 }}>
                            {q.status !== 'sent' && (
                              <button
                                type="button"
                                className="btn btn-primary"
                                onClick={async () => {
                                  await fetch(`/api/v1/mail/queue/${q.id}/retry`, { method: 'POST' });
                                  void loadModuleData();
                                }}
                              >
                                <Play size={11} /> Retry
                              </button>
                            )}
                            <button
                              type="button"
                              className="btn btn-icon btn-danger-ghost"
                              onClick={async () => {
                                await fetch(`/api/v1/mail/queue/${q.id}`, { method: 'DELETE' });
                                void loadModuleData();
                              }}
                            >
                              <Trash2 size={12} />
                            </button>
                          </div>
                        </td>
                      </tr>
                    ))}
                    {mailQueue.length === 0 && (
                      <tr><td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>Mail kuyruğu temiz (0 bekleyen).</td></tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          ) : (
            <>
              <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap', marginBottom: 14 }} onSubmit={createMb}>
            <input className="input mono" style={{ width: 150 }} placeholder="info" value={mbPrefix} onChange={(e) => setMbPrefix(e.target.value)} required />
            <span className="mono" style={{ alignSelf: 'center', color: 'var(--text-muted)' }}>@{activeDom?.name}</span>
            <PasswordInput style={{ width: 180 }} minLength={8} placeholder={t('mailDns.pass')} value={mbPass} onChange={(e) => setMbPass(e.target.value)} required />
            <input className="input mono" style={{ width: 100 }} type="number" value={mbQuota} onChange={(e) => setMbQuota(Number(e.target.value))} title="Quota MB" />
            <input className="input mono" style={{ width: 90 }} type="number" value={mbHourly} onChange={(e) => setMbHourly(Number(e.target.value))} title="Hourly limit" />
            <input className="input" style={{ flex: 1, minWidth: 160 }} placeholder={t('mailDns.to')} value={mbForward} onChange={(e) => setMbForward(e.target.value)} />
            <button type="submit" className="btn btn-primary"><Plus size={13} /> {t('modules.addMailbox')}</button>
          </form>

          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr><th>{t('mailDns.address')}</th><th>{t('mailDns.quota')}</th><th>{t('mailDns.hour')}</th><th>{t('mailDns.fwd')}</th><th style={{ textAlign: 'right' }}>{t('services.actions')}</th></tr>
              </thead>
              <tbody>
                {mailboxes.map((m) => (
                  <tr key={m.id}>
                    <td className="mono"><strong>{m.address}</strong></td>
                    <td className="mono tabular">{m.used_mb} / {m.quota_mb} MB</td>
                    <td className="mono tabular">{m.hourly_limit}/h</td>
                    <td className="mono" style={{ color: 'var(--text-muted)' }}>{m.forward_to || '—'}</td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 5 }}>
                        <button type="button" className="btn" onClick={() => setEditMb({ ...m, password: '' })} title={t('common.edit')}>
                          <Pencil size={12} />
                        </button>
                        <button type="button" className="btn btn-icon btn-danger-ghost" onClick={async () => { await fetch(`/api/v1/mailboxes/${m.id}`, { method: 'DELETE' }); onToast(t('common.deletedOk')); void loadModuleData(); }} title={t('common.delete')}>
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
          open={Boolean(editMb)}
          onClose={() => setEditMb(null)}
          title={editMb ? `${t('common.edit')}: ${editMb.address}` : ''}
          icon={<Mail size={16} />}
          footer={
            <>
              <button type="button" className="btn" onClick={() => setEditMb(null)}>{t('common.cancel')}</button>
              <button type="submit" form="edit-mb-form" className="btn btn-primary">{t('common.save')}</button>
            </>
          }
        >
          {editMb && (
            <form
              id="edit-mb-form"
              className="form-stack"
              onSubmit={async (e) => {
                e.preventDefault();
                const res = await fetch(`/api/v1/mailboxes/${editMb.id}`, {
                  method: 'PATCH',
                  headers: { 'Content-Type': 'application/json' },
                  body: JSON.stringify({
                    quota_mb: editMb.quota_mb,
                    hourly_limit: editMb.hourly_limit,
                    forward_to: editMb.forward_to,
                    password: editMb.password,
                  }),
                });
                if (res.ok) {
                  setEditMb(null);
                  onToast(t('common.updatedOk'));
                  void loadModuleData();
                } else {
                  onToast(((await res.json()) as { error?: string }).error || 'Error');
                }
              }}
            >
              <div className="form-grid-2">
                <label className="field">
                  <FieldLabel label={t('mailDns.quotaMB')} />
                  <input className="input mono" type="number" value={editMb.quota_mb} onChange={(e) => setEditMb({ ...editMb, quota_mb: Number(e.target.value) })} />
                </label>
                <label className="field">
                  <FieldLabel label={t('mailDns.hour')} />
                  <input className="input mono" type="number" value={editMb.hourly_limit} onChange={(e) => setEditMb({ ...editMb, hourly_limit: Number(e.target.value) })} />
                </label>
              </div>
              <label className="field">
                <FieldLabel label="Forward To (optional)" />
                <input className="input" value={editMb.forward_to} onChange={(e) => setEditMb({ ...editMb, forward_to: e.target.value })} />
              </label>
              <label className="field">
                <FieldLabel label="New Password (optional)" />
                <PasswordInput minLength={8} placeholder="Boş bırakırsanız değişmez" value={editMb.password} onChange={(e) => setEditMb({ ...editMb, password: e.target.value })} />
              </label>
            </form>
          )}
        </Modal>

        <Modal
          open={relayOpen}
          onClose={() => setRelayOpen(false)}
          title="SMTP Relay (Brevo / Mailgun / AWS SES)"
          subtitle={t('tips.smtpRelay')}
          icon={<Mail size={16} />}
          size="md"
          footer={
            <>
              <button type="button" className="btn" onClick={() => setRelayOpen(false)}>
                {t('common.cancel')}
              </button>
              <button type="submit" form="smtp-relay-form" className="btn btn-primary">
                {t('packages.save')}
              </button>
            </>
          }
        >
          <form id="smtp-relay-form" className="form-stack" onSubmit={saveRelay}>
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
              <FieldLabel label="Enable Outbound SMTP Relay (Port-25 bypass)" tip={t('tips.smtpRelay')} />
              <ToggleSwitch
                checked={relay.enabled}
                onChange={(next) => setRelay({ ...relay, enabled: next })}
                ariaLabel="Enable SMTP Relay"
              />
            </div>
            <div className="form-grid-2">
              <label className="field">
                <FieldLabel label="SMTP Host" />
                <input className="input mono" placeholder="smtp-relay.brevo.com" value={relay.host} onChange={(e) => setRelay({ ...relay, host: e.target.value })} />
              </label>
              <label className="field">
                <FieldLabel label="Port" />
                <input className="input mono" type="number" value={relay.port} onChange={(e) => setRelay({ ...relay, port: Number(e.target.value) })} />
              </label>
            </div>
            <label className="field">
              <FieldLabel label="Username" />
              <input className="input mono" value={relay.username} onChange={(e) => setRelay({ ...relay, username: e.target.value })} />
            </label>
            <label className="field">
              <FieldLabel label="Password / API Key (AES-256-GCM Encrypted)" />
              <PasswordInput value={relay.password} onChange={(e) => setRelay({ ...relay, password: e.target.value })} />
            </label>
          </form>
        </Modal>
      </div>
    );
  }

  // --- DATABASES VIEW ---
  if (page === 'databases') {
    const createDB = async (e: React.FormEvent) => {
      e.preventDefault();
      const res = await fetch('/api/v1/databases', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ engine: dbEngine, db_name: dbName, db_user: dbUser, password: dbPass, remote_access: false }),
      });
      if (res.ok) {
        setDbName('');
        setDbUser('');
        setDbPass('');
        onToast(t('modules.dbCreated'));
        void loadModuleData();
      } else {
        onToast(((await res.json()) as { error?: string }).error || 'Error');
      }
    };

    return (
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div>
            <h2 className="section-title">{t('modules.dbTitle')}</h2>
            <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>Portable MariaDB · PostgreSQL · Valkey (Redis)</div>
          </div>
          <span className="badge badge-ok mono"><Database size={11} /> {dbs.length}</span>
        </div>

        <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }} onSubmit={createDB}>
          <Select
            mono
            size="sm"
            width={150}
            value={dbEngine}
            onChange={(val) => setDbEngine(val as 'mariadb' | 'postgresql' | 'valkey')}
            options={[
              { value: 'mariadb', label: 'MariaDB', description: 'MySQL compatible' },
              { value: 'postgresql', label: 'PostgreSQL', description: 'Relational SQL' },
              { value: 'valkey', label: 'Valkey Cache', description: 'Redis compatible' },
            ]}
          />
          <input className="input mono" style={{ width: 170 }} placeholder="app_prod" value={dbName} onChange={(e) => setDbName(e.target.value)} required />
          <input className="input mono" style={{ width: 160 }} placeholder="app_user" value={dbUser} onChange={(e) => setDbUser(e.target.value)} required />
          <PasswordInput style={{ width: 180 }} minLength={8} placeholder="Password (8+)" value={dbPass} onChange={(e) => setDbPass(e.target.value)} required />
          <button type="submit" className="btn btn-primary"><Plus size={13} /> {t('modules.addDb')}</button>
        </form>

        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Engine</th>
                <th>Database</th>
                <th>User</th>
                <th>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
                    Remote DB <InfoTip text={t('tips.remoteDb')} />
                  </span>
                </th>
                <th>Size</th>
                <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
              </tr>
            </thead>
            <tbody>
              {dbs.map((d) => (
                <tr key={d.id}>
                  <td><span className="badge badge-accent mono">{d.engine}</span></td>
                  <td className="mono"><strong>{d.db_name}</strong></td>
                  <td className="mono">{d.db_user}</td>
                  <td>
                    <button
                      type="button"
                      className={`btn mono ${d.remote_access ? 'btn-primary' : ''}`}
                      style={{ padding: '2px 8px', fontSize: 11 }}
                      onClick={async () => {
                        await fetch(`/api/v1/databases/${d.id}`, {
                          method: 'PATCH',
                          headers: { 'Content-Type': 'application/json' },
                          body: JSON.stringify({ remote_access: !d.remote_access }),
                        });
                        void loadModuleData();
                      }}
                    >
                      {d.remote_access ? 'REMOTE ON' : 'LOCAL ONLY'}
                    </button>
                  </td>
                  <td className="mono tabular">{d.size_mb.toFixed(1)} MB</td>
                  <td style={{ textAlign: 'right' }}>
                    <div style={{ display: 'inline-flex', gap: 5 }}>
                      <button type="button" className="btn" onClick={() => setEditDb({ ...d, password: '' })} title={t('common.edit')}>
                        <Pencil size={12} />
                      </button>
                      <button type="button" className="btn btn-icon btn-danger-ghost" onClick={async () => { await fetch(`/api/v1/databases/${d.id}`, { method: 'DELETE' }); onToast(t('common.deletedOk')); void loadModuleData(); }} title={t('common.delete')}>
                        <Trash2 size={12} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        <Modal
          open={Boolean(editDb)}
          onClose={() => setEditDb(null)}
          title={editDb ? `${t('common.edit')} DB: ${editDb.db_name}` : ''}
          icon={<Database size={16} />}
          footer={
            <>
              <button type="button" className="btn" onClick={() => setEditDb(null)}>{t('common.cancel')}</button>
              <button type="submit" form="edit-db-form" className="btn btn-primary">{t('common.save')}</button>
            </>
          }
        >
          {editDb && (
            <form
              id="edit-db-form"
              className="form-stack"
              onSubmit={async (e) => {
                e.preventDefault();
                const res = await fetch(`/api/v1/databases/${editDb.id}`, {
                  method: 'PATCH',
                  headers: { 'Content-Type': 'application/json' },
                  body: JSON.stringify({ remote_access: editDb.remote_access, password: editDb.password }),
                });
                if (res.ok) {
                  setEditDb(null);
                  onToast(t('common.updatedOk'));
                  void loadModuleData();
                } else {
                  onToast(((await res.json()) as { error?: string }).error || 'Error');
                }
              }}
            >
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', padding: '10px 12px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-canvas)' }}>
                <FieldLabel label="Remote Database Access" tip={t('tips.remoteDb')} />
                <ToggleSwitch checked={editDb.remote_access} onChange={(v) => setEditDb({ ...editDb, remote_access: v })} />
              </div>
              <label className="field">
                <FieldLabel label="Rotate Password (optional)" />
                <PasswordInput minLength={8} placeholder="Boş bırakırsanız değişmez" value={editDb.password} onChange={(e) => setEditDb({ ...editDb, password: e.target.value })} />
              </label>
            </form>
          )}
        </Modal>
      </section>
    );
  }

  // --- BACKUPS (RESTIC) & SFTPGO VIEW ---
  if (page === 'backups') {
    const createBk = async (e: React.FormEvent) => {
      e.preventDefault();
      const res = await fetch('/api/v1/backups', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ domain_id: domainId, target: bkTarget, scope: bkScope }),
      });
      if (res.ok) {
        onToast(t('modules.backupCreated'));
        void loadModuleData();
      } else {
        onToast((await res.json()).error || t('restore.error'));
      }
    };

    const createSftp = async (e: React.FormEvent) => {
      e.preventDefault();
      const res = await fetch('/api/v1/sftp', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ domain_id: domainId, username: sftpUser, password: sftpPass, quota_mb: 5120 }),
      });
      if (res.ok) {
        setSftpUser('');
        setSftpPass('');
        onToast(t('modules.sftpCreated'));
        void loadModuleData();
      } else {
        onToast(((await res.json()) as { error?: string }).error || 'Error');
      }
    };

    return (
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div>
            <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <span>{t('modules.backupTitle')}</span>
              <InfoTip text={bkTab === 'backups' ? t('tips.resticBackup') : t('tips.sftpChroot')} />
            </h2>
            <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>ZIP · Restic (Local/S3/R2/SFTP) · SFTPGo</div>
          </div>
          <div className="tabs">
            <button
              type="button"
              className={`tab-btn ${bkTab === 'backups' ? 'active' : ''}`}
              onClick={() => {
                setBkTab('backups');
                onTabChange?.(undefined);
              }}
            >
              {t('nav.backups')} ({backups.length})
            </button>
            <button
              type="button"
              className={`tab-btn ${bkTab === 'sftp' ? 'active' : ''}`}
              onClick={() => {
                setBkTab('sftp');
                onTabChange?.('sftp');
              }}
            >
              SFTPGo Chroot ({sftps.length})
            </button>
          </div>
        </div>

        {bkTab === 'backups' ? (
          <>
            <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }} onSubmit={createBk}>
              <Select
                mono
                size="sm"
                width={200}
                value={domainId}
                onChange={setDomainId}
                options={[
                  ...(currentUser.role === 'admin' ? [{ value: '', label: 'All Panel Data' }] : []),
                  ...domains.map((d) => ({ value: d.id, label: d.name })),
                ]}
              />
              <Select
                mono
                size="sm"
                width={140}
                value={bkScope}
                onChange={(val) => setBkScope(val as 'full' | 'snapshot' | 'files' | 'database')}
                options={[
                  { value: 'snapshot', label: 'Snapshot' },
                  { value: 'full', label: 'Full Backup' },
                  { value: 'files', label: 'Files Only' },
                  { value: 'database', label: 'DB Only' },
                ]}
              />
              <Select
                mono
                size="sm"
                width={145}
                value={bkTarget}
                onChange={(val) => setBkTarget(val as 'local' | 's3' | 'r2' | 'sftp')}
                options={[
                  { value: 'local', label: 'Local' },
                  { value: 's3', label: 'AWS S3' },
                  { value: 'r2', label: 'Cloudflare R2' },
                  { value: 'sftp', label: 'Remote SFTP' },
                ]}
              />
              <button type="submit" className="btn btn-primary"><Archive size={13} /> {t('modules.createBackup')}</button>
              {driveActive && currentUser.role === 'admin' && (
                <button type="button" className="btn" onClick={() => setDriveOpen(true)}>
                  <Cloud size={14} /> Google Drive
                </button>
              )}
            </form>
            {driveOpen && driveActive && currentUser.role === 'admin' && (
              <DriveSettings close={() => { setDriveOpen(false); void loadModuleData(); }} />
            )}

            <div className="table-wrap backup-table">
              <table className="table">
                <thead>
                  <tr><th>Snapshot</th><th>Domain</th><th>Scope / Target</th><th>Size</th><th>Date</th><th style={{ textAlign: 'right' }}>{t('services.actions')}</th></tr>
                </thead>
                <tbody>
                  {backups.map((b) => {
                    const source = domains.find(d => d.id === b.domain_id);
                    return (
                    <tr key={b.id}>
                      <td className="mono"><strong>#{b.snapshot_id}</strong></td>
                      <td className="mono">
                        {onOpenDomainHub && b.domain_name && b.domain_name !== 'panel-all' ? (
                          <button type="button" className="link-btn mono" onClick={() => onOpenDomainHub(b.domain_name)}>
                            {b.domain_name} →
                          </button>
                        ) : (
                          b.domain_name
                        )}
                      </td>
                      <td><span className="badge badge-accent mono">{b.scope} → {b.target}</span></td>
                      <td className="mono tabular">{b.size_mb.toFixed(2)} MB</td>
                      <td className="mono tabular">{b.created_at.replace('T', ' ').slice(0, 19)}</td>
                      <td style={{ textAlign: 'right' }}>
                        <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                          {source ? <RestoreBackup backup={b} domain={source} refresh={loadModuleData} /> :
                            <small>{t(b.domain_name === 'panel-all' ? 'restore.panel' : 'restore.missing')}</small>}
                          <button type="button" className="btn btn-icon btn-danger-ghost" title={t('common.delete')} onClick={async () => {
                            if (!window.confirm(t('restore.delete'))) return;
                            const res = await fetch(`/api/v1/backups/${b.id}`, { method: 'DELETE' });
                            if (res.ok) void loadModuleData();
                            else onToast(t('restore.error'));
                          }}>
                            <Trash2 size={12} />
                          </button>
                        </div>
                      </td>
                    </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </>
        ) : (
          <>
            <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }} onSubmit={createSftp}>
              <Select
                mono
                size="sm"
                width={200}
                value={domainId}
                onChange={setDomainId}
                options={[
                  { value: '', label: 'Account Home' },
                  ...domains.map((d) => ({ value: d.id, label: d.name })),
                ]}
              />
              <input className="input mono" style={{ width: 160 }} placeholder="sftp_site1" value={sftpUser} onChange={(e) => setSftpUser(e.target.value)} required />
              <PasswordInput style={{ width: 180 }} minLength={8} placeholder="Password (8+)" value={sftpPass} onChange={(e) => setSftpPass(e.target.value)} required />
              <button type="submit" className="btn btn-primary"><Plus size={13} /> Add SFTP</button>
            </form>

            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr><th>Username</th><th>Chroot Home</th><th>Quota</th><th style={{ textAlign: 'right' }}>{t('services.actions')}</th></tr>
                </thead>
                <tbody>
                  {sftps.map((s) => (
                    <tr key={s.id}>
                      <td className="mono"><strong>{s.username}</strong></td>
                      <td className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{s.home_dir}</td>
                      <td className="mono tabular">{s.quota_mb} MB</td>
                      <td style={{ textAlign: 'right' }}>
                        <div style={{ display: 'inline-flex', gap: 5 }}>
                          <button type="button" className="btn" onClick={() => setEditSftp({ ...s, password: '' })} title={t('common.edit')}>
                            <Pencil size={12} />
                          </button>
                          <button type="button" className="btn btn-icon btn-danger-ghost" onClick={async () => { await fetch(`/api/v1/sftp/${s.id}`, { method: 'DELETE' }); onToast(t('common.deletedOk')); void loadModuleData(); }} title={t('common.delete')}>
                            <Trash2 size={12} />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <Modal
              open={Boolean(editSftp)}
              onClose={() => setEditSftp(null)}
              title={editSftp ? `${t('common.edit')} SFTP: ${editSftp.username}` : ''}
              icon={<Archive size={16} />}
              footer={
                <>
                  <button type="button" className="btn" onClick={() => setEditSftp(null)}>{t('common.cancel')}</button>
                  <button type="submit" form="edit-sftp-form" className="btn btn-primary">{t('common.save')}</button>
                </>
              }
            >
              {editSftp && (
                <form
                  id="edit-sftp-form"
                  className="form-stack"
                  onSubmit={async (e) => {
                    e.preventDefault();
                    const res = await fetch(`/api/v1/sftp/${editSftp.id}`, {
                      method: 'PATCH',
                      headers: { 'Content-Type': 'application/json' },
                      body: JSON.stringify({
                        quota_mb: editSftp.quota_mb,
                        read_only: editSftp.read_only,
                        password: editSftp.password,
                      }),
                    });
                    if (res.ok) {
                      setEditSftp(null);
                      onToast(t('common.updatedOk'));
                      void loadModuleData();
                    }
                  }}
                >
                  <label className="field">
                    <FieldLabel label="Quota (MB)" />
                    <input className="input mono" type="number" value={editSftp.quota_mb} onChange={(e) => setEditSftp({ ...editSftp, quota_mb: Number(e.target.value) })} />
                  </label>
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', padding: '10px 12px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-canvas)' }}>
                    <FieldLabel label="Read-Only Access" />
                    <ToggleSwitch checked={editSftp.read_only} onChange={(v) => setEditSftp({ ...editSftp, read_only: v })} />
                  </div>
                  <label className="field">
                    <FieldLabel label="New Password (optional)" />
                    <PasswordInput minLength={8} placeholder="Boş bırakırsanız değişmez" value={editSftp.password} onChange={(e) => setEditSftp({ ...editSftp, password: e.target.value })} />
                  </label>
                </form>
              )}
            </Modal>
          </>
        )}
      </section>
    );
  }

  // --- FIREWALL & CRON VIEW ---
  const addFW = async (e: React.FormEvent) => {
    e.preventDefault();
    const res = await fetch('/api/v1/firewall', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: fwName.startsWith('TulparOS-') ? fwName : `TulparOS-${fwName}`, port: fwPort, protocol: fwProto, action: 'allow' }),
    });
    if (res.ok) {
      setFwName('');
      onToast(t('modules.fwAdded'));
      void loadModuleData();
    } else {
      onToast(((await res.json()) as { error?: string }).error || 'Error');
    }
  };

  const addCron = async (e: React.FormEvent) => {
    e.preventDefault();
    const res = await fetch('/api/v1/crons', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: cronName, schedule: cronSched, command: cronCmd }),
    });
    if (res.ok) {
      setCronName('');
      setCronCmd('');
      onToast(t('modules.cronAdded'));
      void loadModuleData();
    }
  };

  const runCron = async (id: string) => {
    const res = await fetch(`/api/v1/crons/${id}/run`, { method: 'POST' });
    if (res.ok) {
      onToast(t('modules.cronRan'));
      void loadModuleData();
    }
  };

  return (
    <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div className="section-head" style={{ marginBottom: 0 }}>
        <div>
          <h2 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
            <span>{t('modules.fwCronTitle')}</span>
            <InfoTip text={fwTab === 'firewall' ? t('tips.firewallRule') : t('tips.cronJob')} />
          </h2>
          <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>Windows Defender / Linux UFW + Task Scheduler / Cron (Run Now & History)</div>
        </div>
        <div className="tabs">
          <button
            type="button"
            className={`tab-btn ${fwTab === 'firewall' ? 'active' : ''}`}
            onClick={() => {
              setFwTab('firewall');
              onTabChange?.(undefined);
            }}
          >
            <Shield size={12} style={{ verticalAlign: 'middle', marginRight: 4 }} /> Firewall ({fwRules.length})
          </button>
          <button
            type="button"
            className={`tab-btn ${fwTab === 'cron' ? 'active' : ''}`}
            onClick={() => {
              setFwTab('cron');
              onTabChange?.('cron');
            }}
          >
            <Clock size={12} style={{ verticalAlign: 'middle', marginRight: 4 }} /> Cron Jobs ({crons.length})
          </button>
        </div>
      </div>

      {currentUser.role !== 'admin' ? (
        <div className="notice" style={{ fontSize: 12.5 }}>
          Güvenlik politikası gereği sunucu güvenlik duvarı (Firewall) ve zamanlanmış görevler (Cron) yalnızca <strong>Yönetici (Admin)</strong> hesaplarına açıktır.
        </div>
      ) : fwTab === 'firewall' ? (
        <>
          {currentUser.role === 'admin' && (
            <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }} onSubmit={addFW}>
              <input className="input mono" style={{ width: 200 }} placeholder="App-8080" value={fwName} onChange={(e) => setFwName(e.target.value)} required />
              <input className="input mono" style={{ width: 100 }} type="number" value={fwPort} onChange={(e) => setFwPort(Number(e.target.value))} required />
              <Select
                mono
                size="sm"
                width={100}
                value={fwProto}
                onChange={(val) => setFwProto(val as 'tcp' | 'udp')}
                options={[
                  { value: 'tcp', label: 'TCP' },
                  { value: 'udp', label: 'UDP' },
                ]}
              />
              <button type="submit" className="btn btn-primary"><Plus size={13} /> Add Rule</button>
            </form>
          )}
          <div className="table-wrap">
            <table className="table">
              <thead><tr><th>Rule</th><th>Port</th><th>Protocol</th><th>Action</th><th style={{ textAlign: 'right' }}>{t('services.actions')}</th></tr></thead>
              <tbody>
                {fwRules.map((r) => (
                  <tr key={r.name}>
                    <td className="mono"><strong>{r.name}</strong></td>
                    <td className="mono tabular">:{r.port}</td>
                    <td className="mono">{r.protocol.toUpperCase()}</td>
                    <td><span className="badge badge-ok mono">{r.action}</span></td>
                    <td style={{ textAlign: 'right' }}>
                      {currentUser.role === 'admin' && (
                        <button type="button" className="btn" onClick={async () => { await fetch(`/api/v1/firewall/${encodeURIComponent(r.name)}`, { method: 'DELETE' }); void loadModuleData(); }}>
                          <Trash2 size={12} />
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      ) : (
        <>
          <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }} onSubmit={addCron}>
            <input className="input" style={{ width: 170 }} placeholder="WP Cron / Backup" value={cronName} onChange={(e) => setCronName(e.target.value)} required />
            <input className="input mono" style={{ width: 140 }} placeholder="*/15 * * * *" value={cronSched} onChange={(e) => setCronSched(e.target.value)} required />
            <input className="input mono" style={{ flex: 1, minWidth: 220 }} placeholder="php artisan schedule:run" value={cronCmd} onChange={(e) => setCronCmd(e.target.value)} required />
            <button type="submit" className="btn btn-primary"><Plus size={13} /> Add Cron</button>
          </form>
          <div className="table-wrap">
            <table className="table">
              <thead><tr><th>Task</th><th>Schedule</th><th>Last Run & Output</th><th style={{ textAlign: 'right' }}>{t('services.actions')}</th></tr></thead>
              <tbody>
                {crons.map((c) => (
                  <tr key={c.id}>
                    <td>
                      <div style={{ fontWeight: 500 }}>{c.name}</div>
                      <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>{c.command}</div>
                    </td>
                    <td className="mono">{c.schedule}</td>
                    <td className="mono" style={{ fontSize: 11.5 }}>
                      {c.last_run_at ? (
                        <div>
                          <span className="badge badge-ok">exit {c.last_exit_code} · {c.last_duration_ms}ms</span>
                          <div style={{ color: 'var(--text-muted)', marginTop: 3 }}>{c.last_output}</div>
                        </div>
                      ) : (
                        <span style={{ color: 'var(--text-muted)' }}>Never run</span>
                      )}
                    </td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 5 }}>
                        <button type="button" className="btn btn-primary" onClick={() => void runCron(c.id)}>
                          <Play size={12} /> Run Now
                        </button>
                        <button type="button" className="btn" onClick={() => setEditCron({ ...c, enabled: true })} title={t('common.edit')}>
                          <Pencil size={12} />
                        </button>
                        <button type="button" className="btn btn-icon btn-danger-ghost" onClick={async () => { await fetch(`/api/v1/crons/${c.id}`, { method: 'DELETE' }); onToast(t('common.deletedOk')); void loadModuleData(); }} title={t('common.delete')}>
                          <Trash2 size={12} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          <Modal
            open={Boolean(editCron)}
            onClose={() => setEditCron(null)}
            title={editCron ? `${t('common.edit')} Cron: ${editCron.name}` : ''}
            icon={<Clock size={16} />}
            footer={
              <>
                <button type="button" className="btn" onClick={() => setEditCron(null)}>{t('common.cancel')}</button>
                <button type="submit" form="edit-cron-form" className="btn btn-primary">{t('common.save')}</button>
              </>
            }
          >
            {editCron && (
              <form
                id="edit-cron-form"
                className="form-stack"
                onSubmit={async (e) => {
                  e.preventDefault();
                  const res = await fetch(`/api/v1/crons/${editCron.id}`, {
                    method: 'PATCH',
                    headers: { 'Content-Type': 'application/json' },
                    body: JSON.stringify({
                      name: editCron.name,
                      schedule: editCron.schedule,
                      command: editCron.command,
                      enabled: editCron.enabled ?? true,
                    }),
                  });
                  if (res.ok) {
                    setEditCron(null);
                    onToast(t('common.updatedOk'));
                    void loadModuleData();
                  }
                }}
              >
                <div className="form-grid-2">
                  <label className="field">
                    <FieldLabel label="Task Name" />
                    <input className="input" value={editCron.name} onChange={(e) => setEditCron({ ...editCron, name: e.target.value })} required />
                  </label>
                  <label className="field">
                    <FieldLabel label="Schedule (Cron)" tip={t('tips.cronJob')} />
                    <input className="input mono" value={editCron.schedule} onChange={(e) => setEditCron({ ...editCron, schedule: e.target.value })} required />
                  </label>
                </div>
                <label className="field">
                  <FieldLabel label="Command" />
                  <input className="input mono" value={editCron.command} onChange={(e) => setEditCron({ ...editCron, command: e.target.value })} required />
                </label>
              </form>
            )}
          </Modal>
        </>
      )}
    </section>
  );
}
