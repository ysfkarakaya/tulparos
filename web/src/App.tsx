import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Activity,
  Archive,
  Check,
  CheckCircle2,
  ChevronDown,
  Clock,
  Copy,
  Cpu,
  Database,
  FolderOpen,
  Globe,
  HardDrive,
  Layers,
  Mail,
  Menu,
  Moon,
  Network,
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
import { LiveTelemetryChart, RadialGauge, Sparkline } from './components/Charts';

interface HealthInfo {
  status: string;
  product: string;
  version: string;
  mode: string;
  dev: boolean;
  sandbox: boolean;
  os: string;
  arch: string;
  db_status: string;
  vault_status: string;
  uptime_seconds: number;
  zero_telemetry: boolean;
}

interface SystemMetrics {
  hostname: string;
  local_ip: string;
  os: string;
  platform: string;
  arch: string;
  uptime_seconds: number;
  cpu_percent: number;
  cpu_cores: number;
  mem_used_bytes: number;
  mem_total_bytes: number;
  mem_percent: number;
  disk_used_bytes: number;
  disk_total_bytes: number;
  disk_percent: number;
  net_bytes_recv: number;
  net_bytes_sent: number;
  panel_ram_mb: number;
  goroutines: number;
}

interface TelemetrySample {
  timestamp: string;
  cpu_percent: number;
  mem_percent: number;
  disk_percent: number;
  net_rx_kbps: number;
  net_tx_kbps: number;
  panel_ram_mb: number;
}

interface ServiceStatus {
  name: string;
  display_name: string;
  category: string;
  status: string;
  port?: number;
  managed: boolean;
  simulated: boolean;
}

interface OverviewData {
  security_score: number;
  security_checks: Array<{ id: string; label_key: string; ok: boolean; detail: string }>;
  services_running: number;
  services_total: number;
  hosting_summary: {
    simulated: boolean;
    domains: number;
    ssl_active: number;
    resellers: number;
    customers: number;
    mailboxes: number;
    databases: number;
    plugins_active: number;
  };
}

interface AuditItem {
  id: number;
  actor: string;
  action: string;
  target: string;
  ip_address: string;
  created_at: string;
}

