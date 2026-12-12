import { lazy, Suspense, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Archive,
  Check,
  ChevronRight,
  Code2,
  Copy,
  Download,
  Eye,
  FileArchive,
  FileCode2,
  FileImage,
  FilePlus,
  FileText,
  Folder,
  FolderOpen,
  FolderPlus,
  FolderUp,
  Home,
  Loader2,
  Pencil,
  RefreshCw,
  Save,
  Search,
  Trash2,
  Upload,
} from 'lucide-react';
import type { DomainItem, FileEntry } from '../types';
import { ConfirmModal, FieldLabel, Modal } from './UI';

const CodeEditor = lazy(() => import('./CodeEditor'));

interface DomainFileManagerProps {
  domain: DomainItem;
  onToast: (msg: string) => void;
  onFilesCountChange?: (count: number) => void;
}

const IMAGE_EXTS = new Set(['.png', '.jpg', '.jpeg', '.gif', '.webp', '.svg', '.ico', '.bmp']);
const ARCHIVE_EXTS = ['.zip', '.tar.gz', '.tgz'];
const CODE_EXTS = new Set([
  '.php', '.html', '.htm', '.css', '.scss', '.js', '.mjs', '.cjs', '.ts', '.tsx', '.jsx',
  '.json', '.xml', '.yml', '.yaml', '.toml', '.ini', '.env', '.htaccess', '.md', '.txt',
  '.sql', '.sh', '.bash', '.py', '.go', '.conf', '.log', '.gitignore',
]);

function fileExt(name: string): string {
  const lower = name.toLowerCase();
  if (lower.endsWith('.tar.gz')) return '.tar.gz';
  const idx = lower.lastIndexOf('.');
  return idx >= 0 ? lower.slice(idx) : '';
}

function isImage(name: string): boolean {
  return IMAGE_EXTS.has(fileExt(name));
}

function isArchive(name: string): boolean {
  const lower = name.toLowerCase();
  return ARCHIVE_EXTS.some((e) => lower.endsWith(e));
}

function isEditableText(name: string): boolean {
  if (isImage(name) || isArchive(name)) return false;
  const ext = fileExt(name);
  return ext === '' || CODE_EXTS.has(ext) || name.startsWith('.');
}

function fmtSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`;
}

export function DomainFileManager({ domain, onToast, onFilesCountChange }: DomainFileManagerProps) {
  const { t } = useTranslation();
  const [curPath, setCurPath] = useState('');
  const [files, setFiles] = useState<FileEntry[]>([]);
  const [loading, setLoading] = useState(false);
  const [query, setQuery] = useState('');
  const [sortBy, setSortBy] = useState<'name' | 'size' | 'date'>('name');
  const [selectedPaths, setSelectedPaths] = useState<string[]>([]);
  const [dragOver, setDragOver] = useState(false);
  const [uploading, setUploading] = useState(false);
  const [copiedRoot, setCopiedRoot] = useState(false);
  const fileInputRef = useRef<HTMLInputElement | null>(null);

  // Modals
  const [editingFile, setEditingFile] = useState<{ path: string; content: string } | null>(null);
  const [previewImg, setPreviewImg] = useState<FileEntry | null>(null);
  const [newEntryModal, setNewEntryModal] = useState<'file' | 'folder' | null>(null);
  const [newEntryName, setNewEntryName] = useState('');
  const [renameModal, setRenameModal] = useState<{ mode: 'rename' | 'copy'; entry: FileEntry; target: string } | null>(null);
  const [zipModalOpen, setZipModalOpen] = useState(false);
  const [zipArchiveName, setZipArchiveName] = useState('arsiv.zip');
  const [confirmDelete, setConfirmDelete] = useState<string[] | null>(null);

  const loadFiles = useCallback(
    async (rel: string) => {
      setLoading(true);
      try {
        const res = await fetch(`/api/v1/domains/${domain.id}/files?path=${encodeURIComponent(rel)}`);
        if (res.ok) {
          const data = (await res.json()) as { entries: FileEntry[] };
          const list = data.entries || [];
          setFiles(list);
          setCurPath(rel);
          setSelectedPaths([]);
          if (rel === '') {
            onFilesCountChange?.(list.length);
          }
        }
      } finally {
        setLoading(false);
      }
    },
    [domain.id, onFilesCountChange],
  );

  useEffect(() => {
    setCurPath('');
    setQuery('');
    void loadFiles('');
  }, [domain.id, loadFiles]);

  const displayedFiles = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = q ? files.filter((f) => f.name.toLowerCase().includes(q)) : [...files];
    list.sort((a, b) => {
      if (a.is_dir !== b.is_dir) return a.is_dir ? -1 : 1;
      if (sortBy === 'size') return b.size - a.size;
      if (sortBy === 'date') return (b.mod_time || '').localeCompare(a.mod_time || '');
      return a.name.toLowerCase().localeCompare(b.name.toLowerCase());
    });
    return list;
  }, [files, query, sortBy]);

  const toggleSelect = (p: string) => {
    setSelectedPaths((prev) => (prev.includes(p) ? prev.filter((x) => x !== p) : [...prev, p]));
  };

  const toggleSelectAll = () => {
    if (selectedPaths.length === displayedFiles.length && displayedFiles.length > 0) {
      setSelectedPaths([]);
    } else {
      setSelectedPaths(displayedFiles.map((f) => f.path));
    }
  };

  const openEditor = async (rel: string) => {
    const res = await fetch(`/api/v1/domains/${domain.id}/files/content?path=${encodeURIComponent(rel)}`);
    const data = (await res.json()) as { content?: string; error?: string };
    if (!res.ok) {
      onToast(data.error || 'Dosya okunamadı');
      return;
    }
    setEditingFile({ path: rel, content: data.content || '' });
  };

  const saveEditor = async () => {
    if (!editingFile) return;
    const res = await fetch(`/api/v1/domains/${domain.id}/files/content`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(editingFile),
    });
    if (res.ok) {
      onToast(t('domains.fileSaved'));
      setEditingFile(null);
      await loadFiles(curPath);
    } else {
      const d = (await res.json()) as { error?: string };
      onToast(d.error || 'Kaydedilemedi');
    }
  };

  const uploadFileList = async (list: FileList | File[]) => {
    const arr = Array.from(list);
    if (arr.length === 0) return;
    setUploading(true);
    try {
      const fd = new FormData();
      fd.append('path', curPath);
      for (const f of arr) {
        fd.append('files', f);
      }
      const res = await fetch(`/api/v1/domains/${domain.id}/files/upload`, { method: 'POST', body: fd });
      const data = (await res.json()) as { count?: number; error?: string };
      if (!res.ok) {
        onToast(data.error || 'Yükleme başarısız');
        return;
      }
      onToast(`${data.count ?? arr.length} dosya başarıyla yüklendi!`);
      await loadFiles(curPath);
    } finally {
      setUploading(false);
      if (fileInputRef.current) fileInputRef.current.value = '';
    }
  };

  const submitNewEntry = async (e: React.FormEvent) => {
    e.preventDefault();
    const name = newEntryName.trim().replace(/^\/+/, '');
    if (!name || !newEntryModal) return;
    const full = curPath ? `${curPath}/${name}` : name;
    if (newEntryModal === 'folder') {
      const res = await fetch(`/api/v1/domains/${domain.id}/files/mkdir`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path: full }),
      });
      if (res.ok) {
        onToast('Klasör oluşturuldu.');
        setNewEntryModal(null);
        setNewEntryName('');
        await loadFiles(curPath);
      }
    } else {
      const res = await fetch(`/api/v1/domains/${domain.id}/files/content`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path: full, content: '' }),
      });
      if (res.ok) {
        setNewEntryModal(null);
        setNewEntryName('');
        await loadFiles(curPath);
        await openEditor(full);
      }
    }
  };

  const submitRenameOrCopy = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!renameModal) return;
    const to = renameModal.target.trim().replace(/^\/+/, '');
    if (!to) return;
    const endpoint = renameModal.mode === 'rename' ? 'rename' : 'copy';
    const res = await fetch(`/api/v1/domains/${domain.id}/files/${endpoint}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ from: renameModal.entry.path, to }),
    });
    const data = (await res.json()) as { error?: string };
    if (!res.ok) {
      onToast(data.error || 'İşlem başarısız');
      return;
    }
    onToast(renameModal.mode === 'rename' ? 'Yeniden adlandırıldı / taşındı.' : 'Kopyalandı.');
    setRenameModal(null);
    await loadFiles(curPath);
  };

  const submitCompress = async (e: React.FormEvent) => {
    e.preventDefault();
    if (selectedPaths.length === 0) return;
    const dest = curPath ? `${curPath}/${zipArchiveName.trim()}` : zipArchiveName.trim();
    const res = await fetch(`/api/v1/domains/${domain.id}/files/compress`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ paths: selectedPaths, dest_zip: dest }),
    });
    const data = (await res.json()) as { archive?: string; error?: string };
    if (!res.ok) {
      onToast(data.error || 'Sıkıştırma başarısız');
      return;
    }
    onToast(`ZIP arşivi oluşturuldu: ${data.archive || dest}`);
    setZipModalOpen(false);
    await loadFiles(curPath);
  };

  const extractArchive = async (entry: FileEntry) => {
    const res = await fetch(`/api/v1/domains/${domain.id}/files/extract`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ archive: entry.path, dest: curPath }),
    });
    const data = (await res.json()) as { error?: string };
    if (!res.ok) {
      onToast(data.error || 'Arşiv çıkarılamadı');
      return;
    }
    onToast(`${entry.name} başarıyla çıkarıldı!`);
    await loadFiles(curPath);
  };

  const executeDelete = async (paths: string[]) => {
    for (const p of paths) {
      await fetch(`/api/v1/domains/${domain.id}/files?path=${encodeURIComponent(p)}`, { method: 'DELETE' });
    }
    setConfirmDelete(null);
    onToast(`${paths.length} öğe silindi.`);
    await loadFiles(curPath);
  };

  const crumbs = curPath ? curPath.split('/').filter(Boolean) : [];
  const downloadURL = (rel: string, inline = false) =>
    `/api/v1/domains/${domain.id}/files/download?path=${encodeURIComponent(rel)}${inline ? '&inline=1' : ''}`;

  const renderIcon = (f: FileEntry) => {
    if (f.is_dir) return <Folder size={15} color="var(--accent-primary)" />;
    if (isImage(f.name)) return <FileImage size={15} color="var(--status-ok)" />;
    if (isArchive(f.name)) return <FileArchive size={15} color="var(--accent-spark)" />;
    if (isEditableText(f.name)) return <FileCode2 size={15} color="#38bdf8" />;
    return <FileText size={15} color="var(--text-muted)" />;
  };

  return (
    <section
      className="card"
      style={{
        position: 'relative',
        display: 'flex',
        flexDirection: 'column',
        gap: 12,
        borderColor: dragOver ? 'var(--accent-primary)' : undefined,
      }}
      onDragOver={(e) => {
        e.preventDefault();
        if (!dragOver) setDragOver(true);
      }}
      onDragLeave={(e) => {
        if (e.currentTarget === e.target) setDragOver(false);
      }}
      onDrop={(e) => {
        e.preventDefault();
        setDragOver(false);
        if (e.dataTransfer.files?.length) {
          void uploadFileList(e.dataTransfer.files);
        }
      }}
    >
      {dragOver && (
        <div
          style={{
            position: 'absolute',
            inset: 6,
            zIndex: 20,
            borderRadius: 10,
            border: '2px dashed var(--accent-primary)',
            background: 'rgba(14, 165, 233, 0.10)',
            backdropFilter: 'blur(2px)',
            display: 'grid',
            placeItems: 'center',
            pointerEvents: 'none',
          }}
        >
          <div style={{ textAlign: 'center', color: 'var(--accent-primary)' }}>
            <Upload size={28} />
            <div style={{ fontWeight: 700, marginTop: 6 }}>Dosyaları buraya bırak — /{curPath || 'public_html'}</div>
          </div>
        </div>
      )}

      {/* Top Toolbar: Breadcrumbs + Root Path + Primary Actions */}
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 10 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
          <button
            type="button"
            className="btn"
            style={{ padding: '4px 8px', height: 28 }}
            onClick={() => void loadFiles('')}
            title="Kök dizin (public_html)"
          >
            <Home size={13} />
            <span className="mono" style={{ fontSize: 12 }}>public_html</span>
          </button>
          {crumbs.map((seg, idx) => {
            const target = crumbs.slice(0, idx + 1).join('/');
            return (
              <span key={target} style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                <ChevronRight size={13} color="var(--text-muted)" />
                <button
                  type="button"
                  className="btn mono"
                  style={{ padding: '3px 8px', height: 28, fontSize: 12 }}
                  onClick={() => void loadFiles(target)}
                >
                  {seg}
                </button>
              </span>
            );
          })}
          <button
            type="button"
            className="copy-chip mono"
            onClick={() => {
              void navigator.clipboard?.writeText(domain.document_root);
              setCopiedRoot(true);
              window.setTimeout(() => setCopiedRoot(false), 1500);
              onToast(t('topbar.copied'));
            }}
            title="Fiziksel sunucu dizinini kopyala"
          >
            <span style={{ maxWidth: 220, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
              {domain.document_root}
            </span>
            {copiedRoot ? <Check size={11} color="var(--status-ok)" /> : <Copy size={11} />}
          </button>
        </div>

        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap', alignItems: 'center' }}>
          <input
            ref={fileInputRef}
            type="file"
            multiple
            hidden
            onChange={(e) => {
              if (e.target.files?.length) void uploadFileList(e.target.files);
            }}
          />
          <button
            type="button"
            className="btn btn-primary"
            disabled={uploading}
            onClick={() => fileInputRef.current?.click()}
          >
            {uploading ? <Loader2 size={13} className="t-spin" /> : <Upload size={13} />}
            <span>{uploading ? 'Yükleniyor...' : 'Dosya Yükle'}</span>
          </button>
          <button
            type="button"
            className="btn"
            onClick={() => {
              setNewEntryName('');
              setNewEntryModal('file');
            }}
          >
            <FilePlus size={13} /> {t('domains.newFile')}
          </button>
          <button
            type="button"
            className="btn"
            onClick={() => {
              setNewEntryName('');
              setNewEntryModal('folder');
            }}
          >
            <FolderPlus size={13} /> {t('domains.newFolder')}
          </button>
          <button type="button" className="btn btn-icon" onClick={() => void loadFiles(curPath)} title="Yenile">
            <RefreshCw size={13} className={loading ? 't-spin' : ''} />
          </button>
        </div>
      </div>

      {/* Filter, Sort & Bulk Action Bar */}
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', flexWrap: 'wrap', gap: 8 }}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8, flexWrap: 'wrap' }}>
          <div className="t-input-wrap has-prefix" style={{ width: 220 }}>
            <span className="t-input-prefix"><Search size={12} /></span>
            <input
              className="input input-sm"
              placeholder="Bu klasörde ara..."
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
          </div>
          {curPath && (
            <button
              type="button"
              className="btn"
              onClick={() => {
                const parent = curPath.includes('/') ? curPath.slice(0, curPath.lastIndexOf('/')) : '';
                void loadFiles(parent);
              }}
            >
              <FolderUp size={13} /> Üst Klasör
            </button>
          )}
          <div className="tabs">
            <button type="button" className={`tab-btn ${sortBy === 'name' ? 'active' : ''}`} onClick={() => setSortBy('name')}>Ad</button>
            <button type="button" className={`tab-btn ${sortBy === 'size' ? 'active' : ''}`} onClick={() => setSortBy('size')}>Boyut</button>
            <button type="button" className={`tab-btn ${sortBy === 'date' ? 'active' : ''}`} onClick={() => setSortBy('date')}>Tarih</button>
          </div>
        </div>

        {selectedPaths.length > 0 ? (
          <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
            <span className="badge badge-accent mono">{selectedPaths.length} seçili</span>
            <button
              type="button"
              className="btn"
              onClick={() => {
                setZipArchiveName(`yedek-${new Date().toISOString().slice(0, 10)}.zip`);
                setZipModalOpen(true);
              }}
            >
              <Archive size={12} /> ZIP Sıkıştır
            </button>
            <button
              type="button"
              className="btn btn-danger-ghost"
              onClick={() => setConfirmDelete(selectedPaths)}
            >
              <Trash2 size={12} /> Seçilileri Sil
            </button>
          </div>
        ) : (
          <span style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
            İpucu: Bilgisayarından dosyaları doğrudan bu alana sürükleyip bırakabilirsin.
          </span>
        )}
      </div>

      {/* File Table */}
      <div className="table-wrap">
        <table className="table">
          <thead>
            <tr>
              <th style={{ width: 32 }}>
                <input
                  type="checkbox"
                  checked={displayedFiles.length > 0 && selectedPaths.length === displayedFiles.length}
                  onChange={toggleSelectAll}
                />
              </th>
              <th>Dosya / Klasör</th>
              <th>Boyut</th>
              <th>İzin</th>
              <th>Değiştirilme</th>
              <th style={{ textAlign: 'right' }}>{t('services.actions')}</th>
            </tr>
          </thead>
          <tbody>
            {displayedFiles.map((f) => {
              const checked = selectedPaths.includes(f.path);
              return (
                <tr key={f.path} style={{ background: checked ? 'var(--accent-soft)' : undefined }}>
                  <td>
                    <input type="checkbox" checked={checked} onChange={() => toggleSelect(f.path)} />
                  </td>
                  <td>
                    <button
                      type="button"
                      className="nav-item"
                      style={{ padding: '2px 4px', width: 'auto' }}
                      onClick={() => {
                        if (f.is_dir) {
                          void loadFiles(f.path);
                        } else if (isImage(f.name)) {
                          setPreviewImg(f);
                        } else if (isEditableText(f.name)) {
                          void openEditor(f.path);
                        } else {
                          window.open(downloadURL(f.path), '_blank');
                        }
                      }}
                    >
                      <span className="nav-item-left mono" style={{ fontSize: 12.5 }}>
                        {renderIcon(f)}
                        <strong>{f.name}</strong>
                      </span>
                    </button>
                  </td>
                  <td className="mono tabular" style={{ fontSize: 12, color: 'var(--text-secondary)' }}>
                    {f.is_dir ? '—' : fmtSize(f.size)}
                  </td>
                  <td className="mono" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>{f.mode}</td>
                  <td className="mono tabular" style={{ fontSize: 11.5, color: 'var(--text-muted)' }}>
                    {f.mod_time ? f.mod_time.replace('T', ' ').slice(0, 19) : '—'}
                  </td>
                  <td style={{ textAlign: 'right' }}>
                    <div style={{ display: 'inline-flex', gap: 4, flexWrap: 'wrap', justifyContent: 'flex-end' }}>
                      {f.is_dir && (
                        <button type="button" className="btn" onClick={() => void loadFiles(f.path)} title="Klasörü Aç">
                          <FolderOpen size={12} />
                        </button>
                      )}
                      {!f.is_dir && isImage(f.name) && (
                        <button type="button" className="btn" onClick={() => setPreviewImg(f)} title="Görseli Önizle">
                          <Eye size={12} />
                        </button>
                      )}
                      {!f.is_dir && isEditableText(f.name) && (
                        <button type="button" className="btn" onClick={() => void openEditor(f.path)} title="CodeMirror ile Düzenle">
                          <Code2 size={12} /> Düzenle
                        </button>
                      )}
                      {!f.is_dir && isArchive(f.name) && (
                        <button type="button" className="btn btn-primary" onClick={() => void extractArchive(f)} title="Buraya Çıkar">
                          <Archive size={12} /> Çıkar
                        </button>
                      )}
                      {!f.is_dir && (
                        <a href={downloadURL(f.path)} className="btn btn-icon" title="İndir" style={{ textDecoration: 'none' }}>
                          <Download size={12} />
                        </a>
                      )}
                      <button
                        type="button"
                        className="btn btn-icon"
                        title="Yeniden Adlandır / Taşı"
                        onClick={() => setRenameModal({ mode: 'rename', entry: f, target: f.path })}
                      >
                        <Pencil size={12} />
                      </button>
                      <button
                        type="button"
                        className="btn btn-icon"
                        title="Kopyala"
                        onClick={() => setRenameModal({ mode: 'copy', entry: f, target: `${f.path}.copy` })}
                      >
                        <Copy size={12} />
                      </button>
                      <button
                        type="button"
                        className="btn btn-icon btn-danger-ghost"
                        title={t('common.delete')}
                        onClick={() => setConfirmDelete([f.path])}
                      >
                        <Trash2 size={12} />
                      </button>
                    </div>
                  </td>
                </tr>
              );
            })}
            {displayedFiles.length === 0 && (
              <tr>
                <td colSpan={6} style={{ textAlign: 'center', padding: 28, color: 'var(--text-muted)' }}>
                  {query ? 'Aramanızla eşleşen dosya bulunamadı.' : 'Bu dizin boş. Dosya sürükleyip bırakabilir veya yeni dosya oluşturabilirsin.'}
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>

      {/* CodeMirror 6 Editor Modal */}
      <Modal
        open={Boolean(editingFile)}
        onClose={() => setEditingFile(null)}
        title={<span className="mono">{editingFile?.path}</span>}
        subtitle={t('domains.editFileSub')}
        icon={<Code2 size={16} />}
        size="lg"
        footer={
          <>
            <button type="button" className="btn" onClick={() => setEditingFile(null)}>{t('common.cancel')}</button>
            <button type="button" className="btn btn-primary" onClick={() => void saveEditor()}>
              <Save size={13} /> {t('packages.save')}
            </button>
          </>
        }
      >
        {editingFile && (
          <Suspense fallback={<div className="mono" style={{ padding: 16, color: 'var(--text-muted)' }}>CodeMirror 6 yükleniyor...</div>}>
            <CodeEditor
              path={editingFile.path}
              value={editingFile.content}
              onChange={(next) => setEditingFile({ ...editingFile, content: next })}
              onSave={() => void saveEditor()}
            />
          </Suspense>
        )}
      </Modal>

      {/* Image Preview Modal */}
      <Modal
        open={Boolean(previewImg)}
        onClose={() => setPreviewImg(null)}
        title={previewImg?.name || ''}
        subtitle={previewImg ? `${fmtSize(previewImg.size)} · ${previewImg.path}` : undefined}
        icon={<FileImage size={16} />}
        size="md"
        footer={
          previewImg && (
            <>
              <a href={downloadURL(previewImg.path)} className="btn" style={{ textDecoration: 'none' }}>
                <Download size={12} /> İndir
              </a>
              <button type="button" className="btn btn-primary" onClick={() => setPreviewImg(null)}>Kapat</button>
            </>
          )
        }
      >
        {previewImg && (
          <div style={{ display: 'grid', placeItems: 'center', padding: 12, background: 'var(--bg-canvas)', borderRadius: 8 }}>
            <img
              src={downloadURL(previewImg.path, true)}
              alt={previewImg.name}
              style={{ maxWidth: '100%', maxHeight: 420, borderRadius: 6, objectFit: 'contain' }}
            />
          </div>
        )}
      </Modal>

      {/* New File / Folder Modal */}
      <Modal
        open={Boolean(newEntryModal)}
        onClose={() => setNewEntryModal(null)}
        title={newEntryModal === 'folder' ? t('domains.newFolder') : t('domains.newFile')}
        subtitle={`Konum: /${curPath || 'public_html'}`}
        icon={newEntryModal === 'folder' ? <FolderPlus size={16} /> : <FilePlus size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setNewEntryModal(null)}>{t('common.cancel')}</button>
            <button type="submit" form="new-fm-entry" className="btn btn-primary">Oluştur</button>
          </>
        }
      >
        <form id="new-fm-entry" className="form-stack" onSubmit={submitNewEntry}>
          <label className="field">
            <FieldLabel label={newEntryModal === 'folder' ? 'Klasör Adı' : 'Dosya Adı (örn. index.php, .env)'} />
            <input
              autoFocus
              className="input mono"
              placeholder={newEntryModal === 'folder' ? 'assets' : 'info.php'}
              value={newEntryName}
              onChange={(e) => setNewEntryName(e.target.value)}
              required
            />
          </label>
        </form>
      </Modal>

      {/* Rename / Move / Copy Modal */}
      <Modal
        open={Boolean(renameModal)}
        onClose={() => setRenameModal(null)}
        title={renameModal?.mode === 'rename' ? 'Yeniden Adlandır / Taşı' : 'Dosya / Klasör Kopyala'}
        subtitle={renameModal ? `Kaynak: ${renameModal.entry.path}` : undefined}
        icon={renameModal?.mode === 'rename' ? <Pencil size={16} /> : <Copy size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setRenameModal(null)}>{t('common.cancel')}</button>
            <button type="submit" form="rename-fm-form" className="btn btn-primary">Uygula</button>
          </>
        }
      >
        {renameModal && (
          <form id="rename-fm-form" className="form-stack" onSubmit={submitRenameOrCopy}>
            <label className="field">
              <FieldLabel label="Yeni Yol (klasör değiştirmek için örn. backup/dosya.php)" />
              <input
                autoFocus
                className="input mono"
                value={renameModal.target}
                onChange={(e) => setRenameModal({ ...renameModal, target: e.target.value })}
                required
              />
            </label>
          </form>
        )}
      </Modal>

      {/* Compress ZIP Modal */}
      <Modal
        open={zipModalOpen}
        onClose={() => setZipModalOpen(false)}
        title="ZIP Arşivi Oluştur"
        subtitle={`${selectedPaths.length} seçili öğe sıkıştırılacak`}
        icon={<Archive size={16} />}
        footer={
          <>
            <button type="button" className="btn" onClick={() => setZipModalOpen(false)}>{t('common.cancel')}</button>
            <button type="submit" form="zip-fm-form" className="btn btn-primary">Sıkıştır</button>
          </>
        }
      >
        <form id="zip-fm-form" className="form-stack" onSubmit={submitCompress}>
          <label className="field">
            <FieldLabel label="Arşiv Dosya Adı (.zip)" />
            <input
              autoFocus
              className="input mono"
              value={zipArchiveName}
              onChange={(e) => setZipArchiveName(e.target.value)}
              required
            />
          </label>
        </form>
      </Modal>

      {/* Delete Confirm Modal */}
      <ConfirmModal
        open={Boolean(confirmDelete)}
        message={
          confirmDelete
            ? confirmDelete.length === 1
              ? `"${confirmDelete[0]}" kalıcı olarak silinsin mi?`
              : `Seçili ${confirmDelete.length} dosya/klasör kalıcı olarak silinsin mi?`
            : ''
        }
        onCancel={() => setConfirmDelete(null)}
        onConfirm={() => confirmDelete && void executeDelete(confirmDelete)}
      />
    </section>
  );
}
