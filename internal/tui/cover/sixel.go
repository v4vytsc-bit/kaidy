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

// EncodeSixel encodes img into a compact 64-color Sixel DCS sequence.
func EncodeSixel(img image.Image, pixelW, pixelH int) string {
	if img == nil {
		return ""
	}
	if pixelW < 16 {
		pixelW = 128
	}
	if pixelH < 16 {
		pixelH = 192
	}

	resized := resizeImage(img, pixelW, pixelH)
	b := resized.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return ""
	}

	// Build a fast 64-color adaptive palette (top quantized buckets by frequency).
	palette, indexed := quantizeImage(resized, 64)

	var out strings.Builder
	// DCS + raster attributes ("1;1;w;h)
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

	out.WriteString("\x1b\\")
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

func quantizeImage(img *image.RGBA, maxColors int) ([]rgbColor, []uint8) {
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
	counts := make(map[uint16]*bucket, 256)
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

	// Cache bucket -> nearest palette entry for fast pixel mapping.
	nearestCache := make(map[uint16]uint8, len(counts))
	indexed := make([]uint8, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := img.RGBAAt(b.Min.X+x, b.Min.Y+y)
			key := (uint16(c.R>>4) << 8) | (uint16(c.G>>4) << 4) | uint16(c.B>>4)
			idx, ok := nearestCache[key]
			if !ok {
				idx = nearestColorIndex(c, palette)
				nearestCache[key] = idx
			}
			indexed[y*w+x] = idx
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
