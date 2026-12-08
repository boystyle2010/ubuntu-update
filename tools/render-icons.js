// Renders icons/icon.svg to the PNG icons used by the PWA manifest, iOS and CasaOS.
// Run from the repo root: node tools/render-icons.js (needs Playwright + Chromium).
const fs = require('fs');
const path = require('path');
const { chromium } = require('playwright');

const dir = path.join(__dirname, '..', 'icons');
const svg = fs.readFileSync(path.join(dir, 'icon.svg'), 'utf8');
const jobs = [
  { file: 'icon-512-maskable.png', size: 512, radius: 0 }, // full bleed: iOS / Android round it
  { file: 'icon-512.png', size: 512, radius: 0.225 },
  { file: 'icon-192.png', size: 192, radius: 0.225 },
];

(async () => {
  const browser = await chromium.launch();
  const page = await browser.newPage();
  for (const j of jobs) {
    const png = await page.evaluate(async ({ src, size, radius }) => {
      const img = new Image();
      img.src = 'data:image/svg+xml;base64,' + btoa(src);
      await img.decode();
      const c = document.createElement('canvas');
      c.width = c.height = size;
      const g = c.getContext('2d');
      if (radius) { g.beginPath(); g.roundRect(0, 0, size, size, size * radius); g.clip(); }
      g.drawImage(img, 0, 0, size, size);
      return c.toDataURL('image/png');
    }, { src: svg, size: j.size, radius: j.radius });
    fs.writeFileSync(path.join(dir, j.file), Buffer.from(png.split(',')[1], 'base64'));
    console.log('rendered', j.file);
  }
  await browser.close();
})();
