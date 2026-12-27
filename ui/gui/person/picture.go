// Copyright (c) 2026 Keymaster Team
// Keymaster - SSH key management system
// This source code is licensed under the MIT license found in the LICENSE file.

// This file makes a small round picture from an image file, turned the way
// the camera was held.

package person

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"

	// the kinds of pictures one can choose
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"os"

	"github.com/toeirei/keymaster/v2/i18n"
)

const (
	// pictureSide is how many pixels wide and high a stored picture is.
	pictureSide = 256
	// a picture larger than that is not read at all
	mostBytes, mostPixels = 32 << 20, 64 << 20
)

func tooLarge() error { return i18n.NewError("gui.person.too_large", mostBytes>>20, mostPixels>>20) }

// round reads the picture at path and makes a small round one of its middle,
// as a PNG. Nothing else of the file, such as where it was taken, is kept.
func round(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, mostBytes+1))
	if err != nil {
		return nil, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if len(data) > mostBytes || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > mostPixels/cfg.Height {
		return nil, tooLarge()
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := png.Encode(&out, circle(src, orientation(data))); err != nil {
		return nil, fmt.Errorf("encode picture: %w", err)
	}
	return out.Bytes(), nil
}

// circle is the middle of src, turned as an EXIF orientation says.
func circle(src image.Image, turned int) *image.NRGBA {
	b := src.Bounds()
	side := min(b.Dx(), b.Dy())
	left, top := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	out := image.NewNRGBA(image.Rect(0, 0, pictureSide, pictureSide))
	scale := float64(side) / pictureSide
	for y := range pictureSide {
		for x := range pictureSide {
			d := math.Hypot(float64(x)+.5-pictureSide/2, float64(y)+.5-pictureSide/2)
			cover := max(0, min(1, pictureSide/2-d+.5))
			if cover == 0 {
				continue
			}
			sx, sy := turn(x, y, turned)
			// the mean of all pixels that end up in this one
			x0, y0 := int(float64(sx)*scale), int(float64(sy)*scale)
			x1, y1 := max(x0+1, int(float64(sx+1)*scale)), max(y0+1, int(float64(sy+1)*scale))
			var r, g, bl, a, n uint64
			for v := y0; v < min(y1, side); v++ {
				for u := x0; u < min(x1, side); u++ {
					cr, cg, cb, ca := src.At(left+u, top+v).RGBA()
					r, g, bl, a, n = r+uint64(cr), g+uint64(cg), bl+uint64(cb), a+uint64(ca), n+1
				}
			}
			if n == 0 {
				continue
			}
			c := color.NRGBAModel.Convert(color.RGBA64{R: uint16(r / n), G: uint16(g / n), B: uint16(bl / n), A: uint16(a / n)}).(color.NRGBA)
			c.A = uint8(float64(c.A)*cover + .5)
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}

// turn is where the pixel x, y of the upright picture is in the stored one.
func turn(x, y, orientation int) (int, int) {
	const last = pictureSide - 1
	switch orientation {
	case 2:
		return last - x, y
	case 3:
		return last - x, last - y
	case 4:
		return x, last - y
	case 5:
		return y, x
	case 6:
		return y, last - x
	case 7:
		return last - y, last - x
	case 8:
		return last - y, x
	}
	return x, y
}

// orientation is how the camera was held, as a JPEG tells in its EXIF data:
// phones store pictures as the sensor sees them. 1 is upright.
func orientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}
	for at := 2; at+4 <= len(data) && data[at] == 0xff; {
		size := int(binary.BigEndian.Uint16(data[at+2:]))
		end := at + 2 + size
		if size < 2 || end > len(data) || data[at+1] == 0xda {
			return 1
		}
		if part := data[at+4 : end]; data[at+1] == 0xe1 && bytes.HasPrefix(part, []byte("Exif\x00\x00")) {
			return exifOrientation(part[6:])
		}
		at = end
	}
	return 1
}

func exifOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if tiff[0] == 'I' {
		order = binary.LittleEndian
	}
	at := uint64(order.Uint32(tiff[4:]))
	if at+2 > uint64(len(tiff)) {
		return 1
	}
	const entry, tag = 12, 0x0112
	for i := range uint64(order.Uint16(tiff[at:])) {
		from := at + 2 + i*entry
		if from+entry > uint64(len(tiff)) {
			break
		}
		if order.Uint16(tiff[from:]) == tag {
			if v := int(order.Uint16(tiff[from+8:])); v >= 1 && v <= 8 {
				return v
			}
		}
	}
	return 1
}
