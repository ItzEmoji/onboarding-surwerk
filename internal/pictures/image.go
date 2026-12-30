// Package pictures stores the profile pictures of users: their own ones and
// those from a Gravatar service.
package pictures

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png" // PNG and JPEG are the only formats that image.Decode knows here

	"github.com/ItzEmoji/onboarding-surwerk/internal/texts"
)

const (
	// MaxBytes is the largest file that is accepted.
	MaxBytes = 5 << 20
	// Size is the width and height of every stored picture.
	Size = 256

	maxSide   = 10000
	maxPixels = 25_000_000 // a small file can describe a huge image
	maxZoom   = 400
)

// Crop selects a square of the picture. Everything is in percent, so that it
// does not depend on the size. The zero value takes the largest square in the middle.
type Crop struct {
	Zoom int // 100 is the largest square, 400 a quarter of its width
	X, Y int // 0 is left or top, 100 right or bottom
}

// Normalize checks a file and returns the chosen square as a JPEG file of a
// fixed size. Only the pixels survive: the location and all other data are gone.
func Normalize(file []byte, crop Crop) ([]byte, error) {
	if len(file) > MaxBytes {
		return nil, errors.New(texts.PictureTooLarge.String())
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(file))
	if err != nil || format != "png" && format != "jpeg" {
		return nil, errors.New(texts.PictureFormat.String())
	}
	if config.Width < 1 || config.Height < 1 || config.Width > maxSide || config.Height > maxSide || config.Width*config.Height > maxPixels {
		return nil, errors.New(texts.PictureDimensions.String())
	}
	decoded, _, err := image.Decode(bytes.NewReader(file))
	if err != nil {
		return nil, errors.New(texts.PictureFormat.String())
	}
	turn := 1
	if format == "jpeg" {
		turn = orientation(file)
	}
	if crop == (Crop{}) {
		crop = Crop{100, 50, 50}
	}
	crop.Zoom, crop.X, crop.Y = min(max(crop.Zoom, 100), maxZoom), min(max(crop.X, 0), 100), min(max(crop.Y, 0), 100)
	var out bytes.Buffer
	err = jpeg.Encode(&out, square(decoded, turn, crop), &jpeg.Options{Quality: 88})
	return out.Bytes(), err
}

// square scales the chosen part. Every pixel of the result is the average of
// 16 samples, on a white background.
func square(source image.Image, turn int, crop Crop) image.Image {
	const samples = 4
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if turn >= 5 { // lies on its side
		width, height = height, width
	}
	side := float64(min(width, height)) * 100 / float64(crop.Zoom)
	left, top := (float64(width)-side)*float64(crop.X)/100, (float64(height)-side)*float64(crop.Y)/100
	step := side / (Size * samples)
	result := image.NewRGBA(image.Rect(0, 0, Size, Size))
	for y := range Size {
		for x := range Size {
			var red, green, blue uint32
			for i := range samples * samples {
				px := min(int(left+(float64(x*samples+i%samples)+0.5)*step), width-1)
				py := min(int(top+(float64(y*samples+i/samples)+0.5)*step), height-1)
				px, py = turned(turn, px, py, bounds.Dx(), bounds.Dy())
				r, g, b, a := source.At(bounds.Min.X+px, bounds.Min.Y+py).RGBA()
				red, green, blue = red+r+0xffff-a, green+g+0xffff-a, blue+b+0xffff-a
			}
			average := func(sum uint32) uint8 { return uint8(sum / (samples * samples) >> 8) } //nolint:gosec // at most 0xffff >> 8
			result.SetRGBA(x, y, color.RGBA{average(red), average(green), average(blue), 0xff})
		}
	}
	return result
}

// turned finds the stored pixel for a pixel of the upright picture. Phones
// store what the sensor sees and note how the picture must be turned.
func turned(turn, x, y, width, height int) (int, int) {
	switch turn {
	case 2:
		return width - 1 - x, y
	case 3:
		return width - 1 - x, height - 1 - y
	case 4:
		return x, height - 1 - y
	case 5:
		return y, x
	case 6:
		return y, height - 1 - x
	case 7:
		return width - 1 - y, height - 1 - x
	case 8:
		return width - 1 - y, x
	}
	return x, y
}

// orientation reads the Exif tag 0x0112 of a JPEG file. Without a valid tag, it
// returns 1, which means upright.
func orientation(file []byte) int {
	for at := 2; at+4 <= len(file) && file[at] == 0xff; {
		marker, length := file[at+1], int(binary.BigEndian.Uint16(file[at+2:]))
		end := at + 2 + length
		if marker == 0xda || length < 2 || end > len(file) { // the pixels start here
			break
		}
		if exif, ok := bytes.CutPrefix(file[at+4:end], []byte("Exif\x00\x00")); ok && marker == 0xe1 {
			return exifOrientation(exif)
		}
		at = end
	}
	return 1
}

func exifOrientation(exif []byte) int {
	if len(exif) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if exif[0] == 'I' {
		order = binary.LittleEndian
	}
	start := int(order.Uint32(exif[4:]))
	if start < 8 || start > len(exif)-2 {
		return 1
	}
	for i := range int(order.Uint16(exif[start:])) {
		entry := start + 2 + 12*i
		if entry+12 > len(exif) {
			break
		}
		if order.Uint16(exif[entry:]) == 0x0112 {
			if value := int(order.Uint16(exif[entry+8:])); value >= 1 && value <= 8 {
				return value
			}
		}
	}
	return 1
}
