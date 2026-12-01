package imgutil

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"unsafe"
)

// GifPalette is a fixed 6x7x6 colour cube plus a handful of greys. A fixed
// palette lets us quantize each frame on the fly (one byte per pixel) instead
// of keeping full RGBA frames in memory, and lets every frame share the same
// global colour table.
var GifPalette = buildGifPalette()

func buildGifPalette() color.Palette {
	p := make(color.Palette, 0, 256)
	for r := 0; r < 6; r++ {
		for g := 0; g < 7; g++ {
			for b := 0; b < 6; b++ {
				p = append(p, color.RGBA{
					R: uint8(r * 255 / 5),
					G: uint8(g * 255 / 6),
					B: uint8(b * 255 / 5),
					A: 255,
				})
			}
		}
	}
	// 4 extra greys round out the table and help with text.
	for i := 0; i < 4; i++ {
		v := uint8(20 + i*60)
		p = append(p, color.RGBA{R: v, G: v, B: v, A: 255})
	}
	return p
}

var (
	quantR [256]int
	quantG [256]int
	quantB [256]int
	compR  [256]uint8
	compG  [256]uint8
	compB  [256]uint8
)

func init() {
	for v := 0; v < 256; v++ {
		r := (v*5 + 127) / 255
		g := (v*6 + 127) / 255
		b := (v*5 + 127) / 255
		quantR[v], quantG[v], quantB[v] = r, g, b
		compR[v] = uint8(r * 255 / 5)
		compG[v] = uint8(g * 255 / 6)
		compB[v] = uint8(b * 255 / 5)
	}
}

func gifIndex(r, g, b uint8) uint8 {
	return uint8((int(quantR[r])*7+int(quantG[g]))*6 + int(quantB[b]))
}

func clamp8(v int) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v)
}

// Quantize converts an RGBA frame to the shared GIF palette. When dither is
// true a Floyd-Steinberg error diffusion pass is applied.
func Quantize(src *image.RGBA, dither bool) *image.Paletted {
	bd := src.Bounds()
	w, h := bd.Dx(), bd.Dy()
	out := image.NewPaletted(image.Rect(0, 0, w, h), GifPalette)
	if !dither {
		for y := 0; y < h; y++ {
			si := src.PixOffset(bd.Min.X, bd.Min.Y+y)
			di := out.PixOffset(0, y)
			for x := 0; x < w; x++ {
				out.Pix[di+x] = gifIndex(src.Pix[si], src.Pix[si+1], src.Pix[si+2])
				si += 4
			}
		}
		return out
	}

	// Two rows of RGB error, indexed by x*3.
	cur := make([]int32, (w+2)*3)
	next := make([]int32, (w+2)*3)
	for y := 0; y < h; y++ {
		for i := range next {
			next[i] = 0
		}
		si := src.PixOffset(bd.Min.X, bd.Min.Y+y)
		di := out.PixOffset(0, y)
		for x := 0; x < w; x++ {
			er := int(cur[(x+1)*3])
			eg := int(cur[(x+1)*3+1])
			eb := int(cur[(x+1)*3+2])
			r := clamp8(int(src.Pix[si]) + er>>4)
			g := clamp8(int(src.Pix[si+1]) + eg>>4)
			b := clamp8(int(src.Pix[si+2]) + eb>>4)
			idx := gifIndex(r, g, b)
			out.Pix[di+x] = idx
			// Errors scaled by 16 for integer arithmetic.
			dr := (int(r) - int(compR[r])) * 16
			dg := (int(g) - int(compG[g])) * 16
			db := (int(b) - int(compB[b])) * 16
			spread(&cur, x+2, dr, dg, db, 7)
			spread(&next, x+0, dr, dg, db, 3)
			spread(&next, x+1, dr, dg, db, 5)
			spread(&next, x+2, dr, dg, db, 1)
			si += 4
		}
		cur, next = next, cur
	}
	return out
}

func spread(buf *[]int32, x int, r, g, b, w int) {
	i := x * 3
	if i < 0 || i+2 >= len(*buf) {
		return
	}
	(*buf)[i] += int32(r * w / 16)
	(*buf)[i+1] += int32(g * w / 16)
	(*buf)[i+2] += int32(b * w / 16)
}

// GifRecorder accumulates paletted frames and encodes them.
type GifRecorder struct {
	Frames []*image.Paletted
	Delays []int // centiseconds
	Dither bool
	dupRun int
}

func NewGifRecorder(dither bool) *GifRecorder {
	return &GifRecorder{Dither: dither}
}

// Add quantizes and stores a frame. Repeated identical frames are folded into
// the previous frame's delay which keeps the file small.
func (r *GifRecorder) Add(img *image.RGBA, delayCS int) bool {
	frame := Quantize(img, r.Dither)
	if n := len(r.Frames); n > 0 {
		if framesEqual(r.Frames[n-1], frame) {
			r.Delays[n-1] += delayCS
			return false
		}
	}
	r.Frames = append(r.Frames, frame)
	r.Delays = append(r.Delays, delayCS)
	return true
}

// Len returns the number of stored frames.
func (r *GifRecorder) Len() int { return len(r.Frames) }

// Bytes estimates the memory used, in bytes.
func (r *GifRecorder) Bytes() int64 {
	var n int64
	for _, f := range r.Frames {
		n += int64(len(f.Pix))
	}
	return n
}

// Encode produces the GIF bytes.
func (r *GifRecorder) Encode() ([]byte, error) {
	if len(r.Frames) == 0 {
		return nil, nil
	}
	bd := r.Frames[0].Bounds()
	g := &gif.GIF{
		Image:     r.Frames,
		Delay:     r.Delays,
		LoopCount: 0,
		Config: image.Config{
			ColorModel: GifPalette,
			Width:      bd.Dx(),
			Height:     bd.Dy(),
		},
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func framesEqual(a, b *image.Paletted) bool {
	if a.Bounds() != b.Bounds() || len(a.Pix) != len(b.Pix) {
		return false
	}
	// Compare 8 bytes at a time for speed.
	n := len(a.Pix)
	n8 := n / 8
	if n8 > 0 {
		pa := unsafe.Slice((*uint64)(unsafe.Pointer(&a.Pix[0])), n8)
		pb := unsafe.Slice((*uint64)(unsafe.Pointer(&b.Pix[0])), n8)
		for i := range pa {
			if pa[i] != pb[i] {
				return false
			}
		}
	}
	for i := n8 * 8; i < n; i++ {
		if a.Pix[i] != b.Pix[i] {
			return false
		}
	}
	return true
}
