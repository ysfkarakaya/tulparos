import { RowActions } from './RowActions';
import { useCallback, useEffect, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive,
  ArrowLeft,
  Code2,
  Copy,
  CornerDownRight,
  ExternalLink,
  FolderOpen,
  GitFork,
  Globe,
  HardDrive,
  KeyRound,
  Layers,
  List,
  Loader2,
  Lock,
  Network,
  Plus,
  Search,
  Settings2,
  Sliders,
  Sparkles,
  Trash2,
  Wrench,
} from 'lucide-react';
import type { ActiveSlotItem, DomainItem, PreviewConfig, RuntimeVersion, SSHKeyItem } from '../types';
import { DomainFileManager } from './DomainFileManager';
import { DomainHubTabs, type DomainHubCounts, type DomainHubTabId } from './DomainHubTabs';
import { PluginSlotList } from './PluginSlot';
import { CreatePreviewSiteModal, DomainPreviewBanner, PreviewSettingsModal } from './PreviewPublishingKit';
import { SiteRouterControl } from './SiteRouterControl';
import { ConfirmModal, FieldLabel, InfoTip, Modal, Select, ToggleSwitch, type SelectOption } from './UI';

interface DomainsViewProps {
  uiSlots: ActiveSlotItem[];
  isAdmin?: boolean;
  onToast: (msg: string) => void;
  onOpenRuntimes?: () => void;
  routeSub?: string;
  routeTab?: string;
  onRouteChange?: (sub?: string, tab?: string) => void;
}

const ALL_PHP_EXTS = ['opcache', 'mbstring', 'zip', 'gd', 'imagick', 'intl', 'pdo_mysql', 'pdo_pgsql', 'redis', 'curl'];

