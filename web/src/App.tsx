import { lazy, Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Activity,
  Archive,
  Check,
  CheckCircle2,
  ChevronDown,
  Clock,
  Cloud,
  Copy,
  Cpu,
  Database,
  FolderOpen,
  Globe,
  HardDrive,
  KeyRound,
  Layers,
  Loader2,
  LogOut,
  Mail,
  Menu,
  Moon,
  Network,
  Package as PackageIcon,
  Play,
  Plus,
  Puzzle,
  RefreshCw,
  RotateCw,
  Search,
  Server,
  Shield,
  ShieldAlert,
  ShieldCheck,
  Square,
  Sun,
  Terminal,
  Users,
  X,
  Zap,
} from 'lucide-react';
import { AuthViews } from './components/AuthViews';
import { subscribeBusy } from './api';
import { LiveTelemetryChart, RadialGauge, Sparkline } from './components/Charts';
import { PluginSlotList } from './components/PluginSlot';

const AccountsView = lazy(() => import('./components/AccountsView').then((m) => ({ default: m.AccountsView })));
const AutomationView = lazy(() => import('./components/AutomationView').then((m) => ({ default: m.AutomationView })));
const DomainsView = lazy(() => import('./components/DomainsView').then((m) => ({ default: m.DomainsView })));
const EcosystemView = lazy(() => import('./components/EcosystemView').then((m) => ({ default: m.EcosystemView })));
const HostingModulesView = lazy(() => import('./components/HostingModulesView').then((m) => ({ default: m.HostingModulesView })));
const PackagesView = lazy(() => import('./components/PackagesView').then((m) => ({ default: m.PackagesView })));
const PluginsView = lazy(() => import('./components/PluginsView').then((m) => ({ default: m.PluginsView })));
const RuntimesView = lazy(() => import('./components/RuntimesView').then((m) => ({ default: m.RuntimesView })));
const TulparOSAboutView = lazy(() => import('./components/TulparOSAboutView').then((m) => ({ default: m.TulparOSAboutView })));
const WebTerminal = lazy(() => import('./components/WebTerminal'));
import { parseRoute, pushRoute, type AppPageId, type ParsedRoute } from './router';
import type {
  ActiveSlotItem,
  AuditItem,
  HealthInfo,
  HostingPackage,
  LogLine,
  OverviewData,
  ServiceStatus,
  SystemMetrics,
  TelemetrySample,
  User,
} from './types';

type PageId = AppPageId;

function fmtGB(bytes: number): string {
  return `${(bytes / 1073741824).toFixed(1)} GB`;
}

function fmtRate(kbps: number): string {
  if (kbps >= 1024) return `${(kbps / 1024).toFixed(2)} MB/s`;
  return `${kbps.toFixed(1)} KB/s`;
}

function fmtUptime(sec: number, lang: string): string {
  const days = Math.floor(sec / 86400);
  const hrs = Math.floor((sec % 86400) / 3600);
  const mins = Math.floor((sec % 3600) / 60);
  if (lang === 'tr') {
    return days > 0 ? `${days}g ${hrs}sa ${mins}dk` : `${hrs}sa ${mins}dk`;
  }
  return days > 0 ? `${days}d ${hrs}h ${mins}m` : `${hrs}h ${mins}m`;
}

function calcStats(vals: number[]) {
  if (!vals.length) return { cur: 0, avg: 0, peak: 0 };
  const cur = vals[vals.length - 1];
  const peak = Math.max(...vals);
  const avg = vals.reduce((a, b) => a + b, 0) / vals.length;
  return { cur, avg, peak };
}

