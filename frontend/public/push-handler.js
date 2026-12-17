// Push notifications from mein-zev.ch (meter offline, installation
// unreachable, test). Loaded into the app's service worker (vite.config.ts,
// workbox.importScripts). A tap opens the app.
self.addEventListener('push', (event) => {
  let d = {};
  try { d = event.data ? event.data.json() : {}; } catch (e) { d = { body: event.data ? event.data.text() : '' }; }
  event.waitUntil(self.registration.showNotification(d.title || 'ZEV Billing', {
    body: d.body || '',
    tag: d.tag || undefined,
    renotify: !!d.tag,
    icon: '/pwa-192x192.png',
    badge: '/pwa-64x64.png',
    timestamp: d.ts || Date.now(),
    data: { url: d.url || '/' },
  }));
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const url = new URL((event.notification.data && event.notification.data.url) || '/', self.location.origin).href;
  event.waitUntil((async () => {
    const list = await self.clients.matchAll({ type: 'window', includeUncontrolled: true });
    for (const c of list) {
      if (c.url.startsWith(self.location.origin) && 'focus' in c) {
        await c.focus();
        return;
      }
    }
    await self.clients.openWindow(url);
  })());
});
