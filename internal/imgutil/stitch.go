package imgutil

import (
	"image"
	"sort"
)

// StitchResult describes how a freshly captured frame relates to the
// accumulated long image.
type StitchResult struct {
	// NewRows is the number of rows at the bottom of cur that were not part
	// of prev. Zero means "no new content".
	NewRows int
	// Offset is the estimated scroll distance in pixels.
	Offset int
	// Score is the average per-sample difference of the overlap (0 = perfect).
	Score float64
	// OK is false when no reliable overlap could be found.
	OK bool
	// StaticBottom is the number of rows at the very bottom of the frames
	// that never change (status bars, shell prompts). They must not be
	// matched or appended repeatedly.
	StaticBottom int
	// StartRow is the row in cur where the genuinely new content begins.
	StartRow int
}

const sigCols = 16

// staticBottomRows measures how many rows at the bottom of the two frames are
// identical, i.e. belong to a fixed footer instead of the scrolling content.
func staticBottomRows(prev, cur *image.RGBA, maxRows int) int {
	pb := prev.Bounds()
	w, h := pb.Dx(), pb.Dy()
	if w < 8 || h < 32 {
		return 0
	}
	if maxRows > h/2 {
		maxRows = h / 2
	}
	s := 0
	for s < maxRows {
		y := h - 1 - s
		po := prev.PixOffset(pb.Min.X, pb.Min.Y+y)
		co := cur.PixOffset(cur.Bounds().Min.X, cur.Bounds().Min.Y+y)
		diff, n := 0, 0
		for x := 0; x < w; x += 2 {
			pi := po + x*4
			ci := co + x*4
			if absInt(int(prev.Pix[pi])-int(cur.Pix[ci])) > 6 ||
				absInt(int(prev.Pix[pi+1])-int(cur.Pix[ci+1])) > 6 ||
				absInt(int(prev.Pix[pi+2])-int(cur.Pix[ci+2])) > 6 {
				diff++
			}
			n++
		}
		// tolerate a blinking cursor and antialiasing noise
		if n == 0 || diff*40 > n {
			break
		}
		s++
	}
	if s < 4 {
		return 0
	}
	// Accidental matches of a few blank rows happen all the time; only a
	// reasonably thick strip is treated as a real fixed footer.
	minFooter := h / 40
	if minFooter < 10 {
		minFooter = 10
	}
	if s < minFooter {
		return 0
	}
	// A uniform strip that is also the same colour as the row just above it is
	// simply blank content (think of the empty area below the last paragraph),
	// not a fixed footer; dropping it would silently remove rows.
	base := prev.PixOffset(pb.Min.X, pb.Min.Y+h-1)
	above := prev.PixOffset(pb.Min.X, pb.Min.Y+h-s-1)
	uniform, sameAsAbove := true, true
	for y := h - 1; y >= h-s && uniform; y-- {
		off := prev.PixOffset(pb.Min.X, pb.Min.Y+y)
		for x := 0; x < w; x += 4 {
			i, j := off+x*4, base+x*4
			if prev.Pix[i] != prev.Pix[j] || prev.Pix[i+1] != prev.Pix[j+1] || prev.Pix[i+2] != prev.Pix[j+2] {
				uniform = false
				break
			}
		}
	}
	if uniform {
		for x := 0; x < w; x += 4 {
			i, j := above+x*4, base+x*4
			if absInt(int(prev.Pix[i])-int(prev.Pix[j])) > 6 ||
				absInt(int(prev.Pix[i+1])-int(prev.Pix[j+1])) > 6 ||
				absInt(int(prev.Pix[i+2])-int(prev.Pix[j+2])) > 6 {
				sameAsAbove = false
				break
			}
		}
		if sameAsAbove {
			return 0
		}
	}
	return s
}

