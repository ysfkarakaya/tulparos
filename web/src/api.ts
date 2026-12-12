type BusyListener = (count: number) => void;

const listeners = new Set<BusyListener>();
let activeMutations = 0;
let fetchPatched = false;

function notify() {
  listeners.forEach((fn) => fn(activeMutations));
}

export function subscribeBusy(fn: BusyListener): () => void {
  listeners.add(fn);
  fn(activeMutations);
  return () => {
    listeners.delete(fn);
  };
}

/**
 * Installs a lightweight fetch wrapper that tracks in-flight mutating API calls
 * (POST / PUT / PATCH / DELETE) across every component in TulparOS so users
 * always get immediate visual feedback ("İşlem yapılıyor...") without flicker
 * from background GET polling.
 */
export function installGlobalFetchTracker(): void {
  if (fetchPatched || typeof window === 'undefined' || typeof window.fetch !== 'function') {
    return;
  }
  fetchPatched = true;
  const origFetch = window.fetch.bind(window);
  window.fetch = async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
    const method = (
      init?.method ||
      (typeof input !== 'string' && !(input instanceof URL) ? input.method : 'GET')
    ).toUpperCase();
    const track =
      url.includes('/api/') &&
      (method === 'POST' || method === 'PUT' || method === 'PATCH' || method === 'DELETE');

    if (!track) {
      return origFetch(input, init);
    }

    activeMutations += 1;
    notify();
    try {
      return await origFetch(input, init);
    } finally {
      activeMutations = Math.max(0, activeMutations - 1);
      notify();
    }
  };
}

installGlobalFetchTracker();

export async function api<T = unknown>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers || {}),
    },
  });
  const data = (await res.json().catch(() => ({}))) as T & { error?: string };
  if (!res.ok) {
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  return data;
}
