package cover

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"strings"
)

const kittyChunkSize = 4096

// DefaultKittyImageID is the persistent image slot used for the InfoBox cover.
const DefaultKittyImageID uint32 = 42

// EncodeKitty encodes img as a Kitty Graphics Protocol APC sequence bound to cols x rows cells.
func EncodeKitty(img image.Image, imageID uint32, cols, rows int) (string, error) {
	if img == nil {
		return "", fmt.Errorf("nil image")
	}
	if imageID == 0 {
		imageID = DefaultKittyImageID
	}
	if cols < 2 {
		cols = 22
	}
	if rows < 2 {
		rows = 14
	}

	// Scale to crisp high-DPI pixel dimensions (~14x28 px per cell).
	pixW := cols * 14
	pixH := rows * 28
	if cols >= 12 && pixW < 160 {
		pixW = 160
	}
	if rows >= 8 && pixH < 220 {
		pixH = 220
	}
	if pixW < 56 {
		pixW = 56
	}
	if pixH < 56 {
		pixH = 56
	}
	resized := resizeImage(img, pixW, pixH)

	var buf bytes.Buffer
	if err := png.Encode(&buf, resized); err != nil {
		return "", fmt.Errorf("encode kitty png: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())

	var out strings.Builder
	// Clear any previous image in this slot before transmitting the new cover.
	out.WriteString(ClearKitty(imageID))
	for offset := 0; offset < len(encoded); offset += kittyChunkSize {
		end := offset + kittyChunkSize
		if end > len(encoded) {
			end = len(encoded)
		}
		chunk := encoded[offset:end]
		more := 0
		if end < len(encoded) {
			more = 1
		}
		if offset == 0 {
			fmt.Fprintf(&out, "\x1b_Gi=%d,f=100,t=d,a=T,c=%d,r=%d,z=1,C=1,q=2,m=%d;%s\x1b\\",
				imageID, cols, rows, more, chunk)
		} else {
			fmt.Fprintf(&out, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
		}
	}
	return out.String(), nil
}

// ClearKitty returns the Kitty escape sequence to delete a displayed image slot.
func ClearKitty(imageID uint32) string {
	if imageID == 0 {
		return "\x1b_Ga=d,d=A,q=2\x1b\\"
	}
	return fmt.Sprintf("\x1b_Ga=d,d=i,i=%d,q=2\x1b\\", imageID)
}
