import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  CheckCircle2,
  Cpu,
  Download,
  RefreshCw,
  Sliders,
  Star,
  Trash2,
  ArrowUpCircle,
} from 'lucide-react';
import { api } from '../api';
import type { RuntimeVersion, User } from '../types';
import { FieldLabel, InfoTip, Modal, Select, ToggleSwitch } from './UI';

interface Props {
  me: User;
  onToast: (msg: string) => void;
}

const ENGINE_LABEL: Record<string, string> = {
  php: 'PHP',
  node: 'Node.js',
  python: 'Python',
};

export function RuntimesView({ me, onToast }: Props) {
  const { t } = useTranslation();
  const [runtimes, setRuntimes] = useState<RuntimeVersion[]>([]);
  const [filter, setFilter] = useState<'all' | 'php' | 'node' | 'python'>('all');
  const [checking, setChecking] = useState(false);
  const [busyId, setBusyId] = useState<string | null>(null);

  // php.ini settings modal state
  const [editing, setEditing] = useState<RuntimeVersion | null>(null);
  const [memLimit, setMemLimit] = useState('256M');
  const [uploadMax, setUploadMax] = useState('64M');
  const [maxExec, setMaxExec] = useState(60);
  const [autoUpd, setAutoUpd] = useState(true);

  const isAdmin = me.role === 'admin';

  const load = useCallback(async () => {
    try {
      const r = await api<{ runtimes: RuntimeVersion[] }>('/api/v1/runtimes');
      setRuntimes(r.runtimes || []);
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Failed to load runtimes');
    }
  }, [onToast]);

  useEffect(() => {
    void load();
  }, [load]);

  const filtered = useMemo(
    () => (filter === 'all' ? runtimes : runtimes.filter((r) => r.engine === filter)),
    [runtimes, filter],
  );

  const counts = useMemo(() => {
    const installed = runtimes.filter((r) => r.status !== 'available').length;
    const available = runtimes.filter((r) => r.status === 'available').length;
    const updates = runtimes.filter((r) => r.status === 'update_available').length;
    const auto = runtimes.filter((r) => r.auto_update && r.status !== 'available').length;
    return { installed, available, updates, auto };
  }, [runtimes]);

  const checkUpdates = async () => {
    setChecking(true);
    try {
      const res = await api<{ auto_updated: string[]; runtimes: RuntimeVersion[] }>(
        '/api/v1/runtimes/check-updates',
        { method: 'POST' },
      );
      setRuntimes(res.runtimes || []);
      if (res.auto_updated && res.auto_updated.length > 0) {
        onToast(t('runtimes.autoUpdatedMsg', { items: res.auto_updated.join(', ') }));
      } else {
        onToast(t('runtimes.checkedOk'));
      }
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setChecking(false);
    }
  };

  const installOrUpdate = async (rt: RuntimeVersion) => {
    setBusyId(rt.id);
    try {
      await api(`/api/v1/runtimes/${rt.id}/install`, { method: 'POST' });
      onToast(t('runtimes.installedOk', { name: `${ENGINE_LABEL[rt.engine]} ${rt.latest_version}` }));
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setBusyId(null);
    }
  };

  const setDefault = async (rt: RuntimeVersion) => {
    setBusyId(rt.id);
    try {
      await api(`/api/v1/runtimes/${rt.id}/default`, { method: 'POST' });
      onToast(t('runtimes.defaultOk', { name: `${ENGINE_LABEL[rt.engine]} ${rt.channel}` }));
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setBusyId(null);
    }
  };

  const uninstall = async (rt: RuntimeVersion) => {
    setBusyId(rt.id);
    try {
      await api(`/api/v1/runtimes/${rt.id}`, { method: 'DELETE' });
      onToast(t('runtimes.uninstalledOk', { name: `${ENGINE_LABEL[rt.engine]} ${rt.channel}` }));
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setBusyId(null);
    }
  };

  const toggleAutoUpdate = async (rt: RuntimeVersion, next: boolean) => {
    setBusyId(rt.id);
    try {
      await api(`/api/v1/runtimes/${rt.id}`, {
        method: 'PATCH',
        body: JSON.stringify({
          auto_update: next,
          memory_limit: rt.memory_limit,
          upload_max_filesize: rt.upload_max_filesize,
          max_execution_time: rt.max_execution_time,
        }),
      });
      setRuntimes((prev) => prev.map((item) => (item.id === rt.id ? { ...item, auto_update: next } : item)));
      onToast(t('runtimes.settingsSaved', { name: `${ENGINE_LABEL[rt.engine]} ${rt.channel}` }));
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setBusyId(null);
    }
  };

  const openPhpModal = (rt: RuntimeVersion) => {
    setEditing(rt);
    setMemLimit(rt.memory_limit || '256M');
    setUploadMax(rt.upload_max_filesize || '64M');
    setMaxExec(rt.max_execution_time || 60);
    setAutoUpd(rt.auto_update);
  };

  const savePhpSettings = async () => {
    if (!editing) return;
    setBusyId(editing.id);
    try {
      await api(`/api/v1/runtimes/${editing.id}`, {
        method: 'PATCH',
        body: JSON.stringify({
          auto_update: autoUpd,
          memory_limit: memLimit,
          upload_max_filesize: uploadMax,
          max_execution_time: Number(maxExec) || 60,
        }),
      });
      onToast(t('runtimes.settingsSaved', { name: `${ENGINE_LABEL[editing.engine]} ${editing.channel}` }));
      setEditing(null);
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10 }}>
        <div>
          <h2 style={{ margin: 0, fontSize: 16, fontWeight: 600, display: 'inline-flex', alignItems: 'center', gap: 7 }}>
            <Cpu size={16} style={{ color: 'var(--accent-primary)' }} />
            <span>{t('runtimes.title')}</span>
            <InfoTip text={t('tips.runtimeVersion')} />
          </h2>
          <p style={{ margin: '3px 0 0', fontSize: 12.5, color: 'var(--text-secondary)' }}>
            {t('runtimes.subtitle')}
          </p>
        </div>
        {isAdmin && (
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => void checkUpdates()}
            disabled={checking}
          >
            <RefreshCw size={13} className={checking ? 'spin' : ''} />
            <span>{checking ? t('runtimes.checking') : t('runtimes.checkUpdates')}</span>
          </button>
        )}
      </div>

      {/* KPI Strip */}
      <div className="rt-kpi-strip">
        <div className="rt-kpi-box">
          <span className="rt-kpi-label">{t('runtimes.kpiInstalled')}</span>
          <span className="rt-kpi-val tabular">{counts.installed}</span>
        </div>
        <div className="rt-kpi-box">
          <span className="rt-kpi-label">{t('runtimes.kpiAvailable')}</span>
          <span className="rt-kpi-val tabular">{counts.available}</span>
        </div>
        <div className="rt-kpi-box">
          <span className="rt-kpi-label">{t('runtimes.kpiUpdates')}</span>
          <span className="rt-kpi-val tabular" style={{ color: counts.updates > 0 ? 'var(--brand-spark)' : 'var(--status-ok)' }}>
            {counts.updates}
          </span>
        </div>
        <div className="rt-kpi-box">
          <span className="rt-kpi-label">
            {t('runtimes.kpiAuto')}
            <InfoTip text={t('tips.autoUpdate')} />
          </span>
          <span className="rt-kpi-val tabular">{counts.auto}</span>
        </div>
      </div>

      {/* Catalog Table */}
      <div className="card data-list">
        <div className="list-tools">
          <div className="tabs filter-tabs">
            {(['all', 'php', 'node', 'python'] as const).map((eng) => (
              <button
                key={eng}
                type="button"
                className={`tab-btn ${filter === eng ? 'active' : ''}`}
                onClick={() => setFilter(eng)}
              >
                {eng === 'all' ? t('runtimes.filterAll') : ENGINE_LABEL[eng]}
              </button>
            ))}
          </div>
          <span className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
            {filtered.length} channels
          </span>
        </div>

        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>{t('runtimes.colVersion')}</th>
                <th>{t('runtimes.colInstalled')}</th>
                <th>{t('runtimes.colStatus')}</th>
                <th>{t('runtimes.colDomains')}</th>
                <th>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
                    {t('runtimes.colAutoUpdate')}
                    <InfoTip text={t('tips.autoUpdate')} />
                  </span>
                </th>
                <th>
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 5 }}>
                    {t('runtimes.colEol')}
                    <InfoTip text={t('tips.eolDate')} />
                  </span>
                </th>
                <th style={{ textAlign: 'right' }}>{t('runtimes.colActions')}</th>
              </tr>
            </thead>
            <tbody>
              {filtered.map((rt) => {
                const isInstalled = rt.status !== 'available';
                const busy = busyId === rt.id;
                return (
                  <tr key={rt.id}>
                    <td>
                      <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                        <span className="badge badge-accent">{ENGINE_LABEL[rt.engine] || rt.engine}</span>
                        <strong className="mono">{rt.channel}</strong>
                        {rt.is_default && (
                          <span className="badge badge-ok" style={{ fontSize: 10.5 }}>
                            <Star size={10} /> {t('common.default')}
                          </span>
                        )}
                      </div>
                    </td>
                    <td className="mono tabular" style={{ fontSize: 12 }}>
                      {isInstalled ? (
                        rt.status === 'update_available' ? (
                          <span>
                            {rt.installed_version}{' '}
                            <span style={{ color: 'var(--brand-spark)', fontWeight: 600 }}>
                              → {rt.latest_version}
                            </span>
                          </span>
                        ) : (
                          <span>{rt.installed_version}</span>
                        )
                      ) : (
                        <span style={{ color: 'var(--text-muted)' }}>— / {rt.latest_version}</span>
                      )}
                    </td>
                    <td>
                      {rt.status === 'installed' && (
                        <span className="badge badge-ok">
                          <CheckCircle2 size={11} /> {t('common.installed')}
                        </span>
                      )}
                      {rt.status === 'update_available' && (
                        <span className="badge badge-spark">
                          <ArrowUpCircle size={11} /> {t('common.updateAvailable')}
                        </span>
                      )}
                      {rt.status === 'available' && (
                        <span className="badge">{t('common.available')}</span>
                      )}
                    </td>
                    <td className="mono tabular">{rt.domains_using}</td>
                    <td>
                      <ToggleSwitch
                        checked={rt.auto_update}
                        disabled={!isAdmin || busy}
                        ariaLabel={`${rt.id} auto update`}
                        onChange={(next) => void toggleAutoUpdate(rt, next)}
                      />
                    </td>
                    <td className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                      {rt.eol_date || '—'}
                    </td>
                    <td style={{ textAlign: 'right' }}>
                      <div style={{ display: 'inline-flex', gap: 6, justifyContent: 'flex-end', flexWrap: 'wrap' }}>
                        {isAdmin && rt.status === 'available' && (
                          <button
                            type="button"
                            className="btn btn-primary"
                            style={{ padding: '4px 10px', fontSize: 12 }}
                            disabled={busy}
                            onClick={() => void installOrUpdate(rt)}
                          >
                            <Download size={12} /> {t('runtimes.install')}
                          </button>
                        )}
                        {isAdmin && rt.status === 'update_available' && (
                          <button
                            type="button"
                            className="btn btn-primary"
                            style={{ padding: '4px 10px', fontSize: 12 }}
                            disabled={busy}
                            onClick={() => void installOrUpdate(rt)}
                          >
                            <ArrowUpCircle size={12} /> {t('runtimes.update')}
                          </button>
                        )}
                        {isAdmin && isInstalled && !rt.is_default && (
                          <button
                            type="button"
                            className="btn"
                            style={{ padding: '4px 9px', fontSize: 12 }}
                            disabled={busy}
                            onClick={() => void setDefault(rt)}
                          >
                            <Star size={12} /> {t('runtimes.setDefault')}
                          </button>
                        )}
                        {isAdmin && isInstalled && rt.engine === 'php' && (
                          <button
                            type="button"
                            className="btn"
                            style={{ padding: '4px 9px', fontSize: 12 }}
                            onClick={() => openPhpModal(rt)}
                          >
                            <Sliders size={12} /> {t('runtimes.settings')}
                          </button>
                        )}
                        {isAdmin && isInstalled && !rt.is_default && (
                          <button
                            type="button"
                            className="btn btn-icon"
                            title={t('runtimes.uninstall')}
                            disabled={busy || rt.domains_using > 0}
                            onClick={() => void uninstall(rt)}
                          >
                            <Trash2 size={13} />
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </div>

      {/* php.ini Configuration Modal */}
      <Modal
        open={Boolean(editing)}
        onClose={() => setEditing(null)}
        title={editing ? `${t('runtimes.modalTitle')} — PHP ${editing.channel}` : ''}
        subtitle={t('runtimes.modalSub')}
        icon={<Sliders size={16} />}
        size="md"
        footer={
          <>
            <button type="button" className="btn" onClick={() => setEditing(null)}>
              {t('common.cancel')}
            </button>
            <button
              type="button"
              className="btn btn-primary"
              disabled={busyId === editing?.id}
              onClick={() => void savePhpSettings()}
            >
              {t('common.save')}
            </button>
          </>
        }
      >
        <div className="form-grid-2">
          <div className="field">
            <FieldLabel label={t('runtimes.memoryLimit')} tip={t('tips.phpMemory')} />
            <Select
              mono
              value={memLimit}
              onChange={setMemLimit}
              options={[
                { value: '128M', label: '128M', description: 'Lightweight apps' },
                { value: '256M', label: '256M', description: 'WordPress / Standard' },
                { value: '512M', label: '512M', description: 'WooCommerce / Heavy' },
                { value: '1024M', label: '1024M', badge: '1 GB' },
              ]}
            />
          </div>
          <div className="field">
            <FieldLabel label={t('runtimes.uploadMax')} tip={t('tips.phpUpload')} />
            <Select
              mono
              value={uploadMax}
              onChange={setUploadMax}
              options={[
                { value: '16M', label: '16M' },
                { value: '64M', label: '64M' },
                { value: '128M', label: '128M' },
                { value: '256M', label: '256M' },
                { value: '512M', label: '512M' },
              ]}
            />
          </div>
        </div>

        <label className="field">
          <FieldLabel label={t('runtimes.maxExec')} tip={t('tips.phpExec')} />
          <input
            className="input mono"
            type="number"
            min={10}
            max={3600}
            value={maxExec}
            onChange={(e) => setMaxExec(Number(e.target.value))}
          />
        </label>

        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: 12,
            padding: '10px 12px',
            borderRadius: 8,
            border: '1px solid var(--border-subtle)',
            background: 'var(--bg-canvas)',
          }}
        >
          <FieldLabel label={t('runtimes.autoUpdateToggle')} tip={t('tips.autoUpdate')} />
          <ToggleSwitch checked={autoUpd} onChange={setAutoUpd} ariaLabel="Auto update toggle" />
        </div>
      </Modal>
    </div>
  );
}
