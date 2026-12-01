package win

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"syscall"
	"unsafe"
)

// ClipboardPNGFormat is the registered "PNG" clipboard format.
var ClipboardPNGFormat = RegisterClipboardFormat("PNG")

// ClipboardHTMLFormat is used by some apps for rich paste.
var ClipboardHTMLFormat = RegisterClipboardFormat("HTML Format")

// openClipboard retries: another app may hold the clipboard for a few
// milliseconds (common with clipboard managers and browsers).
func openClipboard() bool {
	for i := 0; i < 12; i++ {
		if OpenClipboard(0) {
			return true
		}
		Sleep(10)
	}
	return false
}

// SetClipboardImage copies an image to the clipboard as CF_DIB *and* PNG so
// that both classic Win32 apps and modern apps can paste it.
func SetClipboardImage(img image.Image) error {
	bd := img.Bounds()
	w, h := bd.Dx(), bd.Dy()
	if w <= 0 || h <= 0 {
		return errors.New("win: empty image")
	}
	rgba, ok := img.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(image.Rect(0, 0, w, h))
		drawCopy(rgba, img)
	}

	// --- CF_DIB (bottom-up, 32bpp) ---
	dibSize := 40 + w*h*4
	dib := make([]byte, dibSize)
	le := binary.LittleEndian
	le.PutUint32(dib[0:], 40)
	le.PutUint32(dib[4:], uint32(w))
	le.PutUint32(dib[8:], uint32(h))
	le.PutUint16(dib[12:], 1)
	le.PutUint16(dib[14:], 32)
	le.PutUint32(dib[16:], 0) // BI_RGB
	le.PutUint32(dib[20:], uint32(w*h*4))
	for y := 0; y < h; y++ {
		srcY := bd.Min.Y + h - 1 - y
		so := rgba.PixOffset(bd.Min.X, srcY)
		do := 40 + y*w*4
		for x := 0; x < w; x++ {
			dib[do+0] = rgba.Pix[so+2]
			dib[do+1] = rgba.Pix[so+1]
			dib[do+2] = rgba.Pix[so+0]
			dib[do+3] = 255
			so += 4
			do += 4
		}
	}

	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, rgba); err != nil {
		return err
	}

	if !openClipboard() {
		return errors.New("win: OpenClipboard failed")
	}
	defer CloseClipboard()
	EmptyClipboard()
	hMem := copyToGlobal(dib)
	if hMem != 0 {
		SetClipboardData(CF_DIB, hMem)
	}
	if ClipboardPNGFormat != 0 {
		if hp := copyToGlobal(pngBuf.Bytes()); hp != 0 {
			SetClipboardData(ClipboardPNGFormat, hp)
		}
	}
	return nil
}

// SetClipboardFiles puts file paths on the clipboard as CF_HDROP so Explorer
// (and chat apps) treat them as real files.
func SetClipboardFiles(paths []string) error {
	if len(paths) == 0 {
		return errors.New("win: no files")
	}
	// DROPFILES header + double-NUL terminated UTF-16 path list.
	var body []uint16
	for _, p := range paths {
		u := syscall.StringToUTF16(p) // includes trailing NUL
		body = append(body, u...)
	}
	body = append(body, 0)
	hdrLen := 20
	size := hdrLen + len(body)*2
	buf := make([]byte, size)
	le := binary.LittleEndian
	le.PutUint32(buf[0:], uint32(hdrLen))
	le.PutUint32(buf[4:], 0)  // pt.x
	le.PutUint32(buf[8:], 0)  // pt.y
	le.PutUint32(buf[12:], 0) // fNC
	le.PutUint32(buf[16:], 1) // fWide
	for i, v := range body {
		le.PutUint16(buf[hdrLen+i*2:], v)
	}
	if !openClipboard() {
		return errors.New("win: OpenClipboard failed")
	}
	defer CloseClipboard()
	EmptyClipboard()
	if h := copyToGlobal(buf); h != 0 {
		SetClipboardData(CF_HDROP, h)
	}
	return nil
}

func copyToGlobal(b []byte) uintptr {
	h := GlobalAlloc(GMEM_MOVEABLE, len(b))
	if h == 0 {
		return 0
	}
	p := GlobalLock(h)
	if p == 0 {
		GlobalFree(h)
		return 0
	}
	copy(unsafe.Slice((*byte)(unsafe.Pointer(p)), len(b)), b)
	GlobalUnlock(h)
	return h
}

// ClipboardImage reads an image from the clipboard.
func ClipboardImage() (image.Image, error) {
	if ClipboardPNGFormat != 0 && IsClipboardFormatAvailable(ClipboardPNGFormat) {
		if img, err := clipboardPNG(); err == nil {
			return img, nil
		}
	}
	if IsClipboardFormatAvailable(CF_DIB) {
		return clipboardDIB()
	}
	return nil, errors.New("剪贴板中没有图片")
}

func clipboardBytes(format uint32) ([]byte, error) {
	if !openClipboard() {
		return nil, errors.New("win: OpenClipboard failed")
	}
	defer CloseClipboard()
	h := GetClipboardData(format)
	if h == 0 {
		return nil, errors.New("win: no clipboard data")
	}
	p := GlobalLock(h)
	if p == 0 {
		return nil, errors.New("win: GlobalLock failed")
	}
	defer GlobalUnlock(h)
	sz := GlobalSize(h)
	out := make([]byte, sz)
	copy(out, unsafe.Slice((*byte)(unsafe.Pointer(p)), sz))
	return out, nil
}

