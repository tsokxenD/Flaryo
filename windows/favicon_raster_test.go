package main

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"testing"
)

func iconFixturePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.SetNRGBA(x, y, color.NRGBA{230, 10, 65, 255})
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, im); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func checkIconResult(t *testing.T, raw []byte, w, h int) image.Image {
	t.Helper()
	out, e := normalizeSiteIcon(raw)
	if e != nil {
		t.Fatal(e)
	}
	img, e := png.Decode(bytes.NewReader(out))
	if e != nil || img.Bounds() != image.Rect(0, 0, w, h) {
		t.Fatalf("PNG bounds %v: %v", img, e)
	}
	if bytes.Contains(out, []byte("secret-extraneous-metadata")) {
		t.Fatal("metadata not removed")
	}
	return img
}
func TestNormalizeSiteIconRaster(t *testing.T) {
	t.Run("resize and discard content", func(t *testing.T) {
		img := checkIconResult(t, append(iconFixturePNG(t, 150, 75), []byte("secret-extraneous-metadata")...), 64, 32)
		r, g, _, a := img.At(10, 5).RGBA()
		if a != 65535 || r < 54000 || g > 4000 {
			t.Fatal("resample changed solid color")
		}
		checkIconResult(t, iconFixturePNG(t, 1, 800), 1, 64)
		checkIconResult(t, iconFixturePNG(t, 9, 9), 9, 9)
	})
	t.Run("jpeg", func(t *testing.T) {
		im := image.NewRGBA(image.Rect(0, 0, 11, 17))
		var b bytes.Buffer
		if e := jpeg.Encode(&b, im, nil); e != nil {
			t.Fatal(e)
		}
		checkIconResult(t, b.Bytes(), 11, 17)
	})
	t.Run("gif only first frame", func(t *testing.T) {
		pal := color.Palette{color.Black, color.White}
		first := image.NewPaletted(image.Rect(0, 0, 8, 8), pal)
		second := image.NewPaletted(first.Bounds(), pal)
		for i := range second.Pix {
			second.Pix[i] = 1
		}
		var b bytes.Buffer
		if e := gif.EncodeAll(&b, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{4, 4}, Config: image.Config{ColorModel: pal, Width: 8, Height: 8}}); e != nil {
			t.Fatal(e)
		}
		out := checkIconResult(t, b.Bytes(), 8, 8)
		r, _, _, a := out.At(2, 2).RGBA()
		if r != 0 || a != 65535 {
			t.Fatalf("wrong GIF frame")
		}
	})
}
func icoFixture(t *testing.T, w, h, depth int, payload []byte) []byte {
	t.Helper()
	b := make([]byte, 22)
	b[2] = 1
	b[4] = 1
	d := b[6:22]
	d[0], d[1] = byte(w), byte(h)
	binary.LittleEndian.PutUint16(d[4:6], 1)
	binary.LittleEndian.PutUint16(d[6:8], uint16(depth))
	binary.LittleEndian.PutUint32(d[8:12], uint32(len(payload)))
	binary.LittleEndian.PutUint32(d[12:16], 22)
	return append(b, payload...)
}
func iconFixtureDIB(depth int, hasMask bool) []byte {
	const w = 2
	const h = 2
	pal := 0
	if depth <= 8 {
		pal = 2
	}
	stride := (w*depth + 31) / 32 * 4
	offset := 40 + pal*4
	maskAt := offset + h*stride
	n := maskAt
	if hasMask {
		n += 8
	}
	b := make([]byte, n)
	put := binary.LittleEndian.PutUint32
	put(b[0:], 40)
	put(b[4:], w)
	put(b[8:], h*2)
	binary.LittleEndian.PutUint16(b[12:], 1)
	binary.LittleEndian.PutUint16(b[14:], uint16(depth))
	put(b[32:], uint32(pal))
	if pal > 0 {
		b[46] = 255
	}
	// top-left red, top-right transparent AND; bottom row black
	top := b[offset+stride:]
	switch depth {
	case 1:
		top[0] = 0x80
	case 4:
		top[0] = 0x10
	case 8:
		top[0] = 1
	case 16:
		binary.LittleEndian.PutUint16(top, 31<<10)
	case 24, 32:
		top[2] = 255
		if depth == 32 && !hasMask {
			top[3] = 127
		}
	}
	if hasMask {
		b[maskAt+4] = 0x40
	}
	return b
}
func TestNormalizeSiteIconICO(t *testing.T) {
	checkIconResult(t, icoFixture(t, 32, 32, 32, iconFixturePNG(t, 32, 32)), 32, 32)
	for _, d := range []int{1, 4, 8, 16, 24, 32} {
		raw := iconFixtureDIB(d, true)
		im := checkIconResult(t, icoFixture(t, 2, 2, d, raw), 2, 2)
		r, g, b, a := im.At(0, 0).RGBA()
		if r != 65535 || g != 0 || b != 0 || a != 65535 {
			t.Fatalf("color/depth %d: %v", d, im.At(0, 0))
		}
		_, _, _, a = im.At(1, 0).RGBA()
		if a != 0 {
			t.Fatalf("masked pixel at depth %d", d)
		}
		_, _, _, a = im.At(1, 1).RGBA()
		if a != 65535 {
			t.Fatalf("wrong row at depth %d", d)
		}
	}
	im := checkIconResult(t, icoFixture(t, 2, 2, 32, iconFixtureDIB(32, false)), 2, 2)
	_, _, _, a := im.At(0, 0).RGBA()
	if a != 127*257 {
		t.Fatal("native alpha not preserved")
	}
}
func TestNormalizeSiteIconRejects(t *testing.T) {
	ico := icoFixture(t, 2, 2, 24, iconFixtureDIB(24, true))
	wrongOffset := append([]byte(nil), ico...)
	binary.LittleEndian.PutUint32(wrongOffset[18:22], 0xfffffff0)
	tooMany := append([]byte(nil), ico...)
	tooMany[4] = 65
	longPNG := append([]byte(nil), iconFixturePNG(t, 2, 2)...)
	binary.BigEndian.PutUint32(longPNG[16:20], 1025)
	binary.BigEndian.PutUint32(longPNG[29:33], crc32.ChecksumIEEE(longPNG[12:29]))
	for _, b := range [][]byte{
		nil, []byte("<svg/>"), []byte("<!doctype html>"), []byte("GIF89a"), []byte{0xff, 0xd8, 0xff}, make([]byte, siteIconInputLimit+1),
		wrongOffset, tooMany, ico[:15], ico[:len(ico)-3], icoFixture(t, 3, 2, 24, iconFixtureDIB(24, true)),
		icoFixture(t, 2, 2, 32, []byte("<svg> </svg>")), icoFixture(t, 3, 2, 32, iconFixturePNG(t, 2, 2)),
		longPNG, iconFixturePNG(t, 1025, 1),
	} {
		if out, e := normalizeSiteIcon(b); e == nil || out != nil {
			t.Fatalf("accepted invalid input (%d bytes)", len(b))
		}
	}
}
