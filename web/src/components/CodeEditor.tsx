import { useEffect, useRef, useState, useLayoutEffect } from 'react';
import { Compartment, EditorState, type Extension } from '@codemirror/state';
import { EditorView, keymap } from '@codemirror/view';
import { basicSetup } from 'codemirror';
import { php } from '@codemirror/lang-php';
import { javascript } from '@codemirror/lang-javascript';
import { html } from '@codemirror/lang-html';
import { css } from '@codemirror/lang-css';
import { json } from '@codemirror/lang-json';
import { oneDark } from '@codemirror/theme-one-dark';

import { python } from '@codemirror/lang-python';
import { go } from '@codemirror/lang-go';
import { sql } from '@codemirror/lang-sql';
import { markdown } from '@codemirror/lang-markdown';
import { yaml } from '@codemirror/lang-yaml';
import { indentWithTab, undo, redo } from '@codemirror/commands';
import { gotoLine, openSearchPanel } from '@codemirror/search';

import { createPortal } from 'react-dom';
import { useTranslation } from 'react-i18next';
import {
  Code2,
  Save,
  SaveAll,
  X,
  PanelLeft,
  Search,
  Undo2,
  Redo2,
  WrapText,
  FilePlus,
  FileCode2,
  ArrowDownToLine,
  RotateCw,
  CircleAlert,
} from 'lucide-react';
import { FileExplorer, leaf, parentDir } from './FileExplorer';

function langForPath(filePath: string): Extension[] {
  const lower = filePath.toLowerCase();
  if (lower.endsWith('.php') || lower.endsWith('.phtml')) return [php()];
  if (
    /\.[cm]js$/.test(lower) ||
    lower.endsWith('.js') ||
    lower.endsWith('.jsx') ||
    lower.endsWith('.ts') ||
    lower.endsWith('.tsx')
  ) {
    return [javascript({ typescript: lower.endsWith('.ts') || lower.endsWith('.tsx'), jsx: /x$/.test(lower) })];
  }
  if (lower.endsWith('.html') || lower.endsWith('.htm')) return [html()];
  if (lower.endsWith('.css')) return [css()];
  if (lower.endsWith('.json')) return [json()];
  if (lower.endsWith('.go')) return [go()];
  if (lower.endsWith('.py')) return [python()];
  if (lower.endsWith('.sql')) return [sql()];
  if (lower.endsWith('.md')) return [markdown()];
  if (/\.ya?ml$/.test(lower)) return [yaml()];
  return [];
}

interface Tab {
  path: string;
  original: string;
  text: string;
  etag: string;
  saving?: boolean;
  error?: string;
  generation: number;
}
const changed = (tab: Tab) => tab.text !== tab.original;
type Props = { base: string; domain: string; initial: string[]; folder: string; onClose: () => void };

function BufferView({
  tab,
  active,
  views,
  update,
  position,
  wrap,
  font,
}: {
  tab: Tab;
  wrap: boolean;
  font: number;
  active: boolean;
  views: Map<string, EditorView>;
  update: (text: string) => void;
  position: (text: string) => void;
}) {
  const host = useRef<HTMLDivElement>(null);
  const wrapping = useRef(new Compartment()).current;
  const callback = useRef(update);
  callback.current = update;
  useLayoutEffect(() => {
    const show = (state: EditorState) => {
      const head = state.selection.main.head;
      const line = state.doc.lineAt(head);
      position(line.number + ':' + (head - line.from + 1));
    };
    const extensions: Extension[] = [
      basicSetup,
      wrapping.of([]),
      ...langForPath(tab.path),
      keymap.of([indentWithTab]),
      EditorState.lineSeparator.of(tab.original.includes('\r\n') ? '\r\n' : '\n'),
      EditorView.updateListener.of((u) => {
        if (u.docChanged) callback.current(u.state.sliceDoc());
        if (u.view.hasFocus && (u.selectionSet || u.docChanged)) show(u.state);
      }),
    ];
    if (document.documentElement.dataset.theme !== 'light') extensions.push(oneDark);
    const view = new EditorView({
      parent: host.current!,
      state: EditorState.create({ doc: tab.text, extensions }),
    });
    views.set(tab.path, view);
    return () => {
      views.delete(tab.path);
      view.destroy();
    };
  }, []);
  useLayoutEffect(() => {
    const view = views.get(tab.path);
    if (active && view) {
      view.requestMeasure();
      view.focus();
      const head = view.state.selection.main.head;
      const line = view.state.doc.lineAt(head);
      position(line.number + ':' + (head - line.from + 1));
    }
  }, [active]);
  useLayoutEffect(() => {
    const view = views.get(tab.path);
    view?.dispatch({ effects: wrapping.reconfigure(wrap ? EditorView.lineWrapping : []) });
    view?.requestMeasure();
  }, [wrap, font]);
  return <div className="fx-buffer" hidden={!active} ref={host} />;
}

