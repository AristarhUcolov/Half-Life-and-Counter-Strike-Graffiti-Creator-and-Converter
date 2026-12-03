// Command genicon draws the application icon: a spray can and a splash of
// paint. It writes the PNG files used by the web interface and by the
// Windows resources.
//
//	go run ./tools/genicon
package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

type vec struct{ x, y float64 }

func (a vec) sub(b vec) vec       { return vec{a.x - b.x, a.y - b.y} }
func (a vec) len() float64        { return math.Hypot(a.x, a.y) }
func (a vec) dot(b vec) float64   { return a.x*b.x + a.y*b.y }
func (a vec) scale(k float64) vec { return vec{a.x * k, a.y * k} }

type rgb struct{ r, g, b float64 }

func hex(h uint32) rgb {
	return rgb{float64(h>>16&255) / 255, float64(h>>8&255) / 255, float64(h&255) / 255}
}

func mix(a, b rgb, t float64) rgb {
	t = min(max(t, 0), 1)
	return rgb{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t}
}

// Signed distances: negative inside.
func box(p, c, half vec, r float64) float64 {
	qx := math.Abs(p.x-c.x) - half.x + r
	qy := math.Abs(p.y-c.y) - half.y + r
	out := math.Hypot(max(qx, 0), max(qy, 0))
	return out + min(max(qx, qy), 0) - r
}

func circle(p, c vec, r float64) float64 { return p.sub(c).len() - r }

func capsule(p, a, b vec, r float64) float64 {
	pa, ba := p.sub(a), b.sub(a)
	h := min(max(pa.dot(ba)/ba.dot(ba), 0), 1)
	return pa.sub(ba.scale(h)).len() - r
}

var (
	bgTop     = hex(0x2c303b)
	bgBottom  = hex(0x14161b)
	paintTop  = hex(0xffb24a)
	paintBot  = hex(0xff5a00)
	canLight  = hex(0xf3f5f9)
	canDark   = hex(0xa3abb8)
	capColor  = hex(0x3a3f4b)
	bandColor = hex(0xff7a1a)

	splatC   = vec{0.63, 0.39}
	canC     = vec{0.33, 0.67}
	canAngle = 28 * math.Pi / 180
	drops    = [][3]float64{{0.90, 0.16, 0.032}, {0.935, 0.47, 0.024}, {0.42, 0.12, 0.027}, {0.88, 0.72, 0.026}, {0.37, 0.37, 0.019}}
	mist     = [][3]float64{{0.47, 0.42, 0.014}, {0.43, 0.47, 0.011}, {0.50, 0.49, 0.012}}
)

func splat(p vec) float64 {
	d := p.sub(splatC)
	a := math.Atan2(d.y, d.x)
	r := 0.235 * (1 + 0.10*math.Sin(5*a+0.6) + 0.06*math.Sin(8*a+2.1) + 0.035*math.Sin(13*a+0.3))
	dist := d.len() - r
	for _, c := range drops {
		dist = min(dist, circle(p, vec{c[0], c[1]}, c[2]))
	}
	dist = min(dist, capsule(p, vec{0.555, 0.55}, vec{0.555, 0.80}, 0.031))
	dist = min(dist, capsule(p, vec{0.72, 0.57}, vec{0.72, 0.70}, 0.024))
	return dist
}

// canLocal turns p into the can's own coordinates (v grows to the bottom).
func canLocal(p vec) vec {
	d := p.sub(canC)
	c, s := math.Cos(canAngle), math.Sin(canAngle)
	return vec{c*d.x + s*d.y, -s*d.x + c*d.y}
}

func canParts(q vec) (body, top, nozzle float64) {
	body = box(q, vec{0, 0.045}, vec{0.115, 0.195}, 0.045)
	top = min(box(q, vec{0, -0.165}, vec{0.092, 0.04}, 0.032), box(q, vec{0, -0.222}, vec{0.042, 0.032}, 0.012))
	nozzle = box(q, vec{0.05, -0.232}, vec{0.022, 0.011}, 0.005)
	return
}

// sample returns the premultiplied colour of one point.
func sample(p vec) (rgb, float64) {
	if box(p, vec{0.5, 0.5}, vec{0.48, 0.48}, 0.2) > 0 {
		return rgb{}, 0
	}
	bg := mix(bgTop, bgBottom, p.y)
	col := bg
	if splat(p) < 0 {
		col = mix(paintTop, paintBot, (p.y-0.12)/0.7)
	}
	for _, m := range mist {
		if circle(p, vec{m[0], m[1]}, m[2]) < 0 {
			col = paintTop
		}
	}
	q := canLocal(p)
	body, top, nozzle := canParts(q)
	if min(body, top, nozzle) < 0.03 {
		col = bg // a dark outline separates the can from the paint
	}
	switch {
	case body < 0:
		shade := (q.x + 0.115) / 0.23
		col = mix(canLight, canDark, shade*shade)
		if q.y > -0.02 && q.y < 0.1 {
			col = mix(bandColor, mix(bandColor, paintBot, 0.6), shade)
		}
		if q.x > -0.085 && q.x < -0.06 && q.y > -0.12 && q.y < 0.2 {
			col = mix(col, rgb{1, 1, 1}, 0.55) // highlight
		}
	case top < 0 || nozzle < 0:
		col = capColor
	}
	return col, 1
}

func render(size int) *image.NRGBA {
	n := 4
	if size <= 64 {
		n = 8
	}
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			var acc rgb
			var alpha float64
			for sy := range n {
				for sx := range n {
					p := vec{(float64(x) + (float64(sx)+0.5)/float64(n)) / float64(size), (float64(y) + (float64(sy)+0.5)/float64(n)) / float64(size)}
					c, a := sample(p)
					acc.r += c.r * a
					acc.g += c.g * a
					acc.b += c.b * a
					alpha += a
				}
			}
			if alpha == 0 {
				continue
			}
			k := float64(n * n)
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(acc.r / alpha * 255)),
				G: uint8(math.Round(acc.g / alpha * 255)),
				B: uint8(math.Round(acc.b / alpha * 255)),
				A: uint8(math.Round(alpha / k * 255)),
			})
		}
	}
	return img
}

func write(path string, img image.Image) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("%s (%d bytes)", path, buf.Len())
}

func main() {
	big := render(256)
	write("internal/app/web/icon.png", render(128))
	write("winres/icon.png", big)
	for _, s := range []int{64, 48, 32, 24, 16} {
		write(filepath.Join("winres", "icon"+strconv.Itoa(s)+".png"), render(s))
	}
}
