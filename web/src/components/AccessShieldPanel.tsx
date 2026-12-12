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
  ephemeral_ttl_min: number;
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
    ephemeral_ttl_min: 30,
  });
  const [tgToken, setTgToken] = useState('');
  const [ephemeral, setEphemeral] = useState<EphemeralState>({ active: false });
  const [magicLink, setMagicLink] = useState<string>('');
  const [yourIP, setYourIP] = useState('127.0.0.1');
  const [busy, setBusy] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await api<{ shield: ShieldConfig; ephemeral: EphemeralState; your_ip: string }>('/api/v1/security/shield');
      setCfg(res.shield);
      setEphemeral(res.ephemeral || { active: false });
      if (res.your_ip) setYourIP(res.your_ip);
    } catch {
      // ignore
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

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
      const res = await api<{ shield: ShieldConfig; ephemeral: EphemeralState }>('/api/v1/security/shield', {
        method: 'PUT',
        body: JSON.stringify({ ...cfg, telegram_bot_token: tgToken }),
      });
      setCfg(res.shield);
      setTgToken('');
      onToast('Panel Giriş Kalkanı ve Telegram ayarları kaydedildi.');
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
                  onToast('Tek kullanımlık 2 dakikalık Magic Login linki üretildi ve kopyalandı!');
                })
              }
            >
              {busy === 'magic-link' ? <Loader2 size={12} className="t-spin" /> : <KeyRound size={12} />}
              <span>Tek Kullanımlık Giriş Linki (2 dk)</span>
            </button>
            {ephemeral.active ? (
              <button
                type="button"
                className="btn btn-danger-ghost"
                disabled={busy !== null}
                onClick={() =>
                  void run('close-eph', async () => {
                    const res = await api<{ ephemeral: EphemeralState }>('/api/v1/security/ephemeral-tunnel/close', { method: 'POST' });
                    setEphemeral(res.ephemeral);
                    onToast('Geçici panel tüneli kapatıldı.');
                  })
                }
              >
                {busy === 'close-eph' ? <Loader2 size={12} className="t-spin" /> : <Power size={12} />}
                <span>Tüneli Kapat</span>
              </button>
            ) : (
              <button
                type="button"
                className="btn btn-primary"
                disabled={busy !== null}
                onClick={() =>
                  void run('open-eph', async () => {
                    const res = await api<{ ephemeral: EphemeralState }>('/api/v1/security/ephemeral-tunnel/open', {
                      method: 'POST',
                      body: JSON.stringify({ ttl_minutes: cfg.ephemeral_ttl_min }),
                    });
                    setEphemeral(res.ephemeral);
                    onToast('Geçici Cloudflare Panel Tüneli açıldı!');
                  })
                }
              >
                {busy === 'open-eph' ? <Loader2 size={12} className="t-spin" /> : <Zap size={12} />}
                <span>Geçici Tünel Aç ({cfg.ephemeral_ttl_min} dk)</span>
              </button>
            )}
          </div>
        </div>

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
              {ephemeral.expires_at && (
                <span className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                  Bitiş: {new Date(ephemeral.expires_at).toLocaleTimeString()}
                </span>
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
              <span className="badge mono">1x · 2 dk</span>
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
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <FieldLabel label="Yetkili Telegram Chat ID" />
                <button
                  type="button"
                  className="link-btn mono"
                  disabled={busy !== null || (!cfg.has_telegram_token && !tgToken)}
                  onClick={() =>
                    void run('detect-chat', async () => {
                      const res = await api<{ chat_id: string; sender: string; shield?: ShieldConfig }>('/api/v1/security/telegram/detect-chat-id', {
                        method: 'POST',
                        body: JSON.stringify({ bot_token: tgToken }),
                      });
                      if (res.shield) {
                        setCfg(res.shield);
                      } else {
                        setCfg((p) => ({ ...p, telegram_chat_id: res.chat_id, telegram_enabled: true }));
                      }
                      setTgToken('');
                      onToast(`Chat ID otomatik yakalandı: ${res.chat_id} (${res.sender})`);
                    })
                  }
                  title="Önce Telegram'da botuna /start yaz, sonra bu butona bas"
                >
                  {busy === 'detect-chat' ? <Loader2 size={11} className="t-spin" /> : <Radar size={11} />}
                  <span>Chat ID'mi Yakala</span>
                </button>
              </div>
              <input
                className="input mono"
                placeholder="Önce bota /start yaz → Yakala"
                value={cfg.telegram_chat_id}
                onChange={(e) => setCfg((p) => ({ ...p, telegram_chat_id: e.target.value }))}
              />
            </label>
            <label className="field">
              <FieldLabel label="Otomatik Kapanış Süresi (dk)" />
              <input
                className="input mono"
                type="number"
                min={5}
                max={240}
                value={cfg.ephemeral_ttl_min}
                onChange={(e) => setCfg((p) => ({ ...p, ephemeral_ttl_min: Number(e.target.value) || 30 }))}
              />
            </label>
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
            <button type="button" className="btn btn-primary" disabled={busy !== null} onClick={() => void saveAll()}>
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
