// Command logogen renders the SlideShoot icon.
//
// The mark is defined procedurally with signed distance fields so every size is
// a clean, anti-aliased rasterisation of the same geometry:
//
//	rounded blue tile  +  four white crop brackets  +  centre dot
//
// Usage: go run ./tools/logogen
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const (
	canvas = 512.0
	inset  = 118.0 // bracket corner distance from the tile edge
	arm    = 92.0  // bracket arm length
	stroke = 34.0  // bracket stroke width
	dotR   = 34.0  // centre dot radius
)

// smallSize returns the geometry tweaks used for tiny rasters: fewer elements
// and bolder strokes keep the mark legible at 16-24 px.
type geom struct {
	inset, arm, stroke, dotR float64
	dot                      bool
}

func geometryFor(size int) geom {
	switch {
	case size <= 20:
		// drop the dot, fatten the brackets
		return geom{inset: 104, arm: 108, stroke: 44, dot: false}
	case size <= 32:
		return geom{inset: 110, arm: 100, stroke: 40, dotR: 30, dot: true}
	default:
		return geom{inset: inset, arm: arm, stroke: stroke, dotR: dotR, dot: true}
	}
}

var (
	bgTop = color.RGBA{R: 0x4C, G: 0x9C, B: 0xFF, A: 0xFF}
	bgBot = color.RGBA{R: 0x00, G: 0x5C, B: 0xC8, A: 0xFF}
	fg    = color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
)

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func mix(a, b color.RGBA, t float64) color.RGBA {
	return color.RGBA{
		R: uint8(float64(a.R)*(1-t) + float64(b.R)*t),
		G: uint8(float64(a.G)*(1-t) + float64(b.G)*t),
		B: uint8(float64(a.B)*(1-t) + float64(b.B)*t),
		A: 0xFF,
	}
}

// sdRoundBox is the signed distance to a rounded box.
func sdRoundBox(px, py, cx, cy, hw, hh, r float64) float64 {
	qx := math.Abs(px-cx) - hw + r
	qy := math.Abs(py-cy) - hh + r
	ox, oy := math.Max(qx, 0), math.Max(qy, 0)
	return math.Sqrt(ox*ox+oy*oy) + math.Min(math.Max(qx, qy), 0) - r
}

// sdSegment is the signed distance to a line segment (round caps).
func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	bax, bay := bx-ax, by-ay
	pax, pay := px-ax, py-ay
	h := clamp01((pax*bax + pay*bay) / (bax*bax + bay*bay))
	dx, dy := pax-bax*h, pay-bay*h
	return math.Sqrt(dx*dx + dy*dy)
}

func brackets(g geom) [][4]float64 {
	l, t, r, b := g.inset, g.inset, canvas-g.inset, canvas-g.inset
	a := g.arm
	return [][4]float64{
		{l, t, l + a, t}, {l, t, l, t + a}, // top-left
		{r, t, r - a, t}, {r, t, r, t + a}, // top-right
		{l, b, l + a, b}, {l, b, l, b - a}, // bottom-left
		{r, b, r - a, b}, {r, b, r, b - a}, // bottom-right
	}
}

// render rasterises the icon at size x size with analytic anti-aliasing.
func render(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	sc := float64(size) / canvas
	g := geometryFor(size)
	segs := brackets(g)

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			px := (float64(x) + 0.5) / sc
			py := (float64(y) + 0.5) / sc

			aBg := clamp01(0.5 - sdRoundBox(px, py, canvas/2, canvas/2, canvas/2, canvas/2, 112)*sc)
			if aBg <= 0 {
				continue
			}
			// diagonal gradient
			t := clamp01((px + py) / (2 * canvas))
			c := mix(bgTop, bgBot, t)

			aFg := 0.0
			for _, s := range segs {
				d := (sdSegment(px, py, s[0], s[1], s[2], s[3]) - g.stroke/2) * sc
				if cov := clamp01(0.5 - d); cov > aFg {
					aFg = cov
				}
			}
			if g.dot {
				if cov := clamp01(0.5 - (math.Hypot(px-canvas/2, py-canvas/2)-g.dotR)*sc); cov > aFg {
					aFg = cov
				}
			}

			// NRGBA keeps the colour straight (not premultiplied) so the
			// anti-aliased tile edge does not fringe when composited.
			out := color.NRGBA{
				R: uint8(float64(c.R)*(1-aFg) + float64(fg.R)*aFg),
				G: uint8(float64(c.G)*(1-aFg) + float64(fg.G)*aFg),
				B: uint8(float64(c.B)*(1-aFg) + float64(fg.B)*aFg),
				A: uint8(aBg * 255),
			}
			img.SetNRGBA(x, y, out)
		}
	}
	return img
}

func writePNG(path string, img image.Image) error {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}

// writeICO packs PNG-compressed images into a Windows icon file.
func writeICO(path string, sizes []int, imgs map[int]*image.NRGBA) error {
	var body bytes.Buffer
	body.Write([]byte{0, 0}) // reserved
	le := binary.LittleEndian
	var hdr bytes.Buffer
	hdr.Write([]byte{0, 0, 1, 0})
	count := make([]byte, 2)
	le.PutUint16(count, uint16(len(sizes)))
	hdr.Write(count)

	offset := 6 + 16*len(sizes)
	var data bytes.Buffer
	for _, sz := range sizes {
		var pb bytes.Buffer
		if err := png.Encode(&pb, imgs[sz]); err != nil {
			return err
		}
		dims := byte(sz)
		if sz >= 256 {
			dims = 0
		}
		hdr.Write([]byte{dims, dims, 0, 0})
		planes := make([]byte, 2)
		le.PutUint16(planes, 1)
		hdr.Write(planes)
		bpp := make([]byte, 2)
		le.PutUint16(bpp, 32)
		hdr.Write(bpp)
		size := make([]byte, 4)
		le.PutUint32(size, uint32(pb.Len()))
		hdr.Write(size)
		off := make([]byte, 4)
		le.PutUint32(off, uint32(offset))
		hdr.Write(off)
		offset += pb.Len()
		data.Write(pb.Bytes())
	}
	var out bytes.Buffer
	out.Write(hdr.Bytes())
	out.Write(data.Bytes())
	_ = body
	return os.WriteFile(path, out.Bytes(), 0o644)
}

func main() {
	root := "assets"
	if err := os.MkdirAll(root, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	sizes := []int{16, 20, 24, 32, 40, 48, 64, 128, 256}
	imgs := map[int]*image.NRGBA{}
	for _, sz := range sizes {
		imgs[sz] = render(sz)
	}
	// canonical files used by the app / README
	must(writePNG(filepath.Join(root, "logo.png"), render(512)))
	must(writePNG(filepath.Join(root, "logo-256.png"), imgs[256]))
	must(writePNG(filepath.Join(root, "logo-64.png"), imgs[64]))
	must(writePNG(filepath.Join(root, "logo-32.png"), imgs[32]))
	must(writePNG(filepath.Join(root, "logo-16.png"), imgs[16]))
	must(writeICO(filepath.Join(root, "logo.ico"), sizes, imgs))
	fmt.Println("logo written to", root)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
