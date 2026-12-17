package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
)

// Sixel encoding (design B28, v2.8.0): a DCS sequence
// terminals with sixel support (Windows Terminal 1.22+,
// xterm, foot, wezterm) render as pixels; it passes over
// ssh unchanged. The image is quantised to a fixed
// 6x6x6 colour cube plus a grey ramp (216+16 registers,
// within the usual 256 limit) and emitted in six-row
// bands with run-length encoding.

const (
	sixelCellW = 10 // assumed cell size in pixels
	sixelCellH = 20
)

// cellSize resolves a probed cell size, falling back to
// the assumed 10x20 when the terminal did not answer.
func cellSize(w, h int) (int, int) {
	if w <= 0 {
		w = sixelCellW
	}
	if h <= 0 {
		h = sixelCellH
	}
	return w, h
}

// resizeImage scales src to w x h with bilinear sampling.
func resizeImage(src image.Image, w, h int) *image.RGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if sw == 0 || sh == 0 {
		return dst
	}
	for y := 0; y < h; y++ {
		fy := (float64(y)+0.5)*float64(sh)/float64(h) - 0.5
		y0 := int(fy)
		ty := fy - float64(y0)
		if y0 < 0 {
			y0, ty = 0, 0
		}
		y1 := min(y0+1, sh-1)
		for x := 0; x < w; x++ {
			fx := (float64(x)+0.5)*float64(sw)/float64(w) - 0.5
			x0 := int(fx)
			tx := fx - float64(x0)
			if x0 < 0 {
				x0, tx = 0, 0
			}
			x1 := min(x0+1, sw-1)
			var acc [4]float64
			for _, p := range []struct {
				px, py int
				w      float64
			}{
				{x0, y0, (1 - tx) * (1 - ty)},
				{x1, y0, tx * (1 - ty)},
				{x0, y1, (1 - tx) * ty},
				{x1, y1, tx * ty},
			} {
				r, g, b, a := src.At(sb.Min.X+p.px, sb.Min.Y+p.py).RGBA()
				acc[0] += float64(r>>8) * p.w
				acc[1] += float64(g>>8) * p.w
				acc[2] += float64(b>>8) * p.w
				acc[3] += float64(a>>8) * p.w
			}
			dst.SetRGBA(x, y, color.RGBA{
				uint8(acc[0] + 0.5), uint8(acc[1] + 0.5),
				uint8(acc[2] + 0.5), uint8(acc[3] + 0.5),
			})
		}
	}
	return dst
}

func sixelRegister(r, g, b uint8) int {
	// Near-grey pixels take the grey ramp for smoother
	// gradients; the rest take the colour cube.
	mx := max(r, max(g, b))
	mn := min(r, min(g, b))
	if mx-mn < 12 {
		return 216 + int(mx)*15/255
	}
	q := func(v uint8) int { return (int(v)*5 + 127) / 255 }
	return q(r)*36 + q(g)*6 + q(b)
}

func sixelPalette() string {
	var b strings.Builder
	pct := func(v int) int { return v * 100 / 255 }
	for r := 0; r < 6; r++ {
		for g := 0; g < 6; g++ {
			for bl := 0; bl < 6; bl++ {
				fmt.Fprintf(&b, "#%d;2;%d;%d;%d", r*36+g*6+bl,
					pct(r*51), pct(g*51), pct(bl*51))
			}
		}
	}
	for i := 0; i < 16; i++ {
		v := pct(i * 17)
		fmt.Fprintf(&b, "#%d;2;%d;%d;%d", 216+i, v, v, v)
	}
	return b.String()
}

// encodeSixel renders img (already at target pixel size)
// as a sixel DCS sequence. Transparent pixels are left
// unpainted (P2=1: unset pixels keep the background).
func encodeSixel(img image.Image) string {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("\x1bP0;1;0q")
	fmt.Fprintf(&out, "\"1;1;%d;%d", w, h)
	out.WriteString(sixelPalette())
	for band := 0; band < h; band += 6 {
		rows := min(6, h-band)
		// Per register, the sixel column values.
		cols := map[int][]byte{}
		var regs []int
		for x := 0; x < w; x++ {
			for y := 0; y < rows; y++ {
				r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+band+y).RGBA()
				if a>>8 < 128 {
					continue
				}
				reg := sixelRegister(uint8(r>>8), uint8(g>>8), uint8(bl>>8))
				c, ok := cols[reg]
				if !ok {
					c = make([]byte, w)
					cols[reg] = c
					regs = append(regs, reg)
				}
				c[x] |= 1 << uint(y)
			}
		}
		for i, reg := range regs {
			if i > 0 {
				out.WriteByte('$') // carriage return within band
			}
			fmt.Fprintf(&out, "#%d", reg)
			c := cols[reg]
			// Trim trailing empty columns.
			last := w - 1
			for last > 0 && c[last] == 0 {
				last--
			}
			run := 1
			for x := 1; x <= last+1; x++ {
				if x <= last && c[x] == c[x-1] {
					run++
					continue
				}
				ch := byte('?' + c[x-1])
				if run > 3 {
					fmt.Fprintf(&out, "!%d%c", run, ch)
				} else {
					for ; run > 0; run-- {
						out.WriteByte(ch)
					}
				}
				run = 1
			}
		}
		if band+6 < h {
			out.WriteByte('-') // next band
		}
	}
	out.WriteString("\x1b\\")
	return out.String()
}

// fitImageSize scales (iw, ih) into at most maxCols cells
// wide and maxRows rows tall, aspect preserved, never
// upscaling past the natural size by more than the cell
// grid allows. Returns pixel size and row count.
func fitImageSize(iw, ih, maxCols, maxRows, cellW, cellH int) (pw, ph, rows int) {
	cellW, cellH = cellSize(cellW, cellH)
	if iw <= 0 || ih <= 0 || maxCols <= 0 || maxRows <= 0 {
		return 0, 0, 0
	}
	pw = min(iw, maxCols*cellW)
	ph = pw * ih / iw
	if maxPh := maxRows * cellH; ph > maxPh {
		ph = maxPh
		pw = ph * iw / ih
	}
	if ph < 1 {
		ph = 1
	}
	rows = (ph + cellH - 1) / cellH
	return pw, ph, rows
}

// fillImageSize scales (iw, ih) to fill maxCols x maxRows
// cells, aspect preserved, upscaling small images
// (v2.9.1: zoom fills the screen).
func fillImageSize(iw, ih, maxCols, maxRows, cellW, cellH int) (pw, ph, rows int) {
	cellW, cellH = cellSize(cellW, cellH)
	if iw <= 0 || ih <= 0 || maxCols <= 0 || maxRows <= 0 {
		return 0, 0, 0
	}
	pw = maxCols * cellW
	ph = pw * ih / iw
	if maxPh := maxRows * cellH; ph > maxPh {
		ph = maxPh
		pw = ph * iw / ih
	}
	if ph < 1 {
		ph = 1
	}
	rows = (ph + cellH - 1) / cellH
	return pw, ph, rows
}
