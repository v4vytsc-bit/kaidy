package cover

import (
	"fmt"
	"image"
	"image/color"
	"strings"
)

type quadrantMask struct {
	mask uint8
	ch   rune
}

// 8 canonical 2-color bipartitions covering all 16 subpixel subsets of a 2x2 cell
// using standard Unicode 1.1 Block Elements (supported by all terminal fonts).
var quadrantMasks = [8]quadrantMask{
	{mask: 0b1111, ch: '█'}, // solid
	{mask: 0b0011, ch: '▀'}, // top vs bottom
	{mask: 0b0101, ch: '▌'}, // left vs right
	{mask: 0b0001, ch: '▘'}, // TL vs rest
	{mask: 0b0010, ch: '▝'}, // TR vs rest
	{mask: 0b0100, ch: '▖'}, // BL vs rest
	{mask: 0b1000, ch: '▗'}, // BR vs rest
	{mask: 0b1001, ch: '▚'}, // TL+BR vs TR+BL
}

// EncodeHalfBlock renders img at 2x2 subpixel resolution per cell using best-fit
// Unicode quadrant block characters and 24-bit TrueColor ANSI escape sequences.
func EncodeHalfBlock(img image.Image, cols, rows int) string {
	if img == nil {
		return ""
	}
	if cols < 4 {
		cols = 16
	}
	if rows < 2 {
		rows = 10
	}

	resized := resizeImage(img, cols*2, rows*2)
	b := resized.Bounds()

	var out strings.Builder
	out.Grow(cols * rows * 34)

	for row := 0; row < rows; row++ {
		topY := b.Min.Y + row*2
		botY := topY + 1
		for col := 0; col < cols; col++ {
			leftX := b.Min.X + col*2
			rightX := leftX + 1
			px := [4]color.RGBA{
				resized.RGBAAt(leftX, topY),   // TL (bit 0)
				resized.RGBAAt(rightX, topY),  // TR (bit 1)
				resized.RGBAAt(leftX, botY),   // BL (bit 2)
				resized.RGBAAt(rightX, botY),  // BR (bit 3)
			}
			ch, fg, bg := bestQuadrantCell(px)
			if ch == '█' {
				fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm█", fg.R, fg.G, fg.B)
			} else {
				fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm%c",
					fg.R, fg.G, fg.B, bg.R, bg.G, bg.B, ch)
			}
		}
		out.WriteString("\x1b[0m")
		if row+1 < rows {
			out.WriteByte('\n')
		}
	}
	return out.String()
}

func bestQuadrantCell(px [4]color.RGBA) (rune, color.RGBA, color.RGBA) {
	bestCh := '█'
	var bestFg, bestBg color.RGBA
	bestErr := int64(1 << 60)

	for _, q := range quadrantMasks {
		var fgR, fgG, fgB, fgN int64
		var bgR, bgG, bgB, bgN int64
		for i := 0; i < 4; i++ {
			p := px[i]
			if q.mask&(1<<uint(i)) != 0 {
				fgR += int64(p.R)
				fgG += int64(p.G)
				fgB += int64(p.B)
				fgN++
			} else {
				bgR += int64(p.R)
				bgG += int64(p.G)
				bgB += int64(p.B)
				bgN++
			}
		}

		fg := color.RGBA{
			R: uint8((fgR + fgN/2) / fgN),
			G: uint8((fgG + fgN/2) / fgN),
			B: uint8((fgB + fgN/2) / fgN),
			A: 255,
		}
		bg := fg
		if bgN > 0 {
			bg = color.RGBA{
				R: uint8((bgR + bgN/2) / bgN),
				G: uint8((bgG + bgN/2) / bgN),
				B: uint8((bgB + bgN/2) / bgN),
				A: 255,
			}
		}

		var sse int64
		for i := 0; i < 4; i++ {
			p := px[i]
			ref := bg
			if q.mask&(1<<uint(i)) != 0 {
				ref = fg
			}
			dr := int64(p.R) - int64(ref.R)
			dg := int64(p.G) - int64(ref.G)
			db := int64(p.B) - int64(ref.B)
			sse += dr*dr + dg*dg + db*db
		}

		if sse < bestErr {
			bestErr = sse
			bestCh = q.ch
			bestFg = fg
			bestBg = bg
			if sse == 0 {
				break
			}
		}
	}
	return bestCh, bestFg, bestBg
}
