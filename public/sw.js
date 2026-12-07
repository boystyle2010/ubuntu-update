/* Ubuntu Update — Service Worker (v3, safe with cookie auth) */
const CACHE = 'ubuntu-update-v3';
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

self.addEventListener('fetch', (e) => {
  if (e.request.method !== 'GET') return;
  const url = new URL(e.request.url);
  // Tuyệt đối không cache API, trang chính (/) hay trang đăng nhập (/login)
  if (url.pathname === '/' || url.pathname === '/login' || url.pathname.startsWith('/api/')) {
    return;
  }
  // Cache-first cho icon/manifest; Network-first cho /static/ để luôn nhận bản mới
  if (url.pathname.startsWith('/static/')) {
    e.respondWith(
      fetch(e.request).then((res) => {
        if (res.ok) {
          const copy = res.clone();
          caches.open(CACHE).then((c) => c.put(e.request, copy)).catch(() => {});
        }
        return res;
      }).catch(() => caches.match(e.request))
    );
    return;
  }
  e.respondWith(
    caches.match(e.request).then((hit) => hit || fetch(e.request))
  );
});
