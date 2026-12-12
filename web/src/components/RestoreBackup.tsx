import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { RotateCcw } from 'lucide-react';
import { Modal } from './UI';

interface Props {
  backup: { id: string; snapshot_id: string; scope: string; created_at: string };
  domain: { id: string; name: string };
  refresh: () => Promise<unknown>;
  disabled?: boolean;
}

export function RestoreBackup({ backup, domain, refresh, disabled }: Props) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [result, setResult] = useState<{
    restored_files: number;
    imported_sql: string[];
    pending_sql: string[];
    safety_snapshot?: string;
  }>();
  const close = () => {
    if (!busy) setOpen(false);
  };
  async function restore() {
    if (busy) return;
    setBusy(true);
    setError('');
    try {
      const res = await fetch(`/api/v1/backups/${backup.id}/restore`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ domain_id: domain.id }),
      });
      const data = await res.json();
      if (!res.ok || !data.restore) throw new Error(data.error || t('restore.error'));
      setResult(data.restore);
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
          subtitle={domain.name}
          icon={<RotateCcw size={16} />}
          footer={
            <>
              <button className="btn" type="button" disabled={busy} onClick={close}>
                {t(result ? 'common.close' : 'common.cancel')}
              </button>
              {!result && (
                <button type="button" className="btn btn-primary" disabled={busy} onClick={restore}>
                  {t(busy ? 'restore.busy' : 'restore.action')}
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
                {backup.scope !== 'database' && <div>{t('restore.warning', { name: domain.name })}</div>}
                {backup.scope !== 'files' && <div>{t('restore.sql')}</div>}
              </>
            )}
            {error && <div role="alert">{error}</div>}
          </div>
        </Modal>
      )}
    </>
  );
}
