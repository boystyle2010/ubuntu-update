// Command make_png_icons draws the 192/512 PNG icons for the PWA — a custom
// design (NOT a copy of AppManager/OmniDrive, only learning from professional
// icon techniques: soft light, soft drop shadows, top edge light, harmonious
// colors). Pure Go standard library only — no PIL, no external dependencies.
//
// Principles for a "premium" icon (unlike the crude earlier version):
//   - The OUTER halo must be very soft: low alpha (~48), very large blur —
//     no more hard bright ring around the icon.
//   - Ambient light: a very faint white glow at the top, large blur — adds
//     depth while the background stays solid (no background gradient).
//   - Each card has a SOFT drop shadow (blur) + a fading light at the top
//     edge — creates a real sense of depth, no longer flat.
//   - The top orange layer: a VERY SUBTLE vertical gradient
//     (#ffa25e -> #ff7a2f) + a soft orange halo behind it, a thinner arrow
//     with a soft shadow.
//
// Background: solid #1e0f3d. 3 stacked glass cards + a white update arrow.
// The accent color in the UI (inline SVG) uses var(--accent), so it follows
// theme_color in Settings; the PNG uses the default orange.
//
// Anti-aliasing: the icon is drawn at 4x supersampling (2048px) and then
// downscaled with a 4x4 box average. PIL's ImageDraw does not antialias;
// drawing large and averaging down is what makes rounded corners, diagonals
// and the arrow as smooth as vectors. Blurs are 3-pass box blurs, which
// closely approximate a Gaussian blur.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime"
)

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// inRoundedRect reports whether the point (px, py) lies inside the rounded
// rectangle [x0,y0,x1,y1] with corner radius rad.
func inRoundedRect(px, py, x0, y0, x1, y1, rad float64) bool {
	if px < x0 || px >= x1 || py < y0 || py >= y1 {
		return false
	}
	cx := clampF(px, x0+rad, x1-rad)
	cy := clampF(py, y0+rad, y1-rad)
	dx, dy := px-cx, py-cy
	return dx*dx+dy*dy <= rad*rad
}

