/* Ubuntu Update — Service Worker (PWA, offline shell) */
const CACHE = 'ubuntu-update-v2';
// NOTE: CORE used to contain '/' — the main page needs Basic Auth and returns
// 401, so caches.addAll() failed, the service worker never installed and the
// PWA broke. Fix: only cache public static files, never '/'.
// (v2: removed the deleted '/icons/app.svg' from the precache list.)
const CORE = ['/manifest.webmanifest', '/icons/icon-192.png', '/icons/icon-512.png'];

self.addEventListener('install', (e) => {
  e.waitUntil(caches.open(CACHE).then((c) => c.addAll(CORE)).catch(() => {}));
  self.skipWaiting();
});

self.addEventListener('activate', (e) => {
  e.waitUntil(caches.keys().then((keys) =>
    Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k)))
  ));
  self.clients.claim();
});

// API is always fetched fresh from the network; pages + icons are
// cache-first, so the shell still opens offline.
self.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url);
  if (url.pathname.startsWith('/api/')) return; // never cache the API
  e.respondWith(
    caches.match(e.request).then((hit) =>
      hit || fetch(e.request).then((res) => {
        // Only cache successful responses: a cached 401 (logged out) would
        // keep being served from cache even after logging in.
        if (res.ok) {
          const copy = res.clone();
          caches.open(CACHE).then((c) => c.put(e.request, copy)).catch(() => {});
        }
        return res;
      }).catch(() => caches.match('/manifest.webmanifest'))
    )
  );
});
