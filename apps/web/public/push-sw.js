/*
 * Push handling for the service worker. Workbox generates the main worker
 * (caching); this file is pulled into it with importScripts (vite.config.ts),
 * so it is plain JavaScript that runs in the service worker scope.
 *
 * The payload shape is set by the API: { title, body, url, tag }
 * (apps/api/internal/service/reminder.go).
 */

self.addEventListener('push', (event) => {
  let data = {};
  try {
    data = event.data ? event.data.json() : {};
  } catch {
    data = { title: event.data ? event.data.text() : 'Habit Shaper' };
  }

  event.waitUntil(
    self.registration.showNotification(data.title || 'Habit Shaper', {
      body: data.body || '',
      icon: '/icons/icon-192.png',
      badge: '/icons/icon-192.png',
      // One reminder slot on the lock screen: a newer reminder replaces an
      // unread older one instead of stacking.
      tag: data.tag || 'reminder',
      renotify: true,
      data: { url: data.url || '/' },
    }),
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const target = new URL(event.notification.data?.url || '/', self.location.origin).href;

  // Focus an open window of the app if there is one, instead of opening a
  // second copy; navigate it to the habit the reminder is about.
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windows) => {
      for (const client of windows) {
        if (new URL(client.url).origin === self.location.origin && 'focus' in client) {
          return client.focus().then((c) => (c && 'navigate' in c ? c.navigate(target) : c));
        }
      }
      return self.clients.openWindow(target);
    }),
  );
});