// fillRoundedRect paints a solid rounded rectangle onto img.
func fillRoundedRect(img *image.NRGBA, x0, y0, x1, y1, rad float64, c color.NRGBA) {
	b := img.Bounds()
	xLo := int(math.Max(float64(b.Min.X), math.Floor(x0)))
	xHi := int(math.Min(float64(b.Max.X), math.Ceil(x1)))
	yLo := int(math.Max(float64(b.Min.Y), math.Floor(y0)))
	yHi := int(math.Min(float64(b.Max.Y), math.Ceil(y1)))
	for y := yLo; y < yHi; y++ {
		for x := xLo; x < xHi; x++ {
			if inRoundedRect(float64(x)+0.5, float64(y)+0.5, x0, y0, x1, y1, rad) {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}

// fillEllipse paints a solid ellipse onto img.
func fillEllipse(img *image.NRGBA, cx, cy, rx, ry float64, c color.NRGBA) {
	b := img.Bounds()
	xLo := int(math.Max(float64(b.Min.X), math.Floor(cx-rx)))
	xHi := int(math.Min(float64(b.Max.X), math.Ceil(cx+rx)))
	yLo := int(math.Max(float64(b.Min.Y), math.Floor(cy-ry)))
	yHi := int(math.Min(float64(b.Max.Y), math.Ceil(cy+ry)))
	for y := yLo; y < yHi; y++ {
		for x := xLo; x < xHi; x++ {
			dx := (float64(x) + 0.5 - cx) / rx
			dy := (float64(y) + 0.5 - cy) / ry
			if dx*dx+dy*dy <= 1 {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}

// fillPolygon paints a solid simple polygon (even-odd scanline fill).
func fillPolygon(img *image.NRGBA, pts [][2]float64, c color.NRGBA) {
	b := img.Bounds()
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts {
		minY = math.Min(minY, p[1])
		maxY = math.Max(maxY, p[1])
	}
	yLo := int(math.Max(float64(b.Min.Y), math.Floor(minY)))
	yHi := int(math.Min(float64(b.Max.Y), math.Ceil(maxY)))
	n := len(pts)
	for y := yLo; y < yHi; y++ {
		yc := float64(y) + 0.5
		var xs []float64
		for i := 0; i < n; i++ {
			x1, y1 := pts[i][0], pts[i][1]
			x2, y2 := pts[(i+1)%n][0], pts[(i+1)%n][1]
			if (y1 <= yc && y2 > yc) || (y2 <= yc && y1 > yc) {
				t := (yc - y1) / (y2 - y1)
				xs = append(xs, x1+t*(x2-x1))
			}
		}
		// Insertion sort (few intersections).
		for i := 1; i < len(xs); i++ {
			for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
				xs[j], xs[j-1] = xs[j-1], xs[j]
			}
		}
		for i := 0; i+1 < len(xs); i += 2 {
			xLo := int(math.Max(float64(b.Min.X), math.Ceil(xs[i]-0.5)))
			xHi := int(math.Min(float64(b.Max.X), math.Ceil(xs[i+1]-0.5)))
			for x := xLo; x < xHi; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}

// over composites src over dst (source-over, standard library handles NRGBA).
func over(dst, src *image.NRGBA) {
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Over)
}

// boxBlurOnce applies one separable box blur of the given radius to img and
// returns a new image. Each channel (R, G, B, A) is blurred independently,
// exactly like PIL's GaussianBlur — transparent pixels contribute (0,0,0,0),
// so a colored glow fades toward a darker tone at its fringe instead of
// keeping full saturation. That is the look the current icon design has.
func boxBlurOnce(src *image.NRGBA, radius int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	// Channels as uint32 (0..255 each), blurred independently.
	pr := make([]uint32, w*h)
	pg := make([]uint32, w*h)
	pb := make([]uint32, w*h)
	pa := make([]uint32, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*src.Stride + x*4
			pr[y*w+x] = uint32(src.Pix[i])
			pg[y*w+x] = uint32(src.Pix[i+1])
			pb[y*w+x] = uint32(src.Pix[i+2])
			pa[y*w+x] = uint32(src.Pix[i+3])
		}
	}
	blur1D := func(in []uint32, stride, n int) []uint32 {
		// in is a set of n/stride rows of length stride; blur along the row.
		out := make([]uint32, len(in))
		win := 2*radius + 1
		for base := 0; base < len(in); base += stride {
			// Signed running sum: the slide step subtracts, which would
			// underflow an unsigned sum and corrupt the blur.
			var sum int
			for k := -radius; k <= radius; k++ {
				idx := base + clampInt(0+k, 0, stride-1)
				sum += int(in[idx])
			}
			for x := 0; x < stride; x++ {
				out[base+x] = uint32(sum / win)
				// Slide the window by one: drop e(x-radius), add e(x+radius+1).
				outIdx := clampInt(x-radius, 0, stride-1)
				inIdx := clampInt(x+radius+1, 0, stride-1)
				sum += int(in[base+inIdx]) - int(in[base+outIdx])
			}
		}
		return out
	}
	// Horizontal pass (rows of length w).
	hr := blur1D(pr, w, w*h)
	hg := blur1D(pg, w, w*h)
	hb := blur1D(pb, w, w*h)
	ha := blur1D(pa, w, w*h)
	// Vertical pass: transpose (rows <-> columns), blur the rows, transpose
	// back. transpose(in, rows, cols) turns a rows x cols matrix into cols x rows.
	transpose := func(in []uint32, rows, cols int) []uint32 {
		out := make([]uint32, len(in))
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				out[x*rows+y] = in[y*cols+x]
			}
		}
		return out
	}
	vr := transpose(blur1D(transpose(hr, h, w), h, w*h), w, h)
	vg := transpose(blur1D(transpose(hg, h, w), h, w*h), w, h)
	vb := transpose(blur1D(transpose(hb, h, w), h, w*h), w, h)
	va := transpose(blur1D(transpose(ha, h, w), h, w*h), w, h)

	dst := image.NewNRGBA(b)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*w + x
			o := y*dst.Stride + x*4
			dst.Pix[o] = uint8(vr[i])
			dst.Pix[o+1] = uint8(vg[i])
			dst.Pix[o+2] = uint8(vb[i])
			dst.Pix[o+3] = uint8(va[i])
		}
	}
	return dst
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// gaussianBlur approximates a Gaussian blur with stddev sigma using 3 box
// blurs (each box half-width = sigma, total variance ~ sigma^2).
func gaussianBlur(src *image.NRGBA, sigma int) *image.NRGBA {
	if sigma <= 0 {
		return src
	}
	out := src
	for i := 0; i < 3; i++ {
		out = boxBlurOnce(out, sigma)
	}
	return out
}

// softGlow draws a blurred rounded rectangle (halo / soft shadow) onto img.
func softGlow(img *image.NRGBA, x0, y0, x1, y1, rad float64, c color.NRGBA, blur int) {
	b := img.Bounds()
	ov := image.NewNRGBA(b)
	fillRoundedRect(ov, x0, y0, x1, y1, rad, c)
	ov = gaussianBlur(ov, blur)
	over(img, ov)
}

// downscale4x averages each 4x4 block of src into one output pixel
// (box-average downscale, the step that kills jagged edges).
func downscale4x(src *image.NRGBA, outSize int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, outSize, outSize))
	for oy := 0; oy < outSize; oy++ {
		for ox := 0; ox < outSize; ox++ {
			var sumR, sumG, sumB, sumA uint32
			for dy := 0; dy < 4; dy++ {
				for dx := 0; dx < 4; dx++ {
					i := (oy*4+dy)*src.Stride + (ox*4+dx)*4
					a := uint32(src.Pix[i+3])
					sumA += a
					sumR += uint32(src.Pix[i]) * a
					sumG += uint32(src.Pix[i+1]) * a
					sumB += uint32(src.Pix[i+2]) * a
				}
			}
			o := oy*dst.Stride + ox*4
			if sumA == 0 {
				dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = 0, 0, 0, 0
				continue
			}
			dst.Pix[o] = uint8(sumR / sumA)
			dst.Pix[o+1] = uint8(sumG / sumA)
			dst.Pix[o+2] = uint8(sumB / sumA)
			dst.Pix[o+3] = uint8(sumA / 16)
		}
	}
	return dst
}

