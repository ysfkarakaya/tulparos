import { RowActions } from './RowActions';
import { useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { ArrowDown, ArrowUp, ArrowUpDown, Eye, LogIn, PauseCircle, Pencil, PlayCircle, Plus, Search, Trash2, UserPlus, X } from 'lucide-react';
import type { HostingPackage, User } from '../types';
import { ConfirmModal, FieldLabel, InfoTip, Modal, PasswordInput, Select } from './UI';

interface AccountsViewProps {
  currentUser: User;
  users: User[];
  packages: HostingPackage[];
  onRefresh: () => void;
  onImpersonate: (id: string) => void;
  onToast: (msg: string) => void;
}

export function AccountsView({
  currentUser,
  users,
  packages,
  onRefresh,
  onImpersonate,
  onToast,
}: AccountsViewProps) {
  const { t } = useTranslation();
  const [filter, setFilter] = useState<'all' | 'reseller' | 'customer' | 'suspended'>('all');
  const [query, setQuery] = useState('');
  const [createOpen, setCreateOpen] = useState(false);
  const [editUser, setEditUser] = useState<User | null>(null);
  const [editEmail, setEditEmail] = useState('');
  const [editPass, setEditPass] = useState('');
  const [editRole, setEditRole] = useState<'reseller' | 'customer'>('customer');
  const [editPkg, setEditPkg] = useState('');
  const [deleteUser, setDeleteUser] = useState<User | null>(null);
  const [inspectUser, setInspectUser] = useState<User | null>(null);

  // Create form
  const [username, setUsername] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState<'reseller' | 'customer'>('customer');
  const [packageId, setPackageId] = useState(packages[0]?.id || '');
  const [busy, setBusy] = useState(false);

  const [sort, setSort] = useState<'asc' | 'desc' | null>(null);
  const visible = useMemo(() => {
    const rows = users.filter((u) => {
      if (filter === 'reseller' && u.role !== 'reseller') return false;
      if (filter === 'customer' && u.role !== 'customer') return false;
      if (filter === 'suspended' && u.status !== 'suspended') return false;
      if (query) {
        const q = query.toLowerCase();
        return u.username.toLowerCase().includes(q) || u.email.toLowerCase().includes(q);
      }
      return true;
    });
    if (!sort) return rows;
    return rows.sort((a, b) => a.username.localeCompare(b.username, undefined, { numeric: true }) * (sort === 'asc' ? 1 : -1));
  }, [users, filter, query, sort]);

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const res = await fetch('/api/v1/users', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          username,
          email,
          password,
          role: currentUser.role === 'reseller' ? 'customer' : role,
          package_id: packageId || packages[0]?.id || '',
          locale: 'tr',
        }),
      });
      const data = (await res.json()) as { error?: string };
      if (!res.ok) {
        onToast(data.error || 'Failed');
        return;
      }
      setCreateOpen(false);
      setUsername('');
      setEmail('');
      setPassword('');
      onToast(t('accounts.createdOk'));
      onRefresh();
    } finally {
      setBusy(false);
    }
  };

  const toggleSuspend = async (u: User) => {
    const endpoint = u.status === 'active' ? 'suspend' : 'unsuspend';
    const res = await fetch(`/api/v1/users/${u.id}/${endpoint}`, { method: 'POST' });
    if (res.ok) {
      onToast(u.status === 'active' ? t('accounts.suspendedOk') : t('accounts.unsuspendedOk'));
      onRefresh();
    }
  };

  const openEditUser = (u: User) => {
    setEditUser(u);
    setEditEmail(u.email);
    setEditPass('');
    setEditRole(u.role === 'reseller' ? 'reseller' : 'customer');
    setEditPkg(u.package_id || packages[0]?.id || '');
  };

  const handleUpdateUser = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editUser) return;
    setBusy(true);
    try {
      const res = await fetch(`/api/v1/users/${editUser.id}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          email: editEmail,
          password: editPass,
          role: currentUser.role === 'admin' ? editRole : editUser.role,
          package_id: editPkg,
        }),
      });
      if (res.ok) {
        setEditUser(null);
        onToast(t('common.updatedOk'));
        onRefresh();
      } else {
        const d = (await res.json().catch(() => ({}))) as { error?: string };
        onToast(d.error || 'Update failed');
      }
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteUser = async () => {
    if (!deleteUser) return;
    setBusy(true);
    try {
      const res = await fetch(`/api/v1/users/${deleteUser.id}`, { method: 'DELETE' });
      if (res.ok) {
        setDeleteUser(null);
        onToast(t('common.deletedOk'));
        onRefresh();
      } else {
        const d = (await res.json().catch(() => ({}))) as { error?: string };
        onToast(d.error || 'Delete failed');
        setDeleteUser(null);
      }
    } finally {
      setBusy(false);
    }
  };

  const canCreate = currentUser.role === 'admin' || currentUser.role === 'reseller';

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div className="section-head page-heading">
          <div>
            <h2 className="section-title">{t('accounts.title')}</h2>
            <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('accounts.subtitle')}</div>
          </div>

          <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
            {canCreate && (
              <button
                type="button"
                className="btn btn-primary"
                onClick={() => {
                  setPackageId(packages[0]?.id || '');
                  setCreateOpen(true);
                }}
              >
                <Plus size={14} />
                {t('accounts.newAccount')}
              </button>
            )}
          </div>
        </div>

      <section className="card data-list">
        <div className="list-tools">
            <div className="tabs filter-tabs">
              {(['all', 'reseller', 'customer', 'suspended'] as const).map((tab) => (
                <button
                  key={tab} aria-pressed={tab === filter}
                  type="button"
                  className={`tab-btn ${filter === tab ? 'active' : ''}`}
                  onClick={() => setFilter(tab)}
                >
                  {t(`accounts.filter_${tab}`)}
                  <span>{tab === 'all' ? users.length : users.filter(u => tab === 'suspended' ? u.status === tab : u.role === tab).length}</span>
                </button>
              ))}
            </div>

          <div className="list-search">
          <Search size={13} style={{ position: 'absolute', left: 10, top: 10, color: 'var(--text-muted)' }} />
          <input
            className="input"
            style={{ paddingLeft: 30 }}
            type="search" aria-label={t('accounts.searchPlaceholder')} placeholder={t('accounts.searchPlaceholder')}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          </div>
        </div>

        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th aria-sort={sort === 'asc' ? 'ascending' : sort === 'desc' ? 'descending' : 'none'}>
                  <button type="button" className="sort-name" onClick={() => setSort(sort === null ? 'asc' : sort === 'asc' ? 'desc' : null)}>
                    {t('accounts.colUser')}
                    {sort === 'asc' ? <ArrowUp size={14} /> : sort === 'desc' ? <ArrowDown size={14} /> : <ArrowUpDown size={14} />}
                  </button>
                </th>
                <th>{t('accounts.colRole')}</th>
                <th>{t('accounts.colPackage')}</th>
                <th>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
                    {t('accounts.colQuota')}
                    <InfoTip text={t('tips.inodes')} />
                  </span>
                </th>
                <th>{t('accounts.colStatus')}</th>
                <th style={{ textAlign: 'right' }}>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
                    {t('services.actions')}
                    <InfoTip text={t('tips.impersonate')} />
                  </span>
                </th>
              </tr>
            </thead>
            <tbody>
              {!visible.length && <tr><td colSpan={6}><div className="list-empty">
                {t('common.emptyList')}
                {(query || filter !== 'all') && <button type="button" className="btn" onClick={() => { setQuery(''); setFilter('all'); }}>{t('common.resetList')}</button>}
              </div></td></tr>}
              {visible.map((u) => {
                const diskPct = u.quota && u.quota.disk_mb > 0 ? Math.min(100, (u.quota.used_disk_mb / u.quota.disk_mb) * 100) : 0;
                const warnColor =
                  u.quota?.warning_level === 'exceeded'
                    ? 'var(--status-danger)'
                    : u.quota?.warning_level === 'warn95' || u.quota?.warning_level === 'warn80'
                    ? 'var(--status-warn)'
                    : 'var(--accent-primary)';
                const manageable =
                  u.id !== currentUser.id &&
                  ((currentUser.role === 'admin' && u.role !== 'admin') ||
                    (currentUser.role === 'reseller' && u.role === 'customer' && u.parent_id === currentUser.id));

                return (
                  <tr key={u.id}>
                    <td>
                      <button type="button" className="user-link" onClick={() => setInspectUser(u)}>
                        <span className="avatar-mark" aria-hidden="true">{u.username.slice(0, 2).toUpperCase()}</span>
                        <span>{u.username}<small>{u.email}</small></span>
                      </button>
                    </td>
                    <td>
                      <span className={`badge ${u.role === 'admin' ? 'badge-spark' : u.role === 'reseller' ? 'badge-accent' : ''}`}>
                        {t(`directory.${u.role}`, u.role)}
                      </span>
                    </td>
                    <td>
                      <div>{u.package_name || '—'}</div>
                      {u.quota && (
                        <span className="mono" style={{ fontSize: 10.5, color: 'var(--text-muted)' }}>
                          {u.quota.quota_policy.toUpperCase()}
                        </span>
                      )}
                    </td>
                    <td style={{ minWidth: 160 }}>
                      {u.quota ? (
                        <div>
                          <div className="mono tabular" style={{ fontSize: 11.5, display: 'flex', justifyContent: 'space-between' }}>
                            <span>{(u.quota.used_disk_mb / 1024).toFixed(1)} / {(u.quota.disk_mb / 1024).toFixed(0)} GB</span>
                            <span>{diskPct.toFixed(0)}%</span>
                          </div>
                          <div className="bar-track" style={{ marginTop: 4 }}>
                            <div className="bar-fill" style={{ width: `${diskPct}%`, background: warnColor }} />
                          </div>
                          <div className="mono tabular" style={{ fontSize: 10.5, color: 'var(--text-muted)', marginTop: 2 }}>
                            Inode: {u.quota.used_inodes.toLocaleString()} / {u.quota.max_inodes.toLocaleString()}
                          </div>
                        </div>
                      ) : (
                        <span className="mono" style={{ color: 'var(--text-muted)' }}>{t('directory.unlimited')}</span>
                      )}
                    </td>
                    <td>
                      <span className={`badge ${u.status === 'active' ? 'badge-ok' : 'badge-spark'}`}>
                        <span className={`dot ${u.status === 'active' ? 'dot-ok' : 'dot-warn'}`} />
                        {t(`directory.${u.status}`, u.status)}
                      </span>
                    </td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 5 }}>
                        {manageable && (
                          <>
                            <button type="button" className="btn" onClick={() => onImpersonate(u.id)}>
                              <LogIn size={12} />
                              {t('accounts.impersonate')}
                            </button>
                            <RowActions name={u.username}>
                              <button type="button" className="btn" onClick={() => openEditUser(u)} title={t('common.edit')}>
                                <Pencil size={14} />{t('common.edit')}
                              </button>
                              <button type="button" className="btn" onClick={() => void toggleSuspend(u)}>
                                {u.status === 'active' ? <PauseCircle size={12} /> : <PlayCircle size={12} />}
                                {u.status === 'active' ? t('accounts.suspend') : t('accounts.unsuspend')}
                              </button>
                              <button
                                type="button"
                                className="btn btn-icon btn-danger-ghost"
                                onClick={() => setDeleteUser(u)}
                                title={t('common.delete')}
                              >
                                <Trash2 size={14} />{t('common.delete')}
                              </button>
                            </RowActions>
                          </>
                        )}
                        <button type="button" className="btn btn-icon" title={t('services.inspect')} onClick={() => setInspectUser(u)}>
                          <Eye size={12} />
                        </button>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>

      {/* Provisioning Modal (Unified Centered Dialog) */}
      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title={t('accounts.newAccount')}
        subtitle={t('accounts.subtitle')}
        icon={<UserPlus size={16} />}
        size="md"
        footer={
          <>
            <button type="button" className="btn" onClick={() => setCreateOpen(false)}>
              {t('common.cancel')}
            </button>
            <button type="submit" form="create-account-form" className="btn btn-primary" disabled={busy}>
              {t('accounts.createSubmit')}
            </button>
          </>
        }
      >
        <form id="create-account-form" className="form-stack" onSubmit={handleCreate}>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label={t('auth.username')} />
              <input className="input" value={username} onChange={(e) => setUsername(e.target.value)} autoFocus required />
            </label>
            <div className="field">
              <FieldLabel label={t('accounts.colRole')} />
              <Select
                value={currentUser.role === 'reseller' ? 'customer' : role}
                disabled={currentUser.role === 'reseller'}
                onChange={(val) => setRole(val as 'reseller' | 'customer')}
                options={
                  currentUser.role === 'admin'
                    ? [
                        { value: 'customer', label: 'Customer', description: 'Standard hosting account' },
                        { value: 'reseller', label: 'Reseller (Bayi)', description: 'Can provision sub-accounts' },
                      ]
                    : [{ value: 'customer', label: 'Customer' }]
                }
              />
            </div>
          </div>
          <label className="field">
            <FieldLabel label={t('auth.email')} />
            <input className="input" type="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
          </label>
          <label className="field">
            <FieldLabel label={t('auth.password')} />
            <PasswordInput minLength={8} value={password} onChange={(e) => setPassword(e.target.value)} required />
          </label>
          <div className="field">
            <FieldLabel label={t('accounts.colPackage')} tip={t('tips.quotaPolicy')} />
            <Select
              value={packageId}
              onChange={setPackageId}
              options={packages.map((p) => ({
                value: p.id,
                label: p.name,
                description: `${(p.disk_mb / 1024).toFixed(0)} GB Disk · ${p.max_domains} Domain`,
                badge: p.quota_policy.toUpperCase(),
              }))}
            />
          </div>
        </form>
      </Modal>

      {/* Edit Account Modal */}
      <Modal
        open={Boolean(editUser)}
        onClose={() => setEditUser(null)}
        title={editUser ? `${t('common.edit')}: ${editUser.username}` : ''}
        subtitle={t('accounts.subtitle')}
        icon={<Pencil size={16} />}
        size="md"
        footer={
          <>
            <button type="button" className="btn" onClick={() => setEditUser(null)}>
              {t('common.cancel')}
            </button>
            <button type="submit" form="edit-account-form" className="btn btn-primary" disabled={busy}>
              {t('common.save')}
            </button>
          </>
        }
      >
        <form id="edit-account-form" className="form-stack" onSubmit={handleUpdateUser}>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label={t('auth.email')} />
              <input className="input" type="email" value={editEmail} onChange={(e) => setEditEmail(e.target.value)} required />
            </label>
            <div className="field">
              <FieldLabel label={t('accounts.colRole')} />
              <Select
                value={editRole}
                disabled={currentUser.role !== 'admin'}
                onChange={(val) => setEditRole(val as 'reseller' | 'customer')}
                options={[
                  { value: 'customer', label: 'Customer' },
                  { value: 'reseller', label: 'Reseller (Bayi)' },
                ]}
              />
            </div>
          </div>
          <label className="field">
            <FieldLabel label={`${t('auth.password')} (optional)`} />
            <PasswordInput minLength={8} placeholder="Boş bırakırsanız değişmez" value={editPass} onChange={(e) => setEditPass(e.target.value)} />
          </label>
          <div className="field">
            <FieldLabel label={t('accounts.colPackage')} tip={t('tips.quotaPolicy')} />
            <Select
              value={editPkg}
              onChange={setEditPkg}
              options={packages.map((p) => ({
                value: p.id,
                label: p.name,
                description: `${(p.disk_mb / 1024).toFixed(0)} GB Disk · ${p.max_domains} Domain`,
                badge: p.quota_policy.toUpperCase(),
              }))}
            />
          </div>
        </form>
      </Modal>

      <ConfirmModal
        open={Boolean(deleteUser)}
        message={deleteUser ? t('common.confirmDeleteMsg', { name: deleteUser.username }) : ''}
        busy={busy}
        onCancel={() => setDeleteUser(null)}
        onConfirm={() => void handleDeleteUser()}
      />

      {/* User Detail Slide-Over Drawer */}
      {inspectUser && (
        <div className="backdrop" onClick={() => setInspectUser(null)}>
          <div className="drawer" onClick={(e) => e.stopPropagation()}>
            <div className="section-head">
              <div>
                <h3 style={{ margin: 0 }}>{inspectUser.username}</h3>
                <div className="mono" style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  {inspectUser.email} · {inspectUser.role}
                </div>
              </div>
              <button type="button" className="btn btn-icon" onClick={() => setInspectUser(null)}>
                <X size={14} />
              </button>
            </div>

            {inspectUser.quota && (
              <div className="card" style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                <div className="section-title" style={{ marginBottom: 4 }}>{t('accounts.colQuota')}</div>
                <div className="kv-row">
                  <span>Disk</span>
                  <span className="mono tabular">{inspectUser.quota.used_disk_mb} / {inspectUser.quota.disk_mb} MB</span>
                </div>
                <div className="kv-row">
                  <span>Bandwidth</span>
                  <span className="mono tabular">{inspectUser.quota.used_bandwidth_mb} / {inspectUser.quota.bandwidth_mb} MB</span>
                </div>
                <div className="kv-row">
                  <span>Inodes</span>
                  <span className="mono tabular">{inspectUser.quota.used_inodes.toLocaleString()} / {inspectUser.quota.max_inodes.toLocaleString()}</span>
                </div>
                <div className="kv-row">
                  <span>Domains</span>
                  <span className="mono tabular">{inspectUser.quota.used_domains} / {inspectUser.quota.max_domains}</span>
                </div>
                <div className="kv-row">
                  <span>Databases</span>
                  <span className="mono tabular">{inspectUser.quota.used_databases} / {inspectUser.quota.max_databases}</span>
                </div>
                <div className="kv-row">
                  <span>Mailboxes</span>
                  <span className="mono tabular">{inspectUser.quota.used_mailboxes} / {inspectUser.quota.max_mailboxes}</span>
                </div>
              </div>
            )}

            {inspectUser.branding?.brand_name && (
              <div className="card" style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <div className="section-title">White-Label</div>
                <div className="kv-row"><span>Brand</span><strong>{inspectUser.branding.brand_name}</strong></div>
                <div className="kv-row"><span>NS1</span><span className="mono">{inspectUser.branding.ns1 || '—'}</span></div>
                <div className="kv-row"><span>NS2</span><span className="mono">{inspectUser.branding.ns2 || '—'}</span></div>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
