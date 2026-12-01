// Package imgutil holds pure-Go image helpers: resampling, saving and the
// stitching logic used by the scrolling screenshot feature.
package imgutil

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
)

// Clone returns a deep copy of src.
func Clone(src image.Image) *image.RGBA {
	bd := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, bd.Dx(), bd.Dy()))
	draw.Draw(dst, dst.Bounds(), src, bd.Min, draw.Src)
	return dst
}

// Crop copies a sub-rectangle into a new image.
func Crop(src *image.RGBA, r image.Rectangle) *image.RGBA {
	r = r.Intersect(src.Bounds())
	if r.Empty() {
		return image.NewRGBA(image.Rect(0, 0, 0, 0))
	}
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Bounds(), src, r.Min, draw.Src)
	return dst
}

// Resize scales src to w x h using bilinear sampling.
func Resize(src image.Image, w, h int) *image.RGBA {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw == 0 || sh == 0 {
		return dst
	}
	if sw == w && sh == h {
		draw.Draw(dst, dst.Bounds(), src, sb.Min, draw.Src)
		return dst
	}
	srgba, ok := src.(*image.RGBA)
	if !ok {
		srgba = Clone(src)
		sb = srgba.Bounds()
	}
	scaleX := float64(sw) / float64(w)
	scaleY := float64(sh) / float64(h)
	for y := 0; y < h; y++ {
		fy := (float64(y)+0.5)*scaleY - 0.5
		y0 := int(fy)
		if fy < 0 {
			y0 = 0
		}
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		wy := fy - float64(y0)
		if wy < 0 {
			wy = 0
		}
		for x := 0; x < w; x++ {
			fx := (float64(x)+0.5)*scaleX - 0.5
			x0 := int(fx)
			if fx < 0 {
				x0 = 0
			}
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			wx := fx - float64(x0)
			if wx < 0 {
				wx = 0
			}
			i00 := srgba.PixOffset(sb.Min.X+x0, sb.Min.Y+y0)
			i10 := srgba.PixOffset(sb.Min.X+x1, sb.Min.Y+y0)
			i01 := srgba.PixOffset(sb.Min.X+x0, sb.Min.Y+y1)
			i11 := srgba.PixOffset(sb.Min.X+x1, sb.Min.Y+y1)
			for k := 0; k < 3; k++ {
				top := float64(srgba.Pix[i00+k])*(1-wx) + float64(srgba.Pix[i10+k])*wx
				bot := float64(srgba.Pix[i01+k])*(1-wx) + float64(srgba.Pix[i11+k])*wx
				v := top*(1-wy) + bot*wy
				dst.Pix[dst.PixOffset(x, y)+k] = uint8(v + 0.5)
			}
			dst.Pix[dst.PixOffset(x, y)+3] = 255
		}
	}
	return dst
}

// ResizeNearest scales src with nearest-neighbour sampling. It is much faster
// than Resize and is used while the user is dragging a resize handle; a
// high-quality pass runs when the interaction ends.
func ResizeNearest(src image.Image, w, h int) *image.RGBA {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw == 0 || sh == 0 {
		return dst
	}
	srgba, ok := src.(*image.RGBA)
	if !ok {
		srgba = Clone(src)
		sb = srgba.Bounds()
	}
	xmap := make([]int, w)
	for x := 0; x < w; x++ {
		xmap[x] = sb.Min.X + x*sw/w
	}
	for y := 0; y < h; y++ {
		srow := srgba.PixOffset(sb.Min.X, sb.Min.Y+y*sh/h)
		drow := y * dst.Stride
		for x := 0; x < w; x++ {
			si := srow + (xmap[x]-sb.Min.X)*4
			di := drow + x*4
			dst.Pix[di] = srgba.Pix[si]
			dst.Pix[di+1] = srgba.Pix[si+1]
			dst.Pix[di+2] = srgba.Pix[si+2]
			dst.Pix[di+3] = 255
		}
	}
	return dst
}

// FitWithin scales src down so it fits inside maxW x maxH (never upscales).
func FitWithin(src image.Image, maxW, maxH int) *image.RGBA {
	bd := src.Bounds()
	w, h := bd.Dx(), bd.Dy()
	if w <= maxW && h <= maxH {
		return Clone(src)
	}
	sx := float64(maxW) / float64(w)
	sy := float64(maxH) / float64(h)
	s := sx
	if sy < s {
		s = sy
	}
	return Resize(src, int(float64(w)*s), int(float64(h)*s))
}

// SavePNG writes img to path, creating parent directories.
func SavePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(f, img); err != nil {
		return err
	}
	return f.Sync()
}

// FillRect paints a solid colour into an RGBA image.
func FillRect(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(dst.Bounds())
	if r.Empty() {
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		i := dst.PixOffset(r.Min.X, y)
		for x := r.Min.X; x < r.Max.X; x++ {
			dst.Pix[i] = c.R
			dst.Pix[i+1] = c.G
			dst.Pix[i+2] = c.B
			dst.Pix[i+3] = c.A
			i += 4
		}
	}
}

// AppendRows stacks b below a.
func AppendRows(a, b *image.RGBA) *image.RGBA {
	ab, bb := a.Bounds(), b.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, ab.Dx(), ab.Dy()+bb.Dy()))
	draw.Draw(out, image.Rect(0, 0, ab.Dx(), ab.Dy()), a, ab.Min, draw.Src)
	draw.Draw(out, image.Rect(0, ab.Dy(), ab.Dx(), ab.Dy()+bb.Dy()), b, bb.Min, draw.Src)
	return out
}
