import { useEffect, useRef } from 'react';
import { EditorState, type Extension } from '@codemirror/state';
import { EditorView, keymap } from '@codemirror/view';
import { basicSetup } from 'codemirror';
import { php } from '@codemirror/lang-php';
import { javascript } from '@codemirror/lang-javascript';
import { html } from '@codemirror/lang-html';
import { css } from '@codemirror/lang-css';
import { json } from '@codemirror/lang-json';
import { oneDark } from '@codemirror/theme-one-dark';

interface CodeEditorProps {
  path: string;
  value: string;
  onChange: (val: string) => void;
  onSave?: () => void;
}

function langForPath(filePath: string): Extension[] {
  const lower = filePath.toLowerCase();
  if (lower.endsWith('.php') || lower.endsWith('.phtml')) return [php()];
  if (lower.endsWith('.js') || lower.endsWith('.jsx') || lower.endsWith('.ts') || lower.endsWith('.tsx')) {
    return [javascript({ typescript: lower.endsWith('.ts') || lower.endsWith('.tsx'), jsx: true })];
  }
  if (lower.endsWith('.html') || lower.endsWith('.htm')) return [html()];
  if (lower.endsWith('.css')) return [css()];
  if (lower.endsWith('.json')) return [json()];
  return [];
}

export function CodeEditor({ path, value, onChange, onSave }: CodeEditorProps) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const viewRef = useRef<EditorView | null>(null);
  const onChangeRef = useRef(onChange);
  const onSaveRef = useRef(onSave);
  onChangeRef.current = onChange;
  onSaveRef.current = onSave;

  useEffect(() => {
    const parent = hostRef.current;
    if (!parent) return;

    const isDark = document.documentElement.getAttribute('data-theme') !== 'light';
    const extensions: Extension[] = [
      basicSetup,
      ...langForPath(path),
      EditorView.updateListener.of((u) => {
        if (u.docChanged) {
          onChangeRef.current(u.state.doc.toString());
        }
      }),
      keymap.of([
        {
          key: 'Mod-s',
          run: () => {
            onSaveRef.current?.();
            return true;
          },
        },
      ]),
      EditorView.theme({
        '&': {
          height: '420px',
          fontSize: '12.5px',
          borderRadius: '8px',
          overflow: 'hidden',
          border: '1px solid var(--border-subtle)',
        },
        '.cm-scroller': {
          fontFamily: "'JetBrains Mono', 'Cascadia Code', ui-monospace, monospace",
        },
      }),
    ];
    if (isDark) extensions.push(oneDark);

    const state = EditorState.create({ doc: value, extensions });
    const view = new EditorView({ state, parent });
    viewRef.current = view;

    return () => {
      view.destroy();
      viewRef.current = null;
    };
    // Re-create editor only when editing a different file path
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [path]);

  return <div ref={hostRef} />;
}

export default CodeEditor;
