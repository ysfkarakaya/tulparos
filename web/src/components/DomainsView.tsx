import { lazy, Suspense, useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive,
  ArrowLeft,
  Check,
  Code2,
  Copy,
  ExternalLink,
  FilePlus,
  FileText,
  Folder,
  FolderPlus,
  Globe,
  KeyRound,
  Loader2,
  Lock,
  Plus,
  Save,
  Search,
  Trash2,
  Wrench,
} from 'lucide-react';
import type { ActiveSlotItem, DomainItem, FileEntry, RuntimeVersion, SSHKeyItem } from '../types';
import { DomainHubTabs, type DomainHubCounts, type DomainHubTabId } from './DomainHubTabs';
import { PluginSlotList } from './PluginSlot';
import { SiteRouterControl } from './SiteRouterControl';
import { ConfirmModal, FieldLabel, InfoTip, Modal, Select, ToggleSwitch, type SelectOption } from './UI';

const CodeEditor = lazy(() => import('./CodeEditor'));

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
  const [hubCounts, setHubCounts] = useState<DomainHubCounts>({
    subdomains: 0, dns: 0, mail: 0, databases: 0, tunnels: 0, backups: 0, sftp: 0, wp: 0, git: 0, redirects: 0, crons: 0,
  });
  const [createOpen, setCreateOpen] = useState(false);
  const [confirmDelDom, setConfirmDelDom] = useState<DomainItem | null>(null);

  // Create form
  const [newName, setNewName] = useState('');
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
  const [curPath, setCurPath] = useState('');
  const [files, setFiles] = useState<FileEntry[]>([]);
  const [editingFile, setEditingFile] = useState<{ path: string; content: string } | null>(null);
  const [sshKeys, setSSHKeys] = useState<SSHKeyItem[]>([]);
  const [newDeployPrivate, setNewDeployPrivate] = useState<string | null>(null);
  const [copied, setCopied] = useState<string | null>(null);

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

  const loadFiles = useCallback(async (domainId: string, relPath: string) => {
    const res = await fetch(`/api/v1/domains/${domainId}/files?path=${encodeURIComponent(relPath)}`);
    if (res.ok) {
      const data = (await res.json()) as { entries: FileEntry[] };
      setFiles(data.entries || []);
      setCurPath(relPath);
    }
  }, []);

  const loadSSHKeys = useCallback(async () => {
    const res = await fetch('/api/v1/ssh-keys');
    if (res.ok) setSSHKeys(((await res.json()) as { ssh_keys: SSHKeyItem[] }).ssh_keys || []);
  }, []);

  useEffect(() => {
    if (!selected) return;
    void loadCaddyfile(selected.id);
    void loadFiles(selected.id, '');
    void loadSSHKeys();
  }, [selected, loadCaddyfile, loadFiles, loadSSHKeys]);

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
      onToast(t('domains.createdOk'));
      await loadDomains();
      if (data.domain) openDomain(data.domain);
    } finally {
      setCreating(false);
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

  const openEditor = async (entry: FileEntry) => {
    if (!selected) return;
    if (entry.is_dir) {
      void loadFiles(selected.id, entry.path);
      return;
    }
    const res = await fetch(`/api/v1/domains/${selected.id}/files/content?path=${encodeURIComponent(entry.path)}`);
    if (res.ok) {
      const data = (await res.json()) as { path: string; content: string };
      setEditingFile(data);
    } else {
      const err = (await res.json()) as { error?: string };
      onToast(err.error || 'Cannot read file');
    }
  };

  const saveEditor = async () => {
    if (!selected || !editingFile) return;
    const res = await fetch(`/api/v1/domains/${selected.id}/files/content`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(editingFile),
    });
    if (res.ok) {
      onToast(t('domains.fileSaved'));
      setEditingFile(null);
      void loadFiles(selected.id, curPath);
    }
  };

  const createNewFile = async () => {
    if (!selected) return;
    const fname = window.prompt(t('domains.newFilePrompt'), 'test.php');
    if (!fname) return;
    const target = curPath ? `${curPath}/${fname}` : fname;
    await fetch(`/api/v1/domains/${selected.id}/files/content`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path: target, content: '' }),
    });
    void loadFiles(selected.id, curPath);
  };

  const createNewFolder = async () => {
    if (!selected) return;
    const dname = window.prompt(t('domains.newFolderPrompt'), 'assets');
    if (!dname) return;
    const target = curPath ? `${curPath}/${dname}` : dname;
    await fetch(`/api/v1/domains/${selected.id}/files/mkdir`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ path: target }),
    });
    void loadFiles(selected.id, curPath);
  };

  const zipEntry = async (entry: FileEntry) => {
    if (!selected) return;
    const res = await fetch(`/api/v1/domains/${selected.id}/files/zip`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ source: entry.path }),
    });
    if (res.ok) {
      onToast('ZIP created');
      void loadFiles(selected.id, curPath);
    }
  };

  const deleteEntry = async (entry: FileEntry) => {
    if (!selected) return;
    const res = await fetch(`/api/v1/domains/${selected.id}/files?path=${encodeURIComponent(entry.path)}`, { method: 'DELETE' });
    if (res.ok) void loadFiles(selected.id, curPath);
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

  const copyVal = (key: string, val: string) => {
    void navigator.clipboard?.writeText(val);
    setCopied(key);
    onToast(t('topbar.copied'));
    window.setTimeout(() => setCopied(null), 1500);
  };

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
      <section className="card">
        <div className="section-head">
          <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
            <span className="mono" style={{ fontSize: 12.5, fontWeight: 600 }}>/{curPath}</span>
            <button type="button" className="copy-chip mono" onClick={() => copyVal('root', selected.document_root)}>
              <span>{selected.document_root}</span>
              {copied === 'root' ? <Check size={11} color="var(--status-ok)" /> : <Copy size={11} />}
            </button>
          </div>
          <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
            {curPath && (
              <button
                type="button"
                className="btn"
                onClick={() => {
                  const parent = curPath.includes('/') ? curPath.slice(0, curPath.lastIndexOf('/')) : '';
                  void loadFiles(selected.id, parent);
                }}
              >
                ..
              </button>
            )}
            <button type="button" className="btn" onClick={() => void createNewFile()}>
              <FilePlus size={13} /> {t('domains.newFile')}
            </button>
            <button type="button" className="btn" onClick={() => void createNewFolder()}>
              <FolderPlus size={13} /> {t('domains.newFolder')}
            </button>
          </div>
        </div>

        <div className="table-wrap">
          <table className="table">
            <thead>
              <tr>
                <th>Name</th>
                <th>Size</th>
                <th>Modified</th>
                <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
              </tr>
            </thead>
            <tbody>
              {files.map((f) => (
                <tr key={f.path}>
                  <td>
                    <button
                      type="button"
                      className="nav-item"
                      style={{ padding: '2px 4px', color: 'var(--text-primary)' }}
                      onClick={() => void openEditor(f)}
                    >
                      <span className="nav-item-left">
                        {f.is_dir ? <Folder size={14} color="#f59e0b" /> : <FileText size={14} color="#38bdf8" />}
                        <span className="mono">{f.name}</span>
                      </span>
                    </button>
                  </td>
                  <td className="mono tabular">{f.is_dir ? '—' : `${f.size} B`}</td>
                  <td className="mono tabular">{f.mod_time.replace('T', ' ').replace('Z', '')}</td>
                  <td style={{ textAlign: 'right' }}>
                    <div style={{ display: 'inline-flex', gap: 5 }}>
                      <button type="button" className="btn" onClick={() => void zipEntry(f)} title="Zip">
                        <Archive size={12} />
                      </button>
                      <button type="button" className="btn btn-icon btn-danger-ghost" onClick={() => void deleteEntry(f)} title="Delete">
                        <Trash2 size={12} />
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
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
        {/* Compact Modern Identity & 6-Tab Bar */}
        <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12, padding: '14px 16px' }}>
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10 }}>
            <div style={{ display: 'flex', alignItems: 'center', gap: 10, flexWrap: 'wrap' }}>
              <button type="button" className="btn" style={{ padding: '5px 9px' }} onClick={closeDomain} title={t('nav.domains')}>
                <ArrowLeft size={13} />
              </button>
              <span className={`dot ${selected.maintenance_mode ? 'dot-warn' : 'dot-ok dot-pulse'}`} />
              <h1 style={{ margin: 0, fontSize: 17, fontWeight: 700 }} className="mono">{selected.name}</h1>
              <a
                href={`https://${selected.name}`}
                target="_blank"
                rel="noreferrer"
                className="badge badge-accent mono"
                style={{ textDecoration: 'none', padding: '3px 9px' }}
              >
                <span>https://{selected.name}</span>
                <ExternalLink size={10} />
              </a>
              <span className="badge mono" style={{ fontSize: 11 }}>
                {selected.runtime_type.toUpperCase()} {selected.runtime_version}
              </span>
              {selected.ssl_enabled && (
                <span className="badge badge-ok" style={{ fontSize: 11 }}>
                  <Lock size={10} /> SSL
                </span>
              )}
            </div>

            <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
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
              {t('hub.tabFilesSftp')} ({files.length})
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

        <DomainHubTabs
          domain={selected}
          tab={hubTab}
          filesCount={files.length}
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
        {/* Code Editor Modal */}
        <Modal
          open={Boolean(editingFile)}
          onClose={() => setEditingFile(null)}
          title={<span className="mono">{editingFile?.path}</span>}
          subtitle={t('domains.editFileSub')}
          icon={<Code2 size={16} />}
          size="lg"
          footer={
            <>
              <button type="button" className="btn" onClick={() => setEditingFile(null)}>
                {t('common.cancel')}
              </button>
              <button type="button" className="btn btn-primary" onClick={() => void saveEditor()}>
                <Save size={13} /> {t('packages.save')}
              </button>
            </>
          }
        >
          {editingFile && (
            <Suspense fallback={<div className="mono" style={{ padding: 16, color: 'var(--text-muted)' }}>CodeMirror 6 loading...</div>}>
              <CodeEditor
                path={editingFile.path}
                value={editingFile.content}
                onChange={(next) => setEditingFile({ ...editingFile, content: next })}
                onSave={() => void saveEditor()}
              />
            </Suspense>
          )}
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

  // --- DOMAINS LIST VIEW ---
  const filteredDomains = domains.filter((d) =>
    !domainQuery.trim() || d.name.toLowerCase().includes(domainQuery.trim().toLowerCase()),
  );

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
      {isAdmin && <SiteRouterControl isAdmin={true} onToast={onToast} />}

      <section className="card">
        <div className="section-head">
          <div>
            <h2 className="section-title">{t('domains.title')}</h2>
            <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('domains.subtitle')}</div>
          </div>
          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', alignItems: 'center' }}>
            {domains.length > 0 && (
              <div className="t-input-wrap has-prefix" style={{ width: 200 }}>
                <span className="t-input-prefix"><Search size={13} /></span>
                <input
                  className="input input-sm"
                  placeholder={t('hub.searchDomains')}
                  value={domainQuery}
                  onChange={(e) => setDomainQuery(e.target.value)}
                />
              </div>
            )}
            <button type="button" className="btn btn-primary" onClick={() => setCreateOpen(true)}>
              <Plus size={14} />
              {t('domains.newDomain')}
            </button>
          </div>
        </div>

        {domains.length === 0 ? (
          <div className="card" style={{ background: 'var(--bg-elevated)', textAlign: 'center', padding: 28 }}>
            <Globe size={22} color="var(--text-muted)" />
            <div style={{ marginTop: 8, fontWeight: 500 }}>{t('domains.empty')}</div>
            <button type="button" className="btn btn-primary" style={{ marginTop: 12 }} onClick={() => setCreateOpen(true)}>
              <Plus size={14} /> {t('domains.newDomain')}
            </button>
          </div>
        ) : (
          <div className="table-wrap">
            <table className="table">
              <thead>
                <tr>
                  <th>Domain</th>
                  <th>Runtime</th>
                  <th>SSL / Durum</th>
                  <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
                </tr>
              </thead>
              <tbody>
                {filteredDomains.map((d) => (
                  <tr key={d.id} style={{ cursor: 'pointer' }} onClick={() => openDomain(d)}>
                    <td>
                      <div style={{ display: 'flex', flexDirection: 'column', gap: 2 }}>
                        <strong className="mono">{d.name}</strong>
                        <span className="mono" style={{ fontSize: 11, color: 'var(--text-muted)' }}>{d.document_root}</span>
                      </div>
                    </td>
                    <td><span className="badge badge-accent mono">{d.runtime_type.toUpperCase()} {d.runtime_version}</span></td>
                    <td>
                      <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
                        <span className={`badge ${d.ssl_enabled ? 'badge-ok' : ''}`}>
                          {d.ssl_enabled ? 'HTTPS' : 'HTTP'}
                        </span>
                        {d.maintenance_mode && <span className="badge badge-spark">{t('hub.maintStatus')}</span>}
                      </div>
                    </td>
                    <td style={{ textAlign: 'right' }} onClick={(e) => e.stopPropagation()}>
                      <div style={{ display: 'inline-flex', gap: 6 }}>
                        <a
                          href={`https://${d.name}`}
                          target="_blank"
                          rel="noreferrer"
                          className="btn"
                          style={{ textDecoration: 'none' }}
                          title={`https://${d.name}`}
                        >
                          <ExternalLink size={12} />
                        </a>
                        <button type="button" className="btn btn-primary" onClick={() => openDomain(d)}>
                          {t('domains.openHub')}
                        </button>
                        <button
                          type="button"
                          className="btn btn-icon btn-danger-ghost"
                          title={t('common.delete')}
                          onClick={() => setConfirmDelDom(d)}
                        >
                          <Trash2 size={12} />
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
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
