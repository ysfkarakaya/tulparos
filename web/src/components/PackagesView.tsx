import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Package, Plus } from 'lucide-react';
import type { HostingPackage, User } from '../types';
import { FieldLabel, InfoTip, Modal, Select } from './UI';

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
                <th>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
                    Inodes <InfoTip text={t('tips.inodes')} />
                  </span>
                </th>
                <th>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
                    {t('packages.policy')} <InfoTip text={t('tips.quotaPolicy')} />
                  </span>
                </th>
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

      {/* Unified Modal for Creating Package */}
      <Modal
        open={drawerOpen}
        onClose={() => setDrawerOpen(false)}
        title={t('packages.newPackage')}
        subtitle={t('packages.subtitle')}
        icon={<Package size={16} />}
        size="md"
        footer={
          <>
            <button type="button" className="btn" onClick={() => setDrawerOpen(false)}>
              {t('common.cancel')}
            </button>
            <button type="submit" form="create-pkg-form" className="btn btn-primary">
              {t('packages.save')}
            </button>
          </>
        }
      >
        <form id="create-pkg-form" className="form-stack" onSubmit={handleCreate}>
          <label className="field">
            <FieldLabel label={t('packages.name')} />
            <input className="input" value={name} onChange={(e) => setName(e.target.value)} autoFocus required placeholder="Enterprise SSD" />
          </label>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Disk (MB)" />
              <input className="input mono" type="number" value={diskMB} onChange={(e) => setDiskMB(Number(e.target.value))} />
            </label>
            <label className="field">
              <FieldLabel label="Bandwidth (MB)" />
              <input className="input mono" type="number" value={bwMB} onChange={(e) => setBwMB(Number(e.target.value))} />
            </label>
            <label className="field">
              <FieldLabel label="Max Inodes" tip={t('tips.inodes')} />
              <input className="input mono" type="number" value={maxInodes} onChange={(e) => setMaxInodes(Number(e.target.value))} />
            </label>
            <div className="field">
              <FieldLabel label={t('packages.policy')} tip={t('tips.quotaPolicy')} />
              <Select
                value={policy}
                onChange={(val) => setPolicy(val as 'soft' | 'hard')}
                options={[
                  { value: 'soft', label: 'Soft (Warn)', description: 'Alerts at 80% / 95%' },
                  { value: 'hard', label: 'Hard (Enforce)', description: 'Blocks writes at 100%' },
                ]}
              />
            </div>
            <label className="field">
              <FieldLabel label="Max Domains" />
              <input className="input mono" type="number" value={maxDomains} onChange={(e) => setMaxDomains(Number(e.target.value))} />
            </label>
            <label className="field">
              <FieldLabel label="Max Databases" />
              <input className="input mono" type="number" value={maxDatabases} onChange={(e) => setMaxDatabases(Number(e.target.value))} />
            </label>
            <label className="field">
              <FieldLabel label="Max Mailboxes" />
              <input className="input mono" type="number" value={maxMailboxes} onChange={(e) => setMaxMailboxes(Number(e.target.value))} />
            </label>
            <label className="field">
              <FieldLabel label="Hourly Mail Limit" />
              <input className="input mono" type="number" value={hourlyMail} onChange={(e) => setHourlyMail(Number(e.target.value))} />
            </label>
            <label className="field">
              <FieldLabel label="CPU Limit (%)" />
              <input className="input mono" type="number" value={cpuPct} onChange={(e) => setCpuPct(Number(e.target.value))} />
            </label>
            <label className="field">
              <FieldLabel label="RAM Limit (MB)" />
              <input className="input mono" type="number" value={ramMB} onChange={(e) => setRamMB(Number(e.target.value))} />
            </label>
          </div>
        </form>
      </Modal>
    </div>
  );
}
