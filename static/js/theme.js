/* theme.js — runs in <head> before first paint (dashboard + login).
   The server renders the saved look on <html> (data-theme, data-corner, data-text,
   data-wallpaper, data-accent, data-blur, data-opacity). This file turns those
   into CSS variables, resolves theme "system" and keeps the status-bar colour in
   step. window.UU_LOOK(settings) re-applies a look live (Settings preview). */
(function () {
  var root = document.documentElement;
  var HEX = /^#[0-9a-f]{6}$/i;
  var mq = window.matchMedia ? matchMedia('(prefers-color-scheme: light)') : null;

  function isLight(theme) {
    return theme === 'light' || (theme === 'system' && !!(mq && mq.matches));
  }

  function setMeta(name, value) {
    var m = document.querySelector('meta[name="' + name + '"]');
    if (m) m.setAttribute('content', value);
  }

  function apply(s) {
    var theme = s.theme || 'system';
    var light = isLight(theme);
    root.dataset.theme = theme;
    root.classList.toggle('light', light);
    root.classList.toggle('dark', !light); // Tailwind dark: variant
    var accent = HEX.test(s.theme_color || '') ? s.theme_color : '#38bdf8';
    root.style.setProperty('--accent', accent);
    var blur = Math.max(0, Math.min(64, +s.glass_blur || 0));
    var op = Math.max(4, Math.min(30, +s.surface_opacity || 10));
    root.style.setProperty('--glass-blur', blur + 'px');
    root.style.setProperty('--glass-o', (op / 100).toFixed(3));
    root.dataset.corner = s.corner_style || 'rounded';
    root.dataset.text = s.text_size || 'default';
    root.dataset.wallpaper = s.wallpaper || 'aurora';
    if (s.pwa_zoom && window.HOS_ZOOM) window.HOS_ZOOM(s.pwa_zoom === 'on');
    // Same colours as wallpaperBase in ui.go and html[data-wallpaper] --base in app.css
    var BASES = { aurora: ['#090f1d', '#e5eef9'], midnight: ['#0a0f1c', '#e7eaf7'], sunset: ['#140b14', '#f9ecef'], forest: ['#07130f', '#e5f3ec'], graphite: ['#0d1016', '#eceff4'] };
    var pair = BASES[root.dataset.wallpaper] || BASES.aurora;
    var base = light ? pair[1] : pair[0];
    setMeta('theme-color', base);
    // Remember the resolved scheme so the server can pick the matching solid
    // status bar ("black" / "default") next time the page is rendered.
    try { document.cookie = 'uu_scheme=' + (light ? 'light' : 'dark') + '; path=/; max-age=31536000; samesite=lax'; } catch (e) {}
  }

  // Allow zoom (home-screen app): same snippet as the rest of the Home OS family, window.HOS_ZOOM
  /* Home-screen app: no pinch / double-tap / focus zoom unless Settings → Appearance → Allow zoom (settings.pwa_zoom, rendered as data-zoom). Same snippet as the rest of the Home OS family */(function(){var d=document.documentElement,vp=document.querySelector('meta[name="viewport"]');if(!vp)return;var orig=vp.content,base=orig.replace(/,\s*(maximum-scale|user-scalable)=[^,]*/g,''),pwa=false,on=null,st=function(e){e.preventDefault()},sp=function(e){if(e.scale!==undefined&&e.scale!==1)e.preventDefault()};try{pwa=!!(navigator.standalone||matchMedia('(display-mode: standalone)').matches)}catch(e){}window.HOS_ZOOM=function(allow){var b=pwa&&!allow;vp.setAttribute('content',b?base+', maximum-scale=1, user-scalable=no':(allow?base:orig));d.style.touchAction=b?'manipulation':'';if(b===on)return;on=b;var f=b?'addEventListener':'removeEventListener';document[f]('gesturestart',st,{passive:false});document[f]('gesturechange',st,{passive:false});document[f]('touchmove',sp,{passive:false})};var a=false;try{a=document.documentElement.dataset.zoom==='on'}catch(e){}window.HOS_ZOOM(a)})();

  window.UU_LOOK = apply;
  window.UU_IS_LIGHT = isLight;
  apply({
    theme: root.dataset.theme,
    theme_color: root.dataset.accent,
    glass_blur: root.dataset.blur,
    surface_opacity: root.dataset.opacity,
    corner_style: root.dataset.corner,
    text_size: root.dataset.text,
    wallpaper: root.dataset.wallpaper
  });
  if (mq && mq.addEventListener) {
    mq.addEventListener('change', function () {
      if (root.dataset.theme === 'system' && window.UU_CURRENT_LOOK) apply(window.UU_CURRENT_LOOK());
    });
  }
})();