interface LogLine {
  ts: string;
  level: string;
  msg: string;
}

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
  const [metrics, setMetrics] = useState<SystemMetrics | null>(null);
  const [samples, setSamples] = useState<TelemetrySample[]>([]);
  const [services, setServices] = useState<ServiceStatus[]>([]);
  const [overview, setOverview] = useState<OverviewData | null>(null);
  const [audit, setAudit] = useState<AuditItem[]>([]);

  const [chartTab, setChartTab] = useState<'compute' | 'network' | 'disk'>('compute');
  const [svcFilter, setSvcFilter] = useState<'all' | 'running' | 'stopped'>('all');
  const [busySvc, setBusySvc] = useState<string | null>(null);

  const [selectedSvc, setSelectedSvc] = useState<ServiceStatus | null>(null);
  const [drawerTab, setDrawerTab] = useState<'overview' | 'logs'>('overview');
  const [svcLogs, setSvcLogs] = useState<LogLine[]>([]);

  const [mobileMenuOpen, setMobileMenuOpen] = useState(false);
  const [quickCreateOpen, setQuickCreateOpen] = useState(false);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [cmdQuery, setCmdQuery] = useState('');
  const [consoleOpen, setConsoleOpen] = useState(false);
  const [consoleInput, setConsoleInput] = useState('');
  const [consoleLines, setConsoleLines] = useState<string[]>([]);

  const [copiedKey, setCopiedKey] = useState<string | null>(null);
  const [toast, setToast] = useState<string | null>(null);

  useEffect(() => {
    document.documentElement.setAttribute('data-theme', theme);
    localStorage.setItem('tulpar_theme', theme);
  }, [theme]);

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    window.setTimeout(() => setToast(null), 2600);
  }, []);

  const fetchAll = useCallback(async () => {
    try {
      const [hRes, tsRes, sRes, oRes, aRes] = await Promise.all([
        fetch('/api/v1/health'),
        fetch('/api/v1/system/timeseries'),
        fetch('/api/v1/services'),
        fetch('/api/v1/system/overview'),
        fetch('/api/v1/audit'),
      ]);
      if (hRes.ok) setHealth((await hRes.json()) as HealthInfo);
      if (tsRes.ok) {
        const tsData = (await tsRes.json()) as { samples: TelemetrySample[]; latest: SystemMetrics };
        setSamples(tsData.samples || []);
        if (tsData.latest) setMetrics(tsData.latest);
      }
      if (sRes.ok) {
        const sData = (await sRes.json()) as { services: ServiceStatus[] };
        setServices(sData.services || []);
      }
      if (oRes.ok) setOverview((await oRes.json()) as OverviewData);
      if (aRes.ok) {
        const aData = (await aRes.json()) as { items: AuditItem[] };
        setAudit(aData.items || []);
      }
    } catch {
      // Transient restart resilience
    }
  }, []);

  useEffect(() => {
    void fetchAll();
    const timer = window.setInterval(() => void fetchAll(), 2500);
    return () => window.clearInterval(timer);
  }, [fetchAll]);

  useEffect(() => {
    if (!selectedSvc) return;
    setDrawerTab('overview');
    void fetch(`/api/v1/services/${encodeURIComponent(selectedSvc.name)}/logs`)
      .then((r) => r.json())
      .then((d: { lines?: LogLine[] }) => setSvcLogs(d.lines || []))
      .catch(() => setSvcLogs([]));
  }, [selectedSvc]);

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
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const runServiceAction = async (name: string, action: 'start' | 'stop' | 'restart') => {
    setBusySvc(name);
    try {
      const res = await fetch(`/api/v1/services/${encodeURIComponent(name)}/${action}`, {
        method: 'POST',
      });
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
      void fetchAll();
    } finally {
      setBusySvc(null);
    }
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

  const handleConsoleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const cmd = consoleInput.trim().toLowerCase();
    if (!cmd) return;
    setConsoleInput('');
    if (cmd === 'clear') {
      setConsoleLines([]);
      return;
    }
    const next: string[] = [`$ tulpar ${cmd}`];
    if (cmd === 'status') {
      next.push(
        `TulparOS ${health?.version ?? '0.1.0'} | mode=${health?.mode} | db=${health?.db_status} | vault=${health?.vault_status} | panel_ram=${metrics?.panel_ram_mb.toFixed(1) ?? '0'}MB`
      );
    } else if (cmd === 'services') {
      services.forEach((s) => next.push(`  [${s.status.toUpperCase()}] ${s.name.padEnd(20)} :${s.port ?? '-'}`));
    } else if (cmd === 'doctor') {
      next.push(
        `Host=${metrics?.hostname} (${metrics?.platform}) | CPU=${metrics?.cpu_cores} cores (${metrics?.cpu_percent.toFixed(1)}%) | RAM=${metrics?.mem_percent.toFixed(1)}% | Disk=${metrics?.disk_percent.toFixed(1)}%`
      );
      next.push(`Security Score: ${overview?.security_score ?? 88}/100 | Zero-Telemetry: ON`);
    } else {
      next.push(`Unknown sandbox command '${cmd}'. Try: status, doctor, services, clear`);
    }
    setConsoleLines((prev) => [...prev, ...next]);
  };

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

  const cmdItems = [
    { id: 'theme', label: t('cmd.toggleTheme'), run: toggleTheme },
    { id: 'lang', label: t('cmd.toggleLang'), run: toggleLang },
    { id: 'console', label: t('cmd.toggleConsole'), run: () => setConsoleOpen((v) => !v) },
    { id: 'refresh', label: t('cmd.refreshMetrics'), run: () => void fetchAll() },
    ...services.map((s) => ({
      id: `svc-${s.name}`,
      label: `${s.display_name} (${s.name}) — ${t('services.inspect')}`,
      run: () => setSelectedSvc(s),
    })),
  ].filter((item) => item.label.toLowerCase().includes(cmdQuery.toLowerCase()));

  return (
    <div className="app-shell">
      {mobileMenuOpen && (
        <div className="sidebar-backdrop" onClick={() => setMobileMenuOpen(false)} />
      )}

      <aside className={`sidebar ${mobileMenuOpen ? 'open' : ''}`}>
        <div className="brand-row">
          <div className="brand-logo-wrap">
            <img src="/tulpar-logo.png" alt="TulparOS" className="brand-logo-img" />
            <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
              <span className="mono" style={{ fontSize: 10.5, color: '#94a3b8' }}>
                v{health?.version?.replace('-dev', '') ?? '0.1.0'}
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
        </div>

        <div className="node-pill">
          <span style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
            <span className="dot dot-ok dot-pulse" />
            <span className="mono">{metrics?.hostname || 'local-node'}</span>
          </span>
          <span className="mono" style={{ color: 'var(--text-muted)' }}>
            {health?.os || 'os'}
          </span>
        </div>

        <nav className="nav-section">
          <div className="nav-label">{t('nav.general')}</div>
          <button type="button" className="nav-item active" onClick={() => setMobileMenuOpen(false)}>
            <span className="nav-item-left">
              <Activity size={15} strokeWidth={1.6} />
              {t('nav.overview')}
            </span>
          </button>
          <button
            type="button"
            className="nav-item"
            onClick={() => showToast(t('phaseToast', { feature: t('nav.domains') }))}
          >
            <span className="nav-item-left">
              <Globe size={15} strokeWidth={1.6} />
              {t('nav.domains')}
            </span>
            <span className="kbd tabular">{overview?.hosting_summary.domains ?? 4}</span>
          </button>

          <div className="nav-label">{t('nav.resources')}</div>
          <button
            type="button"
            className="nav-item"
            onClick={() => showToast(t('phaseToast', { feature: t('nav.files') }))}
          >
            <span className="nav-item-left">
              <FolderOpen size={15} strokeWidth={1.6} />
              {t('nav.files')}
            </span>
          </button>
          <button
            type="button"
            className="nav-item"
            onClick={() => showToast(t('phaseToast', { feature: t('nav.databases') }))}
          >
            <span className="nav-item-left">
              <Database size={15} strokeWidth={1.6} />
              {t('nav.databases')}
            </span>
            <span className="kbd tabular">{overview?.hosting_summary.databases ?? 9}</span>
          </button>
          <button
            type="button"
            className="nav-item"
            onClick={() => showToast(t('phaseToast', { feature: t('nav.mail') }))}
          >
            <span className="nav-item-left">
              <Mail size={15} strokeWidth={1.6} />
              {t('nav.mail')}
            </span>
            <span className="kbd tabular">{overview?.hosting_summary.mailboxes ?? 28}</span>
          </button>
          <button
            type="button"
            className="nav-item"
            onClick={() => showToast(t('phaseToast', { feature: t('nav.dns') }))}
          >
            <span className="nav-item-left">
              <Network size={15} strokeWidth={1.6} />
              {t('nav.dns')}
            </span>
          </button>
          <button
            type="button"
            className="nav-item"
            onClick={() => showToast(t('phaseToast', { feature: t('nav.backups') }))}
          >
            <span className="nav-item-left">
              <Archive size={15} strokeWidth={1.6} />
              {t('nav.backups')}
            </span>
          </button>

          <div className="nav-label">{t('nav.admin')}</div>
          <button
            type="button"
            className="nav-item"
            onClick={() => showToast(t('phaseToast', { feature: t('nav.customers') }))}
          >
            <span className="nav-item-left">
              <Users size={15} strokeWidth={1.6} />
              {t('nav.customers')}
            </span>
            <span className="kbd tabular">{overview?.hosting_summary.customers ?? 12}</span>
          </button>
          <button type="button" className="nav-item" onClick={() => setMobileMenuOpen(false)}>
            <span className="nav-item-left">
              <Server size={15} strokeWidth={1.6} />
              {t('nav.services')}
            </span>
            <span className="kbd tabular">{services.length}</span>
          </button>
          <button
            type="button"
            className="nav-item"
            onClick={() => showToast(t('phaseToast', { feature: t('nav.firewall') }))}
          >
            <span className="nav-item-left">
              <Shield size={15} strokeWidth={1.6} />
              {t('nav.firewall')}
            </span>
          </button>
          <button
            type="button"
            className="nav-item"
            onClick={() => showToast(t('phaseToast', { feature: t('nav.plugins') }))}
          >
            <span className="nav-item-left">
              <Puzzle size={15} strokeWidth={1.6} />
              {t('nav.plugins')}
            </span>
            <span className="kbd tabular">{overview?.hosting_summary.plugins_active ?? 5}</span>
          </button>
        </nav>

        <div className="sidebar-footer">
          <div className="sidebar-mini-meter mono tabular">
            <span>RAM {metrics ? `${metrics.mem_percent.toFixed(0)}%` : '—'}</span>
            <span>DSK {metrics ? `${metrics.disk_percent.toFixed(0)}%` : '—'}</span>
            <span>APP {metrics ? `${metrics.panel_ram_mb.toFixed(1)}M` : '—'}</span>
          </div>
          <div className="sidebar-controls">
            <button type="button" className="btn" onClick={toggleLang}>
              {i18n.language.toUpperCase()}
            </button>
            <button type="button" className="btn btn-icon" onClick={toggleTheme} aria-label="Toggle theme">
              {theme === 'dark' ? <Sun size={14} /> : <Moon size={14} />}
            </button>
            <span className="badge" title={t('sandbox.zeroTelemetry')}>
              <ShieldCheck size={12} />
              WAL
            </span>
          </div>
        </div>
      </aside>

      <div className="main-col">
        {health?.sandbox && (
          <div className="sandbox-banner">
            <span>{t('sandbox.banner')}</span>
            <span className="mono">{t('sandbox.zeroTelemetry')}</span>
          </div>
        )}

        <header className="topbar">
          <div style={{ display: 'flex', alignItems: 'center', gap: 10, minWidth: 0 }}>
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
              <strong>{t('nav.overview')}</strong>
            </div>
          </div>

          <button type="button" className="cmd-trigger" onClick={() => setCmdOpen(true)} aria-label="Command palette">
            <span style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
              <Search size={13} />
              <span className="cmd-trigger-text">{t('topbar.searchPlaceholder')}</span>
            </span>
            <span className="kbd cmd-trigger-kbd">Ctrl+K</span>
          </button>

          <div className="topbar-actions">
            <button
              type="button"
              className="btn btn-primary"
              onClick={() => setQuickCreateOpen((v) => !v)}
            >
              <Plus size={14} />
              <span className="hide-mobile">{t('topbar.quickCreate')}</span>
              <ChevronDown size={13} className="hide-mobile" />
            </button>

            <button
              type="button"
              className="btn"
              onClick={() => setConsoleOpen((v) => !v)}
              aria-label={t('topbar.terminal')}
              title={t('topbar.terminal')}
            >
              <Terminal size={13} />
              <span className="hide-mobile">{t('topbar.terminal')}</span>
            </button>

            <button type="button" className="btn btn-icon" onClick={() => void fetchAll()} aria-label={t('topbar.refresh')}>
              <RefreshCw size={13} />
            </button>

            {quickCreateOpen && (
              <div className="dropdown-menu">
                {[
                  { icon: Globe, label: t('topbar.createDomain') },
                  { icon: Users, label: t('topbar.createCustomer') },
                  { icon: Database, label: t('topbar.createDb') },
                  { icon: Mail, label: t('topbar.createMail') },
                ].map((item) => (
                  <button
                    key={item.label}
                    type="button"
                    className="nav-item"
                    onClick={() => {
                      setQuickCreateOpen(false);
                      showToast(t('phaseToast', { feature: item.label }));
                    }}
                  >
                    <span className="nav-item-left">
                      <item.icon size={14} />
                      {item.label}
                    </span>
                  </button>
                ))}
              </div>
            )}
          </div>
        </header>

        <main className="content-scroll">
          {/* 1. Server Identity + Service Health Strip */}
          <section className="hero-strip">
            <div className="hero-top">
              <div className="hero-identity">
                <span className="dot dot-ok dot-pulse" />
                <h1 className="hero-host mono">{metrics?.hostname || 'tulpar-node'}</h1>
                <span className="badge mono">{metrics?.platform || `${health?.os}/${health?.arch}`}</span>
                <span className="badge badge-accent mono">{t('hero.liveStream')}</span>
              </div>

              <div className="hero-meta-row">
                <button
                  type="button"
                  className="copy-chip mono tabular"
                  onClick={() => copyText('ip', metrics?.local_ip || '127.0.0.1')}
                  title={t('hero.ipAddress')}
                >
                  <span>{metrics?.local_ip || '127.0.0.1'}</span>
                  {copiedKey === 'ip' ? <Check size={12} color="var(--status-ok)" /> : <Copy size={12} />}
                </button>
                <span className="badge mono tabular">
                  <Clock size={11} />
                  {metrics ? fmtUptime(metrics.uptime_seconds, i18n.language) : '—'}
                </span>
                <span className="badge badge-ok tabular">
                  {overview ? `${overview.services_running}/${overview.services_total}` : `${services.length}`} {t('hero.servicesOnline')}
                </span>
              </div>
            </div>

            <div className="health-strip">
              {services.map((svc) => {
                const running = svc.status === 'running';
                return (
                  <button
                    key={svc.name}
                    type="button"
                    className="svc-pill"
                    onClick={() => setSelectedSvc(svc)}
                  >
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

          {/* 2. 4 Precision Telemetry KPI Cards with Live Sparklines */}
          <section className="kpi-grid">
            <div className="card kpi-card">
              <div className="kpi-header">
                <span>{t('kpi.cpu')}</span>
                <Cpu size={14} color="#0ea5e9" />
              </div>
              <div className="kpi-value-row">
                <div className="kpi-value tabular">{metrics ? `${metrics.cpu_percent.toFixed(1)}%` : '—'}</div>
                <span className="kpi-sub mono tabular">
                  {metrics ? `${metrics.cpu_cores} ${t('kpi.cores')}` : '—'}
                </span>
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

          {/* 3. Hero Telemetry Area Chart + Security Advisor & Hosting Overview */}
          <section className="grid-hero">
            <div className="card">
              <div className="section-head">
                <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                  <h2 className="section-title">{t('chart.title')}</h2>
                  <span className="badge badge-ok mono">LIVE</span>
                </div>
                <div className="tabs">
                  <button
                    type="button"
                    className={`tab-btn ${chartTab === 'compute' ? 'active' : ''}`}
                    onClick={() => setChartTab('compute')}
                  >
                    {t('chart.tabCompute')}
                  </button>
                  <button
                    type="button"
                    className={`tab-btn ${chartTab === 'network' ? 'active' : ''}`}
                    onClick={() => setChartTab('network')}
                  >
                    {t('chart.tabNetwork')}
                  </button>
                  <button
                    type="button"
                    className={`tab-btn ${chartTab === 'disk' ? 'active' : ''}`}
                    onClick={() => setChartTab('disk')}
                  >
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
                  <span>
                    {t('chart.current')}: <strong style={{ color: 'var(--text-primary)' }}>{activeChartConfig.primaryStats.cur.toFixed(1)}{activeChartConfig.primaryUnit}</strong>
                  </span>
                  <span>
                    {t('chart.average')}: <strong style={{ color: 'var(--text-primary)' }}>{activeChartConfig.primaryStats.avg.toFixed(1)}{activeChartConfig.primaryUnit}</strong>
                  </span>
                  <span>
                    {t('chart.peak')}: <strong style={{ color: 'var(--text-primary)' }}>{activeChartConfig.primaryStats.peak.toFixed(1)}{activeChartConfig.primaryUnit}</strong>
                  </span>
                </div>
              </div>
            </div>

            <div className="card" style={{ display: 'flex', flexDirection: 'column', justifyContent: 'space-between' }}>
              <div>
                <div className="section-head">
                  <h2 className="section-title">{t('security.title')}</h2>
                  <span className="badge badge-spark mono">{health?.mode ?? 'sandbox'}</span>
                </div>

                <div className="security-top">
                  <RadialGauge score={overview?.security_score ?? 88} label={t('security.scoreLabel')} />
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
                <div className="hosting-stat">
                  <div className="hosting-stat-val tabular">
                    {overview ? `${overview.hosting_summary.customers}/${overview.hosting_summary.resellers}` : '12/2'}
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

          {/* 4. Bottom Operations Grid: Services Table + Live SQLite Audit Feed */}
          <section className="grid-ops">
            <div className="card">
              <div className="section-head">
                <h2 className="section-title">{t('services.title')}</h2>
                <div className="tabs">
                  <button
                    type="button"
                    className={`tab-btn ${svcFilter === 'all' ? 'active' : ''}`}
                    onClick={() => setSvcFilter('all')}
                  >
                    {t('services.filterAll')} ({services.length})
                  </button>
                  <button
                    type="button"
                    className={`tab-btn ${svcFilter === 'running' ? 'active' : ''}`}
                    onClick={() => setSvcFilter('running')}
                  >
                    {t('services.filterRunning')}
                  </button>
                  <button
                    type="button"
                    className={`tab-btn ${svcFilter === 'stopped' ? 'active' : ''}`}
                    onClick={() => setSvcFilter('stopped')}
                  >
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
                            <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                              {svc.name}
                            </div>
                          </td>
                          <td>
                            <span className="badge mono">{svc.category}</span>
                          </td>
                          <td className="mono tabular">{svc.port ? `:${svc.port}` : '—'}</td>
                          <td>
                            <span className={`badge ${isRunning ? 'badge-ok' : ''}`}>
                              <span className={`dot ${isRunning ? 'dot-ok dot-pulse' : 'dot-stopped'}`} />
                              {isRunning ? t('services.running') : t('services.stopped')}
                            </span>
                          </td>
                          <td style={{ textAlign: 'right' }}>
                            <div style={{ display: 'inline-flex', gap: 5 }}>
                              {!isRunning ? (
                                <button
                                  type="button"
                                  className="btn"
                                  disabled={isBusy}
                                  onClick={() => void runServiceAction(svc.name, 'start')}
                                >
                                  <Play size={12} />
                                  {t('services.start')}
                                </button>
                              ) : (
                                <>
                                  <button
                                    type="button"
                                    className="btn"
                                    disabled={isBusy}
                                    onClick={() => void runServiceAction(svc.name, 'restart')}
                                  >
                                    <RotateCw size={12} />
                                    {t('services.restart')}
                                  </button>
                                  {svc.name !== 'TulparOS-Core' && (
                                    <button
                                      type="button"
                                      className="btn"
                                      disabled={isBusy}
                                      onClick={() => void runServiceAction(svc.name, 'stop')}
                                    >
                                      <Square size={12} />
                                      {t('services.stop')}
                                    </button>
                                  )}
                                </>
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
                {audit.length === 0 ? (
                  <div style={{ padding: 14, color: 'var(--text-muted)', fontSize: 12.5 }}>{t('audit.empty')}</div>
                ) : (
                  audit.map((ev) => (
                    <div key={ev.id} className="audit-row">
                      <div style={{ minWidth: 0 }}>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                          <span className="badge badge-accent mono">{ev.action}</span>
                          <strong className="mono" style={{ fontSize: 12 }}>
                            {ev.target}
                          </strong>
                        </div>
                        <div className="mono" style={{ fontSize: 11, color: 'var(--text-muted)', marginTop: 3 }}>
                          actor={ev.actor} · ip={ev.ip_address || '127.0.0.1'}
                        </div>
                      </div>
                      <span className="mono tabular" style={{ fontSize: 11, color: 'var(--text-muted)', flexShrink: 0 }}>
                        {ev.created_at.slice(11, 19)}
                      </span>
                    </div>
                  ))
                )}
              </div>
            </div>
          </section>
        </main>

        {/* Docked Bottom Quick Console */}
        {consoleOpen && (
          <section className="console-dock">
            <div className="console-head">
              <span className="mono" style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                <Terminal size={13} color="#38bdf8" />
                {t('console.title')}
              </span>
              <button type="button" className="btn btn-icon" onClick={() => setConsoleOpen(false)} aria-label="Close console">
                <X size={13} />
              </button>
            </div>
            <div className="console-body mono">
              <div style={{ color: '#64748b' }}>{t('console.ready')}</div>
              {consoleLines.map((line, i) => (
                <div key={i} style={{ color: line.startsWith('$') ? '#38bdf8' : '#cbd5e1', whiteSpace: 'pre-wrap' }}>
                  {line}
                </div>
              ))}
            </div>
            <form className="console-input-row" onSubmit={handleConsoleSubmit}>
              <span className="mono" style={{ color: '#10b981' }}>
                tulpar&gt;
              </span>
              <input
                className="console-input mono"
                placeholder={t('console.hint')}
                value={consoleInput}
                onChange={(e) => setConsoleInput(e.target.value)}
                autoFocus
              />
            </form>
          </section>
        )}
      </div>

      {/* Tabbed Service Inspector Slide-Over Drawer */}
      {selectedSvc && (
        <div className="backdrop" onClick={() => setSelectedSvc(null)}>
          <div className="drawer" onClick={(e) => e.stopPropagation()}>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <div>
                <h3 style={{ margin: 0, fontSize: 16 }}>{selectedSvc.display_name}</h3>
                <div className="mono" style={{ fontSize: 12, color: 'var(--text-muted)' }}>
                  {selectedSvc.name}
                </div>
              </div>
              <button
                type="button"
                className="btn btn-icon"
                onClick={() => setSelectedSvc(null)}
                aria-label={t('drawer.close')}
              >
                <X size={14} />
              </button>
            </div>

            <div className="tabs" style={{ alignSelf: 'flex-start' }}>
              <button
                type="button"
                className={`tab-btn ${drawerTab === 'overview' ? 'active' : ''}`}
                onClick={() => setDrawerTab('overview')}
              >
                {t('drawer.tabOverview')}
              </button>
              <button
                type="button"
                className={`tab-btn ${drawerTab === 'logs' ? 'active' : ''}`}
                onClick={() => setDrawerTab('logs')}
              >
                {t('drawer.tabLogs')} ({svcLogs.length})
              </button>
            </div>

            {drawerTab === 'overview' ? (
              <div className="card" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
                <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span style={{ color: 'var(--text-secondary)' }}>{t('services.status')}</span>
                  <span className={`badge ${selectedSvc.status === 'running' ? 'badge-ok' : ''}`}>
                    {selectedSvc.status}
                  </span>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span style={{ color: 'var(--text-secondary)' }}>{t('drawer.port')}</span>
                  <span className="mono tabular">{selectedSvc.port ? `:${selectedSvc.port}` : '—'}</span>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span style={{ color: 'var(--text-secondary)' }}>{t('drawer.mode')}</span>
                  <span className="mono">{health?.mode}</span>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span style={{ color: 'var(--text-secondary)' }}>{t('drawer.db')}</span>
                  <span className="mono">{health?.db_status}</span>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between' }}>
                  <span style={{ color: 'var(--text-secondary)' }}>{t('drawer.vault')}</span>
                  <span className="mono">{health?.vault_status}</span>
                </div>
                <div style={{ display: 'flex', gap: 8, marginTop: 8 }}>
                  <button
                    type="button"
                    className="btn btn-primary"
                    onClick={() => void runServiceAction(selectedSvc.name, 'restart')}
                  >
                    <RotateCw size={13} />
                    {t('services.restart')}
                  </button>
                  {selectedSvc.name !== 'TulparOS-Core' && (
                    <button
                      type="button"
                      className="btn"
                      onClick={() =>
                        void runServiceAction(
                          selectedSvc.name,
                          selectedSvc.status === 'running' ? 'stop' : 'start'
                        )
                      }
                    >
                      {selectedSvc.status === 'running' ? t('services.stop') : t('services.start')}
                    </button>
                  )}
                </div>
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

      {/* Ctrl+K Command Palette Modal */}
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
              {cmdItems.length === 0 ? (
                <div style={{ padding: 14, color: 'var(--text-muted)', fontSize: 13 }}>
                  {t('cmd.noResults')}
                </div>
              ) : (
                cmdItems.map((item) => (
                  <button
                    key={item.id}
                    type="button"
                    className="nav-item"
                    onClick={() => {
                      item.run();
                      setCmdOpen(false);
                    }}
                  >
                    <span>{item.label}</span>
                  </button>
                ))
              )}
            </div>
          </div>
        </div>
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
