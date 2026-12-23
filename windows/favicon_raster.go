package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"sort"
)

// Remote icon bytes are never returned to the WebView. Only decode these
// raster formats; bound both resource size and decoded work, discard metadata,
// animation and any trailing bytes by encoding a new static PNG.
const siteIconInputLimit = 512 * 1024
const siteIconOutputSide = 64
const siteIconDecodeSide = 1024

var errSiteIconRaster = errors.New("unsupported or invalid site icon")
var faviconPNGMagic = []byte{0x89, 'P', 'N', 'G', 13, 10, 26, 10}

func normalizeSiteIcon(input []byte) ([]byte, error) {
	if len(input) < 4 || len(input) > siteIconInputLimit {
		return nil, errSiteIconRaster
	}
	var img image.Image
	var err error
	if bytes.HasPrefix(input, []byte{0, 0, 1, 0}) {
		img, err = siteICOImage(input)
	} else {
		img, err = sitePlainRaster(input, 0, 0, false)
	}
	if err != nil {
		return nil, errSiteIconRaster
	}
	img = siteDownsample(img)
	var out bytes.Buffer
	if err = png.Encode(&out, img); err != nil {
		return nil, errSiteIconRaster
	}
	return out.Bytes(), nil
}

func sitePlainRaster(b []byte, wantW, wantH int, pngOnly bool) (image.Image, error) {
	var config func(io.Reader) (image.Config, error)
	var decode func(io.Reader) (image.Image, error)
	gifFrame := false
	switch {
	case bytes.HasPrefix(b, faviconPNGMagic):
		config = png.DecodeConfig
		decode = png.Decode
	case !pngOnly && (bytes.HasPrefix(b, []byte("GIF87a")) || bytes.HasPrefix(b, []byte("GIF89a"))):
		config = gif.DecodeConfig
		decode = gif.Decode
		gifFrame = true
	case !pngOnly && bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}):
		config = jpeg.DecodeConfig
		decode = jpeg.Decode
	default:
		return nil, errSiteIconRaster
	}
	c, e := config(bytes.NewReader(b))
	if e != nil || c.Width <= 0 || c.Height <= 0 || c.Width > siteIconDecodeSide || c.Height > siteIconDecodeSide ||
		(wantW != 0 && (c.Width != wantW || c.Height != wantH)) {
		return nil, errSiteIconRaster
	}
	im, e := decode(bytes.NewReader(b))
	if e != nil {
		return nil, errSiteIconRaster
	}
	canvas := image.Rect(0, 0, c.Width, c.Height)
	if im.Bounds() == canvas {
		return im, nil
	}
	if !gifFrame || im.Bounds().Empty() || !im.Bounds().In(canvas) {
		return nil, errSiteIconRaster
	}
	dst := image.NewNRGBA(canvas)
	draw.Draw(dst, im.Bounds(), im, im.Bounds().Min, draw.Src)
	return dst, nil
}

func siteICOImage(b []byte) (image.Image, error) {
	u16, u32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	if len(b) < 6 {
		return nil, errSiteIconRaster
	}
	n := int(u16(b[4:6]))
	if n == 0 || n > 64 || len(b) < 6+n*16 {
		return nil, errSiteIconRaster
	}
	type entry struct{ w, h, off, size, score int }
	list := make([]entry, 0, n)
	for i := 0; i < n; i++ {
		d := b[6+16*i : 6+16*(i+1)]
		w, h := int(d[0]), int(d[1])
		if w == 0 {
			w = 256
		}
		if h == 0 {
			h = 256
		}
		off, size := uint64(u32(d[12:16])), uint64(u32(d[8:12]))
		if d[3] != 0 || off < uint64(6+16*n) || size < 8 || off+size > uint64(len(b)) {
			continue
		}
		// The smallest icon at/above target retains detail; otherwise pick
		// the largest available smaller one. Prefer greater depth at a tie.
		short := min(w, h)
		score := siteIconOutputSide - short
		if short >= siteIconOutputSide {
			score = short - siteIconOutputSide
		} else {
			score += 256
		}
		list = append(list, entry{w, h, int(off), int(size), score*64 - min(32, int(u16(d[6:8])))})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].score < list[j].score })
	// Do not allow a long directory of aliases to make us decode the same
	// malformed resource dozens of times.
	for _, d := range list[:min(4, len(list))] {
		raw := b[d.off : d.off+d.size]
		var im image.Image
		var e error
		if bytes.HasPrefix(raw, faviconPNGMagic) {
			im, e = sitePlainRaster(raw, d.w, d.h, true)
		} else {
			im, e = siteICODIB(raw, d.w, d.h)
		}
		if e == nil {
			return im, nil
		}
	}
	return nil, errSiteIconRaster
}