func drawIcon(size int, maskable bool) *image.NRGBA {
	// 4x supersampling: draw at 2048px, downscale at the end.
	orig := size
	size = size * 4
	R := float64(size)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	pad := 0.08 * R
	if maskable {
		pad = 0
	}
	r := 0.22 * R
	if maskable {
		r = 0
	}
	s := R / 512

	// --- Outer blue halo: low alpha, very large blur -> soft, no hard ring.
	softGlow(img, pad-0.015*R, pad-0.015*R, R-pad+0.015*R, R-pad+0.015*R, r,
		color.NRGBA{59, 130, 246, 48}, maxInt(8, int(0.06*R)))

	// --- SOLID background #1e0f3d.
	bg := image.NewNRGBA(img.Bounds())
	fillRoundedRect(bg, pad, pad, R-pad, R-pad, r, color.NRGBA{30, 15, 61, 255})
	over(img, bg)

	// --- Ambient light: very faint white glow at the top (large blur),
	// clipped to the background rounded rectangle.
	light := image.NewNRGBA(img.Bounds())
	fillEllipse(light, 0.5*R, 0.05*R, 0.35*R, 0.30*R, color.NRGBA{255, 255, 255, 26})
	light = gaussianBlur(light, maxInt(10, int(0.09*R)))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if !inRoundedRect(float64(x)+0.5, float64(y)+0.5, pad, pad, R-pad, R-pad, r) {
				i := y*light.Stride + x*4
				light.Pix[i+3] = 0
			}
		}
	}
	over(img, light)

	x, w, h, rad := 116*s, 280*s, 92*s, 26*s
	type layer struct {
		y     float64
		alpha uint8 // 0 = orange layer
	}
	layers := []layer{{300 * s, 55}, {228 * s, 100}, {156 * s, 0}}

	// --- SOFT drop shadow under each card (blur, moderate alpha).
	for _, l := range layers {
		softGlow(img, x, l.y+10*s, x+w, l.y+h+10*s, rad,
			color.NRGBA{0, 0, 0, 55}, maxInt(5, int(0.022*R)))
	}

	// --- Soft orange halo behind the top layer (large blur, low alpha).
	yTop := 156 * s
	softGlow(img, x-4*s, yTop-4*s, x+w+4*s, yTop+h+4*s, rad,
		color.NRGBA{255, 122, 47, 70}, maxInt(6, int(0.04*R)))

	// --- Draw the card layers.
	for _, l := range layers {
		if l.alpha != 0 {
			ov := image.NewNRGBA(img.Bounds())
			fillRoundedRect(ov, x, l.y, x+w, l.y+h, rad, color.NRGBA{255, 255, 255, l.alpha})
			over(img, ov)
			continue
		}
		// Top card: very subtle vertical gradient #ffa25e -> #ff7a2f.
		ov := image.NewNRGBA(img.Bounds())
		top := [3]float64{255, 162, 94}
		bottom := [3]float64{255, 122, 47}
		yLo := int(math.Max(0, math.Floor(l.y)))
		yHi := int(math.Min(R, math.Ceil(l.y+h)))
		xLo := int(math.Max(0, math.Floor(x)))
		xHi := int(math.Min(R, math.Ceil(x+w)))
		for yy := yLo; yy < yHi; yy++ {
			t := (float64(yy) + 0.5 - l.y) / h
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			c := color.NRGBA{
				uint8(top[0] + (bottom[0]-top[0])*t),
				uint8(top[1] + (bottom[1]-top[1])*t),
				uint8(top[2] + (bottom[2]-top[2])*t),
				255,
			}
			for xx := xLo; xx < xHi; xx++ {
				if inRoundedRect(float64(xx)+0.5, float64(yy)+0.5, x, l.y, x+w, l.y+h, rad) {
					ov.SetNRGBA(xx, yy, c)
				}
			}
		}
		over(img, ov)
	}

	// --- Light fading out at the top edge of each layer (glow, no drawn lines).
	fadeH := math.Max(6, 16*s)
	for _, l := range layers {
		a0 := 35.0
		if l.alpha == 0 {
			a0 = 55
		}
		ov := image.NewNRGBA(img.Bounds())
		for yy := 0; yy < int(fadeH); yy++ {
			a := uint8(a0 * (1 - float64(yy)/fadeH))
			if a == 0 {
				continue
			}
			y := int(l.y) + yy
			if y < 0 || y >= size {
				continue
			}
			for xx := int(x); xx < int(x+w); xx++ {
				if inRoundedRect(float64(xx)+0.5, float64(y)+0.5, x, l.y, x+w, l.y+h, rad) {
					ov.SetNRGBA(xx, y, color.NRGBA{255, 255, 255, a})
				}
			}
		}
		over(img, ov)
	}

	// --- White arrow: soft shadow first, then the solid polygon.
	cx, cy := R/2, 202*s
	ax, dy := 28*s, 30*s
	halfShaft := 12 * s
	arrow := [][2]float64{
		{cx, cy - dy}, {cx + ax, cy}, {cx + halfShaft, cy},
		{cx + halfShaft, cy + dy}, {cx - halfShaft, cy + dy},
		{cx - halfShaft, cy}, {cx - ax, cy},
	}
	off := math.Max(2, 3*s)
	sh := image.NewNRGBA(img.Bounds())
	shadowPts := make([][2]float64, len(arrow))
	for i, p := range arrow {
		shadowPts[i] = [2]float64{p[0], p[1] + off}
	}
	fillPolygon(sh, shadowPts, color.NRGBA{120, 40, 0, 60})
	sh = gaussianBlur(sh, maxInt(2, int(0.006*R)))
	over(img, sh)
	ov := image.NewNRGBA(img.Bounds())
	fillPolygon(ov, arrow, color.NRGBA{255, 255, 255, 255})
	over(img, ov)

	// Downscale to the real size with a 4x4 box average (removes jagged edges).
	return downscale4x(img, orig)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func main() {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		fmt.Fprintln(os.Stderr, "cannot locate source file")
		os.Exit(1)
	}
	outDir := filepath.Join(filepath.Dir(filepath.Dir(file)), "icons")
	if err := os.MkdirAll(outDir, 0755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, job := range []struct {
		name     string
		size     int
		maskable bool
	}{
		{"icon-192.png", 192, false},
		{"icon-512.png", 512, false},
		{"icon-512-maskable.png", 512, true},
	} {
		f, err := os.Create(filepath.Join(outDir, job.name))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := png.Encode(f, drawIcon(job.size, job.maskable)); err != nil {
			f.Close()
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		f.Close()
		fmt.Println("wrote", job.name, job.size)
	}
}
