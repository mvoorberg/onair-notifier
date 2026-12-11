// Package icon makes the tray icons from the OnAir logo (onair.png, the sign's
// 128 px app icon), following the sign: red when it's ON AIR, dim red when a
// meeting is about to start, grey when it's off. A corner badge adds a pause
// mark when paused, or an amber dot when something is wrong.
package icon

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"runtime"
	"sync"
)

// Sign is what the sign shows.
type Sign int

const (
	Off  Sign = iota
	Soon      // a meeting starts within 5 minutes: the sign glows
	Live      // ON AIR
)

// Badge is drawn in the bottom-right corner.
type Badge int

const (
	NoBadge Badge = iota
	Paused
	Problem
)

//go:embed onair.png
var logoPNG []byte

var (
	white = color.NRGBA{0xff, 0xff, 0xff, 0xff}
	dark  = color.NRGBA{0x20, 0x20, 0x20, 0xff}
	amber = color.NRGBA{0xf2, 0xa9, 0x00, 0xff}

	cache sync.Map // key -> []byte
)

type key struct {
	sign  Sign
	badge Badge
}

// Bytes is the icon in the format the tray wants on this platform:
// ICO on Windows, PNG elsewhere.
func Bytes(sign Sign, badge Badge) []byte {
	b := PNG(sign, badge)
	if runtime.GOOS == "windows" {
		return ico(b, logo().Bounds().Dx())
	}
	return b
}

// PNG draws the icon.
func PNG(sign Sign, badge Badge) []byte {
	k := key{sign, badge}
	if b, ok := cache.Load(k); ok {
		return b.([]byte)
	}
	src := logo()
	img := image.NewNRGBA(src.Bounds())
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	switch sign {
	case Off:
		grey(img, 1)
	case Soon:
		grey(img, 0.55)
	}
	size := float64(img.Bounds().Dx())
	r := size * 0.2 // badge radius
	cx, cy := size-r-2, size-r-2
	switch badge {
	case Paused:
		disc(img, cx, cy, r, dark)
		rect(img, cx-r*0.35, cy, r*0.22, r*0.5, white)
		rect(img, cx+r*0.35, cy, r*0.22, r*0.5, white)
	case Problem:
		disc(img, cx, cy, r, dark)
		disc(img, cx, cy, r*0.75, amber)
	}
	var buf bytes.Buffer
	png.Encode(&buf, img)
	cache.Store(k, buf.Bytes())
	return buf.Bytes()
}

var (
	logoOnce sync.Once
	logoImg  image.Image
)

func logo() image.Image {
	logoOnce.Do(func() {
		img, err := png.Decode(bytes.NewReader(logoPNG))
		if err != nil {
			panic("icon: onair.png: " + err.Error())
		}
		logoImg = img
	})
	return logoImg
}

// grey fades img towards a dimmed greyscale, like a sign that's switched off:
// darker than the red logo, with the lettering still readable. amount 1 is
// fully grey; less keeps some of the red.
func grey(img *image.NRGBA, amount float64) {
	for i := 0; i < len(img.Pix); i += 4 {
		p := img.Pix[i : i+3 : i+3]
		y := 0.299*float64(p[0]) + 0.587*float64(p[1]) + 0.114*float64(p[2])
		v := math.Min(255, 15+y*0.7)
		for j := range p {
			p[j] = uint8(float64(p[j])*(1-amount) + v*amount)
		}
	}
}

// disc paints a filled circle with a smooth edge.
func disc(img *image.NRGBA, cx, cy, r float64, c color.NRGBA) {
	paint(img, c, func(x, y float64) float64 { return edge(r - math.Hypot(x-cx, y-cy)) })
}

// rect paints a rectangle centred at cx, cy, with half-width hw and half-height hh.
func rect(img *image.NRGBA, cx, cy, hw, hh float64, c color.NRGBA) {
	paint(img, c, func(x, y float64) float64 {
		return edge(hw-math.Abs(x-cx)) * edge(hh-math.Abs(y-cy))
	})
}

func paint(img *image.NRGBA, c color.NRGBA, cover func(x, y float64) float64) {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			a := cover(float64(x)+0.5, float64(y)+0.5)
			if a <= 0 {
				continue
			}
			o := img.NRGBAAt(x, y)
			mix := func(f, g uint8) uint8 { return uint8(float64(f)*(1-a) + float64(g)*a) }
			img.SetNRGBA(x, y, color.NRGBA{mix(o.R, c.R), mix(o.G, c.G), mix(o.B, c.B),
				uint8(math.Max(float64(o.A), a*255))})
		}
	}
}

// edge is 1 well inside a boundary (v > 0.5), 0 well outside, and blends
// across one pixel, for smooth edges.
func edge(v float64) float64 { return math.Max(0, math.Min(1, v+0.5)) }

// ico wraps one PNG in an ICO file (Windows Vista and later read PNG icons).
func ico(p []byte, size int) []byte {
	var buf bytes.Buffer
	dim := uint8(size)
	if size >= 256 {
		dim = 0
	}
	binary.Write(&buf, binary.LittleEndian, struct {
		Reserved, Type, Count uint16
		W, H, Colors, Res     uint8
		Planes, Bits          uint16
		Size, Offset          uint32
	}{0, 1, 1, dim, dim, 0, 0, 1, 32, uint32(len(p)), 22})
	buf.Write(p)
	return buf.Bytes()
}