func clipboardPNG() (image.Image, error) {
	b, err := clipboardBytes(ClipboardPNGFormat)
	if err != nil {
		return nil, err
	}
	return png.Decode(bytes.NewReader(b))
}

func clipboardDIB() (image.Image, error) {
	b, err := clipboardBytes(CF_DIB)
	if err != nil {
		return nil, err
	}
	if len(b) < 40 {
		return nil, errors.New("win: bad DIB")
	}
	le := binary.LittleEndian
	biSize := le.Uint32(b[0:])
	if biSize < 40 || int(biSize) > len(b) {
		return nil, errors.New("win: bad DIB header")
	}
	w := int(int32(le.Uint32(b[4:])))
	h := int(int32(le.Uint32(b[8:])))
	bitCount := int(le.Uint16(b[14:]))
	compression := le.Uint32(b[16:])
	if compression != 0 || (bitCount != 24 && bitCount != 32) || w <= 0 || h == 0 {
		return nil, errors.New("win: unsupported DIB format")
	}
	topDown := h < 0
	if topDown {
		h = -h
	}
	paletteSize := int(le.Uint32(b[32:]))
	if paletteSize == 0 {
		paletteSize = 0
	}
	off := int(biSize) + paletteSize*4
	if bitCount == 24 {
		off = int(biSize)
	}
	stride := ((w*bitCount + 31) / 32) * 4
	if off+stride*h > len(b) {
		return nil, errors.New("win: truncated DIB")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		sy := h - 1 - y
		if topDown {
			sy = y
		}
		row := b[off+sy*stride:]
		for x := 0; x < w; x++ {
			var c color.RGBA
			if bitCount == 32 {
				i := x * 4
				c = color.RGBA{R: row[i+2], G: row[i+1], B: row[i], A: 255}
			} else {
				i := x * 3
				c = color.RGBA{R: row[i+2], G: row[i+1], B: row[i], A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img, nil
}

// SetClipboardText puts a UTF-16 string on the clipboard.
func SetClipboardText(s string) error {
	u := syscall.StringToUTF16(s)
	buf := make([]byte, len(u)*2)
	for i, v := range u {
		buf[i*2] = byte(v)
		buf[i*2+1] = byte(v >> 8)
	}
	if !openClipboard() {
		return errors.New("win: OpenClipboard failed")
	}
	defer CloseClipboard()
	EmptyClipboard()
	if h := copyToGlobal(buf); h != 0 {
		SetClipboardData(CF_UNICODETEXT, h)
	}
	return nil
}

// ClipboardText reads CF_UNICODETEXT from the clipboard.
func ClipboardText() string {
	if !openClipboard() {
		return ""
	}
	defer CloseClipboard()
	h := GetClipboardData(CF_UNICODETEXT)
	if h == 0 {
		return ""
	}
	p := GlobalLock(h)
	if p == 0 {
		return ""
	}
	defer GlobalUnlock(h)
	sz := GlobalSize(h) / 2
	buf := unsafe.Slice((*uint16)(unsafe.Pointer(p)), sz)
	return syscall.UTF16ToString(buf)
}

func drawCopy(dst *image.RGBA, src image.Image) {
	bd := src.Bounds()
	for y := 0; y < bd.Dy(); y++ {
		for x := 0; x < bd.Dx(); x++ {
			r, g, b, a := src.At(bd.Min.X+x, bd.Min.Y+y).RGBA()
			dst.SetRGBA(x, y, color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)})
		}
	}
}

// ---- icons -----------------------------------------------------------------

// IconFromRGBA builds an HICON from a 32bpp image.
func IconFromRGBA(img *image.RGBA) uintptr {
	bd := img.Bounds()
	w, h := bd.Dx(), bd.Dy()
	if w <= 0 || h <= 0 {
		return 0
	}
	dc := CreateCompatibleDC(0)
	defer DeleteDC(dc)
	bmi := BITMAPINFO{}
	bmi.BmiHeader.BiSize = uint32(unsafe.Sizeof(bmi.BmiHeader))
	bmi.BmiHeader.BiWidth = int32(w)
	bmi.BmiHeader.BiHeight = -int32(h)
	bmi.BmiHeader.BiPlanes = 1
	bmi.BmiHeader.BiBitCount = 32
	bmi.BmiHeader.BiCompression = BI_RGB
	var bits unsafe.Pointer
	hbmp := CreateDIBSection(dc, &bmi, DIB_RGB_COLORS, (**byte)(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 {
		return 0
	}
	pix := unsafe.Slice((*byte)(bits), w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			si := img.PixOffset(bd.Min.X+x, bd.Min.Y+y)
			di := (y*w + x) * 4
			a := uint32(img.Pix[si+3])
			// CreateIconIndirect wants premultiplied alpha.
			pix[di+0] = byte(uint32(img.Pix[si+2]) * a / 255)
			pix[di+1] = byte(uint32(img.Pix[si+1]) * a / 255)
			pix[di+2] = byte(uint32(img.Pix[si+0]) * a / 255)
			pix[di+3] = byte(a)
		}
	}
	mask := CreateBitmap(int32(w), int32(h), 1, 1, 0)
	if mask == 0 {
		DeleteObject(hbmp)
		return 0
	}
	ii := ICONINFO{FIcon: 1, HbmMask: mask, HbmColor: hbmp}
	icon := CreateIconIndirect(&ii)
	DeleteObject(mask)
	DeleteObject(hbmp)
	return icon
}
