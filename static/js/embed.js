/* embed.js — runs in <head> after theme.js. Inside Home OS (?embed=homeos&theme=
   dark|light&accent=%23hex&lang=vi|en, opened through Home OS's same-origin proxy)
   the page follows Home OS: light / dark, accent, glass and corner radius, shows a
   round "‹ Home OS" button and hides its scrollbars. The choice is kept in
   sessionStorage (uu_embed) so it survives the sign-in page. The app's own
   settings are never overwritten. */
(function () {
  var root = document.documentElement;
  var KEY = 'uu_embed';
  var framed = false;
  try { framed = window.self !== window.top; } catch (e) { framed = true; }
  var q = new URLSearchParams(location.search);
  var cfg = null;
  if (q.get('embed') === 'homeos') {
    cfg = { theme: q.get('theme'), accent: q.get('accent'), lang: q.get('lang') };
    try { sessionStorage.setItem(KEY, JSON.stringify(cfg)); } catch (e) {}
  } else if (framed) {
    try { cfg = JSON.parse(sessionStorage.getItem(KEY) || 'null'); } catch (e) { cfg = null; }
  }
  if (!cfg) return;
  if (cfg.theme !== 'light' && cfg.theme !== 'dark') cfg.theme = '';
  if (!/^#[0-9a-f]{6}$/i.test(cfg.accent || '')) cfg.accent = '';
  if (cfg.lang !== 'vi' && cfg.lang !== 'en') cfg.lang = '';
  window.UU_EMBED = cfg;
  root.classList.add('in-homeos');

  // Same-origin parent (Home OS through /proxy/): read its live look.
  function parentLook() {
    var out = {};
    if (!framed) return out; // opened directly: there is no Home OS page to follow
    try {
      var pr = window.parent.document.documentElement;
      var cs = window.parent.getComputedStyle(pr);
      var blur = parseFloat(cs.getPropertyValue('--glass-blur'));
      var op = parseFloat(cs.getPropertyValue('--glass-opacity'));
      var rad = parseFloat(cs.getPropertyValue('--radius-card'));
      if (!isNaN(blur)) out.glass_blur = Math.max(0, Math.min(64, Math.round(blur)));
      if (!isNaN(op)) out.surface_opacity = Math.max(4, Math.min(30, Math.round(op <= 1 ? op * 100 : op)));
      if (!isNaN(rad)) out.corner_style = rad >= 22 ? 'rounded' : rad <= 8 ? 'sharp' : 'squircle';
      var scheme = (cs.colorScheme || '').trim();
      if (scheme === 'light' || scheme === 'dark') out.theme = scheme;
      var acc = cs.getPropertyValue('--accent').trim();
      if (/^#[0-9a-f]{6}$/i.test(acc)) out.theme_color = acc.toLowerCase();
    } catch (e) { /* not same origin */ }
    return out;
  }

  var own = window.UU_LOOK;
  function overrides() {
    var o = {};
    if (cfg.theme) o.theme = cfg.theme;
    if (cfg.accent) o.theme_color = cfg.accent.toLowerCase();
    var p = parentLook();
    for (var k in p) o[k] = p[k];
    return o;
  }
  window.UU_LOOK = function (s) {
    var m = {}, k;
    for (k in (s || {})) m[k] = s[k];
    var o = overrides();
    for (k in o) m[k] = o[k];
    own(m);
  };
  window.UU_LOOK({
    theme: root.dataset.theme, theme_color: root.dataset.accent, glass_blur: root.dataset.blur,
    surface_opacity: root.dataset.opacity, corner_style: root.dataset.corner, text_size: root.dataset.text,
    wallpaper: root.dataset.wallpaper
  });
  // Only when framed: observing our own root (parent === self) would loop forever.
  if (framed) try {
    new window.parent.MutationObserver(function () {
      if (window.UU_CURRENT_LOOK) window.UU_LOOK(window.UU_CURRENT_LOOK());
    }).observe(window.parent.document.documentElement, { attributes: true, attributeFilter: ['style', 'class', 'data-theme'] });
  } catch (e) {}

  function post(type, extra) {
    try {
      var m = { type: type };
      for (var k in (extra || {})) m[k] = extra[k];
      window.parent.postMessage(m, location.origin);
    } catch (e) {}
  }
  window.UU_POST = post;
  window.leaveEmbed = function () { if (framed) post('homeos:close'); else history.back(); };
  document.addEventListener('DOMContentLoaded', function () { post('homeos:ready'); });
})();
if (!window.leaveEmbed) window.leaveEmbed = function () { history.back(); };
