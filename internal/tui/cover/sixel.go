package cover

import (
	"fmt"
	"image"
	"image/color"
	"sort"
	"strings"
)

type rgbColor struct {
	r, g, b uint8
}

// EncodeSixel encodes img into a crisp 256-color Floyd-Steinberg dithered Sixel DCS sequence.
func EncodeSixel(img image.Image, pixelW, pixelH int) string {
	if img == nil {
		return ""
	}
	if pixelW < 16 {
		pixelW = 160
	}
	if pixelH < 16 {
		pixelH = 240
	}

	resized := resizeImage(img, pixelW, pixelH)
	b := resized.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return ""
	}

	// Build a 256-color adaptive palette and map with Floyd-Steinberg dithering.
	palette, indexed := quantizeDithered(resized, 256)

	var out strings.Builder
	// Save cursor position, emit DCS + raster attributes ("1;1;w;h), then restore cursor
	// so Lipgloss columns joined horizontally next to the cover never drift downward.
	out.WriteString("\x1b7")
	fmt.Fprintf(&out, "\x1bPq\"1;1;%d;%d", w, h)

	// Emit color registers (Sixel RGB uses 0..100 percentages).
	for idx, c := range palette {
		fmt.Fprintf(&out, "#%d;2;%d;%d;%d",
			idx,
			int(c.r)*100/255,
			int(c.g)*100/255,
			int(c.b)*100/255,
		)
	}

	// Emit 6-pixel-tall horizontal bands with run-length encoding.
	bandMask := make([]byte, w)
	usedColors := make([]bool, len(palette))
	for y0 := 0; y0 < h; y0 += 6 {
		for i := range usedColors {
			usedColors[i] = false
		}
		maxDy := 6
		if y0+maxDy > h {
			maxDy = h - y0
		}
		for dy := 0; dy < maxDy; dy++ {
			rowOff := (y0 + dy) * w
			for x := 0; x < w; x++ {
				usedColors[indexed[rowOff+x]] = true
			}
		}

		firstColor := true
		for cIdx, used := range usedColors {
			if !used {
				continue
			}
			if !firstColor {
				out.WriteByte('$') // carriage return within same 6-row band
			}
			firstColor = false
			fmt.Fprintf(&out, "#%d", cIdx)

			for x := 0; x < w; x++ {
				var bits byte
				for dy := 0; dy < maxDy; dy++ {
					if int(indexed[(y0+dy)*w+x]) == cIdx {
						bits |= 1 << uint(dy)
					}
				}
				bandMask[x] = bits + 63
			}
			writeSixelRLE(&out, bandMask)
		}
		if y0+6 < h {
			out.WriteByte('-') // graphics newline
		}
	}

	out.WriteString("\x1b\\\x1b8")
	return out.String()
}

func writeSixelRLE(out *strings.Builder, row []byte) {
	// Trim trailing empty '?' (zero bits) to keep payload compact.
	end := len(row)
	for end > 0 && row[end-1] == '?' {
		end--
	}
	i := 0
	for i < end {
		ch := row[i]
		j := i + 1
		for j < end && row[j] == ch {
			j++
		}
		run := j - i
		if run >= 4 {
			fmt.Fprintf(out, "!%d%c", run, ch)
		} else {
			for k := 0; k < run; k++ {
				out.WriteByte(ch)
			}
		}
		i = j
	}
}

func quantizeDithered(img *image.RGBA, maxColors int) ([]rgbColor, []uint8) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	// 4 bits per channel (4096 buckets) frequency histogram.
	type bucket struct {
		key   uint16
		count int
		sumR  int64
		sumG  int64
		sumB  int64
	}
	counts := make(map[uint16]*bucket, 512)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.RGBAAt(b.Min.X+x, b.Min.Y+y)
			key := (uint16(c.R>>4) << 8) | (uint16(c.G>>4) << 4) | uint16(c.B>>4)
			bk, ok := counts[key]
			if !ok {
				bk = &bucket{key: key}
				counts[key] = bk
			}
			bk.count++
			bk.sumR += int64(c.R)
			bk.sumG += int64(c.G)
			bk.sumB += int64(c.B)
		}
	}

	list := make([]*bucket, 0, len(counts))
	for _, bk := range counts {
		list = append(list, bk)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].count != list[j].count {
			return list[i].count > list[j].count
		}
		return list[i].key < list[j].key
	})
	if len(list) > maxColors {
		list = list[:maxColors]
	}
	if len(list) == 0 {
		return []rgbColor{{0, 0, 0}}, make([]uint8, w*h)
	}

	palette := make([]rgbColor, len(list))
	for i, bk := range list {
		palette[i] = rgbColor{
			r: uint8(bk.sumR / int64(bk.count)),
			g: uint8(bk.sumG / int64(bk.count)),
			b: uint8(bk.sumB / int64(bk.count)),
		}
	}

	// Copy pixels into signed working buffer for Floyd-Steinberg error diffusion.
	buf := make([]int32, w*h*3)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.RGBAAt(b.Min.X+x, b.Min.Y+y)
			off := (y*w + x) * 3
			buf[off] = int32(c.R)
			buf[off+1] = int32(c.G)
			buf[off+2] = int32(c.B)
		}
	}

	clampU8 := func(v int32) uint8 {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(v)
	}

	indexed := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := (y*w + x) * 3
			cr := clampU8(buf[off])
			cg := clampU8(buf[off+1])
			cb := clampU8(buf[off+2])

			idx := nearestColorIndex(color.RGBA{R: cr, G: cg, B: cb, A: 255}, palette)
			indexed[y*w+x] = idx
			p := palette[idx]

			errR := int32(cr) - int32(p.r)
			errG := int32(cg) - int32(p.g)
			errB := int32(cb) - int32(p.b)

			diffuse := func(nx, ny int, num int32) {
				if nx < 0 || nx >= w || ny >= h {
					return
				}
				no := (ny*w + nx) * 3
				buf[no] += (errR * num) >> 4
				buf[no+1] += (errG * num) >> 4
				buf[no+2] += (errB * num) >> 4
			}
			diffuse(x+1, y, 7)
			diffuse(x-1, y+1, 3)
			diffuse(x, y+1, 5)
			diffuse(x+1, y+1, 1)
		}
	}
	return palette, indexed
}

func nearestColorIndex(c color.RGBA, palette []rgbColor) uint8 {
	bestIdx := 0
	bestDist := int(^uint(0) >> 1)
	for i, p := range palette {
		dr := int(c.R) - int(p.r)
		dg := int(c.G) - int(p.g)
		db := int(c.B) - int(p.b)
		d := dr*dr + dg*dg + db*db
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	return uint8(bestIdx)
}
