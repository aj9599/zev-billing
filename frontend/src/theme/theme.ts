import { useSyncExternalStore } from 'react';

// Light or dark. Follows the system setting unless the user picked one with
// the sun/moon toggle; picking the theme the system already uses clears the
// choice again, so the app goes back to following the system.
export type Theme = 'light' | 'dark';

const KEY = 'zev-theme';
const media = window.matchMedia('(prefers-color-scheme: dark)');
const listeners = new Set<() => void>();

function stored(): Theme | null {
  try {
    const v = localStorage.getItem(KEY);
    return v === 'light' || v === 'dark' ? v : null;
  } catch {
    return null;
  }
}

export function currentTheme(): Theme {
  return stored() ?? (media.matches ? 'dark' : 'light');
}

function apply() {
  document.documentElement.dataset.theme = currentTheme();
  listeners.forEach(l => l());
}

export function toggleTheme() {
  const next: Theme = currentTheme() === 'dark' ? 'light' : 'dark';
  const system: Theme = media.matches ? 'dark' : 'light';
  try {
    if (next === system) localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, next);
  } catch {
    /* private mode: the choice lasts for this page only */
  }
  apply();
}

media.addEventListener('change', apply);
window.addEventListener('storage', e => { if (e.key === KEY) apply(); });
apply();

export function useTheme(): Theme {
  return useSyncExternalStore(
    cb => { listeners.add(cb); return () => { listeners.delete(cb); }; },
    currentTheme,
  );
}
