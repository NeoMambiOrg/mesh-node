// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2024-2026 Neo Mambi, LLC

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"sync"

	"github.com/NeoMambiOrg/mesh-node/assets"
)

// trayIconBytes returns the logo PNG resized for the macOS menu bar (@2x
// retina). It decodes and rescales only once.
func trayIconBytes() []byte {
	trayIconOnce.Do(buildTrayIcon)
	return trayIconCache
}

var (
	trayIconOnce  sync.Once
	trayIconCache []byte
)

func buildTrayIcon() {
	src, err := png.Decode(bytes.NewReader(assets.LogoWhite))
	if err != nil {
		// Fallback: a solid gradient if the embedded PNG is corrupt.
		trayIconCache = fallbackIcon()
		return
	}
	const out = 44 // 22pt @2x — retina menubar size
	dst := boxDownscale(src, out, out)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		trayIconCache = fallbackIcon()
		return
	}
	trayIconCache = buf.Bytes()
}

// boxDownscale averages the source pixels that fall in each destination cell:
// the right algorithm for large reductions (about 28× here), without harsh
// aliasing.
func boxDownscale(src image.Image, dw, dh int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))

	for dy := 0; dy < dh; dy++ {
		y0 := sb.Min.Y + (dy*sh)/dh
		y1 := sb.Min.Y + ((dy+1)*sh)/dh
		if y1 == y0 {
			y1 = y0 + 1
		}
		for dx := 0; dx < dw; dx++ {
			x0 := sb.Min.X + (dx*sw)/dw
			x1 := sb.Min.X + ((dx+1)*sw)/dw
			if x1 == x0 {
				x1 = x0 + 1
			}
			var rSum, gSum, bSum, aSum, n uint64
			for y := y0; y < y1; y++ {
				for x := x0; x < x1; x++ {
					r, g, b, a := src.At(x, y).RGBA()
					rSum += uint64(r >> 8)
					gSum += uint64(g >> 8)
					bSum += uint64(b >> 8)
					aSum += uint64(a >> 8)
					n++
				}
			}
			if n == 0 {
				continue
			}
			dst.Set(dx, dy, color.RGBA{
				R: uint8(rSum / n),
				G: uint8(gSum / n),
				B: uint8(bSum / n),
				A: uint8(aSum / n),
			})
		}
	}
	return dst
}

// fallbackIcon draws the original diagonal-gradient icon when the embedded PNG
// cannot be decoded, so the tray never starts without an icon.
func fallbackIcon() []byte {
	const size = 22
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	cx, cy := float64(size)/2, float64(size)/2
	r := float64(size)/2 - 1
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			if dx*dx+dy*dy > r*r {
				continue
			}
			t := (float64(x) + float64(y)) / (2.0 * float64(size))
			red := uint8(0xd4*(1-t) + 0x1f*t)
			grn := uint8(0x18*(1-t) + 0x2b*t)
			blu := uint8(0x5c*(1-t) + 0xb8*t)
			img.Set(x, y, color.RGBA{red, grn, blu, 0xff})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
