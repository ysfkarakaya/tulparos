import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Plus, X } from 'lucide-react';
import type { HostingPackage, User } from '../types';

interface PackagesViewProps {
  currentUser: User;
  packages: HostingPackage[];
  onRefresh: () => void;
  onToast: (msg: string) => void;
}

export function PackagesView({ currentUser, packages, onRefresh, onToast }: PackagesViewProps) {
  const { t } = useTranslation();
  const [drawerOpen, setDrawerOpen] = useState(false);

  const [name, setName] = useState('');
  const [diskMB, setDiskMB] = useState(10240);
  const [bwMB, setBwMB] = useState(102400);
  const [maxInodes, setMaxInodes] = useState(150000);
  const [policy, setPolicy] = useState<'soft' | 'hard'>('soft');
  const [maxDomains, setMaxDomains] = useState(5);
  const [maxDatabases, setMaxDatabases] = useState(5);
  const [maxMailboxes, setMaxMailboxes] = useState(10);
  const [hourlyMail, setHourlyMail] = useState(100);
  const [cpuPct, setCpuPct] = useState(100);
  const [ramMB, setRamMB] = useState(1024);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    const res = await fetch('/api/v1/packages', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        name,
        disk_mb: diskMB,
        bandwidth_mb: bwMB,
        max_inodes: maxInodes,
        quota_policy: policy,
        max_domains: maxDomains,
        max_subdomains: maxDomains * 4,
        max_databases: maxDatabases,
        max_mailboxes: maxMailboxes,
        hourly_mail_limit: hourlyMail,
        max_ftp_accounts: 5,
        max_cron_jobs: 10,
        cpu_limit_pct: cpuPct,
        ram_limit_mb: ramMB,
        allowed_runtimes: ['static', 'php', 'node'],
      }),
    });
    if (res.ok) {
      setDrawerOpen(false);
      setName('');
      onToast(t('packages.createdOk'));
      onRefresh();
    } else {
      const errBody = (await res.json().catch(() => ({}))) as { error?: string };
      onToast(errBody.error || 'Operation failed');
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <section className="card">
        <div className="section-head">
          <div>
            <h2 className="section-title">{t('packages.title')}</h2>
            <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('packages.subtitle')}</div>
          </div>
          {currentUser.role !== 'customer' && (
            <button type="button" className="btn btn-primary" onClick={() => setDrawerOpen(true)}>
              <Plus size={14} />
              {t('packages.newPackage')}
            </button>
          )}
        </div>

        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>{t('packages.name')}</th>
                <th>Disk / BW</th>
                <th>Inodes</th>
                <th>{t('packages.policy')}</th>
                <th>Domain / DB / Mail</th>
                <th>{t('packages.mailLimit')}</th>
                <th>CPU / RAM</th>
              </tr>
            </thead>
            <tbody>
              {packages.map((p) => (
                <tr key={p.id}>
                  <td><strong>{p.name}</strong></td>
                  <td className="mono tabular">{(p.disk_mb / 1024).toFixed(0)} GB / {(p.bandwidth_mb / 1024).toFixed(0)} GB</td>
                  <td className="mono tabular">{p.max_inodes.toLocaleString()}</td>
                  <td>
                    <span className={`badge mono ${p.quota_policy === 'hard' ? 'badge-spark' : 'badge-ok'}`}>
                      {p.quota_policy.toUpperCase()}
                    </span>
                  </td>
                  <td className="mono tabular">{p.max_domains} / {p.max_databases} / {p.max_mailboxes}</td>
                  <td className="mono tabular">{p.hourly_mail_limit}/h</td>
                  <td className="mono tabular">{p.cpu_limit_pct}% · {p.ram_limit_mb} MB</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {/* Slide-Over Drawer for Creating Package */}
      {drawerOpen && (
        <div className="backdrop" onClick={() => setDrawerOpen(false)}>
          <div className="drawer" onClick={(e) => e.stopPropagation()}>
            <div className="section-head">
              <h3 style={{ margin: 0 }}>{t('packages.newPackage')}</h3>
              <button type="button" className="btn btn-icon" onClick={() => setDrawerOpen(false)}>
                <X size={14} />
              </button>
            </div>
            <form className="form-stack" onSubmit={handleCreate}>
              <label className="field">
                <span>{t('packages.name')}</span>
                <input className="input" value={name} onChange={(e) => setName(e.target.value)} required placeholder="Enterprise SSD" />
              </label>
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                <label className="field">
                  <span>Disk (MB)</span>
                  <input className="input mono" type="number" value={diskMB} onChange={(e) => setDiskMB(Number(e.target.value))} />
                </label>
                <label className="field">
                  <span>Bandwidth (MB)</span>
                  <input className="input mono" type="number" value={bwMB} onChange={(e) => setBwMB(Number(e.target.value))} />
                </label>
                <label className="field">
                  <span>Max Inodes</span>
                  <input className="input mono" type="number" value={maxInodes} onChange={(e) => setMaxInodes(Number(e.target.value))} />
                </label>
                <label className="field">
                  <span>{t('packages.policy')}</span>
                  <select className="input" value={policy} onChange={(e) => setPolicy(e.target.value as 'soft' | 'hard')}>
                    <option value="soft">Soft (Warn)</option>
                    <option value="hard">Hard (Enforce)</option>
                  </select>
                </label>
                <label className="field">
                  <span>Max Domains</span>
                  <input className="input mono" type="number" value={maxDomains} onChange={(e) => setMaxDomains(Number(e.target.value))} />
                </label>
                <label className="field">
                  <span>Max Databases</span>
                  <input className="input mono" type="number" value={maxDatabases} onChange={(e) => setMaxDatabases(Number(e.target.value))} />
                </label>
                <label className="field">
                  <span>Max Mailboxes</span>
                  <input className="input mono" type="number" value={maxMailboxes} onChange={(e) => setMaxMailboxes(Number(e.target.value))} />
                </label>
                <label className="field">
                  <span>Hourly Mail Limit</span>
                  <input className="input mono" type="number" value={hourlyMail} onChange={(e) => setHourlyMail(Number(e.target.value))} />
                </label>
                <label className="field">
                  <span>CPU Limit (%)</span>
                  <input className="input mono" type="number" value={cpuPct} onChange={(e) => setCpuPct(Number(e.target.value))} />
                </label>
                <label className="field">
                  <span>RAM Limit (MB)</span>
                  <input className="input mono" type="number" value={ramMB} onChange={(e) => setRamMB(Number(e.target.value))} />
                </label>
              </div>
              <button type="submit" className="btn btn-primary" style={{ marginTop: 8 }}>
                {t('packages.save')}
              </button>
            </form>
          </div>
        </div>
      )}
    </div>
  );
}
