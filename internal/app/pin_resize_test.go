package app

import (
	"image"
	"image/color"
	"math"
	"testing"

	"slideshoot/internal/imgutil"
)

// TestComputeResize verifies the proportional resize geometry: the aspect ratio
// must be preserved and the anchored edges must not move.
func TestComputeResize(t *testing.T) {
	const baseW, baseH = 800, 400       // aspect 2.0
	r := image.Rect(100, 100, 500, 300) // 400 x 200 displayed
	aspect := float64(baseW) / float64(baseH)

	check := func(name string, zone int, cur image.Point, wantW, wantH int, anchorCheck func(image.Point, int, int) bool) {
		t.Helper()
		pos, w, h := computeResize(zone, cur, r, baseW, baseH)
		if math.Abs(float64(w)/float64(h)-aspect) > 0.02 {
			t.Errorf("%s: aspect %.3f, want %.3f (%dx%d)", name, float64(w)/float64(h), aspect, w, h)
		}
		if w != wantW || h != wantH {
			t.Errorf("%s: size %dx%d, want %dx%d", name, w, h, wantW, wantH)
		}
		if anchorCheck != nil && !anchorCheck(pos, w, h) {
			t.Errorf("%s: anchor moved, pos=%v size=%dx%d", name, pos, w, h)
		}
	}

	// Drags that lie exactly on the 2:1 diagonal must reproduce that size.
	check("bottom-right", 4, image.Pt(700, 400), 600, 300, func(p image.Point, w, h int) bool {
		return p == image.Pt(100, 100)
	})
	check("top-left", 0, image.Pt(200, 150), 300, 150, func(p image.Point, w, h int) bool {
		return p.X+w == 500 && p.Y+h == 300
	})
	check("top-right", 2, image.Pt(400, 150), 300, 150, func(p image.Point, w, h int) bool {
		return p.X == 100 && p.Y+h == 300
	})
	check("bottom-left", 6, image.Pt(200, 250), 300, 150, func(p image.Point, w, h int) bool {
		return p.X+w == 500 && p.Y == 100
	})
	// Edge drags: the opposite edge stays, the other axis stays centred.
	check("right", 3, image.Pt(400, 300), 300, 150, func(p image.Point, w, h int) bool {
		return p.X == 100
	})
	check("left", 7, image.Pt(200, 300), 300, 150, func(p image.Point, w, h int) bool {
		return p.X+w == 500
	})
	check("bottom", 5, image.Pt(300, 250), 300, 150, func(p image.Point, w, h int) bool {
		return p.Y == 100
	})
	check("top", 1, image.Pt(300, 150), 300, 150, func(p image.Point, w, h int) bool {
		return p.Y+h == 300
	})

	// A corner drag off the diagonal still returns a sensible, aspect-correct
	// size close to the cursor.
	pos, w, h := computeResize(4, image.Pt(600, 400), r, baseW, baseH)
	if math.Abs(float64(w)/float64(h)-aspect) > 0.02 {
		t.Errorf("off-diagonal aspect %.3f", float64(w)/float64(h))
	}
	if w < 400 || w > 700 {
		t.Errorf("off-diagonal width %d out of reasonable range", w)
	}
	_ = pos

	// Degenerate drag clamps instead of producing 0 / negative sizes.
	_, w2, h2 := computeResize(4, image.Pt(90, 90), r, baseW, baseH)
	if w2 < 24 || h2 < 12 {
		t.Errorf("degenerate resize produced %dx%d", w2, h2)
	}
	if math.Abs(float64(w2)/float64(h2)-aspect) > 0.05 {
		t.Errorf("clamped resize lost aspect: %dx%d", w2, h2)
	}
}

func TestPinZoneAt(t *testing.T) {
	p := &pinWindow{pos: image.Pt(100, 100), w: 200, h: 100}
	cases := []struct {
		pt   image.Point
		want int
	}{
		{image.Pt(100, 100), 0},  // top-left
		{image.Pt(200, 96), 1},   // top edge
		{image.Pt(300, 100), 2},  // top-right
		{image.Pt(303, 150), 3},  // right edge
		{image.Pt(300, 200), 4},  // bottom-right
		{image.Pt(200, 203), 5},  // bottom edge
		{image.Pt(100, 200), 6},  // bottom-left
		{image.Pt(96, 150), 7},   // left edge
		{image.Pt(200, 150), -1}, // interior: move, not resize
		{image.Pt(500, 500), -1}, // far away
	}
	for _, c := range cases {
		if got := p.zoneAt(c.pt); got != c.want {
			t.Errorf("zoneAt(%v) = %d, want %d", c.pt, got, c.want)
		}
	}
}

func TestResizeNearest(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for i := 0; i < 4; i++ {
		v := uint8(i * 60)
		src.SetRGBA(i, 0, color.RGBA{v, v, v, 255})
		src.SetRGBA(i, 1, color.RGBA{200, 200, 200, 255})
	}
	out := imgutil.ResizeNearest(src, 8, 4)
	if out.Bounds().Dx() != 8 || out.Bounds().Dy() != 4 {
		t.Fatalf("size %v", out.Bounds())
	}
	r0, _, _, _ := out.At(0, 0).RGBA()
	sr, _, _, _ := src.At(0, 0).RGBA()
	if r0 != sr {
		t.Errorf("nearest sample mismatch: got %d want %d", r0, sr)
	}
}
