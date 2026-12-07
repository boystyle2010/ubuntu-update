#!/usr/bin/env python3
"""Vẽ icon PNG 192/512 cho PWA — thiết kế riêng (KHÔNG copy AppManager/
OmniDrive, chỉ học cách làm icon chuyên nghiệp: ánh sáng mềm, bóng đổ
mềm, viền sáng trên, màu hài hòa).

Nguyên tắc làm cho icon "xịn" (khác bản thô trước):
- Hào quang NGOÀI phải mềm hẳn: alpha thấp (~45), blur rất lớn — không
  còn vòng sáng cứng viền quanh icon.
- Ánh sáng môi trường: quầng sáng trắng rất mờ ở phía trên, blur lớn —
  tạo chiều sâu mà nền vẫn đặc (không dùng gradient nền).
- Mỗi lớp thẻ có bóng đổ MỀM (blur) + viền sáng mỏng ở mép trên — tạo
  cảm giác nổi khối thật, không còn phẳng.
- Lớp cam trên cùng: chuyển màu dọc RẤT NHẸ (#ffa25e -> #ff7a2f) + hào
  quang cam mềm phía sau, mũi tên mảnh hơn và có bóng mềm.
Nền: #1e0f3d đặc. 3 lớp thẻ kính xếp chồng + mũi tên cập nhật trắng.
Màu accent trong UI (SVG inline) dùng var(--accent) nên đổi theo
theme_color trong Cài đặt; PNG dùng màu cam mặc định."""
from PIL import Image, ImageDraw, ImageFilter
import os

OUT = os.path.join(os.path.dirname(__file__), "..", "icons")


def soft_glow(img, box, radius, color, blur, size):
    """Vẽ 1 hình chữ nhật bo góc mờ (hào quang / bóng mềm) lên img."""
    ov = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    od = ImageDraw.Draw(ov)
    od.rounded_rectangle(box, radius=radius, fill=color)
    ov = ov.filter(ImageFilter.GaussianBlur(radius=blur))
    return Image.alpha_composite(img, ov)


def vgrad_tile(w, h, rad, top, bottom):
    """Thẻ chữ nhật bo góc, chuyển màu dọc rất nhẹ trên -> dưới."""
    tile = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    td = ImageDraw.Draw(tile)
    for yy in range(h):
        t = yy / max(1, h - 1)
        c = tuple(int(top[i] + (bottom[i] - top[i]) * t) for i in range(3))
        td.line([(0, yy), (w, yy)], fill=c + (255,))
    mask = Image.new("L", (w, h), 0)
    ImageDraw.Draw(mask).rounded_rectangle([0, 0, w, h], radius=rad, fill=255)
    out = Image.new("RGBA", (w, h), (0, 0, 0, 0))
    out.paste(tile, (0, 0), mask)
    return out


