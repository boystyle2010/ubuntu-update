# Icons

The app icons' SVGs are NO longer kept as loose files here — they are all built
into the UI in `static/js/icons.js` (1 file, 43 app icons + 14 UI icons
+ 2 SVG language flags). To add/edit an icon, just edit `static/js/icons.js`,
no new file needed.

Only the PNG files remain here, because PWA / CasaOS require real PNG files:
- `icon-192.png`, `icon-512.png`, `icon-512-maskable.png` — the app's main icon
  for PWA (manifest) and CasaOS (x-casaos.icon via jsDelivr).
- Redraw the PNGs with: `go run tools/make_png_icons.go`
