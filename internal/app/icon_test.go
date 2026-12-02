package app

import (
	"testing"

	"slideshoot/assets"
)

// TestEmbeddedLogo makes sure the artwork is embedded, decodes, and produces
// usable HICONs (tray + window icons).
func TestEmbeddedLogo(t *testing.T) {
	if len(assets.Logo32) == 0 || len(assets.Logo16) == 0 || len(assets.Logo256) == 0 {
		t.Fatal("embedded logo data is empty")
	}
	if len(assets.IconICO) == 0 {
		t.Fatal("embedded .ico is empty")
	}

	img := decodeStraightPNG(assets.Logo32)
	if img == nil {
		t.Fatal("logo-32.png did not decode")
	}
	if got := img.Bounds().Dx(); got != 32 {
		t.Fatalf("logo-32.png is %dpx wide", got)
	}
	// centre of the mark is the white dot
	r, g, b, a := img.At(16, 16).RGBA()
	if a>>8 < 200 || r>>8 < 200 || g>>8 < 200 || b>>8 < 200 {
		t.Errorf("centre pixel is not the white dot: r=%d g=%d b=%d a=%d", r>>8, g>>8, b>>8, a>>8)
	}
	// top-left corner is outside the rounded tile
	if _, _, _, a := img.At(0, 0).RGBA(); a>>8 > 16 {
		t.Errorf("corner should be transparent, alpha=%d", a>>8)
	}

	initAppIcons()
	defer destroyAppIcons()
	if appIconBig == 0 {
		t.Error("failed to build the 32px HICON")
	}
	if appIconSmall == 0 {
		t.Error("failed to build the 16px HICON")
	}
}