export function App() {
  const { t, i18n } = useTranslation();
  const [theme, setTheme] = useState<'dark' | 'light'>(() => {
    return (localStorage.getItem('tulpar_theme') as 'dark' | 'light') || 'dark';
  });

  const [health, setHealth] = useState<HealthInfo | null>(null);
  const [currentUser, setCurrentUser] = useState<User | null>(null);
  const [impersonator, setImpersonator] = useState<User | null>(null);
  const [authChecked, setAuthChecked] = useState(false);

  const [route, setRoute] = useState<ParsedRoute>(() => parseRoute());
  const activePage = route.page;

  const [metrics, setMetrics] = useState<SystemMetrics | null>(null);
  const [samples, setSamples] = useState<TelemetrySample[]>([]);
  const [services, setServices] = useState<ServiceStatus[]>([]);
  const [overview, setOverview] = useState<OverviewData | null>(null);
  const [audit, setAudit] = useState<AuditItem[]>([]);
  const [users, setUsers] = useState<User[]>([]);
  const [packages, setPackages] = useState<HostingPackage[]>([]);
  const [uiSlots, setUISlots] = useState<ActiveSlotItem[]>([]);

  const [chartTab, setChartTab] = useState<'compute' | 'network' | 'disk'>('compute');
  const [svcFilter, setSvcFilter] = useState<'all' | 'running' | 'stopped'>('all');
  const [busySvc, setBusySvc] = useState<string | null>(null);

  const [selectedSvc, setSelectedSvc] = useState<ServiceStatus | null>(null);
  const [drawerTab, setDrawerTab] = useState<'overview' | 'logs'>('overview');
  const [svcLogs, setSvcLogs] = useState<LogLine[]>([]);

  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [quickCreateOpen, setQuickCreateOpen] = useState(false);
  const [profileMenuOpen, setProfileMenuOpen] = useState(false);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [cmdQuery, setCmdQuery] = useState('');
  const [consoleOpen, setConsoleOpen] = useState(false);

  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [toast, setToast] = useState<string | null>(null);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    localStorage.setItem('tulpar_theme', theme);
  }, [theme]);

  // Apply White-Label accent color if customized on user/reseller branding
  useEffect(() => {
    const customAccent = currentUser?.branding?.accent_color;
    if (customAccent && /^#[0-9a-fA-F]{6}$/.test(customAccent)) {
      document.documentElement.style.setProperty('--accent-primary', customAccent);
    } else {
      document.documentElement.style.removeProperty('--accent-primary');
    }
  }, [currentUser]);

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    window.setTimeout(() => setToast(null), 2600);
  }, []);

  const [busyCount, setBusyCount] = useState(0);
  useEffect(() => subscribeBusy(setBusyCount), []);
  const [updateAvailable, setUpdateAvailable] = useState(false);

  useEffect(() => {
    if (!currentUser) return;
    void fetch('/api/v1/system/about')
      .then((r) => (r.ok ? r.json() : null))
      .then((d: { about?: { update_available?: boolean } } | null) => {
        if (d?.about?.update_available) setUpdateAvailable(true);
      })
      .catch(() => {});
  }, [currentUser]);

  const checkSession = useCallback(async () => {
    try {
      const hRes = await fetch('/api/v1/health');
      if (hRes.ok) setHealth((await hRes.json()) as HealthInfo);
      const meRes = await fetch('/api/v1/auth/me');
      if (meRes.ok) {
        const data = (await meRes.json()) as { user: User; impersonator?: User | null };
        setCurrentUser(data.user);
        setImpersonator(data.impersonator || null);
      } else {
        setCurrentUser(null);
        setImpersonator(null);
      }
    } finally {
      setAuthChecked(true);
    }
  }, []);

  const fetchDashboard = useCallback(async () => {
    if (!currentUser) return;
    try {
      const [hRes, tsRes, sRes, oRes, aRes, uRes, pRes, slotRes] = await Promise.all([
        fetch('/api/v1/health'),
        fetch('/api/v1/system/timeseries'),
        fetch('/api/v1/services'),
        fetch('/api/v1/system/overview'),
        fetch('/api/v1/audit'),
        fetch('/api/v1/users'),
        fetch('/api/v1/packages'),
        fetch('/api/v1/plugins/ui-slots'),
      ]);
      if (hRes.ok) setHealth((await hRes.json()) as HealthInfo);
      if (tsRes.ok) {
        const tsData = (await tsRes.json()) as { samples: TelemetrySample[]; latest: SystemMetrics };
        setSamples(tsData.samples || []);
        if (tsData.latest) setMetrics(tsData.latest);
      }
      if (sRes.ok) setServices(((await sRes.json()) as { services: ServiceStatus[] }).services || []);
      if (oRes.ok) setOverview((await oRes.json()) as OverviewData);
      if (aRes.ok) setAudit(((await aRes.json()) as { items: AuditItem[] }).items || []);
      if (uRes.ok) setUsers(((await uRes.json()) as { users: User[] }).users || []);
      if (pRes.ok) setPackages(((await pRes.json()) as { packages: HostingPackage[] }).packages || []);
      if (slotRes.ok) setUISlots(((await slotRes.json()) as { slots: ActiveSlotItem[] }).slots || []);
    } catch {
      // Transient restart resilience
    }
  }, [currentUser]);

  useEffect(() => {
    void checkSession();
  }, [checkSession]);

  useEffect(() => {
    if (!currentUser) return;
    void fetchDashboard();
    const timer = window.setInterval(() => void fetchDashboard(), 2500);
    return () => window.clearInterval(timer);
  }, [currentUser, fetchDashboard]);

  useEffect(() => {
    if (!selectedSvc) return;
    setDrawerTab('overview');
    void fetch(`/api/v1/services/${encodeURIComponent(selectedSvc.name)}/logs`)
      .then((r) => r.json())
      .then((d: { lines?: LogLine[] }) => setSvcLogs(d.lines || []))
      .catch(() => setSvcLogs([]));
  }, [selectedSvc]);

  useEffect(() => {
    const onPopState = () => {
      setRoute(parseRoute());
    };
    window.addEventListener('popstate', onPopState);
    return () => window.removeEventListener('popstate', onPopState);
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setCmdOpen((v) => !v);
        setCmdQuery('');
      } else if (e.key === 'Escape') {
        setCmdOpen(false);
        setSelectedSvc(null);
        setMobileMenuOpen(false);
        setQuickCreateOpen(false);
        setProfileMenuOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const runServiceAction = async (name: string, action: 'start' | 'stop' | 'restart') => {
    setBusySvc(name);
    try {
      const res = await fetch(`/api/v1/services/${encodeURIComponent(name)}/${action}`, { method: 'POST' });
      const body = (await res.json()) as { services?: ServiceStatus[]; error?: string };
      if (!res.ok) {
        showToast(body.error || 'Operation failed');
        return;
      }
      if (body.services) {
        setServices(body.services);
        if (selectedSvc?.name === name) {
          setSelectedSvc(body.services.find((s) => s.name === name) || null);
        }
      }
      showToast(t('services.actionOk', { service: name, action }));
      void fetchDashboard();
    } finally {
      setBusySvc(null);
    }
  };

  const handleImpersonate = async (targetId: string) => {
    const res = await fetch(`/api/v1/auth/impersonate/${targetId}`, { method: 'POST' });
    if (res.ok) {
      await checkSession();
      pushRoute('overview');
      setRoute({ page: 'overview' });
    } else {
      const d = (await res.json()) as { error?: string };
      showToast(d.error || 'Forbidden');
    }
  };

  const handleStopImpersonate = async () => {
    if ((await fetch('/api/v1/auth/stop-impersonate', { method: 'POST' })).ok) {
      await checkSession();
      pushRoute('accounts');
      setRoute({ page: 'accounts' });
    }
  };

  const handleLogout = async () => {
    await fetch('/api/v1/auth/logout', { method: 'POST' });
    setCurrentUser(null);
    setImpersonator(null);
  };

  const copyText = (key: string, val: string) => {
    void navigator.clipboard?.writeText(val);
    setCopiedKey(key);
    showToast(`${t('topbar.copied')}: ${val}`);
    window.setTimeout(() => setCopiedKey(null), 1500);
  };

  const toggleLang = () => {
    const next = i18n.language === 'tr' ? 'en' : 'tr';
    void i18n.changeLanguage(next);
    localStorage.setItem('tulpar_lang', next);
  };

  const toggleTheme = () => setTheme((prev) => (prev === 'dark' ? 'light' : 'dark'));

  const timestamps = useMemo(() => samples.map((s) => s.timestamp), [samples]);
  const cpuSeries = useMemo(() => samples.map((s) => s.cpu_percent), [samples]);
  const memSeries = useMemo(() => samples.map((s) => s.mem_percent), [samples]);
  const rxSeries = useMemo(() => samples.map((s) => s.net_rx_kbps), [samples]);
  const txSeries = useMemo(() => samples.map((s) => s.net_tx_kbps), [samples]);
  const diskSeries = useMemo(() => samples.map((s) => s.disk_percent), [samples]);
  const panelRamSeries = useMemo(() => samples.map((s) => s.panel_ram_mb), [samples]);

  const latestSample = samples[samples.length - 1];

  const activeChartConfig = useMemo(() => {
    if (chartTab === 'network') {
      return {
        yMax: undefined,
        yUnit: ' KB/s',
        series: [
          { id: 'rx', label: t('chart.rxSeries'), color: '#0ea5e9', unit: 'KB/s', values: rxSeries },
          { id: 'tx', label: t('chart.txSeries'), color: '#f59e0b', unit: 'KB/s', values: txSeries },
        ],
        primaryStats: calcStats(rxSeries),
        primaryUnit: 'KB/s',
      };
    }
    if (chartTab === 'disk') {
      return {
        yMax: 100,
        yUnit: '%',
        series: [
          { id: 'disk', label: t('chart.diskSeries'), color: '#f59e0b', unit: '%', values: diskSeries },
          { id: 'panel', label: t('chart.panelSeries'), color: '#10b981', unit: 'MB', values: panelRamSeries },
        ],
        primaryStats: calcStats(diskSeries),
        primaryUnit: '%',
      };
    }
    return {
      yMax: 100,
      yUnit: '%',
      series: [
        { id: 'cpu', label: t('chart.cpuSeries'), color: '#0ea5e9', unit: '%', values: cpuSeries },
        { id: 'mem', label: t('chart.memSeries'), color: '#10b981', unit: '%', values: memSeries },
      ],
      primaryStats: calcStats(cpuSeries),
      primaryUnit: '%',
    };
  }, [chartTab, cpuSeries, memSeries, rxSeries, txSeries, diskSeries, panelRamSeries, t]);

  const filteredServices = useMemo(() => {
    if (svcFilter === 'running') return services.filter((s) => s.status === 'running');
    if (svcFilter === 'stopped') return services.filter((s) => s.status !== 'running');
    return services;
  }, [services, svcFilter]);

  if (!authChecked || !health) {
    return (
      <div className="auth-shell">
        <div className="mono" style={{ color: 'var(--text-muted)' }}>TulparOS loading...</div>
      </div>
    );
  }

  if (health.needs_setup || !currentUser) {
    return (
      <AuthViews
        health={health}
        theme={theme}
        onToggleTheme={toggleTheme}
        onToggleLang={toggleLang}
        onAuthenticated={(u) => {
          setCurrentUser(u);
          void checkSession();
        }}
      />
    );
  }

  const goPage = (p: PageId, sub?: string, tab?: string, replace = false) => {
    pushRoute(p, sub, tab, replace);
    setRoute({ page: p, sub, tab });
    setMobileMenuOpen(false);
  };

  const pageTitleMap: Record<PageId, string> = {
    overview: t('nav.overview'),
    domains: t('nav.domains'),
    runtimes: t('nav.runtimes'),
    accounts: t('nav.customers'),
    packages: t('nav.packages'),
    automation: t('nav.automation'),
    plugins: t('nav.plugins'),
    dns: t('nav.dns'),
    mail: t('nav.mail'),
    databases: t('nav.databases'),
    backups: t('nav.backups'),
    firewall: t('nav.firewall'),
    tunnels: t('nav.tunnels'),
    wordpress: t('nav.wordpress'),
    security: t('nav.security'),
    nodes: t('nav.nodes'),
    tulparos: t('nav.tulparos'),
  };

  const activeTitle = route.sub ? `${route.sub} · ${pageTitleMap[activePage]}` : pageTitleMap[activePage];
  if (typeof document !== 'undefined') {
    document.title = `${activeTitle} — TulparOS`;
  }

  const cmdItems = [
    { id: 'pg-overview', label: t('nav.overview'), run: () => goPage('overview') },
    { id: 'pg-domains', label: t('nav.domains'), run: () => goPage('domains') },
    { id: 'pg-runtimes', label: t('nav.runtimes'), run: () => goPage('runtimes') },
    { id: 'pg-dns', label: t('nav.dns'), run: () => goPage('dns') },
    { id: 'pg-mail', label: t('nav.mail'), run: () => goPage('mail') },
    { id: 'pg-db', label: t('nav.databases'), run: () => goPage('databases') },
    { id: 'pg-backups', label: t('nav.backups'), run: () => goPage('backups') },
    { id: 'pg-fw', label: t('nav.firewall'), run: () => goPage('firewall') },
    { id: 'pg-tunnels', label: t('nav.tunnels'), run: () => goPage('tunnels') },
    { id: 'pg-wp', label: t('nav.wordpress'), run: () => goPage('wordpress') },
    { id: 'pg-sec', label: t('nav.security'), run: () => goPage('security') },
    { id: 'pg-nodes', label: t('nav.nodes'), run: () => goPage('nodes') },
    { id: 'pg-plugins', label: t('nav.plugins'), run: () => goPage('plugins') },
    { id: 'pg-accounts', label: t('nav.customers'), run: () => goPage('accounts') },
    { id: 'pg-packages', label: t('nav.packages'), run: () => goPage('packages') },
    { id: 'pg-automation', label: t('nav.automation'), run: () => goPage('automation') },
    { id: 'theme', label: t('cmd.toggleTheme'), run: toggleTheme },
    { id: 'lang', label: t('cmd.toggleLang'), run: toggleLang },
    { id: 'console', label: t('cmd.toggleConsole'), run: () => setConsoleOpen((v) => !v) },
    ...services.map((s) => ({
      id: `svc-${s.name}`,
      label: `${s.display_name} (${s.name}) — ${t('services.inspect')}`,
      run: () => setSelectedSvc(s),
    })),
  ].filter((item) => item.label.toLowerCase().includes(cmdQuery.toLowerCase()));

  return (
    <div className="app-shell">
      {mobileMenuOpen && <div className="sidebar-backdrop" onClick={() => setMobileMenuOpen(false)} />}

      <aside className={`sidebar ${mobileMenuOpen ? 'open' : ''}`}>
        <div className="brand-row">
          <div className="brand-logo-wrap">
            <img src="/tulpar-logo.png" alt="TulparOS" className="brand-logo-img" />
            <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
              <span className="mono" style={{ fontSize: 10.5, color: '#94a3b8' }}>
                v{health.version.replace('-dev', '')}
              </span>
              <button
                type="button"
                className="btn btn-icon mobile-close-btn"
                onClick={() => setMobileMenuOpen(false)}
                aria-label={t('drawer.close')}
              >
                <X size={14} />
              </button>
            </div>
          </div>
          {currentUser.branding?.brand_name && (
            <div className="badge badge-accent" style={{ justifyContent: 'center' }}>
              {currentUser.branding.brand_name}
            </div>
          )}
        </div>

        <div className="node-pill">
          <span style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
            <span className="dot dot-ok dot-pulse" />
            <span className="mono">{metrics?.hostname || 'local-node'}</span>
          </span>
          <span className="mono" style={{ color: 'var(--text-muted)' }}>
            {health.os}
          </span>
        </div>

        <nav className="nav-section">
          <div className="nav-label">{t('nav.general')}</div>
          <button type="button" className={`nav-item ${activePage === 'overview' ? 'active' : ''}`} onClick={() => goPage('overview')}>
            <span className="nav-item-left">
              <Activity size={15} strokeWidth={1.6} />
              {t('nav.overview')}
            </span>
          </button>
          <button type="button" className={`nav-item ${activePage === 'domains' ? 'active' : ''}`} onClick={() => goPage('domains')}>
            <span className="nav-item-left">
              <Globe size={15} strokeWidth={1.6} />
              {t('nav.domains')}
            </span>
            <span className="kbd tabular">{overview?.hosting_summary.domains ?? 0}</span>
          </button>
          {currentUser.role === 'admin' && (
            <button type="button" className={`nav-item ${activePage === 'runtimes' ? 'active' : ''}`} onClick={() => goPage('runtimes')}>
              <span className="nav-item-left">
                <Cpu size={15} strokeWidth={1.6} />
                {t('nav.runtimes')}
              </span>
            </button>
          )}

          <div className="nav-label">{t('nav.admin')}</div>
          {currentUser.role !== 'customer' && (
            <>
              <button type="button" className={`nav-item ${activePage === 'accounts' ? 'active' : ''}`} onClick={() => goPage('accounts')}>
                <span className="nav-item-left">
                  <Users size={15} strokeWidth={1.6} />
                  {t('nav.customers')}
                </span>
                <span className="kbd tabular">{users.length}</span>
              </button>
              <button type="button" className={`nav-item ${activePage === 'packages' ? 'active' : ''}`} onClick={() => goPage('packages')}>
                <span className="nav-item-left">
                  <PackageIcon size={15} strokeWidth={1.6} />
                  {t('nav.packages')}
                </span>
                <span className="kbd tabular">{packages.length}</span>
              </button>
            </>
          )}
          {currentUser.role === 'admin' && (
            <button type="button" className={`nav-item ${activePage === 'plugins' ? 'active' : ''}`} onClick={() => goPage('plugins')}>
              <span className="nav-item-left">
                <Puzzle size={15} strokeWidth={1.6} />
                {t('nav.plugins')}
              </span>
              <span className="kbd tabular">{overview?.hosting_summary.plugins_active ?? 0}</span>
            </button>
          )}
          <button type="button" className={`nav-item ${activePage === 'automation' ? 'active' : ''}`} onClick={() => goPage('automation')}>
            <span className="nav-item-left">
              <KeyRound size={15} strokeWidth={1.6} />
              {t('nav.automation')}
            </span>
          </button>

          <div className="nav-label">{t('nav.resources')}</div>
          {[
            { icon: FolderOpen, label: t('nav.files'), page: 'domains' as PageId, highlight: false, adminOnly: false },
            { icon: Database, label: t('nav.databases'), page: 'databases' as PageId, highlight: true, adminOnly: false },
            { icon: Mail, label: t('nav.mail'), page: 'mail' as PageId, highlight: true, adminOnly: false },
            { icon: Network, label: t('nav.dns'), page: 'dns' as PageId, highlight: true, adminOnly: false },
            { icon: Archive, label: t('nav.backups'), page: 'backups' as PageId, highlight: true, adminOnly: false },
            { icon: Shield, label: t('nav.firewall'), page: 'firewall' as PageId, highlight: true, adminOnly: true },
          ]
            .filter((item) => !item.adminOnly || currentUser.role === 'admin')
            .map((item) => (
            <button
              key={item.label}
              type="button"
              className={`nav-item ${item.highlight && activePage === item.page ? 'active' : ''}`}
              onClick={() => goPage(item.page)}
            >
              <span className="nav-item-left">
                <item.icon size={15} strokeWidth={1.6} />
                {item.label}
              </span>
            </button>
          ))}

          <div className="nav-label">{t('nav.ecosystem')}</div>
          {[
            { icon: Cloud, label: t('nav.tunnels'), page: 'tunnels' as PageId, roles: ['admin', 'reseller', 'customer'] },
            { icon: Layers, label: t('nav.wordpress'), page: 'wordpress' as PageId, roles: ['admin', 'reseller', 'customer'] },
            { icon: ShieldCheck, label: t('nav.security'), page: 'security' as PageId, roles: ['admin', 'reseller'] },
            { icon: Server, label: t('nav.nodes'), page: 'nodes' as PageId, roles: ['admin'] },
          ]
            .filter((item) => item.roles.includes(currentUser.role))
            .map((item) => (
            <button
              key={item.page}
              type="button"
              className={`nav-item ${activePage === item.page ? 'active' : ''}`}
              onClick={() => goPage(item.page)}
            >
              <span className="nav-item-left">
                <item.icon size={15} strokeWidth={1.6} />
                {item.label}
              </span>
            </button>
          ))}
        </nav>

        <div className="sidebar-footer">
          <div className="sidebar-mini-meter mono tabular">
            <span>RAM {metrics ? `${metrics.mem_percent.toFixed(0)}%` : '—'}</span>
            <span>DSK {metrics ? `${metrics.disk_percent.toFixed(0)}%` : '—'}</span>
            <span>APP {metrics ? `${metrics.panel_ram_mb.toFixed(1)}M` : '—'}</span>
          </div>
          <div className="sidebar-controls">
            <button
              type="button"
              className={`nav-item ${activePage === 'tulparos' ? 'active' : ''}`}
              style={{
                width: '100%',
                padding: '7px 10px',
                border: '1px solid var(--border-subtle)',
                background: activePage === 'tulparos' ? undefined : 'var(--bg-canvas)',
              }}
              onClick={() => goPage('tulparos')}
            >
              <span className="nav-item-left" style={{ gap: 8 }}>
                <img src="/favicon.png" alt="TulparOS" style={{ width: 17, height: 17, borderRadius: 4, objectFit: 'contain' }} />
                <span style={{ fontWeight: 600 }}>TulparOS</span>
              </span>
              <span className="mono" style={{ display: 'inline-flex', alignItems: 'center', gap: 5, fontSize: 11, color: 'var(--text-muted)' }}>
                <span className={`dot ${updateAvailable ? 'dot-warn dot-pulse' : 'dot-ok'}`} />
                {updateAvailable ? t('about.updateShort') : `v${health.version.replace(/^v/, '').replace(/-dev$/, '')}`}
              </span>
            </button>
          </div>
        </div>
      </aside>

      <div className="main-col">
        {/* Impersonation Security Banner (design-system.md §4) */}
        {impersonator && (
          <div className="impersonate-banner">
            <span>{t('auth.impersonating', { user: currentUser.username, role: currentUser.role })}</span>
            <button
              type="button"
              className="btn"
              style={{ background: '#0b0d11', color: '#f8fafc', borderColor: '#0b0d11' }}
              onClick={() => void handleStopImpersonate()}
            >
              {t('auth.returnToAdmin')} ({impersonator.username})
            </button>
          </div>
        )}

        {health.sandbox && (
          <div className="sandbox-banner">
            <span>{t('sandbox.banner')}</span>
            <span className="mono">{t('sandbox.zeroTelemetry')}</span>
          </div>
        )}

        <header className="topbar">
          <div className="topbar-left">
            <button
              type="button"
              className="btn btn-icon mobile-menu-btn"
              onClick={() => setMobileMenuOpen(true)}
              aria-label="Open menu"
            >
              <Menu size={16} />
            </button>
            <div className="breadcrumb">
              <span className="breadcrumb-root">TulparOS</span>
              <span className="breadcrumb-root">/</span>
              <strong>{pageTitleMap[activePage]}</strong>
            </div>
          </div>

          <div className="topbar-center">
            <button type="button" className="cmd-trigger" onClick={() => setCmdOpen(true)} aria-label="Command palette">
              <span className="cmd-trigger-left">
                <Search size={14} style={{ flexShrink: 0, color: 'var(--text-muted)' }} />
                <span className="cmd-trigger-text">{t('topbar.searchPlaceholder')}</span>
              </span>
              <span className="cmd-kbd-group">
                <span className="kbd">Ctrl</span>
                <span className="kbd">K</span>
              </span>
            </button>
          </div>

          <div className="topbar-actions">
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => {
                setProfileMenuOpen(false);
                setQuickCreateOpen((v) => !v);
              }}
            >
              <Plus size={14} />
              <span className="hide-mobile">{t('topbar.quickCreate')}</span>
              <ChevronDown size={13} className="hide-mobile" />
            </button>

            <button
              type="button"
              className="btn btn-icon"
              onClick={() => setConsoleOpen((v) => !v)}
              title={t('topbar.terminal')}
              aria-label={t('topbar.terminal')}
            >
              <Terminal size={14} />
            </button>

            <button
              type="button"
              className="btn btn-icon"
              onClick={() => void fetchDashboard()}
              title={t('topbar.refresh')}
              aria-label={t('topbar.refresh')}
            >
              <RefreshCw size={13} />
            </button>

            <span className="topbar-divider" />

            <button
              type="button"
              className="btn mono"
              style={{ padding: '4px 8px', height: 30, fontSize: 11.5 }}
              onClick={toggleLang}
              title={t('cmd.toggleLang')}
            >
              {i18n.language.toUpperCase()}
            </button>

            <button
              type="button"
              className="btn btn-icon"
              onClick={toggleTheme}
              title={t('cmd.toggleTheme')}
              aria-label="Toggle theme"
            >
              {theme === 'dark' ? <Sun size={14} /> : <Moon size={14} />}
            </button>

            <button
              type="button"
              className="user-pill-btn"
              onClick={() => {
                setQuickCreateOpen(false);
                setProfileMenuOpen((v) => !v);
              }}
              aria-label="Account menu"
            >
              <span className="user-avatar">{currentUser.username.slice(0, 2)}</span>
              <span className="user-meta">
                <span>{currentUser.username}</span>
                <span className="user-role-tag mono">{currentUser.role}</span>
              </span>
              <ChevronDown size={12} className="hide-mobile" style={{ color: 'var(--text-muted)' }} />
            </button>

            {quickCreateOpen && (
              <div className="dropdown-menu" style={{ right: 110 }}>
                <button type="button" className="nav-item" onClick={() => { setQuickCreateOpen(false); goPage('domains'); }}>
                  <span className="nav-item-left"><Globe size={14} />{t('topbar.createDomain')}</span>
                </button>
                {currentUser.role !== 'customer' && (
                  <>
                    <button type="button" className="nav-item" onClick={() => { setQuickCreateOpen(false); goPage('accounts'); }}>
                      <span className="nav-item-left"><Users size={14} />{t('topbar.createCustomer')}</span>
                    </button>
                    <button type="button" className="nav-item" onClick={() => { setQuickCreateOpen(false); goPage('packages'); }}>
                      <span className="nav-item-left"><PackageIcon size={14} />{t('packages.newPackage')}</span>
                    </button>
                  </>
                )}
                <button type="button" className="nav-item" onClick={() => { setQuickCreateOpen(false); goPage('automation'); }}>
                  <span className="nav-item-left"><KeyRound size={14} />{t('automation.createKey')}</span>
                </button>
              </div>
            )}

            {profileMenuOpen && (
              <div className="dropdown-menu">
                <div style={{ padding: '6px 9px 8px', borderBottom: '1px solid var(--border-subtle)', marginBottom: 4 }}>
                  <div style={{ fontWeight: 600, fontSize: 13 }}>{currentUser.username}</div>
                  <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>{currentUser.email}</div>
                </div>
                <button type="button" className="nav-item" onClick={() => { setProfileMenuOpen(false); goPage('automation'); }}>
                  <span className="nav-item-left"><KeyRound size={14} />{t('nav.automation')}</span>
                </button>
                <button
                  type="button"
                  className="nav-item"
                  style={{ color: 'var(--status-danger)' }}
                  onClick={() => {
                    setProfileMenuOpen(false);
                    void handleLogout();
                  }}
                >
                  <span className="nav-item-left"><LogOut size={14} />{t('nav.logout')}</span>
                </button>
              </div>
            )}
          </div>
        </header>

        <main className="content-scroll">
          <Suspense fallback={<div className="card mono" style={{ padding: 24, color: 'var(--text-muted)' }}>Loading module...</div>}>
          {activePage === 'domains' && (
            <DomainsView
              uiSlots={uiSlots}
              isAdmin={currentUser.role === 'admin'}
              onToast={showToast}
              onOpenRuntimes={currentUser.role === 'admin' ? () => goPage('runtimes') : undefined}
              routeSub={route.sub}
              routeTab={route.tab}
              onRouteChange={(sub, tab) => goPage('domains', sub, tab)}
            />
          )}

          {activePage === 'runtimes' && <RuntimesView me={currentUser} onToast={showToast} />}

          {activePage === 'tulparos' && (
            <TulparOSAboutView
              currentUser={currentUser}
              onToast={showToast}
              onUpdateStatus={setUpdateAvailable}
            />
          )}

          {(activePage === 'tunnels' ||
            activePage === 'wordpress' ||
            activePage === 'security' ||
            activePage === 'nodes') && (
            <EcosystemView
              page={activePage}
              currentUser={currentUser}
              routeTab={route.tab}
              onTabChange={(tab) => goPage(activePage, undefined, tab)}
              onToast={showToast}
            />
          )}

          {(activePage === 'dns' ||
            activePage === 'mail' ||
            activePage === 'databases' ||
            activePage === 'backups' ||
            activePage === 'firewall') && (
            <HostingModulesView
              page={activePage}
              currentUser={currentUser}
              onToast={showToast}
              onGoDomains={() => goPage('domains')}
              routeTab={route.tab}
              onTabChange={(tab) => goPage(activePage, undefined, tab)}
            />
          )}

          {activePage === 'plugins' && (
            <PluginsView
              currentUser={currentUser}
              onSlotsChanged={() => void fetchDashboard()}
              onToast={showToast}
              routeTab={route.tab}
              onTabChange={(tab) => goPage('plugins', undefined, tab)}
            />
          )}

          {activePage === 'accounts' && (
            <AccountsView
              currentUser={currentUser}
              users={users}
              packages={packages}
              onRefresh={() => void fetchDashboard()}
              onImpersonate={(id) => void handleImpersonate(id)}
              onToast={showToast}
            />
          )}

          {activePage === 'packages' && (
            <PackagesView
              currentUser={currentUser}
              packages={packages}
              onRefresh={() => void fetchDashboard()}
              onToast={showToast}
            />
          )}

          {activePage === 'automation' && (
            <AutomationView
              currentUser={currentUser}
              onRefreshMe={() => void checkSession()}
              onToast={showToast}
              routeTab={route.tab}
              onTabChange={(tab) => goPage('automation', undefined, tab)}
            />
          )}

          {activePage === 'overview' && (
            <>
              <PluginSlotList slots={uiSlots} slotName="dashboard.widgets" />
              <section className="hero-strip">
                <div className="hero-top">
                  <div className="hero-identity">
                    <span className="dot dot-ok dot-pulse" />
                    <h1 className="hero-host mono">{metrics?.hostname || 'tulpar-node'}</h1>
                    <span className="badge mono">{metrics?.platform || `${health.os}/${health.arch}`}</span>
                    <span className="badge badge-accent mono">{t('hero.liveStream')}</span>
                  </div>

                  <div className="hero-meta-row">
                    <button
                      type="button"
                      className="copy-chip mono tabular"
                      onClick={() => copyText('ip', metrics?.local_ip || '127.0.0.1')}
                    >
                      <span>{metrics?.local_ip || '127.0.0.1'}</span>
                      {copiedKey === 'ip' ? <Check size={12} color="var(--status-ok)" /> : <Copy size={12} />}
                    </button>
                    <span className="badge mono tabular">
                      <Clock size={11} />
                      {metrics ? fmtUptime(metrics.uptime_seconds, i18n.language) : '—'}
                    </span>
                    <span className="badge badge-ok tabular">
                      {overview ? `${overview.services_running}/${overview.services_total}` : services.length} {t('hero.servicesOnline')}
                    </span>
                  </div>
                </div>

                <div className="health-strip">
                  {services.map((svc) => {
                    const running = svc.status === 'running';
                    return (
                      <button key={svc.name} type="button" className="svc-pill" onClick={() => setSelectedSvc(svc)}>
                        <span className={`dot ${running ? 'dot-ok dot-pulse' : 'dot-stopped'}`} />
                        <span>{svc.display_name}</span>
                        {svc.port && (
                          <span className="mono tabular" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                            :{svc.port}
                          </span>
                        )}
                      </button>
                    );
                  })}
                </div>
              </section>

              <section className="kpi-grid">
                <div className="card kpi-card">
                  <div className="kpi-header">
                    <span>{t('kpi.cpu')}</span>
                    <Cpu size={14} color="#0ea5e9" />
                  </div>
                  <div className="kpi-value-row">
                    <div className="kpi-value tabular">{metrics ? `${metrics.cpu_percent.toFixed(1)}%` : '—'}</div>
                    <span className="kpi-sub mono tabular">{metrics ? `${metrics.cpu_cores} ${t('kpi.cores')}` : '—'}</span>
                  </div>
                  <Sparkline values={cpuSeries} color="#0ea5e9" max={100} />
                </div>

                <div className="card kpi-card">
                  <div className="kpi-header">
                    <span>{t('kpi.memory')}</span>
                    <Layers size={14} color="#10b981" />
                  </div>
                  <div className="kpi-value-row">
                    <div className="kpi-value tabular">{metrics ? `${metrics.mem_percent.toFixed(1)}%` : '—'}</div>
                    <span className="kpi-sub mono tabular">
                      {metrics ? `${fmtGB(metrics.mem_used_bytes)} / ${fmtGB(metrics.mem_total_bytes)}` : '—'}
                    </span>
                  </div>
                  <Sparkline values={memSeries} color="#10b981" max={100} />
                </div>

                <div className="card kpi-card">
                  <div className="kpi-header">
                    <span>{t('kpi.disk')}</span>
                    <HardDrive size={14} color="#f59e0b" />
                  </div>
                  <div className="kpi-value-row">
                    <div className="kpi-value tabular">{metrics ? `${metrics.disk_percent.toFixed(1)}%` : '—'}</div>
                    <span className="kpi-sub mono tabular">
                      {metrics ? `${fmtGB(metrics.disk_used_bytes)} / ${fmtGB(metrics.disk_total_bytes)}` : '—'}
                    </span>
                  </div>
                  <Sparkline values={diskSeries} color="#f59e0b" max={100} />
                </div>

                <div className="card kpi-card">
                  <div className="kpi-header">
                    <span>{t('kpi.network')}</span>
                    <Zap size={14} color="#38bdf8" />
                  </div>
                  <div className="kpi-value-row">
                    <div className="kpi-value tabular" style={{ fontSize: 19 }}>
                      {latestSample ? fmtRate(latestSample.net_rx_kbps) : '—'}
                    </div>
                    <span className="badge badge-ok mono tabular">
                      {metrics ? `${metrics.panel_ram_mb.toFixed(1)} MB` : '—'}
                    </span>
                  </div>
                  <div className="kpi-sub mono tabular">
                    {t('kpi.tx')}: {latestSample ? fmtRate(latestSample.net_tx_kbps) : '—'} · {metrics?.goroutines ?? 0} {t('kpi.goroutines')}
                  </div>
                  <Sparkline values={rxSeries} color="#38bdf8" />
                </div>
              </section>

              <section className="grid-hero">
                <div className="card">
                  <div className="section-head">
                    <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <h2 className="section-title">{t('chart.title')}</h2>
                      <span className="badge badge-ok mono">LIVE</span>
                    </div>
                    <div className="tabs">
                      <button type="button" className={`tab-btn ${chartTab === 'compute' ? 'active' : ''}`} onClick={() => setChartTab('compute')}>
                        {t('chart.tabCompute')}
                      </button>
                      <button type="button" className={`tab-btn ${chartTab === 'network' ? 'active' : ''}`} onClick={() => setChartTab('network')}>
                        {t('chart.tabNetwork')}
                      </button>
                      <button type="button" className={`tab-btn ${chartTab === 'disk' ? 'active' : ''}`} onClick={() => setChartTab('disk')}>
                        {t('chart.tabDisk')}
                      </button>
                    </div>
                  </div>

                  <LiveTelemetryChart
                    timestamps={timestamps}
                    series={activeChartConfig.series}
                    yMax={activeChartConfig.yMax}
                    yUnit={activeChartConfig.yUnit}
                  />

                  <div className="chart-stats-bar">
                    <div className="legend-row">
                      {activeChartConfig.series.map((s) => (
                        <span key={s.id} className="legend-item">
                          <span className="dot" style={{ background: s.color }} />
                          <span>{s.label}</span>
                        </span>
                      ))}
                    </div>
                    <div className="legend-row mono tabular" style={{ color: 'var(--text-secondary)' }}>
                      <span>{t('chart.current')}: <strong style={{ color: 'var(--text-primary)' }}>{activeChartConfig.primaryStats.cur.toFixed(1)}{activeChartConfig.primaryUnit}</strong></span>
                      <span>{t('chart.average')}: <strong style={{ color: 'var(--text-primary)' }}>{activeChartConfig.primaryStats.avg.toFixed(1)}{activeChartConfig.primaryUnit}</strong></span>
                      <span>{t('chart.peak')}: <strong style={{ color: 'var(--text-primary)' }}>{activeChartConfig.primaryStats.peak.toFixed(1)}{activeChartConfig.primaryUnit}</strong></span>
                    </div>
                  </div>
                </div>

                <div className="card" style={{ display: 'flex', flexDirection: 'column', justifyContent: 'space-between' }}>
                  <div>
                    <div className="section-head">
                      <h2 className="section-title">{t('security.title')}</h2>
                      <span className="badge badge-spark mono">{health.mode}</span>
                    </div>

                    <div className="security-top">
                      <RadialGauge score={overview?.security_score ?? 80} label={t('security.scoreLabel')} />
                      <div className="check-list">
                        {(overview?.security_checks || []).map((chk) => (
                          <div key={chk.id} className="check-row">
                            <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6, minWidth: 0 }}>
                              {chk.ok ? (
                                <CheckCircle2 size={13} color="var(--status-ok)" style={{ flexShrink: 0 }} />
                              ) : (
                                <ShieldAlert size={13} color="var(--status-warn)" style={{ flexShrink: 0 }} />
                              )}
                              <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                                {t(chk.label_key)}
                              </span>
                            </span>
                            <span className="mono" style={{ fontSize: 11, color: 'var(--text-muted)', flexShrink: 0 }}>
                              {chk.detail}
                            </span>
                          </div>
                        ))}
                      </div>
                    </div>
                  </div>

                  <div className="hosting-grid">
                    <div className="hosting-stat">
                      <div className="hosting-stat-val tabular">{overview?.hosting_summary.domains ?? 4}</div>
                      <div className="hosting-stat-lbl">{t('hosting.domains')}</div>
                    </div>
                    <div className="hosting-stat">
                      <div className="hosting-stat-val tabular" style={{ color: 'var(--status-ok)' }}>
                        {overview?.hosting_summary.ssl_active ?? 4}
                      </div>
                      <div className="hosting-stat-lbl">{t('hosting.ssl')}</div>
                    </div>
                    <div className="hosting-stat" style={{ cursor: 'pointer' }} onClick={() => currentUser.role !== 'customer' && goPage('accounts')}>
                      <div className="hosting-stat-val tabular">
                        {overview ? `${overview.hosting_summary.customers}/${overview.hosting_summary.resellers}` : '0/0'}
                      </div>
                      <div className="hosting-stat-lbl">{t('hosting.accounts')}</div>
                    </div>
                    <div className="hosting-stat">
                      <div className="hosting-stat-val tabular">{overview?.hosting_summary.mailboxes ?? 28}</div>
                      <div className="hosting-stat-lbl">{t('hosting.mailboxes')}</div>
                    </div>
                    <div className="hosting-stat">
                      <div className="hosting-stat-val tabular">{overview?.hosting_summary.databases ?? 9}</div>
                      <div className="hosting-stat-lbl">{t('hosting.databases')}</div>
                    </div>
                    <div className="hosting-stat">
                      <div className="hosting-stat-val tabular" style={{ color: 'var(--accent-primary)' }}>
                        {overview?.hosting_summary.plugins_active ?? 5}
                      </div>
                      <div className="hosting-stat-lbl">{t('hosting.plugins')}</div>
                    </div>
                  </div>
                </div>
              </section>

              <section className="grid-ops">
                <div className="card">
                  <div className="section-head">
                    <h2 className="section-title">{t('services.title')}</h2>
                    <div className="tabs">
                      <button type="button" className={`tab-btn ${svcFilter === 'all' ? 'active' : ''}`} onClick={() => setSvcFilter('all')}>
                        {t('services.filterAll')} ({services.length})
                      </button>
                      <button type="button" className={`tab-btn ${svcFilter === 'running' ? 'active' : ''}`} onClick={() => setSvcFilter('running')}>
                        {t('services.filterRunning')}
                      </button>
                      <button type="button" className={`tab-btn ${svcFilter === 'stopped' ? 'active' : ''}`} onClick={() => setSvcFilter('stopped')}>
                        {t('services.filterStopped')}
                      </button>
                    </div>
                  </div>

                  <div className="table-wrap">
                    <table className="table">
                      <thead>
                        <tr>
                          <th>{t('services.name')}</th>
                          <th>{t('services.category')}</th>
                          <th>{t('services.port')}</th>
                          <th>{t('services.status')}</th>
                          <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                        </tr>
                      </thead>
                      <tbody>
                        {filteredServices.map((svc) => {
                          const isRunning = svc.status === 'running';
                          const isBusy = busySvc === svc.name;
                          return (
                            <tr key={svc.name}>
                              <td>
                                <div style={{ fontWeight: 500 }}>{svc.display_name}</div>
                                <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>{svc.name}</div>
                              </td>
                              <td><span className="badge mono">{svc.category}</span></td>
                              <td className="mono tabular">{svc.port ? `:${svc.port}` : '—'}</td>
                              <td>
                                <span className={`badge ${isRunning ? 'badge-ok' : ''}`}>
                                  <span className={`dot ${isRunning ? 'dot-ok dot-pulse' : 'dot-stopped'}`} />
                                  {isRunning ? t('services.running') : t('services.stopped')}
                                </span>
                              </td>
                              <td style={{ textAlign: 'right' }}>
                                <div style={{ display: 'inline-flex', gap: 5 }}>
                                  {currentUser.role === 'admin' && (
                                    !isRunning ? (
                                      <button type="button" className="btn" disabled={isBusy} onClick={() => void runServiceAction(svc.name, 'start')}>
                                        <Play size={12} />{t('services.start')}
                                      </button>
                                    ) : (
                                      <>
                                        <button type="button" className="btn" disabled={isBusy} onClick={() => void runServiceAction(svc.name, 'restart')}>
                                          <RotateCw size={12} />{t('services.restart')}
                                        </button>
                                        {svc.name !== 'TulparOS-Core' && (
                                          <button type="button" className="btn" disabled={isBusy} onClick={() => void runServiceAction(svc.name, 'stop')}>
                                            <Square size={12} />{t('services.stop')}
                                          </button>
                                        )}
                                      </>
                                    )
                                  )}
                                  <button type="button" className="btn" onClick={() => setSelectedSvc(svc)}>
                                    {t('services.inspect')}
                                  </button>
                                </div>
                              </td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  </div>
                </div>

                <div className="card">
                  <div className="section-head">
                    <div>
                      <h2 className="section-title">{t('audit.title')}</h2>
                      <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{t('audit.subtitle')}</div>
                    </div>
                    <span className="badge mono tabular">{audit.length}</span>
                  </div>

                  <div className="audit-list">
                    {audit.map((ev) => (
                      <div key={ev.id} className="audit-row">
                        <div style={{ minWidth: 0 }}>
                          <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                            <span className="badge badge-accent mono">{ev.action}</span>
                            <strong className="mono" style={{ fontSize: 12 }}>{ev.target}</strong>
                          </div>
                          <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)', marginTop: 3 }}>
                            actor={ev.actor}
                            {ev.impersonated_by ? ` (by ${ev.impersonated_by})` : ''} · ip={ev.ip_address || '127.0.0.1'}
                          </div>
                        </div>
                        <span className="mono tabular" style={{ fontSize: 11, color: 'var(--text-muted)', flexShrink: 0 }}>
                          {ev.created_at.slice(11, 19)}
                        </span>
                      </div>
                    ))}
                  </div>
                </div>
              </section>
            </>
          )}
          </Suspense>
        </main>

        {consoleOpen && (
          <section className="console-dock">
            <div className="console-head">
              <span className="mono" style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                <Terminal size={13} color="#38bdf8" />
                {t('console.title')} · xterm.js WebSocket
              </span>
              <button type="button" className="btn btn-icon" onClick={() => setConsoleOpen(false)}>
                <X size={13} />
              </button>
            </div>
            <Suspense fallback={<div className="console-body mono">Connecting WebSocket terminal...</div>}>
              <WebTerminal />
            </Suspense>
          </section>
        )}
      </div>

      {selectedSvc && (
        <div className="backdrop" onClick={() => setSelectedSvc(null)}>
          <div className="drawer" onClick={(e) => e.stopPropagation()}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <div>
                <h3 style={{ margin: 0, fontSize: 16 }}>{selectedSvc.display_name}</h3>
                <div className="mono" style={{ fontSize: 12, color: 'var(--text-muted)' }}>{selectedSvc.name}</div>
              </div>
              <button type="button" className="btn btn-icon" onClick={() => setSelectedSvc(null)}>
                <X size={14} />
              </button>
            </div>

            <div className="tabs" style={{ alignSelf: 'flex-start' }}>
              <button type="button" className={`tab-btn ${drawerTab === 'overview' ? 'active' : ''}`} onClick={() => setDrawerTab('overview')}>
                {t('drawer.tabOverview')}
              </button>
              <button type="button" className={`tab-btn ${drawerTab === 'logs' ? 'active' : ''}`} onClick={() => setDrawerTab('logs')}>
                {t('drawer.tabLogs')} ({svcLogs.length})
              </button>
            </div>

            {drawerTab === 'overview' ? (
              <div className="card" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                <div className="kv-row"><span>{t('services.status')}</span><span className="mono">{selectedSvc.status}</span></div>
                <div className="kv-row"><span>{t('drawer.port')}</span><span className="mono tabular">{selectedSvc.port ? `:${selectedSvc.port}` : '—'}</span></div>
                <div className="kv-row"><span>{t('drawer.mode')}</span><span className="mono">{health.mode}</span></div>
                <div className="kv-row"><span>{t('drawer.db')}</span><span className="mono">{health.db_status}</span></div>
                <div className="kv-row"><span>{t('drawer.vault')}</span><span className="mono">{health.vault_status}</span></div>
              </div>
            ) : (
              <div className="log-box mono">
                {svcLogs.map((l, idx) => (
                  <div key={idx}>
                    <span style={{ color: '#64748b' }}>[{l.ts}]</span>{' '}
                    <span style={{ color: l.level === 'DEBUG' ? '#38bdf8' : '#10b981' }}>{l.level}</span>{' '}
                    <span>{l.msg}</span>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {cmdOpen && (
        <div className="modal-backdrop" onClick={() => setCmdOpen(false)}>
          <div className="cmd-modal" onClick={(e) => e.stopPropagation()}>
            <input
              autoFocus
              className="cmd-input"
              placeholder={t('cmd.placeholder')}
              value={cmdQuery}
              onChange={(e) => setCmdQuery(e.target.value)}
            />
            <div className="cmd-list">
              {cmdItems.map((item) => (
                <button key={item.id} type="button" className="nav-item" onClick={() => { item.run(); setCmdOpen(false); }}>
                  <span>{item.label}</span>
                </button>
              ))}
            </div>
          </div>
        </div>
      )}

      {busyCount > 0 && (
        <>
          <div className="t-top-progress" role="progressbar" aria-label={t('common.processing')}>
            <div className="t-top-progress-bar" />
          </div>
          <div className={`t-busy-pill ${toast ? 'shifted' : ''}`} role="status" aria-live="polite">
            <Loader2 size={14} className="t-spin" color="var(--accent-primary)" />
            <span>{t('common.processing')}</span>
          </div>
        </>
      )}

      {toast && (
        <div className="toast">
          <span className="dot dot-ok" />
          <span>{toast}</span>
        </div>
      )}
    </div>
  );
}
