import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  CheckCircle2,
  Copy,
  ExternalLink,
  Globe,
  KeyRound,
  Loader2,
  Lock,
  LogOut,
  Monitor,
  Power,
  Radar,
  RefreshCw,
  Save,
  Send,
  ShieldAlert,
  ShieldCheck,
  Terminal,
  Trash2,
  Zap,
} from 'lucide-react';
import { api } from '../api';
import { FieldLabel, PasswordInput, Select, ToggleSwitch } from './UI';

export interface ActiveSessionItem {
  id: string;
  user_id: string;
  username: string;
  role: string;
  ip_address: string;
  user_agent: string;
  current: boolean;
  created_at: string;
  expires_at: string;
}

export function ActiveSessionsCard({ onToast }: { onToast: (msg: string) => void }) {
  const [sessions, setSessions] = useState<ActiveSessionItem[]>([]);
  const [busy, setBusy] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await api<{ sessions: ActiveSessionItem[] }>('/api/v1/auth/sessions');
      setSessions(res.sessions || []);
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  const revokeOne = async (id: string) => {
    setBusy(id);
    try {
      await api(`/api/v1/auth/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' });
      onToast('Oturum sonlandırıldı.');
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Hata');
    } finally {
      setBusy(null);
    }
  };

  const revokeOthers = async () => {
    setBusy('all');
    try {
      const res = await api<{ revoked: number }>('/api/v1/auth/sessions/revoke-all', {
        method: 'POST',
        body: JSON.stringify({ include_current: false }),
      });
      onToast(`${res.revoked} diğer oturum kapatıldı.`);
      await load();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Hata');
    } finally {
      setBusy(null);
    }
  };

  const otherCount = sessions.filter((s) => !s.current).length;

  return (
    <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
      <div className="section-head" style={{ marginBottom: 0 }}>
        <div>
          <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
            <Monitor size={15} color="var(--accent-primary)" />
            <span>Aktif Oturumlar ({sessions.length})</span>
          </h3>
          <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}>
            Panele açık olan tüm cihaz ve IP oturumlarını tek tıkla görün veya sonlandırın.
          </div>
        </div>
        <div style={{ display: 'flex', gap: 8 }}>
          <button type="button" className="btn" onClick={() => void load()} disabled={busy !== null}>
            <RefreshCw size={12} />
          </button>
          {otherCount > 0 && (
            <button type="button" className="btn btn-danger-ghost" onClick={() => void revokeOthers()} disabled={busy !== null}>
              {busy === 'all' ? <Loader2 size={12} className="t-spin" /> : <LogOut size={12} />}
              <span>Diğer Tüm Oturumları Kapat ({otherCount})</span>
            </button>
          )}
        </div>
      </div>
      <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              <th>Kullanıcı</th>
              <th>IP Adresi</th>
              <th>Tarayıcı / Cihaz</th>
              <th>Bitiş</th>
              <th style={{ textAlign: 'right' }}>İşlem</th>
            </tr>
          </thead>
          <tbody>
            {sessions.map((s) => (
              <tr key={s.id}>
                <td>
                  <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                    <strong>{s.username}</strong>
                    <span className="badge mono" style={{ fontSize: 10 }}>{s.role}</span>
                    {s.current && <span className="badge badge-ok" style={{ fontSize: 10 }}>Bu Cihaz</span>}
                  </div>
                </td>
                <td className="mono">{s.ip_address || '—'}</td>
                <td style={{ maxWidth: 260, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', fontSize: 12, color: 'var(--text-secondary)' }} title={s.user_agent}>
                  {s.user_agent || 'API / CLI'}
                </td>
                <td className="mono tabular" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                  {s.expires_at ? new Date(s.expires_at).toLocaleString() : '—'}
                </td>
                <td style={{ textAlign: 'right' }}>
                  {!s.current ? (
                    <button
                      type="button"
                      className="btn btn-icon btn-danger-ghost"
                      disabled={busy !== null}
                      onClick={() => void revokeOne(s.id)}
                      title="Oturumu Kapat"
                    >
                      {busy === s.id ? <Loader2 size={12} className="t-spin" /> : <Trash2 size={12} />}
                    </button>
                  ) : (
                    <span className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>aktif</span>
                  )}
                </td>
              </tr>
            ))}
            {sessions.length === 0 && (
              <tr>
                <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 18 }}>
                  Aktif oturum bulunamadı.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    </section>
  );
}

interface ShieldConfig {
  stealth_enabled: boolean;
  stealth_path: string;
  stealth_drop_mode: '404' | 'drop';
  ip_whitelist_enabled: boolean;
  ip_whitelist_csv: string;
  country_whitelist_csv: string;
  tunnel_only_mode: boolean;
  telegram_enabled: boolean;
  has_telegram_token: boolean;
  telegram_chat_id: string;
  telegram_notify_login: boolean;
  ephemeral_ttl_min: number; // 0 = kapatılana kadar açık (süresiz)
  port_lock_enabled: boolean;
  port_lock_ports_csv: string;
  break_glass_ips_csv: string;
  port_lock_confirmed: boolean;
}

interface PortLockState {
  enabled: boolean;
  confirmed: boolean;
  safe_mode_pending: boolean;
  safe_mode_expires_at?: string;
  ports_locked: boolean;
  unlocked_by?: string;
  unlocked_at?: string;
  ports: number[];
  break_glass_ips: string[];
  last_error?: string;
}

interface EphemeralState {
  active: boolean;
  public_url?: string;
  access_url?: string;
  trigger_source?: string;
  started_at?: string;
  expires_at?: string;
  ttl_minutes?: number;
  simulated?: boolean;
}

export function AccessShieldPanel({ onToast }: { onToast: (msg: string) => void }) {
  const { t } = useTranslation();
  const [cfg, setCfg] = useState<ShieldConfig>({
    stealth_enabled: false,
    stealth_path: '',
    stealth_drop_mode: '404',
    ip_whitelist_enabled: false,
    ip_whitelist_csv: '',
    country_whitelist_csv: '',
    tunnel_only_mode: false,
    telegram_enabled: false,
    has_telegram_token: false,
    telegram_chat_id: '',
    telegram_notify_login: true,
    ephemeral_ttl_min: 0,
    port_lock_enabled: false,
    port_lock_ports_csv: '21,22,2022,8443,25416',
    break_glass_ips_csv: '',
    port_lock_confirmed: false,
  });
  const [tgToken, setTgToken] = useState('');
  const [ephemeral, setEphemeral] = useState<EphemeralState>({ active: false });
  const [portLock, setPortLock] = useState<PortLockState>({
    enabled: false,
    confirmed: false,
    safe_mode_pending: false,
    ports_locked: false,
    ports: [],
    break_glass_ips: [],
  });
  const [detectedPorts, setDetectedPorts] = useState('21,22,2022,8443,25416');
  const [pairingCode, setPairingCode] = useState('');
  const [loadFailed, setLoadFailed] = useState(false);
  const [magicLink, setMagicLink] = useState<string>('');
  const [yourIP, setYourIP] = useState('127.0.0.1');
  const [busy, setBusy] = useState<string | null>(null);

  const load = useCallback(async (runtimeOnly = false) => {
    try {
      const res = await api<{
        shield: ShieldConfig;
        ephemeral: EphemeralState;
        port_lock?: PortLockState;
        detected_lock_ports?: string;
        your_ip: string;
      }>('/api/v1/security/shield');
      setLoadFailed(false);
      if (!runtimeOnly) {
        setCfg(res.shield);
      } else if (res.shield) {
        // Sync server-driven Safe-Mode confirmation / automatic rollback state without clobbering user's unsaved draft fields
        setCfg((p) => ({
          ...p,
          port_lock_confirmed: res.shield.port_lock_confirmed,
          port_lock_enabled: portLock.safe_mode_pending && !res.shield.port_lock_enabled ? false : p.port_lock_enabled,
        }));
      }
      setEphemeral(res.ephemeral || { active: false });
      if (res.port_lock) setPortLock(res.port_lock);
      if (res.detected_lock_ports) setDetectedPorts(res.detected_lock_ports);
      if (res.your_ip) setYourIP(res.your_ip);
    } catch {
      if (!runtimeOnly) setLoadFailed(true);
    }
  }, []);

  useEffect(() => {
    void load(false);
  }, [load]);

  // Auto-poll live Safe-Mode / Port-Lock / Tunnel runtime status without overwriting unsaved form edits
  useEffect(() => {
    if (!portLock.safe_mode_pending && !ephemeral.active) return;
    const id = window.setInterval(() => {
      void load(true);
    }, 5000);
    return () => window.clearInterval(id);
  }, [portLock.safe_mode_pending, ephemeral.active, load]);

  const run = async (key: string, fn: () => Promise<void>) => {
    setBusy(key);
    try {
      await fn();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'İşlem başarısız');
    } finally {
      setBusy(null);
    }
  };

  const copy = (txt: string) => {
    void navigator.clipboard?.writeText(txt);
    onToast(t('topbar.copied'));
  };

  const saveAll = () =>
    run('save', async () => {
      const res = await api<{ shield: ShieldConfig; ephemeral: EphemeralState; port_lock?: PortLockState }>('/api/v1/security/shield', {
        method: 'PUT',
        body: JSON.stringify({ ...cfg, telegram_bot_token: tgToken }),
      });
      setCfg(res.shield);
      if (res.port_lock) setPortLock(res.port_lock);
      setTgToken('');
      if (res.port_lock?.safe_mode_pending) {
        onToast('Port Kilidi Safe Mode ile açıldı! Kalıcı olması için 5 dk içinde Telegram üzerinden onaylayın.');
      } else {
        onToast('Panel Giriş Kalkanı ve Telegram ayarları kaydedildi.');
      }
    });

  const appendMyIP = () => {
    const existing = cfg.ip_whitelist_csv
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
    if (!existing.includes(yourIP)) {
      existing.push(yourIP);
      setCfg((p) => ({ ...p, ip_whitelist_csv: existing.join(', ') }));
    }
  };

  const appendMyBreakGlassIP = () => {
    if (yourIP === '127.0.0.1' || yourIP === '::1') {
      onToast('Mevcut IP yerel (127.0.0.1 / SSH tüneli); dış statik IP adresini manuel yazmalısın.');
      return;
    }
    const existing = cfg.break_glass_ips_csv
      .split(',')
      .map((s) => s.trim())
      .filter(Boolean);
    if (!existing.includes(yourIP)) {
      existing.push(yourIP);
      setCfg((p) => ({ ...p, break_glass_ips_csv: existing.join(', ') }));
    }
  };

  const generateRandomStealth = () => {
    const rand = Math.random().toString(36).slice(2, 10);
    setCfg((p) => ({ ...p, stealth_path: `/kapi-${rand}` }));
  };

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      {/* Ephemeral Knock-to-Open Tunnel Live Strip */}
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <div>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
              <Zap size={15} color="var(--accent-primary)" />
              <span>Geçici Panel Tüneli (Knock-to-Open Cloudflare Quick Tunnel)</span>
            </h3>
            <div style={{ fontSize: 12, color: 'var(--text-muted)', marginTop: 2 }}>
              İhtiyaç anında tek tıkla (veya Telegram botundan) rastgele geçici HTTPS tüneli aç, işin bitince anında kapat.
            </div>
          </div>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
            <button
              type="button"
              className="btn"
              disabled={busy !== null}
              onClick={() =>
                void run('magic-link', async () => {
                  const res = await api<{ magic_url: string; expires_sec: number }>('/api/v1/security/magic-link', { method: 'POST' });
                  const full = res.magic_url.startsWith('http') ? res.magic_url : `${window.location.origin}${res.magic_url}`;
                  setMagicLink(full);
                  void navigator.clipboard?.writeText(full);
                  onToast('Tek kullanımlık 5 dakikalık Magic Login linki üretildi ve kopyalandı!');
                })
              }
            >
              {busy === 'magic-link' ? <Loader2 size={12} className="t-spin" /> : <KeyRound size={12} />}
              <span>Tek Kullanımlık Giriş Linki (5 dk)</span>
            </button>
            {ephemeral.active || (portLock.enabled && !portLock.ports_locked && !portLock.safe_mode_pending) ? (
              <button
                type="button"
                className="btn btn-danger-ghost"
                disabled={busy !== null}
                onClick={() =>
                  void run('close-eph', async () => {
                    const res = await api<{ ephemeral: EphemeralState; port_lock?: PortLockState }>('/api/v1/security/ephemeral-tunnel/close', { method: 'POST' });
                    setEphemeral(res.ephemeral);
                    if (res.port_lock) setPortLock(res.port_lock);
                    onToast(cfg.port_lock_enabled ? 'Tünel kapatıldı ve yönetim portları tekrar kilitlendi.' : 'Geçici panel tüneli kapatıldı.');
                  })
                }
              >
                {busy === 'close-eph' ? <Loader2 size={12} className="t-spin" /> : <Power size={12} />}
                <span>{cfg.port_lock_enabled ? 'Tüneli & Portları Kapat' : 'Tüneli Kapat'}</span>
              </button>
            ) : (
              <button
                type="button"
                className="btn btn-primary"
                disabled={busy !== null}
                onClick={() =>
                  void run('open-eph', async () => {
                    const res = await api<{ ephemeral: EphemeralState; port_lock?: PortLockState }>('/api/v1/security/ephemeral-tunnel/open', {
                      method: 'POST',
                      body: JSON.stringify({ ttl_minutes: cfg.ephemeral_ttl_min }),
                    });
                    setEphemeral(res.ephemeral);
                    if (res.port_lock) setPortLock(res.port_lock);
                    onToast(cfg.port_lock_enabled ? 'Cloudflare Tüneli ve yönetim portları açıldı!' : 'Geçici Cloudflare Panel Tüneli açıldı!');
                  })
                }
              >
                {busy === 'open-eph' ? <Loader2 size={12} className="t-spin" /> : <Zap size={12} />}
                <span>
                  {cfg.ephemeral_ttl_min === 0 ? 'Tünel Aç (Süresiz)' : `Geçici Tünel Aç (${cfg.ephemeral_ttl_min} dk)`}
                </span>
              </button>
            )}
          </div>
        </div>

        {portLock.safe_mode_pending && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              flexWrap: 'wrap',
              gap: 10,
              padding: '10px 14px',
              borderRadius: 9,
              border: '1px solid rgba(245,158,11,0.5)',
              background: 'rgba(245,158,11,0.1)',
              fontSize: 12.5,
            }}
          >
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
              <ShieldAlert size={15} color="#f59e0b" />
              <span>
                <strong>Safe Mode Onayı Bekleniyor:</strong> Telegram botuna gönderilen onay butonuna 5 dk içinde basmazsan port kilidi otomatik geri alınır.
              </span>
            </span>
            <button type="button" className="btn" onClick={() => void load(true)}>
              <RefreshCw size={12} /> Durumu Yenile
            </button>
          </div>
        )}

        {portLock.last_error && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 8,
              padding: '9px 13px',
              borderRadius: 9,
              border: '1px solid rgba(239,68,68,0.45)',
              background: 'rgba(239,68,68,0.1)',
              fontSize: 12,
              color: '#fca5a5',
            }}
          >
            <ShieldAlert size={14} color="#ef4444" />
            <span>
              <strong>Firewall / Port Kilidi Hatası:</strong> <code className="mono">{portLock.last_error}</code>
            </span>
          </div>
        )}

        {ephemeral.active && ephemeral.access_url && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              flexWrap: 'wrap',
              gap: 10,
              padding: '10px 14px',
              borderRadius: 9,
              border: '1px solid rgba(16,185,129,0.4)',
              background: 'var(--status-ok-soft)',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap', fontSize: 12.5 }}>
              <CheckCircle2 size={15} color="var(--status-ok)" />
              <strong className="mono">{ephemeral.public_url}</strong>
              <span className="badge mono">{ephemeral.simulated ? 'simülasyon' : 'canlı cloudflared'}</span>
              {ephemeral.expires_at ? (
                <span className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                  Bitiş: {new Date(ephemeral.expires_at).toLocaleTimeString()}
                </span>
              ) : (
                <span className="badge mono">Kapatılana kadar açık</span>
              )}
            </div>
            <div style={{ display: 'flex', gap: 6 }}>
              <button type="button" className="btn" onClick={() => copy(ephemeral.access_url || '')}>
                <Copy size={12} /> Giriş Linkini Kopyala
              </button>
              <a
                href={ephemeral.access_url}
                target="_blank"
                rel="noreferrer"
                className="btn btn-primary"
                style={{ textDecoration: 'none' }}
              >
                <span>Aç</span>
                <ExternalLink size={11} />
              </a>
            </div>
          </div>
        )}
        {magicLink && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              flexWrap: 'wrap',
              gap: 10,
              padding: '9px 13px',
              borderRadius: 9,
              border: '1px solid var(--border-accent)',
              background: 'var(--bg-canvas)',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, minWidth: 0, flex: 1 }}>
              <KeyRound size={14} color="var(--accent-primary)" />
              <span className="mono" style={{ fontSize: 11.5, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                {magicLink}
              </span>
              <span className="badge mono">1x · 5 dk</span>
            </div>
            <div style={{ display: 'flex', gap: 6 }}>
              <button type="button" className="btn" onClick={() => copy(magicLink)}>
                <Copy size={11} /> Kopyala
              </button>
              <button type="button" className="btn" onClick={() => setMagicLink('')}>
                Kapat
              </button>
            </div>
          </div>
        )}
      </section>

      <div className="form-grid-2" style={{ alignItems: 'start' }}>
        {/* Left: Core Access Shield (Stealth Path, IP Whitelist, Country, Tunnel-Only) */}
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
              <ShieldCheck size={15} color="var(--accent-primary)" />
              <span>Giriş Kapısı &amp; IP Kalkanı</span>
            </h3>
            <span className="badge mono">IP: {yourIP}</span>
          </div>

          {/* 1. Stealth Path Gate */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8, paddingBottom: 12, borderBottom: '1px solid var(--border-subtle)' }}>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
              <div>
                <div style={{ fontWeight: 600, fontSize: 13 }}>Gizli Giriş Yolu (Stealth Path)</div>
                <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                  Doğrudan porta girenler login ekranını görmez; yalnızca gizli adrese girenler geçer.
                </div>
              </div>
              <ToggleSwitch checked={cfg.stealth_enabled} onChange={(v) => setCfg((p) => ({ ...p, stealth_enabled: v }))} />
            </div>

            {cfg.stealth_enabled && (
              <div className="form-grid-2">
                <label className="field">
                  <FieldLabel label="Gizli Yol (örn. /kapi-7x9a)" />
                  <div style={{ display: 'flex', gap: 6 }}>
                    <input
                      className="input mono"
                      placeholder="/kapi-7x9a"
                      value={cfg.stealth_path}
                      onChange={(e) => setCfg((p) => ({ ...p, stealth_path: e.target.value }))}
                    />
                    <button type="button" className="btn" onClick={generateRandomStealth} title="Rastgele Üret">
                      <RefreshCw size={12} />
                    </button>
                  </div>
                </label>
                <div className="field">
                  <FieldLabel label="Yetkisiz İstek Yanıtı" />
                  <Select
                    value={cfg.stealth_drop_mode}
                    onChange={(v) => setCfg((p) => ({ ...p, stealth_drop_mode: v as '404' | 'drop' }))}
                    options={[
                      { value: '404', label: 'Sessiz 404 (İz Bırakmaz)' },
                      { value: 'drop', label: 'Bağlantıyı Kes (Zero-Byte Drop)' },
                    ]}
                  />
                </div>
              </div>
            )}
          </div>

          {/* 2. IP Whitelist */}
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8, paddingBottom: 12, borderBottom: '1px solid var(--border-subtle)' }}>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
              <div>
                <div style={{ fontWeight: 600, fontSize: 13 }}>IP / CIDR Beyaz Liste (Whitelist)</div>
                <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                  Yalnızca izin verilen IP veya ağlar panele ulaşabilir (geçici tünel linki bu kilidi aşar).
                </div>
              </div>
              <ToggleSwitch checked={cfg.ip_whitelist_enabled} onChange={(v) => setCfg((p) => ({ ...p, ip_whitelist_enabled: v }))} />
            </div>

            {cfg.ip_whitelist_enabled && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                  <FieldLabel label="İzinli IP / CIDR (virgülle ayır)" />
                  <button type="button" className="link-btn mono" onClick={appendMyIP}>
                    + Mevcut IP'mi Ekle ({yourIP})
                  </button>
                </div>
                <input
                  className="input mono"
                  placeholder="127.0.0.1, 192.168.1.0/24"
                  value={cfg.ip_whitelist_csv}
                  onChange={(e) => setCfg((p) => ({ ...p, ip_whitelist_csv: e.target.value }))}
                />
              </div>
            )}
          </div>

          {/* 3. Country Filter & Tunnel-Only */}
          <div className="form-grid-2">
            <label className="field">
              <FieldLabel label="Ülke Kısıtlaması (Cloudflare ISO-2)" />
              <input
                className="input mono"
                placeholder="TR, DE (boş = tüm ülkeler)"
                value={cfg.country_whitelist_csv}
                onChange={(e) => setCfg((p) => ({ ...p, country_whitelist_csv: e.target.value }))}
              />
            </label>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', paddingTop: 18 }}>
              <div>
                <div style={{ fontWeight: 600, fontSize: 12.5 }}>Sadece Tünel / Lokal Mod</div>
                <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>Dış IP'den direkt bağlantıyı reddet</div>
              </div>
              <ToggleSwitch checked={cfg.tunnel_only_mode} onChange={(v) => setCfg((p) => ({ ...p, tunnel_only_mode: v }))} />
            </div>
          </div>

          {/* Emergency Recovery Hint */}
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 8,
              padding: '8px 11px',
              borderRadius: 8,
              background: 'var(--bg-canvas)',
              border: '1px solid var(--border-subtle)',
              fontSize: 11.5,
            }}
          >
            <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, color: 'var(--text-secondary)' }}>
              <Terminal size={13} color="var(--accent-primary)" />
              Acil Kilit Açma Komutu:
            </span>
            <button type="button" className="copy-chip mono" onClick={() => copy('tulpar unlock')}>
              <span>tulpar unlock</span>
              <Copy size={10} />
            </button>
          </div>
        </section>

        {/* Right: Telegram Remote Guard Bot */}
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
              <Send size={15} color="var(--accent-primary)" />
              <span>Telegram Uzaktan Erişim Kalkanı</span>
            </h3>
            <ToggleSwitch checked={cfg.telegram_enabled} onChange={(v) => setCfg((p) => ({ ...p, telegram_enabled: v }))} />
          </div>

          <div style={{ fontSize: 12, color: 'var(--text-secondary)', lineHeight: 1.5 }}>
            Telegram botundan <strong>⚡ Tünel Aç &amp; Otomatik Gir</strong> (<code>/giris</code>) dediğinde rastgele Cloudflare Tüneli + <strong>tek kullanımlık şifresiz giriş linki</strong> üretilir. Sistem/Watchdog uyarıları da bu Telegram'a otomatik düşer.
          </div>

          <label className="field">
            <FieldLabel label={cfg.has_telegram_token ? 'Telegram Bot Token (Kayıtlı — değiştirmek için gir)' : 'Telegram Bot Token (@BotFather)'} />
            <PasswordInput
              placeholder="123456789:AAH..."
              value={tgToken}
              onChange={(e) => setTgToken(e.target.value)}
            />
          </label>

          <div className="form-grid-2">
            <label className="field">
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', gap: 6 }}>
                <FieldLabel label="Yetkili Özel Telegram Chat ID'leri (virgülle çoklu)" />
                <button
                  type="button"
                  className="link-btn mono"
                  disabled={busy !== null || (!cfg.has_telegram_token && !tgToken)}
                  onClick={() =>
                    void run('detect-chat', async () => {
                      if (!pairingCode) {
                        const codeRes = await api<{ code: string }>('/api/v1/security/telegram/pairing-code', { method: 'POST' });
                        setPairingCode(codeRes.code);
                        void navigator.clipboard?.writeText(`/start ${codeRes.code}`);
                        onToast(`Eşleştirme kodu üretildi ve kopyalandı! Telegram botuna özelden "/start ${codeRes.code}" yazıp tekrar bu butona bas.`);
                        return;
                      }
                      const res = await api<{ chat_id: string; sender: string; paired?: boolean }>('/api/v1/security/telegram/detect-chat-id', {
                        method: 'POST',
                        body: JSON.stringify({ bot_token: tgToken, pairing_code: pairingCode }),
                      });
                      const existing = cfg.telegram_chat_id
                        .split(',')
                        .map((s) => s.trim())
                        .filter(Boolean);
                      if (!existing.includes(res.chat_id)) existing.push(res.chat_id);
                      setCfg((p) => ({ ...p, telegram_chat_id: existing.join(', '), telegram_enabled: true }));
                      setPairingCode('');
                      setTgToken('');
                      onToast(`Özel sohbet doğrulandı ve eklendi: ${res.chat_id} (${res.sender})`);
                    })
                  }
                  title="Güvenli eşleştirme kodu üretir; yabancı kişilerin bota mesaj atarak admin olmasını engeller"
                >
                  {busy === 'detect-chat' ? <Loader2 size={11} className="t-spin" /> : <Radar size={11} />}
                  <span>{pairingCode ? `Kodu Doğrula (${pairingCode})` : 'Güvenli Eşleştir'}</span>
                </button>
              </div>
              <input
                className="input mono"
                placeholder="Pozitif kullanıcı ID'leri: 123456789, 987654321"
                value={cfg.telegram_chat_id}
                onChange={(e) => setCfg((p) => ({ ...p, telegram_chat_id: e.target.value }))}
              />
              {pairingCode && (
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 6, fontSize: 11, color: '#f59e0b', marginTop: 4 }}>
                  <span>
                    Telegram botuna özelden <code>/start {pairingCode}</code> yaz, sonra <strong>Kodu Doğrula</strong> butonuna bas.
                  </span>
                  <button type="button" className="link-btn mono" onClick={() => setPairingCode('')}>
                    Sıfırla
                  </button>
                </div>
              )}
            </label>
            <div className="field">
              <FieldLabel label="Tünel Açık Kalma Süresi" />
              <Select
                value={String(cfg.ephemeral_ttl_min)}
                onChange={(v) => setCfg((p) => ({ ...p, ephemeral_ttl_min: Number(v) }))}
                options={[
                  { value: '0', label: 'Kapatılana Kadar Açık (Süresiz — Önerilen)' },
                  { value: '15', label: '15 dakika' },
                  { value: '30', label: '30 dakika' },
                  { value: '60', label: '1 saat' },
                  { value: '120', label: '2 saat' },
                  { value: '240', label: '4 saat' },
                ]}
              />
            </div>
          </div>

          {/* Telegram Port-Lock (Zero-Exposure Management Mode) */}
          <div
            style={{
              display: 'flex',
              flexDirection: 'column',
              gap: 10,
              padding: '12px',
              borderRadius: 9,
              border: cfg.port_lock_enabled ? '1px solid var(--border-accent)' : '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
              <div>
                <div style={{ fontWeight: 600, fontSize: 13, display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                  <Lock size={13} color="var(--accent-primary)" />
                  <span>Telegram Port Kilidi (Zero-Exposure Modu)</span>
                  {cfg.port_lock_enabled && (
                    <span className="badge mono">
                      {portLock.safe_mode_pending ? 'Safe Mode (5 dk)' : portLock.ports_locked ? 'Kilitli' : 'Geçici Açık'}
                    </span>
                  )}
                </div>
                <div style={{ fontSize: 11.5, color: 'var(--text-muted)', marginTop: 2 }}>
                  Aktif edildiğinde aşağıdaki yönetim portları dışarıya kapatılır; yalnızca yetkili kişiler Telegram&apos;dan tünel açınca portlar + Cloudflare URL açılır, kapatınca tekrar kilitlenir.
                </div>
              </div>
              <ToggleSwitch
                checked={cfg.port_lock_enabled}
                onChange={(v) => setCfg((p) => ({ ...p, port_lock_enabled: v }))}
              />
            </div>

            {cfg.port_lock_enabled && (
              <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
                <label className="field">
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <FieldLabel label="Kilitlenecek Yönetim Portları (TCP)" />
                    <button
                      type="button"
                      className="link-btn mono"
                      onClick={() => setCfg((p) => ({ ...p, port_lock_ports_csv: detectedPorts }))}
                    >
                      Otomatik Doldur ({detectedPorts})
                    </button>
                  </div>
                  <input
                    className="input mono"
                    placeholder="21,22,2022,8443,25416"
                    value={cfg.port_lock_ports_csv}
                    onChange={(e) => setCfg((p) => ({ ...p, port_lock_ports_csv: e.target.value }))}
                  />
                </label>

                <label className="field">
                  <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                    <FieldLabel label="Her Zaman Açık Kurtarma IP'leri (Break-Glass IP/CIDR)" />
                    <button type="button" className="link-btn mono" onClick={appendMyBreakGlassIP}>
                      + Mevcut IP&apos;mi Ekle ({yourIP})
                    </button>
                  </div>
                  <input
                    className="input mono"
                    placeholder="Opsiyonel — örn. ofis/VPN statik IP (boş = sadece Telegram + VNC)"
                    value={cfg.break_glass_ips_csv}
                    onChange={(e) => setCfg((p) => ({ ...p, break_glass_ips_csv: e.target.value }))}
                  />
                </label>

                <div style={{ fontSize: 11.5, color: 'var(--text-muted)', lineHeight: 1.45 }}>
                  🛡️ <strong>Güvenlik Korumaları:</strong> Kaydettiğinde <strong>5 dk Safe Mode</strong> başlar (Telegram&apos;dan onaylamazsan portlar otomatik geri açılır). Web/Mail portları (80, 443, 25, 465, 587, 993, 53) açık kalır. Konsoldan acil çıkış: <code>tulpar unlock</code>
                </div>
              </div>
            )}
          </div>

          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
            <div>
              <div style={{ fontWeight: 600, fontSize: 12.5 }}>Anlık Giriş &amp; Saldırı Bildirimi</div>
              <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>Başarılı ve başarısız panel girişlerini Telegram'a bildir</div>
            </div>
            <ToggleSwitch checked={cfg.telegram_notify_login} onChange={(v) => setCfg((p) => ({ ...p, telegram_notify_login: v }))} />
          </div>

          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', justifyContent: 'flex-end', paddingTop: 6 }}>
            <button
              type="button"
              className="btn"
              disabled={busy !== null || (!cfg.has_telegram_token && !tgToken)}
              onClick={() =>
                void run('test-tg', async () => {
                  await api('/api/v1/security/telegram/test', { method: 'POST' });
                  onToast('Telegram test mesajı ve kontrol butonları gönderildi!');
                })
              }
            >
              {busy === 'test-tg' ? <Loader2 size={12} className="t-spin" /> : <Send size={12} />}
              <span>Telegram Test &amp; Menü Gönder</span>
            </button>
            <button type="button" className="btn btn-primary" disabled={busy !== null || loadFailed} onClick={() => void saveAll()}>
              {busy === 'save' ? <Loader2 size={12} className="t-spin" /> : <Save size={12} />}
              <span>Tüm Güvenlik Ayarlarını Kaydet</span>
            </button>
          </div>
        </section>
      </div>

      {/* Active Sessions */}
      <ActiveSessionsCard onToast={onToast} />

      {/* Unused icon references kept clean */}
      <span style={{ display: 'none' }}>
        <Globe size={1} />
        <Lock size={1} />
        <ShieldAlert size={1} />
      </span>
    </div>
  );
}