// rowHashes fingerprints every scanline. Screen captures are pixel exact, so a
// scrolled row is byte-identical to its previous position: hashing is far more
// reliable than luminance sampling on sparse content such as terminals.
func rowHashes(img *image.RGBA, w, h int) []uint64 {
	bd := img.Bounds()
	out := make([]uint64, h)
	for y := 0; y < h; y++ {
		off := img.PixOffset(bd.Min.X, bd.Min.Y+y)
		var hsh uint64 = 1469598103934665603
		row := img.Pix[off : off+w*4]
		for _, b := range row {
			hsh ^= uint64(b)
			hsh *= 1099511628211
		}
		out[y] = hsh
	}
	return out
}

// Stitch compares two equally sized frames captured from the same region and
// estimates how far the content scrolled between them.
func Stitch(prev, cur *image.RGBA) StitchResult {
	pb, cb := prev.Bounds(), cur.Bounds()
	w, h := pb.Dx(), pb.Dy()
	if pb.Dy() != cb.Dy() || w != cb.Dx() || w < 8 || h < 32 {
		return StitchResult{}
	}
	band := h / 3
	if band < 24 {
		band = h / 2
	}
	if band < 8 {
		return StitchResult{}
	}
	if band > 400 {
		band = 400
	}
	// Static footers (status bars, shell prompts, sticky bars) sit at the very
	// bottom and would pin the match to "no scroll", so they are detected and
	// excluded from both matching and appending.
	maxSkip := band / 3
	if maxSkip < 4 {
		maxSkip = 4
	}
	skip := staticBottomRows(prev, cur, maxSkip)
	matchRows := band - skip
	if matchRows < 8 {
		matchRows = band
		skip = 0
	}
	maxK := h - band
	if maxK < 1 {
		return StitchResult{}
	}

	// --- pass 1: exact row hashes -------------------------------------------
	ph := rowHashes(prev, w, h)
	ch := rowHashes(cur, w, h)
	bestK, bestHits := -1, -1
	for k := 0; k <= maxK; k++ {
		hits := 0
		for r := 0; r < matchRows; r++ {
			if ph[h-band+r] == ch[k+r] {
				hits++
			}
		}
		// ties prefer the larger k (the smallest scroll)
		if hits > bestHits || (hits == bestHits && k > bestK) {
			bestHits, bestK = hits, k
		}
	}
	ratio := float64(bestHits) / float64(matchRows)

	if ratio >= 0.5 {
		// The hash match is exact (screen captures are pixel-stable), so do
		// not let the SAD pass nudge k off by a pixel: only measure the score.
		_, score := refineMatch(prev, cur, w, h, band, skip, bestK, 0)
		return finishResult(h, band, skip, bestK, score)
	}

	// --- pass 2: luminance signatures + SAD (for animated / noisy content) --
	ps := rowSignatures(prev, w, h)
	cs := rowSignatures(cur, w, h)
	scores := make([]float64, maxK+1)
	for k := 0; k <= maxK; k++ {
		s, n := 0, 0
		for r := 0; r < matchRows; r += 2 {
			pi := (h - band + r) * sigCols
			ci := (k + r) * sigCols
			for c := 0; c < sigCols; c++ {
				d := int(ps[pi+c]) - int(cs[ci+c])
				if d < 0 {
					d = -d
				}
				s += d
			}
			n += sigCols
		}
		if n == 0 {
			continue
		}
		scores[k] = float64(s) / float64(n)
	}

	// Refine the most promising local minima, preferring the smallest scroll
	// among near-equal candidates.
	type cand struct {
		k int
		s float64
	}
	var cands []cand
	for k := 0; k <= maxK; k++ {
		s := scores[k]
		if k > 0 && scores[k-1] < s {
			continue
		}
		if k < maxK && scores[k+1] <= s {
			continue
		}
		cands = append(cands, cand{k, s})
	}
	if len(cands) == 0 {
		cands = append(cands, cand{maxK, scores[maxK]})
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].s == cands[j].s {
			return cands[i].k > cands[j].k
		}
		return cands[i].s < cands[j].s
	})
	if len(cands) > 4 {
		cands = cands[:4]
	}
	type refined struct {
		k     int
		score float64
	}
	var rs []refined
	minScore := 1e18
	for _, c := range cands {
		k, sc := refineMatch(prev, cur, w, h, band, skip, c.k, 4)
		rs = append(rs, refined{k, sc})
		if sc < minScore {
			minScore = sc
		}
	}
	finalK, finalScore := -1, 1e18
	for _, r := range rs {
		if r.score <= minScore*1.25+0.5 {
			if finalK < 0 || r.k > finalK {
				finalK, finalScore = r.k, r.score
			}
		}
	}
	if finalK < 0 {
		finalK, finalScore = maxK, minScore
	}
	return finishResult(h, band, skip, finalK, finalScore)
}

