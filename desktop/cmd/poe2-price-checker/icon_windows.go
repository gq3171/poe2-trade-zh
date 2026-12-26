//go:build windows

package main

import (
	"math"
	"unsafe"
)

type bitmapV5Header struct {
	bV5Size          uint32
	bV5Width         int32
	bV5Height        int32
	bV5Planes        uint16
	bV5BitCount      uint16
	bV5Compression   uint32
	bV5SizeImage     uint32
	bV5XPelsPerMeter int32
	bV5YPelsPerMeter int32
	bV5ClrUsed       uint32
	bV5ClrImportant  uint32
	bV5RedMask       uint32
	bV5GreenMask     uint32
	bV5BlueMask      uint32
	bV5AlphaMask     uint32
	bV5CSType        uint32
	bV5Endpoints     [36]byte
	bV5GammaRed      uint32
	bV5GammaGreen    uint32
	bV5GammaBlue     uint32
	bV5Intent        uint32
	bV5ProfileData   uint32
	bV5ProfileSize   uint32
	bV5Reserved      uint32
}

type iconInfo struct {
	fIcon    int32
	xHotspot uint32
	yHotspot uint32
	hbmMask  uintptr
	hbmColor uintptr
}

// createPoE2TrayIcon generates a crisp 32x32 PoE2 dark-gold orb HICON in memory.
func createPoE2TrayIcon() uintptr {
	const size = 32
	var bi bitmapV5Header
	bi.bV5Size = uint32(unsafe.Sizeof(bi))
	bi.bV5Width = size
	bi.bV5Height = -size // top-down DIB
	bi.bV5Planes = 1
	bi.bV5BitCount = 32
	bi.bV5Compression = 3 // BI_BITFIELDS
	bi.bV5RedMask = 0x00FF0000
	bi.bV5GreenMask = 0x0000FF00
	bi.bV5BlueMask = 0x000000FF
	bi.bV5AlphaMask = 0xFF000000

	hdc, _, _ := procGetDC.Call(0)
	defer procReleaseDC.Call(0, hdc)

	var bitsPtr unsafe.Pointer
	hColor, _, _ := procCreateDIBSection.Call(
		hdc,
		uintptr(unsafe.Pointer(&bi)),
		0, // DIB_RGB_COLORS
		uintptr(unsafe.Pointer(&bitsPtr)),
		0,
		0,
	)
	if hColor == 0 || bitsPtr == nil {
		return loadDefaultAppIcon()
	}
	defer procDeleteObject.Call(hColor)

	pixels := unsafe.Slice((*uint32)(bitsPtr), size*size)
	cx, cy := float64(size-1)/2.0, float64(size-1)/2.0

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x) - cx
			dy := float64(y) - cy
			dist := math.Sqrt(dx*dx + dy*dy)
			manh := math.Abs(dx) + math.Abs(dy)

			var a, r, g, b uint8
			if dist <= 14.8 {
				a = 255
				if dist >= 12.2 {
					// Outer gold ring
					r, g, b = 224, 178, 82
				} else if manh <= 7.2 {
					// Inner glowing gold diamond (currency orb motif)
					if manh >= 5.2 {
						r, g, b = 246, 212, 128
					} else {
						r, g, b = 178, 126, 42
					}
				} else {
					// Dark obsidian background
					r, g, b = 24, 19, 13
				}
			} else if dist <= 15.6 {
				// Subtle anti-aliased edge
				a = 128
				r, g, b = 158, 118, 46
			}
			pixels[y*size+x] = (uint32(a) << 24) | (uint32(r) << 16) | (uint32(g) << 8) | uint32(b)
		}
	}

	hMask, _, _ := procCreateBitmap.Call(size, size, 1, 1, 0)
	if hMask == 0 {
		return loadDefaultAppIcon()
	}
	defer procDeleteObject.Call(hMask)

	ii := iconInfo{
		fIcon:    1,
		hbmMask:  hMask,
		hbmColor: hColor,
	}
	hIcon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	if hIcon == 0 {
		return loadDefaultAppIcon()
	}
	return hIcon
}

func loadDefaultAppIcon() uintptr {
	h, _, _ := procLoadIconW.Call(0, 32512) // IDI_APPLICATION
	return h
}

const imageIcon = 1
const lrDefaultColor = 0x0000

func loadEmbeddedAppIcon(size int) uintptr {
	hInst, _, _ := procGetModuleHandleW.Call(0)
	// rsrc embeds the first icon group as resource ID 1.
	h, _, _ := procLoadImageW.Call(hInst, 1, imageIcon, uintptr(size), uintptr(size), lrDefaultColor)
	if h == 0 {
		h, _, _ = procLoadIconW.Call(hInst, 1)
	}
	if h == 0 {
		return createPoE2TrayIcon()
	}
	return h
}
