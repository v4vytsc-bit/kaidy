package cover

import (
	"fmt"
	"image"
	"strings"
)

// EncodeHalfBlock renders img using Unicode upper-half blocks ('▀') with 24-bit
// foreground/background ANSI colors so each terminal cell displays two vertical pixels.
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

	resized := resizeImage(img, cols, rows*2)
	b := resized.Bounds()

	var out strings.Builder
	out.Grow(cols * rows * 32)

	for row := 0; row < rows; row++ {
		topY := b.Min.Y + row*2
		botY := topY + 1
		for col := 0; col < cols; col++ {
			x := b.Min.X + col
			top := resized.RGBAAt(x, topY)
			bot := resized.RGBAAt(x, botY)
			fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀",
				top.R, top.G, top.B, bot.R, bot.G, bot.B)
		}
		out.WriteString("\x1b[0m")
		if row+1 < rows {
			out.WriteByte('\n')
		}
	}
	return out.String()
}
