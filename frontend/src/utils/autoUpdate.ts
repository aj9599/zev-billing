// Loads a new app version by itself after an update, so nobody has to clear
// the browser cache.
//
// Every build writes /version.json with a fresh id and bakes the same id into
// the scripts (see vite.config.ts). The app compares the two:
//   - right after start: a different id means the browser showed an old copy
//     of the page, so it reloads at once (before anyone has typed anything);
//   - when the tab comes back into view and every 10 minutes: a new version is
//     loaded at the next page change, so nothing half-typed is lost.
// A service worker (only over HTTPS) is asked to fetch the new version first.

declare const __APP_BUILD_ID__: string;

const RELOADED_FOR_KEY = 'zev-reloaded-for';
const CHECK_INTERVAL_MS = 10 * 60 * 1000;

let pendingBuild: string | null = null;
let reloading = false;

async function fetchServerBuild(): Promise<string | null> {
  try {
    const res = await fetch(`/version.json?t=${Date.now()}`, { cache: 'no-store' });
    if (!res.ok) return null;
    const data = await res.json();
    return typeof data?.build === 'string' ? data.build : null;
  } catch {
    return null; // offline or older install without version.json
  }
}

function waitForNewServiceWorker(timeoutMs: number): Promise<void> {
  return new Promise(resolve => {
    const done = () => { clearTimeout(timer); resolve(); };
    const timer = setTimeout(done, timeoutMs);
    navigator.serviceWorker.addEventListener('controllerchange', done, { once: true });
  });
}

async function reloadTo(build: string) {
  if (reloading) return;
  // Reload at most once per version: if the server keeps an old copy for some
  // reason, the app keeps working instead of reloading over and over.
  try {
    if (sessionStorage.getItem(RELOADED_FOR_KEY) === build) return;
    sessionStorage.setItem(RELOADED_FOR_KEY, build);
  } catch { /* private mode: still reload once */ }
  reloading = true;

  try {
    const reg = 'serviceWorker' in navigator
      ? await navigator.serviceWorker.getRegistration()
      : undefined;
    if (reg && navigator.serviceWorker.controller) {
      // The service worker serves the page from its own store. Let it fetch
      // the new version; it takes over by itself (autoUpdate) and then we reload.
      await reg.update();
      if (reg.installing || reg.waiting) await waitForNewServiceWorker(10000);
    }
  } catch { /* reload anyway */ }

  // The "_r" parameter makes the browser fetch the page fresh instead of
  // showing its stored copy again (main.tsx removes it from the address bar).
  const u = new URL(window.location.href);
  u.searchParams.set('_r', String(Date.now()));
  window.location.replace(u.toString());
}

async function check(reloadNow: boolean) {
  if (reloading || __APP_BUILD_ID__ === 'dev') return;
  const build = await fetchServerBuild();
  if (!build || build === __APP_BUILD_ID__) return;
  if (reloadNow) {
    reloadTo(build);
  } else {
    pendingBuild = build;
  }
}

// Page changes inside the app go through history.pushState (React Router).
function reloadOnNextPageChange() {
  const wrap = (name: 'pushState' | 'replaceState') => {
    const original = history[name].bind(history);
    history[name] = (...args: Parameters<History['pushState']>) => {
      const prev = window.location.pathname;
      original(...args);
      if (pendingBuild && window.location.pathname !== prev) reloadTo(pendingBuild);
    };
  };
  wrap('pushState');
  wrap('replaceState');
  window.addEventListener('popstate', () => {
    if (pendingBuild) reloadTo(pendingBuild);
  });
}

export function startAutoUpdate() {
  if (__APP_BUILD_ID__ === 'dev') return;
  reloadOnNextPageChange();
  check(true);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') check(false);
  });
  setInterval(() => check(false), CHECK_INTERVAL_MS);
}