func finishResult(h, band, skip, k int, score float64) StitchResult {
	offset := h - band - k
	newRows := (h - skip) - (k + band)
	res := StitchResult{
		Offset:       offset,
		Score:        score,
		StaticBottom: skip,
		StartRow:     k + band,
	}
	if newRows <= 0 {
		res.OK = score < 20
		return res
	}
	res.NewRows = newRows
	res.OK = score < 12 || score < 3
	return res
}

func refineMatch(prev, cur *image.RGBA, w, h, band, skip, guess, radius int) (int, float64) {
	bestK, best := guess, 1e18
	lo := guess - radius
	if lo < 0 {
		lo = 0
	}
	hi := guess + radius
	if hi > h-band {
		hi = h - band
	}
	rows := band - skip
	if rows < 8 {
		rows = band
	}
	pc := prev.Bounds().Min
	cc := cur.Bounds().Min
	for k := lo; k <= hi; k++ {
		var sum int
		var n int
		for r := 0; r < rows; r += 2 {
			po := prev.PixOffset(pc.X, pc.Y+h-band+r)
			co := cur.PixOffset(cc.X, cc.Y+k+r)
			for x := 0; x < w; x += 3 {
				pi := po + x*4
				ci := co + x*4
				sum += absInt(int(prev.Pix[pi]) - int(cur.Pix[ci]))
				sum += absInt(int(prev.Pix[pi+1]) - int(cur.Pix[ci+1]))
				sum += absInt(int(prev.Pix[pi+2]) - int(cur.Pix[ci+2]))
				n += 3
			}
		}
		if n == 0 {
			continue
		}
		f := float64(sum) / float64(n)
		if f < best {
			best, bestK = f, k
		}
	}
	return bestK, best
}

