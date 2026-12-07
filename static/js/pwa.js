/* pwa.js — Thêm vào màn hình chính (tách khỏi index.html) */
const PWA_DISMISS_KEY = 'ubuntu-update-pwa-dismissed';
const PWA_DISMISS_DAYS = 7;
function isStandaloneMode() {
  return window.matchMedia('(display-mode: standalone)').matches
    || window.matchMedia('(display-mode: fullscreen)').matches
    || navigator.standalone === true;
}
function isPwaDismissed() {
  try {
    const raw = localStorage.getItem(PWA_DISMISS_KEY);
    if (!raw) return false;
    return Date.now() - parseInt(raw, 10) < PWA_DISMISS_DAYS * 24 * 60 * 60 * 1000;
  } catch { return false; }
}
function hidePWA(showAgainLink) {
  const bar = document.getElementById('pwaBar'); if (bar) bar.style.display = 'none';
  const hint = document.getElementById('pwaHint'); if (hint) hint.classList.add('hidden');
  const again = document.getElementById('pwaShowAgain');
  if (again) again.classList.toggle('hidden', !showAgainLink);
}
function dismissPWA() {
  try { localStorage.setItem(PWA_DISMISS_KEY, String(Date.now())); } catch {}
  hidePWA(true);
}
function showPWA() {
  try { localStorage.removeItem(PWA_DISMISS_KEY); } catch {}
  const bar = document.getElementById('pwaBar'); if (bar) bar.style.display = '';
  const again = document.getElementById('pwaShowAgain'); if (again) again.classList.add('hidden');
}
async function checkPWAInstalled() {
  if (isStandaloneMode()) { hidePWA(false); return true; }
  if (isPwaDismissed()) { hidePWA(true); return false; }
  try {
    if (navigator.getInstalledRelatedApps) {
      const apps = await navigator.getInstalledRelatedApps();
      if (apps && apps.length) { hidePWA(false); return true; }
    }
  } catch {}
  return false;
}
let deferredInstall = null;
window.addEventListener('beforeinstallprompt', (e) => {
  e.preventDefault();
  deferredInstall = e;
  const b = document.getElementById('btnInstall');
  if (b) b.textContent = t('install_app');
});
window.addEventListener('appinstalled', () => { deferredInstall = null; hidePWA(false); });
async function installPWA() {
  const isIOS = /iphone|ipad|ipod/i.test(navigator.userAgent);
  const isStandalone = window.matchMedia('(display-mode: standalone)').matches || navigator.standalone;
  if (isStandalone) { alert(t('install_app') + ' — OK'); return; }
  if (!window.isSecureContext && !isIOS) {
    alert('HTTP — PWA bị chặn. Trên iPhone: Chia sẻ → Thêm vào Màn hình chính. Trên Android/Chrome: cần HTTPS.');
    document.getElementById('pwaHint').classList.remove('hidden');
    return;
  }
  if (!('serviceWorker' in navigator)) {
    alert('Trình duyệt này không hỗ trợ Service Worker / PWA ở địa chỉ hiện tại.');
    document.getElementById('pwaHint').classList.remove('hidden');
    return;
  }
  if (deferredInstall) {
    deferredInstall.prompt();
    await deferredInstall.userChoice;
    deferredInstall = null;
    return;
  }
  document.getElementById('pwaHint').classList.remove('hidden');
  document.getElementById('pwaHint').scrollIntoView({ behavior: 'smooth', block: 'center' });
  if (!isIOS) alert('Trình duyệt chưa hiện nút cài đặt. Thử menu ⋮ → “Cài đặt ứng dụng” / “Install app”.');
}
if ('serviceWorker' in navigator) {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {});
  });
}
