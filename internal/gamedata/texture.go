package gamedata

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"io"
)

var errTexture = errors.New("unsupported or invalid game icon")

// DecodeIcon reads the top mip level of the game's DXT1/3/5 icons. A few
// legacy spells reference JPEG or uncompressed true-color TGA instead.
func DecodeIcon(data []byte) (image.Image, error) {
	if bytes.HasPrefix(data, []byte{0xff, 0xd8}) {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width > 1024 || cfg.Height > 1024 {
			return nil, errTexture
		}
		return jpeg.Decode(bytes.NewReader(data))
	}
	if !bytes.HasPrefix(data, []byte("DDS ")) {
		return decodeTGA(data)
	}
	le := binary.LittleEndian
	if len(data) < 128 || le.Uint32(data[4:]) != 124 {
		return nil, errTexture
	}
	w, h := int(le.Uint32(data[16:])), int(le.Uint32(data[12:]))
	if w <= 0 || h <= 0 || w > 1024 || h > 1024 {
		return nil, errTexture
	}
	format := string(data[84:88])
	blockSize := 16
	switch format {
	case "DXT1":
		blockSize = 8
	case "DXT3", "DXT5":
	default:
		return nil, errTexture
	}
	data = data[128:]
	if len(data) < ((w+3)/4)*((h+3)/4)*blockSize {
		return nil, io.ErrUnexpectedEOF
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += 4 {
			block := data[:blockSize]
			data = data[blockSize:]
			rgb := block[blockSize-8:]
			first, second := le.Uint16(rgb), le.Uint16(rgb[2:])
			palette := [4]color.NRGBA{rgb565(first), rgb565(second)}
			if format == "DXT1" && first <= second {
				// Index three is transparent in DXT1's three-color mode.
				palette[2] = mixRGB(palette[0], palette[1], 1, 1)
			} else {
				palette[2] = mixRGB(palette[0], palette[1], 2, 1)
				palette[3] = mixRGB(palette[0], palette[1], 1, 2)
			}
			indices := le.Uint32(rgb[4:])
			alpha := le.Uint64(block)
			var opacity [8]uint8
			if format == "DXT5" {
				opacity = alphaPalette(block[0], block[1])
				alpha >>= 16
			}
			for i := 0; i < 16; i++ {
				c := palette[indices&3]
				indices >>= 2
				switch format {
				case "DXT3":
					c.A = uint8(alpha&15) * 17
					alpha >>= 4
				case "DXT5":
					c.A = opacity[alpha&7]
					alpha >>= 3
				}
				img.SetNRGBA(x+i%4, y+i/4, c)
			}
		}
	}
	return img, nil
}

func rgb565(value uint16) color.NRGBA {
	r, g, b := uint8(value>>11), uint8(value>>5)&63, uint8(value)&31
	return color.NRGBA{R: r<<3 | r>>2, G: g<<2 | g>>4, B: b<<3 | b>>2, A: 255}
}

func mixRGB(a, b color.NRGBA, wa, wb int) color.NRGBA {
	mix := func(x, y uint8) uint8 { return uint8((int(x)*wa + int(y)*wb) / (wa + wb)) }
	return color.NRGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
}

func alphaPalette(a, b uint8) [8]uint8 {
	values := [8]uint8{a, b, 0, 0, 0, 0, 0, 255}
	steps := 7
	if a <= b {
		steps = 5
	}
	for i := 1; i < steps; i++ {
		values[i+1] = uint8(((steps-i)*int(a) + i*int(b)) / steps)
	}
	return values
}

func decodeTGA(data []byte) (image.Image, error) {
	if len(data) < 18 || data[1] != 0 || data[2] != 2 || (data[16] != 24 && data[16] != 32) {
		return nil, errTexture
	}
	w, h := int(binary.LittleEndian.Uint16(data[12:])), int(binary.LittleEndian.Uint16(data[14:]))
	start, stride := 18+int(data[0]), int(data[16]/8)
	if w == 0 || h == 0 || w > 1024 || h > 1024 || len(data) < start+w*h*stride {
		return nil, errTexture
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	pixels := data[start:]
	for y := 0; y < h; y++ {
		row := y
		if data[17]&32 == 0 {
			row = h - 1 - y
		}
		for x := 0; x < w; x++ {
			c := color.NRGBA{R: pixels[2], G: pixels[1], B: pixels[0], A: 255}
			if stride == 4 {
				c.A = pixels[3]
			}
			img.SetNRGBA(x, row, c)
			pixels = pixels[stride:]
		}
	}
	return img, nil
}
