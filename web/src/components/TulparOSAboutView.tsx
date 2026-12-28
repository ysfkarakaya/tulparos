import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Activity,
  AlertTriangle,
  ArrowRight,
  CheckCircle2,
  Circle,
  Copy,
  Download,
  ExternalLink,
  GitBranch,
  GitCommitHorizontal,
  Globe,
  Layers,
  ListChecks,
  Loader2,
  Lock,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  Terminal,
  Trash2,
} from 'lucide-react';
import { api } from '../api';
import type { User } from '../types';
import { ServerMigrationPackCard } from './EnterpriseModalsAndCards';

export interface UpdateCommitItem {
  sha: string;
  short_sha: string;
  message: string;
  author: string;
  date: string;
  url: string;
  is_current: boolean;
}

export interface ReleaseInfo {
  tag_name: string;
  name: string;
  published_at: string;
  html_url: string;
  body: string;
}

export interface SystemAboutInfo {
  app_name: string;
  version: string;
  license: string;
  repo_url: string;
  repo_slug: string;
  go_version: string;
  os: string;
  arch: string;
  mode: string;
  data_dir: string;
  zero_telemetry: boolean;
  git_repo_detected: boolean;
  git_branch: string;
  current_commit: string;
  current_short_sha: string;
  current_message: string;
  current_date: string;
  working_tree_dirty: boolean;
  remote_commit: string;
  remote_short_sha: string;
  update_available: boolean;
  commits_behind: number;
  last_checked_at: string;
  check_error?: string;
  latest_release?: ReleaseInfo | null;
  recent_commits: UpdateCommitItem[];
}

interface UpdateApplyResult {
  updated: boolean;
  previous_commit: string;
  new_commit: string;
  output: string;
  needs_rebuild: boolean;
}

interface ReconcileItem {
  resource: string;
  category: string;
  panel_state: string;
  actual_state: string;
  status: 'ok' | 'drift' | 'simulated' | 'missing';
  detail?: string;
}

interface PlatformCapability {
  module: string;
  label: string;
  status: 'ready' | 'needs_install' | 'needs_config' | 'simulated' | 'unsupported';
  platform: string;
  detail: string;
}

interface SystemReconcileReport {
  summary: {
    total: number;
    ok: number;
    drift: number;
    simulated: number;
    os: string;
    arch: string;
    sandbox: boolean;
    checked_at: string;
  };
  checks: ReconcileItem[];
  capabilities: PlatformCapability[];
}

interface PersistentJob {
  id: string;
  kind: string;
  target: string;
  status: string;
  message: string;
  started_at: string;
  finished_at?: string;
}

interface ChecklistItem {
  id: string;
  title_key: string;
  desc_key: string;
  done: boolean;
  nav_target: string;
  detail?: string;
}

interface ChecklistPayload {
  completed: number;
  total: number;
  percent: number;
  items: ChecklistItem[];
}

interface PanelDomainInfo {
  domain: string;
  https_url: string;
  panel_port: number;
  caddy_file: string;
  caddy_active: boolean;
  sandbox: boolean;
}

interface Props {
  currentUser: User;
  onToast: (msg: string) => void;
  onUpdateStatus?: (available: boolean) => void;
  onNavigate?: (page: string) => void;
}

