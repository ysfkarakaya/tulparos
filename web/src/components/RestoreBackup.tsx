import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { RotateCcw, Folder, FileText, Database, CheckCircle2 } from 'lucide-react';
import { Modal, Select } from './UI';

type Entry = { path: string; size: number; exists: boolean };
type Target = { id: string; name: string };
interface Props {
  backup: { id: string; snapshot_id: string; scope: string; created_at: string };
  domain: { id: string; name: string };
  refresh: () => Promise<unknown>;
  disabled?: boolean;
}

export function RestoreBackup({ backup, domain, refresh, disabled }: Props) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [restoring, setBusy] = useState(false);
  const [drilling, setDrilling] = useState(false);
  const busy = restoring || drilling;
  const [targets, setTargets] = useState<Target[]>([]);
  const [target, setTarget] = useState(domain.id);
  const [items, setItems] = useState<Entry[]>();
  const [mode, setMode] = useState<'all' | 'files' | 'database' | 'selected'>('all');
  const [paths, setPaths] = useState<string[]>([]);
  const [query, setQuery] = useState('');
  const [limit, setLimit] = useState(80);
  const [confirmed, setConfirmed] = useState(false);
  const [inspecting, setInspecting] = useState(false);
  const dest = targets.find((x) => x.id === target) || domain;
  const entries = items || [];
  const folders = new Set<string>();
  for (const e of entries) {
    const parts = e.path.split('/');
    for (let i = 2; i < parts.length; i++) folders.add(parts.slice(0, i).join('/') + '/');
  }
  const chosen = new Set(paths);
  const included = (name: string) => {
    if (chosen.has(name)) return true;
    const parts = name.split('/');
    return parts.some((_, i) => i >= 2 && chosen.has(parts.slice(0, i).join('/') + '/'));
  };
  function toggle(name: string) {
    setPaths((old) =>
      old.includes(name)
        ? old.filter((p) => p !== name)
        : [...old.filter((p) => !name.endsWith('/') || !p.startsWith(name)), name],
    );
    setConfirmed(false);
  }
  const selected = entries.filter(
    (e) =>
      mode === 'all' ||
      (mode === 'selected'
        ? included(e.path)
        : e.path.startsWith(mode === 'database' ? 'databases/' : 'files/')),
  );
  const numFiles = selected.filter((e) => e.path.startsWith('files/')).length;
  const rows = [
    ...Array.from(folders)
      .sort()
      .map((path) => ({ path, size: 0, exists: false })),
    ...entries,
  ].filter(
    (e) =>
      e.path.toLowerCase().includes(query.trim().toLowerCase()) &&
      (mode === 'all' ||
        mode === 'selected' ||
        e.path.startsWith(mode === 'database' ? 'databases/' : 'files/')),
  );
  const [error, setError] = useState('');
  const [result, setResult] = useState<{
    restored_files: number;
    imported_sql: string[];
    pending_sql: string[];
    safety_snapshot?: string;
  }>();
  const close = () => {
    if (!busy && !inspecting) setOpen(false);
  };
  const [drill, setDrill] = useState('');
  async function rehearse() {
    setDrilling(true);
    setConfirmed(false);
    setError('');
    setDrill(t('archive.running'));
    try {
      const res = await fetch(`/api/v1/backups/${backup.id}/rehearse`, { method: 'POST' });
      if (!res.ok) throw new Error();
      const data = await res.json();
      setDrill(t('archive.report', { files: data.files, sql: data.sql_files }));
    } catch {
      setDrill('');
      setError(t('archive.failed'));
    } finally {
      setDrilling(false);
    }
  }
  async function inspect(id: string) {
    setDrill('');
    setTarget(id);
    setItems(undefined);
    setPaths([]);
    setConfirmed(false);
    setMode('all');
    setQuery('');
    setLimit(80);
    setInspecting(true);
    setError('');
    try {
      const res = await fetch(`/api/v1/backups/${backup.id}/inspect`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ domain_id: id }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || t('restore.error'));
      setItems(data.entries);
    } catch (e) {
      setError(e instanceof Error ? e.message : t('restore.error'));
    } finally {
      setInspecting(false);
    }
  }
  async function restore() {
    if (busy || inspecting || !confirmed || !selected.length) return;
    setBusy(true);
    setError('');
    try {
      const res = await fetch(`/api/v1/backups/${backup.id}/restore`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ domain_id: target, mode, paths: mode === 'selected' ? paths : undefined }),
      });
      const data = await res.json();
      if (!res.ok || !data.restore) throw new Error(data.error || t('restore.error'));
      setResult(data.restore);
      setItems(undefined);
      void refresh().catch(() => setError(t('restore.reload')));
    } catch (e) {
      setError(e instanceof Error ? e.message : t('restore.error'));
    } finally {
      setBusy(false);
    }
  }
  return (
    <>
      <button
        type="button"
        className="btn"
        disabled={disabled || busy}
        onClick={() => {
          setResult(undefined);
          setError('');
          setOpen(true);
          setTargets([domain]);
          void fetch('/api/v1/domains')
            .then((r) => (r.ok ? r.json() : null))
            .then((data) => {
              if (data?.domains?.length) setTargets(data.domains);
            })
            .catch(() => {});
          void inspect(domain.id);
        }}
      >
        <RotateCcw size={14} />
        {t('restore.action')}
      </button>
      {open && (
        <Modal
          open
          onClose={close}
          title={t(result ? 'restore.result' : 'restore.action')}
          size="lg"
          subtitle={dest.name}
          icon={<RotateCcw size={16} />}
          footer={
            <>
              <button className="btn" type="button" disabled={busy || inspecting} onClick={close}>
                {t(result ? 'common.close' : 'common.cancel')}
              </button>
              {!result && (
                <button
                  type="button"
                  className="btn btn-primary"
                  disabled={busy || inspecting || !confirmed || !selected.length}
                  onClick={restore}
                >
                  {t(restoring ? 'restore.busy' : 'restore.action')}
                </button>
              )}
            </>
          }
        >
          <div className="form-stack" style={{ overflowWrap: 'anywhere' }}>
            <strong>
              #{backup.snapshot_id} · {backup.scope} · {backup.created_at}
            </strong>
            {result ? (
              <>
                <div role="status">
                  {t('restore.counts', { files: result.restored_files, sql: result.imported_sql.length })}
                </div>
                {result.imported_sql.length > 0 && <div>{result.imported_sql.join(', ')}</div>}
                {result.safety_snapshot && <div>{t('restore.saved')}</div>}
                {result.pending_sql.length > 0 && (
                  <div role="alert" style={{ color: 'var(--status-warn)' }}>
                    {t('restore.pending')} {result.pending_sql.join(', ')}
                  </div>
                )}
              </>
            ) : (
              <>
                <div className="restore-target">
                  <strong>{t('archive.target')}</strong>
                  <Select
                    value={target}
                    disabled={busy || inspecting}
                    onChange={(id) => void inspect(id)}
                    options={targets.map((d) => ({ value: d.id, label: d.name }))}
                  />
                </div>
                {inspecting && <div role="status">{t('archive.inspecting')}</div>}
                {items && (
                  <>
                    <div className="restore-filter">
                      {(['all', 'files', 'database', 'selected'] as const).map((k) => (
                        <button
                          key={k}
                          className={'tab-btn ' + (mode === k ? 'active' : '')}
                          disabled={busy}
                          type="button"
                          aria-pressed={mode === k}
                          onClick={() => {
                            setMode(k);
                            setLimit(80);
                            setConfirmed(false);
                            setQuery('');
                          }}
                        >
                          {t('archive.' + k)}
                        </button>
                      ))}
                    </div>
                    {mode === 'selected' && (
                      <input
                        className="input"
                        type="search"
                        value={query}
                        disabled={busy}
                        placeholder={t('archive.search')}
                        onChange={(e) => {
                          setQuery(e.target.value);
                          setLimit(80);
                        }}
                      />
                    )}
                    <div className="restore-list">
                      {rows.slice(0, limit).map((e) => {
                        const folder = e.path.endsWith('/');
                        const Icon = folder ? Folder : e.path.startsWith('databases/') ? Database : FileText;
                        return (
                          <label key={e.path}>
                            {mode === 'selected' && (
                              <input
                                type="checkbox"
                                aria-label={e.path}
                                checked={included(e.path)}
                                disabled={busy || (!chosen.has(e.path) && included(e.path))}
                                onChange={() => toggle(e.path)}
                              />
                            )}
                            <Icon size={15} />
                            <span>{e.path.replace(/^files\//, '')}</span>
                            {e.exists && <small>{t('archive.replace')}</small>}
                            {!folder && (
                              <small>
                                {e.size < 1024
                                  ? e.size + ' B'
                                  : (e.size / 1024).toLocaleString(undefined, { maximumFractionDigits: 1 }) +
                                    ' KB'}
                              </small>
                            )}
                          </label>
                        );
                      })}
                      {!rows.length && <div>{t('common.emptyList')}</div>}
                      {rows.length > limit && (
                        <button type="button" className="btn" onClick={() => setLimit((n) => n + 80)}>
                          {t('archive.more')}
                        </button>
                      )}
                    </div>
                    <div className="restore-summary">
                      <CheckCircle2 size={15} />
                      {t('archive.summary', {
                        count: selected.length,
                        conflicts: selected.filter((f) => f.exists).length,
                      })}
                    </div>
                    <div className="restore-drill">
                      <button type="button" className="btn" disabled={busy} onClick={rehearse}>
                        {t('archive.drill')}
                      </button>
                      <small aria-live="polite">{drill || t('archive.hint')}</small>
                    </div>
                    {numFiles > 0 && <div>{t('restore.warning', { name: dest.name })}</div>}
                    {selected.length > numFiles && <div>{t('restore.sql')}</div>}
                    <label>
                      <input
                        type="checkbox"
                        disabled={busy || !selected.length}
                        checked={confirmed}
                        onChange={(e) => setConfirmed(e.target.checked)}
                      />{' '}
                      {t('archive.confirm', { name: dest.name })}
                    </label>
                  </>
                )}
              </>
            )}
            {error && <div role="alert">{error}</div>}
          </div>
        </Modal>
      )}
    </>
  );
}
