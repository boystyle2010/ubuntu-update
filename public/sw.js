/* Ubuntu Update — Service Worker (PWA, offline shell) */
const CACHE = 'ubuntu-update-v1';
// LỖI CŨ: CORE từng chứa '/' — trang chính cần Basic Auth nên trả 401,
// caches.addAll() fail theo -> service worker không cài được -> PWA lỗi.
// Sửa: chỉ cache file tĩnh công khai, không cache '/' nữa.
const CORE = ['/manifest.webmanifest', '/icons/app.svg', '/icons/icon-192.png'];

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

// API luôn lấy mới từ mạng; trang + icon thì cache-first, rớt mạng vẫn mở được shell.
self.addEventListener('fetch', (e) => {
  const url = new URL(e.request.url);
  if (url.pathname.startsWith('/api/')) return; // không cache API
  e.respondWith(
    caches.match(e.request).then((hit) =>
      hit || fetch(e.request).then((res) => {
        const copy = res.clone();
        caches.open(CACHE).then((c) => c.put(e.request, copy)).catch(() => {});
        return res;
      }).catch(() => caches.match('/manifest.webmanifest'))
    )
  );
});
