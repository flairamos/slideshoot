package app

import (
	"bytes"
	"image"
	"image/png"

	"slideshoot/assets"
	"slideshoot/internal/win"
)

// Application icons, created once at startup from the embedded PNG artwork.
var (
	appIconBig   uintptr // 32px: tray + window icon
	appIconSmall uintptr // 16px: small window icon
)

func initAppIcons() {
	if img := decodeStraightPNG(assets.Logo32); img != nil {
		appIconBig = win.IconFromRGBA(img)
	}
	if img := decodeStraightPNG(assets.Logo16); img != nil {
		appIconSmall = win.IconFromRGBA(img)
	}
}

func destroyAppIcons() {
	if appIconBig != 0 {
		win.DestroyIcon(appIconBig)
		appIconBig = 0
	}
	if appIconSmall != 0 {
		win.DestroyIcon(appIconSmall)
		appIconSmall = 0
	}
}

// decodeStraightPNG decodes a PNG whose alpha is not premultiplied and keeps
// the samples straight, which is what win.IconFromRGBA expects.
func decodeStraightPNG(data []byte) *image.RGBA {
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	bd := src.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, bd.Dx(), bd.Dy()))
	switch s := src.(type) {
	case *image.NRGBA:
		// same byte layout (R,G,B,A), just straight alpha
		for y := 0; y < bd.Dy(); y++ {
			so := s.PixOffset(bd.Min.X, bd.Min.Y+y)
			do := y * out.Stride
			copy(out.Pix[do:do+bd.Dx()*4], s.Pix[so:so+bd.Dx()*4])
		}
	default:
		for y := 0; y < bd.Dy(); y++ {
			for x := 0; x < bd.Dx(); x++ {
				r, g, b, a := src.At(bd.Min.X+x, bd.Min.Y+y).RGBA()
				// un-premultiply so the value is straight alpha again
				if a > 0 {
					r = r * 0xffff / a
					g = g * 0xffff / a
					b = b * 0xffff / a
				}
				i := out.PixOffset(x, y)
				out.Pix[i] = uint8(r >> 8)
				out.Pix[i+1] = uint8(g >> 8)
				out.Pix[i+2] = uint8(b >> 8)
				out.Pix[i+3] = uint8(a >> 8)
			}
		}
	}
	return out
}
