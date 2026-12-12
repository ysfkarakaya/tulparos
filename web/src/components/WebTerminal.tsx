import { useEffect, useRef } from 'react';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import '@xterm/xterm/css/xterm.css';

export function WebTerminal() {
  const containerRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const term = new Terminal({
      cursorBlink: true,
      fontFamily: "'JetBrains Mono', 'Cascadia Code', ui-monospace, monospace",
      fontSize: 12.5,
      lineHeight: 1.35,
      theme: {
        background: '#080a0f',
        foreground: '#e2e8f0',
        cursor: '#0ea5e9',
        selectionBackground: 'rgba(14, 165, 233, 0.28)',
      },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(el);
    fit.fit();

    const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
    const ws = new WebSocket(`${proto}//${window.location.host}/api/v1/terminal/ws`);

    ws.onmessage = (ev) => {
      if (typeof ev.data === 'string') {
        term.write(ev.data);
      }
    };
    ws.onerror = () => {
      term.writeln('\r\n\x1b[31mWebSocket terminal connection error.\x1b[0m');
    };
    ws.onclose = () => {
      term.writeln('\r\n\x1b[90m[Session closed]\x1b[0m');
    };

    const disp = term.onData((data) => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(data);
      }
    });

    const onResize = () => fit.fit();
    window.addEventListener('resize', onResize);

    return () => {
      window.removeEventListener('resize', onResize);
      disp.dispose();
      ws.close();
      term.dispose();
    };
  }, []);

  return <div ref={containerRef} style={{ width: '100%', height: '210px', background: '#080a0f', padding: '6px 10px' }} />;
}

export default WebTerminal;
