import { useTranslation } from 'react-i18next';
import { useCallback, useEffect, useState } from 'react';
import {
  Activity,
  Ban,
  BarChart3,
  Clock,
  Cpu,
  Database,
  Download,
  Loader2,
  Package,
  Play,
  Plus,
  RefreshCw,
  Rocket,
  ShieldCheck,
  Square,
  Terminal,
  Trash2,
  Upload,
} from 'lucide-react';
import type { DomainItem } from '../types';
import { FieldLabel, Modal, PasswordInput, Select, ToggleSwitch } from './UI';

// =========================================================================
// 1. BUILT-IN SQL DATABASE EXPLORER MODAL
// =========================================================================

interface DBQueryResult {
  connected: boolean;
  engine: string;
  db_name: string;
  columns: string[];
  rows: string[][];
  row_count: number;
  duration_ms: number;
  message?: string;
}

export function SQLExplorerModal({
  db,
  onClose,
  onToast,
}: {
  db: { id: string; db_name: string; engine: string } | null;
  onClose: () => void;
  onToast: (msg: string) => void;
}) {
  const { t } = useTranslation();
  const [failure, setFailure] = useState('');
  const [tables, setTables] = useState<string[]>([]);
  const [query, setQuery] = useState('SHOW TABLES;');
  const [result, setResult] = useState<DBQueryResult | null>(null);
  const [busy, setBusy] = useState(false);
  const [importSQL, setImportSQL] = useState('');
  const [showImport, setShowImport] = useState(false);

  const loadTables = useCallback(async () => {
    if (!db) return;
    setFailure('');
    setBusy(true);
    try {
      const res = await fetch(`/api/v1/databases/${db.id}/tables`);
      if (!res.ok) throw new Error();
      const d = (await res.json()) as { result: DBQueryResult };
      setResult(d.result);
      setTables((d.result.rows || []).map((r) => r[0]).filter(Boolean));
    } catch {
      setFailure(t('dbPanel.sqlError'));
    } finally {
      setBusy(false);
    }
  }, [db, t]);

  useEffect(() => {
    if (db) {
      setQuery(db.engine === 'postgresql' ? "SELECT tablename FROM pg_tables WHERE schemaname='public';" : 'SHOW TABLES;');
      setShowImport(false);
      void loadTables();
    }
  }, [db, loadTables]);

  const runQuery = async (sqlText?: string) => {
    if (!db) return;
    const q = (sqlText ?? query).trim();
    if (busy || !q || showImport) return;
    setResult(null);
    setFailure('');
    setBusy(true);
    try {
      const res = await fetch(`/api/v1/databases/${db.id}/query`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ query: q }),
      });
      const d = (await res.json()) as { result?: DBQueryResult; error?: string };
      if (!res.ok) {
        setFailure(d.error || t('dbPanel.sqlError'));
        return;
      }
      if (d.result) setResult(d.result);
    } catch {
      setFailure(t('dbPanel.sqlError'));
    } finally {
      setBusy(false);
    }
  };

  const runImport = async () => {
    if (!db || !importSQL.trim()) return;
    setFailure('');
    setBusy(true);
    try {
      const res = await fetch(`/api/v1/databases/${db.id}/import`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ sql: importSQL }),
      });
      const d = (await res.json()) as { error?: string };
      if (!res.ok) {
        setFailure(d.error || t('dbPanel.sqlError'));
        return;
      }
      onToast(t('dbPanel.imported'));
      setImportSQL('');
      setShowImport(false);
      await loadTables();
    } catch {
      setFailure(t('dbPanel.sqlError'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open={Boolean(db)}
      onClose={onClose}
      title={db ? `${t('dbPanel.sql')} — ${db.db_name} (${db.engine})` : ''}
      subtitle={t('dbPanel.sqlNote')}
      icon={<Database size={16} />}
      size="lg"
      footer={
        db && (
          <>
            <a href={`/api/v1/databases/${db.id}/export`} className="btn" style={{ textDecoration: 'none' }}>
              <Download size={12} /> {t('dbPanel.exportSQL')}
            </a>
            <button type="button" className="btn" onClick={() => setShowImport((v) => !v)}>
              <Upload size={12} /> {t('dbPanel.importSQL')}
            </button>
            <button type="button" className="btn btn-primary" disabled={busy || showImport || !query.trim()} onClick={() => void runQuery()}>
              {busy ? <Loader2 size={12} className="t-spin" /> : <Play size={12} />}
              <span>{t('dbPanel.run')}</span>
            </button>
          </>
        )
      }
    >
      {db && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          {tables.length > 0 && (
            <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', alignItems: 'center' }}>
              <span className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>{t('dbPanel.tables')} ({tables.length}):</span>
              {tables.map((tb) => (
                <button
                  key={tb} disabled={busy || showImport}
                  type="button"
                  className="btn mono"
                  style={{ padding: '2px 8px', fontSize: 11.5 }}
                  onClick={() => {
                    const quote = db.engine === 'postgresql' ? '"' : '`';
                    const name = quote + tb.replaceAll(quote, quote + quote) + quote;
                    const q = `SELECT * FROM ${name} LIMIT 50;`;
                    setQuery(q);
                    void runQuery(q);
                  }}
                >
                  {tb}
                </button>
              ))}
            </div>
          )}

          {showImport ? (
            <div className="form-stack">
              <FieldLabel label={t('dbPanel.importSQL')} />
              <textarea
                className="input mono"
                rows={6}
                placeholder="CREATE TABLE ...; INSERT INTO ...;"
                value={importSQL}
                onChange={(e) => setImportSQL(e.target.value)}
              />
              <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8 }}>
                <button type="button" className="btn" onClick={() => setShowImport(false)}>{t('common.cancel')}</button>
                <button type="button" className="btn btn-primary" disabled={busy || !importSQL.trim()} onClick={() => void runImport()}>
                  {t('dbPanel.applySQL')}
                </button>
              </div>
            </div>
          ) : (
            <label className="field">
              <FieldLabel label={t('dbPanel.query')} />
              <textarea
                className="input mono"
                rows={3}
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                onKeyDown={(e) => {
                  if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                    e.preventDefault();
                    void runQuery();
                  }
                }}
              />
            </label>
          )}

          {failure && <div role="alert">{failure}</div>}
          {result?.message && (
            <div className="card" style={{ padding: '10px 12px', background: 'var(--bg-canvas)', fontSize: 12, overflowWrap: 'anywhere', color: 'var(--text-secondary)' }}>
              {!result.connected && <strong>{t('dbPanel.disconnected')} · </strong>}{result.message}
            </div>
          )}

          {result && result.columns.length > 0 && (
            <div className="table-wrap" style={{ maxHeight: 280, overflowY: 'auto' }}>
              <table className="table">
                <thead>
                  <tr>
                    {result.columns.map((c, idx) => (
                      <th key={`${c}-${idx}`} className="mono">{c}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {result.rows.map((r, rIdx) => (
                    <tr key={rIdx}>
                      {r.map((cell, cIdx) => (
                        <td key={cIdx} className="mono" style={{ fontSize: 11.5, maxWidth: 240, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                          {cell}
                        </td>
                      ))}
                    </tr>
                  ))}
                  {result.rows.length === 0 && (
                    <tr>
                      <td colSpan={result.columns.length} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 14 }}>
                        {t('dbPanel.noRows')} ({result.duration_ms} ms)
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </Modal>
  );
}

// =========================================================================
// 2. DOMAIN UPTIME & SSL MONITOR + LIVE TRAFFIC ANALYTICS
// =========================================================================

interface MonitorData {
  enabled: boolean;
  check_url: string;
  last_status_code: number;
  last_latency_ms: number;
  ssl_days_left: number;
  ssl_issuer: string;
  uptime_pct: number;
  uptime_checks: number;
  last_checked_at: string;
  last_error?: string;
}

interface AnalyticsData {
  total_requests: number;
  status_2xx: number;
  status_3xx: number;
  status_4xx: number;
  status_5xx: number;
  avg_latency_ms: number;
  top_error_paths: Array<{ key: string; count: number }>;
  top_client_ips: Array<{ key: string; count: number }>;
}

export function DomainUptimeAndAnalytics({
  domain,
  onPatchDomain,
  onToast,
}: {
  domain: DomainItem;
  onPatchDomain: (patch: Partial<DomainItem>) => Promise<void>;
  onToast: (msg: string) => void;
}) {
  const { t } = useTranslation();
  const [sandbox,setSandbox] = useState(false);
  const [mon, setMon] = useState<MonitorData | null>(null);
  const [analytics, setAnalytics] = useState<AnalyticsData | null>(null);
  const [checking, setChecking] = useState(false);

  const load = useCallback(async () => {
    const [mRes, aRes] = await Promise.all([
      fetch(`/api/v1/domains/${domain.id}/monitor`),
      fetch(`/api/v1/domains/${domain.id}/analytics`),
    ]);
    if (mRes.ok) {
      const data = await mRes.json();
      setSandbox(data.sandbox);
      setMon(data.monitor);
    }
    if (aRes.ok) setAnalytics(((await aRes.json()) as { analytics: AnalyticsData }).analytics);
  }, [domain.id]);

  useEffect(() => {
    void load();
  }, [load]);

  const toggleMonitoring = async () => {
    setChecking(true);
    try {
      const res = await fetch(`/api/v1/domains/${domain.id}/monitor`, {
        method: 'PATCH', headers: {'Content-Type':'application/json'}, body: JSON.stringify({enabled: !mon?.enabled}),
      });
      if (!res.ok) throw new Error();
      setMon((await res.json()).monitor);
    } catch {
      onToast(t('schedule.error'));
    } finally { setChecking(false); }
  };

  const checkNow = async () => {
    setChecking(true);
    try {
      const res = await fetch(`/api/v1/domains/${domain.id}/monitor/check`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
      if (res.ok) {
        const d = (await res.json()) as { monitor: MonitorData };
        setMon(d.monitor);
        onToast(`Canlı denetim: HTTP ${d.monitor.last_status_code || 'ERR'} (${d.monitor.last_latency_ms} ms)`);
      }
    } finally {
      setChecking(false);
    }
  };

  const blockIP = async (ip: string) => {
    const cur = (domain.blocked_ips_csv || '')
      .split(',')
      .map((x) => x.trim())
      .filter(Boolean);
    if (cur.includes(ip)) {
      onToast(`${ip} zaten engelli.`);
      return;
    }
    cur.push(ip);
    await onPatchDomain({ blocked_ips_csv: cur.join(', ') });
    onToast(`${ip} bu domain için engellendi!`);
  };

  return (
    <div className="form-grid-2" style={{ alignItems: 'start' }}>
      {/* Uptime & SSL Health */}
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <ShieldCheck size={14} color="var(--status-ok)" />
              <span>Canlı Uptime &amp; SSL Sertifika Bekçisi</span>
            </h3>
            <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
              Gerçek HTTP yanıt süresi, uptime yüzdesi ve TLS sertifika kalan gün takibi.
            </div>
          </div>
          <button type="button" className="btn btn-primary" disabled={checking} onClick={() => void checkNow()}>
            {checking ? <Loader2 size={12} className="t-spin" /> : <Activity size={12} />}
            <span>Şimdi Denetle</span>
          </button>
        </div>

        {mon && <div style={{ display:'flex', alignItems:'center', gap:10, flexWrap:'wrap' }}>
          <button type="button" className="btn" aria-pressed={mon.enabled} disabled={checking} onClick={toggleMonitoring}>
            {t(mon.enabled ? 'schedule.stopMonitor' : 'schedule.startMonitor')}
          </button>
          <small>{t(sandbox ? 'schedule.sandbox' : 'schedule.interval')}</small>
        </div>}

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(4, minmax(0, 1fr))', gap: 8 }}>
          <div className="card" style={{ padding: '10px', background: 'var(--bg-canvas)' }}>
            <div style={{ fontSize: 10.5, color: 'var(--text-muted)' }}>HTTP Kodu</div>
            <div className="mono tabular" style={{ fontWeight: 700, fontSize: 15, marginTop: 3, color: mon && mon.last_status_code >= 200 && mon.last_status_code < 400 ? 'var(--status-ok)' : 'var(--brand-spark)' }}>
              {mon?.last_status_code ? mon.last_status_code : '—'}
            </div>
          </div>
          <div className="card" style={{ padding: '10px', background: 'var(--bg-canvas)' }}>
            <div style={{ fontSize: 10.5, color: 'var(--text-muted)' }}>Yanıt Süresi</div>
            <div className="mono tabular" style={{ fontWeight: 700, fontSize: 15, marginTop: 3 }}>
              {mon?.uptime_checks ? `${mon.last_latency_ms} ms` : '—'}
            </div>
          </div>
          <div className="card" style={{ padding: '10px', background: 'var(--bg-canvas)' }}>
            <div style={{ fontSize: 10.5, color: 'var(--text-muted)' }}>Uptime</div>
            <div className="mono tabular" style={{ fontWeight: 700, fontSize: 15, marginTop: 3, color: 'var(--status-ok)' }}>
              {mon?.uptime_checks ? `${mon.uptime_pct.toFixed(1)}%` : '—'}
            </div>
          </div>
          <div className="card" style={{ padding: '10px', background: 'var(--bg-canvas)' }}>
            <div style={{ fontSize: 10.5, color: 'var(--text-muted)' }}>SSL Kalan</div>
            <div className="mono tabular" style={{ fontWeight: 700, fontSize: 15, marginTop: 3, color: mon && mon.ssl_days_left >= 0 && mon.ssl_days_left <= 14 ? 'var(--brand-spark)' : 'var(--accent-primary)' }}>
              {mon && mon.ssl_days_left >= 0 ? `${mon.ssl_days_left} gün` : '—'}
            </div>
          </div>
        </div>

        {mon?.ssl_issuer && (
          <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
            Sertifika Sağlayıcı: <strong>{mon.ssl_issuer}</strong> · Son kontrol: {mon.last_checked_at ? new Date(mon.last_checked_at).toLocaleTimeString() : '—'}
          </div>
        )}
        {mon?.last_error && (
          <div className="mono" style={{ fontSize: 11.5, color: 'var(--brand-spark)' }}>Son hata: {mon.last_error}</div>
        )}
      </section>

      {/* Live Site Traffic & Top IPs (1-Click Block) */}
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <BarChart3 size={14} color="var(--accent-primary)" />
              <span>Site Trafik &amp; IP Analitiği</span>
            </h3>
            <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
              İstek dağılımı ve en yoğun IP adresleri (tek tıkla engelleme destekli).
            </div>
          </div>
          <button type="button" className="btn btn-icon" onClick={() => void load()} title="Yenile">
            <RefreshCw size={12} />
          </button>
        </div>

        <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
          <span className="badge mono tabular">Toplam: {analytics?.total_requests ?? 0}</span>
          <span className="badge badge-ok mono tabular">2xx: {analytics?.status_2xx ?? 0}</span>
          <span className="badge badge-spark mono tabular">4xx: {analytics?.status_4xx ?? 0}</span>
          <span className="badge badge-spark mono tabular">5xx: {analytics?.status_5xx ?? 0}</span>
          <span className="badge mono tabular">Ort: {(analytics?.avg_latency_ms ?? 0).toFixed(1)} ms</span>
        </div>

        <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
          <div style={{ fontSize: 11, fontWeight: 600, color: 'var(--text-muted)' }}>En Çok İstek Atan IP Adresleri</div>
          {(analytics?.top_client_ips || []).length === 0 ? (
            <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>Henüz trafik kaydı yok.</div>
          ) : (
            (analytics?.top_client_ips || []).slice(0, 5).map((item) => (
              <div
                key={item.key}
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  padding: '5px 9px',
                  borderRadius: 7,
                  background: 'var(--bg-canvas)',
                  border: '1px solid var(--border-subtle)',
                  fontSize: 12,
                }}
              >
                <span className="mono">{item.key}</span>
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                  <span className="badge mono tabular">{item.count} istek</span>
                  <button type="button" className="btn btn-danger-ghost" style={{ padding: '2px 7px', fontSize: 11 }} onClick={() => void blockIP(item.key)}>
                    <Ban size={11} /> Engelle
                  </button>
                </div>
              </div>
            ))
          )}
        </div>
      </section>
    </div>
  );
}

// =========================================================================
// 3. PM2 APP PROCESS MANAGER + 1-CLICK APP CATALOG (SOFTACULOUS-STYLE)
// =========================================================================

interface AppProcItem {
  id: string;
  name: string;
  runtime: string;
  command: string;
  port: number;
  status: string;
  pid: number;
  restarts: number;
  auto_restart: boolean;
  last_error?: string;
}

interface CatalogItem {
  id: string;
  name: string;
  category: string;
  runtime: string;
  description: string;
}

export function DomainAppsAndProcesses({
  domain,
  onToast,
  onReloadDomains,
}: {
  domain: DomainItem;
  onToast: (msg: string) => void;
  onReloadDomains: () => Promise<void>;
}) {
  const [procs, setProcs] = useState<AppProcItem[]>([]);
  const [catalog, setCatalog] = useState<CatalogItem[]>([]);
  const [procModal, setProcModal] = useState(false);
  const [pName, setPName] = useState('');
  const [pRuntime, setPRuntime] = useState('node');
  const [pCmd, setPCmd] = useState('node server.js');
  const [pPort, setPPort] = useState(0);
  const [pEnvRaw, setPEnvRaw] = useState('NODE_ENV=production');
  const [pBindProxy, setPBindProxy] = useState(true);
  const [pAutoRestart, setPAutoRestart] = useState(true);
  const [logModal, setLogModal] = useState<{ title: string; lines: string[] } | null>(null);
  const [installingId, setInstallingId] = useState<string | null>(null);
  const [procAdminOnly, setProcAdminOnly] = useState(false);

  const load = useCallback(async () => {
    const [pRes, cRes] = await Promise.all([
      fetch(`/api/v1/apps/processes?domain_id=${domain.id}`),
      fetch('/api/v1/apps/catalog'),
    ]);
    if (pRes.status === 403) {
      setProcAdminOnly(true);
      setProcs([]);
    } else if (pRes.ok) {
      setProcAdminOnly(false);
      setProcs(((await pRes.json()) as { processes: AppProcItem[] }).processes || []);
    }
    if (cRes.ok) setCatalog(((await cRes.json()) as { catalog: CatalogItem[] }).catalog || []);
  }, [domain.id]);

  useEffect(() => {
    void load();
  }, [load]);

  const createProcess = async (e: React.FormEvent) => {
    e.preventDefault();
    const env_vars: Record<string, string> = {};
    for (const line of pEnvRaw.split('\n')) {
      const idx = line.indexOf('=');
      if (idx > 0) env_vars[line.slice(0, idx).trim()] = line.slice(idx + 1).trim();
    }
    const res = await fetch('/api/v1/apps/processes', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        domain_id: domain.id,
        name: pName || `${domain.name}-app`,
        runtime: pRuntime,
        command: pCmd,
        port: Number(pPort) || 0,
        env_vars,
        auto_restart: pAutoRestart,
        bind_proxy: pBindProxy,
      }),
    });
    if (res.ok) {
      setProcModal(false);
      setPName('');
      onToast('Uygulama süreci eklendi!');
      await load();
      await onReloadDomains();
    } else {
      const d = (await res.json()) as { error?: string };
      onToast(d.error || 'Oluşturulamadı');
    }
  };

  const installApp = async (appId: string) => {
    setInstallingId(appId);
    try {
      const res = await fetch(`/api/v1/domains/${domain.id}/apps/install`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ app_id: appId }),
      });
      const d = (await res.json()) as { install?: { notes: string }; error?: string };
      if (!res.ok) {
        onToast(d.error || 'Kurulum başarısız');
        return;
      }
      onToast(d.install?.notes || 'Uygulama kuruldu!');
      await load();
      await onReloadDomains();
    } finally {
      setInstallingId(null);
    }
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      {/* PM2-style Process Manager */}
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <Cpu size={14} color="var(--accent-primary)" />
              <span>Node.js / Python Uygulama Süreç Yöneticisi (Dahili PM2)</span>
            </h3>
            <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
              Arka planda çalışan Node.js, Python veya özel uygulamaları yönet, şifreli <code>.env</code> ata ve otomatik proxy bağla.
            </div>
          </div>
          {!procAdminOnly && (
            <button type="button" className="btn btn-primary" onClick={() => setProcModal(true)}>
              <Plus size={12} /> Uygulama Süreci Ekle
            </button>
          )}
        </div>

        {procAdminOnly ? (
          <div className="notice" style={{ fontSize: 12 }}>
            Güvenlik politikası gereği sunucu süreç yönetimi (PM2) yalnızca <strong>Yönetici (Admin)</strong> hesaplarına açıktır.
          </div>
        ) : (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Uygulama</th>
                <th>Komut</th>
                <th>Port</th>
                <th>Durum</th>
                <th style={{ textAlign: 'right' }}>İşlemler</th>
              </tr>
            </thead>
            <tbody>
              {procs.map((p) => (
                <tr key={p.id}>
                  <td>
                    <strong>{p.name}</strong>
                    <span className="badge mono" style={{ marginLeft: 6, fontSize: 10 }}>{p.runtime}</span>
                  </td>
                  <td className="mono" style={{ fontSize: 12 }}>{p.command}</td>
                  <td className="mono tabular">127.0.0.1:{p.port}</td>
                  <td>
                    <span className={`badge ${p.status === 'running' ? 'badge-ok' : p.status === 'crashed' ? 'badge-spark' : ''}`}>
                      {p.status}{p.pid ? ` (PID ${p.pid})` : ''}
                    </span>
                  </td>
                  <td style={{ textAlign: 'right' }}>
                    <div style={{ display: 'inline-flex', gap: 4 }}>
                      {p.status === 'running' ? (
                        <button
                          type="button"
                          className="btn"
                          onClick={async () => {
                            await fetch(`/api/v1/apps/processes/${p.id}/stop`, { method: 'POST' });
                            onToast('Durduruldu');
                            void load();
                          }}
                        >
                          <Square size={11} /> Durdur
                        </button>
                      ) : (
                        <button
                          type="button"
                          className="btn btn-primary"
                          onClick={async () => {
                            const r = await fetch(`/api/v1/apps/processes/${p.id}/start`, { method: 'POST' });
                            if (!r.ok) {
                              const d = (await r.json()) as { error?: string };
                              onToast(d.error || 'Başlatılamadı');
                            } else {
                              onToast('Başlatıldı!');
                            }
                            void load();
                          }}
                        >
                          <Play size={11} /> Başlat
                        </button>
                      )}
                      <button
                        type="button"
                        className="btn"
                        onClick={async () => {
                          const r = await fetch(`/api/v1/apps/processes/${p.id}/logs`);
                          if (r.ok) {
                            const d = (await r.json()) as { logs: string[] };
                            setLogModal({ title: `${p.name} — Canlı Log`, lines: d.logs || [] });
                          }
                        }}
                      >
                        <Terminal size={11} /> Log
                      </button>
                      <button
                        type="button"
                        className="btn btn-icon btn-danger-ghost"
                        onClick={async () => {
                          await fetch(`/api/v1/apps/processes/${p.id}`, { method: 'DELETE' });
                          onToast('Süreç silindi');
                          void load();
                        }}
                      >
                        <Trash2 size={12} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
              {procs.length === 0 && (
                <tr>
                  <td colSpan={5} style={{ textAlign: 'center', padding: 18, color: 'var(--text-muted)', fontSize: 12 }}>
                    Henüz tanımlı uygulama süreci yok (Node.js / Express / Next.js / FastAPI çalıştırmak için ekle).
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        )}
      </section>

      {/* 1-Click App Catalog */}
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <Rocket size={14} color="var(--brand-spark)" />
              <span>Tek Tıkla Hazır Uygulama Mağazası</span>
            </h3>
            <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
              Laravel, Next.js, FastAPI, n8n, Ghost veya Uptime Kuma şablonlarını bu domaine saniyeler içinde kur.
            </div>
          </div>
        </div>

        <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(230px, 1fr))', gap: 10 }}>
          {catalog.map((app) => (
            <div
              key={app.id}
              className="card"
              style={{ background: 'var(--bg-canvas)', padding: 13, display: 'flex', flexDirection: 'column', gap: 8 }}
            >
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 6 }}>
                <strong style={{ fontSize: 13 }}>{app.name}</strong>
                <span className="badge mono" style={{ fontSize: 10 }}>{app.runtime}</span>
              </div>
              <div style={{ fontSize: 11.5, color: 'var(--text-muted)', lineHeight: 1.5, flex: 1 }}>
                {app.description}
              </div>
              <button
                type="button"
                className="btn btn-primary"
                disabled={installingId !== null}
                onClick={() => void installApp(app.id)}
              >
                {installingId === app.id ? <Loader2 size={12} className="t-spin" /> : <Rocket size={12} />}
                <span>Kur</span>
              </button>
            </div>
          ))}
        </div>
      </section>

      {/* Add Process Modal */}
      <Modal
        open={procModal}
        onClose={() => setProcModal(false)}
        title="Yeni Uygulama Süreci (PM2)"
        subtitle={`${domain.name} altında yönetilen uygulama`}
        icon={<Cpu size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setProcModal(false)}>İptal</button>
            <button type="submit" form="add-proc-form" className="btn btn-primary">Kaydet</button>
          </>
        }
      >
        <form id="add-proc-form" className="form-stack" onSubmit={createProcess}>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Uygulama Adı" />
              <input className="input" placeholder="api-server" value={pName} onChange={(e) => setPName(e.target.value)} required />
            </label>
            <div className="field">
              <FieldLabel label="Çalışma Zamanı" />
              <Select
                value={pRuntime}
                onChange={setPRuntime}
                options={[
                  { value: 'node', label: 'Node.js / Next.js' },
                  { value: 'python', label: 'Python / FastAPI' },
                  { value: 'go', label: 'Go Binary' },
                  { value: 'custom', label: 'Özel Komut' },
                ]}
              />
            </div>
          </div>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Başlatma Komutu" />
              <input className="input mono" value={pCmd} onChange={(e) => setPCmd(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Port (0 = Otomatik Boş Port)" />
              <input className="input mono" type="number" value={pPort} onChange={(e) => setPPort(Number(e.target.value))} />
            </label>
          </div>
          <label className="field">
            <FieldLabel label="Ortam Değişkenleri (.env — AES-256-GCM Şifreli)" />
            <textarea className="input mono" rows={3} value={pEnvRaw} onChange={(e) => setPEnvRaw(e.target.value)} />
          </label>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <FieldLabel label="Domaini bu porta otomatik Ters Proxy bağla" />
              <ToggleSwitch checked={pBindProxy} onChange={setPBindProxy} />
            </div>
            <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
              <FieldLabel label="Çökme durumunda otomatik yeniden başlat" />
              <ToggleSwitch checked={pAutoRestart} onChange={setPAutoRestart} />
            </div>
          </div>
        </form>
      </Modal>

      <Modal open={Boolean(logModal)} onClose={() => setLogModal(null)} title={logModal?.title || ''} size="lg">
        <pre className="log-box mono" style={{ margin: 0, maxHeight: 380, overflowY: 'auto', whiteSpace: 'pre-wrap' }}>
          {(logModal?.lines || []).join('\n')}
        </pre>
      </Modal>
    </div>
  );
}

// =========================================================================
// 4. BACKUP RETENTION POLICIES CARD
// =========================================================================

interface PolicyItem {
  id: string;
  domain_id?: string;
  domain_name: string;
  schedule_cron: string;
  scope: string;
  target: string;
  retention_count: number;
  last_run_at?: string;
  last_status?: string;
  enabled: boolean;
}

export function BackupPoliciesCard({ domain, onToast }: { domain: DomainItem; onToast: (msg: string) => void }) {
  const { t } = useTranslation();
  const [zone,setZone] = useState('');
  const [policies, setPolicies] = useState<PolicyItem[]>([]);
  const [cron, setCron] = useState('0 3 * * *');
  const [scope, setScope] = useState('files');
  const [retention, setRetention] = useState(7);

  const load = useCallback(async () => {
    const res = await fetch('/api/v1/backup-policies');
    if (res.ok) {
      const data = await res.json();
      setZone(data.timezone);
      const all: PolicyItem[] = data.policies || [];
      setPolicies(all.filter((p) => p.domain_id === domain.id));
    }
  }, [domain.id]);

  useEffect(() => {
    void load();
    const timer = window.setInterval(() => { if (!document.hidden) void load(); }, 60000);
    return () => window.clearInterval(timer);
  }, [load]);

  const changePolicy = async (p: PolicyItem, remove = false) => {
    if (remove && !window.confirm(t('schedule.confirm'))) return;
    try {
      const res = await fetch(`/api/v1/backup-policies/${p.id}`, remove ? {method:'DELETE'} : {
        method:'PATCH', headers:{'Content-Type':'application/json'}, body:JSON.stringify({enabled:!p.enabled}),
      });
      if (!res.ok) throw new Error();
      await load();
    } catch {
      onToast(t('schedule.error'));
    }
  };

  const addPolicy = async (e: React.FormEvent) => {
    e.preventDefault();
    const res = await fetch('/api/v1/backup-policies', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ domain_id: domain.id, schedule_cron: cron, scope, target: 'local', retention_count: retention }),
    });
    if (res.ok) {
      onToast('Otomatik yedek takvimi kaydedildi!');
      void load();
    } else {
      const d = (await res.json()) as { error?: string };
      onToast(d.error || 'Hata');
    }
  };

  return (
    <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
      <div className="section-head" style={{ marginBottom: 0 }}>
        <div>
          <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
            <Clock size={14} color="var(--accent-primary)" />
            <span>{t('schedule.title')}</span>
          </h3>
          <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
            {t('schedule.note')} · {zone}
          </div>
        </div>
      </div>

      <form style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }} onSubmit={addPolicy}>
        <Select
          size="sm"
          width={190}
          value={cron}
          onChange={setCron}
          options={[
            { value: '0 3 * * *', label: 'Her Gece 03:00' },
            { value: '0 */6 * * *', label: 'Her 6 Saatte Bir' },
            { value: '0 4 * * 0', label: 'Haftalık (Pazar 04:00)' },
            { value: '0 2 1 * *', label: 'Aylık (Ayın 1i)' },
          ]}
        />
        <Select
          size="sm"
          width={150}
          value={scope}
          onChange={setScope}
          options={[
            { value: 'files', label: 'Sadece Dosyalar' },
            { value: 'full', label: 'Tam (Dosya + DB)' },
            { value: 'database', label: 'Sadece DB' },
          ]}
        />
        <input
          className="input mono input-sm"
          style={{ width: 95 }}
          type="number"
          min={1}
          max={90}
          value={retention}
          onChange={(e) => setRetention(Number(e.target.value) || 7)}
          title="Tutulacak son yedek adedi"
        />
        <span style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>adet tut</span>
        <button type="submit" className="btn btn-primary">
          <Plus size={12} /> Takvim Ekle
        </button>
      </form>

      {policies.length > 0 && (
        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Takvim (Cron)</th>
                <th>Kapsam</th>
                <th>Saklama</th>
                <th>{t('schedule.last')}</th>
                <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
              </tr>
            </thead>
            <tbody>
              {policies.map((p) => (
                <tr key={p.id}>
                  <td className="mono">{p.schedule_cron}</td>
                  <td><span className="badge mono">{p.scope} → {p.target}</span></td>
                  <td className="mono tabular">Son {p.retention_count} yedek</td>
                  <td>
                    <span className={`badge ${!p.enabled ? '' : p.last_status === 'completed' ? 'badge-ok' : p.last_status === 'running' ? 'badge-accent' : p.last_status ? 'badge-spark' : ''}`}>
                      {t('schedule.' + (!p.enabled ? 'paused' : p.last_status || 'waiting'))}
                    </span>
                    {p.last_run_at && <div style={{fontSize:11,color:'var(--text-muted)'}}>{new Date(p.last_run_at).toLocaleString()}</div>}
                  </td>
                  <td style={{ textAlign: 'right' }}>
                    <button type="button" className="btn" onClick={() => void changePolicy(p)}>
                      {t(p.enabled ? 'schedule.pause' : 'schedule.resume')}
                    </button>
                    <button type="button" className="btn btn-icon btn-danger-ghost" title={t('common.delete')} onClick={() => void changePolicy(p,true)}>
                      <Trash2 size={12} />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

// =========================================================================
// 5. SERVER MIGRATION PACK (.tulparpack) CARD (Admin Only)
// =========================================================================

export function ServerMigrationPackCard({ onToast }: { onToast: (msg: string) => void }) {
  const [expPass, setExpPass] = useState('');
  const [impPass, setImpPass] = useState('');
  const [impFile, setImpFile] = useState<File | null>(null);
  const [preview, setPreview] = useState<{
    dry_run: boolean;
    packages_found: number;
    domains_found: number;
    dns_found: number;
    policies_found: number;
    domains_applied?: number;
  } | null>(null);
  const [busy, setBusy] = useState(false);

  const exportPack = async (e: React.FormEvent) => {
    e.preventDefault();
    if (expPass.length < 8) {
      onToast('Parola en az 8 karakter olmalı.');
      return;
    }
    setBusy(true);
    try {
      const res = await fetch('/api/v1/system/export-pack', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ passphrase: expPass }),
      });
      if (!res.ok) {
        const d = (await res.json()) as { error?: string };
        onToast(d.error || 'Dışa aktarma başarısız');
        return;
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = `tulparos-${new Date().toISOString().slice(0, 10)}.tulparpack`;
      a.click();
      URL.revokeObjectURL(url);
      onToast('.tulparpack şifreli taşıma paketi indirildi!');
    } finally {
      setBusy(false);
    }
  };

  const runImport = async (dryRun: boolean) => {
    if (!impFile || impPass.length < 8) {
      onToast('Dosya ve 8+ karakter parola girin.');
      return;
    }
    setBusy(true);
    try {
      const fd = new FormData();
      fd.append('pack', impFile);
      fd.append('passphrase', impPass);
      fd.append('dry_run', dryRun ? '1' : '0');
      const res = await fetch('/api/v1/system/import-pack', { method: 'POST', body: fd });
      const d = (await res.json()) as { summary?: typeof preview; error?: string };
      if (!res.ok) {
        onToast(d.error || 'İçe aktarma başarısız');
        return;
      }
      if (d.summary) setPreview(d.summary);
      onToast(dryRun ? 'Paket doğrulandı — önizleme hazır!' : 'Sunucu paketi başarıyla içe aktarıldı!');
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      <div className="section-head" style={{ marginBottom: 0 }}>
        <div>
          <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
            <Package size={15} color="var(--accent-primary)" />
            <span>Sunucu Taşıma Paketi (.tulparpack · AES-256-GCM)</span>
          </h3>
          <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>
            Tüm paket, domain, DNS ve yedek politikalarını tek şifreli dosyada dışa aktar veya başka bir Windows/Linux sunucudan içe aktar.
          </div>
        </div>
      </div>

      <div className="form-grid-2">
        <form className="card form-stack" style={{ background: 'var(--bg-canvas)' }} onSubmit={exportPack}>
          <strong style={{ fontSize: 13 }}>1. Şifreli Taşıma Paketi Dışa Aktar</strong>
          <label className="field">
            <FieldLabel label="Şifreleme Parolası (en az 8 karakter)" />
            <PasswordInput placeholder="Güçlü bir taşıma parolası" value={expPass} onChange={(e) => setExpPass(e.target.value)} required />
          </label>
          <button type="submit" className="btn btn-primary" disabled={busy}>
            <Download size={13} /> .tulparpack İndir
          </button>
        </form>

        <div className="card form-stack" style={{ background: 'var(--bg-canvas)' }}>
          <strong style={{ fontSize: 13 }}>2. Başka Sunucudan İçe Aktar</strong>
          <label className="field">
            <FieldLabel label=".tulparpack Dosyası" />
            <input type="file" accept=".tulparpack,.json" className="input" onChange={(e) => setImpFile(e.target.files?.[0] || null)} />
          </label>
          <label className="field">
            <FieldLabel label="Paket Parolası" />
            <PasswordInput placeholder="Dışa aktarma parolası" value={impPass} onChange={(e) => setImpPass(e.target.value)} />
          </label>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            <button type="button" className="btn" disabled={busy || !impFile} onClick={() => void runImport(true)}>
              Önizle (Dry-Run)
            </button>
            <button type="button" className="btn btn-primary" disabled={busy || !impFile} onClick={() => void runImport(false)}>
              <Upload size={13} /> İçe Aktar
            </button>
          </div>
          {preview && (
            <div className="mono" style={{ fontSize: 11.5, color: 'var(--status-ok)' }}>
              {preview.dry_run ? 'Önizleme:' : 'Uygulandı:'} {preview.packages_found} paket · {preview.domains_found} domain · {preview.dns_found} DNS · {preview.policies_found} yedek takvimi
            </div>
          )}
        </div>
      </div>
    </section>
  );
}
