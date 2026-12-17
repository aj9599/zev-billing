/**
 * pollWhileVisible runs `fn` every `intervalMs`, but skips ticks while the
 * browser tab is hidden — so we don't keep polling the backend for a page
 * nobody is looking at (a real saving on the Raspberry Pi target). When the tab
 * becomes visible again it fires `fn` once immediately so the data isn't stale.
 *
 * A tick is skipped while the previous call (when `fn` returns a promise) is
 * still running, so on a slow Pi an older answer can't arrive after a newer
 * one and make values jump back and forth.
 *
 * Returns a cleanup function that clears the timer and the visibility listener;
 * call it from a useEffect cleanup.
 */
export function pollWhileVisible(fn: () => unknown, intervalMs: number): () => void {
  let busy = false;
  const run = () => {
    if (document.hidden || busy) return;
    const r = fn();
    if (r && typeof (r as Promise<unknown>).finally === 'function') {
      busy = true;
      (r as Promise<unknown>).catch(() => { /* caller handles errors */ }).finally(() => { busy = false; });
    }
  };
  const interval = setInterval(run, intervalMs);
  const onVisible = run;
  document.addEventListener('visibilitychange', onVisible);
  return () => {
    clearInterval(interval);
    document.removeEventListener('visibilitychange', onVisible);
  };
}