func rowSignatures(img *image.RGBA, w, h int) []uint8 {
	sig := make([]uint8, h*sigCols)
	bd := img.Bounds()
	if w > bd.Dx() {
		w = bd.Dx()
	}
	if h > bd.Dy() {
		h = bd.Dy()
	}
	for y := 0; y < h; y++ {
		row := img.PixOffset(bd.Min.X, bd.Min.Y+y)
		for c := 0; c < sigCols; c++ {
			x := (w*(2*c+1))/(2*sigCols) - 1
			if x < 0 {
				x = 0
			}
			if x > w-1 {
				x = w - 1
			}
			i := row + x*4
			lum := (int(img.Pix[i])*29 + int(img.Pix[i+1])*150 + int(img.Pix[i+2])*77) / 256
			sig[y*sigCols+c] = uint8(lum)
		}
	}
	return sig
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// LongImage accumulates stitched frames and exposes progress information.
type LongImage struct {
	img          *image.RGBA
	frames       int
	staticBottom int
	trimmed      bool
	finished     bool
	last         *image.RGBA
}

// NewLongImage starts an accumulator with the first frame.
func NewLongImage(first *image.RGBA) *LongImage {
	return &LongImage{img: Clone(first), frames: 1, last: Clone(first)}
}

// Image returns the current stitched image.
func (l *LongImage) Image() *image.RGBA { return l.img }

// Frames returns how many frames were added successfully.
func (l *LongImage) Frames() int { return l.frames }

func (l *LongImage) appendRows(src *image.RGBA, start, end int) int {
	lb := l.img.Bounds()
	h := end - start
	if h <= 0 || start < 0 || end > src.Bounds().Dy() {
		return 0
	}
	stride := lb.Dx() * 4
	need := (lb.Dy() + h) * stride
	if cap(l.img.Pix) < need {
		buf := make([]byte, need, need*2)
		copy(buf, l.img.Pix)
		l.img.Pix = buf
	} else if len(l.img.Pix) < need {
		l.img.Pix = l.img.Pix[:need]
	}
	cb := src.Bounds()
	for y := 0; y < h; y++ {
		si := src.PixOffset(cb.Min.X, cb.Min.Y+start+y)
		di := (lb.Dy() + y) * stride
		copy(l.img.Pix[di:di+stride], src.Pix[si:si+stride])
	}
	l.img.Rect.Max.Y += h
	return h
}

// Add merges a new frame, returning how many new rows were appended.
func (l *LongImage) Add(cur *image.RGBA) (int, StitchResult) {
	cb := cur.Bounds()
	h := cb.Dy()
	lb := l.img.Bounds()
	if h <= 0 || lb.Dx() != cb.Dx() {
		return 0, StitchResult{}
	}
	// Once a fixed footer has been detected, all comparisons use only the
	// scrolling part of the frame (the footer never contributes content).
	effH := h - l.staticBottom
	if effH < 32 {
		effH = h
		l.staticBottom = 0
	}
	if lb.Dy() < effH {
		return 0, StitchResult{}
	}
	prev := Crop(l.img, image.Rect(lb.Min.X, lb.Max.Y-effH, lb.Max.X, lb.Max.Y))
	curEff := cur
	if effH != h {
		curEff = Crop(cur, image.Rect(cb.Min.X, cb.Min.Y, cb.Max.X, cb.Min.Y+effH))
	}
	res := Stitch(prev, curEff)
	if !res.OK {
		l.last = Clone(cur)
		return 0, res
	}
	l.last = Clone(cur)

	start := res.StartRow
	justTrimmed := false
	if l.staticBottom == 0 && res.StaticBottom > 0 {
		l.staticBottom = res.StaticBottom
		// The very first frame still carries the footer at its bottom; drop it
		// once so it does not end up in the middle of the long image. The
		// reference shrinks by exactly that many rows, so the append point
		// moves up by the same amount.
		if !l.trimmed {
			l.trimmed = true
			if l.img.Bounds().Dy() > res.StaticBottom {
				l.img.Rect.Max.Y -= res.StaticBottom
				lb = l.img.Bounds()
				start -= res.StaticBottom
				justTrimmed = true
			}
		}
	}
	if res.NewRows <= 0 || start < 0 {
		return 0, res
	}
	end := effH
	if l.staticBottom > 0 && effH == h {
		// footer detected on this very call: cur is still the full frame
		end = h - l.staticBottom
	}
	rows := l.appendRows(cur, start, end)
	_ = justTrimmed
	if rows > 0 {
		l.frames++
	}
	return rows, res
}

// Finish appends the fixed footer of the last frame once, so the long image
// ends the same way the screen did.
func (l *LongImage) Finish() {
	if l.finished {
		return
	}
	l.finished = true
	if l.last == nil || l.staticBottom <= 0 || l.frames < 2 {
		return
	}
	h := l.last.Bounds().Dy()
	start := h - l.staticBottom
	if start < 0 {
		start = 0
	}
	l.appendRows(l.last, start, h)
	l.last = nil
}

// Reset replaces the accumulated image with frame.
func (l *LongImage) Reset(frame *image.RGBA) {
	*l = LongImage{img: Clone(frame), frames: 1, last: Clone(frame)}
}
