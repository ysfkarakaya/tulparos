import { useCallback, useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive,
  ArrowLeft,
  Check,
  Code2,
  Copy,
  FilePlus,
  FileText,
  Folder,
  FolderPlus,
  Globe,
  KeyRound,
  Lock,
  Plus,
  Save,
  Trash2,
  Wrench,
  X,
} from 'lucide-react';
import type { ActiveSlotItem, DomainItem, FileEntry, SSHKeyItem } from '../types';
import { PluginSlotList } from './PluginSlot';

interface DomainsViewProps {
  uiSlots: ActiveSlotItem[];
  onToast: (msg: string) => void;
}

const ALL_PHP_EXTS = ['opcache', 'mbstring', 'zip', 'gd', 'imagick', 'intl', 'pdo_mysql', 'pdo_pgsql', 'redis', 'curl'];

export function DomainsView({ uiSlots, onToast }: DomainsViewProps) {
  const { t } = useTranslation();
  const [domains, setDomains] = useState<DomainItem[]>([]);
  const [selected, setSelected] = useState<DomainItem | null>(null);
  const [hubTab, setHubTab] = useState<'web' | 'files' | 'ssh' | 'plugins'>('web');
  const [createOpen, setCreateOpen] = useState(false);

  // Create form
  const [newName, setNewName] = useState('');
  const [newRuntime, setNewRuntime] = useState<'static' | 'php' | 'node' | 'python' | 'proxy'>('php');
  const [newVersion, setNewVersion] = useState('8.3');
  const [newProxy, setNewProxy] = useState('127.0.0.1:3000');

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

  useEffect(() => {
    void loadDomains();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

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

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    const res = await fetch('/api/v1/domains', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        name: newName,
        runtime_type: newRuntime,
        runtime_version: newVersion,
        proxy_target: newProxy,
        ssl_enabled: true,
        force_https: true,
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
    if (data.domain) setSelected(data.domain);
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
      setSelected(null);
      onToast(t('domains.deletedOk'));
      void loadDomains();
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

  // --- DOMAIN HUB VIEW (design-system.md §6.2) ---
  if (selected) {
    return (
      <div style={{ display: 'flex', flexDirection: 'column', gap: 14 }}>
        <section className="hero-strip">
          <div className="hero-top">
            <div className="hero-identity">
              <button type="button" className="btn" onClick={() => setSelected(null)}>
                <ArrowLeft size={13} />
                {t('nav.domains')}
              </button>
              <span className={`dot ${selected.maintenance_mode ? 'dot-warn' : 'dot-ok dot-pulse'}`} />
              <h1 className="hero-host mono">{selected.name}</h1>
              <span className="badge badge-accent mono">{selected.runtime_type} {selected.runtime_version}</span>
              {selected.ssl_enabled && (
                <span className="badge badge-ok">
                  <Lock size={11} /> SSL
                </span>
              )}
            </div>

            <div className="hero-meta-row">
              <button type="button" className="copy-chip mono" onClick={() => copyVal('root', selected.document_root)}>
                <span>{selected.document_root}</span>
                {copied === 'root' ? <Check size={12} color="var(--status-ok)" /> : <Copy size={12} />}
              </button>
              <button
                type="button"
                className={`btn ${selected.maintenance_mode ? 'btn-primary' : ''}`}
                onClick={() => void patchDomain({ maintenance_mode: !selected.maintenance_mode })}
              >
                <Wrench size={12} />
                {t('domains.maintenance')}
              </button>
              <button type="button" className="btn" onClick={() => void deleteDomain(selected)}>
                <Trash2 size={12} />
              </button>
            </div>
          </div>

          <div className="tabs" style={{ alignSelf: 'flex-start', flexWrap: 'wrap' }}>
            <button type="button" className={`tab-btn ${hubTab === 'web' ? 'active' : ''}`} onClick={() => setHubTab('web')}>
              {t('domains.tabWeb')}
            </button>
            <button type="button" className={`tab-btn ${hubTab === 'files' ? 'active' : ''}`} onClick={() => setHubTab('files')}>
              {t('domains.tabFiles')} ({files.length})
            </button>
            <button type="button" className={`tab-btn ${hubTab === 'ssh' ? 'active' : ''}`} onClick={() => setHubTab('ssh')}>
              {t('domains.tabSSH')} ({sshKeys.length})
            </button>
            {domainPluginSlots.length > 0 && (
              <button type="button" className={`tab-btn ${hubTab === 'plugins' ? 'active' : ''}`} onClick={() => setHubTab('plugins')}>
                {t('nav.plugins')} ({domainPluginSlots.length})
              </button>
            )}
          </div>
        </section>

        {hubTab === 'web' && (
          <section className="grid-hero">
            <div className="card form-stack">
              <h3 className="section-title">{t('domains.runtimeConfig')}</h3>
              <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 10 }}>
                <label className="field">
                  <span>Runtime</span>
                  <select
                    className="input"
                    value={selected.runtime_type}
                    onChange={(e) => void patchDomain({ runtime_type: e.target.value as DomainItem['runtime_type'] })}
                  >
                    <option value="php">PHP</option>
                    <option value="static">Static HTML / SPA</option>
                    <option value="node">Node.js (Reverse Proxy)</option>
                    <option value="python">Python (Reverse Proxy)</option>
                    <option value="proxy">Custom Reverse Proxy</option>
                  </select>
                </label>
                <label className="field">
                  <span>Version</span>
                  <select
                    className="input mono"
                    value={selected.runtime_version}
                    onChange={(e) => void patchDomain({ runtime_version: e.target.value })}
                  >
                    <option value="8.4">PHP 8.4</option>
                    <option value="8.3">PHP 8.3</option>
                    <option value="8.2">PHP 8.2</option>
                    <option value="8.1">PHP 8.1</option>
                    <option value="22">Node 22 LTS</option>
                    <option value="3.12">Python 3.12</option>
                  </select>
                </label>
              </div>

              <div style={{ display: 'flex', gap: 14, flexWrap: 'wrap' }}>
                <label className="check-box">
                  <input
                    type="checkbox"
                    checked={selected.ssl_enabled}
                    onChange={(e) => void patchDomain({ ssl_enabled: e.target.checked })}
                  />
                  <span>Auto SSL (Let's Encrypt / Caddy)</span>
                </label>
                <label className="check-box">
                  <input
                    type="checkbox"
                    checked={selected.force_https}
                    onChange={(e) => void patchDomain({ force_https: e.target.checked })}
                  />
                  <span>Force HTTPS</span>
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
                  Caddyfile (Hook-Filtered Live Preview)
                </h3>
                <span className="badge badge-ok mono">CaddyDriver</span>
              </div>
              <pre className="log-box mono" style={{ margin: 0, whiteSpace: 'pre-wrap' }}>
                {caddyfile}
              </pre>
            </div>
          </section>
        )}

        {hubTab === 'files' && (
          <section className="card">
            <div className="section-head">
              <div className="mono" style={{ fontSize: 12.5 }}>
                /{curPath}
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
                          <button type="button" className="btn" onClick={() => void deleteEntry(f)} title="Delete">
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
        )}

        {hubTab === 'ssh' && (
          <section className="card" style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <h3 className="section-title">SSH & Git Deploy Keys (ed25519)</h3>
              <button type="button" className="btn btn-primary" onClick={() => void generateDeployKey()}>
                <KeyRound size={13} />
                {t('domains.genDeployKey')}
              </button>
            </div>

            {newDeployPrivate && (
              <div className="secret-banner mono" style={{ flexDirection: 'column', alignItems: 'flex-start' }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', width: '100%' }}>
                  <strong>Private Deploy Key (shown once)</strong>
                  <button type="button" className="btn" onClick={() => copyVal('priv', newDeployPrivate)}>
                    <Copy size={12} /> {t('topbar.copy')}
                  </button>
                </div>
                <pre style={{ margin: 0, fontSize: 11, maxHeight: 140, overflow: 'auto', width: '100%' }}>{newDeployPrivate}</pre>
              </div>
            )}

            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th>Name</th>
                    <th>Type</th>
                    <th>Fingerprint</th>
                  </tr>
                </thead>
                <tbody>
                  {sshKeys.map((k) => (
                    <tr key={k.id}>
                      <td><strong>{k.name}</strong></td>
                      <td><span className="badge mono">{k.key_type}</span></td>
                      <td className="mono" style={{ fontSize: 11.5 }}>{k.fingerprint}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>
        )}

        {hubTab === 'plugins' && <PluginSlotList slots={uiSlots} slotName="domain.tabs" />}

        {/* Code Editor Modal */}
        {editingFile && (
          <div className="modal-backdrop" onClick={() => setEditingFile(null)}>
            <div className="cmd-modal" style={{ width: 760, padding: 16 }} onClick={(e) => e.stopPropagation()}>
              <div className="section-head">
                <span className="mono" style={{ fontWeight: 600 }}>{editingFile.path}</span>
                <div style={{ display: 'flex', gap: 6 }}>
                  <button type="button" className="btn btn-primary" onClick={() => void saveEditor()}>
                    <Save size={13} /> {t('packages.save')}
                  </button>
                  <button type="button" className="btn btn-icon" onClick={() => setEditingFile(null)}>
                    <X size={14} />
                  </button>
                </div>
              </div>
              <textarea
                className="input mono"
                rows={18}
                value={editingFile.content}
                onChange={(e) => setEditingFile({ ...editingFile, content: e.target.value })}
                onKeyDown={(e) => {
                  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
                    e.preventDefault();
                    void saveEditor();
                  }
                }}
              />
            </div>
          </div>
        )}
      </div>
    );
  }

  // --- DOMAINS LIST VIEW ---
  return (
    <section className="card">
      <div className="section-head">
        <div>
          <h2 className="section-title">{t('domains.title')}</h2>
          <div style={{ fontSize: 12, color: 'var(--text-muted)' }}>{t('domains.subtitle')}</div>
        </div>
        <button type="button" className="btn btn-primary" onClick={() => setCreateOpen(true)}>
          <Plus size={14} />
          {t('domains.newDomain')}
        </button>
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
                <th>SSL</th>
                <th>Document Root</th>
                <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
              </tr>
            </thead>
            <tbody>
              {domains.map((d) => (
                <tr key={d.id} style={{ cursor: 'pointer' }} onClick={() => setSelected(d)}>
                  <td><strong className="mono">{d.name}</strong></td>
                  <td><span className="badge badge-accent mono">{d.runtime_type} {d.runtime_version}</span></td>
                  <td>
                    <span className={`badge ${d.ssl_enabled ? 'badge-ok' : ''}`}>
                      {d.ssl_enabled ? 'HTTPS' : 'HTTP'}
                    </span>
                  </td>
                  <td className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{d.document_root}</td>
                  <td style={{ textAlign: 'right' }}>
                    <button type="button" className="btn" onClick={() => setSelected(d)}>
                      {t('domains.openHub')}
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {createOpen && (
        <div className="backdrop" onClick={() => setCreateOpen(false)}>
          <div className="drawer" onClick={(e) => e.stopPropagation()}>
            <div className="section-head" style={{ marginBottom: 0 }}>
              <h3 style={{ margin: 0 }}>{t('domains.newDomain')}</h3>
              <button type="button" className="btn btn-icon" onClick={() => setCreateOpen(false)}>
                <X size={14} />
              </button>
            </div>
            <form className="form-stack" onSubmit={handleCreate}>
              <label className="field">
                <span>Domain Name</span>
                <input className="input mono" placeholder="example.com" value={newName} onChange={(e) => setNewName(e.target.value)} required />
              </label>
              <label className="field">
                <span>Runtime</span>
                <select className="input" value={newRuntime} onChange={(e) => setNewRuntime(e.target.value as DomainItem['runtime_type'])}>
                  <option value="php">PHP</option>
                  <option value="static">Static HTML / SPA</option>
                  <option value="node">Node.js (Reverse Proxy)</option>
                  <option value="python">Python (Reverse Proxy)</option>
                  <option value="proxy">Custom Reverse Proxy</option>
                </select>
              </label>
              <label className="field">
                <span>Version</span>
                <input className="input mono" value={newVersion} onChange={(e) => setNewVersion(e.target.value)} />
              </label>
              {(newRuntime === 'node' || newRuntime === 'python' || newRuntime === 'proxy') && (
                <label className="field">
                  <span>Proxy Target</span>
                  <input className="input mono" value={newProxy} onChange={(e) => setNewProxy(e.target.value)} />
                </label>
              )}
              <button type="submit" className="btn btn-primary">{t('domains.newDomain')}</button>
            </form>
          </div>
        </div>
      )}
    </section>
  );
}