export function DomainsView({
  uiSlots,
  isAdmin = false,
  onToast,
  onOpenRuntimes,
  routeSub,
  routeTab,
  onRouteChange,
}: DomainsViewProps) {
  const { t } = useTranslation();
  const [domains, setDomains] = useState<DomainItem[]>([]);
  const [runtimes, setRuntimes] = useState<RuntimeVersion[]>([]);
  const [selected, setSelected] = useState<DomainItem | null>(null);
  const normalizeHubTab = (raw?: string): DomainHubTabId => {
    switch (raw) {
      case 'overview':
      case 'subdomains':
      case 'files':
      case 'web':
      case 'dns':
      case 'databases':
      case 'mail':
      case 'apps':
      case 'backups':
        return raw;
      case 'ssh':
        return 'files';
      case 'deploy':
        return 'apps';
      case 'services':
        return 'mail';
      case 'settings':
        return 'web';
      case 'plugins':
        return 'backups';
      default:
        return 'overview';
    }
  };
  const [hubTab, setHubTab] = useState<DomainHubTabId>(() => normalizeHubTab(routeTab));
  const [domainQuery, setDomainQuery] = useState('');
  const [listFilter, setListFilter] = useState<'all' | 'primary' | 'sub' | 'php' | 'proxy' | 'maint'>('all');
  const [groupedView, setGroupedView] = useState(true);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [bulkPhpVer, setBulkPhpVer] = useState('8.3');
  const [bulkBusy, setBulkBusy] = useState(false);

  const [hubCounts, setHubCounts] = useState<DomainHubCounts>({
    subdomains: 0, dns: 0, mail: 0, databases: 0, tunnels: 0, backups: 0, sftp: 0, wp: 0, git: 0, redirects: 0, crons: 0,
  });
  const [filesCount, setFilesCount] = useState(0);
  const [diskInfo, setDiskInfo] = useState<{ size_mb: number; file_count: number } | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [previewCreateOpen, setPreviewCreateOpen] = useState(false);
  const [previewSettingsOpen, setPreviewSettingsOpen] = useState(false);
  const [previewConfig, setPreviewConfig] = useState<PreviewConfig | null>(null);
  const [confirmDelDom, setConfirmDelDom] = useState<DomainItem | null>(null);

  // Clone to Subdomain modal
  const [cloneOpen, setCloneOpen] = useState(false);
  const [clonePrefix, setClonePrefix] = useState('staging');
  const [cloneCopyFiles, setCloneCopyFiles] = useState(true);
  const [cloneAutoPub, setCloneAutoPub] = useState(true);
  const [cloning, setCloning] = useState(false);

  // Create form
  const [newName, setNewName] = useState('');
  const [newBlueprint, setNewBlueprint] = useState<'blank' | 'laravel' | 'coming_soon' | 'static_spa'>('blank');
  const [newRuntime, setNewRuntime] = useState<'static' | 'php' | 'node' | 'python' | 'proxy'>('php');
  const [newVersion, setNewVersion] = useState('8.3');
  const [newProxy, setNewProxy] = useState('http://127.0.0.1:3000');
  const [newAutoSSL, setNewAutoSSL] = useState(true);
  const [newForceHTTPS, setNewForceHTTPS] = useState(true);
  const [cfConnected, setCfConnected] = useState(false);
  const [newAutoCF, setNewAutoCF] = useState(true);
  const [newAutoCFTunnel, setNewAutoCFTunnel] = useState(false);
  const [creating, setCreating] = useState(false);

  // Hub state
  const [caddyfile, setCaddyfile] = useState('');
  const [sshKeys, setSSHKeys] = useState<SSHKeyItem[]>([]);
  const [newDeployPrivate, setNewDeployPrivate] = useState<string | null>(null);

  const loadDomains = useCallback(async () => {
    const res = await fetch('/api/v1/domains');
    if (res.ok) {
      const list = ((await res.json()) as { domains: DomainItem[] }).domains || [];
      setDomains(list);
      if (selected) {
        const fresh = list.find((d) => d.id === selected.id) || null;
        setSelected(fresh);
      }
    }
  }, [selected]);

  const loadRuntimes = useCallback(async () => {
    const res = await fetch('/api/v1/runtimes');
    if (res.ok) {
      const list = ((await res.json()) as { runtimes: RuntimeVersion[] }).runtimes || [];
      setRuntimes(list);
      const defPhp = list.find((r) => r.engine === 'php' && r.status !== 'available' && r.is_default)
        || list.find((r) => r.engine === 'php' && r.status !== 'available');
      if (defPhp) {
        setNewVersion((prev) => prev || defPhp.channel);
      }
    }
  }, []);

  const installedForEngine = (engine: string) =>
    runtimes.filter((r) => r.engine === engine && r.status !== 'available');

  const runtimeEngineOptions: SelectOption[] = [
    { value: 'php', label: 'PHP', description: 'WordPress, Laravel, Symfony' },
    { value: 'static', label: 'Static HTML / SPA', description: 'React, Vue, Hugo, HTML' },
    { value: 'node', label: 'Node.js', description: 'Next.js, Express, Reverse Proxy' },
    { value: 'python', label: 'Python', description: 'Django, FastAPI, Reverse Proxy' },
    { value: 'proxy', label: 'Reverse Proxy', description: 'Custom upstream HTTP/WS' },
  ];

  const versionOptionsFor = (engine: string, currentVal?: string): SelectOption[] => {
    const list = installedForEngine(engine);
    const opts: SelectOption[] = list.map((r) => ({
      value: r.channel,
      label: `${r.engine.toUpperCase()} ${r.channel}`,
      description: `v${r.installed_version}`,
      badge: r.is_default ? t('common.default') : undefined,
      keywords: `${r.engine} ${r.channel} ${r.installed_version}`,
    }));
    if (currentVal && !opts.some((o) => o.value === currentVal)) {
      opts.push({ value: currentVal, label: currentVal });
    }
    return opts;
  };

  const handleEngineChange = (eng: DomainItem['runtime_type']) => {
    setNewRuntime(eng);
    const list = installedForEngine(eng);
    const def = list.find((r) => r.is_default) || list[0];
    setNewVersion(def ? def.channel : '');
  };

  useEffect(() => {
    void loadDomains();
    void loadRuntimes();
    void fetch('/api/v1/cloudflare/status')
      .then((r) => (r.ok ? r.json() : null))
      .then((d: { cloudflare?: { connected?: boolean; auto_dns_sync?: boolean; auto_tunnel?: boolean } } | null) => {
        if (d?.cloudflare?.connected) {
          setCfConnected(true);
          setNewAutoCF(Boolean(d.cloudflare.auto_dns_sync));
          setNewAutoCFTunnel(Boolean(d.cloudflare.auto_tunnel));
        }
      })
      .catch(() => {});
    void fetch('/api/v1/preview/config')
      .then((r) => (r.ok ? r.json() : null))
      .then((d: { config?: PreviewConfig } | null) => {
        if (d?.config) setPreviewConfig(d.config);
      })
      .catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Sync selected domain & tab with browser URL (supports Back/Forward & F5 reload)
  useEffect(() => {
    if (!routeSub) {
      setSelected(null);
    } else if (domains.length > 0) {
      const match = domains.find((d) => d.name.toLowerCase() === routeSub.toLowerCase() || d.id === routeSub) || null;
      setSelected(match);
    }
    setHubTab(normalizeHubTab(routeTab));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [routeSub, routeTab, domains]);

  const openDomain = (d: DomainItem, tab: DomainHubTabId = 'overview') => {
    setSelected(d);
    setHubTab(tab);
    onRouteChange?.(d.name, tab === 'overview' ? undefined : tab);
  };

  const closeDomain = () => {
    setSelected(null);
    onRouteChange?.(undefined, undefined);
  };

  const changeHubTab = (tab: DomainHubTabId) => {
    setHubTab(tab);
    if (selected) {
      onRouteChange?.(selected.name, tab === 'overview' ? undefined : tab);
    }
  };

  const loadCaddyfile = useCallback(async (domainId: string) => {
    const res = await fetch(`/api/v1/domains/${domainId}/caddyfile`);
    if (res.ok) setCaddyfile(((await res.json()) as { caddyfile: string }).caddyfile);
  }, []);

  const loadDiskInfo = useCallback(async (domainId: string) => {
    const res = await fetch(`/api/v1/domains/${domainId}/disk`);
    if (res.ok) {
      const d = (await res.json()) as { size_mb: number; file_count: number };
      setDiskInfo(d);
      setFilesCount(d.file_count || 0);
    }
  }, []);

  const loadSSHKeys = useCallback(async () => {
    const res = await fetch('/api/v1/ssh-keys');
    if (res.ok) setSSHKeys(((await res.json()) as { ssh_keys: SSHKeyItem[] }).ssh_keys || []);
  }, []);

  useEffect(() => {
    if (!selected) return;
    void loadCaddyfile(selected.id);
    void loadDiskInfo(selected.id);
    void loadSSHKeys();
  }, [selected, loadCaddyfile, loadDiskInfo, loadSSHKeys]);

  const handleCreate = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!newName.trim() || creating) return;
    setCreating(true);
    try {
      const res = await fetch('/api/v1/domains', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          name: newName.trim(),
          blueprint: newBlueprint,
          runtime_type: newRuntime,
          runtime_version: newRuntime === 'static' || newRuntime === 'proxy' ? '' : newVersion,
          proxy_target: newProxy,
          ssl_enabled: newAutoSSL,
          force_https: newForceHTTPS,
          auto_cloudflare: cfConnected ? newAutoCF : false,
          auto_cloudflare_tunnel: cfConnected ? newAutoCFTunnel : false,
        }),
      });
      const data = (await res.json()) as { domain?: DomainItem; error?: string };
      if (!res.ok) {
        onToast(data.error || 'Failed');
        return;
      }
      setCreateOpen(false);
      setNewName('');
      setNewBlueprint('blank');
      onToast(t('domains.createdOk'));
      await loadDomains();
      if (data.domain) openDomain(data.domain);
    } finally {
      setCreating(false);
    }
  };

  const runBulkAction = async (action: 'set_php' | 'maintenance_on' | 'maintenance_off' | 'ssl_on' | 'ssl_off', value = '') => {
    if (selectedIds.length === 0 || bulkBusy) return;
    setBulkBusy(true);
    try {
      const res = await fetch('/api/v1/domains/bulk', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ids: selectedIds, action, value }),
      });
      const data = (await res.json()) as { updated?: number; error?: string };
      if (!res.ok) {
        onToast(data.error || 'Toplu işlem başarısız');
        return;
      }
      onToast(`${data.updated ?? 0} domain güncellendi!`);
      setSelectedIds([]);
      await loadDomains();
    } finally {
      setBulkBusy(false);
    }
  };

  const handleClone = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selected || !clonePrefix.trim() || cloning) return;
    setCloning(true);
    try {
      const res = await fetch(`/api/v1/domains/${selected.id}/clone`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          prefix: clonePrefix.trim(),
          copy_files: cloneCopyFiles,
          auto_publish: cloneAutoPub,
        }),
      });
      const data = (await res.json()) as { domain?: DomainItem; copied_files?: number; error?: string };
      if (!res.ok) {
        onToast(data.error || 'Klonlama başarısız');
        return;
      }
      setCloneOpen(false);
      onToast(`${data.domain?.name || 'Alt domain'} oluşturuldu (${data.copied_files ?? 0} dosya kopyalandı)!`);
      await loadDomains();
      if (data.domain) openDomain(data.domain, 'overview');
    } finally {
      setCloning(false);
    }
  };

  const patchDomain = async (patch: Partial<DomainItem>) => {
    if (!selected) return;
    const merged = { ...selected, ...patch };
    const res = await fetch(`/api/v1/domains/${selected.id}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(merged),
    });
    if (res.ok) {
      const data = (await res.json()) as { domain: DomainItem };
      setSelected(data.domain);
      void loadCaddyfile(data.domain.id);
      void loadDomains();
      onToast(t('domains.updatedOk'));
    }
  };

  const deleteDomain = async (d: DomainItem) => {
    const res = await fetch(`/api/v1/domains/${d.id}`, { method: 'DELETE' });
    if (res.ok) {
      setConfirmDelDom(null);
      if (selected?.id === d.id) closeDomain();
      onToast(t('domains.deletedOk'));
      void loadDomains();
    }
  };

  const deleteSSHKey = async (id: string) => {
    const res = await fetch(`/api/v1/ssh-keys/${id}`, { method: 'DELETE' });
    if (res.ok) {
      onToast(t('common.deletedOk'));
      void loadSSHKeys();
    }
  };

  const generateDeployKey = async () => {
    if (!selected) return;
    const res = await fetch(`/api/v1/domains/${selected.id}/deploy-key`, { method: 'POST' });
    if (res.ok) {
      const data = (await res.json()) as { private_pem: string };
      setNewDeployPrivate(data.private_pem);
      void loadSSHKeys();
      onToast(t('domains.deployKeyOk'));
    }
  };

  const copyVal = (_key: string, val: string) => {
    void navigator.clipboard?.writeText(val);
    onToast(t('topbar.copied'));
  };

  // Group primary domains with their subdomains for the Tree List View
  const domainRows = useMemo(() => {
    const q = domainQuery.trim().toLowerCase();
    const matchesFilter = (d: DomainItem) => {
      if (q && !d.name.toLowerCase().includes(q) && !d.runtime_type.toLowerCase().includes(q)) return false;
      if (listFilter === 'primary' && d.type !== 'primary') return false;
      if (listFilter === 'sub' && d.type === 'primary') return false;
      if (listFilter === 'php' && d.runtime_type !== 'php') return false;
      if (listFilter === 'proxy' && !['node', 'python', 'proxy'].includes(d.runtime_type)) return false;
      if (listFilter === 'maint' && !d.maintenance_mode) return false;
      return true;
    };

    const filtered = domains.filter(matchesFilter);
    if (!groupedView || listFilter === 'sub') {
      return filtered.map((d) => ({ domain: d, isChild: false }));
    }

    const byId = new Map(filtered.map((d) => [d.id, d]));
    const childrenByParent = new Map<string, DomainItem[]>();
    const roots: DomainItem[] = [];

    for (const d of filtered) {
      let parentId = d.parent_domain_id && byId.has(d.parent_domain_id) ? d.parent_domain_id : '';
      if (!parentId && d.type !== 'primary') {
        const parentMatch = filtered.find(
          (p) => p.id !== d.id && d.name.toLowerCase().endsWith('.' + p.name.toLowerCase()),
        );
        if (parentMatch) parentId = parentMatch.id;
      }
      if (parentId) {
        const arr = childrenByParent.get(parentId) || [];
        arr.push(d);
        childrenByParent.set(parentId, arr);
      } else {
        roots.push(d);
      }
    }

    const out: Array<{ domain: DomainItem; isChild: boolean }> = [];
    for (const r of roots) {
      out.push({ domain: r, isChild: false });
      for (const ch of childrenByParent.get(r.id) || []) {
        out.push({ domain: ch, isChild: true });
      }
    }
    return out;
  }, [domains, domainQuery, listFilter, groupedView]);

  const domainPluginSlots = uiSlots.filter((s) => s.slot === 'domain.tabs');

  // --- MODERN DOMAIN HUB VIEW ---
  if (selected) {
    const renderWebSlot = () => (
      <section className="grid-hero">
        <div className="card form-stack">
          <h3 className="section-title">{t('domains.runtimeConfig')}</h3>
          <div className="form-grid-2">
            <div className="field">
              <FieldLabel label={t('domains.engineLabel')} tip={t('tips.runtimeEngine')} />
              <Select
                value={selected.runtime_type}
                options={runtimeEngineOptions}
                onChange={(val) => {
                  const nextEng = val as DomainItem['runtime_type'];
                  const inst = installedForEngine(nextEng);
                  const def = inst.find((r) => r.is_default) || inst[0];
                  void patchDomain({
                    runtime_type: nextEng,
                    runtime_version: def ? def.channel : selected.runtime_version,
                  });
                }}
              />
            </div>
            <div className="field">
              <FieldLabel label={t('domains.versionLabel')} tip={t('tips.runtimeVersion')} />
              <Select
                mono
                value={selected.runtime_version}
                disabled={selected.runtime_type === 'static' || selected.runtime_type === 'proxy'}
                options={versionOptionsFor(selected.runtime_type, selected.runtime_version)}
                placeholder={t('domains.noInstalledVersions')}
                onChange={(val) => void patchDomain({ runtime_version: val })}
              />
              {onOpenRuntimes && (
                <button type="button" className="link-btn" onClick={onOpenRuntimes}>
                  {t('domains.manageVersionsLink')}
                </button>
              )}
            </div>
          </div>

          {(selected.runtime_type === 'proxy' || selected.runtime_type === 'node' || selected.runtime_type === 'python') && (
            <label className="field">
              <FieldLabel label={t('domains.proxyTargetLabel')} tip={t('tips.proxyTarget')} />
              <input
                className="input mono"
                defaultValue={selected.proxy_target || 'http://127.0.0.1:3000'}
                onBlur={(e) => {
                  const val = e.target.value.trim();
                  if (val && val !== selected.proxy_target) {
                    void patchDomain({ proxy_target: val });
                  }
                }}
              />
            </label>
          )}

          <label className="field">
            <FieldLabel label={t('hub.customDocroot')} />
            <input
              key={selected.id + ':' + (selected.custom_root_subpath || '')}
              className="input mono"
              placeholder="public"
              defaultValue={selected.custom_root_subpath || ''}
              onBlur={(e) => {
                const val = e.target.value.trim();
                if (val !== (selected.custom_root_subpath || '')) {
                  void patchDomain({ custom_root_subpath: val });
                }
              }}
            />
          </label>

          <div style={{ display: 'flex', gap: 16, flexWrap: 'wrap' }}>
            <label className="check-box">
              <input
                type="checkbox"
                checked={selected.ssl_enabled}
                onChange={(e) => void patchDomain({ ssl_enabled: e.target.checked })}
              />
              <span>{t('domains.autoSSL')}</span>
              <InfoTip text={t('tips.autoSSL')} />
            </label>
            <label className="check-box">
              <input
                type="checkbox"
                checked={selected.force_https}
                onChange={(e) => void patchDomain({ force_https: e.target.checked })}
              />
              <span>{t('domains.forceHTTPS')}</span>
              <InfoTip text={t('tips.forceHTTPS')} />
            </label>
            <label className="check-box">
              <input
                type="checkbox"
                checked={selected.security_headers !== false}
                onChange={(e) => void patchDomain({ security_headers: e.target.checked })}
              />
              <span>{t('hub.securityHeaders')}</span>
            </label>
            <label className="check-box">
              <input
                type="checkbox"
                checked={Boolean(selected.directory_listing)}
                onChange={(e) => void patchDomain({ directory_listing: e.target.checked })}
              />
              <span>{t('hub.dirListing')}</span>
            </label>
          </div>

          {selected.runtime_type === 'php' && (
            <div>
              <div className="field" style={{ marginBottom: 6 }}>
                <span>PHP Extensions (1-click toggle)</span>
              </div>
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 6 }}>
                {ALL_PHP_EXTS.map((ext) => {
                  const on = selected.php_extensions.includes(ext);
                  return (
                    <button
                      key={ext}
                      type="button"
                      className={`btn mono ${on ? 'btn-primary' : ''}`}
                      style={{ padding: '3px 9px', fontSize: 11.5 }}
                      onClick={() => {
                        const next = on
                          ? selected.php_extensions.filter((x) => x !== ext)
                          : [...selected.php_extensions, ext];
                        void patchDomain({ php_extensions: next });
                      }}
                    >
                      {ext}
                    </button>
                  );
                })}
              </div>
            </div>
          )}
        </div>

        <div className="card">
          <div className="section-head">
            <h3 className="section-title">
              <Code2 size={14} style={{ verticalAlign: 'middle', marginRight: 6 }} />
              Caddyfile
            </h3>
            <span className="badge badge-ok mono">CaddyDriver</span>
          </div>
          <pre className="log-box mono" style={{ margin: 0, whiteSpace: 'pre-wrap' }}>
            {caddyfile}
          </pre>
        </div>
      </section>
    );

    const renderFilesSlot = () => (
      <DomainFileManager
        domain={selected}
        onToast={onToast}
        onFilesCountChange={(n) => {
          setFilesCount(n);
          void loadDiskInfo(selected.id);
        }}
      />
    );

    const renderSshSlot = () => (
      <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        <div className="section-head" style={{ marginBottom: 0 }}>
          <h3 className="section-title" style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
            <span>SSH &amp; Git Deploy Keys (ed25519)</span>
            <InfoTip text={t('tips.deployKey')} />
          </h3>
          <button type="button" className="btn btn-primary" onClick={() => void generateDeployKey()}>
            <KeyRound size={13} />
            {t('domains.genDeployKey')}
          </button>
        </div>

        {newDeployPrivate && (
          <div className="secret-banner mono" style={{ flexDirection: 'column', alignItems: 'flex-start' }}>
            <div style={{ display: 'flex', justifyContent: 'space-between', width: '100%' }}>
              <strong>Private Deploy Key (shown once)</strong>
              <button type="button" className="btn" onClick={() => copyVal('pk', newDeployPrivate)}>
                <Copy size={12} /> {t('topbar.copy')}
              </button>
            </div>
            <pre style={{ margin: '6px 0 0', fontSize: 11, whiteSpace: 'pre-wrap' }}>{newDeployPrivate}</pre>
          </div>
        )}

        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Type</th>
                <th>Fingerprint</th>
                <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
              </tr>
            </thead>
            <tbody>
              {sshKeys.map((k) => (
                <tr key={k.id}>
                  <td><strong>{k.name}</strong></td>
                  <td><span className="badge mono">{k.key_type}</span></td>
                  <td className="mono" style={{ fontSize: 11.5 }}>{k.fingerprint}</td>
                  <td style={{ textAlign: 'right' }}>
                    <button type="button" className="btn btn-icon btn-danger-ghost" onClick={() => void deleteSSHKey(k.id)} title={t('common.delete')}>
                      <Trash2 size={12} />
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    );

    return (
      <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        {/* Modern Domain Identity Bar with Instant Domain Switcher + Persistent Status Strip */}
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12, padding: '14px 16px' }}>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
              <button type="button" className="btn" style={{ padding: '5px 9px' }} onClick={closeDomain} title={t('nav.domains')}>
                <ArrowLeft size={13} />
              </button>
              <span className={`dot ${selected.maintenance_mode ? 'dot-warn' : 'dot-ok dot-pulse'}`} />
              {domains.length > 1 ? (
                <Select
                  mono
                  size="sm"
                  width={235}
                  value={selected.id}
                  onChange={(nextId) => {
                    const target = domains.find((d) => d.id === nextId);
                    if (target) openDomain(target, hubTab);
                  }}
                  options={domains.map((d) => ({
                    value: d.id,
                    label: d.name,
                    badge: `${d.runtime_type.toUpperCase()} ${d.runtime_version || ''}`.trim(),
                  }))}
                />
              ) : (
                <h1 style={{ margin: 0, fontSize: 17, fontWeight: 700 }} className="mono">{selected.name}</h1>
              )}
              <a
                href={`https://${selected.name}`}
                target="_blank"
                rel="noreferrer"
                className="badge badge-accent mono"
                style={{ textDecoration: 'none', padding: '4px 9px' }}
              >
                <span>https://{selected.name}</span>
                <ExternalLink size={10} />
              </a>
              <button
                type="button"
                className="badge mono"
                style={{ fontSize: 11, cursor: 'pointer', border: '1px solid var(--border-subtle)', background: 'var(--bg-elevated)' }}
                onClick={() => changeHubTab('web')}
                title="Runtime / PHP ayarlarına git"
              >
                {selected.runtime_type.toUpperCase()} {selected.runtime_version}
              </button>
              {selected.ssl_enabled && (
                <span className="badge badge-ok" style={{ fontSize: 11 }}>
                  <Lock size={10} /> SSL
                </span>
              )}
              {diskInfo && (
                <span className="badge mono tabular" style={{ fontSize: 11 }} title="Site disk kullanımı ve dosya sayısı">
                  <HardDrive size={10} /> {diskInfo.size_mb < 0.1 ? '<0.1' : diskInfo.size_mb.toFixed(1)} MB · {diskInfo.file_count} dosya
                </span>
              )}
            </div>

            <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
              <button
                type="button"
                className="btn"
                onClick={() => {
                  setClonePrefix('staging');
                  setCloneCopyFiles(true);
                  setCloneAutoPub(cfConnected);
                  setCloneOpen(true);
                }}
                title="Bu siteyi dosya ve ayarlarıyla yeni bir alt domaine klonla (Staging)"
              >
                <GitFork size={12} />
                <span>Klonla (Staging)</span>
              </button>
              <button
                type="button"
                className={`btn ${selected.maintenance_mode ? 'btn-primary' : ''}`}
                onClick={() => void patchDomain({ maintenance_mode: !selected.maintenance_mode })}
                title={t('tips.maintenanceMode')}
              >
                <Wrench size={12} />
                {selected.maintenance_mode ? t('hub.maintStatus') : t('hub.liveStatus')}
              </button>
              <button
                type="button"
                className="btn btn-icon btn-danger-ghost"
                onClick={() => setConfirmDelDom(selected)}
                title={t('common.delete')}
              >
                <Trash2 size={12} />
              </button>
            </div>
          </div>

          <div className="tabs" style={{ alignSelf: 'flex-start', flexWrap: 'wrap' }}>
            <button type="button" className={`tab-btn ${hubTab === 'overview' ? 'active' : ''}`} onClick={() => changeHubTab('overview')}>
              {t('hub.tabOverview')}
            </button>
            <button type="button" className={`tab-btn ${hubTab === 'subdomains' ? 'active' : ''}`} onClick={() => changeHubTab('subdomains')}>
              {t('hub.tabSubdomains')} ({hubCounts.subdomains})
            </button>
            <button type="button" className={`tab-btn ${hubTab === 'files' ? 'active' : ''}`} onClick={() => changeHubTab('files')}>
              {t('hub.tabFilesSftp')} ({filesCount})
            </button>
            <button type="button" className={`tab-btn ${hubTab === 'web' ? 'active' : ''}`} onClick={() => changeHubTab('web')}>
              {t('hub.tabWebPhp')}
            </button>
            <button type="button" className={`tab-btn ${hubTab === 'dns' ? 'active' : ''}`} onClick={() => changeHubTab('dns')}>
              {t('hub.tabDns')} ({hubCounts.dns})
            </button>
            <button type="button" className={`tab-btn ${hubTab === 'databases' ? 'active' : ''}`} onClick={() => changeHubTab('databases')}>
              {t('hub.tabDb')} ({hubCounts.databases})
            </button>
            <button type="button" className={`tab-btn ${hubTab === 'mail' ? 'active' : ''}`} onClick={() => changeHubTab('mail')}>
              {t('hub.tabMail')} ({hubCounts.mail})
            </button>
            <button type="button" className={`tab-btn ${hubTab === 'apps' ? 'active' : ''}`} onClick={() => changeHubTab('apps')}>
              {t('hub.tabApps')} ({hubCounts.wp + hubCounts.git})
            </button>
            <button type="button" className={`tab-btn ${hubTab === 'backups' ? 'active' : ''}`} onClick={() => changeHubTab('backups')}>
              {t('hub.tabBackupsCron')} ({hubCounts.backups + hubCounts.crons})
            </button>
          </div>
        </section>

        <DomainPreviewBanner
          domain={selected}
          cfConnected={cfConnected}
          isAdmin={isAdmin}
          onToast={onToast}
          onSwapped={(updated) => {
            setSelected(updated);
            onRouteChange?.(updated.name, hubTab === 'overview' ? undefined : hubTab);
            void loadDomains();
            void loadCaddyfile(updated.id);
          }}
        />

        <DomainHubTabs
          domain={selected}
          tab={hubTab}
          filesCount={filesCount}
          sshCount={sshKeys.length}
          pluginSlotsCount={domainPluginSlots.length}
          renderFilesSlot={renderFilesSlot}
          renderSshSlot={renderSshSlot}
          renderWebSlot={renderWebSlot}
          renderPluginsSlot={() => <PluginSlotList slots={uiSlots} slotName="domain.tabs" />}
          onChangeTab={changeHubTab}
          onPatchDomain={patchDomain}
          onOpenDomain={(sub) => openDomain(sub)}
          onReloadDomains={loadDomains}
          onToast={onToast}
          onCountsChange={setHubCounts}
        />

        {/* Clone to Subdomain (Staging) Modal */}
        <Modal
          open={cloneOpen}
          onClose={() => setCloneOpen(false)}
          title="Siteyi Alt Domaine Klonla (Staging)"
          subtitle={`${selected.name} sitesinin dosyaları ve PHP/Web ayarları yeni alt domaine kopyalanır.`}
          icon={<GitFork size={16} />}
          footer={
            <>
              <button type="button" className="btn" disabled={cloning} onClick={() => setCloneOpen(false)}>{t('common.cancel')}</button>
              <button type="submit" form="clone-domain-form" className="btn btn-primary" disabled={cloning || !clonePrefix.trim()}>
                {cloning ? <Loader2 size={13} className="t-spin" /> : <GitFork size={13} />}
                <span>{cloning ? 'Klonlanıyor...' : 'Klonla ve Oluştur'}</span>
              </button>
            </>
          }
        >
          <form id="clone-domain-form" className="form-stack" onSubmit={handleClone}>
            <label className="field">
              <FieldLabel label="Alt Domain Ön Eki (örn. staging, test2, dev)" />
              <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
                <input
                  autoFocus
                  className="input mono"
                  placeholder="staging"
                  value={clonePrefix}
                  onChange={(e) => setClonePrefix(e.target.value)}
                  required
                />
                <span className="mono" style={{ fontSize: 12, color: 'var(--text-muted)', whiteSpace: 'nowrap' }}>
                  .{selected.name.split('.').slice(-2).join('.')}
                </span>
              </div>
            </label>
            <div style={{ display: 'flex', flexDirection: 'column', gap: 10, padding: '10px 12px', borderRadius: 8, border: '1px solid var(--border-subtle)', background: 'var(--bg-canvas)' }}>
              <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                <FieldLabel label="Tüm site dosyalarını (public_html) kopyala" />
                <ToggleSwitch checked={cloneCopyFiles} onChange={setCloneCopyFiles} />
              </div>
              {cfConnected && (
                <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
                  <FieldLabel label="Cloudflare DNS + Aktif Tünele otomatik bağla" />
                  <ToggleSwitch checked={cloneAutoPub} onChange={setCloneAutoPub} />
                </div>
              )}
            </div>
          </form>
        </Modal>

        <ConfirmModal
          open={Boolean(confirmDelDom)}
          message={confirmDelDom ? t('common.confirmDeleteMsg', { name: confirmDelDom.name }) : ''}
          onCancel={() => setConfirmDelDom(null)}
          onConfirm={() => confirmDelDom && void deleteDomain(confirmDelDom)}
        />
      </div>
    );
  }

  // --- MODERN TREE / GROUPED DOMAINS LIST VIEW ---
  const toggleRowCheck = (id: string) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };
  const allChecked = domainRows.length > 0 && domainRows.every(({ domain }) => selectedIds.includes(domain.id));

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      {isAdmin && <SiteRouterControl isAdmin={true} onToast={onToast} />}

        <div className="section-head page-heading" style={{ marginBottom: 0 }}>
          <div>
            <h2 className="section-title">{t('domains.title')}</h2>
            <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('domains.subtitle')}</div>
          </div>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
            {isAdmin && (
              <button type="button" className="btn" onClick={() => setPreviewSettingsOpen(true)}>
                <Settings2 size={14} />
                Önizleme Ayarları
              </button>
            )}
            <button type="button" className="btn" onClick={() => setPreviewCreateOpen(true)}>
              <Sparkles size={14} />
              Domainsiz Site (Önizleme)
            </button>
            <button type="button" className="btn btn-primary" onClick={() => setCreateOpen(true)}>
              <Plus size={14} />
              {t('domains.newDomain')}
            </button>
          </div>
        </div>

      <section className="card data-list">
        {domains.length > 0 && (
          <div className="list-tools">
            <div className="tabs filter-tabs">
              {[
                { id: 'all', label: `${t('directory.all')} (${domains.length})` },
                { id: 'primary', label: `${t('directory.primary')} (${domains.filter((d) => d.type === 'primary').length})` },
                { id: 'sub', label: `${t('directory.sub')} (${domains.filter((d) => d.type !== 'primary').length})` },
                { id: 'php', label: 'PHP' },
                { id: 'proxy', label: 'Node / Proxy' },
                { id: 'maint', label: t('directory.maintenance') },
              ].map((f) => (
                <button
                  key={f.id} aria-pressed={listFilter === f.id}
                  type="button"
                  className={`tab-btn ${listFilter === f.id ? 'active' : ''}`}
                  onClick={() => setListFilter(f.id as typeof listFilter)}
                >
                  {f.label}
                </button>
              ))}
            </div>

            <div className="view-options">
                <div className="t-input-wrap has-prefix" style={{ width: 210 }}>
                  <span className="t-input-prefix"><Search size={13} /></span>
                  <input
                    className="input input-sm"
                    type="search" aria-label={t('hub.searchDomains')} placeholder={t('hub.searchDomains')}
                    value={domainQuery}
                    onChange={(e) => setDomainQuery(e.target.value)}
                  />
                </div>
                <div className="tabs">
                  <button
                    type="button"
                    className={`tab-btn ${groupedView ? 'active' : ''}`}
                    onClick={() => setGroupedView(true)}
                    title="Ana domainlerin altında alt domainleri grupla"
                  >
                    <Layers size={12} /> {t('directory.grouped')}
                  </button>
                  <button
                    type="button"
                    className={`tab-btn ${!groupedView ? 'active' : ''}`}
                    onClick={() => setGroupedView(false)}
                    title="Düz liste görünümü"
                  >
                    <List size={12} /> {t('directory.flat')}
                  </button>
                </div>
            </div>
            {selectedIds.length > 0 && (
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 6,
                  flexWrap: 'wrap',
                  padding: '5px 10px',
                  borderRadius: 8,
                  border: '1px solid var(--border-accent)',
                  background: 'var(--bg-canvas)',
                }}
              >
                <span className="badge badge-accent mono">{selectedIds.length} seçili</span>
                <Select
                  mono
                  size="sm"
                  width={110}
                  value={bulkPhpVer}
                  onChange={setBulkPhpVer}
                  options={versionOptionsFor('php', bulkPhpVer)}
                />
                <button
                  type="button"
                  className="btn"
                  disabled={bulkBusy}
                  onClick={() => void runBulkAction('set_php', bulkPhpVer)}
                >
                  PHP Uygula
                </button>
                <button type="button" className="btn" disabled={bulkBusy} onClick={() => void runBulkAction('maintenance_on')}>
                  Bakım Aç
                </button>
                <button type="button" className="btn" disabled={bulkBusy} onClick={() => void runBulkAction('maintenance_off')}>
                  Canlıya Al
                </button>
                <button type="button" className="btn" disabled={bulkBusy} onClick={() => void runBulkAction('ssl_on')}>
                  SSL Aç
                </button>
              </div>
            )}
          </div>
        )}

        {domains.length === 0 ? (
          <div className="card" style={{ background: 'var(--bg-elevated)', textAlign: 'center', padding: 28 }}>
            <Globe size={22} color="var(--text-muted)" />
            <div style={{ marginTop: 8, fontWeight: 500 }}>{t('domains.empty')}</div>
            <button type="button" className="btn btn-primary" style={{ marginTop: 12 }} onClick={() => setCreateOpen(true)}>
              <Plus size={14} /> {t('domains.newDomain')}
            </button>
          </div>
        ) : (
          !domainRows.length ? <div className="list-empty">{t('common.emptyList')}
            <button type="button" className="btn" onClick={() => { setDomainQuery(''); setListFilter('all'); }}>{t('common.resetList')}</button>
          </div> : <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th style={{ width: 32 }}>
                    <input
                      type="checkbox"
                      aria-label={t('common.selectRows')} checked={allChecked}
                      onChange={() => setSelectedIds(allChecked ? [] : domainRows.map((r) => r.domain.id))}
                    />
                  </th>
                  <th>Domain</th>
                  <th>Runtime</th>
                  <th>{t('services.status')}</th>
                  <th style={{ textAlign: 'right' }}>{t('directory.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {domainRows.map(({ domain: d, isChild }) => {
                  const checked = selectedIds.includes(d.id);
                  return (
                    <tr
                      key={d.id}
                      style={{
                        cursor: 'pointer',
                        background: checked ? 'var(--accent-soft)' : undefined,
                      }}
                      onClick={() => openDomain(d)}
                    >
                      <td onClick={(e) => e.stopPropagation()}>
                        <input type="checkbox" aria-label={d.name} checked={checked} onChange={() => toggleRowCheck(d.id)} />
                      </td>
                      <td>
                        <div style={{ display: 'flex', alignItems: 'center', gap: 8, paddingLeft: isChild ? 20 : 0 }}>
                          {isChild && <CornerDownRight size={13} color="var(--text-muted)" style={{ flexShrink: 0 }} />}
                          <div style={{ display: 'flex', flexDirection: 'column', gap: 2, minWidth: 0 }}>
                            <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                              <Globe size={16} color="var(--text-muted)" /><span className={`dot ${d.maintenance_mode ? 'dot-warn' : 'dot-ok'}`} />
                              <strong className="mono">{d.name}</strong>
                              {d.is_preview && (
                                <span className="badge badge-accent" style={{ fontSize: 10 }}>
                                  <Sparkles size={10} /> Önizleme
                                </span>
                              )}
                              {d.type !== 'primary' && (
                                <span className="badge mono" style={{ fontSize: 10 }}>
                                  {d.type === 'alias' ? 'alias' : 'alt domain'}
                                </span>
                              )}
                              {d.custom_root_subpath && (
                                <span className="badge mono" style={{ fontSize: 10 }}>/{d.custom_root_subpath}</span>
                              )}
                            </div>
                            <span className="mono root-path" title={d.document_root}>
                              {d.document_root}
                            </span>
                          </div>
                        </div>
                      </td>
                      <td>
                        <span className="badge badge-accent mono">{d.runtime_type.toUpperCase()} {d.runtime_version}</span>
                      </td>
                      <td>
                        <div style={{ display: 'flex', gap: 5, flexWrap: 'wrap' }}>
                          <span className={`badge ${d.ssl_enabled ? 'badge-ok' : ''}`}>
                            {d.ssl_enabled ? 'HTTPS' : 'HTTP'}
                          </span>
                          {d.maintenance_mode && <span className="badge badge-spark">{t('hub.maintStatus')}</span>}
                          {d.blocked_ips_csv && <span className="badge mono" style={{ fontSize: 10 }}>IP Engel</span>}
                        </div>
                      </td>
                      <td style={{ textAlign: 'right' }} onClick={(e) => e.stopPropagation()}>
                        <div style={{ display: 'inline-flex', gap: 4, flexWrap: 'wrap', justifyContent: 'flex-end' }}>
                          <button type="button" className="btn btn-icon" title={t('directory.files')} onClick={() => openDomain(d, 'files')}>
                            <FolderOpen size={12} />
                          </button>
                          <button type="button" className="btn manage-link" onClick={() => openDomain(d)}>
                            {t('domains.openHub')}
                          </button>
                          <RowActions name={d.name}>
                            <button type="button" className="btn btn-icon" onClick={() => openDomain(d, 'dns')}>
                              <Network size={15} />{t('common.dnsAction')}
                            </button>
                            <button type="button" className="btn btn-icon" onClick={() => openDomain(d, 'web')}>
                              <Sliders size={15} />{t('common.webAction')}
                            </button>
                            <button type="button" className="btn btn-icon" onClick={() => openDomain(d, 'backups')}>
                              <Archive size={15} />{t('common.backupAction')}
                            </button>
                            <a
                              href={`https://${d.name}`}
                              target="_blank"
                              rel="noreferrer"
                              className="btn btn-icon"
                              style={{ textDecoration: 'none' }}
                              title={`https://${d.name}`}
                            >
                              <ExternalLink size={15} />{t('common.visitSite')}
                            </a>
                            <button
                              type="button"
                              className="btn btn-icon btn-danger-ghost"
                              title={t('common.delete')}
                              onClick={() => setConfirmDelDom(d)}
                            >
                              <Trash2 size={15} />{t('common.delete')}
                            </button>
                          </RowActions>
                        </div>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}

      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title={t('domains.newDomain')}
        subtitle={t('domains.modalSubtitle')}
        icon={<Globe size={16} />}
        size="md"
        footer={
          <>
            <button type="button" className="btn" disabled={creating} onClick={() => setCreateOpen(false)}>
              {t('common.cancel')}
            </button>
            <button
              type="button"
              className="btn btn-primary"
              disabled={!newName.trim() || creating}
              onClick={() => void handleCreate()}
            >
              {creating ? <Loader2 size={13} className="t-spin" /> : <Plus size={13} />}
              {creating
                ? cfConnected && (newAutoCF || newAutoCFTunnel)
                  ? t('common.cfWorking')
                  : t('common.creating')
                : t('domains.newDomain')}
            </button>
          </>
        }
      >
        <form id="create-domain-form" className="form-stack" onSubmit={handleCreate}>
          <label className="field">
            <FieldLabel label={t('domains.domainName')} tip={t('tips.domainName')} />
            <input
              className="input mono"
              placeholder="example.com"
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
              autoFocus
              required
            />
          </label>

          <div className="field">
            <FieldLabel label="Başlangıç Şablonu (Blueprint)" />
            <Select
              value={newBlueprint}
              onChange={(v) => {
                const bp = v as typeof newBlueprint;
                setNewBlueprint(bp);
                if (bp === 'laravel') handleEngineChange('php');
                if (bp === 'static_spa') handleEngineChange('static');
              }}
              options={[
                { value: 'blank', label: 'Boş Site (Varsayılan)', description: 'Temiz public_html başlangıcı' },
                { value: 'laravel', label: 'Laravel / Modern PHP', description: 'public/ alt dizini otomatik ayarlanır' },
                { value: 'coming_soon', label: 'Yakında Yayında Sayfası', description: 'Hazır karanlık tema bekleme sayfası' },
                { value: 'static_spa', label: 'Statik SPA (React / Vue)', description: 'Static motor + SPA fallback hazır' },
              ]}
            />
          </div>

          <div className="form-grid-2">
            <div className="field">
              <FieldLabel label={t('domains.engineLabel')} tip={t('tips.runtimeEngine')} />
              <Select
                value={newRuntime}
                options={runtimeEngineOptions}
                onChange={(val) => handleEngineChange(val as DomainItem['runtime_type'])}
              />
            </div>

            {(newRuntime === 'php' || newRuntime === 'node' || newRuntime === 'python') && (
              <div className="field">
                <FieldLabel label={t('domains.versionLabel')} tip={t('tips.runtimeVersion')} />
                <Select
                  mono
                  value={newVersion}
                  options={versionOptionsFor(newRuntime)}
                  placeholder={t('domains.noInstalledVersions')}
                  onChange={setNewVersion}
                />
                {onOpenRuntimes && (
                  <div className="field-hint">
                    <button
                      type="button"
                      className="link-btn"
                      onClick={() => {
                        setCreateOpen(false);
                        onOpenRuntimes();
                      }}
                    >
                      {t('domains.manageVersionsLink')}
                    </button>
                  </div>
                )}
              </div>
            )}
          </div>

          {(newRuntime === 'node' || newRuntime === 'python' || newRuntime === 'proxy') && (
            <label className="field">
              <FieldLabel label={t('domains.proxyTargetLabel')} tip={t('tips.proxyTarget')} />
              <input
                className="input mono"
                placeholder="http://127.0.0.1:3000"
                value={newProxy}
                onChange={(e) => setNewProxy(e.target.value)}
              />
            </label>
          )}

          <div
            style={{
              display: 'flex',
              flexDirection: 'column',
              gap: 10,
              padding: '10px 12px',
              borderRadius: 8,
              border: '1px solid var(--border-subtle)',
              background: 'var(--bg-canvas)',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
              <FieldLabel label={t('domains.autoSSL')} tip={t('tips.autoSSL')} />
              <ToggleSwitch checked={newAutoSSL} onChange={setNewAutoSSL} ariaLabel="Auto SSL" />
            </div>
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
              <FieldLabel label={t('domains.forceHTTPS')} tip={t('tips.forceHTTPS')} />
              <ToggleSwitch checked={newForceHTTPS} onChange={setNewForceHTTPS} ariaLabel="Force HTTPS" />
            </div>
            {cfConnected && (
              <>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
                  <FieldLabel label={t('cf.autoCloudflareDomain')} tip={t('cf.tip')} />
                  <ToggleSwitch checked={newAutoCF} onChange={setNewAutoCF} ariaLabel="Auto Cloudflare Sync" />
                </div>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 10 }}>
                  <FieldLabel label={t('cf.autoTunnelDomain')} tip={t('tips.tunnel')} />
                  <ToggleSwitch checked={newAutoCFTunnel} onChange={setNewAutoCFTunnel} ariaLabel="Auto Cloudflare Tunnel" />
                </div>
              </>
            )}
          </div>
        </form>
      </Modal>
      <CreatePreviewSiteModal
        open={previewCreateOpen}
        onClose={() => setPreviewCreateOpen(false)}
        previewConfig={previewConfig}
        onToast={onToast}
        onCreated={(dom, demoUrl) => {
          onToast(demoUrl ? `Önizleme sitesi hazır: ${demoUrl}` : `Önizleme sitesi oluşturuldu: ${dom.name}`);
          void loadDomains();
          openDomain(dom);
        }}
      />
      <PreviewSettingsModal
        open={previewSettingsOpen}
        onClose={() => setPreviewSettingsOpen(false)}
        onToast={onToast}
        onSaved={(cfg) => setPreviewConfig(cfg)}
      />
      <ConfirmModal
        open={Boolean(confirmDelDom)}
        message={confirmDelDom ? t('common.confirmDeleteMsg', { name: confirmDelDom.name }) : ''}
        onCancel={() => setConfirmDelDom(null)}
        onConfirm={() => confirmDelDom && void deleteDomain(confirmDelDom)}
      />
      </section>
    </div>
  );
}
