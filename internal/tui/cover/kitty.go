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
	if cols < 4 {
		cols = 16
	}
	if rows < 3 {
		rows = 10
	}

	// Scale to crisp pixel dimensions (~8x16 px per cell).
	resized := resizeImage(img, cols*8, rows*16)

	var buf bytes.Buffer
	if err := png.Encode(&buf, resized); err != nil {
		return "", fmt.Errorf("encode kitty png: %w", err)
	}
	encoded := base64.StdEncoding.EncodeToString(buf.Bytes())

	var out strings.Builder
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
			fmt.Fprintf(&out, "\x1b_Gi=%d,f=100,a=T,c=%d,r=%d,z=1,C=1,q=2,m=%d;%s\x1b\\",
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
