package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"unicode"
)

var tinyGlyph = map[byte]string{'A': "01110100011000111111100011000110001", 'B': "11110100011000111110100011000111110", 'C': "01111100001000010000100001000001111", 'D': "11110100011000110001100011000111110", 'E': "11111100001000011110100001000011111", 'F': "11111100001000011110100001000010000", 'G': "01111100001000010111100011000101111", 'H': "10001100011000111111100011000110001", 'I': "11111001000010000100001000010011111", 'J': "00111000100001000010000101001001100", 'K': "10001100101010011000101001001010001", 'L': "10000100001000010000100001000011111", 'M': "10001110111010110101100011000110001", 'N': "10001110011010110011100011000110001", 'O': "01110100011000110001100011000101110", 'P': "11110100011000111110100001000010000", 'Q': "01110100011000110001101011001001101", 'R': "11110100011000111110101001001010001", 'S': "01111100001000001110000010000111110", 'T': "11111001000010000100001000010000100", 'U': "10001100011000110001100011000101110", 'V': "10001100011000110001100010101000100", 'W': "10001100011000110101101011101110001", 'X': "10001100010101000100010101000110001", 'Y': "10001100010101000100001000010000100", 'Z': "11111000010001000100010001000011111", '?': "01110100010000100010001000000000100"}

var fallbackIcons struct {
	sync.Mutex
	values map[string]string
}

func fallbackAppIcon(name string) string {
	fallbackIcons.Lock()
	defer fallbackIcons.Unlock()
	if v := fallbackIcons.values[name]; v != "" {
		return v
	}
	if fallbackIcons.values == nil {
		fallbackIcons.values = map[string]string{}
	}
	if len(fallbackIcons.values) >= 256 {
		for k := range fallbackIcons.values {
			delete(fallbackIcons.values, k)
			break
		}
	}
	v := strings.ToUpper(name)
	first := byte('?')
	for _, r := range v {
		if unicode.IsLetter(r) && r >= 'A' && r <= 'Z' {
			first = byte(r)
			break
		}
	}
	hash := sha256.Sum256([]byte(v))
	im := image.NewRGBA(image.Rect(0, 0, 32, 32))
	bg := color.RGBA{R: 54 + hash[0]%67, G: 64 + hash[1]%67, B: 78 + hash[2]%67, A: 255}
	fg := color.RGBA{238, 244, 249, 255}
	for y := 2; y < 30; y++ {
		for x := 2; x < 30; x++ {
			dx := min(x-2, 29-x)
			dy := min(y-2, 29-y)
			if dx < 4 && dy < 4 && (4-dx)*(4-dx)+(4-dy)*(4-dy) > 20 {
				continue
			}
			im.SetRGBA(x, y, bg)
		}
	}
	bit := tinyGlyph[first]
	for i, ch := range bit {
		if ch == '1' {
			for y := 0; y < 2; y++ {
				for x := 0; x < 2; x++ {
					im.SetRGBA(11+(i%5)*2+x, 9+(i/5)*2+y, fg)
				}
			}
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, im)
	v2 := "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	fallbackIcons.values[name] = v2
	return v2
}