def draw_icon(size, maskable=False):
    # Supersampling 4x: vẽ ở 2048px rồi thu nhỏ bằng LANCZOS — khử răng cưa.
    # PIL ImageDraw không khử răng cưa; vẽ to rồi thu nhỏ là cách chuẩn
    # để cạnh bo, đường chéo và mũi tên mịn như vector.
    orig = size
    size = size * 4
    img = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    pad = int(size * 0.08) if not maskable else 0
    r = int(size * 0.22) if not maskable else 0
    s = size / 512

    # --- Hào quang xanh NGOÀI: alpha thấp, blur rất lớn -> mềm, không vòng cứng
    glow_box = [pad - int(0.015 * size), pad - int(0.015 * size),
                size - pad + int(0.015 * size), size - pad + int(0.015 * size)]
    img = soft_glow(img, glow_box, r, (59, 130, 246, 48),
                    max(8, int(0.06 * size)), size)

    # --- Nền ĐẶC #1e0f3d
    bg = Image.new("RGBA", (size, size), (30, 15, 61, 255))
    mask = Image.new("L", (size, size), 0)
    ImageDraw.Draw(mask).rounded_rectangle(
        [pad, pad, size - pad, size - pad], radius=r, fill=255)
    img.paste(bg, (0, 0), mask)

    # --- Ánh sáng môi trường: quầng trắng rất mờ phía trên (blur lớn)
    light = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    ld = ImageDraw.Draw(light)
    ld.ellipse([int(0.15 * size), int(-0.25 * size),
                int(0.85 * size), int(0.35 * size)],
               fill=(255, 255, 255, 26))
    light = light.filter(ImageFilter.GaussianBlur(radius=max(10, int(0.09 * size))))
    tmp = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    tmp.paste(light, (0, 0), mask)  # chỉ giữ phần trong nền
    img = Image.alpha_composite(img, tmp)

    x, w, h, rad = int(116 * s), int(280 * s), int(92 * s), int(26 * s)
    layers = [(300, 55), (228, 100), (156, None)]  # None = lớp cam

    # --- Bóng đổ MỀM dưới từng lớp thẻ (blur, alpha vừa)
    for y0, _ in layers:
        y = int(y0 * s)
        img = soft_glow(img, [x, y + int(10 * s), x + w, y + h + int(10 * s)],
                        rad, (0, 0, 0, 55), max(5, int(0.022 * size)), size)

    # --- Hào quang cam mềm sau lớp trên cùng (blur lớn, alpha thấp)
    y_top = int(156 * s)
    img = soft_glow(img, [x - int(4 * s), y_top - int(4 * s),
                          x + w + int(4 * s), y_top + h + int(4 * s)],
                    rad, (255, 122, 47, 70), max(6, int(0.04 * size)), size)

    # --- Vẽ các lớp thẻ
    for y0, alpha in layers:
        y = int(y0 * s)
        if alpha is not None:
            ov = Image.new("RGBA", (size, size), (0, 0, 0, 0))
            od = ImageDraw.Draw(ov)
            od.rounded_rectangle([x, y, x + w, y + h], radius=rad,
                                 fill=(255, 255, 255, alpha))
            img = Image.alpha_composite(img, ov)
        else:
            tile = vgrad_tile(w, h, rad, (255, 162, 94), (255, 122, 47))
            img.paste(tile, (x, y), tile)

    # --- Ánh sáng mờ dần ở mép trên mỗi lớp (quầng sáng, không kẻ vạch)
    fade_h = max(6, int(16 * s))
    for y0, alpha in layers:
        y = int(y0 * s)
        a0 = 55 if alpha is None else 35
        ov = Image.new("RGBA", (size, size), (0, 0, 0, 0))
        od = ImageDraw.Draw(ov)
        for yy in range(fade_h):
            a = int(a0 * (1 - yy / fade_h))
            od.line([(x, y + yy), (x + w, y + yy)], fill=(255, 255, 255, a))
        cmask = Image.new("L", (size, size), 0)
        ImageDraw.Draw(cmask).rounded_rectangle([x, y, x + w, y + h], radius=rad, fill=255)
        tmp = Image.new("RGBA", (size, size), (0, 0, 0, 0))
        tmp.paste(ov, (0, 0), cmask)
        img = Image.alpha_composite(img, tmp)
    d = ImageDraw.Draw(img, "RGBA")

    # --- Mũi tên trắng: bóng mềm trước, rồi nét chính mảnh hơn
    cx, cy = size // 2, int(202 * s)
    wline = max(4, int(size * 0.027))
    ax = int(28 * s)
    dy = int(30 * s)
    pts = [(cx, cy + dy), (cx, cy - dy), (cx - ax, cy), (cx, cy - dy),
           (cx + ax, cy)]
    # bóng: vẽ mũi tên tối lệch xuống 3px, mờ
    sh = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    sd = ImageDraw.Draw(sh)
    off = max(2, int(3 * s))
    shadow_arrow = [(x, y + off) for x, y in
                    [(cx, cy - dy), (cx + ax, cy), (cx + int(12 * s), cy),
                     (cx + int(12 * s), cy + dy), (cx - int(12 * s), cy + dy),
                     (cx - int(12 * s), cy), (cx - ax, cy)]]
    sd.polygon(shadow_arrow, fill=(120, 40, 0, 60))
    sh = sh.filter(ImageFilter.GaussianBlur(radius=max(2, int(0.006 * size))))
    img = Image.alpha_composite(img, sh)
    d = ImageDraw.Draw(img, "RGBA")
    # Mũi tên: vẽ bằng đa giác ĐẶC (không ghép 3 đường line) — góc nối kín,
    # không còn khe hở hay răng cưa ở đầu mũi tên.
    arrow = [(cx, cy - dy), (cx + ax, cy), (cx + int(12 * s), cy),
             (cx + int(12 * s), cy + dy), (cx - int(12 * s), cy + dy),
             (cx - int(12 * s), cy), (cx - ax, cy)]
    d.polygon(arrow, fill=(255, 255, 255, 255))
    # Thu nhỏ về kích thước thật bằng LANCZOS (khử răng cưa toàn icon)
    return img.resize((orig, orig), Image.LANCZOS)


os.makedirs(OUT, exist_ok=True)
for name, size, maskable in [("icon-192.png", 192, False), ("icon-512.png", 512, False), ("icon-512-maskable.png", 512, True)]:
    draw_icon(size, maskable).save(os.path.join(OUT, name))
    print("wrote", name, size)
