import { useCallback, useEffect, useState } from 'react';
import {
  Activity,
  Ban,
  KeyRound,
  Loader2,
  Lock,
  Plus,
  RefreshCw,
  Save,
  Search,
  ShieldAlert,
  Trash2,
  Wrench,
} from 'lucide-react';
import type { DomainItem, DomainLogItem, DomainProtectionItem } from '../types';
import { DomainUptimeAndAnalytics } from './EnterpriseModalsAndCards';
import { FieldLabel, Modal, PasswordInput } from './UI';

interface Props {
  domain: DomainItem;
  onPatchDomain: (patch: Partial<DomainItem>) => Promise<void>;
  onToast: (msg: string) => void;
}

export function DomainSecurityAndLogs({ domain, onPatchDomain, onToast }: Props) {
  // 1. Live Access & Error Logs
  const [logs, setLogs] = useState<DomainLogItem[]>([]);
  const [phpErrors, setPhpErrors] = useState<string[]>([]);
  const [errorsOnly, setErrorsOnly] = useState(false);
  const [logSearch, setLogSearch] = useState('');
  const [loadingLogs, setLoadingLogs] = useState(false);

  // 2. Directory / Site HTTP Basic Auth Protections
  const [protections, setProtections] = useState<DomainProtectionItem[]>([]);
  const [protModal, setProtModal] = useState(false);
  const [protPath, setProtPath] = useState('/admin');
  const [protUser, setProtUser] = useState('admin');
  const [protPass, setProtPass] = useState('');
  const [protRealm, setProtRealm] = useState('Korumalı Alan');
  const [busyProt, setBusyProt] = useState(false);

  // 3. Domain IP Blocker & Custom Maintenance Page
  const [blockedIPs, setBlockedIPs] = useState(domain.blocked_ips_csv || '');
  const [maintTitle, setMaintTitle] = useState(domain.maintenance_title || '');
  const [maintMsg, setMaintMsg] = useState(domain.maintenance_message || '');
  const [savingPolicy, setSavingPolicy] = useState(false);

  useEffect(() => {
    setBlockedIPs(domain.blocked_ips_csv || '');
    setMaintTitle(domain.maintenance_title || '');
    setMaintMsg(domain.maintenance_message || '');
  }, [domain.id, domain.blocked_ips_csv, domain.maintenance_title, domain.maintenance_message]);

  const loadLogs = useCallback(async () => {
    setLoadingLogs(true);
    try {
      const res = await fetch(`/api/v1/domains/${domain.id}/logs?errors_only=${errorsOnly ? '1' : '0'}`);
      if (res.ok) {
        const d = (await res.json()) as { entries: DomainLogItem[]; php_error_lines: string[] };
        setLogs(d.entries || []);
        setPhpErrors(d.php_error_lines || []);
      }
    } finally {
      setLoadingLogs(false);
    }
  }, [domain.id, errorsOnly]);

  const loadProtections = useCallback(async () => {
    const res = await fetch(`/api/v1/domains/${domain.id}/protections`);
    if (res.ok) {
      const d = (await res.json()) as { protections: DomainProtectionItem[] };
      setProtections(d.protections || []);
    }
  }, [domain.id]);

  useEffect(() => {
    void loadLogs();
    void loadProtections();
  }, [loadLogs, loadProtections]);

  const addProtection = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusyProt(true);
    try {
      const res = await fetch(`/api/v1/domains/${domain.id}/protections`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          path_prefix: protPath,
          username: protUser,
          password: protPass,
          realm: protRealm,
        }),
      });
      const data = (await res.json()) as { error?: string };
      if (!res.ok) {
        onToast(data.error || 'Kural eklenemedi');
        return;
      }
      setProtModal(false);
      setProtPass('');
      onToast(`Şifreli alan eklendi (${protPath})`);
      await loadProtections();
    } finally {
      setBusyProt(false);
    }
  };

  const deleteProtection = async (pid: string) => {
    const res = await fetch(`/api/v1/domains/${domain.id}/protections/${pid}`, { method: 'DELETE' });
    if (res.ok) {
      onToast('Şifreli alan kaldırıldı.');
      await loadProtections();
    }
  };

  const savePolicy = async (e: React.FormEvent) => {
    e.preventDefault();
    setSavingPolicy(true);
    try {
      await onPatchDomain({
        blocked_ips_csv: blockedIPs.trim(),
        maintenance_title: maintTitle.trim(),
        maintenance_message: maintMsg.trim(),
      });
    } finally {
      setSavingPolicy(false);
    }
  };

  const filteredLogs = logs.filter((l) => {
    const q = logSearch.trim().toLowerCase();
    if (!q) return true;
    return (
      l.path.toLowerCase().includes(q) ||
      l.method.toLowerCase().includes(q) ||
      String(l.status).includes(q) ||
      l.client_ip.toLowerCase().includes(q)
    );
  });

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      {/* Row 0: Live Uptime & SSL Monitor + Site Traffic & IP Analytics */}
      <DomainUptimeAndAnalytics domain={domain} onPatchDomain={onPatchDomain} onToast={onToast} />

      {/* Row 1: Directory Privacy (HTTP Basic Auth) + Domain IP Blocker & Custom Maintenance */}
      <div className="form-grid-2" style={{ alignItems: 'start' }}>
        {/* Directory Privacy */}
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <Lock size={14} color="var(--accent-primary)" />
                <span>Klasör / Site Şifreleme (Basic Auth)</span>
              </h3>
              <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                Tüm siteyi (<code>/</code>) veya belirli bir dizini (<code>/admin</code>) şifre ile kilitle.
              </div>
            </div>
            <button type="button" className="btn btn-primary" onClick={() => setProtModal(true)}>
              <Plus size={12} /> Kilit Ekle
            </button>
          </div>

          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Yol</th>
                  <th>Kullanıcı</th>
                  <th>Başlık</th>
                  <th style={{ textAlign: 'right' }}>Sil</th>
                </tr>
              </thead>
              <tbody>
                {protections.map((p) => (
                  <tr key={p.id}>
                    <td className="mono"><strong>{p.path_prefix}</strong></td>
                    <td className="mono">{p.username}</td>
                    <td style={{ fontSize: 12, color: 'var(--text-muted)' }}>{p.realm}</td>
                    <td style={{ textAlign: 'right' }}>
                      <button type="button" className="btn btn-icon btn-danger-ghost" onClick={() => void deleteProtection(p.id)}>
                        <Trash2 size={12} />
                      </button>
                    </td>
                  </tr>
                ))}
                {protections.length === 0 && (
                  <tr>
                    <td colSpan={4} style={{ textAlign: 'center', padding: 16, color: 'var(--text-muted)', fontSize: 12 }}>
                      Henüz şifreli klasör tanımlanmadı.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>

        {/* IP Blocker & Custom Maintenance Page */}
        <section className="card">
          <form className="form-stack" onSubmit={savePolicy}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                <Ban size={14} color="var(--accent-spark)" />
                <span>IP Engelleme &amp; Özel Bakım Sayfası</span>
              </h3>
              <button type="submit" className="btn btn-primary" disabled={savingPolicy}>
                {savingPolicy ? <Loader2 size={12} className="t-spin" /> : <Save size={12} />}
                <span>Kaydet</span>
              </button>
            </div>

            <label className="field">
              <FieldLabel label="Engellenen IP / CIDR Adresleri (virgülle ayır)" />
              <input
                className="input mono"
                placeholder="203.0.113.50, 198.51.100.0/24"
                value={blockedIPs}
                onChange={(e) => setBlockedIPs(e.target.value)}
              />
            </label>

            <label className="field">
              <FieldLabel label="Bakım Sayfası Başlığı (Bakım Modu açıkken)" />
              <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                <Wrench size={13} color="var(--text-muted)" />
                <input
                  className="input"
                  placeholder={`${domain.name} — Bakım Modu`}
                  value={maintTitle}
                  onChange={(e) => setMaintTitle(e.target.value)}
                />
              </div>
            </label>

            <label className="field">
              <FieldLabel label="Bakım Sayfası Mesajı" />
              <textarea
                className="input"
                rows={2}
                placeholder="Sitemiz güncelleniyor, birkaç dakika içinde tekrar yayındayız."
                value={maintMsg}
                onChange={(e) => setMaintMsg(e.target.value)}
              />
            </label>
          </form>
        </section>
      </div>

      {/* Row 2: Live Per-Domain Access & Error Logs */}
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
              <Activity size={14} color="var(--status-ok)" />
              <span>Canlı Site Erişim &amp; Hata Günlüğü ({filteredLogs.length})</span>
            </h3>
            <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
              Bu domaine gelen gerçek HTTP istekleri, yanıt kodları (2xx / 4xx / 5xx) ve PHP hata günlüğü.
            </div>
          </div>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', alignItems: 'center' }}>
            <div className="t-input-wrap has-prefix" style={{ width: 185 }}>
              <span className="t-input-prefix"><Search size={12} /></span>
              <input
                className="input input-sm"
                placeholder="Yol, IP veya kod (500)..."
                value={logSearch}
                onChange={(e) => setLogSearch(e.target.value)}
              />
            </div>
            <div className="tabs">
              <button type="button" className={`tab-btn ${!errorsOnly ? 'active' : ''}`} onClick={() => setErrorsOnly(false)}>
                Tümü
              </button>
              <button type="button" className={`tab-btn ${errorsOnly ? 'active' : ''}`} onClick={() => setErrorsOnly(true)}>
                <ShieldAlert size={11} /> Sadece Hatalar (4xx/5xx)
              </button>
            </div>
            <button type="button" className="btn btn-icon" onClick={() => void loadLogs()} title="Yenile">
              <RefreshCw size={13} className={loadingLogs ? 't-spin' : ''} />
            </button>
          </div>
        </div>

        <div className="table-wrap" style={{ maxHeight: 280, overflowY: 'auto' }}>
          <table className="table">
            <thead>
              <tr>
                <th>Zaman</th>
                <th>Metod &amp; Yol</th>
                <th>Durum</th>
                <th>Süre</th>
                <th>İstemci IP</th>
              </tr>
            </thead>
            <tbody>
              {filteredLogs.map((l, idx) => (
                <tr key={`${l.timestamp}-${idx}`}>
                  <td className="mono tabular" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                    {l.timestamp.slice(11, 19)}
                  </td>
                  <td className="mono" style={{ fontSize: 12 }}>
                    <strong>{l.method}</strong> {l.path}
                  </td>
                  <td>
                    <span className={`badge mono tabular ${l.status >= 500 ? 'badge-spark' : l.status >= 400 ? 'badge-spark' : 'badge-ok'}`}>
                      {l.status}
                    </span>
                  </td>
                  <td className="mono tabular" style={{ fontSize: 11.5 }}>{l.duration_ms.toFixed(1)} ms</td>
                  <td className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{l.client_ip}</td>
                </tr>
              ))}
              {filteredLogs.length === 0 && (
                <tr>
                  <td colSpan={5} style={{ textAlign: 'center', padding: 20, color: 'var(--text-muted)', fontSize: 12.5 }}>
                    {errorsOnly
                      ? 'Bu domainde 4xx/5xx hata kaydı yok — harika!'
                      : 'Henüz trafik kaydı yok. Siteyi ziyaret ettiğinde istekler anlık olarak burada görünür.'}
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>

        {phpErrors.length > 0 && (
          <div>
            <div className="mono" style={{ fontSize: 11.5, fontWeight: 600, marginBottom: 6, color: 'var(--accent-spark)' }}>
              PHP / Sunucu error_log ({phpErrors.length} satır)
            </div>
            <pre className="log-box mono" style={{ margin: 0, maxHeight: 180, overflowY: 'auto', whiteSpace: 'pre-wrap' }}>
              {phpErrors.join('\n')}
            </pre>
          </div>
        )}
      </section>

      {/* Add Directory Protection Modal */}
      <Modal
        open={protModal}
        onClose={() => setProtModal(false)}
        title="Klasör / Site Şifresi Ekle"
        subtitle={`${domain.name} için HTTP Basic Auth koruması`}
        icon={<KeyRound size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setProtModal(false)}>İptal</button>
            <button type="submit" form="add-prot-form" className="btn btn-primary" disabled={busyProt}>
              {busyProt ? <Loader2 size={12} className="t-spin" /> : <Lock size={12} />}
              <span>Kilidi Aktifleştir</span>
            </button>
          </>
        }
      >
        <form id="add-prot-form" className="form-stack" onSubmit={addProtection}>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Korunacak Yol (örn. / veya /admin)" />
              <input className="input mono" value={protPath} onChange={(e) => setProtPath(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Giriş Başlığı (Realm)" />
              <input className="input" value={protRealm} onChange={(e) => setProtRealm(e.target.value)} />
            </label>
          </div>
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Kullanıcı Adı" />
              <input className="input mono" value={protUser} onChange={(e) => setProtUser(e.target.value)} required />
            </label>
            <label className="field">
              <FieldLabel label="Şifre (en az 4 karakter)" />
              <PasswordInput value={protPass} onChange={(e) => setProtPass(e.target.value)} required />
            </label>
          </div>
        </form>
      </Modal>
    </div>
  );
}
