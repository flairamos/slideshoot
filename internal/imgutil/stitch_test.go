package imgutil

import (
	"image"
	"image/color"
	"testing"
)

// buildPage creates a scrollable "page" with text-like rows.
func buildPage(w, h int) *image.RGBA {
	page := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			page.SetRGBA(x, y, color.RGBA{18, 18, 18, 255})
		}
	}
	// fake text lines every 22px with varying ink, like a terminal
	for line := 0; line*22 < h; line++ {
		y0 := line * 22
		for c := 0; c < 40; c++ {
			x := 20 + c*13
			if x+8 >= w {
				break
			}
			if (line*7+c*13+line*c)%5 == 0 {
				continue
			}
			for dy := 0; dy < 12; dy++ {
				for dx := 0; dx < 8; dx++ {
					page.SetRGBA(x+dx, y0+dy, color.RGBA{230, 230, 230, 255})
				}
			}
		}
	}
	return page
}

// frameAt cuts a frame out of the page and paints a static footer on the last
// rows, mimicking a status bar / shell prompt that never scrolls.
func frameAt(page *image.RGBA, offset, h, footer int) *image.RGBA {
	w := page.Bounds().Dx()
	frame := image.NewRGBA(image.Rect(0, 0, w, h))
	copy(frame.Pix, page.Pix[offset*page.Stride:(offset+h)*page.Stride])
	if footer > 0 {
		for y := h - footer; y < h; y++ {
			for x := 0; x < w; x++ {
				v := uint8(40)
				if x < 300 && (x/9)%3 == 0 {
					v = 200
				}
				frame.SetRGBA(x, y, color.RGBA{v, v, v, 255})
			}
		}
	}
	return frame
}

func TestStitchWithStaticFooter(t *testing.T) {
	const w, h, step = 640, 500, 70
	page := buildPage(w, h+step*6)
	long := NewLongImage(frameAt(page, 0, h, 40))
	for i := 1; i <= 5; i++ {
		n, res := long.Add(frameAt(page, i*step, h, 40))
		if n == 0 {
			t.Fatalf("step %d: no rows stitched (offset=%d score=%.2f ok=%v)", i, res.Offset, res.Score, res.OK)
		}
		if res.Offset != step {
			t.Fatalf("step %d: offset %d, want %d", i, res.Offset, step)
		}
	}
	long.Finish()
	want := h + step*5
	if got := long.Image().Bounds().Dy(); got != want {
		t.Fatalf("height %d, want %d", got, want)
	}
}

func TestStitchMostlyBlankPage(t *testing.T) {
	const w, h, step = 500, 400, 50
	// a nearly white page with sparse text -> ambiguous matches
	page := image.NewRGBA(image.Rect(0, 0, w, h+step*5))
	for y := 0; y < page.Bounds().Dy(); y++ {
		for x := 0; x < w; x++ {
			page.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	for line := 0; line < 200; line++ {
		y := line * 37
		if y+10 >= page.Bounds().Dy() {
			break
		}
		for x := 30; x < 120+(line%7)*40; x++ {
			for dy := 0; dy < 10; dy++ {
				page.SetRGBA(x, y+dy, color.RGBA{30, 30, 30, 255})
			}
		}
	}
	long := NewLongImage(frameAt(page, 0, h, 0))
	for i := 1; i <= 4; i++ {
		n, res := long.Add(frameAt(page, i*step, h, 0))
		if n == 0 {
			t.Fatalf("step %d: no rows stitched (offset=%d score=%.2f ok=%v)", i, res.Offset, res.Score, res.OK)
		}
		if res.Offset != step {
			t.Fatalf("step %d: offset %d, want %d", i, res.Offset, step)
		}
	}
	if got, want := long.Image().Bounds().Dy(), h+step*4; got != want {
		t.Fatalf("height %d, want %d", got, want)
	}
}

func TestStitchNoScroll(t *testing.T) {
	const w, h = 400, 300
	page := buildPage(w, h*2)
	long := NewLongImage(frameAt(page, 0, h, 0))
	n, res := long.Add(frameAt(page, 0, h, 0))
	if n != 0 {
		t.Fatalf("identical frame must not add rows, got %d (offset %d)", n, res.Offset)
	}
	if !res.OK {
		t.Errorf("identical frame should be recognised as a valid match, score=%.2f", res.Score)
	}
}
