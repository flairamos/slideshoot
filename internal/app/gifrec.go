package app

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"sync"
	"time"

	"slideshoot/internal/capture"
	"slideshoot/internal/imgutil"
	"slideshoot/internal/win"
)

// gifSession records a screen region into an animated GIF.
type gifSession struct {
	app    *App
	region image.Rectangle
	rec    *imgutil.GifRecorder
	bar    *controlBar
	frame  *regionFrame

	start     time.Time
	fps       int
	delayMS   int
	delayCS   int
	maxFrames int
	captured  int
	busy      bool
	stopping  bool
}

func (a *App) startGifSession(region image.Rectangle) {
	if a.gif != nil {
		return
	}
	fps := a.cfg.GifFPS
	if fps < 2 {
		fps = 10
	}
	if fps > 30 {
		fps = 30
	}
	s := &gifSession{
		app:       a,
		region:    region,
		fps:       fps,
		delayMS:   1000 / fps,
		delayCS:   max(2, 100/fps),
		maxFrames: fps * a.cfg.GifMaxSeconds,
	}
	if err := s.begin(); err != nil {
		a.Toast("录制失败: " + err.Error())
		return
	}
	a.gif = s
}

func (s *gifSession) begin() error {
	win.Sleep(40) // let the desktop repaint after the overlay closes
	first, err := capture.Region(s.region)
	if err != nil {
		return err
	}
	s.rec = imgutil.NewGifRecorder(s.app.cfg.GifDither)
	s.rec.Add(first, s.delayCS)
	s.start = time.Now()
	s.frame = newRegionFrame(s.region, win.RGB(0xE8, 0x3A, 0x3A))

	bar, err := newControlBar(s.app, "录制 GIF", [][2]string{{"done", "停止"}, {"cancel", "取消"}}, s.onAction)
	if err != nil {
		s.frame.close()
		return err
	}
	s.bar = bar
	bar.placeNear(s.region)
	s.updateInfo()
	win.SetTimer(s.app.hwnd, timerGif, uint32(s.delayMS))
	bar.bringToFront()
	return nil
}

func (s *gifSession) onTimer(id uintptr) {
	if s.stopping || s.busy || s.rec == nil {
		return
	}
	s.busy = true
	needHide := s.bar != nil && !s.bar.excluded && s.bar.rect.Overlaps(s.region)
	if needHide {
		s.bar.hide()
		win.Sleep(25)
	}
	img, err := capture.Region(s.region)
	if needHide {
		s.bar.show()
	}
	s.busy = false
	if err != nil {
		return
	}
	s.rec.Add(img, s.delayCS)
	s.captured++
	s.updateInfo()
	if s.captured >= s.maxFrames ||
		time.Since(s.start) >= time.Duration(s.app.cfg.GifMaxSeconds)*time.Second ||
		s.rec.Bytes() > 384<<20 {
		s.finish()
	}
}

func (s *gifSession) updateInfo() {
	if s.bar == nil {
		return
	}
	el := time.Since(s.start)
	secs := int(el.Seconds())
	txt := fmt.Sprintf("%02d:%02d · %d 帧 · %d×%d", secs/60, secs%60, s.captured, s.region.Dx(), s.region.Dy())
	s.bar.setInfo(txt)
}

func (s *gifSession) onAction(action string) {
	switch action {
	case "done":
		s.finish()
	case "cancel":
		s.cancel()
	}
}

func (s *gifSession) teardown() {
	win.KillTimer(s.app.hwnd, timerGif)
	if s.bar != nil {
		s.bar.close()
		s.bar = nil
	}
	if s.frame != nil {
		s.frame.close()
		s.frame = nil
	}
	if s.app.gif == s {
		s.app.gif = nil
	}
}

func (s *gifSession) cancel() {
	s.teardown()
	s.app.Toast("已取消录制")
}

func (s *gifSession) finish() {
	if s.stopping {
		return
	}
	s.stopping = true
	rec := s.rec
	captured := s.captured
	s.teardown()
	if captured < 2 || rec.Len() == 0 {
		s.app.Toast("录制时间太短")
		return
	}
	s.app.Toast("正在生成 GIF…")
	hint := s.region.Min.Add(image.Pt(s.region.Dx()/2, s.region.Dy()/2))
	jobID := registerGifJob(rec, s.app.cfg.SaveDir, hint)
	_ = jobID
}

// ---- background encoding ---------------------------------------------------

type gifJob struct {
	rec  *imgutil.GifRecorder
	path string
	hint image.Point
	err  error
}

var (
	gifJobsMu sync.Mutex
	gifJobs   = map[uintptr]*gifJob{}
	gifJobSeq uintptr
)

func registerGifJob(rec *imgutil.GifRecorder, dir string, hint image.Point) uintptr {
	gifJobsMu.Lock()
	gifJobSeq++
	id := gifJobSeq
	gifJobsMu.Unlock()

	go func() {
		job := &gifJob{rec: rec, hint: hint}
		_ = os.MkdirAll(dir, 0o755)
		job.path = filepath.Join(dir, fmt.Sprintf("GIF_%s.gif", time.Now().Format("20060102_150405")))
		data, err := rec.Encode()
		if err != nil {
			job.err = err
		} else if err := os.WriteFile(job.path, data, 0o644); err != nil {
			job.err = err
		}
		gifJobsMu.Lock()
		gifJobs[id] = job
		gifJobsMu.Unlock()
		if current != nil {
			win.PostMessage(current.hwnd, wmGifDone, id, 0)
		}
	}()
	return id
}

func (a *App) finishGifJob(id uintptr) {
	gifJobsMu.Lock()
	job := gifJobs[id]
	delete(gifJobs, id)
	gifJobsMu.Unlock()
	if job == nil {
		return
	}
	if job.err != nil {
		a.Toast("GIF 保存失败: " + job.err.Error())
		return
	}
	p, err := newGifPreview(a, job.rec, job.path, job.hint)
	if err != nil {
		a.Toast("GIF 已保存: " + job.path)
		return
	}
	a.previews = append(a.previews, p)
	a.Toast("GIF 已保存: " + fileBase(job.path))
}
