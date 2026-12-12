import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { RotateCcw } from 'lucide-react';
import { ConfirmModal } from './UI';

type Props = {
  id: string;
  version: string;
  refresh: () => Promise<void>;
  notify: (message: string) => void;
};

export function GitRollback({ id, version, refresh, notify }: Props) {
  const { t } = useTranslation();
  const [pending, setPending] = useState('');
  const [busy, setBusy] = useState(false);
  async function rollback() {
    if (busy || !pending) return;
    setBusy(true);
    try {
      const response = await fetch(`/api/v1/git-deploys/${id}/rollback`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ version: pending }),
      });
      notify(t(response.ok ? 'eco.reverted' : 'eco.rollbackBlocked'));
    } catch {
      notify(t('eco.rollbackUnknown'));
    } finally {
      setPending('');
      setBusy(false);
      void refresh().catch(() => notify(t('eco.rollbackUnknown')));
    }
  }
  return (
    <>
      <button type="button" className="btn" disabled={busy} onClick={() => setPending(version)}>
        <RotateCcw size={12} /> {t('eco.rollback')}
      </button>
      <ConfirmModal
        open={!!pending}
        title={t('eco.rollback')}
        message={t('eco.rollbackHint')}
        confirmLabel={t('eco.rollback')}
        busy={busy}
        onCancel={() => setPending('')}
        onConfirm={() => void rollback()}
      />
    </>
  );
}
