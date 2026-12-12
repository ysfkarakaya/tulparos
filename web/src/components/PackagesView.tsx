import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Package, Pencil, Plus, Trash2 } from 'lucide-react';
import type { HostingPackage, User } from '../types';
import { ConfirmModal, FieldLabel, InfoTip, Modal, Select } from './UI';

interface PackagesViewProps {
  currentUser: User;
  packages: HostingPackage[];
  onRefresh: () => void;
  onToast: (msg: string) => void;
}

export function PackagesView({ currentUser, packages, onRefresh, onToast }: PackagesViewProps) {
  const { t } = useTranslation();
  const [modalOpen, setModalOpen] = useState(false);
  const [editingId, setEditingId] = useState<string | null>(null);
  const [confirmDel, setConfirmDel] = useState<HostingPackage | null>(null);
  const [busy, setBusy] = useState(false);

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

  const openCreate = () => {
    setEditingId(null);
    setName('');
    setDiskMB(10240);
    setBwMB(102400);
    setMaxInodes(150000);
    setPolicy('soft');
    setMaxDomains(5);
    setMaxDatabases(5);
    setMaxMailboxes(10);
    setHourlyMail(100);
    setCpuPct(100);
    setRamMB(1024);
    setModalOpen(true);
  };

  const openEdit = (p: HostingPackage) => {
    setEditingId(p.id);
    setName(p.name);
    setDiskMB(p.disk_mb);
    setBwMB(p.bandwidth_mb);
    setMaxInodes(p.max_inodes);
    setPolicy(p.quota_policy);
    setMaxDomains(p.max_domains);
    setMaxDatabases(p.max_databases);
    setMaxMailboxes(p.max_mailboxes);
    setHourlyMail(p.hourly_mail_limit);
    setCpuPct(p.cpu_limit_pct);
    setRamMB(p.ram_limit_mb);
    setModalOpen(true);
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const payload = {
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
      };
      const url = editingId ? `/api/v1/packages/${editingId}` : '/api/v1/packages';
      const method = editingId ? 'PATCH' : 'POST';
      const res = await fetch(url, {
        method,
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      if (res.ok) {
        setModalOpen(false);
        setEditingId(null);
        onToast(editingId ? t('common.updatedOk') : t('packages.createdOk'));
        onRefresh();
      } else {
        const errBody = (await res.json().catch(() => ({}))) as { error?: string };
        onToast(errBody.error || 'Operation failed');
      }
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async () => {
    if (!confirmDel) return;
    setBusy(true);
    try {
      const res = await fetch(`/api/v1/packages/${confirmDel.id}`, { method: 'DELETE' });
      if (res.ok) {
        setConfirmDel(null);
        onToast(t('common.deletedOk'));
        onRefresh();
      } else {
        const errBody = (await res.json().catch(() => ({}))) as { error?: string };
        onToast(errBody.error || 'Delete failed');
        setConfirmDel(null);
      }
    } finally {
      setBusy(false);
    }
  };

  const canManage = (p: HostingPackage) =>
    currentUser.role === 'admin' || (currentUser.role === 'reseller' && p.owner_id === currentUser.id);

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div className="section-head page-heading">
          <div>
            <h2 className="section-title">{t('packages.title')}</h2>
            <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('packages.subtitle')}</div>
          </div>
          {currentUser.role !== 'customer' && (
            <button type="button" className="btn btn-primary" onClick={openCreate}>
              <Plus size={14} />
              {t('packages.newPackage')}
            </button>
          )}
        </div>

      <section className="card data-list">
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
                {currentUser.role !== 'customer' && (
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                )}
              </tr>
            </thead>
            <tbody>
              {packages.map((p) => (
                <tr key={p.id}>
                  <td><strong>{p.name}</strong></td>
                  <td data-label="Disk / BW" className="mono tabular">{(p.disk_mb / 1024).toFixed(0)} GB / {(p.bandwidth_mb / 1024).toFixed(0)} GB</td>
                  <td data-label="Inodes" className="mono tabular">{p.max_inodes.toLocaleString()}</td>
                  <td data-label={t('packages.policy')}>
                    <span className={`badge mono ${p.quota_policy === 'hard' ? 'badge-spark' : 'badge-ok'}`}>
                      {p.quota_policy.toUpperCase()}
                    </span>
                  </td>
                  <td data-label="Domain / DB / Mail" className="mono tabular">{p.max_domains} / {p.max_databases} / {p.max_mailboxes}</td>
                  <td data-label={t('packages.mailLimit')} className="mono tabular">{p.hourly_mail_limit}/h</td>
                  <td data-label="CPU / RAM" className="mono tabular">{p.cpu_limit_pct}% · {p.ram_limit_mb} MB</td>
                  {currentUser.role !== 'customer' && (
                    <td style={{ textAlign: 'right' }}>
                      {canManage(p) && (
                        <div style={{ display: 'inline-flex', gap: 5 }}>
                          <button type="button" className="btn" onClick={() => openEdit(p)} title={t('common.edit')}>
                            <Pencil size={12} /> {t('common.edit')}
                          </button>
                          <button
                            type="button"
                            className="btn btn-icon btn-danger-ghost"
                            onClick={() => setConfirmDel(p)}
                            title={t('common.delete')}
                          >
                            <Trash2 size={12} />
                          </button>
                        </div>
                      )}
                    </td>
                  )}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>

      {/* Unified Modal for Creating & Editing Package */}
      <Modal
        open={modalOpen}
        onClose={() => setModalOpen(false)}
        title={editingId ? `${t('common.edit')}: ${name}` : t('packages.newPackage')}
        subtitle={t('packages.subtitle')}
        icon={<Package size={16} />}
        size="md"
        footer={
          <>
            <button type="button" className="btn" onClick={() => setModalOpen(false)}>
              {t('common.cancel')}
            </button>
            <button type="submit" form="pkg-form" className="btn btn-primary" disabled={busy}>
              {t('packages.save')}
            </button>
          </>
        }
      >
        <form id="pkg-form" className="form-stack" onSubmit={handleSubmit}>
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

      <ConfirmModal
        open={Boolean(confirmDel)}
        message={confirmDel ? t('common.confirmDeleteMsg', { name: confirmDel.name }) : ''}
        busy={busy}
        onCancel={() => setConfirmDel(null)}
        onConfirm={() => void handleDelete()}
      />
    </div>
  );
}
