import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { Globe, Loader2, Lock, Mail, Moon, ShieldCheck, Sun } from 'lucide-react';
import { ProMailWorkspace } from './Webmail';
import { PasswordInput } from './UI';
import '../styles/webmail.css';

interface MeResponse {
  authenticated: boolean;
  mailbox?: { id: string; address: string };
  brand?: { name: string; accent: string };
  transport?: string;
}

export function StandaloneWebmailApp() {
  const { t, i18n } = useTranslation();
  const [theme, setTheme] = useState<'dark' | 'light'>(() => {
    return (localStorage.getItem('tulpar_theme') as 'dark' | 'light') || 'dark';
  });
  const [checking, setChecking] = useState(true);
  const [me, setMe] = useState<MeResponse | null>(null);
  const [email, setEmail] = useState(() => {
    const p = new URLSearchParams(window.location.search);
    return p.get('email') || '';
  });
  const [password, setPassword] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    localStorage.setItem('tulpar_theme', theme);
  }, [theme]);

  const brandName = me?.brand?.name || 'TulparOS';

  useEffect(() => {
    document.title = me?.authenticated && me.mailbox?.address
      ? `${me.mailbox.address} — ${brandName} Webmail`
      : `${brandName} Webmail`;
  }, [me, brandName]);

  const loadMe = useCallback(async () => {
    try {
      const res = await fetch('/api/v1/wm-client/me', { credentials: 'include' });
      const data = (await res.json()) as MeResponse;
      setMe(data);
    } catch {
      setMe({ authenticated: false });
    }
  }, []);

  useEffect(() => {
    let active = true;
    void (async () => {
      const params = new URLSearchParams(window.location.search);
      const ssoToken = params.get('sso');
      if (ssoToken) {
        // Strip single-use SSO token from URL bar immediately
        window.history.replaceState({}, '', '/webmail');
        try {
          const res = await fetch('/api/v1/wm-client/sso-exchange', {
            method: 'POST',
            credentials: 'include',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ token: ssoToken }),
          });
          if (!res.ok) {
            const errBody = await res.json().catch(() => ({}));
            if (active) setError(errBody.error || 'expired');
          }
        } catch {
          if (active) setError('unavailable');
        }
      }
      if (active) {
        await loadMe();
        setChecking(false);
      }
    })();
    return () => {
      active = false;
    };
  }, [loadMe]);

  const handleLogin = async (e: FormEvent) => {
    e.preventDefault();
    if (submitting) return;
    setSubmitting(true);
    setError('');
    try {
      const res = await fetch('/api/v1/wm-client/login', {
        method: 'POST',
        credentials: 'include',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ email: email.trim(), password }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) {
        setError(data.error || 'login');
        return;
      }
      setPassword('');
      await loadMe();
    } catch {
      setError('unavailable');
    } finally {
      setSubmitting(false);
    }
  };

  const handleLogout = async () => {
    try {
      await fetch('/api/v1/wm-client/logout', { method: 'POST', credentials: 'include' });
    } finally {
      setMe((prev) => ({ authenticated: false, brand: prev?.brand, transport: prev?.transport }));
    }
  };

  const toggleLang = () => {
    const next = i18n.language === 'tr' ? 'en' : 'tr';
    void i18n.changeLanguage(next);
    localStorage.setItem('tulpar_lang', next);
  };

  if (checking) {
    return (
      <div className="wm-standalone-login-shell">
        <div className="wm-empty">
          <Loader2 size={24} className="t-spin" />
          <span>{t('common.loading')}</span>
        </div>
      </div>
    );
  }

  if (me?.authenticated && me.mailbox) {
    return (
      <ProMailWorkspace
        initialBox={me.mailbox}
        standalone
        brandName={brandName}
        theme={theme}
        onToggleTheme={() => setTheme((cur) => (cur === 'dark' ? 'light' : 'dark'))}
        onToggleLang={toggleLang}
        onLogout={() => void handleLogout()}
      />
    );
  }

  return (
    <div className="wm-standalone-login-shell">
      <div className="wm-login-topbar">
        <div className="wm-brand">
          <span className="wm-brand-icon">
            <Mail size={16} />
          </span>
          <strong>{brandName} Webmail</strong>
        </div>
        <div style={{ display: 'flex', gap: 6 }}>
          <button type="button" className="btn" onClick={toggleLang}>
            <Globe size={13} /> {i18n.language.toUpperCase()}
          </button>
          <button
            type="button"
            className="btn btn-icon"
            onClick={() => setTheme((cur) => (cur === 'dark' ? 'light' : 'dark'))}
            aria-label="Theme"
          >
            {theme === 'dark' ? <Sun size={14} /> : <Moon size={14} />}
          </button>
        </div>
      </div>

      <main className="wm-login-center">
        <form className="card wm-login-card form-stack" onSubmit={handleLogin}>
          <div className="wm-login-head">
            <span className="wm-login-badge">
              <Mail size={22} />
            </span>
            <div>
              <h1>{brandName} Webmail</h1>
              <p>{t('wm.standaloneLoginSub')}</p>
            </div>
          </div>

          {error && (
            <div className="wm-banner err" style={{ borderRadius: 8, border: '1px solid currentColor' }} role="alert">
              <span>{t(`wm.${error}`, { defaultValue: error })}</span>
            </div>
          )}

          <label className="field">
            {t('wm.emailAddress')}
            <input
              type="email"
              className="input mono"
              autoComplete="username"
              autoFocus
              required
              placeholder="info@domain.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />
          </label>

          <label className="field">
            {t('wm.password')}
            <PasswordInput
              autoComplete="current-password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
          </label>

          <button type="submit" className="btn btn-primary wm-login-submit" disabled={submitting}>
            {submitting ? <Loader2 size={15} className="t-spin" /> : <Lock size={14} />}
            {t('wm.signIn')}
          </button>

          <div className="wm-login-foot">
            <ShieldCheck size={13} />
            <span>{t('wm.standaloneSecurityNote')}</span>
          </div>
        </form>
      </main>
    </div>
  );
}
