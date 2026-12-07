# Icons

Icon SVG của các app KHÔNG còn để rời rạc ở đây nữa — tất cả đã tích hợp
sẵn vào giao diện trong `static/js/icons.js` (1 file, 43 icon app + 14 icon UI
+ 2 cờ ngôn ngữ SVG). Muốn thêm/sửa icon, sửa `static/js/icons.js` là xong,
không cần thêm file mới.

Chỉ còn lại file PNG ở đây, vì PWA / CasaOS bắt buộc cần file PNG thật:
- `icon-192.png`, `icon-512.png`, `icon-512-maskable.png` — icon chính của app
  cho PWA (manifest) và CasaOS (x-casaos.icon qua jsDelivr).
- Vẽ lại PNG bằng: `python3 tools/make_png_icons.py`