// Windows ICO uncompressed BITMAPINFOHEADER DIBs store a bottom-up XOR
// bitmap followed by a 1bpp AND transparency mask. Both row widths are
// padded independently to 32 bits. The signed stored height includes both.
func siteICODIB(b []byte, w, h int) (image.Image, error) {
	if len(b) < 40 || w < 1 || w > 256 || h < 1 || h > 256 {
		return nil, errSiteIconRaster
	}
	u16, u32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	headerSize := u32(b[:4])
	switch headerSize {
	case 40, 52, 56, 108, 124:
	default:
		return nil, errSiteIconRaster
	}
	if int(headerSize) > len(b) || int32(u32(b[4:8])) != int32(w) || u16(b[12:14]) != 1 || u32(b[16:20]) != 0 {
		return nil, errSiteIconRaster
	}
	storedH := int32(u32(b[8:12]))
	if storedH != int32(2*h) && storedH != int32(-2*h) {
		return nil, errSiteIconRaster
	}
	depth := int(u16(b[14:16]))
	switch depth {
	case 1, 4, 8, 16, 24, 32:
	default:
		return nil, errSiteIconRaster
	}
	count := u32(b[32:36])
	if depth <= 8 {
		if count == 0 {
			count = 1 << depth
		}
		if count > 1<<depth {
			return nil, errSiteIconRaster
		}
	} else if count > 256 {
		return nil, errSiteIconRaster
	}
	offset := int(headerSize) + 4*int(count)
	stride := ((w*depth + 31) / 32) * 4
	maskStride := ((w + 31) / 32) * 4
	maskAt := offset + h*stride
	if maskAt > len(b) {
		return nil, errSiteIconRaster
	}
	hasMask := len(b)-maskAt >= h*maskStride
	if !hasMask && (depth != 32 || len(b) != maskAt) {
		return nil, errSiteIconRaster
	}
	palette := b[int(headerSize):offset]
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	anyAlpha := false
	for y := 0; y < h; y++ {
		row := y
		if storedH > 0 {
			row = h - 1 - y
		}
		line := b[offset+row*stride : offset+(row+1)*stride]
		for x := 0; x < w; x++ {
			i := (y*w + x) * 4
			p := img.Pix[i : i+4]
			p[3] = 255
			if depth <= 8 {
				bit := x * depth
				idx := int(line[bit/8]>>(8-depth-bit%8)) & ((1 << depth) - 1)
				if idx >= int(count) {
					return nil, errSiteIconRaster
				}
				s := palette[idx*4 : idx*4+4]
				p[0], p[1], p[2] = s[2], s[1], s[0]
			} else if depth == 16 {
				v := u16(line[x*2 : x*2+2])
				five := func(bits uint16) uint8 { n := uint8(bits & 31); return n<<3 | n>>2 }
				p[0], p[1], p[2] = five(v>>10), five(v>>5), five(v)
			} else {
				start := x * (depth / 8)
				p[0], p[1], p[2] = line[start+2], line[start+1], line[start]
				if depth == 32 {
					p[3] = line[start+3]
					anyAlpha = anyAlpha || p[3] != 0
				}
			}
		}
	}
	if !hasMask && !anyAlpha {
		return nil, errSiteIconRaster
	}
	for y := 0; y < h; y++ {
		row := y
		if storedH > 0 {
			row = h - 1 - y
		}
		for x := 0; x < w; x++ {
			a := (y*w+x)*4 + 3
			if depth == 32 && !anyAlpha {
				img.Pix[a] = 255
			} // Legacy BGRX: alpha comes exclusively from the AND mask.
			if hasMask && b[maskAt+row*maskStride+x/8]&(0x80>>uint(x%8)) != 0 {
				img.Pix[a] = 0
			}
		}
	}
	return img, nil
}

func siteDownsample(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	side := max(w, h)
	if side <= siteIconOutputSide {
		return src
	}
	dw, dh := max(1, (w*siteIconOutputSide+side/2)/side), max(1, (h*siteIconOutputSide+side/2)/side)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	// Average premultiplied samples in each destination cell to avoid bright
	// fringes at semi-transparent edges. A source pixel is read only once.
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var r, g, bl, a, n uint64
			for sy := y * h / dh; sy < (y+1)*h/dh; sy++ {
				for sx := x * w / dw; sx < (x+1)*w/dw; sx++ {
					r1, g1, b1, a1 := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r += uint64(r1)
					g += uint64(g1)
					bl += uint64(b1)
					a += uint64(a1)
					n++
				}
			}
			avg := func(v uint64) uint8 { return uint8((v + n*128) / (n * 257)) }
			dst.SetRGBA(x, y, color.RGBA{avg(r), avg(g), avg(bl), avg(a)})
		}
	}
	return dst
}
