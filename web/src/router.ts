export type AppPageId =
  | 'overview'
  | 'domains'
  | 'runtimes'
  | 'accounts'
  | 'packages'
  | 'automation'
  | 'plugins'
  | 'dns'
  | 'mail'
  | 'databases'
  | 'backups'
  | 'firewall'
  | 'tunnels'
  | 'wordpress'
  | 'security'
  | 'nodes'
  | 'tulparos';

const VALID_PAGES = new Set<AppPageId>([
  'overview',
  'domains',
  'runtimes',
  'accounts',
  'packages',
  'automation',
  'plugins',
  'dns',
  'mail',
  'databases',
  'backups',
  'firewall',
  'tunnels',
  'wordpress',
  'security',
  'nodes',
  'tulparos',
]);

export interface ParsedRoute {
  page: AppPageId;
  sub?: string; // e.g. domain name on /domains/:name
  tab?: string; // e.g. ?tab=files
}

export function parseRoute(
  pathname: string = window.location.pathname,
  search: string = window.location.search,
): ParsedRoute {
  const parts = pathname.split('/').filter(Boolean);
  const first = (parts[0] || '').toLowerCase() as AppPageId;
  const params = new URLSearchParams(search);
  const tab = params.get('tab') || undefined;

  if (!first || first === 'overview') {
    return { page: 'overview', tab };
  }
  if (VALID_PAGES.has(first)) {
    const sub = parts[1] ? decodeURIComponent(parts[1]) : undefined;
    return { page: first, sub, tab };
  }
  return { page: 'overview' };
}

export function buildPath(page: AppPageId, sub?: string, tab?: string): string {
  let p = page === 'overview' ? '/' : `/${page}`;
  if (sub) {
    p += `/${encodeURIComponent(sub)}`;
  }
  if (tab) {
    p += `?tab=${encodeURIComponent(tab)}`;
  }
  return p;
}

export function pushRoute(page: AppPageId, sub?: string, tab?: string, replace = false): void {
  const target = buildPath(page, sub, tab);
  const current = window.location.pathname + window.location.search;
  if (current === target) return;
  if (replace) {
    window.history.replaceState({ page, sub, tab }, '', target);
  } else {
    window.history.pushState({ page, sub, tab }, '', target);
  }
}