export default function CodeEditor({ base, domain, initial, folder, onClose }: Props) {
  const { t } = useTranslation();
  const dialog = useRef<HTMLDialogElement>(null);
  const views = useRef(new Map<string, EditorView>()).current;
  const pending = useRef(new Set<string>()).current;
  const [tabs, setTabs] = useState<Tab[]>([]);
  const [active, setActive] = useState('');
  const [dir, setDir] = useState(folder);
  const [cursor, setCursor] = useState('1:1');
  const [sidebar, setSidebar] = useState(innerWidth > 720 || !initial.length);
  const [wrap, setWrap] = useState(false);
  const [font, setFont] = useState(14);
  const [notice, setNotice] = useState('');
  const [failures, setFailures] = useState<string[]>([]);
  const [loading, setLoading] = useState(0);
  const [revision, setRevision] = useState(0);
  const [name, setName] = useState<string | null>(null);
  const current = tabs.find((f) => f.path === active);
  const dirty = tabs.filter(changed);
  const focus = useRef('');
  const select = (path: string) => {
    focus.current = path;
    setActive(path);
    setDir(parentDir(path));
    setNotice('');
    if (innerWidth <= 720) setSidebar(false);
    views.get(path)?.focus();
  };
  function patch(path: string, fields: Partial<Tab>) {
    setTabs((old) => old.map((f) => (f.path === path ? { ...f, ...fields } : f)));
  }
  async function open(path: string, reload = false) {
    if (!reload && tabs.some((f) => f.path === path)) {
      select(path);
      return;
    }
    if (reload && current && changed(current) && !confirm(t('ide.discard') + ' ' + path)) return;
    focus.current = path;
    if (pending.has(path)) return;
    pending.add(path);
    setLoading((v) => v + 1);
    setNotice('');
    try {
      const r = await fetch(base + '/content?path=' + encodeURIComponent(path), { cache: 'no-store' });
      const data = await r.json();
      if (!r.ok || !r.headers.get('ETag')) throw Error(data.error || t('ide.loadError'));
      const tab = {
        path,
        original: data.content,
        text: data.content,
        etag: r.headers.get('ETag')!,
        generation: Date.now(),
      };
      setTabs((old) =>
        old.some((f) => f.path === path) ? old.map((f) => (f.path === path ? tab : f)) : [...old, tab],
      );
      if (focus.current === path) select(path);
    } catch (e) {
      setFailures((old) => [...old, path + ' · ' + String(e)]);
    } finally {
      pending.delete(path);
      setLoading((v) => v - 1);
    }
  }
  async function save(tab: Tab) {
    if (!changed(tab) || tab.saving || pending.has(tab.path)) return;
    pending.add(tab.path);
    patch(tab.path, { saving: true, error: '' });
    try {
      const r = await fetch(base + '/content', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'If-Match': tab.etag },
        body: JSON.stringify({ path: tab.path, content: tab.text }),
      });
      if (r.status === 412) throw Error(t('ide.conflict'));
      if (!r.ok || !r.headers.get('ETag')) throw Error((await r.json()).error || t('ide.saveError'));
      patch(tab.path, { original: tab.text, etag: r.headers.get('ETag')! });
    } catch (e) {
      patch(tab.path, { error: String(e) });
    } finally {
      pending.delete(tab.path);
      patch(tab.path, { saving: false });
    }
  }
  function close(tab?: Tab) {
    if (tabs.some((f) => f.saving && (!tab || tab.path === f.path))) return;
    if (
      (tab ? changed(tab) : dirty.length > 0) &&
      !confirm(t('ide.discard') + ' ' + (tab?.path || dirty.map((f) => f.path).join(', ')))
    )
      return;
    if (!tab) {
      onClose();
      return;
    }
    const rest = tabs.filter((f) => f !== tab);
    setTabs(rest);
    if (tab.path === active) {
      const next = rest[Math.min(tabs.indexOf(tab), rest.length - 1)];
      if (next) select(next.path);
      else {
        setActive('');
        setSidebar(true);
      }
    }
  }
  async function create() {
    if (!name?.trim() || /[\\/]/.test(name) || /^\.{1,2}$/.test(name.trim())) return;
    const path = [dir, name.trim()].filter(Boolean).join('/');
    try {
      const r = await fetch(base + '/content', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json', 'If-None-Match': '*' },
        body: JSON.stringify({ path, content: '' }),
      });
      if (!r.ok) throw Error(r.status === 412 ? t('ide.exists') : (await r.json()).error);
      setName(null);
      setRevision((v) => v + 1);
      void open(path);
    } catch (e) {
      setNotice(String(e));
    }
  }
  useLayoutEffect(() => {
    const d = dialog.current!;
    d.showModal();
    const old = document.body.style.overflow;
    document.body.style.overflow = 'hidden';
    return () => {
      d.close();
      document.body.style.overflow = old;
    };
  }, []);
  useEffect(() => {
    initial.forEach((path) => void open(path));
  }, []);
  useEffect(() => {
    if (!active && tabs.length && !loading) select(tabs[0].path);
    dialog.current?.querySelector('.fx-tab.active')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }, [active, tabs.length, loading]);
  useEffect(() => {
    if (!dirty.length) return;
    const prevent = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = true;
    };
    window.addEventListener('beforeunload', prevent);
    return () => window.removeEventListener('beforeunload', prevent);
  }, [dirty.length]);
  const view = () => views.get(active);
  function command(fn: (v: EditorView) => boolean) {
    const v = view();
    if (v) {
      v.focus();
      fn(v);
    }
  }
  function shortcut(e: React.KeyboardEvent) {
    e.stopPropagation();
    if (!e.ctrlKey && !e.metaKey) return;
    switch (e.key.toLowerCase()) {
      case 's':
        if (e.shiftKey) dirty.forEach((f) => void save(f));
        else if (current) void save(current);
        break;
      case 'p':
        setSidebar(true);
        requestAnimationFrame(() => dialog.current?.querySelector<HTMLInputElement>('.fx-filter input')?.focus());
        break;
      case 'b':
        setSidebar((v) => !v);
        break;
      case 'f':
        command(openSearchPanel);
        break;
      case 'g':
        command(gotoLine);
        break;
      default:
        return;
    }
    e.preventDefault();
  }
  return createPortal(
    <dialog
      ref={dialog}
      className="fx-ide"
      aria-label={t('ide.title')}
      onCancel={(e) => e.preventDefault()}
      onKeyDownCapture={(e) => {
        if ((e.ctrlKey || e.metaKey) && ['s', 'p', 'b', 'g', 'f'].includes(e.key.toLowerCase())) shortcut(e);
      }}
      onKeyDown={(e) => e.stopPropagation()}
      onDrop={(e) => e.stopPropagation()}
      onDragOver={(e) => e.stopPropagation()}
    >
      <header>
        <button title={t('ide.toggle') + ' (Ctrl+B)'} onClick={() => setSidebar((v) => !v)}>
          <PanelLeft size={18} />
        </button>
        <Code2 size={20} color="var(--accent-primary)" />
        <strong>{t('ide.title')}</strong>
        <span className="fx-domain">{domain}</span>
        <div className="fx-space" />
        <button
          title={t('ide.all') + ' (Ctrl+Shift+S)'}
          disabled={!dirty.length}
          onClick={() => dirty.forEach((f) => void save(f))}
        >
          <SaveAll size={16} />
          <span>
            {t('ide.all')} {dirty.length || ''}
          </span>
        </button>
        <button
          className="fx-save"
          title="Ctrl+S"
          disabled={!current || !changed(current) || current.saving}
          onClick={() => current && void save(current)}
        >
          <Save size={15} />
          {t('packages.save')}
        </button>
        <button
          title={t('ide.close')}
          aria-label={t('ide.close')}
          disabled={tabs.some((f) => f.saving)}
          onClick={() => close()}
        >
          <X size={19} />
        </button>
      </header>
      <div className="fx-layout">
        {sidebar && (
          <FileExplorer
            base={base}
            dir={dir}
            active={active}
            dirty={dirty.map((f) => f.path)}
            onFolder={setDir}
            onOpen={(p) => void open(p)}
            revision={revision}
          />
        )}
        <main>
          <div className="fx-tabs">
            {tabs.map((f) => (
              <div className={'fx-tab' + (active === f.path ? ' active' : '')} key={f.path}>
                <button title={f.path} onClick={() => select(f.path)}>
                  <FileCode2 size={14} />
                  {leaf(f.path)}
                  {f.error ? (
                    <CircleAlert size={14} color="var(--status-danger)" />
                  ) : (
                    changed(f) && <i className="fx-dot" />
                  )}
                </button>
                <button disabled={f.saving} title={t('ide.close') + ' ' + f.path} onClick={() => close(f)}>
                  <X size={13} />
                </button>
              </div>
            ))}
            <button title={t('domains.newFile')} onClick={() => setName('')}>
              <FilePlus size={16} />
            </button>
          </div>
          {name !== null && (
            <form
              onSubmit={(e) => {
                e.preventDefault();
                void create();
              }}
            >
              <span>/{dir}</span>
              <input
                autoFocus
                placeholder={t('domains.newFile')}
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
              <button>{t('ide.create')}</button>
              <button type="button" onClick={() => setName(null)}>
                <X size={16} />
              </button>
            </form>
          )}
          {failures.length > 0 && (
            <div className="fx-error" role="alert">
              <button onClick={() => setFailures([])} title={t('ide.close')}>
                <X size={14} />
              </button>
              {failures.join(' · ')}
            </div>
          )}
          {(notice || current?.error) && (
            <div className="fx-error" role="alert">
              {notice || current?.error}
            </div>
          )}
          {current ? (
            <div className="fx-tools">
              <span className="fx-path" title={active}>
                public_html / {active.split('/').join(' / ')}
              </span>
              <button title={t('ide.undo')} onClick={() => command(undo)}>
                <Undo2 size={15} />
              </button>
              <button title={t('ide.redo')} onClick={() => command(redo)}>
                <Redo2 size={15} />
              </button>
              <button title={t('ide.find') + ' (Ctrl+F)'} onClick={() => command(openSearchPanel)}>
                <Search size={15} />
              </button>
              <button title={t('ide.goto') + ' (Ctrl+G)'} onClick={() => command(gotoLine)}>
                <ArrowDownToLine size={15} />
              </button>
              <button title={t('ide.wrap')} aria-pressed={wrap} onClick={() => setWrap((v) => !v)}>
                <WrapText size={15} />
              </button>
              <button
                title={t('ide.reload')}
                disabled={current.saving || !!loading}
                onClick={() => void open(active, true)}
              >
                <RotateCw size={15} />
              </button>
              <button disabled={font <= 11} onClick={() => setFont(font - 1)}>
                A−
              </button>
              <button disabled={font >= 22} onClick={() => setFont(font + 1)}>
                A+
              </button>
            </div>
          ) : (
            <div className="fx-empty">
              <Code2 size={40} />
              <b>{loading ? '…' : t('ide.empty')}</b>
              <span>Ctrl+P · {t('ide.filter')}</span>
            </div>
          )}
          <div
            className="fx-editors"
            style={{ fontSize: font }}
            inert={!!loading && !!current && pending.has(active)}
          >
            {tabs.map((f) => (
              <BufferView
                key={f.path + ':' + f.generation}
                tab={f}
                active={active === f.path}
                views={views}
                update={(text) => patch(f.path, { text })}
                position={setCursor}
                wrap={wrap}
                font={font}
              />
            ))}
          </div>
          <footer>
            <span>
              {loading
                ? '…'
                : current?.saving
                  ? t('ide.saving')
                  : current && changed(current)
                    ? t('ide.modified')
                    : current
                      ? t('ide.synced')
                      : domain}
            </span>
            <div className="fx-space" />
            {current && (
              <>
                <span>{cursor}</span>
                <span>UTF-8</span>
                <span>{current.original.includes('\r\n') ? 'CRLF' : 'LF'}</span>
                <b>{leaf(active).split('.').pop()?.toUpperCase()}</b>
              </>
            )}
          </footer>
        </main>
      </div>
    </dialog>,
    document.body,
  );
}
