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

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func inRoundedRect(px, py, x0, y0, x1, y1, rad float64) bool {
	if px < x0 || px >= x1 || py < y0 || py >= y1 {
		return false
	}
	cx := clampF(px, x0+rad, x1-rad)
	cy := clampF(py, y0+rad, y1-rad)
	dx, dy := px-cx, py-cy
	return dx*dx+dy*dy <= rad*rad
}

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

func fillRoundedRectGrad(img *image.NRGBA, x0, y0, x1, y1, rad float64, top, bot color.NRGBA) {
	b := img.Bounds()
	xLo := int(math.Max(float64(b.Min.X), math.Floor(x0)))
	xHi := int(math.Min(float64(b.Max.X), math.Ceil(x1)))
	yLo := int(math.Max(float64(b.Min.Y), math.Floor(y0)))
	yHi := int(math.Min(float64(b.Max.Y), math.Ceil(y1)))
	h := math.Max(1, y1-y0)
	for y := yLo; y < yHi; y++ {
		t := clampF((float64(y)+0.5-y0)/h, 0, 1)
		c := color.NRGBA{
			R: uint8(float64(top.R) + (float64(bot.R)-float64(top.R))*t),
			G: uint8(float64(top.G) + (float64(bot.G)-float64(top.G))*t),
			B: uint8(float64(top.B) + (float64(bot.B)-float64(top.B))*t),
			A: uint8(float64(top.A) + (float64(bot.A)-float64(top.A))*t),
		}
		for x := xLo; x < xHi; x++ {
			if inRoundedRect(float64(x)+0.5, float64(y)+0.5, x0, y0, x1, y1, rad) {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}

func strokeRoundedRect(img *image.NRGBA, x0, y0, x1, y1, rad, width float64, c color.NRGBA) {
	b := img.Bounds()
	xLo := int(math.Max(float64(b.Min.X), math.Floor(x0)))
	xHi := int(math.Min(float64(b.Max.X), math.Ceil(x1)))
	yLo := int(math.Max(float64(b.Min.Y), math.Floor(y0)))
	yHi := int(math.Min(float64(b.Max.Y), math.Ceil(y1)))
	inRad := math.Max(0, rad-width)
	for y := yLo; y < yHi; y++ {
		py := float64(y) + 0.5
		for x := xLo; x < xHi; x++ {
			px := float64(x) + 0.5
			if inRoundedRect(px, py, x0, y0, x1, y1, rad) &&
				!inRoundedRect(px, py, x0+width, y0+width, x1-width, y1-width, inRad) {
				img.SetNRGBA(x, y, c)
			}
		}
	}
}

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

func over(dst, src *image.NRGBA) {
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Over)
}

func boxBlurOnce(src *image.NRGBA, radius int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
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
	blur1D := func(in []uint32, stride int) []uint32 {
		out := make([]uint32, len(in))
		win := 2*radius + 1
		for base := 0; base < len(in); base += stride {
			var sum int
			for k := -radius; k <= radius; k++ {
				sum += int(in[base+clampInt(k, 0, stride-1)])
			}
			for x := 0; x < stride; x++ {
				out[base+x] = uint32(sum / win)
				outIdx := clampInt(x-radius, 0, stride-1)
				inIdx := clampInt(x+radius+1, 0, stride-1)
				sum += int(in[base+inIdx]) - int(in[base+outIdx])
			}
		}
		return out
	}
	transpose := func(in []uint32, rows, cols int) []uint32 {
		out := make([]uint32, len(in))
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				out[x*rows+y] = in[y*cols+x]
			}
		}
		return out
	}
	hr, hg, hb, ha := blur1D(pr, w), blur1D(pg, w), blur1D(pb, w), blur1D(pa, w)
	vr := transpose(blur1D(transpose(hr, h, w), h), w, h)
	vg := transpose(blur1D(transpose(hg, h, w), h), w, h)
	vb := transpose(blur1D(transpose(hb, h, w), h), w, h)
	va := transpose(blur1D(transpose(ha, h, w), h), w, h)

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

func softGlow(img *image.NRGBA, x0, y0, x1, y1, rad float64, c color.NRGBA, blur int) {
	ov := image.NewNRGBA(img.Bounds())
	fillRoundedRect(ov, x0, y0, x1, y1, rad, c)
	ov = gaussianBlur(ov, blur)
	over(img, ov)
}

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
	orig := size
	size = size * 4
	R := float64(size)
	s := R / 512.0
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	pad := 28 * s
	radBg := 112 * s
	if maskable {
		pad = 0
		radBg = 0
	}

	// 1. Nền iOS Dark Indigo -> Deep Midnight Gradient
	bg := image.NewNRGBA(img.Bounds())
	fillRoundedRectGrad(bg, pad, pad, R-pad, R-pad, radBg,
		color.NRGBA{43, 22, 88, 255},
		color.NRGBA{14, 10, 36, 255},
	)
	over(img, bg)

	// 2. Ambient glow trên đỉnh & ánh sáng xanh lam mềm ở góc
	amb := image.NewNRGBA(img.Bounds())
	fillEllipse(amb, 0.5*R, 0.10*R, 0.42*R, 0.28*R, color.NRGBA{139, 92, 246, 52})
	fillEllipse(amb, 0.82*R, 0.85*R, 0.36*R, 0.32*R, color.NRGBA{56, 189, 248, 34})
	amb = gaussianBlur(amb, maxInt(10, int(0.08*R)))
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			if !inRoundedRect(float64(x)+0.5, float64(y)+0.5, pad, pad, R-pad, R-pad, radBg) {
				amb.Pix[y*amb.Stride+x*4+3] = 0
			}
		}
	}
	over(img, amb)

	// Viền kính mảnh quanh icon (chỉ áp dụng cho icon thường)
	if !maskable {
		rim := image.NewNRGBA(img.Bounds())
		strokeRoundedRect(rim, pad, pad, R-pad, R-pad, radBg, 3.5*s, color.NRGBA{255, 255, 255, 42})
		over(img, rim)
	}

	// 3. Hiệu ứng 3 thẻ kính xếp lớp (Stacked Deck - thu gọn dần chiều rộng để tạo chiều sâu 3D)
	// Thẻ đáy (xa nhất, hẹp nhất)
	c3w, c3h, c3y, c3r := 216*s, 96*s, 294*s, 28*s
	c3x := (R - c3w) / 2
	softGlow(img, c3x, c3y+10*s, c3x+c3w, c3y+c3h+10*s, c3r, color.NRGBA{0, 0, 0, 70}, maxInt(5, int(0.02*R)))
	c3 := image.NewNRGBA(img.Bounds())
	fillRoundedRectGrad(c3, c3x, c3y, c3x+c3w, c3y+c3h, c3r,
		color.NRGBA{255, 255, 255, 42}, color.NRGBA{255, 255, 255, 24})
	strokeRoundedRect(c3, c3x, c3y, c3x+c3w, c3y+c3h, c3r, 2.2*s, color.NRGBA{255, 255, 255, 48})
	over(img, c3)

	// Thẻ giữa (vừa)
	c2w, c2h, c2y, c2r := 260*s, 108*s, 232*s, 30*s
	c2x := (R - c2w) / 2
	softGlow(img, c2x, c2y+12*s, c2x+c2w, c2y+c2h+12*s, c2r, color.NRGBA{0, 0, 0, 85}, maxInt(6, int(0.022*R)))
	c2 := image.NewNRGBA(img.Bounds())
	fillRoundedRectGrad(c2, c2x, c2y, c2x+c2w, c2y+c2h, c2r,
		color.NRGBA{255, 255, 255, 76}, color.NRGBA{255, 255, 255, 44})
	strokeRoundedRect(c2, c2x, c2y, c2x+c2w, c2y+c2h, c2r, 2.5*s, color.NRGBA{255, 255, 255, 78})
	over(img, c2)

	// Thẻ chính trên cùng (Cam Ubuntu Liquid Glass + hào quang ấm)
	c1w, c1h, c1y, c1r := 304*s, 134*s, 136*s, 34*s
	c1x := (R - c1w) / 2
	// Hào quang cam phía sau thẻ chính
	softGlow(img, c1x-6*s, c1y-4*s, c1x+c1w+6*s, c1y+c1h+14*s, c1r,
		color.NRGBA{255, 110, 42, 95}, maxInt(8, int(0.045*R)))
	// Bóng đổ mềm dưới thẻ chính
	softGlow(img, c1x+4*s, c1y+16*s, c1x+c1w-4*s, c1y+c1h+16*s, c1r,
		color.NRGBA{0, 0, 0, 95}, maxInt(6, int(0.024*R)))

	c1 := image.NewNRGBA(img.Bounds())
	fillRoundedRectGrad(c1, c1x, c1y, c1x+c1w, c1y+c1h, c1r,
		color.NRGBA{255, 168, 76, 255}, color.NRGBA{244, 78, 36, 255})
	// Viền sáng specular quanh thẻ chính
	strokeRoundedRect(c1, c1x, c1y, c1x+c1w, c1y+c1h, c1r, 3*s, color.NRGBA{255, 255, 255, 110})
	over(img, c1)

	// Phản chiếu kính nhẹ nửa trên thẻ chính
	sheen := image.NewNRGBA(img.Bounds())
	fillRoundedRectGrad(sheen, c1x+6*s, c1y+5*s, c1x+c1w-6*s, c1y+c1h*0.48, c1r-5*s,
		color.NRGBA{255, 255, 255, 72}, color.NRGBA{255, 255, 255, 0})
	over(img, sheen)

	// 4. Mũi tên cập nhật màu trắng tinh tế (có bóng mềm)
	cx := R / 2
	cy := c1y + c1h/2
	arrow := [][2]float64{
		{cx, cy - 36*s},
		{cx + 34*s, cy - 2*s},
		{cx + 15*s, cy - 2*s},
		{cx + 15*s, cy + 34*s},
		{cx - 15*s, cy + 34*s},
		{cx - 15*s, cy - 2*s},
		{cx - 34*s, cy - 2*s},
	}
	shPts := make([][2]float64, len(arrow))
	for i, p := range arrow {
		shPts[i] = [2]float64{p[0], p[1] + 5*s}
	}
	sh := image.NewNRGBA(img.Bounds())
	fillPolygon(sh, shPts, color.NRGBA{140, 35, 0, 85})
	sh = gaussianBlur(sh, maxInt(3, int(0.008*R)))
	over(img, sh)

	ar := image.NewNRGBA(img.Bounds())
	fillPolygon(ar, arrow, color.NRGBA{255, 255, 255, 255})
	over(img, ar)

	return downscale4x(img, orig)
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
