import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Globe, Loader2, RefreshCw, Terminal } from 'lucide-react';
import { api } from '../api';
import { Modal, ToggleSwitch } from './UI';

export interface SiteRouterStatus {
  running: boolean;
  listen_host: string;
  listen_port: number;
  listen_addr: string;
  target_url: string;
  requests_served: number;
  last_error?: string;
}

interface Props {
  isAdmin: boolean;
  onToast: (msg: string) => void;
  onChanged?: () => void;
}

export function SiteRouterControl({ isAdmin, onToast, onChanged }: Props) {
  const { t } = useTranslation();
  const [status, setStatus] = useState<SiteRouterStatus | null>(null);
  const [port, setPort] = useState(8088);
  const [busy, setBusy] = useState(false);
  const [logsOpen, setLogsOpen] = useState(false);
  const [logs, setLogs] = useState<string[]>([]);

  const load = useCallback(async () => {
    try {
      const res = await api<{ router: SiteRouterStatus }>('/api/v1/webstack/router/status');
      setStatus(res.router);
      if (res.router.listen_port > 0) setPort(res.router.listen_port);
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const toggle = async (enable: boolean) => {
    setBusy(true);
    try {
      const res = await api<{ router: SiteRouterStatus; synced_tunnels: number }>('/api/v1/webstack/router/toggle', {
        method: 'POST',
        body: JSON.stringify({ enabled: enable, port, sync_tunnels: true }),
      });
      setStatus(res.router);
      onToast(
        enable
          ? t('cf.routerStartedOk', { addr: res.router.listen_addr, synced: res.synced_tunnels })
          : t('cf.routerStoppedOk'),
      );
      onChanged?.();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Error');
    } finally {
      setBusy(false);
    }
  };

  const openLogs = async () => {
    try {
      const res = await api<{ logs: string[] }>('/api/v1/webstack/router/logs');
      setLogs(res.logs || []);
      setLogsOpen(true);
    } catch {
      // ignore
    }
  };

  const running = Boolean(status?.running);

  return (
    <>
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          flexWrap: 'wrap',
          gap: 12,
          padding: '12px 14px',
          borderRadius: 9,
          border: `1px solid ${running ? 'rgba(16,185,129,0.4)' : 'var(--border-subtle)'}`,
          background: running ? 'var(--status-ok-soft)' : 'var(--bg-canvas)',
        }}
      >
        <div style={{ display: 'flex', flexDirection: 'column', gap: 4, flex: 1, minWidth: 240 }}>
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
            <Globe size={14} color={running ? 'var(--status-ok)' : 'var(--accent-primary)'} />
            <strong style={{ fontSize: 13 }}>{t('cf.routerTitle')}</strong>
            <span className={`badge mono ${running ? 'badge-ok' : ''}`} style={{ fontSize: 10.5 }}>
              <span className={`dot ${running ? 'dot-ok dot-pulse' : 'dot-stopped'}`} />
              {running ? `${t('cf.routerRunning')} (${status?.listen_addr})` : t('cf.routerStopped')}
            </span>
            {running && (
              <span className="badge mono tabular" style={{ fontSize: 10.5 }}>
                {t('cf.routerHits', { count: status?.requests_served ?? 0 })}
              </span>
            )}
          </div>
          <div style={{ fontSize: 11.5, color: 'var(--text-secondary)', lineHeight: 1.45 }}>
            {t('cf.routerSub')}
          </div>
        </div>

        <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
          <label style={{ display: 'inline-flex', alignItems: 'center', gap: 6, fontSize: 12, color: 'var(--text-secondary)' }}>
            <span>{t('cf.routerPort')}:</span>
            <input
              type="number"
              className="input input-sm mono"
              style={{ width: 82 }}
              value={port}
              disabled={!isAdmin || running || busy}
              onChange={(e) => setPort(Number(e.target.value))}
            />
          </label>
          <button type="button" className="btn" onClick={() => void openLogs()}>
            <Terminal size={12} /> {t('cf.routerLogsBtn')}
          </button>
          <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
            {busy && <Loader2 size={13} className="t-spin" color="var(--accent-primary)" />}
            <span style={{ fontSize: 12.5, fontWeight: 500 }}>{t('cf.routerToggleLabel')}</span>
            <ToggleSwitch
              checked={running}
              disabled={!isAdmin || busy}
              onChange={(v) => void toggle(v)}
              ariaLabel="Toggle TulparOS Live Web Server"
            />
          </div>
        </div>
      </div>

      <Modal
        open={logsOpen}
        onClose={() => setLogsOpen(false)}
        size="lg"
        title={t('cf.routerTitle')}
        subtitle={status?.target_url || 'http://127.0.0.1:8088'}
        icon={<Terminal size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => void openLogs()}>
              <RefreshCw size={12} /> {t('topbar.refresh')}
            </button>
            <button type="button" className="btn btn-primary" onClick={() => setLogsOpen(false)}>
              {t('drawer.close')}
            </button>
          </>
        }
      >
        <pre className="log-box mono" style={{ margin: 0, maxHeight: 360 }}>
          {logs.join('\n')}
        </pre>
      </Modal>
    </>
  );
}
