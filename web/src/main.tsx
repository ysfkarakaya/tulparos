import { lazy, StrictMode, Suspense } from 'react';
import { createRoot } from 'react-dom/client';
import './i18n';
import './styles/tokens.css';
import '@fontsource-variable/inter/index.css';
import './styles/panel.css';
import { App } from './App';

const StandaloneWebmailApp = lazy(() =>
  import('./components/StandaloneWebmailApp').then((m) => ({ default: m.StandaloneWebmailApp })),
);

const isWebmailRoute =
  window.location.pathname === '/webmail' || window.location.pathname.startsWith('/webmail/');

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    {isWebmailRoute ? (
      <Suspense fallback={null}>
        <StandaloneWebmailApp />
      </Suspense>
    ) : (
      <App />
    )}
  </StrictMode>,
);
