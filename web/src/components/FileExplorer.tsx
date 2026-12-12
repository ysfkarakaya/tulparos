import { useEffect, useState, useRef } from 'react';
import { ChevronRight, FileCode2, Folder, FolderOpen, RefreshCw, Search } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { FileEntry } from '../types';
import '../styles/workspace.css';

export const leaf = (path: string) => path.split('/').pop() || 'public_html';
export const parentDir = (path: string) => path.split('/').slice(0, -1).join('/');
export const editable = (path: string) =>
  !/\.(png|jpe?g|gif|webp|ico|bmp|pdf|zip|tar|gz|rar|7z|woff2?|ttf|mp[34]|mov|avi|exe|dll|sqlite|db|wasm)$/i.test(
    path,
  );

interface Props {
  base: string;
  dir: string;
  active?: string;
  dirty?: string[];
  onFolder: (path: string) => void;
  onOpen?: (path: string) => void;
  revision?: number;
}

export function FileExplorer({ base, dir, active, dirty, onFolder, onOpen, revision }: Props) {
  const { t } = useTranslation();
  const [folders, setFolders] = useState<Record<string, FileEntry[]>>({});
  const [expanded, setExpanded] = useState<string[]>(['']);
  const [filter, setFilter] = useState('');
  const [refresh, setRefresh] = useState(0);
  const [failed, setFailed] = useState<string[]>([]);
  useEffect(() => {
    const parts = dir.split('/');
    setExpanded((old) =>
      Array.from(new Set([...old, '', ...parts.map((_, i) => parts.slice(0, i + 1).join('/'))])),
    );
  }, [dir]);
  const requests = useRef(new Map<string, AbortController>()).current;
  useEffect(() => {
    setFolders({});
    setFailed([]);
    return () => {
      requests.forEach((c) => c.abort());
      requests.clear();
    };
  }, [base, refresh, revision]);
  useEffect(() => {
    for (const path of expanded) {
      if (Object.hasOwn(folders, path) || failed.includes(path) || requests.has(path)) continue;
      const controller = new AbortController();
      requests.set(path, controller);
      void fetch(base + '?path=' + encodeURIComponent(path), { signal: controller.signal, cache: 'no-store' })
        .then(async (r) => {
          if (!r.ok) throw Error();
          const entries: FileEntry[] = (await r.json()).entries || [];
          entries.sort(
            (a, b) =>
              Number(b.is_dir) - Number(a.is_dir) || a.name.localeCompare(b.name, undefined, { numeric: true }),
          );
          if (!controller.signal.aborted) setFolders((prev) => ({ ...prev, [path]: entries }));
        })
        .catch(() => {
          if (!controller.signal.aborted) setFailed((prev) => [...prev, path]);
        })
        .finally(() => {
          if (requests.get(path) === controller) requests.delete(path);
        });
    }
  }, [base, expanded, folders, failed]);
  const row = (path: string, folder: boolean, depth: number) => {
    const open = expanded.includes(path);
    const Icon = folder ? (open ? FolderOpen : Folder) : FileCode2;
    const name = leaf(path);
    return (
      <div key={path}>
        <button
          type="button"
          disabled={!folder && !editable(name)}
          className={'fx-row ' + ((folder ? dir : active) === path ? 'chosen' : '')}
          style={{ paddingLeft: 8 + depth * 15 }}
          title={path || name}
          onClick={() => {
            if (!folder) {
              setFilter('');
              onOpen?.(path);
              return;
            }
            setFilter('');
            if (open && path === dir && !filter) setExpanded((old) => old.filter((p) => p !== path));
            else {
              setExpanded((old) => (old.includes(path) ? old : [...old, path]));
              onFolder(path);
            }
          }}
        >
          {folder ? (
            <ChevronRight size={13} style={{ transform: open ? 'rotate(90deg)' : '' }} />
          ) : (
            <span style={{ width: 13 }} />
          )}
          <Icon size={15} color={folder ? 'var(--brand-spark)' : 'var(--accent-primary)'} />
          <span>{filter ? path : name}</span>
          {dirty?.includes(path) && <i className="fx-dot" />}
        </button>
        {folder &&
          open &&
          !filter &&
          (failed.includes(path) ? (
            <small>{t('ide.loadError')}</small>
          ) : !Object.hasOwn(folders, path) ? (
            <small>…</small>
          ) : (
            folders[path].filter((f) => f.is_dir || onOpen).map((f) => row(f.path, f.is_dir, depth + 1))
          ))}
      </div>
    );
  };
  const matches = Object.values(folders)
    .flat()
    .filter((f) => (f.is_dir || onOpen) && f.path.toLowerCase().includes(filter.toLowerCase()));
  return (
    <aside className="fx-tree">
      <div className="fx-head">
        {t(onOpen ? 'ide.files' : 'ide.folders')}
        <button type="button" title={t('ide.refresh')} onClick={() => setRefresh((v) => v + 1)}>
          <RefreshCw size={14} />
        </button>
      </div>
      <label className="fx-filter">
        <Search size={14} />
        <input
          type="search"
          placeholder={t('ide.filter')}
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && matches[0]) {
              setFilter('');
              if (matches[0].is_dir) onFolder(matches[0].path);
              else onOpen?.(matches[0].path);
            }
          }}
        />
      </label>
      <div className="fx-scroll">{filter ? matches.map((f) => row(f.path, f.is_dir, 0)) : row('', true, 0)}</div>
    </aside>
  );
}
