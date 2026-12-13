/* splash.js — start screen (splash) like AppManager Pro / Home OS / OmniDrive.
   Once per launch (sessionStorage uu_sp), switch + Preview in Settings → Appearance
   (settings.splash, rendered on <html data-splash>). Never inside Home OS (it has its own
   opening) nor when the page comes from the back/forward cache. Closed when the first
   /api/status arrived (app.js calls UU_BOOT_DONE), at least 2 s so the animation plays;
   the CSS removes it after 7 s even if JS fails. CSS: static/css/splash.css. */
(function () {
  var de = document.documentElement;
  try {
    var nav = performance.getEntriesByType && performance.getEntriesByType('navigation')[0];
    var fromCache = nav && nav.type === 'back_forward';
    var embedded = !!window.UU_EMBED || window.parent !== window;
    if (!fromCache && !embedded && de.dataset.splash !== 'off' && !sessionStorage.getItem('uu_sp')) {
      sessionStorage.setItem('uu_sp', '1');
      de.classList.add('uu-splash');
    }
  } catch (e) {}
  var SPLASH_MIN = 2000;
  // Drawn piece by piece: blue glass tile, terminal window pops in, the prompt is traced
  // and the cursor blinks, then a green update badge rises with its arrow traced + a ping.
  window.UU_SPLASH_EL = function () {
    var sp = document.createElement('div');
    sp.className = 'uu-splash-scr'; sp.id = 'uuSplash'; sp.setAttribute('aria-hidden', 'true');
    sp.innerHTML = '<i class="sp-orb a"></i><i class="sp-orb b"></i><i class="sp-glow"></i>' +
      '<div class="sp-mark"><div class="sp-icon">' +
      '<svg class="sp-orbit" viewBox="0 0 160 160"><circle cx="80" cy="80" r="76" pathLength="100"/></svg>' +
      '<svg class="sp-tile" viewBox="0 0 120 120"><defs>' +
      '<radialGradient id="usp-t" cx=".32" cy=".3" r=".95"><stop offset="0" stop-color="#2f6bff"/><stop offset=".55" stop-color="#1a3fd6"/><stop offset="1" stop-color="#0d1f8f"/></radialGradient>' +
      '<linearGradient id="usp-h" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fff" stop-opacity=".34"/><stop offset=".5" stop-color="#fff" stop-opacity="0"/></linearGradient>' +
      '<linearGradient id="usp-w" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fff"/><stop offset="1" stop-color="#e3e9f4"/></linearGradient>' +
      '<linearGradient id="usp-g" x1=".2" y1="0" x2=".8" y2="1"><stop offset="0" stop-color="#5eead4"/><stop offset="1" stop-color="#10b981"/></linearGradient>' +
      '<filter id="usp-d" x="-30%" y="-30%" width="160%" height="170%"><feDropShadow dx="0" dy="3" stdDeviation="3" flood-color="#04103f" flood-opacity=".45"/></filter>' +
      '</defs><rect width="120" height="120" rx="28" fill="url(#usp-t)"/>' +
      '<rect width="120" height="60" rx="28" fill="url(#usp-h)"/><rect class="sp-edge" x=".75" y=".75" width="118.5" height="118.5" rx="27.3" fill="none"/>' +
      '<g filter="url(#usp-d)"><g class="sp-win"><rect x="18" y="24" width="78" height="62" rx="12" fill="url(#usp-w)"/>' +
      '<rect x="18" y="24" width="78" height="15" rx="7.5" fill="#dfe6f3"/>' +
      '<circle cx="28" cy="31.5" r="2.6" fill="#f97316"/><circle cx="36" cy="31.5" r="2.6" fill="#fbbf24"/><circle cx="44" cy="31.5" r="2.6" fill="#34d399"/>' +
      '<path class="sp-prompt" d="M30 51l9 7-9 7" fill="none" stroke="#1a3fd6" stroke-width="4.5" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/>' +
      '<rect class="sp-cursor" x="45" y="63" width="14" height="4.5" rx="2.25" fill="#1a3fd6"/></g>' +
      '<g class="sp-up"><circle cx="86" cy="82" r="20" fill="url(#usp-g)"/>' +
      '<path class="sp-arrow" d="M86 72v19M78.5 83.5L86 91l7.5-7.5" fill="none" stroke="#fff" stroke-width="4" stroke-linecap="round" stroke-linejoin="round" pathLength="1"/></g></g>' +
      '<circle class="sp-ping" cx="86" cy="82" r="20" fill="none"/></svg><i class="sp-shine"></i></div>' +
      '<div class="sp-word"><b>Ubuntu Update</b></div>' +
      '<div class="sp-tag">Keep your server up to date</div></div>';
    sp._t0 = performance.now();
    return sp;
  };
  function splashOut(sp, min) {
    if (sp._closing) return;
    sp._closing = true;
    setTimeout(function () {
      var ic = sp.querySelector('.sp-icon'), r = ic && ic.getBoundingClientRect();
      if (r) { sp.style.setProperty('--sp-x', (r.left + r.width / 2) + 'px'); sp.style.setProperty('--sp-y', (r.top + r.height / 2) + 'px'); }
      sp.classList.add('out');
      de.classList.add('uu-splash-out');
      setTimeout(function () {
        if (sp.parentNode) sp.parentNode.removeChild(sp);
        de.classList.remove('uu-splash', 'uu-splash-out');
      }, 1100);
    }, Math.max(0, sp._t0 + min - performance.now()));
  }
  // Settings → Appearance → Preview: plays the splash over the open page.
  window.UU_SPLASH_PREVIEW = function () {
    if (document.getElementById('uuSplash')) return;
    var sp = window.UU_SPLASH_EL();
    de.classList.add('uu-splash');
    document.body.appendChild(sp);
    splashOut(sp, 2600);
  };
  // First status loaded (app.js): close the splash.
  window.UU_BOOT_DONE = function () {
    var sp = document.getElementById('uuSplash');
    if (sp) splashOut(sp, SPLASH_MIN);
  };
})();
