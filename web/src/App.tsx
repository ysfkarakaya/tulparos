import { RowActions } from './components/RowActions';
import { lazy, Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Activity,
  Archive,
  Bell,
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
  Power,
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
  UserCheck,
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
  DomainItem,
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

function fmtMemShort(bytes: number): string {
  if (bytes < 1073741824) return `${Math.round(bytes / 1048576)} MB`;
  return fmtGB(bytes);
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
  const [domains, setDomains] = useState<DomainItem[]>([]);
  const [packages, setPackages] = useState<HostingPackage[]>([]);
  const [uiSlots, setUISlots] = useState<ActiveSlotItem[]>([]);
  const [routerInfo, setRouterInfo] = useState<{ running: boolean; port: number } | null>(null);
  const [ephemeralInfo, setEphemeralInfo] = useState<{ active: boolean; public_url?: string; access_url?: string } | null>(null);
  const [notifications, setNotifications] = useState<Array<{ id: string; level: string; title: string; body: string; link?: string; is_read: boolean; created_at: string }>>([]);
  const [unreadCount, setUnreadCount] = useState(0);
  const [notifOpen, setNotifOpen] = useState(false);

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
      const reqs: Promise<Response>[] = [
        fetch('/api/v1/health'),
        fetch('/api/v1/system/timeseries'),
        fetch('/api/v1/services'),
        fetch('/api/v1/system/overview'),
        fetch('/api/v1/audit'),
        fetch('/api/v1/users'),
        fetch('/api/v1/packages'),
        fetch('/api/v1/plugins/ui-slots'),
        fetch('/api/v1/domains'),
        fetch('/api/v1/notifications'),
      ];
      const isAdm = currentUser.role === 'admin';
      if (isAdm) {
        reqs.push(fetch('/api/v1/webstack/router/status'), fetch('/api/v1/security/shield'));
      }
      const resArr = await Promise.all(reqs);
      const [hRes, tsRes, sRes, oRes, aRes, uRes, pRes, slotRes, dRes, nRes] = resArr;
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
      if (dRes.ok) setDomains(((await dRes.json()) as { domains: DomainItem[] }).domains || []);
      if (nRes.ok) {
        const nData = (await nRes.json()) as { notifications?: typeof notifications; unread?: number };
        setNotifications(nData.notifications || []);
        setUnreadCount(Number(nData.unread || 0));
      }
      if (isAdm && resArr[10]?.ok) {
        const rData = (await resArr[10].json()) as {
          router?: { running: boolean; listen_port?: number; port?: number };
          running?: boolean;
          listen_port?: number;
          port?: number;
        };
        const rt = rData.router || rData;
        setRouterInfo({ running: Boolean(rt.running), port: Number(rt.listen_port || rt.port || 8088) });
      }
      if (isAdm && resArr[11]?.ok) {
        const shData = (await resArr[11].json()) as { ephemeral?: { active: boolean; public_url?: string; access_url?: string } };
        setEphemeralInfo(shData.ephemeral || { active: false });
      }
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
        setNotifOpen(false);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  useEffect(() => {
    if (!profileMenuOpen && !quickCreateOpen && !notifOpen) return;
    const dismiss = (event: Event) => {
      if (event.target instanceof Element && event.target.closest('.topbar-actions')) return;
      setProfileMenuOpen(false);
      setQuickCreateOpen(false);
      setNotifOpen(false);
    };
    document.addEventListener('pointerdown', dismiss);
    document.addEventListener('focusin', dismiss);
    return () => {
      document.removeEventListener('pointerdown', dismiss);
      document.removeEventListener('focusin', dismiss);
    };
  }, [profileMenuOpen, quickCreateOpen, notifOpen]);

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

  const isAdmin = currentUser.role === 'admin';
  const isResellerOrAdmin = currentUser.role !== 'customer';
  const qLower = cmdQuery.trim().toLowerCase();

  type CmdEntry = {
    id: string;
    group: 'domains' | 'users' | 'actions' | 'pages' | 'services';
    label: string;
    meta?: string;
    keywords?: string;
    run: () => void;
    secondary?: { label: string; run: () => void }[];
  };

  const quickOpenEphemeral = async () => {
    const res = await fetch('/api/v1/security/ephemeral-tunnel/open', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ ttl_minutes: 30 }),
    });
    if (res.ok) {
      const d = (await res.json()) as { ephemeral?: { active: boolean; public_url?: string; access_url?: string } };
      if (d.ephemeral) {
        setEphemeralInfo(d.ephemeral);
        if (d.ephemeral.access_url) void navigator.clipboard?.writeText(d.ephemeral.access_url);
      }
      showToast('Geçici Panel Tüneli açıldı ve link kopyalandı!');
    } else {
      showToast('Geçici tünel açılamadı.');
    }
  };

  const quickCloseEphemeral = async () => {
    const res = await fetch('/api/v1/security/ephemeral-tunnel/close', { method: 'POST' });
    if (res.ok) {
      setEphemeralInfo({ active: false });
      showToast('Geçici Panel Tüneli kapatıldı.');
    }
  };

  const quickCreateMagicLink = async () => {
    const res = await fetch('/api/v1/security/magic-link', { method: 'POST' });
    if (res.ok) {
      const d = (await res.json()) as { magic_url?: string };
      if (d.magic_url) {
        const full = d.magic_url.startsWith('http') ? d.magic_url : `${window.location.origin}${d.magic_url}`;
        void navigator.clipboard?.writeText(full);
        showToast('Tek kullanımlık Magic Login linki (2 dk) kopyalandı!');
      }
    }
  };

  const allCmdEntries: CmdEntry[] = [
    // 1. Domains (always searchable directly!)
    ...domains.map((d): CmdEntry => ({
      id: `dom-${d.id}`,
      group: 'domains',
      label: d.name,
      meta: `${d.runtime_type.toUpperCase()} ${d.runtime_version || ''} · ${d.status}`.trim(),
      keywords: `${d.name} ${d.runtime_type} ${d.document_root || ''} domain site`,
      run: () => goPage('domains', d.name),
      secondary: [
        { label: 'Dosyalar', run: () => goPage('domains', d.name, 'files') },
        { label: 'DNS', run: () => goPage('domains', d.name, 'dns') },
      ],
    })),

    // 2. Users & Resellers (Admin / Reseller)
    ...(isResellerOrAdmin
      ? users.map((u): CmdEntry => ({
          id: `usr-${u.id}`,
          group: 'users',
          label: u.username,
          meta: `${u.email} · ${u.role}`,
          keywords: `${u.username} ${u.email} ${u.role} kullanıcı müşteri bayi user`,
          run: () => {
            goPage('accounts');
            showToast(`Kullanıcı: ${u.username} (${u.email})`);
          },
          secondary:
            u.id !== currentUser.id
              ? [{ label: 'Giriş Yap', run: () => void handleImpersonate(u.id) }]
              : undefined,
        }))
      : []),

    // 3. Quick Actions
    ...(isAdmin
      ? [
          ephemeralInfo?.active
            ? {
                id: 'act-eph-close',
                group: 'actions' as const,
                label: 'Geçici Panel Tünelini Kapat',
                meta: ephemeralInfo.public_url || 'Aktif tünel',
                keywords: 'tunnel tünel kapat ephemeral cloudflared',
                run: () => void quickCloseEphemeral(),
              }
            : {
                id: 'act-eph-open',
                group: 'actions' as const,
                label: 'Geçici Panel Tüneli Aç (30 dk)',
                meta: 'Knock-to-Open Cloudflare Quick Tunnel',
                keywords: 'tunnel tünel aç ephemeral cloudflared telegram',
                run: () => void quickOpenEphemeral(),
              },
          {
            id: 'act-magic',
            group: 'actions' as const,
            label: 'Tek Kullanımlık Magic Login Linki Üret (2 dk)',
            meta: 'Şifresiz 1x giriş linkini panoya kopyala',
            keywords: 'magic login otomatik giriş şifresiz link telegram',
            run: () => void quickCreateMagicLink(),
          },
          {
            id: 'act-shield',
            group: 'actions' as const,
            label: 'Giriş Kalkanı & Telegram Bot Ayarları',
            meta: 'Gizli Yol · IP Whitelist · Telegram Guard',
            keywords: 'stealth gizli kapı whitelist telegram güvenlik kalkan shield',
            run: () => goPage('security', undefined, 'shield'),
          },
          {
            id: 'act-fw',
            group: 'actions' as const,
            label: 'Güvenlik Duvarı (Firewall Kuralları)',
            meta: 'Güvenlik Merkezi → Firewall',
            keywords: 'firewall güvenlik duvarı port kural',
            run: () => goPage('security', undefined, 'firewall'),
          },
        ]
      : []),
    {
      id: 'act-sessions',
      group: 'actions',
      label: 'Aktif Oturumlar & Uyarı Kanalları',
      meta: 'Açık cihazları gör / sonlandır',
      keywords: 'oturum session çıkış revoke cihaz',
      run: () => goPage('security', undefined, 'alerts'),
    },
    { id: 'theme', group: 'actions', label: t('cmd.toggleTheme'), keywords: 'tema dark light gece gündüz', run: toggleTheme },
    { id: 'lang', group: 'actions', label: t('cmd.toggleLang'), keywords: 'dil tr en language', run: toggleLang },
    { id: 'console', group: 'actions', label: t('cmd.toggleConsole'), keywords: 'terminal konsol shell', run: () => setConsoleOpen((v) => !v) },

    // 4. Pages (role-filtered)
    { id: 'pg-overview', group: 'pages', label: t('nav.overview'), run: () => goPage('overview') },
    { id: 'pg-domains', group: 'pages', label: t('nav.domains'), run: () => goPage('domains') },
    ...(isAdmin ? [{ id: 'pg-runtimes', group: 'pages' as const, label: t('nav.runtimes'), run: () => goPage('runtimes') }] : []),
    { id: 'pg-dns', group: 'pages', label: t('nav.dns'), run: () => goPage('dns') },
    { id: 'pg-mail', group: 'pages', label: t('nav.mail'), run: () => goPage('mail') },
    { id: 'pg-db', group: 'pages', label: t('nav.databases'), run: () => goPage('databases') },
    { id: 'pg-backups', group: 'pages', label: t('nav.backups'), run: () => goPage('backups') },
    { id: 'pg-tunnels', group: 'pages', label: t('nav.tunnels'), run: () => goPage('tunnels') },
    { id: 'pg-wp', group: 'pages', label: t('nav.wordpress'), run: () => goPage('wordpress') },
    ...(isResellerOrAdmin ? [{ id: 'pg-sec', group: 'pages' as const, label: t('nav.security'), run: () => goPage('security') }] : []),
    ...(isAdmin ? [{ id: 'pg-nodes', group: 'pages' as const, label: t('nav.nodes'), run: () => goPage('nodes') }] : []),
    ...(isAdmin ? [{ id: 'pg-plugins', group: 'pages' as const, label: t('nav.plugins'), run: () => goPage('plugins') }] : []),
    ...(isResellerOrAdmin
      ? [
          { id: 'pg-accounts', group: 'pages' as const, label: t('nav.customers'), run: () => goPage('accounts') },
          { id: 'pg-packages', group: 'pages' as const, label: t('nav.packages'), run: () => goPage('packages') },
        ]
      : []),
    { id: 'pg-automation', group: 'pages', label: t('nav.automation'), run: () => goPage('automation') },
    { id: 'pg-about', group: 'pages', label: 'TulparOS Hakkında & Güncellemeler', run: () => goPage('tulparos') },

    // 5. Services
    ...services.map((s): CmdEntry => ({
      id: `svc-${s.name}`,
      group: 'services',
      label: `${s.display_name} (${s.name})`,
      meta: `${s.status}${s.port ? ` · :${s.port}` : ''}`,
      keywords: `${s.display_name} ${s.name} servis service`,
      run: () => setSelectedSvc(s),
    })),
  ];

  const cmdItems = allCmdEntries.filter((item) => {
    if (!qLower) return true;
    return (
      item.label.toLowerCase().includes(qLower) ||
      (item.meta || '').toLowerCase().includes(qLower) ||
      (item.keywords || '').toLowerCase().includes(qLower)
    );
  });

  const cmdGroups: { key: CmdEntry['group']; title: string; items: CmdEntry[] }[] = (
    [
      { key: 'domains' as const, title: 'Domainler', items: cmdItems.filter((i) => i.group === 'domains').slice(0, qLower ? 12 : 4) },
      { key: 'users' as const, title: 'Kullanıcılar & Bayiler', items: cmdItems.filter((i) => i.group === 'users').slice(0, qLower ? 10 : 4) },
      { key: 'actions' as const, title: 'Hızlı Aksiyonlar', items: cmdItems.filter((i) => i.group === 'actions').slice(0, qLower ? 10 : 5) },
      { key: 'pages' as const, title: 'Sayfalar', items: cmdItems.filter((i) => i.group === 'pages').slice(0, qLower ? 10 : 6) },
      { key: 'services' as const, title: 'Servisler', items: cmdItems.filter((i) => i.group === 'services').slice(0, qLower ? 8 : 3) },
    ]
  ).filter((g) => g.items.length > 0);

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
              <strong title={pageTitleMap[activePage]}>{pageTitleMap[activePage]}</strong>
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
            {isAdmin && routerInfo && (
              <button
                type="button"
                className="btn hide-mobile mono"
                style={{
                  height: 30,
                  padding: '0 9px',
                  fontSize: 11,
                  borderColor: routerInfo.running ? 'rgba(16,185,129,0.35)' : undefined,
                  color: routerInfo.running ? 'var(--status-ok)' : 'var(--text-muted)',
                }}
                onClick={() => goPage('tunnels')}
                title="Dahili Site Router durumu — Tüneller sayfasına git"
              >
                <span className={`dot ${routerInfo.running ? 'dot-ok' : 'dot-warn'}`} />
                <span>Router :{routerInfo.port}</span>
              </button>
            )}

            {isAdmin && ephemeralInfo?.active && (
              <div
                className="hide-mobile"
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: 4,
                  height: 30,
                  padding: '0 8px',
                  borderRadius: 7,
                  border: '1px solid rgba(16,185,129,0.45)',
                  background: 'var(--status-ok-soft)',
                  fontSize: 11,
                }}
              >
                <Zap size={11} color="var(--status-ok)" />
                <span className="mono" style={{ fontWeight: 600, color: 'var(--status-ok)' }}>Geçici Tünel</span>
                {ephemeralInfo.access_url && (
                  <button
                    type="button"
                    className="btn btn-icon"
                    style={{ height: 22, width: 22, padding: 0 }}
                    title="Geçici Tünel Linkini Kopyala"
                    onClick={() => {
                      void navigator.clipboard?.writeText(ephemeralInfo.access_url || '');
                      showToast(t('topbar.copied'));
                    }}
                  >
                    <Copy size={11} />
                  </button>
                )}
                <button
                  type="button"
                  className="btn btn-icon btn-danger-ghost"
                  style={{ height: 22, width: 22, padding: 0 }}
                  title="Geçici Tüneli Kapat"
                  onClick={() => void quickCloseEphemeral()}
                >
                  <Power size={11} />
                </button>
              </div>
            )}

            <button
              type="button"
              className="btn btn-primary"
              aria-label={t('topbar.quickCreate')}
              title={t('topbar.quickCreate')}
              aria-expanded={quickCreateOpen}
              onClick={() => {
                setProfileMenuOpen(false);
                setNotifOpen(false);
                setQuickCreateOpen((v) => !v);
              }}
            >
              <Plus size={14} />
              <span className="hide-mobile">{t('topbar.quickShort')}</span>
            </button>

            <button
              type="button"
              className="btn btn-icon"
              style={{ position: 'relative' }}
              onClick={() => {
                setProfileMenuOpen(false);
                setQuickCreateOpen(false);
                setNotifOpen((v) => !v);
              }}
              title="Bildirim Merkezi"
              aria-expanded={notifOpen}
              aria-label="Bildirim Merkezi"
            >
              <Bell size={14} />
              {unreadCount > 0 && (
                <span
                  className="mono"
                  style={{
                    position: 'absolute',
                    top: -4,
                    right: -4,
                    minWidth: 16,
                    height: 16,
                    padding: '0 4px',
                    borderRadius: 999,
                    background: 'var(--brand-spark)',
                    color: '#090b10',
                    fontSize: 10,
                    fontWeight: 700,
                    display: 'grid',
                    placeItems: 'center',
                  }}
                >
                  {unreadCount > 9 ? '9+' : unreadCount}
                </span>
              )}
            </button>

            <button
              type="button"
              className="btn desktop-tool btn-icon"
              onClick={() => setConsoleOpen((v) => !v)}
              title={t('topbar.terminal')}
              aria-label={t('topbar.terminal')}
            >
              <Terminal size={14} />
            </button>

            <button
              type="button"
              className="btn desktop-tool btn-icon"
              onClick={() => void fetchDashboard()}
              title={t('topbar.refresh')}
              aria-label={t('topbar.refresh')}
            >
              <RefreshCw size={13} />
            </button>

            <span className="topbar-divider" />

            <button
              type="button"
              className="btn desktop-tool mono"
              style={{ padding: '4px 8px', height: 30, fontSize: 11.5 }}
              onClick={toggleLang}
              title={t('cmd.toggleLang')}
            >
              {i18n.language.toUpperCase()}
            </button>

            <button
              type="button"
              className="btn desktop-tool btn-icon"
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
                setNotifOpen(false);
                setProfileMenuOpen((v) => !v);
              }}
              aria-expanded={profileMenuOpen}
              aria-label="Account menu"
            >
              <span className="user-avatar">{currentUser.username.slice(0, 2)}</span>
              <span className="user-meta">
                <span>{currentUser.username}</span>
                <span className="user-role-tag mono">{currentUser.role}</span>
              </span>
              <ChevronDown size={12} className="hide-mobile" style={{ color: 'var(--text-muted)' }} />
            </button>

            {notifOpen && (
              <div className="dropdown-menu" style={{ right: 120, width: 340, maxHeight: 420, overflowY: 'auto' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', padding: '6px 10px 8px', borderBottom: '1px solid var(--border-subtle)', marginBottom: 4 }}>
                  <strong style={{ fontSize: 12.5 }}>Bildirimler ({unreadCount} okunmamış)</strong>
                  {unreadCount > 0 && (
                    <button
                      type="button"
                      className="link-btn"
                      style={{ fontSize: 11 }}
                      onClick={async () => {
                        await fetch('/api/v1/notifications/read-all', { method: 'POST' });
                        setUnreadCount(0);
                        setNotifications((prev) => prev.map((n) => ({ ...n, is_read: true })));
                      }}
                    >
                      Tümünü oku
                    </button>
                  )}
                </div>
                {notifications.length === 0 ? (
                  <div style={{ padding: 18, textAlign: 'center', fontSize: 12, color: 'var(--text-muted)' }}>
                    Henüz bildirim yok — tüm sistem sakin.
                  </div>
                ) : (
                  notifications.slice(0, 15).map((n) => (
                    <button
                      key={n.id}
                      type="button"
                      className="nav-item"
                      style={{
                        flexDirection: 'column',
                        alignItems: 'flex-start',
                        gap: 2,
                        padding: '8px 10px',
                        opacity: n.is_read ? 0.65 : 1,
                        borderLeft: !n.is_read ? '2px solid var(--accent-primary)' : '2px solid transparent',
                      }}
                      onClick={async () => {
                        if (!n.is_read) {
                          await fetch(`/api/v1/notifications/${n.id}/read`, { method: 'POST' });
                          setUnreadCount((c) => Math.max(0, c - 1));
                          setNotifications((prev) => prev.map((x) => (x.id === n.id ? { ...x, is_read: true } : x)));
                        }
                        setNotifOpen(false);
                        if (n.link && n.link.startsWith('/domains/')) {
                          const parts = n.link.replace('/domains/', '').split('/');
                          goPage('domains', parts[0], parts[1]);
                        } else if (n.link === '/tulparos') {
                          goPage('tulparos');
                        }
                      }}
                    >
                      <div style={{ fontWeight: 600, fontSize: 12 }}>{n.title}</div>
                      {n.body && <div style={{ fontSize: 11, color: 'var(--text-muted)', textAlign: 'left' }}>{n.body}</div>}
                    </button>
                  ))
                )}
              </div>
            )}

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
                <div className="mobile-tools">
                  <button type="button" className="nav-item" onClick={() => { setProfileMenuOpen(false); setConsoleOpen(v => !v); }}>
                    <span className="nav-item-left"><Terminal size={15} />{t('topbar.terminal')}</span>
                  </button>
                  <button type="button" className="nav-item" onClick={() => { setProfileMenuOpen(false); void fetchDashboard(); }}>
                    <span className="nav-item-left"><RefreshCw size={15} />{t('topbar.refresh')}</span>
                  </button>
                  <button type="button" className="nav-item" onClick={toggleLang}>
                    <span className="nav-item-left"><Globe size={15} />{t('cmd.toggleLang')}</span>
                  </button>
                  <button type="button" className="nav-item" onClick={toggleTheme}>
                    <span className="nav-item-left">{theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}{t('cmd.toggleTheme')}</span>
                  </button>
                </div>
                <button type="button" className="nav-item" onClick={() => { setProfileMenuOpen(false); goPage('automation'); }}>
                  <span className="nav-item-left"><KeyRound size={14} />{t('nav.automation')}</span>
                </button>
                {isResellerOrAdmin && (
                  <button type="button" className="nav-item" onClick={() => { setProfileMenuOpen(false); goPage('security', undefined, isAdmin ? 'shield' : 'alerts'); }}>
                    <span className="nav-item-left"><Shield size={14} />Güvenlik &amp; Oturumlar</span>
                  </button>
                )}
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

        <main className="content-scroll" data-page={activePage}>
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
              onNavigate={(p) => goPage(p as AppPageId)}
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
              onOpenDomainHub={(domName, tab) => goPage('domains', domName, tab)}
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
                    <span className="server-mark"><Server size={20} /></span>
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
                  {metrics && (metrics.mem_balloon_bytes || 0) >= 67108864 && (
                    <div
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        gap: 6,
                        flexWrap: 'wrap',
                        fontSize: 11,
                        marginTop: 2,
                      }}
                      title={`${metrics.mem_balloon_src || 'Hipervizör Balloon'}: Fiziksel ana makine (sağlayıcı) boşta duran RAM'i geçici olarak geri çekmiş. Uygulamalarının gerçek kullanımı yalnızca ${fmtMemShort(metrics.mem_app_bytes || 0)}.`}
                    >
                      <span className="mono" style={{ color: '#10b981' }}>
                        Bizim: {fmtMemShort(metrics.mem_app_bytes || 0)}
                      </span>
                      <span
                        className="mono"
                        style={{
                          padding: '1px 6px',
                          borderRadius: 5,
                          background: 'rgba(245, 158, 11, 0.14)',
                          border: '1px solid rgba(245, 158, 11, 0.35)',
                          color: '#f59e0b',
                        }}
                      >
                        {metrics.mem_balloon_src || 'Balloon'}: {fmtMemShort(metrics.mem_balloon_bytes || 0)}
                      </span>
                    </div>
                  )}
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
                      <h2 className="section-title"><Activity size={17} />{t('chart.title')}</h2>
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
                      <h2 className="section-title"><Shield size={17} />{t('security.title')}</h2>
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
                    <h2 className="section-title"><Server size={17} />{t('services.title')}</h2>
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
                                      <RowActions name={svc.display_name}>
                                        <button type="button" className="btn" disabled={isBusy} onClick={() => void runServiceAction(svc.name, 'restart')}>
                                          <RotateCw size={12} />{t('services.restart')}
                                        </button>
                                        {svc.name !== 'TulparOS-Core' && (
                                          <button type="button" className="btn btn-danger-ghost" disabled={isBusy} onClick={() => void runServiceAction(svc.name, 'stop')}>
                                            <Square size={12} />{t('services.stop')}
                                          </button>
                                        )}
                                      </RowActions>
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
                      <h2 className="section-title"><Clock size={17} />{t('audit.title')}</h2>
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
          <div className="cmd-modal" style={{ maxWidth: 620 }} onClick={(e) => e.stopPropagation()}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, padding: '0 14px', borderBottom: '1px solid var(--border-subtle)' }}>
              <Search size={15} color="var(--text-muted)" />
              <input
                autoFocus
                className="cmd-input"
                style={{ borderBottom: 'none', paddingLeft: 0 }}
                placeholder="Domain, kullanıcı, hızlı aksiyon veya servis ara... (örn. servisdefterim.com, admin)"
                value={cmdQuery}
                onChange={(e) => setCmdQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && cmdGroups[0]?.items[0]) {
                    e.preventDefault();
                    cmdGroups[0].items[0].run();
                    setCmdOpen(false);
                  }
                }}
              />
              <span className="kbd">ESC</span>
            </div>
            <div className="cmd-list" style={{ maxHeight: 420 }}>
              {cmdGroups.map((grp) => (
                <div key={grp.key} style={{ marginBottom: 8 }}>
                  <div
                    className="mono"
                    style={{
                      fontSize: 10.5,
                      fontWeight: 700,
                      textTransform: 'uppercase',
                      letterSpacing: '0.06em',
                      color: 'var(--text-muted)',
                      padding: '6px 10px 4px',
                    }}
                  >
                    {grp.title} ({grp.items.length})
                  </div>
                  {grp.items.map((item) => (
                    <div
                      key={item.id}
                      className="nav-item"
                      style={{ cursor: 'pointer', justifyContent: 'space-between', gap: 8 }}
                      onClick={() => {
                        item.run();
                        setCmdOpen(false);
                      }}
                    >
                      <span className="nav-item-left" style={{ minWidth: 0, flex: 1 }}>
                        {item.group === 'domains' && <Globe size={14} color="var(--accent-primary)" />}
                        {item.group === 'users' && <UserCheck size={14} color="var(--status-ok)" />}
                        {item.group === 'actions' && <Zap size={14} color="var(--accent-spark)" />}
                        {item.group === 'pages' && <Layers size={14} color="var(--text-muted)" />}
                        {item.group === 'services' && <Server size={14} color="var(--text-muted)" />}
                        <span style={{ overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', fontWeight: 500 }}>
                          {item.label}
                        </span>
                        {item.meta && (
                          <span className="mono" style={{ fontSize: 11, color: 'var(--text-muted)', marginLeft: 6, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                            {item.meta}
                          </span>
                        )}
                      </span>
                      {item.secondary && item.secondary.length > 0 && (
                        <span style={{ display: 'inline-flex', gap: 4, flexShrink: 0 }} onClick={(e) => e.stopPropagation()}>
                          {item.secondary.map((sec) => (
                            <button
                              key={sec.label}
                              type="button"
                              className="btn"
                              style={{ padding: '2px 7px', height: 22, fontSize: 10.5 }}
                              onClick={() => {
                                sec.run();
                                setCmdOpen(false);
                              }}
                            >
                              {sec.label}
                            </button>
                          ))}
                        </span>
                      )}
                    </div>
                  ))}
                </div>
              ))}
              {cmdGroups.length === 0 && (
                <div style={{ padding: 24, textAlign: 'center', color: 'var(--text-muted)', fontSize: 13 }}>
                  “{cmdQuery}” için eşleşen domain, kullanıcı veya komut bulunamadı.
                </div>
              )}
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
