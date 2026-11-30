import { Component, type ReactNode } from 'react';

declare global {
  interface Window { __zevRecover?: () => boolean }
}

// Last safety net around the whole app. A page that is still open on an old
// version can fail to load a part of the app after an update. Instead of a
// black screen the page then loads itself fresh once (see index.html), and if
// that doesn't help it shows a short message with a button.
export default class AppErrorBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidCatch(error: unknown) {
    console.error('App error:', error);
    const msg = String((error as Error)?.message || error);
    if (/dynamically imported module|module script failed|Failed to fetch|Unable to preload|Loading chunk/i.test(msg)) {
      window.__zevRecover?.();
    }
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <div style={{
        minHeight: '100vh', display: 'flex', flexDirection: 'column', alignItems: 'center',
        justifyContent: 'center', gap: 16, padding: 24, textAlign: 'center',
        fontFamily: 'system-ui, sans-serif', color: '#6c757d',
      }}>
        <div style={{ fontSize: 16 }}>Die App konnte nicht vollständig geladen werden.</div>
        <button
          onClick={() => {
            const u = new URL(window.location.href);
            u.searchParams.set('_r', String(Date.now()));
            window.location.replace(u.toString());
          }}
          style={{
            padding: '10px 20px', borderRadius: 8, border: 'none', cursor: 'pointer',
            background: '#08343e', color: '#fff', fontSize: 15,
          }}
        >
          Neu laden
        </button>
      </div>
    );
  }
}
