import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { KeyRound, Lock, Moon, ShieldCheck, Sun, UserPlus } from 'lucide-react';
import type { HealthInfo, User } from '../types';
import { PasswordInput } from './UI';

interface AuthViewsProps {
  health: HealthInfo;
  theme: 'dark' | 'light';
  onToggleTheme: () => void;
  onToggleLang: () => void;
  onAuthenticated: (user: User) => void;
}

export function AuthViews({ health, theme, onToggleTheme, onToggleLang, onAuthenticated }: AuthViewsProps) {
  const { t, i18n } = useTranslation();

  // Setup state
  const [setupUser, setSetupUser] = useState('admin');
  const [setupEmail, setSetupEmail] = useState('admin@tulparos.local');
  const [setupPass, setSetupPass] = useState('');
  const [setupToken, setSetupToken] = useState('');
  const [seedDemo, setSeedDemo] = useState(health.sandbox);

  // Login state
  const [login, setLogin] = useState('admin');
  const [password, setPassword] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [totpRequired, setTotpRequired] = useState(false);

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submitSetup = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const res = await fetch('/api/v1/auth/setup', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          username: setupUser,
          email: setupEmail,
          password: setupPass,
          locale: i18n.language === 'en' ? 'en' : 'tr',
          seed_demo: seedDemo,
          ...(health.setup_token_required ? { setup_token: setupToken.trim() } : {}),
        }),
      });
      const data = (await res.json()) as { user?: User; error?: string };
      if (!res.ok || !data.user) {
        setError(data.error || 'Setup failed');
        return;
      }
      onAuthenticated(data.user);
    } finally {
      setBusy(false);
    }
  };

  const submitLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const res = await fetch('/api/v1/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ login, password, totp_code: totpCode }),
      });
      const data = (await res.json()) as { user?: User; totp_required?: boolean; error?: string };
      if (data.totp_required) {
        setTotpRequired(true);
        return;
      }
      if (!res.ok || !data.user) {
        setError(data.error || 'Login failed');
        return;
      }
      onAuthenticated(data.user);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="auth-shell">
      <div className="auth-topbar">
        <span className="badge badge-spark mono">
          {health.mode} · v{health.version}
        </span>
        <div style={{ display: 'flex', gap: 6 }}>
          <button type="button" className="btn" onClick={onToggleLang}>
            {i18n.language.toUpperCase()}
          </button>
          <button type="button" className="btn btn-icon" onClick={onToggleTheme} aria-label="Toggle theme">
            {theme === 'dark' ? <Sun size={14} /> : <Moon size={14} />}
          </button>
        </div>
      </div>

      <div className="auth-card">
        <div className="brand-logo-wrap" style={{ justifyContent: 'center', marginBottom: 14 }}>
          <img src="/tulpar-logo.png" alt="TulparOS" style={{ height: 46, width: 'auto' }} />
        </div>

        {health.needs_setup ? (
          <>
            <h1 className="auth-title">{t('auth.setupTitle')}</h1>
            <p className="auth-sub">{t('auth.setupSub')}</p>

            {error && <div className="auth-error">{error}</div>}

            <form className="form-stack" onSubmit={submitSetup}>
              <label className="field">
                <span>{t('auth.username')}</span>
                <input
                  className="input"
                  value={setupUser}
                  onChange={(e) => setSetupUser(e.target.value)}
                  required
                />
              </label>
              <label className="field">
                <span>{t('auth.email')}</span>
                <input
                  className="input"
                  type="email"
                  value={setupEmail}
                  onChange={(e) => setSetupEmail(e.target.value)}
                  required
                />
              </label>
              <label className="field">
                <span>{t('auth.password')}</span>
                <PasswordInput
                  minLength={8}
                  placeholder="••••••••"
                  value={setupPass}
                  onChange={(e) => setSetupPass(e.target.value)}
                  required
                />
              </label>

              {health.setup_token_required && (
                <label className="field">
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                    <KeyRound size={13} />
                    {t('auth.setupToken')}
                  </span>
                  <input
                    className="input mono"
                    placeholder="32-char hex token (setup.token)"
                    value={setupToken}
                    onChange={(e) => setSetupToken(e.target.value)}
                    required
                  />
                  <small style={{ color: 'var(--text-muted)', fontSize: 11, lineHeight: 1.4 }}>
                    {t('auth.setupTokenHint')}
                  </small>
                </label>
              )}

              <label className="check-box">
                <input
                  type="checkbox"
                  checked={seedDemo}
                  onChange={(e) => setSeedDemo(e.target.checked)}
                />
                <span>{t('auth.seedDemo')}</span>
              </label>

              <button type="submit" className="btn btn-primary" disabled={busy} style={{ width: '100%', padding: '9px 12px' }}>
                <UserPlus size={14} />
                {busy ? '...' : t('auth.setupAction')}
              </button>
            </form>
          </>
        ) : (
          <>
            <h1 className="auth-title">{t('auth.loginTitle')}</h1>
            <p className="auth-sub">{t('auth.loginSub')}</p>

            {error && <div className="auth-error">{error}</div>}

            <form className="form-stack" onSubmit={submitLogin}>
              <label className="field">
                <span>{t('auth.usernameOrEmail')}</span>
                <input
                  className="input"
                  value={login}
                  onChange={(e) => setLogin(e.target.value)}
                  required
                  autoFocus
                />
              </label>
              <label className="field">
                <span>{t('auth.password')}</span>
                <PasswordInput
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  required
                />
              </label>

              {totpRequired && (
                <label className="field">
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                    <KeyRound size={13} />
                    {t('auth.totpCode')}
                  </span>
                  <input
                    className="input mono"
                    placeholder="123456"
                    maxLength={6}
                    value={totpCode}
                    onChange={(e) => setTotpCode(e.target.value)}
                    required
                    autoFocus
                  />
                </label>
              )}

              <button type="submit" className="btn btn-primary" disabled={busy} style={{ width: '100%', padding: '9px 12px' }}>
                <Lock size={14} />
                {busy ? '...' : t('auth.loginAction')}
              </button>
            </form>
          </>
        )}

        <div className="auth-foot mono">
          <ShieldCheck size={13} color="var(--status-ok)" />
          <span>Argon2id · AES-256-GCM · Zero Telemetry</span>
        </div>
      </div>
    </div>
  );
}