export function TulparOSAboutView({ currentUser, onToast, onUpdateStatus, onNavigate }: Props) {
  const { t } = useTranslation();
  const isAdmin = currentUser.role === 'admin';

  const [aboutTab, setAboutTab] = useState<'updates' | 'stack' | 'reconcile' | 'jobs'>('updates');
  const [about, setAbout] = useState<SystemAboutInfo | null>(null);
  const [checking, setChecking] = useState(false);
  const [applying, setApplying] = useState(false);
  const [updatingRelease, setUpdatingRelease] = useState(false);
  const [restartPendingTag, setRestartPendingTag] = useState('');
  const [restartingCore, setRestartingCore] = useState(false);
  const [applyRes, setApplyRes] = useState<UpdateApplyResult | null>(null);
  const [panelDomainInfo, setPanelDomainInfo] = useState<PanelDomainInfo | null>(null);
  const [panelDomainInput, setPanelDomainInput] = useState('');
  const [savingPanelDomain, setSavingPanelDomain] = useState(false);
  const [checklist, setChecklist] = useState<ChecklistPayload | null>(null);
  const [reconcile, setReconcile] = useState<SystemReconcileReport | null>(null);
  const [reconciling, setReconciling] = useState(false);
  const [jobs, setJobs] = useState<PersistentJob[]>([]);
  const [loadingJobs, setLoadingJobs] = useState(false);
  const [stackItems, setStackItems] = useState<
    Array<{
      name: string;
      version: string;
      license: string;
      sha256: string;
      supported: boolean;
      installed: boolean;
      target_dir: string;
      service_name?: string;
    }>
  >([]);
  const [loadingStack, setLoadingStack] = useState(false);
  const [installingComp, setInstallingComp] = useState('');

  const loadStack = useCallback(async () => {
    setLoadingStack(true);
    try {
      const res = await api<{ components: typeof stackItems }>('/api/v1/system/stack');
      setStackItems(res.components || []);
    } catch {
      // ignore
    } finally {
      setLoadingStack(false);
    }
  }, []);

  const installStackComp = async (name: string) => {
    setInstallingComp(name);
    try {
      await api(`/api/v1/system/stack/${encodeURIComponent(name)}/install`, { method: 'POST' });
      onToast(t('systemHealth.stackInstalled', { name }));
      await loadStack();
    } catch (e) {
      onToast(e instanceof Error ? e.message : t('systemHealth.stackFailed'));
    } finally {
      setInstallingComp('');
    }
  };

  const loadReconcile = useCallback(async () => {
    setReconciling(true);
    try {
      const res = await api<{ report: SystemReconcileReport }>('/api/v1/system/reconcile');
      setReconcile(res.report);
    } catch {
      // ignore
    } finally {
      setReconciling(false);
    }
  }, []);

  const loadJobs = useCallback(async () => {
    setLoadingJobs(true);
    try {
      const res = await api<{ jobs: PersistentJob[] }>('/api/v1/jobs');
      setJobs(res.jobs || []);
    } catch {
      // ignore
    } finally {
      setLoadingJobs(false);
    }
  }, []);

  const checkUpdates = useCallback(
    async (silent = false) => {
      setChecking(true);
      try {
        const res = await api<{ about: SystemAboutInfo }>('/api/v1/system/update/check', { method: 'POST' });
        setAbout(res.about);
        onUpdateStatus?.(Boolean(res.about.update_available));
        if (!silent) {
          onToast(
            res.about.update_available
              ? t('about.toastFound', { count: res.about.commits_behind || 1 })
              : t('about.toastUpToDate'),
          );
        }
      } catch (err) {
        if (!silent) onToast(err instanceof Error ? err.message : 'Update check failed');
      } finally {
        setChecking(false);
      }
    },
    [onToast, onUpdateStatus, t],
  );

  const loadPanelDomainAndChecklist = useCallback(async () => {
    if (!isAdmin) return;
    try {
      const [pd, cl] = await Promise.all([
        api<PanelDomainInfo>('/api/v1/system/panel-domain'),
        api<ChecklistPayload>('/api/v1/system/checklist'),
      ]);
      setPanelDomainInfo(pd);
      setPanelDomainInput(pd.domain || '');
      setChecklist(cl);
    } catch {
      // ignore
    }
  }, [isAdmin]);

  useEffect(() => {
    void (async () => {
      try {
        const res = await api<{ about: SystemAboutInfo }>('/api/v1/system/about');
        setAbout(res.about);
        onUpdateStatus?.(Boolean(res.about.update_available));
        // Auto-check GitHub on first visit if never checked yet
        if (!res.about.last_checked_at) {
          void checkUpdates(true);
        }
      } catch {
        // ignore
      }
    })();
    if (isAdmin) {
      void loadReconcile();
      void loadPanelDomainAndChecklist();
    }
    void loadJobs();
  }, [checkUpdates, isAdmin, loadJobs, loadPanelDomainAndChecklist, loadReconcile, onUpdateStatus]);

  const savePanelDomain = async () => {
    const val = panelDomainInput.trim();
    if (!val) return;
    setSavingPanelDomain(true);
    try {
      const res = await api<PanelDomainInfo>('/api/v1/system/panel-domain', {
        method: 'PUT',
        body: JSON.stringify({ domain: val }),
      });
      setPanelDomainInfo(res);
      setPanelDomainInput(res.domain);
      onToast(t('about.panelDomainSaved', { domain: res.domain }));
      void loadPanelDomainAndChecklist();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Failed to save panel domain');
    } finally {
      setSavingPanelDomain(false);
    }
  };

  const removePanelDomain = async () => {
    setSavingPanelDomain(true);
    try {
      await api('/api/v1/system/panel-domain', { method: 'DELETE' });
      setPanelDomainInfo((prev) => (prev ? { ...prev, domain: '', https_url: '', caddy_active: false } : null));
      setPanelDomainInput('');
      onToast(t('about.panelDomainRemoved'));
      void loadPanelDomainAndChecklist();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Failed to remove panel domain');
    } finally {
      setSavingPanelDomain(false);
    }
  };

  const applyReleaseBinaryUpdate = async () => {
    setUpdatingRelease(true);
    try {
      const res = await api<{ result: { tag_name: string; restart_pending?: boolean }; about: SystemAboutInfo }>('/api/v1/system/update/release', {
        method: 'POST',
      });
      setAbout(res.about);
      if (res.result.restart_pending) {
        setRestartPendingTag(res.result.tag_name);
      }
      onToast(t('about.releaseUpdatedOk', { tag: res.result.tag_name }));
      void loadJobs();
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Release update failed');
    } finally {
      setUpdatingRelease(false);
    }
  };

  const restartCoreService = async () => {
    setRestartingCore(true);
    try {
      await api('/api/v1/system/restart', { method: 'POST' });
      onToast(t('about.restartingCore'));
      const deadline = Date.now() + 30000;
      while (Date.now() < deadline) {
        await new Promise((r) => setTimeout(r, 1500));
        try {
          const h = await fetch('/api/v1/health');
          if (h.ok) {
            setRestartPendingTag('');
            window.location.reload();
            return;
          }
        } catch {
          // still restarting
        }
      }
      onToast(t('about.restartTimeout'));
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Restart failed');
    } finally {
      setRestartingCore(false);
    }
  };

  const applyGitUpdate = async () => {
    setApplying(true);
    try {
      const res = await api<{ result: UpdateApplyResult; about: SystemAboutInfo }>('/api/v1/system/update/apply', {
        method: 'POST',
      });
      setApplyRes(res.result);
      setAbout(res.about);
      onUpdateStatus?.(Boolean(res.about.update_available));
      onToast(res.result.updated ? t('about.pullOk') : t('about.toastUpToDate'));
    } catch (err) {
      onToast(err instanceof Error ? err.message : 'Git update failed');
    } finally {
      setApplying(false);
    }
  };

  const copy = (txt: string) => {
    void navigator.clipboard?.writeText(txt);
    onToast(t('topbar.copied'));
  };

  const rebuildCmd =
    about?.os === 'windows'
      ? 'cd web; npm.cmd run build; cd ..; go build -o bin/tulpar.exe ./cmd/tulpar'
      : 'cd web && npm run build && cd .. && go build -o bin/tulpar ./cmd/tulpar';

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      {/* Hero Banner */}
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            flexWrap: 'wrap',
            gap: 14,
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: 14 }}>
            <img
              src="/favicon.png"
              alt="TulparOS"
              style={{
                width: 48,
                height: 48,
                borderRadius: 10,
                objectFit: 'contain',
                background: 'var(--bg-canvas)',
                border: '1px solid var(--border-subtle)',
                padding: 4,
              }}
            />
            <div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                <h1 style={{ margin: 0, fontSize: 19, fontWeight: 700 }}>TulparOS</h1>
                <span className="badge badge-accent mono">v{(about?.version || '0.1.0').replace(/^v/, '')}</span>
                <span className="badge mono">{about?.license || 'Apache-2.0'}</span>
                {about?.current_short_sha && (
                  <span className="badge mono">
                    <GitBranch size={11} /> {about.git_branch} · {about.current_short_sha}
                  </span>
                )}
              </div>
              <div style={{ fontSize: 12.5, color: 'var(--text-secondary)', marginTop: 4 }}>
                {t('about.tagline')}
              </div>
            </div>
          </div>

          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
            <a
              href={about?.repo_url || 'https://github.com/ysfkarakaya/tulparos'}
              target="_blank"
              rel="noreferrer"
              className="btn"
              style={{ textDecoration: 'none' }}
            >
              <span>GitHub</span>
              <ExternalLink size={12} />
            </a>
            <button
              type="button"
              className="btn btn-primary"
              disabled={checking || applying}
              onClick={() => void checkUpdates(false)}
            >
              {checking ? <Loader2 size={13} className="t-spin" /> : <RefreshCw size={13} />}
              {checking ? t('about.checking') : t('about.checkNow')}
            </button>
            {isAdmin && about?.git_repo_detected && about.update_available && (
              <button
                type="button"
                className="btn btn-primary"
                disabled={applying || checking}
                onClick={() => void applyGitUpdate()}
              >
                {applying ? <Loader2 size={13} className="t-spin" /> : <Download size={13} />}
                {applying ? t('about.pulling') : t('about.pullBtn')}
              </button>
            )}
          </div>
        </div>

        {/* Update Status Strip */}
        {about && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              flexWrap: 'wrap',
              gap: 10,
              padding: '11px 14px',
              borderRadius: 9,
              border: `1px solid ${
                about.check_error
                  ? 'rgba(239,68,68,0.35)'
                  : about.update_available
                    ? 'rgba(245,158,11,0.4)'
                    : 'rgba(16,185,129,0.35)'
              }`,
              background: about.check_error
                ? 'var(--status-danger-soft)'
                : about.update_available
                  ? 'var(--brand-spark-soft)'
                  : 'var(--status-ok-soft)',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap', fontSize: 13 }}>
              {about.check_error ? (
                <>
                  <AlertTriangle size={16} color="var(--status-danger)" />
                  <span>
                    <strong>{t('about.checkFailed')}:</strong> {about.check_error}
                  </span>
                </>
              ) : about.update_available ? (
                <>
                  <Sparkles size={16} color="var(--brand-spark)" />
                  <span>
                    <strong>{t('about.updateFoundTitle')}</strong> —{' '}
                    {t('about.behindDesc', {
                      count: about.commits_behind || 1,
                      cur: about.current_short_sha,
                      remote: about.remote_short_sha,
                    })}
                  </span>
                </>
              ) : (
                <>
                  <CheckCircle2 size={16} color="var(--status-ok)" />
                  <span>
                    <strong>{t('about.upToDateTitle')}</strong> — {t('about.upToDateDesc', { sha: about.current_short_sha || about.version })}
                  </span>
                </>
              )}
            </div>
            {about.last_checked_at && (
              <span className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                {t('about.lastChecked')}: {new Date(about.last_checked_at).toLocaleTimeString()}
              </span>
            )}
          </div>
        )}

        {/* Dirty working tree hint */}
        {about?.working_tree_dirty && (
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 12, color: 'var(--text-secondary)' }}>
            <AlertTriangle size={13} color="#f59e0b" />
            <span>{t('about.dirtyWarn')}</span>
          </div>
        )}

        {/* Apply Git Pull Result Banner */}
        {applyRes && (
          <div
            style={{
              display: 'flex',
              flexDirection: 'column',
              gap: 8,
              padding: 12,
              borderRadius: 8,
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, fontSize: 12.5 }}>
              <Terminal size={14} color="var(--accent-primary)" />
              <strong>
                git pull: {applyRes.previous_commit} → {applyRes.new_commit}
              </strong>
            </div>
            <pre className="log-box mono" style={{ margin: 0, fontSize: 11.5 }}>{applyRes.output}</pre>
            {applyRes.needs_rebuild && (
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8, fontSize: 12 }}>
                <span style={{ color: 'var(--text-secondary)' }}>{t('about.rebuildHint')}</span>
                <button type="button" className="copy-chip mono" onClick={() => copy(rebuildCmd)}>
                  <span>{rebuildCmd}</span>
                  <Copy size={11} />
                </button>
              </div>
            )}
          </div>
        )}
      </section>

      {/* Section Tabs: Updates | Reality Audit & Capabilities | Persistent Jobs */}
      <div className="tabs about-tabs">
        <button
          type="button"
          className={`tab-btn ${aboutTab === 'updates' ? 'active' : ''}`}
          onClick={() => setAboutTab('updates')}
        >
          <ShieldCheck size={13} />
          <span>{t('systemHealth.tabUpdates')}</span>
        </button>
        {isAdmin && (
          <button
            type="button"
            className={`tab-btn ${aboutTab === 'stack' ? 'active' : ''}`}
            onClick={() => {
              setAboutTab('stack');
              void loadStack();
            }}
          >
            <Layers size={13} />
            <span>{t('systemHealth.tabStack')}</span>
          </button>
        )}
        {isAdmin && (
          <button
            type="button"
            className={`tab-btn ${aboutTab === 'reconcile' ? 'active' : ''}`}
            onClick={() => {
              setAboutTab('reconcile');
              void loadReconcile();
            }}
          >
            <Activity size={13} />
            <span>{t('systemHealth.tabReconcile')}</span>
            {reconcile && reconcile.summary.drift > 0 && (
              <span className="badge badge-danger mono" style={{ fontSize: 10 }}>
                {reconcile.summary.drift}
              </span>
            )}
          </button>
        )}
        <button
          type="button"
          className={`tab-btn ${aboutTab === 'jobs' ? 'active' : ''}`}
          onClick={() => {
            setAboutTab('jobs');
            void loadJobs();
          }}
        >
          <ListChecks size={13} />
          <span>{t('systemHealth.tabJobs')}</span>
          <span className="badge mono" style={{ fontSize: 10 }}>{jobs.length}</span>
        </button>
      </div>

      {/* Tab 1: System Info + Upstream GitHub Changelog + Panel Domain & Readiness Checklist */}
      {aboutTab === 'updates' && (
      <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      {isAdmin && (
        <div className="form-grid-2" style={{ alignItems: 'start' }}>
          {/* Panel Custom Domain & Auto HTTPS */}
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
                <Lock size={15} color="var(--accent-primary)" />
                <span>{t('about.panelDomainTitle')}</span>
              </h3>
              {panelDomainInfo?.caddy_active && (
                <span className="badge badge-ok mono">HTTPS · Caddy</span>
              )}
            </div>
            <div style={{ fontSize: 12, color: 'var(--text-secondary)', lineHeight: 1.45 }}>
              {t('about.panelDomainDesc')}
            </div>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              <input
                type="text"
                className="input mono"
                style={{ flex: 1, minWidth: 200 }}
                value={panelDomainInput}
                onChange={(e) => setPanelDomainInput(e.target.value)}
                placeholder={t('about.panelDomainPlaceholder')}
              />
              <button
                type="button"
                className="btn btn-primary"
                disabled={savingPanelDomain || !panelDomainInput.trim()}
                onClick={() => void savePanelDomain()}
              >
                {savingPanelDomain ? <Loader2 size={13} className="t-spin" /> : <Globe size={13} />}
                <span>{t('about.panelDomainSave')}</span>
              </button>
              {panelDomainInfo?.domain && (
                <button
                  type="button"
                  className="btn btn-danger"
                  disabled={savingPanelDomain}
                  onClick={() => void removePanelDomain()}
                  title={t('about.panelDomainRemove')}
                >
                  <Trash2 size={13} />
                </button>
              )}
            </div>
            {panelDomainInfo?.https_url && (
              <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8, padding: '8px 10px', borderRadius: 8, background: 'var(--status-ok-soft)', border: '1px solid rgba(16,185,129,0.35)' }}>
                <a href={panelDomainInfo.https_url} target="_blank" rel="noreferrer" className="mono" style={{ fontSize: 12.5, fontWeight: 600, color: 'var(--status-ok)', textDecoration: 'none', display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                  <Lock size={12} />
                  <span>{panelDomainInfo.https_url}</span>
                  <ExternalLink size={11} />
                </a>
                <button type="button" className="copy-chip mono" onClick={() => copy(panelDomainInfo.https_url)}>
                  <Copy size={11} />
                </button>
              </div>
            )}
            <div style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{t('about.panelDomainHint')}</div>
          </section>

          {/* First-Run Production Readiness Checklist */}
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 11 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <div>
                <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
                  <ListChecks size={15} color="var(--accent-primary)" />
                  <span>{t('about.checklist.title')}</span>
                </h3>
                <div style={{ fontSize: 12, color: 'var(--text-secondary)', marginTop: 2 }}>
                  {t('about.checklist.desc')}
                </div>
              </div>
              {checklist && (
                <span className={`badge mono ${checklist.percent === 100 ? 'badge-ok' : 'badge-accent'}`} style={{ fontVariantNumeric: 'tabular-nums' }}>
                  {checklist.completed}/{checklist.total} ({checklist.percent}%)
                </span>
              )}
            </div>
            {checklist && (
              <div style={{ height: 6, borderRadius: 99, background: 'var(--bg-canvas)', overflow: 'hidden', border: '1px solid var(--border-subtle)' }}>
                <div style={{ height: '100%', width: `${checklist.percent}%`, background: checklist.percent === 100 ? 'var(--status-ok)' : 'var(--accent-primary)', transition: 'width 220ms ease' }} />
              </div>
            )}
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              {(checklist?.items || []).map((item) => (
                <div
                  key={item.id}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: 10,
                    padding: '7px 10px',
                    borderRadius: 8,
                    border: '1px solid var(--border-subtle)',
                    background: item.done ? 'var(--status-ok-soft)' : 'var(--bg-canvas)',
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', gap: 9, minWidth: 0 }}>
                    {item.done ? (
                      <CheckCircle2 size={15} color="var(--status-ok)" style={{ flexShrink: 0 }} />
                    ) : (
                      <Circle size={15} color="var(--text-muted)" style={{ flexShrink: 0 }} />
                    )}
                    <div style={{ minWidth: 0 }}>
                      <div style={{ fontSize: 12.5, fontWeight: 600, color: 'var(--text-primary)' }}>
                        {t(item.title_key)}
                        {item.detail && (
                          <span className="mono" style={{ marginLeft: 6, fontSize: 11, color: 'var(--text-muted)', fontWeight: 400 }}>
                            ({item.detail})
                          </span>
                        )}
                      </div>
                      <div style={{ fontSize: 11.5, color: 'var(--text-secondary)' }}>{t(item.desc_key)}</div>
                    </div>
                  </div>
                  {!item.done && onNavigate && item.nav_target !== 'about' && (
                    <button
                      type="button"
                      className="btn"
                      style={{ padding: '4px 9px', fontSize: 11.5, flexShrink: 0 }}
                      onClick={() => onNavigate(item.nav_target)}
                    >
                      <span>{t('about.checklist.go')}</span>
                      <ArrowRight size={11} />
                    </button>
                  )}
                </div>
              ))}
            </div>
          </section>
        </div>
      )}
      <div className="form-grid-2" style={{ alignItems: 'start' }}>
        {/* Left: System & Architecture Details */}
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
            <ShieldCheck size={15} color="var(--accent-primary)" />
            <span>{t('about.sysInfoTitle')}</span>
          </h3>

          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            {[
              { k: t('about.colVersion'), v: `v${(about?.version || '0.1.0').replace(/^v/, '')}` },
              { k: t('about.colBranch'), v: `${about?.git_branch || 'main'} @ ${about?.current_short_sha || 'local'}` },
              { k: t('about.colGo'), v: about?.go_version || '—' },
              { k: t('about.colPlatform'), v: about ? `${about.os} / ${about.arch}` : '—' },
              { k: t('about.colMode'), v: about?.mode || 'sandbox' },
              { k: t('about.colDataDir'), v: about?.data_dir || '.dev-data' },
              { k: t('about.colStorage'), v: 'SQLite WAL (1W / 4R Pool)' },
              { k: t('about.colVault'), v: 'AES-256-GCM Master Vault' },
              { k: t('about.colLicense'), v: `${about?.license || 'Apache-2.0'} (Open Source)` },
              { k: t('about.colTelemetry'), v: t('about.zeroTelemetryVal') },
            ].map((row) => (
              <div
                key={row.k}
                className="kv-row"
                style={{ paddingBottom: 7, borderBottom: '1px solid var(--border-subtle)' }}
              >
                <span>{row.k}</span>
                <span className="mono" style={{ color: 'var(--text-primary)', fontWeight: 500 }}>{row.v}</span>
              </div>
            ))}
          </div>

          {about?.latest_release && (
            <div
              style={{
                marginTop: 4,
                padding: '10px 12px',
                borderRadius: 8,
                border: '1px solid var(--border-subtle)',
                background: 'var(--bg-canvas)',
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 8,
              }}
            >
              <div>
                <div style={{ fontSize: 12, fontWeight: 600 }}>
                  {t('about.latestRelease')}: <span className="mono">{about.latest_release.tag_name}</span>
                </div>
                <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>{about.latest_release.name}</div>
              </div>
              <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
                {isAdmin && restartPendingTag && (
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={restartingCore || about.mode === 'sandbox'}
                    onClick={() => void restartCoreService()}
                  >
                    {restartingCore ? <Loader2 size={12} className="t-spin" /> : <RefreshCw size={12} />}
                    <span>{restartingCore ? t('about.restartingCore') : t('about.restartActivateBtn', { tag: restartPendingTag })}</span>
                  </button>
                )}
                {isAdmin && !restartPendingTag && (
                  <button
                    type="button"
                    className="btn btn-primary"
                    disabled={updatingRelease || about.mode === 'sandbox'}
                    title={about.mode === 'sandbox' ? 'Sandbox modunda canlı binary değiştirilmez (CLI: tulpar update --latest --restart)' : undefined}
                    onClick={() => void applyReleaseBinaryUpdate()}
                  >
                    {updatingRelease ? <Loader2 size={12} className="t-spin" /> : <Download size={12} />}
                    <span>{updatingRelease ? t('about.releaseUpdating') : t('about.releaseUpdateBtn')}</span>
                  </button>
                )}
                <a
                  href={about.latest_release.html_url}
                  target="_blank"
                  rel="noreferrer"
                  className="btn"
                  style={{ textDecoration: 'none' }}
                >
                  <span>GitHub Release</span>
                  <ExternalLink size={11} />
                </a>
              </div>
            </div>
          )}
        </section>

        {/* Right: Live GitHub Commit Changelog */}
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
              <GitCommitHorizontal size={15} color="var(--accent-primary)" />
              <span>{t('about.changelogTitle')}</span>
            </h3>
            <span className="badge mono">{about?.repo_slug || 'ysfkarakaya/tulparos'}</span>
          </div>

          <div style={{ display: 'flex', flexDirection: 'column', gap: 8, maxHeight: 430, overflowY: 'auto' }}>
            {(about?.recent_commits || []).map((c) => (
              <a
                key={c.sha}
                href={c.url}
                target="_blank"
                rel="noreferrer"
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  gap: 4,
                  padding: '9px 11px',
                  borderRadius: 8,
                  border: `1px solid ${c.is_current ? 'rgba(16,185,129,0.4)' : 'var(--border-subtle)'}`,
                  background: c.is_current ? 'var(--status-ok-soft)' : 'var(--bg-canvas)',
                  textDecoration: 'none',
                  color: 'inherit',
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                  <div style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                    <span className="badge mono badge-accent">{c.short_sha}</span>
                    {c.is_current && <span className="badge badge-ok" style={{ fontSize: 10 }}>{t('about.installedBadge')}</span>}
                  </div>
                  <span className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>
                    {c.date ? new Date(c.date).toLocaleString() : ''}
                  </span>
                </div>
                <div style={{ fontSize: 12.5, fontWeight: 500, color: 'var(--text-primary)', lineHeight: 1.4 }}>
                  {c.message}
                </div>
                <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>{c.author}</div>
              </a>
            ))}
            {(!about || about.recent_commits.length === 0) && (
              <div style={{ textAlign: 'center', padding: 24, color: 'var(--text-muted)', fontSize: 12.5 }}>
                {checking ? t('about.checking') : t('about.noCommits')}
              </div>
            )}
          </div>
        </section>
      </div>
      </div>
      )}

      {/* Tab 2: DB <-> OS Reconciler & Platform Capability Matrix */}
      {aboutTab === 'reconcile' && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <div>
                <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
                  <Activity size={15} color="var(--accent-primary)" />
                  <span>{t('systemHealth.reconcileTitle')}</span>
                </h3>
                <div style={{ fontSize: 12, color: 'var(--text-secondary)', marginTop: 2 }}>
                  {t('systemHealth.reconcileDesc')}
                </div>
              </div>
              <button
                type="button"
                className="btn"
                disabled={reconciling}
                onClick={() => void loadReconcile()}
              >
                {reconciling ? <Loader2 size={13} className="t-spin" /> : <RefreshCw size={13} />}
                <span>{t('systemHealth.reconcileBtn')}</span>
              </button>
            </div>

            {reconcile && (
              <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                <span className="badge badge-ok mono">
                  {t('systemHealth.sumOk')}: {reconcile.summary.ok}
                </span>
                <span className={`badge mono ${reconcile.summary.drift > 0 ? 'badge-danger' : ''}`}>
                  {t('systemHealth.sumDrift')}: {reconcile.summary.drift}
                </span>
                <span className="badge badge-warn mono">
                  {t('systemHealth.sumSimulated')}: {reconcile.summary.simulated}
                </span>
                <span className="badge mono">
                  {reconcile.summary.os}/{reconcile.summary.arch} {reconcile.summary.sandbox ? '· sandbox' : '· native'}
                </span>
              </div>
            )}

            <div className="table-wrap">
              <table className="data-table">
                <thead>
                  <tr>
                    <th>{t('systemHealth.colResource')}</th>
                    <th>{t('systemHealth.colPanel')}</th>
                    <th>{t('systemHealth.colActual')}</th>
                    <th>{t('systemHealth.colResult')}</th>
                  </tr>
                </thead>
                <tbody>
                  {(reconcile?.checks || []).map((c, idx) => (
                    <tr key={`${c.resource}-${idx}`}>
                      <td style={{ fontWeight: 500 }}>{c.resource}</td>
                      <td className="mono" style={{ fontSize: 12 }}>{c.panel_state}</td>
                      <td className="mono" style={{ fontSize: 12 }}>
                        <div>{c.actual_state}</div>
                        {c.detail && <div style={{ fontSize: 11, color: 'var(--text-muted)' }}>{c.detail}</div>}
                      </td>
                      <td>
                        <span
                          className={`badge mono ${
                            c.status === 'ok'
                              ? 'badge-ok'
                              : c.status === 'simulated'
                                ? 'badge-warn'
                                : 'badge-danger'
                          }`}
                        >
                          {c.status}
                        </span>
                      </td>
                    </tr>
                  ))}
                  {(!reconcile || reconcile.checks.length === 0) && (
                    <tr>
                      <td colSpan={4} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                        {t('systemHealth.noChecks')}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
          </section>

          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
                <Layers size={15} color="var(--accent-primary)" />
                <span>{t('systemHealth.capsTitle')}</span>
              </h3>
              <div style={{ fontSize: 12, color: 'var(--text-secondary)', marginTop: 2 }}>
                {t('systemHealth.capsDesc')}
              </div>
            </div>
            <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(260px, 1fr))', gap: 10 }}>
              {(reconcile?.capabilities || []).map((cap) => (
                <div
                  key={cap.module}
                  style={{
                    padding: '10px 12px',
                    borderRadius: 9,
                    border: '1px solid var(--border-subtle)',
                    background: 'var(--bg-canvas)',
                    display: 'flex',
                    flexDirection: 'column',
                    gap: 5,
                  }}
                >
                  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
                    <span style={{ fontWeight: 600, fontSize: 13 }}>{cap.label}</span>
                    <span
                      className={`badge mono ${
                        cap.status === 'ready'
                          ? 'badge-ok'
                          : cap.status === 'simulated' || cap.status === 'needs_config'
                            ? 'badge-warn'
                            : 'badge-danger'
                      }`}
                      style={{ fontSize: 10 }}
                    >
                      {cap.status}
                    </span>
                  </div>
                  <div style={{ fontSize: 11.5, color: 'var(--text-secondary)', lineHeight: 1.4 }}>{cap.detail}</div>
                </div>
              ))}
            </div>
          </section>
        </div>
      )}

      {/* Tab 3: Persistent Background Jobs */}
      {aboutTab === 'jobs' && (
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div>
              <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 7 }}>
                <ListChecks size={15} color="var(--accent-primary)" />
                <span>{t('systemHealth.jobsTitle')}</span>
              </h3>
              <div style={{ fontSize: 12, color: 'var(--text-secondary)', marginTop: 2 }}>
                {t('systemHealth.jobsDesc')}
              </div>
            </div>
            <button type="button" className="btn" disabled={loadingJobs} onClick={() => void loadJobs()}>
              {loadingJobs ? <Loader2 size={13} className="t-spin" /> : <RefreshCw size={13} />}
              <span>{t('systemHealth.reconcileBtn')}</span>
            </button>
          </div>
          <div className="table-wrap">
            <table className="data-table">
              <thead>
                <tr>
                  <th>{t('systemHealth.colKind')}</th>
                  <th>{t('systemHealth.colTarget')}</th>
                  <th>{t('systemHealth.colStatus')}</th>
                  <th>{t('systemHealth.colMessage')}</th>
                  <th>{t('systemHealth.colTime')}</th>
                </tr>
              </thead>
              <tbody>
                {jobs.map((j) => (
                  <tr key={j.id}>
                    <td className="mono" style={{ fontSize: 12 }}>{j.kind}</td>
                    <td className="mono" style={{ fontSize: 12 }}>{j.target || '—'}</td>
                    <td>
                      <span
                        className={`badge mono ${
                          j.status === 'completed'
                            ? 'badge-ok'
                            : j.status === 'simulated' || j.status === 'running' || j.status === 'verifying'
                              ? 'badge-warn'
                              : 'badge-danger'
                        }`}
                      >
                        {j.status}
                      </span>
                    </td>
                    <td style={{ fontSize: 12, color: 'var(--text-secondary)' }}>{j.message}</td>
                    <td className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                      {j.started_at ? new Date(j.started_at).toLocaleString() : '—'}
                    </td>
                  </tr>
                ))}
                {jobs.length === 0 && (
                  <tr>
                    <td colSpan={5} style={{ textAlign: 'center', color: 'var(--text-muted)', padding: 20 }}>
                      {t('systemHealth.noJobs')}
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {aboutTab === 'stack' && isAdmin && (
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
          <div className="section-head" style={{ marginBottom: 0 }}>
            <div>
              <h2 className="section-title">{t('systemHealth.stackTitle')}</h2>
              <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('systemHealth.stackSub')}</div>
            </div>
            <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
              <button
                type="button"
                className="copy-chip mono"
                onClick={() => copy('tulpar install --profile full')}
              >
                <span>tulpar install --profile full</span>
                <Copy size={11} />
              </button>
              <button type="button" className="btn btn-icon" disabled={loadingStack} onClick={() => void loadStack()}>
                <RefreshCw size={14} className={loadingStack ? 't-spin' : ''} />
              </button>
            </div>
          </div>

          <div
            style={{
              display: 'flex',
              flexDirection: 'column',
              gap: 8,
              padding: '10px 12px',
              borderRadius: 9,
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
            }}
          >
            <div style={{ fontSize: 12.5, fontWeight: 600 }}>{t('about.quickInstallTitle')}</div>
            <div style={{ fontSize: 11.5, color: 'var(--text-secondary)' }}>{t('about.quickInstallDesc')}</div>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 6 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                <span className="badge mono" style={{ minWidth: 68, justifyContent: 'center' }}>Linux</span>
                <button
                  type="button"
                  className="copy-chip mono"
                  style={{ fontSize: 11.5 }}
                  onClick={() => copy('curl -fsSL https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.sh | sudo bash')}
                >
                  <span>curl -fsSL https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.sh | sudo bash</span>
                  <Copy size={11} />
                </button>
              </div>
              <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
                <span className="badge mono" style={{ minWidth: 68, justifyContent: 'center' }}>Windows</span>
                <button
                  type="button"
                  className="copy-chip mono"
                  style={{ fontSize: 11.5 }}
                  onClick={() => copy('irm https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.ps1 | iex')}
                >
                  <span>irm https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.ps1 | iex</span>
                  <Copy size={11} />
                </button>
              </div>
            </div>
          </div>

          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>{t('systemHealth.stackComp')}</th>
                  <th>{t('systemHealth.stackVer')}</th>
                  <th>SHA-256</th>
                  <th>{t('systemHealth.stackStatus')}</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {stackItems.map((it) => {
                  const busyThis = installingComp === it.name;
                  return (
                    <tr key={it.name}>
                      <td>
                        <strong className="mono">{it.name}</strong>
                        {it.service_name && (
                          <div style={{ fontSize: 11, color: 'var(--text-muted)' }} className="mono">
                            {it.service_name}
                          </div>
                        )}
                      </td>
                      <td className="mono" style={{ fontSize: 12 }}>
                        v{it.version} · {it.license}
                      </td>
                      <td className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                        {it.sha256 ? it.sha256.slice(0, 14) + '…' : '—'}
                      </td>
                      <td>
                        <span className={`badge mono ${it.installed ? 'badge-ok' : ''}`}>
                          {it.installed ? t('common.installed') : t('common.available')}
                        </span>
                      </td>
                      <td style={{ textAlign: 'right' }}>
                        <button
                          type="button"
                          className={it.installed ? 'btn' : 'btn btn-primary'}
                          disabled={!it.supported || Boolean(installingComp)}
                          onClick={() => void installStackComp(it.name)}
                        >
                          {busyThis ? <Loader2 size={13} className="t-spin" /> : <Download size={13} />}
                          {busyThis
                            ? t('wm.installing')
                            : it.installed
                              ? t('systemHealth.stackReinstall')
                              : t('systemHealth.stackInstall')}
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </section>
      )}

      {isAdmin && <ServerMigrationPackCard onToast={onToast} />}
    </div>
  );
}
